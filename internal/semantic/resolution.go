package semantic

import "github.com/jilieryuyi/go-vba/internal/ast"

// IdentifierBinding records the symbol found for a lexical identifier
// reference. A nil Symbol means the name is not declared in the supplied scope
// chain; callers decide whether that is an error (for example, under Option Explicit).
type IdentifierBinding struct {
	Name   string
	Node   ast.Node
	Symbol *Symbol
}

// ResolveExpression collects lexical identifier references in an expression.
// Object member names are intentionally not resolved here; their receiver is
// resolved locally and member access is delegated to semantic object handling
// or the Host Adapter.
func ResolveExpression(expression ast.Expression, scope *Scope) []IdentifierBinding {
	var bindings []IdentifierBinding
	var visit func(ast.Expression)
	visit = func(current ast.Expression) {
		if current == nil {
			return
		}
		switch node := current.(type) {
		case *ast.IdentifierExpression:
			symbol, _ := scope.Lookup(node.Name)
			bindings = append(bindings, IdentifierBinding{Name: node.Name, Node: node, Symbol: symbol})
		case *ast.NewExpression:
			symbol, _ := scope.Lookup(node.TypeName)
			bindings = append(bindings, IdentifierBinding{Name: node.TypeName, Node: node, Symbol: symbol})
		case *ast.UnaryExpression:
			visit(node.Operand)
		case *ast.BinaryExpression:
			visit(node.Left)
			visit(node.Right)
		case *ast.MemberExpression:
			visit(node.Receiver)
		case *ast.CallExpression:
			visit(node.Callee)
			for _, argument := range node.Arguments {
				if argument != nil {
					visit(argument.Value)
				}
			}
		case *ast.IndexExpression:
			visit(node.Target)
			for _, index := range node.Indices {
				visit(index)
			}
		case *ast.ParenthesizedExpression:
			visit(node.Inner)
		case *ast.CaseTestExpression:
			visit(node.Value)
			visit(node.Upper)
		}
	}
	visit(expression)
	return bindings
}
