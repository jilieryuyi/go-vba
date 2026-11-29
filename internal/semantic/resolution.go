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
	lookup := func(name string) *Symbol {
		if scope == nil {
			return nil
		}
		symbol, _ := scope.Lookup(name)
		return symbol
	}
	var visit func(ast.Expression)
	visit = func(current ast.Expression) {
		if current == nil {
			return
		}
		switch node := current.(type) {
		case *ast.IdentifierExpression:
			bindings = append(bindings, IdentifierBinding{Name: node.Name, Node: node, Symbol: lookup(node.Name)})
		case *ast.NewExpression:
			bindings = append(bindings, IdentifierBinding{Name: node.TypeName, Node: node, Symbol: lookup(node.TypeName)})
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
