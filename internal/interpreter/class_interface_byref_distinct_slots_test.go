package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Two independently stored interface views can identify the same object with
// VBA's Is operator, while ByRef replacement of one variable must not rebind
// the other variable.
func TestDistinctInterfaceByRefSlotsShareObjectIdentityNotStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	leftContract := &ast.Module{Name: "ILeftAliasView", Kind: ast.ClassModule}
	rightContract := &ast.Module{Name: "IRightAliasView", Kind: ast.ClassModule}
	shared := &ast.Module{
		Name: "SharedAliasViewObject", Kind: ast.ClassModule,
		Implements: []string{"ILeftAliasView", "IRightAliasView"},
	}
	replacement := &ast.Module{
		Name: "ReplacementLeftAliasView", Kind: ast.ClassModule,
		Implements: []string{"ILeftAliasView"},
	}
	helper := &ast.Module{
		Name: "DistinctInterfaceByRefHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceLeftWhenSameObject",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "ILeftAliasView", IsObject: true}, Passing: ast.ByRef},
					{Name: "right", Type: &ast.TypeReference{Name: "IRightAliasView", IsObject: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"If left Is right Then\n" +
						"    Set left = New ReplacementLeftAliasView\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{leftContract, rightContract, shared, replacement}); err != nil {
		t.Fatalf("register interface classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim left As ILeftAliasView\n" +
			"Dim right As IRightAliasView\n" +
			"Set left = New SharedAliasViewObject\n" +
			"Set right = left",
	)); err != nil {
		t.Fatalf("initialize distinct interface variables: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReplaceLeftWhenSameObject left, right")); err != nil {
		t.Fatalf("invoke ByRef replacement: %v", err)
	}
	left, err := ctx.Evaluate(parseExpressionForContext("left"))
	if err != nil {
		t.Fatalf("read left reference: %v", err)
	}
	right, err := ctx.Evaluate(parseExpressionForContext("right"))
	if err != nil {
		t.Fatalf("read right reference: %v", err)
	}
	leftObject, err := left.Object()
	if err != nil {
		t.Fatalf("read left object: %v", err)
	}
	rightObject, err := right.Object()
	if err != nil {
		t.Fatalf("read right object: %v", err)
	}
	if objectTypeName(t, leftObject) != "ReplacementLeftAliasView" {
		t.Fatalf("left reference = %q, want replacement", objectTypeName(t, leftObject))
	}
	if objectTypeName(t, rightObject) != "SharedAliasViewObject" {
		t.Fatalf("right reference = %q, want original shared object", objectTypeName(t, rightObject))
	}
	if identityOf(t, leftObject) == identityOf(t, rightObject) {
		t.Fatal("replacing one ByRef slot unexpectedly rebound the independent interface variable")
	}
	if right.Kind() != runtime.ObjectKind {
		t.Fatalf("right kind = %s, want Object", right.Kind())
	}
}
