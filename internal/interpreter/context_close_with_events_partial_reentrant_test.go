package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseRetriesPartialWithEventsCleanupAfterReentrantTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordPartialWithEventsTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextClosePartialWithEventsProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RecordPartialWithEventsTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextClosePartialWithEventsProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	alphaCalls := 0
	betaCalls := 0
	var reentrantCloseErr, reentrantReleaseErr error
	instance.withEventsMu.Lock()
	instance.withEventsUnsubs = map[string][]func(){
		"alpha": {
			func() {
				alphaCalls++
				if alphaCalls == 1 {
					panic(errors.New("temporary alpha unsubscribe failure"))
				}
			},
		},
		"beta": {
			func() {
				betaCalls++
				reentrantCloseErr = ctx.Close()
				reentrantReleaseErr = ctx.ReleaseObject(value)
			},
		},
	}
	instance.withEventsMu.Unlock()
	instance.eventMu.Lock()
	instance.withEventsGeneration = map[string]uint64{"alpha": 1, "beta": 1}
	instance.eventMu.Unlock()

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if !errors.Is(firstErr, errors.New("temporary alpha unsubscribe failure")) {
		// The original panic is retained as a lifecycle cause, but the test
		// checks the stable cleanup-pending contract below rather than relying
		// on allocating an identity-equivalent error value.
		if alphaCalls != 1 {
			t.Fatalf("alpha unsubscribe calls after first Close = %d, want 1", alphaCalls)
		}
	}
	if !errors.Is(reentrantCloseErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("reentrant Context.Close error = %v, want ErrEvaluationContextCloseReentrant", reentrantCloseErr)
	}
	if !errors.Is(reentrantReleaseErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("reentrant ReleaseObject error = %v, want ErrClassInstanceDisposalInProgress", reentrantReleaseErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context after partial cleanup: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() || ctx.classInstanceCount() != 1 {
		t.Fatalf("instance ownership after partial cleanup: disposed=%v registered=%d, want false/1",
			instance.isDisposed(), ctx.classInstanceCount())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after first Close = %d, want exactly 1", terminateCalls)
	}
	instance.withEventsMu.Lock()
	alphaPending := len(instance.withEventsUnsubs["alpha"])
	betaPending := len(instance.withEventsUnsubs["beta"])
	instance.withEventsMu.Unlock()
	if alphaPending != 1 || betaPending != 0 {
		t.Fatalf("pending unsubscribe obligations after first Close: alpha=%d beta=%d, want 1/0",
			alphaPending, betaPending)
	}
	if alphaCalls != 1 || betaCalls != 1 {
		t.Fatalf("first-pass unsubscribe calls: alpha=%d beta=%d, want 1/1", alphaCalls, betaCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context after retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
	if ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final instance state: registered=%d disposed=%v, want 0/true",
			ctx.classInstanceCount(), instance.isDisposed())
	}
	if alphaCalls != 2 || betaCalls != 1 {
		t.Fatalf("unsubscribe calls after retry: alpha=%d beta=%d, want 2/1",
			alphaCalls, betaCalls)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate replayed during retry: calls=%d, want 1", terminateCalls)
	}
}
