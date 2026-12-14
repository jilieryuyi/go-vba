package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseRetainsFrameEnqueuedByRootEnvironmentCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lateCalls := 0
	lateFrame := NewEnvironment()
	if err := lateFrame.Declare("late", runtime.ObjectValue(&teardownReentrantObject{calls: &lateCalls}), false); err != nil {
		t.Fatalf("declare late activation object: %v", err)
	}

	if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
		onClose: func() {
			ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, lateFrame)
		},
	}), false); err != nil {
		t.Fatalf("declare root cleanup trigger: %v", err)
	}

	// Root/current environments are closed after the pending-frame phase.
	// A callback here therefore registers work in a phase that has already
	// passed; Close must retain it and leave the context retryable.
	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want deferred teardown obligation", err)
	}
	if lateCalls != 0 {
		t.Fatalf("late activation Release calls during first Close = %d, want 0", lateCalls)
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: pending frames=%d closed=%v closing=%v",
			len(ctx.pendingFrameCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain late activation: %v", err)
	}
	if lateCalls != 1 || len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: late Releases=%d pending frames=%d closed=%v",
			lateCalls, len(ctx.pendingFrameCleanup), ctx.closed)
	}
}

func TestEvaluationContextCloseRetainsEarlierPhaseObligationsEnqueuedByRootCleanup(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, *int)
		pending func(*EvaluationContext) int
	}{
		{
			name: "Host lease",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error {
					(*calls)++
					return nil
				}))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingHostLeaseCleanup) },
		},
		{
			name: "enumerator",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error {
					(*calls)++
					return nil
				}))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingEnumeratorCleanup) },
		},
		{
			name: "rejected transaction",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
					(*calls)++
					return nil
				}))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingTransactionCleanup) },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			cleanupCalls := 0
			if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
				onClose: func() { test.enqueue(ctx, &cleanupCalls) },
			}), false); err != nil {
				t.Fatalf("declare root cleanup trigger: %v", err)
			}

			// Root environment cleanup runs after these queues have already
			// been drained. The newly registered obligation must survive the
			// first Close and execute on a later retry, never inline.
			err := ctx.Close()
			if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
				t.Fatalf("first Close error = %v, want deferred teardown obligation", err)
			}
			if got := test.pending(ctx); got != 1 {
				t.Fatalf("pending obligations after first Close = %d, want 1", got)
			}
			if cleanupCalls != 0 || ctx.closed || !ctx.closing {
				t.Fatalf("after first Close: cleanup calls=%d closed=%v closing=%v",
					cleanupCalls, ctx.closed, ctx.closing)
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("second Close should drain deferred obligation: %v", err)
			}
			if cleanupCalls != 1 || test.pending(ctx) != 0 || !ctx.closed {
				t.Fatalf("after retry: cleanup calls=%d pending=%d closed=%v",
					cleanupCalls, test.pending(ctx), ctx.closed)
			}
		})
	}
}

func TestEvaluationContextCloseRetainsVariantAndLValueObligationsEnqueuedByRootCleanup(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, *int)
		pending func(*EvaluationContext) int
	}{
		{
			name: "Variant",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
					ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{calls: calls})))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingVariantCleanup) },
		},
		{
			name: "persistent LValue",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup,
					ctx.trackLValueCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{calls: calls})))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingLValueCleanup) },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			cleanupCalls := 0
			if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
				onClose: func() { test.enqueue(ctx, &cleanupCalls) },
			}), false); err != nil {
				t.Fatalf("declare root cleanup trigger: %v", err)
			}

			err := ctx.Close()
			if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
				t.Fatalf("first Close error = %v, want deferred cleanup obligation", err)
			}
			if cleanupCalls != 0 || test.pending(ctx) != 1 || ctx.closed || !ctx.closing {
				t.Fatalf("after first Close: calls=%d pending=%d closed=%v closing=%v",
					cleanupCalls, test.pending(ctx), ctx.closed, ctx.closing)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
			if cleanupCalls != 1 || test.pending(ctx) != 0 || !ctx.closed {
				t.Fatalf("after retry: calls=%d pending=%d closed=%v",
					cleanupCalls, test.pending(ctx), ctx.closed)
			}
		})
	}
}

type lateCloneCleanupObject struct {
	calls int
}

func (o *lateCloneCleanupObject) Close() error {
	o.calls++
	if o.calls == 1 {
		return errors.New("injected partial clone cleanup failure")
	}
	return nil
}

type lateCloneCleanupSource struct {
	partial runtime.Object
	cloneErr error
}

func (s *lateCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return s.partial, s.cloneErr
}

func TestEvaluationContextCloseRetainsCloneCleanupEnqueuedByRootCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	partial := &lateCloneCleanupObject{}
	cloneFailure := errors.New("injected partial clone failure")
	if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
		onClose: func() {
			_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&lateCloneCleanupSource{
				partial: partial,
				cloneErr: cloneFailure,
			}))
			var pending *runtime.PendingObjectReferenceCleanup
			if !errors.As(cloneErr, &pending) {
				t.Errorf("clone error = %v, want PendingObjectReferenceCleanup", cloneErr)
				return
			}
			ctx.retainPendingCloneCleanup(pending)
		},
	}), false); err != nil {
		t.Fatalf("declare root cleanup trigger: %v", err)
	}

	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want deferred clone cleanup obligation", err)
	}
	if partial.calls != 1 || len(ctx.pendingCloneCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: partial releases=%d pending=%d closed=%v closing=%v",
			partial.calls, len(ctx.pendingCloneCleanup), ctx.closed, ctx.closing)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry clone cleanup: %v", err)
	}
	if partial.calls != 2 || len(ctx.pendingCloneCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: partial releases=%d pending=%d closed=%v",
			partial.calls, len(ctx.pendingCloneCleanup), ctx.closed)
	}
}

