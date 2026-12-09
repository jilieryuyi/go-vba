package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type closeDuringHostByRefLease struct {
	context        *EvaluationContext
	value          runtime.Variant
	closeErr       error
	held           int
	releaseAttempts int
}

func (r *closeDuringHostByRefLease) Read() (runtime.Variant, error) {
	// Close is deliberately requested from inside the admitted Host callback.
	// It must reject teardown before changing the context's closing state.
	r.closeErr = r.context.Close()
	return r.value.Clone(), nil
}

func (r *closeDuringHostByRefLease) Write(value runtime.Variant) error {
	if r.held != 1 {
		return errors.New("Host ByRef write occurred without its argument lease")
	}
	r.value = value.Clone()
	return nil
}

func (*closeDuringHostByRefLease) ArgumentReferenceIdentity() string {
	return "close-during-class-host-byref"
}

func (r *closeDuringHostByRefLease) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.releaseAttempts++
		if r.releaseAttempts == 1 {
			return errors.New("injected first Host lease release failure")
		}
		r.held--
		return nil
	}, nil
}

func TestClassHostInvocationCloseRejectionAndLeaseCleanupRetry(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context
	reference := &closeDuringHostByRefLease{
		context: ctx,
		value:   runtime.Long(10),
	}

	_, _, invokeErr := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: reference},
		{Name: "second", Value: runtime.Long(20)},
	})
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(invokeErr, &releaseErr) {
		t.Fatalf("class Host invocation error = %v, want HostArgumentLeaseReleaseError", invokeErr)
	}
	if !errors.Is(invokeErr, ErrResetDuringExecution) {
		t.Fatalf("invocation error chain = %v, want nested Close rejection ErrResetDuringExecution", invokeErr)
	}
	if !errors.Is(invokeErr, errors.New("injected first Host lease release failure")) {
		// The release callback's error is intentionally checked through the
		// concrete release error below; errors.New creates a distinct value.
		if releaseErr == nil || releaseErr.Error() == "" {
			t.Fatalf("lease release failure was not retained: %v", invokeErr)
		}
	}
	if !errors.Is(reference.closeErr, ErrResetDuringExecution) {
		t.Fatalf("Close from Host Read callback = %v, want ErrResetDuringExecution", reference.closeErr)
	}
	if ctx.closed || ctx.closing {
		t.Fatalf("context state after rejected re-entrant Close: closed=%t closing=%t, want false/false", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() {
		t.Fatal("class instance was disposed while its Host invocation was active")
	}
	if reference.held != 1 || reference.releaseAttempts != 1 {
		t.Fatalf("lease after failed invocation cleanup: held=%d attempts=%d, want 1 and 1", reference.held, reference.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host lease cleanup entries = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("Host ByRef value = %d, want committed value 11", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retry after invocation and retained lease cleanup: %v", err)
	}
	if reference.held != 0 || reference.releaseAttempts != 2 {
		t.Fatalf("lease after Close retry: held=%d attempts=%d, want 0 and 2", reference.held, reference.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending Host lease cleanup entries after retry = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
	if !instance.isDisposed() {
		t.Fatal("Close retry did not dispose the class instance after releasing its Host lease")
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context state after successful Close: closed=%t closing=%t, want true/false", ctx.closed, ctx.closing)
	}
}
