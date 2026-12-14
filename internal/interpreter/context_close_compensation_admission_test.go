package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextAdmitsHostByRefCompensationRetryBetweenCloseAttempts(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseErr := errors.New("transient transaction cleanup failure")
	calls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			return releaseErr
		}
		return nil
	}); err != nil {
		t.Fatalf("retain cleanup: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, releaseErr) {
		t.Fatalf("first Context.Close = %v, want cleanup failure", err)
	}
	if ctx.closeActive.Load() || !ctx.closingState.Load() {
		t.Fatalf("state between Close attempts: active=%t closing=%t, want false/true",
			ctx.closeActive.Load(), ctx.closingState.Load())
	}

	// A failed Close leaves the context closing but not closed. Host ByRef
	// recovery must stay admissible: Close never retries compensations itself,
	// so this call is the only way to clear the barrier keeping the context
	// from finishing teardown.
	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("RetryHostByRefCompensations between Close attempts = %v, want admission", err)
	}
	if calls != 1 {
		t.Fatalf("cleanup calls after compensation retry = %d, want 1", calls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if calls != 2 {
		t.Fatalf("cleanup calls after Close retry = %d, want 2", calls)
	}
}
