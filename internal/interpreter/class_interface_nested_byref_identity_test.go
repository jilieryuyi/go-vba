package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Different interface projections of one object must retain object identity
// when both references are forwarded through a second ByRef call frame.
func TestDifferentInterfaceViewsRetainIdentityThroughNestedByRefForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	leftContract := &ast.Module{Name: "INestedLeftView", Kind: ast.ClassModule}
	rightContract := &ast.Module{Name: "INestedRightView", Kind: ast.ClassModule}
	shared := &ast.Module{
		Name: "NestedSharedViewObject", Kind: ast.ClassModule,
		Implements: []string{"INestedLeftView", "INestedRightView"},
	}
	helper := &ast.Module{
		Name: "NestedInterfaceViewHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "AssertSameObject",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "INestedLeftView", IsObject: true}, Passing: ast.ByRef},
					{Name: "right", Type: &ast.TypeReference{Name: "INestedRightView", IsObject: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"If left Is right Then\n" +
						"    Set left = right\n" +
						"Else\n" +
						"    Set left = Nothing\n" +
						"End If",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ForwardViews",
				Parameters: []*ast.Parameter{
					{Name: "firstView", Type: &ast.TypeReference{Name: "INestedLeftView", IsObject: true}, Passing: ast.ByRef},
					{Name: "secondView", Type: &ast.TypeReference{Name: "INestedRightView", IsObject: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("AssertSameObject firstView, secondView"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{leftContract, rightContract, shared}); err != nil {
		t.Fatalf("register interface classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim left As INestedLeftView\n" +
			"Dim right As INestedRightView\n" +
			"Set left = New NestedSharedViewObject\n" +
			"Set right = left",
	)); err != nil {
		t.Fatalf("initialize interface views: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardViews left, right")); err != nil {
		t.Fatalf("forward distinct interface views through nested ByRef call: %v", err)
	}
	left, err := ctx.Evaluate(parseExpressionForContext("left"))
	if err != nil {
		t.Fatalf("read left view: %v", err)
	}
	right, err := ctx.Evaluate(parseExpressionForContext("right"))
	if err != nil {
		t.Fatalf("read right view: %v", err)
	}
	leftObject, err := left.Object()
	if err != nil {
		t.Fatal(err)
	}
	rightObject, err := right.Object()
	if err != nil {
		t.Fatal(err)
	}
	if identityOf(t, leftObject) != identityOf(t, rightObject) {
		t.Fatalf("nested forwarding changed object identity: %q != %q", identityOf(t, leftObject), identityOf(t, rightObject))
	}
}
