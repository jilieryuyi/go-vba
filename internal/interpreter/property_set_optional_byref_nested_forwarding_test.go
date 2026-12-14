package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Property Set index forwarding must keep omitted defaults local while a
// supplied ByRef variable remains connected to caller storage.
func TestPropertySetOptionalByRefDefaultNestedForwardingRespectsStorageBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "OptionalSetNestedByRefForwarding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Advance",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("target = target + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Advance index\nmCaptured = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Captured", ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatalf("register class: %v", err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalSetNestedByRefForwarding"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("callerIndex", runtime.Long(30)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Child = child")); err != nil { t.Fatalf("set with omitted default: %v", err) }
	mCaptured, err := ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil { t.Fatal(err) }
	if got, e := mCaptured.Int64(); e != nil || got != 11 { t.Fatalf("mCaptured omitted default = %v (%v), want 11", mCaptured, e) }
	caller, err := ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil { t.Fatal(err) }
	if got, e := caller.Int64(); e != nil || got != 30 { t.Fatalf("callerIndex = %v (%v), want 30", caller, e) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Child(index:=callerIndex) = child")); err != nil {
		t.Fatalf("set with supplied ByRef variable: %v", err)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil { t.Fatal(err) }
	if got, e := caller.Int64(); e != nil || got != 31 { t.Fatalf("callerIndex after supplied forwarding = %v (%v), want 31", caller, e) }
	mCaptured, err = ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil { t.Fatal(err) }
	if got, e := mCaptured.Int64(); e != nil || got != 31 { t.Fatalf("mCaptured supplied value = %v (%v), want 31", mCaptured, e) }
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
