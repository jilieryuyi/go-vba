package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseRetainsClassWhileInvocationLeaseIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseActiveInvocation",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			procedure("Hold", ast.SubProcedure, nil, nil, ""),
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseActiveInvocation"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("begin active invocation: %v", err)
	}
	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(closeErr, ErrClassInstanceInvocationsInProgress) {
		instance.endInvocation()
		t.Fatalf("Close with active invocation = %v, want class cleanup pending and active invocation errors", closeErr)
	}
	if ctx.closed || !ctx.closing {
		instance.endInvocation()
		t.Fatalf("context state after blocked close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() {
		instance.endInvocation()
		t.Fatal("Close disposed a class instance while an invocation lease was active")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		instance.endInvocation()
		t.Fatalf("registered class instances after blocked close = %d, want 1", got)
	}
	if err := ctx.ensureOpen(); !errors.Is(err, ErrEvaluationContextClosed) {
		instance.endInvocation()
		t.Fatalf("context admission after teardown began = %v, want ErrEvaluationContextClosed", err)
	}

	instance.endInvocation()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retry after invocation exits: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context state after successful retry: closed=%t closing=%t, want true/false", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after successful Close = %d, want 0", got)
	}
}
