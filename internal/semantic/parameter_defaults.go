package semantic

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/typelib"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// DiagnoseOptionalParameterDefaults ensures Optional parameter defaults are
// constant expressions. Constant references are followed recursively so a
// mutable expression or a cycle cannot pass merely because its outer symbol
// was declared with Const.
func DiagnoseOptionalParameterDefaults(declaration ast.Declaration, scope *Scope, referenceResolvers ...*ProjectReferenceResolver) []source.Diagnostic {
	var references *ProjectReferenceResolver
	if len(referenceResolvers) > 0 {
		references = referenceResolvers[0]
	}
	var parameters []*ast.Parameter
	switch node := declaration.(type) {
	case *ast.ProcedureDeclaration:
		parameters = node.Parameters
	case *ast.EventDeclaration:
		parameters = node.Parameters
	case *ast.ExternalDeclaration:
		parameters = node.Parameters
	default:
		return nil
	}

	var diagnostics []source.Diagnostic
	add := func(code string, expression ast.Expression, message string) {
		if expression == nil {
			return
		}
		diagnostics = append(diagnostics, source.Diagnostic{
			Code: code, Severity: source.SeverityError,
			Message: message, Span: expression.GetSpan(),
		})
	}
	for _, parameter := range parameters {
		if parameter == nil || !parameter.Optional || parameter.Default == nil {
			continue
		}
		expression := parameter.Default
		// An ambiguous imported identifier is diagnosed precisely as SEM013
		// by the project-reference binding pass. Do not add SEM026/SEM027
		// merely because constant evaluation cannot choose one candidate.
		if references != nil && hasAmbiguousProjectReferenceName(expression, references) {
			continue
		}
		if !isConstantDefaultExpressionWithReferences(expression, scope, make(map[*Symbol]bool), references) {
			add("SEM026", expression, "Optional parameter default must resolve entirely to compile-time constants")
			continue
		}
		value, err := evaluateConstantExpressionWithReferences(expression, scope, references)
		if err != nil {
			add("SEM027", expression, "Optional parameter default cannot be evaluated as a supported compile-time constant: "+err.Error())
			continue
		}
		typeName := ""
		isVariant := true
		if parameter.Type != nil {
			typeName = parameter.Type.Name
			isVariant = parameter.Type.IsVariant || normalizeName(typeName) == "variant"
		}
		if err := ConvertConstantToParameterType(value, typeName, isVariant); err != nil {
			add("SEM028", expression, "Optional parameter default is incompatible with its declared type: "+err.Error())
		}
	}
	return diagnostics
}

func isConstantDefaultExpression(expression ast.Expression, scope *Scope, visiting map[*Symbol]bool) bool {
	switch node := expression.(type) {
	case nil, *ast.LiteralExpression:
		return true
	case *ast.ParenthesizedExpression:
		return isConstantDefaultExpression(node.Inner, scope, visiting)
	case *ast.UnaryExpression:
		return isConstantDefaultExpression(node.Operand, scope, visiting)
	case *ast.BinaryExpression:
		return isConstantDefaultExpression(node.Left, scope, visiting) &&
			isConstantDefaultExpression(node.Right, scope, visiting)
	case *ast.IdentifierExpression:
		if scope == nil {
			return false
		}
		symbol, ok := scope.Lookup(node.Name)
		return ok && isConstantDefaultSymbol(symbol, scope, visiting)
	case *ast.MemberExpression:
		receiver, ok := node.Receiver.(*ast.IdentifierExpression)
		if !ok || scope == nil {
			return false
		}
		enumSymbol, enumOK := scope.Lookup(receiver.Name)
		memberSymbol, memberOK := scope.Lookup(node.Name)
		if !enumOK || enumSymbol.Kind != EnumSymbol || !memberOK ||
			memberSymbol.Kind != EnumMemberSymbol ||
			normalizeName(memberSymbol.ContainerName) != normalizeName(enumSymbol.Name) {
			return false
		}
		return isConstantDefaultSymbol(memberSymbol, scope, visiting)
	default:
		return false
	}
}

func isConstantDefaultSymbolWithReferences(symbol *Symbol, scope *Scope, visiting map[*Symbol]bool, references *ProjectReferenceResolver) bool {
	if symbol == nil {
		return false
	}
	if symbol.DeclarationScope != nil {
		scope = symbol.DeclarationScope
	}
	switch symbol.Kind {
	case ExternalMemberSymbol:
		return symbol.ExternalMember != nil && symbol.ExternalMember.Kind == typelib.MemberConstant
	case ConstantSymbol:
		declaration, ok := symbol.Node.(*ast.ConstantDeclaration)
		if !ok || declaration == nil || declaration.Value == nil || visiting[symbol] {
			return false
		}
		visiting[symbol] = true
		valid := isConstantDefaultExpressionWithReferences(declaration.Value, scope, visiting, references)
		delete(visiting, symbol)
		return valid
	case EnumMemberSymbol:
		member, ok := symbol.Node.(*ast.EnumMember)
		if !ok || member == nil {
			return false
		}
		if member.Value == nil {
			return true
		}
		if visiting[symbol] {
			return false
		}
		visiting[symbol] = true
		valid := isConstantDefaultExpressionWithReferences(member.Value, scope, visiting, references)
		delete(visiting, symbol)
		return valid
	case BuiltinSymbol:
		for _, name := range vbaBuiltinConstants {
			if normalizeName(name) == normalizeName(symbol.Name) {
				return true
			}
		}
	}
	return false
}

func isConstantDefaultSymbol(symbol *Symbol, scope *Scope, visiting map[*Symbol]bool) bool {
	if symbol == nil {
		return false
	}
	// Validate dependencies in the declaring module, not the consumer's
	// filtered import scope. This preserves Private Const dependencies while
	// keeping those names unavailable to the consumer itself.
	if symbol.DeclarationScope != nil {
		scope = symbol.DeclarationScope
	}
	switch symbol.Kind {
	case ConstantSymbol:
		declaration, ok := symbol.Node.(*ast.ConstantDeclaration)
		if !ok || declaration == nil || declaration.Value == nil || visiting[symbol] {
			return false
		}
		visiting[symbol] = true
		valid := isConstantDefaultExpression(declaration.Value, scope, visiting)
		delete(visiting, symbol)
		return valid
	case EnumMemberSymbol:
		member, ok := symbol.Node.(*ast.EnumMember)
		if !ok || member == nil || member.Value == nil {
			// An enum member without an explicit value receives its implicit
			// ordinal value from the Enum declaration.
			return ok && member != nil
		}
		if visiting[symbol] {
			return false
		}
		visiting[symbol] = true
		valid := isConstantDefaultExpression(member.Value, scope, visiting)
		delete(visiting, symbol)
		return valid
	case BuiltinSymbol:
		for _, name := range vbaBuiltinConstants {
			if normalizeName(name) == normalizeName(symbol.Name) {
				return true
			}
		}
	}
	return false
}
