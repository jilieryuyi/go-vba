package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestNothingClearsInterfaceArrayElementThroughByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IClearable", Kind: ast.ClassModule}
	implementation := &ast.Module{
		Name: "ClearableObject",
		Kind: ast.ClassModule,
		Implements: []string{"IClearable"},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, implementation}); err != nil {
		t.Fatalf("register interface and implementation: %v", err)
	}

	clearProcedure := &ast.Module{
		Name: "InterfaceClearHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearReference",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "IClearable", IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = Nothing"),
			},
		},
	}
	if err := ctx.RegisterModule(clearProcedure); err != nil {
		t.Fatalf("register clear helper: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim current As IClearable
Dim readers(0 To 0) As IClearable
Set current = New ClearableObject
Set readers(0) = current
`)); err != nil {
		t.Fatalf("initialize interface references: %v", err)
	}

	assertNothing := func(expression string, wantNothing bool) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", expression, err)
		}
		if value.Kind() != runtime.BooleanKind {
			t.Fatalf("%s returned %s, want Boolean", expression, value.Kind())
		}
		got, err := value.Bool()
		if err != nil || got != wantNothing {
			t.Fatalf("%s = %v, %v; want %v", expression, got, err, wantNothing)
		}
	}
	assertNothing("current Is Nothing", false)
	assertNothing("readers(0) Is Nothing", false)

	if err := ctx.Execute(parseStatementsForContext("ClearReference readers(0)")); err != nil {
		t.Fatalf("clear interface array element through ByRef: %v", err)
	}
	assertNothing("readers(0) Is Nothing", true)
	assertNothing("current Is Nothing", false)

	if err := ctx.Execute(parseStatementsForContext("ClearReference current")); err != nil {
		t.Fatalf("clear scalar interface variable through ByRef: %v", err)
	}
	assertNothing("current Is Nothing", true)

	value, err := ctx.Evaluate(parseExpressionForContext("readers(0)"))
	if err != nil {
		t.Fatalf("read cleared interface array element: %v", err)
	}
	if value.Kind() != runtime.NothingKind {
		t.Fatalf("cleared interface array element kind = %s, want Nothing", value.Kind())
	}
}

func TestRejectedNothingReplacementDoesNotMutateUnrelatedTypedArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IStableReference", Kind: ast.ClassModule}
	implementation := &ast.Module{
		Name: "StableReferenceObject",
		Kind: ast.ClassModule,
		Implements: []string{"IStableReference"},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, implementation}); err != nil {
		t.Fatalf("register interface and implementation: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim refs(0 To 0) As IStableReference
Set refs(0) = New StableReferenceObject
`)); err != nil {
		t.Fatalf("initialize interface array: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set refs(0) = Nothing")); err != nil {
		t.Fatalf("assign Nothing to interface array element: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("refs(0) Is Nothing"))
	if err != nil {
		t.Fatalf("compare cleared interface element: %v", err)
	}
	got, err := value.Bool()
	if err != nil || !got {
		t.Fatalf("refs(0) Is Nothing = %v, %v; want true", got, err)
	}
}
