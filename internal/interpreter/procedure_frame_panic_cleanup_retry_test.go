package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestProcedureFrameCleanupFailureDuringPanicIsRetriedByContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("simulated host panic with Release failure")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "ProcedurePanicCleanupRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InvokePanic",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("PanicNow()"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &environmentOwnedObjectState{failNext: 2}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.Evaluate(parseExpressionForContext("InvokePanic(sourceObject)"))
	}()
	if recovered != "simulated host panic with Release failure" {
		t.Fatalf("recovered panic = %#v, want original host panic", recovered)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("retained activation cleanup scopes = %d, want 1", len(ctx.pendingFrameCleanup))
	}
	if state.releases != 0 {
		t.Fatalf("successful Releases before retry = %d, want 0 because the only activation Release failed", state.releases)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame state leaked after panic: callDepth=%d executeDepth=%d callStack=%d",
			ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}

	// Context teardown retries the retained activation before releasing its
	// parent environment. The original panic has already propagated unchanged.
	if err := ctx.Close(); err == nil {
		t.Fatal("first context Close should report the second transient activation Release failure")
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activation cleanup scopes after failed Close = %d, want 1", len(ctx.pendingFrameCleanup))
	}
	if state.releases != 1 {
		t.Fatalf("successful Releases after first context Close = %d, want 1 (caller reference only)", state.releases)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close should complete retained activation cleanup: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("pending activation cleanup scopes after final Close = %d, want 0", len(ctx.pendingFrameCleanup))
	}
	if state.releases != 2 {
		t.Fatalf("final Release count = %d, want activation + caller references (2)", state.releases)
	}
}
