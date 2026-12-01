package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestEnvironmentUDTDeclarationIdentityGuardsAssignments(t *testing.T) {
	env := NewEnvironment()
	initial := runtime.UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]runtime.Variant{
		"Value": runtime.Long(1),
	})
	if err := env.DeclareUserDefinedType("item", initial, "Record", "ModuleA.Record", false); err != nil {
		t.Fatalf("declare typed UDT: %v", err)
	}

	sameDeclaration := runtime.UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]runtime.Variant{
		"Value": runtime.Long(2),
	})
	if err := env.Assign("item", sameDeclaration, ast.LetAssignment); err != nil {
		t.Fatalf("assign same UDT declaration: %v", err)
	}

	otherDeclaration := runtime.UserDefinedValueWithIdentity("Record", "ModuleB.Record", map[string]runtime.Variant{
		"Value": runtime.Long(3),
	})
	if err := env.Assign("item", otherDeclaration, ast.LetAssignment); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign same-named foreign UDT: got %v, want ErrUDTTypeMismatch", err)
	}

	got, err := env.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := got.UserDefinedTypeIdentity()
	if err != nil || identity != "ModuleA.Record" {
		t.Fatalf("stored identity = %q, err = %v; want ModuleA.Record", identity, err)
	}
}

func TestEnvironmentTypedUDTRejectsIdentitylessHostValue(t *testing.T) {
	env := NewEnvironment()
	initial := runtime.UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]runtime.Variant{})
	if err := env.DeclareUserDefinedType("item", initial, "Record", "ModuleA.Record", false); err != nil {
		t.Fatal(err)
	}

	hostValue := runtime.UserDefinedValue("Record", map[string]runtime.Variant{})
	if err := env.Assign("item", hostValue, ast.LetAssignment); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign identity-less host UDT: got %v, want ErrUDTTypeMismatch", err)
	}
}

func TestEnvironmentDeclareUserDefinedTypeRequiresIdentity(t *testing.T) {
	env := NewEnvironment()
	value := runtime.UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]runtime.Variant{})
	if err := env.DeclareUserDefinedType("item", value, "Record", "", false); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("declare UDT without identity: got %v, want ErrUDTTypeMismatch", err)
	}
}
