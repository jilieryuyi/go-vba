package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

var (
	errClassHostSecondLeaseAcquire = errors.New("injected second Class Host lease acquisition failure")
	errClassHostFirstLeaseRelease  = errors.New("injected first Class Host lease release failure")
)

type classHostPartialAcquireLeaseReference struct {
	identity       string
	value          runtime.Variant
	context        *EvaluationContext
	closeErr       error
	onAcquire      func()
	acquireErr     error
	releaseErr     error
	held           int
	releaseAttempts int
}

func (r *classHostPartialAcquireLeaseReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *classHostPartialAcquireLeaseReference) Write(value runtime.Variant) error {
	if r.held != 1 {
		return errors.New("Class Host ByRef write occurred without its lease")
	}
	r.value = value.Clone()
	return nil
}

func (r *classHostPartialAcquireLeaseReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *classHostPartialAcquireLeaseReference) AcquireArgumentLease() (func() error, error) {
	if r.onAcquire != nil {
		r.onAcquire()
	}
	if r.acquireErr != nil {
		// Return a release callback as well as the acquisition error to model
		// adapters that acquired resources before discovering a later failure.
		r.held++
		return r.release, r.acquireErr
	}
	r.held++
	return r.release, nil
}

func (r *classHostPartialAcquireLeaseReference) release() error {
	r.releaseAttempts++
	if r.releaseErr != nil {
		if r.releaseAttempts == 1 {
			return r.releaseErr
		}
	}
	if r.held > 0 {
		r.held--
	}
	return nil
}

func TestClassHostPartialLeaseAcquisitionRollbackTransfersToContextClose(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context
	first := &classHostPartialAcquireLeaseReference{
		identity: "a-class-first",
		value:    runtime.Long(10),
		releaseErr: errClassHostFirstLeaseRelease,
	}
	partial := &classHostPartialAcquireLeaseReference{
		identity:   "z-class-partial",
		value:      runtime.Long(20),
		acquireErr: errClassHostSecondLeaseAcquire,
		onAcquire: func() {
			partial.closeErr = ctx.Close()
		},
	}
	// Keep the re-entrant Close result on the reference whose acquisition
	// callback initiates it, without changing the public Host reference API.
	first.context = ctx
	partial.context = ctx

	_, _, invokeErr := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: first},
		{Name: "second", Value: runtime.Empty(), Reference: partial},
	})
	var acquireErr *HostArgumentLeaseAcquireError
	if !errors.As(invokeErr, &acquireErr) {
		t.Fatalf("class Host invocation error = %v, want HostArgumentLeaseAcquireError", invokeErr)
	}
	if !errors.Is(invokeErr, errClassHostSecondLeaseAcquire) {
		t.Fatalf("invocation error = %v, want second lease acquisition failure", invokeErr)
	}
	if !errors.Is(invokeErr, errClassHostFirstLeaseRelease) {
		t.Fatalf("invocation error = %v, want first lease rollback failure", invokeErr)
	}
	if !errors.Is(partial.closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(partial.closeErr, ErrClassInstanceInvocationsInProgress) {
		t.Fatalf("re-entrant Close = %v, want cleanup-pending and invocation-in-progress causes", partial.closeErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after rejected re-entrant Close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() {
		t.Fatal("class instance was disposed while partial acquisition was unwinding")
	}
	if first.held != 1 || first.releaseAttempts != 1 {
		t.Fatalf("first lease after failed rollback: held=%d attempts=%d, want 1 and 1", first.held, first.releaseAttempts)
	}
	if partial.held != 0 || partial.releaseAttempts != 1 {
		t.Fatalf("partially acquired second lease after rollback: held=%d attempts=%d, want 0 and 1", partial.held, partial.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host cleanup callbacks = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retry after partial acquisition rollback: %v", err)
	}
	if first.held != 0 || first.releaseAttempts != 2 {
		t.Fatalf("first lease after Close retry: held=%d attempts=%d, want 0 and 2", first.held, first.releaseAttempts)
	}
	if partial.held != 0 || partial.releaseAttempts != 1 {
		t.Fatalf("second lease was unexpectedly released again: held=%d attempts=%d, want 0 and 1", partial.held, partial.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending Host cleanup callbacks after Close retry = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
	if !instance.isDisposed() {
		t.Fatal("Close retry did not dispose the class instance")
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context state after successful Close: closed=%t closing=%t, want true/false", ctx.closed, ctx.closing)
	}
}
