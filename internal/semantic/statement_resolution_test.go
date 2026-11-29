package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestResolveStatementsCollectsAssignmentsAndControlFlow(t *testing.T) {
	scope := NewScope("Run", ProcedureScope, nil)
	total := &Symbol{Name: "total", Kind: VariableSymbol}
	factor := &Symbol{Name: "factor", Kind: ParameterSymbol}
	index := &Symbol{Name: "i", Kind: VariableSymbol}
	for _, symbol := range []*Symbol{total, factor, index} {
		if err := scope.Declare(symbol); err != nil {
			t.Fatal(err)
		}
	}
	statements := []ast.Statement{
		&ast.AssignmentStatement{
			Target: &ast.IdentifierExpression{Name: "total"},
			Value: &ast.BinaryExpression{
				Left:  &ast.IdentifierExpression{Name: "total"},
				Right: &ast.IdentifierExpression{Name: "factor"},
			},
		},
		&ast.ForStatement{
			Variable: "i",
			From:     &ast.IdentifierExpression{Name: "total"},
			To:       &ast.IdentifierExpression{Name: "limit"},
			Body: []ast.Statement{
				&ast.ExpressionStatement{Expression: &ast.IdentifierExpression{Name: "factor"}},
			},
		},
	}
	bindings := ResolveStatements(statements, scope)
	resolved := map[string]*Symbol{}
	unresolved := map[string]bool{}
	for _, binding := range bindings {
		if binding.Symbol == nil {
			unresolved[binding.Name] = true
		} else {
			resolved[binding.Name] = binding.Symbol
		}
	}
	if resolved["total"] != total || resolved["factor"] != factor || resolved["i"] != index {
		t.Fatalf("resolved bindings = %#v", resolved)
	}
	if !unresolved["limit"] {
		t.Fatalf("unresolved references = %#v, want limit", unresolved)
	}
}

func TestResolveStatementsSkipsImplicitWithMemberNames(t *testing.T) {
	scope := NewScope("Run", ProcedureScope, nil)
	customer := &Symbol{Name: "customer", Kind: VariableSymbol}
	value := &Symbol{Name: "value", Kind: VariableSymbol}
	if err := scope.Declare(customer); err != nil {
		t.Fatal(err)
	}
	if err := scope.Declare(value); err != nil {
		t.Fatal(err)
	}
	statements := []ast.Statement{
		&ast.WithStatement{
			Receiver: &ast.IdentifierExpression{Name: "customer"},
			Body: []ast.Statement{
				&ast.AssignmentStatement{
					Target: &ast.MemberExpression{Name: "Name"},
					Value:  &ast.IdentifierExpression{Name: "value"},
				},
			},
		},
	}
	bindings := ResolveStatements(statements, scope)
	if len(bindings) != 2 || bindings[0].Symbol != customer || bindings[1].Symbol != value {
		t.Fatalf("With statement bindings = %#v", bindings)
	}
}
