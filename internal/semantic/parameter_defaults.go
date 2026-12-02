package semantic

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// DiagnoseOptionalParameterDefaults ensures Optional parameter defaults are
// constant expressions. Only literal values, constant/enum-member references,
// parenthesized expressions, and unary/binary operations are accepted.
func DiagnoseOptionalParameterDefaults(declaration ast.Declaration, scope *Scope) []source.Diagnostic {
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
	add := func(expression ast.Expression, message string) {
		if expression == nil {
			return
		}
		diagnostics = append(diagnostics, source.Diagnostic{
			Code: "SEM026", Severity: source.SeverityError,
			Message: message, Span: expression.GetSpan(),
		})
	}
	var visit func(ast.Expression)
	visit = func(expression ast.Expression) {
		switch node := expression.(type) {
		case nil, *ast.LiteralExpression:
			return
		case *ast.IdentifierExpression:
			if scope == nil {
				add(node, "Optional default identifier must resolve to a constant or enum member")
				return
			}
			symbol, ok := scope.Lookup(node.Name)
			if !ok || !isConstantDefaultSymbol(symbol) {
				add(node, "Optional default identifier must refer to a constant or enum member")
			}
		case *ast.UnaryExpression:
			visit(node.Operand)
		case *ast.BinaryExpression:
			visit(node.Left)
			visit(node.Right)
		case *ast.ParenthesizedExpression:
			visit(node.Inner)
		case *ast.MemberExpression:
			receiver, ok := node.Receiver.(*ast.IdentifierExpression)
			if !ok || scope == nil {
				add(node, "qualified Optional default must refer to an enum member")
				return
			}
			enumSymbol, enumOK := scope.Lookup(receiver.Name)
			memberSymbol, memberOK := scope.Lookup(node.Name)
			if !enumOK || enumSymbol.Kind != EnumSymbol || !memberOK ||
				memberSymbol.Kind != EnumMemberSymbol ||
				normalizeName(memberSymbol.ContainerName) != normalizeName(enumSymbol.Name) {
				add(node, "qualified Optional default must refer to a member of a declared enum")
			}
		default:
			add(expression, "Optional parameter default must be a compile-time constant expression")
		}
	}
	for _, parameter := range parameters {
		if parameter == nil || !parameter.Optional || parameter.Default == nil {
			continue
		}
		visit(parameter.Default)
	}
	return diagnostics
}

func isConstantDefaultSymbol(symbol *Symbol) bool {
	if symbol == nil {
		return false
	}
	if symbol.Kind == ConstantSymbol || symbol.Kind == EnumMemberSymbol {
		return true
	}
	if symbol.Kind != BuiltinSymbol {
		return false
	}
	for _, name := range vbaBuiltinConstants {
		if normalizeName(name) == normalizeName(symbol.Name) {
			return true
		}
	}
	return false
}
