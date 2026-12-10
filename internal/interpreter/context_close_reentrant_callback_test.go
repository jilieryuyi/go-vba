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
