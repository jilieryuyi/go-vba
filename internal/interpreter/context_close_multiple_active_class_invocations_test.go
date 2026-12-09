package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseWaitsForEveryActiveClassInvocationLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseMultipleActiveInvocations",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseMultipleActiveInvocations"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	// Model two independently admitted calls on the same instance. Teardown
	// must retain the instance until the final lease has been released.
	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("begin first invocation: %v", err)
	}
	if err := instance.beginInvocation(); err != nil {
		instance.endInvocation()
		t.Fatalf("begin second invocation: %v", err)
	}

	assertBlocked := func(stage string) {
		t.Helper()
		closeErr := ctx.Close()
		if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
			!errors.Is(closeErr, ErrClassInstanceInvocationsInProgress) {
			t.Fatalf("%s Close = %v, want pending cleanup and active invocation errors", stage, closeErr)
		}
		if ctx.closed || !ctx.closing {
			t.Fatalf("%s context state: closed=%t closing=%t, want false/true", stage, ctx.closed, ctx.closing)
		}
		if instance.isDisposed() {
			t.Fatalf("%s Close disposed an instance with an outstanding invocation lease", stage)
		}
		if got := ctx.classInstanceCount(); got != 1 {
			t.Fatalf("%s registered class instances = %d, want 1", stage, got)
		}
		if err := ctx.ensureOpen(); !errors.Is(err, ErrEvaluationContextClosed) {
			t.Fatalf("%s context admission = %v, want ErrEvaluationContextClosed", stage, err)
		}
	}

	assertBlocked("both leases active")

	instance.endInvocation()
	assertBlocked("one lease remaining")

	instance.endInvocation()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after final invocation exits: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("final context state: closed=%t closing=%t, want true/false", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after successful Close = %d, want 0", got)
	}
	if !instance.isDisposed() {
		t.Fatal("instance was not disposed after the final invocation lease exited")
	}
}
