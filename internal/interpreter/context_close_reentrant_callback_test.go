package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextCloseCallbackReentryDoesNotStealRetryOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	injectedErr := errors.New("injected transaction cleanup failure")
	calls := 0
	var nestedCloseErr error

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			// A Host cleanup callback may call back into its owning Context.
			// The nested Close must be rejected before it can detach the same
			// transaction queue or start a second teardown pass.
			nestedCloseErr = ctx.Close()
			return injectedErr
		}
		return nil
	}); err != nil {
		t.Fatalf("retain transaction cleanup: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, injectedErr) {
		t.Fatalf("first Close error = %v, want injected cleanup failure", firstErr)
	}
	if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
	}
	if calls != 1 {
		t.Fatalf("cleanup callback calls after first Close = %d, want 1", calls)
	}
	if ctx.closedState.Load() || !ctx.closingState.Load() || ctx.closeActive.Load() {
		t.Fatalf("state after failed outer Close: closed=%t closing=%t active=%t, want false/true/false",
			ctx.closedState.Load(), ctx.closingState.Load(), ctx.closeActive.Load())
	}
	if pending := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); pending != 1 {
		t.Fatalf("transaction cleanup tokens after failed Close = %d, want 1", pending)
	}
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("cleanup ledger after failed/reentrant Close: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if calls != 2 {
		t.Fatalf("cleanup callback calls after retry = %d, want 2", calls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() || ctx.closeActive.Load() {
		t.Fatalf("final state: closed=%t closing=%t active=%t, want true/false/false",
			ctx.closedState.Load(), ctx.closingState.Load(), ctx.closeActive.Load())
	}
	if pending := ctx.cleanupDependencies.Pending(); pending != 0 {
		t.Fatalf("pending cleanup tokens after retry = %d, want 0", pending)
	}
}


func TestContextCloseReentrantQueueHandoffRetainsNewObligation(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, func() error)
		pendingCount func(*EvaluationContext) int
	}{
		{
			name: "enumerator",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) {
				ctx.retainPendingEnumeratorCleanup(cleanup)
			},
			pendingCount: func(ctx *EvaluationContext) int { return len(ctx.pendingEnumeratorCleanup) },
		},
		{
			name: "Host lease",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) {
				ctx.retainPendingHostLeaseCleanup(cleanup)
			},
			pendingCount: func(ctx *EvaluationContext) int { return len(ctx.pendingHostLeaseCleanup) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			calls := 0
			var nestedCloseErr error
			var cleanup func() error
			cleanup = func() error {
				calls++
				if calls == 1 {
					nestedCloseErr = ctx.Close()
					// Model a callback that hands a fresh retry obligation back
					// to the same lifecycle owner while the current batch is
					// detached and executing.
					tt.enqueue(ctx, cleanup)
				}
				return nil
			}
			tt.enqueue(ctx, cleanup)

			firstErr := ctx.Close()
			if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
				t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
			}
			if !errors.Is(firstErr, ErrHostCleanupPending) {
				t.Fatalf("first Close error = %v, want ErrHostCleanupPending", firstErr)
			}
			if calls != 1 || tt.pendingCount(ctx) != 1 {
				t.Fatalf("after first Close: callback calls=%d pending entries=%d, want 1/1", calls, tt.pendingCount(ctx))
			}
			if ctx.closed || !ctx.closing {
				t.Fatalf("context after first Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
			}
			if err := ctx.ValidateCleanup(); err != nil {
				t.Fatalf("cleanup ledger after reentrant queue handoff: %v", err)
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("retry Close: %v", err)
			}
			if calls != 2 || tt.pendingCount(ctx) != 0 {
				t.Fatalf("after retry: callback calls=%d pending entries=%d, want 2/0", calls, tt.pendingCount(ctx))
			}
			if !ctx.closed || ctx.closing {
				t.Fatalf("final context state: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
			}
			if err := ctx.ValidateCleanup(); err != nil {
				t.Fatalf("final cleanup ledger: %v", err)
			}
		})
	}
}


func TestContextCloseReentrantCrossQueueHandoffRespectsPhaseOrder(t *testing.T) {
	t.Run("Enumerator hands off to Host lease in a later pass", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		enumeratorCalls, leaseCalls := 0, 0
		var nestedCloseErr error
		ctx.retainPendingEnumeratorCleanup(func() error {
			enumeratorCalls++
			nestedCloseErr = ctx.Close()
			ctx.retainPendingHostLeaseCleanup(func() error {
				leaseCalls++
				return nil
			})
			return nil
		})

		// Close detaches all three pre-class queues before draining any of them,
		// so a callback that registers work for a later sub-phase of the same
		// group is deliberately deferred: this pass already crossed that phase
		// boundary, and running the new obligation here would hide the handoff.
		firstErr := ctx.Close()
		if !errors.Is(firstErr, ErrHostCleanupPending) {
			t.Fatalf("first Close error = %v, want ErrHostCleanupPending for the deferred Host lease", firstErr)
		}
		if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
			t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
		}
		if enumeratorCalls != 1 || leaseCalls != 0 || ctx.closed {
			t.Fatalf("after first Close: enumerator=%d lease=%d closed=%v, want 1/0/false",
				enumeratorCalls, leaseCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("cleanup ledger after cross-queue handoff: %v", err)
		}

		if err := ctx.Close(); err != nil {
			t.Fatalf("second Close should drain the handed-off Host lease: %v", err)
		}
		if enumeratorCalls != 1 || leaseCalls != 1 || !ctx.closed {
			t.Fatalf("callbacks enumerator=%d lease=%d closed=%v, want 1/1/true",
				enumeratorCalls, leaseCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("final cleanup ledger: %v", err)
		}
	})

	t.Run("Host lease hands back to earlier Enumerator phase", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		leaseCalls, enumeratorCalls := 0, 0
		var nestedCloseErr error
		ctx.retainPendingHostLeaseCleanup(func() error {
			leaseCalls++
			nestedCloseErr = ctx.Close()
			ctx.retainPendingEnumeratorCleanup(func() error {
				enumeratorCalls++
				return nil
			})
			return nil
		})

		firstErr := ctx.Close()
		if !errors.Is(firstErr, ErrHostCleanupPending) {
			t.Fatalf("first Close error = %v, want ErrHostCleanupPending", firstErr)
		}
		if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
			t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
		}
		if leaseCalls != 1 || enumeratorCalls != 0 || ctx.closed {
			t.Fatalf("after first Close: lease=%d enumerator=%d closed=%v, want 1/0/false",
				leaseCalls, enumeratorCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("cleanup ledger after cross-queue handoff: %v", err)
		}

		if err := ctx.Close(); err != nil {
			t.Fatalf("retry Close: %v", err)
		}
		if leaseCalls != 1 || enumeratorCalls != 1 || !ctx.closed {
			t.Fatalf("after retry: lease=%d enumerator=%d closed=%v, want 1/1/true",
				leaseCalls, enumeratorCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("final cleanup ledger: %v", err)
		}
	})
}


func TestContextCloseSkipsQueueEntryCompletedByExternalOwner(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, func() error) error
		queue func(*EvaluationContext) []trackedCleanupObligation
	}{
		{
			name: "Enumerator",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) error {
				ctx.retainPendingEnumeratorCleanup(cleanup)
				return nil
			},
			queue: func(ctx *EvaluationContext) []trackedCleanupObligation { return ctx.pendingEnumeratorCleanup },
		},
		{
			name: "Host Lease",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) error {
				ctx.retainPendingHostLeaseCleanup(cleanup)
				return nil
			},
			queue: func(ctx *EvaluationContext) []trackedCleanupObligation { return ctx.pendingHostLeaseCleanup },
		},
		{
			name: "Host transaction",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) error {
				return ctx.RetainHostArgumentTransactionCleanup(cleanup)
			},
			queue: func(ctx *EvaluationContext) []trackedCleanupObligation { return ctx.pendingTransactionCleanup },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			releases := 0
			release := func() error {
				releases++
				return nil
			}
			if err := tt.enqueue(ctx, release); err != nil {
				t.Fatalf("enqueue cleanup: %v", err)
			}
			entries := tt.queue(ctx)
			if len(entries) != 1 || entries[0].token == nil {
				t.Fatalf("queued entries = %d, token=%v; want one tracked entry", len(entries), len(entries) == 1 && entries[0].token != nil)
			}

			// Simulate an adapter/secondary owner finishing the shared release
			// while the original Context queue entry is still outstanding.
			if err := release(); err != nil {
				t.Fatalf("external owner release: %v", err)
			}
			if !entries[0].token.Complete() {
				t.Fatal("external owner could not complete the shared cleanup token")
			}
			if !entries[0].token.IsCompleted() {
				t.Fatal("completed token was not observable as completed")
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("Close should discard stale completed queue entry: %v", err)
			}
			if releases != 1 {
				t.Fatalf("release callback calls = %d, want exactly 1", releases)
			}
			if len(tt.queue(ctx)) != 0 || !ctx.closed {
				t.Fatalf("final queue length=%d closed=%v, want 0/true", len(tt.queue(ctx)), ctx.closed)
			}
			if pending := ctx.cleanupDependencies.Pending(); pending != 0 {
				t.Fatalf("pending cleanup tokens = %d, want 0", pending)
			}
			if err := ctx.ValidateCleanup(); err != nil {
				t.Fatalf("final cleanup validation: %v", err)
			}
		})
	}
}
