package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/token"
)

func TestResolveExpressionBindsIdentifiersThroughParentScopes(t *testing.T) {
	module := NewScope("Core", ModuleScope, nil)
	total := &Symbol{Name: "total", Kind: VariableSymbol}
	if err := module.Declare(total); err != nil {
		t.Fatal(err)
	}
	procedure := module.Child("Calculate", ProcedureScope)
	factor := &Symbol{Name: "factor", Kind: ParameterSymbol}
	if err := procedure.Declare(factor); err != nil {
		t.Fatal(err)
	}
	expression := &ast.BinaryExpression{
		Left:     &ast.IdentifierExpression{Name: "total"},
		Operator: token.Token{},
		Right:    &ast.IdentifierExpression{Name: "factor"},
	}
	bindings := ResolveExpression(expression, procedure)
	if len(bindings) != 2 || bindings[0].Symbol != total || bindings[1].Symbol != factor {
		t.Fatalf("bindings = %#v", bindings)
	}
}

func TestResolveExpressionRetainsUnresolvedNamesForOptionExplicit(t *testing.T) {
	scope := NewScope("Module1", ModuleScope, nil)
	expression := &ast.BinaryExpression{
		Left:  &ast.IdentifierExpression{Name: "declaredLater"},
		Right: &ast.IdentifierExpression{Name: "missingName"},
	}
	bindings := ResolveExpression(expression, scope)
	if len(bindings) != 2 {
		t.Fatalf("got %d bindings", len(bindings))
	}
	for _, binding := range bindings {
		if binding.Symbol != nil {
			t.Errorf("unexpected symbol for %q: %#v", binding.Name, binding.Symbol)
		}
	}
}

func TestResolveExpressionDoesNotTreatMemberNamesAsLexicalIdentifiers(t *testing.T) {
	scope := NewScope("Module1", ModuleScope, nil)
	customer := &Symbol{Name: "customer", Kind: VariableSymbol}
	if err := scope.Declare(customer); err != nil {
		t.Fatal(err)
	}
	expression := &ast.MemberExpression{
		Receiver: &ast.IdentifierExpression{Name: "customer"},
		Name:     "Name",
	}
	bindings := ResolveExpression(expression, scope)
	if len(bindings) != 1 || bindings[0].Symbol != customer {
		t.Fatalf("member expression bindings = %#v", bindings)
	}
}

func TestResolveNewExpressionLooksUpClassName(t *testing.T) {
	scope := NewScope("Project", ProjectScope, nil)
	class := &Symbol{Name: "Customer", Kind: ClassSymbol}
	if err := scope.Declare(class); err != nil {
		t.Fatal(err)
	}
	bindings := ResolveExpression(&ast.NewExpression{TypeName: "customer"}, scope)
	if len(bindings) != 1 || bindings[0].Symbol != class {
		t.Fatalf("New expression bindings = %#v", bindings)
	}
}

func TestResolveNewExpressionBindsOwningProjectIdentity(t *testing.T) {
	scope := NewScope("Project", ProjectScope, nil)
	class := &Symbol{Name: "Customer", Kind: ClassSymbol, ProjectIdentity: "project.crm"}
	if err := scope.Declare(class); err != nil {
		t.Fatal(err)
	}
	expression := &ast.NewExpression{TypeName: "customer"}
	bindings := ResolveExpression(expression, scope)
	if len(bindings) != 1 || bindings[0].Symbol != class {
		t.Fatalf("New expression bindings = %#v", bindings)
	}
	if got, want := expression.ProjectIdentity, "project.crm"; got != want {
		t.Fatalf("New expression project identity = %q, want %q", got, want)
	}
}
