package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextCloseRetainsClassWhileWithEventsCommitIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordWithEventsCommitTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseWithEventsCommitProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordWithEventsCommitTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseWithEventsCommitProbe"))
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
	if err := instance.beginWithEventsCommit(); err != nil {
		releaseBinding()
		t.Fatalf("begin WithEvents commit pin: %v", err)
	}
	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(closeErr, ErrClassInstanceDisposalInProgress) {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("Context.Close during WithEvents commit = %v, want class cleanup pending and disposal-in-progress errors", closeErr)
	}
	if ctx.closed || !ctx.closing {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("context state after blocked Close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() || instance.fields == nil {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatal("Context.Close disposed the instance while a WithEvents commit was active")
	}
	if terminateCalls != 0 {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("Class_Terminate calls during WithEvents commit = %d, want 0", terminateCalls)
	}
	instance.withEventsMu.Lock()
	commits := instance.withEventsCommits
	instance.withEventsMu.Unlock()
	if commits != 2 {
		instance.endWithEventsCommit()
		t.Fatalf("WithEvents commit pins after blocked Close = %d, want 2", commits)
	}
	// A failed Close leaves the context in closing state while the instance's
	// per-attempt disposing flag is reset. That must not reopen external entry.
	if err := instance.beginInvocation(); !errors.Is(err, ErrObjectDisposed) {
		instance.endWithEventsCommit()
		t.Fatalf("new external invocation after Close began = %v, want ErrObjectDisposed", err)
	}
	if err := instance.beginWithEventsCommit(); !errors.Is(err, ErrObjectDisposed) {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("new WithEvents commit after Close began = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.beginWithEventsBinding("another-source"); !errors.Is(err, ErrObjectDisposed) {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("new WithEvents binding after Close began = %v, want ErrObjectDisposed", err)
	}

	instance.endWithEventsCommit()
	releaseBinding()
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after WithEvents commit: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final context/class state: contextClosed=%v registered=%d disposed=%v, want true/0/true",
			ctx.closed, ctx.classInstanceCount(), instance.isDisposed())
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
