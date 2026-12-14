package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Property Get must retain the local-vs-caller storage distinction when an
// Optional ByRef default is forwarded through another ByRef procedure.
func TestPropertyGetOptionalByRefDefaultNestedForwardingRespectsStorageBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "OptionalGetNestedByRefForwarding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Advance",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("target = target + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef}},
				ReturnType: variantType,
				Body: parseStatementsForContext("Advance index\nmCaptured = index\nValue = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Captured", ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatalf("register class: %v", err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalGetNestedByRefForwarding"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("callerIndex", runtime.Long(30)); err != nil { t.Fatal(err) }

	value, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil { t.Fatalf("get with omitted default: %v", err) }
	if got, e := value.Int64(); e != nil || got != 11 { t.Fatalf("omitted result = %v (%v), want 11", value, e) }
	caller, err := ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil { t.Fatal(err) }
	if got, e := caller.Int64(); e != nil || got != 30 { t.Fatalf("callerIndex = %v (%v), want 30", caller, e) }

	value, err = ctx.Evaluate(parseExpressionForContext("item.Value(callerIndex)"))
	if err != nil { t.Fatalf("get with supplied ByRef variable: %v", err) }
	if got, e := value.Int64(); e != nil || got != 31 { t.Fatalf("supplied result = %v (%v), want 31", value, e) }
	caller, err = ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil { t.Fatal(err) }
	if got, e := caller.Int64(); e != nil || got != 31 { t.Fatalf("callerIndex after supplied forwarding = %v (%v), want 31", caller, e) }
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
