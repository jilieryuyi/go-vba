package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextCloseRetainsClassWhileWithEventsBindingPreparationIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordWithEventsBindingTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseWithEventsBindingProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordWithEventsBindingTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseWithEventsBindingProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	releaseBinding, err := instance.beginWithEventsBinding("source")
	if err != nil {
		t.Fatalf("begin WithEvents binding reservation: %v", err)
	}
	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(closeErr, ErrClassInstanceDisposalInProgress) {
		releaseBinding()
		t.Fatalf("Context.Close during WithEvents binding preparation = %v, want cleanup-pending and disposal-in-progress errors", closeErr)
	}
	if ctx.closed || !ctx.closing {
		releaseBinding()
		t.Fatalf("context state after blocked Close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() || instance.fields == nil {
		releaseBinding()
		t.Fatal("Context.Close disposed the instance while WithEvents subscription preparation was active")
	}
	if terminateCalls != 0 {
		releaseBinding()
		t.Fatalf("Class_Terminate calls during binding preparation = %d, want 0", terminateCalls)
	}
	instance.withEventsMu.Lock()
	pins := instance.withEventsCommits
	instance.withEventsMu.Unlock()
	if pins != 1 {
		releaseBinding()
		t.Fatalf("WithEvents lifecycle pins during preparation = %d, want 1", pins)
	}
	if err := instance.beginInvocation(); !errors.Is(err, ErrObjectDisposed) {
		releaseBinding()
		t.Fatalf("new external invocation after Context.Close began = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.beginWithEventsBinding("another-source"); !errors.Is(err, ErrObjectDisposed) {
		releaseBinding()
		t.Fatalf("new WithEvents binding after Context.Close began = %v, want ErrObjectDisposed", err)
	}

	releaseBinding()
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after binding preparation drains: %v", err)
	}
	if !ctx.closed || !ctx.closedState.Load() || ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final context/class state: contextClosed=%v atomicClosed=%v registered=%d disposed=%v, want true/true/0/true",
			ctx.closed, ctx.closedState.Load(), ctx.classInstanceCount(), instance.isDisposed())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after final Context.Close = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Context.Close = %d, want 1", terminateCalls)
	}
}
