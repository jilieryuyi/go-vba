package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextRejectsHostByRefCompensationRetryBetweenCloseAttempts(t *testing.T) {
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

	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("RetryHostByRefCompensations between Close attempts = %v, want ErrEvaluationContextClosed", err)
	}
	if calls != 1 {
		t.Fatalf("cleanup calls after rejected compensation retry = %d, want 1", calls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if calls != 2 {
		t.Fatalf("cleanup calls after Close retry = %d, want 2", calls)
	}
}
