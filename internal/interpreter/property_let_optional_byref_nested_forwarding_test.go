package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A defaulted Optional ByRef parameter has local storage, and forwarding it
// through another ByRef procedure must preserve that local boundary. A
// supplied argument, in contrast, must continue to reach caller storage.
func TestPropertyLetOptionalByRefDefaultNestedForwardingRespectsStorageBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalByRefNestedForwarding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Advance",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("target = target + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Advance index\nmCaptured = index"),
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
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefNestedForwarding"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("callerIndex", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value = 1")); err != nil {
		t.Fatalf("invoke with omitted default: %v", err)
	}
	mCaptured, err := ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 11 {
		t.Fatalf("mCaptured omitted default after nested ByRef forwarding = %v (%v), want 11", mCaptured, convErr)
	}
	caller, err := ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 30 {
		t.Fatalf("callerIndex after omitted default forwarding = %v (%v), want unchanged 30", caller, convErr)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value(index:=callerIndex) = 1")); err != nil {
		t.Fatalf("invoke with supplied ByRef variable: %v", err)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 31 {
		t.Fatalf("callerIndex after supplied nested ByRef forwarding = %v (%v), want 31", caller, convErr)
	}
	mCaptured, err = ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 31 {
		t.Fatalf("mCaptured supplied value after nested ByRef forwarding = %v (%v), want 31", mCaptured, convErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
