package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/source"
)

func TestDiagnoseUndeclaredIdentifiersRequiresOptionExplicit(t *testing.T) {
	span := source.Span{Start: source.Position{Line: 2, Column: 1}, End: source.Position{Line: 2, Column: 6}}
	node := &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "missing"}
	bindings := []IdentifierBinding{{Name: "missing", Node: node}}
	if diagnostics := DiagnoseUndeclaredIdentifiers(bindings, ModuleOptions{}); len(diagnostics) != 0 {
		t.Fatalf("Option Explicit Off diagnostics = %+v", diagnostics)
	}
	diagnostics := DiagnoseUndeclaredIdentifiers(bindings, ModuleOptions{Explicit: true})
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM007" || !diagnostics[0].IsValid() || diagnostics[0].Span != span {
		t.Fatalf("Option Explicit diagnostics = %+v", diagnostics)
	}
}

func TestDiagnoseUndeclaredIdentifiersSkipsResolvedAndMe(t *testing.T) {
	scope := NewScope("Class1", ClassScope, nil)
	declared := &Symbol{Name: "value", Kind: VariableSymbol}
	if err := scope.Declare(declared); err != nil {
		t.Fatal(err)
	}
	bindings := []IdentifierBinding{
		{Name: "value", Symbol: declared, Node: &ast.IdentifierExpression{Name: "value"}},
		{Name: "Me", Node: &ast.IdentifierExpression{Name: "Me"}},
		{Name: "unknown", Node: &ast.IdentifierExpression{Name: "unknown"}},
	}
	diagnostics := DiagnoseUndeclaredIdentifiers(bindings, ModuleOptions{Explicit: true})
	if len(diagnostics) != 1 || diagnostics[0].Message != "variable or type is not declared: unknown" {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
}

func TestResolveAndDiagnoseOptionExplicitCollectsStatementReferences(t *testing.T) {
	scope := NewScope("Module1", ModuleScope, nil)
	if err := scope.Declare(&Symbol{Name: "known", Kind: VariableSymbol}); err != nil {
		t.Fatal(err)
	}
	span := source.Span{Start: source.Position{Line: 1, Column: 9}, End: source.Position{Line: 1, Column: 16}}
	statements := []ast.Statement{
		&ast.AssignmentStatement{
			Target: &ast.IdentifierExpression{Name: "known"},
			Value:  &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "missing"},
		},
	}
	diagnostics := ResolveAndDiagnoseOptionExplicit(statements, scope, ModuleOptions{Explicit: true})
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM007" || diagnostics[0].Message != "variable or type is not declared: missing" {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
}
