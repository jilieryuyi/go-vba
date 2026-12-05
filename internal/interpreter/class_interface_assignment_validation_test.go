package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// An interface-typed variable must reject an object whose concrete class does
// not implement the declared contract. The failed Set must not overwrite the
// variable's previous object reference.
func TestInterfaceAssignmentRejectsNonImplementingObjectWithoutMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IAssignmentTarget", Kind: ast.ClassModule}
	implementing := &ast.Module{
		Name:       "ValidAssignmentTarget",
		Kind:       ast.ClassModule,
		Implements: []string{"IAssignmentTarget"},
	}
	unrelated := &ast.Module{Name: "UnrelatedAssignmentTarget", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, implementing, unrelated}); err != nil {
		t.Fatalf("register interface assignment fixtures: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext(`
Dim target As IAssignmentTarget
Set target = New ValidAssignmentTarget
`)); err != nil {
		t.Fatalf("initialize interface variable: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("Set target = New UnrelatedAssignmentTarget"))
	if err == nil {
		t.Fatal("assigning a non-implementing object to an interface variable succeeded")
	}

	value, evalErr := ctx.Evaluate(parseExpressionForContext("target"))
	if evalErr != nil {
		t.Fatalf("read interface variable after rejected assignment: %v", evalErr)
	}
	if value.Kind() != runtime.ObjectKind {
		t.Fatalf("interface variable kind after rejected assignment = %v, want Object", value.Kind())
	}
	object, objectErr := value.Object()
	if objectErr != nil {
		t.Fatalf("read retained interface object: %v", objectErr)
	}
	if got := object.VBATypeName(); got != "ValidAssignmentTarget" {
		t.Fatalf("failed assignment mutated interface variable to %q, want ValidAssignmentTarget", got)
	}
}
