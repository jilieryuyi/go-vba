package semantic

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// DefaultMember describes the unique public procedure selected by a class
// module's VB_UserMemId = 0 member attribute. It is metadata only: expression
// binding still decides whether a receiver has a concrete class type.
type DefaultMember struct {
	ModuleName string
	MemberName string
	Procedure  *ast.ProcedureDeclaration
}

// collectDefaultMemberMetadata validates default-member attributes without
// changing the source AST. Nonzero VB_UserMemId values identify ordinary
// dispatch members and are deliberately not treated as default members.
func collectDefaultMemberMetadata(module *project.Module) (*DefaultMember, []source.Diagnostic) {
	if module == nil || module.Syntax == nil || module.Class == nil {
		return nil, nil
	}
	var diagnostics []source.Diagnostic
	var selected *DefaultMember
	seen := make(map[string]bool)
	invalid := false
	addDiagnostic := func(attribute *ast.Attribute, message string) {
		invalid = true
		span := source.Span{}
		if attribute != nil {
			span = attribute.GetSpan()
		}
		diagnostics = append(diagnostics, source.Diagnostic{
			Code: "SEM050", Severity: source.SeverityError,
			Message: message, Span: span,
		})
	}

	for _, attribute := range module.Syntax.Attributes {
		if attribute == nil {
			continue
		}
		parts := strings.Split(attribute.Name, ".")
		if !strings.EqualFold(parts[len(parts)-1], "VB_UserMemId") {
			continue
		}
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
			addDiagnostic(attribute, "VB_UserMemId must qualify exactly one class member")
			continue
		}
		memberName := strings.TrimSpace(parts[0])
		value, ok := vbaIntegerAttributeValue(attribute.Value)
		if !ok {
			addDiagnostic(attribute, "VB_UserMemId must have an integer literal value")
			continue
		}
		if value != 0 {
			continue
		}
		key := normalizeName(memberName)
		if seen[key] {
			addDiagnostic(attribute, "duplicate VB_UserMemId = 0 attribute for member "+memberName)
			continue
		}
		seen[key] = true

		var candidates []*ast.ProcedureDeclaration
		for _, procedure := range module.FindProcedures(memberName) {
			if procedure == nil || procedure.Declaration == nil {
				continue
			}
			declaration := procedure.Declaration
			if EffectiveAccess(module.Kind, declaration) != ast.PublicAccess {
				continue
			}
			if declaration.Kind == ast.PropertyGetProcedure || declaration.Kind == ast.FunctionProcedure {
				candidates = append(candidates, declaration)
			}
		}
		switch len(candidates) {
		case 0:
			addDiagnostic(attribute, fmt.Sprintf("default member %s must identify a Public Property Get or Public Function", memberName))
		case 1:
			if selected != nil {
				addDiagnostic(attribute, "class module declares more than one VB_UserMemId = 0 default member")
			} else {
				selected = &DefaultMember{ModuleName: module.Name, MemberName: candidates[0].Name, Procedure: candidates[0]}
			}
		default:
			addDiagnostic(attribute, "default member "+memberName+" resolves to multiple eligible procedures")
		}
	}
	if invalid {
		return nil, diagnostics
	}
	return selected, diagnostics
}

func vbaIntegerAttributeValue(expression ast.Expression) (int64, bool) {
	switch node := expression.(type) {
	case *ast.UnaryExpression:
		value, ok := vbaIntegerAttributeValue(node.Operand)
		if !ok {
			return 0, false
		}
		switch node.Operator.Kind {
		case token.Plus:
			return value, true
		case token.Minus:
			if value == -1<<63 {
				return 0, false
			}
			return -value, true
		default:
			return 0, false
		}
	case *ast.LiteralExpression:
		if node == nil || node.Token.Kind != token.IntegerLiteral {
			return 0, false
		}
	default:
		return 0, false
	}
	literal := expression.(*ast.LiteralExpression)
	value := strings.ReplaceAll(strings.TrimSpace(literal.Token.Lexeme), "_", "")
	if value == "" {
		return 0, false
	}
	value = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(value, "&"), "%"), "^")
	if len(value) > 2 && strings.EqualFold(value[:2], "&H") {
		parsed, err := strconv.ParseUint(value[2:], 16, 64)
		if err != nil || parsed > uint64(^uint64(0)>>1) {
			return 0, false
		}
		return int64(parsed), true
	}
	if len(value) > 2 && strings.EqualFold(value[:2], "&O") {
		parsed, err := strconv.ParseUint(value[2:], 8, 64)
		if err != nil || parsed > uint64(^uint64(0)>>1) {
			return 0, false
		}
		return int64(parsed), true
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	return parsed, err == nil
}

// AcceptsArgumentCount reports whether the procedure signature can accept a
// positional argument list of the supplied length. It is deliberately
// separate from metadata discovery: a parameterized default member remains a
// valid candidate, but it is not necessarily usable as a simple value.
func (member *DefaultMember) AcceptsArgumentCount(argumentCount int) bool {
	if member == nil || member.Procedure == nil || argumentCount < 0 {
		return false
	}
	parameters := member.Procedure.Parameters
	required := 0
	optionalSeen := false
	hasParamArray := false
	seenNames := make(map[string]struct{}, len(parameters))
	for index, parameter := range parameters {
		if parameter == nil {
			return false
		}
		name := strings.TrimSpace(parameter.Name)
		key := normalizeName(name)
		if key == "" {
			return false
		}
		if _, duplicate := seenNames[key]; duplicate {
			return false
		}
		seenNames[key] = struct{}{}
		// An omitted Passing field represents VBA's default ByRef mode.
		// Both ByRef and ByVal are valid for ordinary parameters; only
		// ParamArray has a mandatory ByVal constraint below. The AST also
		// carries the zero-value/default mode before semantic normalization.
		if parameter.ParamArray {
			if index != len(parameters)-1 || optionalSeen || parameter.Optional ||
				parameter.Default != nil || parameter.Passing != ast.ByVal ||
				!parameter.IsArray || len(parameter.Dimensions) != 0 || parameter.Type == nil ||
				(!parameter.Type.IsVariant && !strings.EqualFold(parameter.Type.Name, "Variant")) {
				return false
			}
			hasParamArray = true
			continue
		}
		if optionalSeen && !parameter.Optional {
			return false
		}
		if parameter.Optional {
			optionalSeen = true
			if parameter.Default == nil && (parameter.Type == nil ||
				(!parameter.Type.IsVariant && !strings.EqualFold(parameter.Type.Name, "Variant"))) {
				return false
			}
		} else {
			if parameter.Default != nil {
				return false
			}
			required++
		}
	}
	if argumentCount < required {
		return false
	}
	if hasParamArray {
		return true
	}
	return argumentCount <= len(parameters)
}

// AcceptsArguments validates a concrete argument list against the default
// member's declared parameters. Names are matched case-insensitively, duplicate
// assignments and unknown names are rejected, and omitted Optional parameters
// remain valid. Positional arguments cannot resume after a named argument.
func (member *DefaultMember) AcceptsArguments(arguments []*ast.Argument) bool {
	if member == nil || member.Procedure == nil || !member.AcceptsArgumentCount(len(arguments)) {
		return false
	}
	parameters := member.Procedure.Parameters
	hasParamArray := len(parameters) > 0 && parameters[len(parameters)-1] != nil && parameters[len(parameters)-1].ParamArray
	assigned := make([]bool, len(parameters))
	nameToIndex := make(map[string]int, len(parameters))
	for index, parameter := range parameters {
		if parameter == nil {
			return false
		}
		key := normalizeName(parameter.Name)
		if key == "" {
			return false
		}
		if _, duplicate := nameToIndex[key]; duplicate {
			return false
		}
		nameToIndex[key] = index
	}
	nextPositional := 0
	namedSeen := false
	for _, argument := range arguments {
		if argument == nil || argument.Value == nil {
			return false
		}
		_, missing := argument.Value.(*ast.MissingExpression)
		if argument.Name != "" {
			// VBA prohibits named arguments altogether for procedures that
			// declare ParamArray, including names for preceding fixed params.
			if hasParamArray {
				return false
			}
			namedSeen = true
			index, ok := nameToIndex[normalizeName(argument.Name)]
			if !ok || assigned[index] || parameters[index].ParamArray {
				return false
			}
			if missing && !parameters[index].Optional {
				return false
			}
			assigned[index] = true
			continue
		}
		if namedSeen {
			return false
		}
		for nextPositional < len(parameters) && assigned[nextPositional] {
			nextPositional++
		}
		if nextPositional == len(parameters) {
			if len(parameters) > 0 && parameters[len(parameters)-1].ParamArray && !missing {
				continue
			}
			return false
		}
		if parameters[nextPositional].ParamArray {
			// ParamArray consumes all remaining positional arguments. A
			// MissingExpression is a comma placeholder that skips one element;
			// it does not become a Missing value in the resulting array.
			continue
		}
		if missing {
			// An omitted positional argument occupies its slot and is only
			// valid for an Optional parameter.
			if !parameters[nextPositional].Optional {
				return false
			}
			assigned[nextPositional] = true
			nextPositional++
			continue
		}
		assigned[nextPositional] = true
		nextPositional++
	}
	for index, parameter := range parameters {
		if parameter.ParamArray || parameter.Optional {
			continue
		}
		if !assigned[index] {
			return false
		}
	}
	return true
}

