package semantic

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestScopeLookupIsCaseInsensitive(t *testing.T) {
	scope := NewScope("Module1", ModuleScope, nil)
	want := &Symbol{Name: "CustomerName", Kind: VariableSymbol}
	if err := scope.Declare(want); err != nil {
		t.Fatal(err)
	}
	got, ok := scope.Lookup("customername")
	if !ok || got != want {
		t.Fatalf("lookup = %#v, %v", got, ok)
	}
}

func TestNestedScopeLookupAndShadowing(t *testing.T) {
	module := NewScope("Module1", ModuleScope, nil)
	moduleSymbol := &Symbol{Name: "value", Kind: VariableSymbol}
	if err := module.Declare(moduleSymbol); err != nil {
		t.Fatal(err)
	}
	procedure := module.Child("Run", ProcedureScope)
	procedureSymbol := &Symbol{Name: "VALUE", Kind: ParameterSymbol}
	if err := procedure.Declare(procedureSymbol); err != nil {
		t.Fatal(err)
	}
	if got, ok := procedure.Lookup("Value"); !ok || got != procedureSymbol {
		t.Fatalf("local shadow lookup = %#v, %v", got, ok)
	}
	if got, ok := procedure.Lookup("anotherModuleName"); ok || got != nil {
		t.Fatalf("unknown lookup = %#v, %v", got, ok)
	}
	if got, ok := procedure.Lookup("value"); !ok || got != procedureSymbol {
		t.Fatalf("local declaration should shadow parent: %#v, %v", got, ok)
	}
	if got, ok := procedure.Lookup("VALUE"); !ok || got != procedureSymbol {
		t.Fatalf("case-insensitive lookup = %#v, %v", got, ok)
	}
	if got, ok := procedure.Lookup("notDeclared"); ok || got != nil {
		t.Fatalf("unexpected lookup result: %#v, %v", got, ok)
	}
}

func TestScopeRejectsDuplicateNamesCaseInsensitively(t *testing.T) {
	scope := NewScope("Module1", ModuleScope, nil)
	if err := scope.Declare(&Symbol{Name: "Count", Kind: VariableSymbol}); err != nil {
		t.Fatal(err)
	}
	if err := scope.Declare(&Symbol{Name: "count", Kind: ConstantSymbol}); !errors.Is(err, ErrDuplicateSymbol) {
		t.Fatalf("duplicate declaration error = %v", err)
	}
}

func TestPropertyAccessorsCanShareOneName(t *testing.T) {
	scope := NewScope("Class1", ClassScope, nil)
	accessors := []ast.ProcedureKind{
		ast.PropertyGetProcedure,
		ast.PropertyLetProcedure,
		ast.PropertySetProcedure,
	}
	for _, kind := range accessors {
		declaration := &ast.ProcedureDeclaration{Name: "Value", Kind: kind}
		if err := scope.Declare(&Symbol{Name: "Value", Kind: ProcedureSymbol, Node: declaration}); err != nil {
			t.Fatalf("declare accessor %v: %v", kind, err)
		}
	}
	group := scope.LookupAll("value")
	if len(group) != 3 {
		t.Fatalf("property accessor group has %d entries, want 3", len(group))
	}
	duplicate := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyGetProcedure}
	if err := scope.Declare(&Symbol{Name: "Value", Kind: ProcedureSymbol, Node: duplicate}); !errors.Is(err, ErrDuplicateSymbol) {
		t.Fatalf("duplicate Property Get error = %v", err)
	}
}

func TestPropertyAccessorCannotShareNameWithOrdinaryProcedure(t *testing.T) {
	scope := NewScope("Class1", ClassScope, nil)
	ordinary := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.SubProcedure}
	if err := scope.Declare(&Symbol{Name: "Value", Kind: ProcedureSymbol, Node: ordinary}); err != nil {
		t.Fatal(err)
	}
	property := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyGetProcedure}
	if err := scope.Declare(&Symbol{Name: "Value", Kind: ProcedureSymbol, Node: property}); !errors.Is(err, ErrDuplicateSymbol) {
		t.Fatalf("property/ordinary procedure conflict = %v", err)
	}
}

func TestScopeRejectsNilAndEmptySymbols(t *testing.T) {
	scope := NewScope("Module1", ModuleScope, nil)
	if err := scope.Declare(nil); !errors.Is(err, ErrNilSymbol) {
		t.Fatalf("nil symbol error = %v", err)
	}
	if err := scope.Declare(&Symbol{Kind: VariableSymbol}); !errors.Is(err, ErrEmptySymbolName) {
		t.Fatalf("empty symbol error = %v", err)
	}
}

func TestLocalSymbolsAreDeterministicAndDoNotIncludeParents(t *testing.T) {
	parent := NewScope("Module1", ModuleScope, nil)
	_ = parent.Declare(&Symbol{Name: "Parent", Kind: VariableSymbol})
	child := parent.Child("Run", ProcedureScope)
	_ = child.Declare(&Symbol{Name: "zeta", Kind: VariableSymbol})
	_ = child.Declare(&Symbol{Name: "Alpha", Kind: VariableSymbol})
	symbols := child.LocalSymbols()
	if len(symbols) != 2 || symbols[0].Name != "Alpha" || symbols[1].Name != "zeta" {
		t.Fatalf("local symbols = %#v", symbols)
	}
}
