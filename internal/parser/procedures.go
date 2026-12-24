package parser

import (
	"strconv"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// ParseProcedureDeclaration parses one Sub, Function, or Property procedure.
// It is intentionally separate from ParseStatements because procedures are
// module declarations, not executable statements.
// isPropertyAccessor identifies procedure kinds whose parameter-list grammar
// permits the Property accessor-specific ParamArray placement.
func isPropertyAccessor(kind ast.ProcedureKind) bool {
	return kind == ast.PropertyGetProcedure || kind == ast.PropertyLetProcedure || kind == ast.PropertySetProcedure
}

func (p *Parser) ParseProcedureDeclaration() (*ast.ProcedureDeclaration, []source.Diagnostic) {
	proc := p.parseProcedureDeclaration()
	return proc, append([]source.Diagnostic(nil), p.diagnostics...)
}

func (p *Parser) parseProcedureDeclaration() *ast.ProcedureDeclaration {
	start := p.peek()
	access := ast.DefaultAccess
	isStatic := false
	switch strings.ToLower(start.Lexeme) {
	case "public":
		access = ast.PublicAccess
		p.advance()
	case "private":
		access = ast.PrivateAccess
		p.advance()
	case "friend":
		access = ast.FriendAccess
		p.advance()
	case "global":
		access = ast.GlobalAccess
		p.advance()
	}
	if strings.EqualFold(p.peek().Lexeme, "static") {
		isStatic = true
		p.advance()
	}

	kindToken := p.peek()
	var kind ast.ProcedureKind
	switch strings.ToLower(kindToken.Lexeme) {
	case "sub":
		kind = ast.SubProcedure
	case "function":
		kind = ast.FunctionProcedure
	case "property":
		p.advance()
		switch strings.ToLower(p.peek().Lexeme) {
		case "get":
			kind = ast.PropertyGetProcedure
		case "let":
			kind = ast.PropertyLetProcedure
		case "set":
			kind = ast.PropertySetProcedure
		default:
			p.errorAt(p.peek(), diagPAR201, "expected Get, Let, or Set after Property")
			return nil
		}
		kindToken = p.advance()
	default:
		p.errorAt(kindToken, diagPAR200, "expected Sub, Function, or Property procedure")
		return nil
	}
	if kindToken.Lexeme != "Property" && !strings.EqualFold(kindToken.Lexeme, "Get") &&
		!strings.EqualFold(kindToken.Lexeme, "Let") && !strings.EqualFold(kindToken.Lexeme, "Set") {
		p.advance()
	}

	name := p.peek()
	if name.Kind != token.Identifier {
		p.errorAt(name, diagPAR202, "expected procedure name")
		return nil
	}
	p.advance()

	proc := &ast.ProcedureDeclaration{Access: access, IsStatic: isStatic, Kind: kind, Name: name.Lexeme}
	if p.peek().Kind == token.LeftParen {
		proc.Parameters = p.parseParameterList(isPropertyAccessor(kind))
	}
	if p.matchKeyword("as") {
		proc.ReturnType = p.parseTypeReference()
	}

	p.skipSeparators()
	body := p.parseStatementList(map[string]bool{"end": true})
	// MS-VBAL permits an optional end-label immediately before End Sub,
	// End Function, or End Property. It is part of the declaration, not
	// an ordinary executable statement in the procedure body.
	if len(body) > 0 {
		if label, ok := body[len(body)-1].(*ast.LabelStatement); ok && label != nil &&
			label.GetSpan().End.Line == p.peek().Span.Start.Line {
			proc.EndLabel = label
			body = body[:len(body)-1]
		}
	}
	proc.Body = body
	p.validateProcedureErrorLabels(proc.Body, proc.EndLabel)
	if !p.matchKeyword("end") {
		p.errorAt(p.peek(), diagPAR203, "expected End followed by procedure kind")
	} else {
		endKind := p.peek()
		if !p.matchKeyword(procedureEndKeyword(kind)) {
			p.errorAt(endKind, diagPAR204, "procedure terminator does not match declaration")
		}
	}
	end := name.Span.End
	if p.current > 0 {
		end = p.tokens[p.current-1].Span.End
	}
	proc.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
	return proc
}

func procedureEndKeyword(kind ast.ProcedureKind) string {
	switch kind {
	case ast.SubProcedure:
		return "sub"
	case ast.FunctionProcedure:
		return "function"
	case ast.PropertyGetProcedure:
		return "property"
	case ast.PropertyLetProcedure:
		return "property"
	case ast.PropertySetProcedure:
		return "property"
	default:
		return ""
	}
}

func (p *Parser) parseParameterList(propertyAccessor bool) []*ast.Parameter {
	p.advance() // (
	var params []*ast.Parameter
	if p.peek().Kind == token.RightParen {
		p.advance()
		return params
	}
	for p.peek().Kind != token.EOF {
		start := p.peek()
		param := &ast.Parameter{Passing: ast.ByRef}
		passingModifierSeen := false
		for {
			switch strings.ToLower(p.peek().Lexeme) {
			case "optional":
				param.Optional = true
				p.advance()
			case "byval":
				passingModifierSeen = true
				param.Passing = ast.ByVal
				p.advance()
			case "byref":
				passingModifierSeen = true
				param.Passing = ast.ByRef
				p.advance()
			case "paramarray":
				param.ParamArray = true
				param.Passing = ast.ByVal
				p.advance()
			default:
				goto modifiersDone
			}
		}
	modifiersDone:
		name := p.peek()
		if name.Kind != token.Identifier {
			p.errorAt(name, diagPAR205, "expected parameter name")
			return params
		}
		param.Name = name.Lexeme
		p.advance()
		if p.peek().Kind == token.LeftParen {
			param.IsArray = true
			param.ArrayRank = p.parseEmptyArrayDimensions()
		}
		if p.matchKeyword("as") {
			param.Type = p.parseTypeReference()
		}
		if p.peek().Kind == token.Equal {
			p.advance()
			param.Default = p.parse(0)
			if param.Default == nil {
				p.errorAt(p.peek(), diagPAR206, "expected optional parameter default value")
				return params
			}
		}
		end := name.Span.End
		if p.current > 0 {
			end = p.tokens[p.current-1].Span.End
		}
		param.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
		if param.ParamArray && passingModifierSeen {
			p.parameterDiagnostic(param, diagPAR218, "ParamArray cannot be combined with an explicit ByVal or ByRef modifier")
		}
		params = append(params, param)
		if p.peek().Kind != token.Comma {
			break
		}
		p.advance()
	}
	if p.peek().Kind != token.RightParen {
		p.errorAt(p.peek(), diagPAR207, "expected closing parenthesis after parameters")
		return params
	}
	p.advance()
	p.validateParameterList(params, propertyAccessor)
	return params
}

func (p *Parser) validateParameterList(params []*ast.Parameter, propertyAccessor bool) {
	optionalSeen := false
	for i, param := range params {
		if param == nil {
			continue
		}
		if param.ParamArray {
			if param.Optional {
				p.parameterDiagnostic(param, diagPAR219, "ParamArray cannot be Optional")
			}
			if optionalSeen {
				p.parameterDiagnostic(param, diagPAR210, "ParamArray cannot be combined with Optional parameters")
			}
			if i != len(params)-1 && !(propertyAccessor && i == len(params)-2) {
				p.parameterDiagnostic(param, diagPAR211, "ParamArray must be the final parameter-list element")
			}

			if param.Type != nil && !param.Type.IsVariant && !strings.EqualFold(param.Type.Name, "Variant") {
				p.parameterDiagnostic(param, diagPAR212, "ParamArray parameter must have Variant element type")
			}
			if !param.IsArray || param.ArrayRank != 0 || param.Default != nil {
				p.parameterDiagnostic(param, diagPAR213, "ParamArray must use an empty array suffix and cannot have a default value")
			}
			continue
		}
		if optionalSeen && !param.Optional {
			p.parameterDiagnostic(param, diagPAR214, "required parameter cannot follow an Optional parameter")
		}
		if param.Optional {
			optionalSeen = true
			if param.Default == nil && param.Type != nil && !param.Type.IsVariant && !strings.EqualFold(param.Type.Name, "Variant") {
				p.parameterDiagnostic(param, diagPAR215, "Optional parameter without a default value must be Variant")
			}
		}
		if param.Default != nil && !param.Optional {
			p.parameterDiagnostic(param, diagPAR216, "default value requires the Optional modifier")
		}
		if param.Default != nil && !isPotentialConstantExpression(param.Default) {
			p.parameterDiagnostic(param, diagPAR217, "Optional parameter default must be a constant expression")
		}
	}
}

func (p *Parser) parameterDiagnostic(param *ast.Parameter, code, message string) {
	p.diagnostics = append(p.diagnostics, source.Diagnostic{
		Code: code, Severity: source.SeverityError, Message: message, Span: param.GetSpan(),
	})
}

func (p *Parser) parseTypeReference() *ast.TypeReference {
	t := p.peek()
	if t.Kind != token.Identifier && t.Kind != token.Keyword {
		p.errorAt(t, diagPAR208, "expected type name after As")
		return nil
	}
	p.advance()
	parts := []string{t.Lexeme}
	end := t.Span.End
	for p.peek().Kind == token.Dot {
		p.advance()
		part := p.peek()
		if part.Kind != token.Identifier && part.Kind != token.Keyword {
			p.errorAt(part, diagPAR208, "expected type name segment after '.'")
			return nil
		}
		p.advance()
		parts = append(parts, part.Lexeme)
		end = part.Span.End
	}
	name := parts[len(parts)-1]
	typeRef := &ast.TypeReference{
		NodeBase: ast.NodeBase{Span: source.Span{Start: t.Span.Start, End: end}},
		Name: name,
		IsObject: strings.EqualFold(name, "object"),
		IsVariant: strings.EqualFold(name, "variant"),
	}
	if len(parts) == 2 {
		// A two-part qualified type is the VBA project-reference class form:
		// Library.Widget. Module-qualified UDTs use Library.Types.Widget.
		typeRef.ProjectAliases = []string{parts[0]}
	} else if len(parts) > 2 {
		typeRef.ProjectAliases = append([]string(nil), parts[:len(parts)-2]...)
		typeRef.ModuleName = parts[len(parts)-2]
	}
	if strings.EqualFold(name, "string") && p.peek().Kind == token.Star {
		p.advance()
		typeRef.FixedLength = p.parse(0)
		if typeRef.FixedLength == nil {
			p.errorAt(p.peek(), diagPAR208, "expected fixed String length after '*'")
		} else {
			typeRef.NodeBase.Span.End = typeRef.FixedLength.GetSpan().End
		}
	}
	return typeRef
}

// parseEmptyArrayDimensions parses a dynamic-array parameter suffix. VBA
// permits an omitted upper bound in every dimension, so commas carry the
// explicit rank while () leaves the rank unconstrained.
func (p *Parser) parseEmptyArrayDimensions() int {
	p.advance()
	if p.peek().Kind == token.RightParen {
		p.advance()
		return 0
	}
	rank := 1
	valid := true
	for p.peek().Kind != token.RightParen && p.peek().Kind != token.EOF {
		if p.peek().Kind != token.Comma {
			valid = false
			p.errorAt(p.peek(), diagPAR209, "parameter array suffix dimensions must be empty")
			for p.peek().Kind != token.RightParen && p.peek().Kind != token.EOF {
				p.advance()
			}
			break
		}
		p.advance()
		rank++
	}
	if p.peek().Kind == token.RightParen {
		p.advance()
	} else {
		p.errorAt(p.peek(), diagPAR207, "expected closing parenthesis after parameter array suffix")
		valid = false
	}
	if !valid {
		return 0
	}
	return rank
}


// isPotentialConstantExpression rejects expressions that require execution or
// member access when an Optional default is evaluated. Identifiers remain
// admissible because they may refer to module-level Const or enum members;
// name resolution is performed by the module/runtime validation layers.
func isPotentialConstantExpression(expression ast.Expression) bool {
	switch value := expression.(type) {
	case *ast.LiteralExpression, *ast.IdentifierExpression:
		return true
	case *ast.ParenthesizedExpression:
		return value != nil && isPotentialConstantExpression(value.Inner)
	case *ast.UnaryExpression:
		return value != nil && isPotentialConstantExpression(value.Operand)
	case *ast.BinaryExpression:
		return value != nil && isPotentialConstantExpression(value.Left) && isPotentialConstantExpression(value.Right)
	case *ast.MemberExpression:
		// A single qualified name may be an Enum.Member constant. The
		// semantic pass must prove that the receiver is actually an Enum;
		// arbitrary object/member access remains invalid there.
		if value == nil {
			return false
		}
		_, receiverIsIdentifier := value.Receiver.(*ast.IdentifierExpression)
		return receiverIsIdentifier
	default:
		return false
	}
}

// validateProcedureErrorLabels applies the procedure-wide static label rules
// required by MS-VBAL to On Error and Resume label operands. Labels nested in
// lexically contained statement blocks remain in the containing procedure scope.
func (p *Parser) validateProcedureErrorLabels(statements []ast.Statement, endLabel *ast.LabelStatement) {
	labels := make(map[string]ast.Statement)
	walkProcedureStatements(statements, func(statement ast.Statement) {
		label, ok := statement.(*ast.LabelStatement)
		if !ok || label == nil {
			return
		}
		if label.NumericLine {
			number, err := strconv.ParseInt(label.Name, 10, 64)
			if err != nil || number < 0 || number > 2147483647 {
				p.errorAt(token.Token{Lexeme: label.Name, Span: label.GetSpan()}, diagPAR252,
					"numeric statement label must be between 0 and 2147483647")
				return
			}
		}
		key, valid := procedureLabelKey(label.Name)
		if !valid {
			return
		}
		if _, exists := labels[key]; exists {
			p.errorAt(token.Token{Lexeme: label.Name, Span: label.GetSpan()}, diagPAR250,
				"duplicate statement label in procedure")
			return
		}
		labels[key] = statement
	})
	if endLabel != nil {
		key, valid := procedureLabelKey(endLabel.Name)
		if valid {
			if _, exists := labels[key]; exists {
				p.errorAt(token.Token{Lexeme: endLabel.Name, Span: endLabel.GetSpan()}, diagPAR250,
					"procedure end label must be distinct from every label in the procedure body")
			} else {
				// The optional end-label is a valid target for GoTo, GoSub,
				// Resume, and computed On... branch statements.
				labels[key] = endLabel
			}
		}
	}

	walkProcedureStatements(statements, func(statement ast.Statement) {
		var name string
		var code, message string
		switch node := statement.(type) {
		case *ast.GoToStatement:
			if node != nil {
				name = node.Label
				code, message = diagPAR253, "GoTo label is not defined in the containing procedure"
			}
		case *ast.GoSubStatement:
			if node != nil {
				name = node.Label
				code, message = diagPAR253, "GoSub label is not defined in the containing procedure"
			}
		case *ast.OnBranchStatement:
			if node == nil {
				return
			}
			for _, target := range node.Labels {
				key, valid := procedureLabelKey(target)
				if !valid {
					continue
				}
				if _, exists := labels[key]; !exists {
					p.errorAt(token.Token{Lexeme: target, Span: node.GetSpan()}, diagPAR253,
						"On...GoTo/GoSub label is not defined in the containing procedure")
				}
			}
			return
		case *ast.OnErrorStatement:
			if node != nil && node.Mode == ast.OnErrorGoToLabel {
				name = node.Label
				code, message = diagPAR251, "error-handler label is not defined in the containing procedure"
			}
		case *ast.ResumeStatement:
			if node != nil && node.Mode == ast.ResumeLabel {
				name = node.Label
				code, message = diagPAR251, "Resume label is not defined in the containing procedure"
			}
		}
		if name == "" || code == "" {
			return
		}
		key, valid := procedureLabelKey(name)
		if !valid {
			return
		}
		if _, exists := labels[key]; !exists {
			p.errorAt(token.Token{Lexeme: name, Span: statement.GetSpan()}, code, message)
		}
	})
}

func procedureLabelKey(name string) (string, bool) {
	if name == "" {
		return "", false
	}
	if name[0] >= '0' && name[0] <= '9' {
		number, err := strconv.ParseInt(name, 10, 64)
		if err != nil || number < 0 || number > 2147483647 {
			return "", false
		}
		return "#" + strconv.FormatInt(number, 10), true
	}
	return strings.ToLower(name), true
}

func walkProcedureStatements(statements []ast.Statement, visit func(ast.Statement)) {
	for _, statement := range statements {
		if statement == nil {
			continue
		}
		visit(statement)
		switch node := statement.(type) {
		case *ast.BlockStatement:
			walkProcedureStatements(node.Statements, visit)
		case *ast.IfStatement:
			for _, branch := range node.Branches {
				if branch != nil {
					walkProcedureStatements(branch.Body, visit)
				}
			}
			walkProcedureStatements(node.ElseBody, visit)
		case *ast.SelectStatement:
			for _, clause := range node.Cases {
				if clause != nil {
					walkProcedureStatements(clause.Body, visit)
				}
			}
		case *ast.ForStatement:
			walkProcedureStatements(node.Body, visit)
		case *ast.ForEachStatement:
			walkProcedureStatements(node.Body, visit)
		case *ast.DoStatement:
			walkProcedureStatements(node.Body, visit)
		case *ast.WhileStatement:
			walkProcedureStatements(node.Body, visit)
		case *ast.WithStatement:
			walkProcedureStatements(node.Body, visit)
		}
	}
}
