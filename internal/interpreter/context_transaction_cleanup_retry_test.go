package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Rejected-Begin transaction cleanup callbacks may enqueue additional work
// while Close is draining a detached batch. Failed older obligations must
// remain ahead of newly registered work on the next Close attempt.
func TestEvaluationContextCloseRetriesRejectedTransactionCleanupBeforeReentrantWork(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	primaryFailure := errors.New("partial Begin handle still busy")
	oldCalls := 0
	newCalls := 0
	registered := false

	ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, func() error {
		oldCalls++
		if !registered {
			registered = true
			ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, func() error {
				newCalls++
				return nil
			})
		}
		if oldCalls == 1 {
			return primaryFailure
		}
		return nil
	})

	err := ctx.Close()
	if !errors.Is(err, primaryFailure) {
		t.Fatalf("first Close error = %v, want original rejected-Begin cleanup failure", err)
	}
	if oldCalls != 1 || newCalls != 0 {
		t.Fatalf("first Close calls old/new = %d/%d, want 1/0", oldCalls, newCalls)
	}
	if len(ctx.pendingTransactionCleanup) != 2 || ctx.closed || !ctx.closing {
		t.Fatalf("first Close state: pending=%d closed=%v closing=%v",
			len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if oldCalls != 2 || newCalls != 1 {
		t.Fatalf("retry calls old/new = %d/%d, want 2/1", oldCalls, newCalls)
	}
	if len(ctx.pendingTransactionCleanup) != 0 || !ctx.closed || ctx.closing {
		t.Fatalf("final Close state: pending=%d closed=%v closing=%v",
			len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}
}
