package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A declared Optional Variant default is a local callee value even when the
// parameter is ByRef. A supplied argument must retain normal ByRef aliasing.
func TestPropertyLetOptionalByRefVariantDefaultIsLocalAndSuppliedValueAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalByRefVariantDefaultPropertyLet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("index = index + 1\nmCaptured = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Captured",
				ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantDefaultPropertyLet"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value = 1")); err != nil {
		t.Fatalf("invoke Property Let with omitted Optional Variant default: %v", err)
	}
	mCaptured, err := ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 11 {
		t.Fatalf("mCaptured omitted default = %v (%v), want 11", mCaptured, convErr)
	}
	caller, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 20 {
		t.Fatalf("caller index after omitted default = %v (%v), want unchanged 20", caller, convErr)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value(index:=indexValue) = 1")); err != nil {
		t.Fatalf("invoke Property Let with supplied Optional ByRef Variant: %v", err)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 21 {
		t.Fatalf("caller index after supplied ByRef = %v (%v), want 21", caller, convErr)
	}
	mCaptured, err = ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 21 {
		t.Fatalf("mCaptured supplied ByRef value = %v (%v), want 21", mCaptured, convErr)
	}
}
