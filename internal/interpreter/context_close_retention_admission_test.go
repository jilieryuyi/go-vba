package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextRejectsCleanupRetentionBetweenFailedCloseAttempts(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseErr := errors.New("transient transaction cleanup failure")
	originalCalls := 0
	newCalls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		originalCalls++
		if originalCalls == 1 {
			return releaseErr
		}
		return nil
	}); err != nil {
		t.Fatalf("retain original cleanup: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, releaseErr) {
		t.Fatalf("first Context.Close = %v, want original cleanup failure", err)
	}
	if !ctx.closingState.Load() || ctx.closedState.Load() || ctx.closeActive.Load() {
		t.Fatalf("state between Close attempts: closing=%t closed=%t active=%t, want true/false/false",
			ctx.closingState.Load(), ctx.closedState.Load(), ctx.closeActive.Load())
	}

	err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		newCalls++
		return nil
	})
	if !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("retention between Close attempts = %v, want ErrEvaluationContextClosed", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if originalCalls != 2 {
		t.Fatalf("original cleanup calls = %d, want 2 (one failure and one retry)", originalCalls)
	}
	if newCalls != 0 {
		t.Fatalf("late cleanup calls = %d, want 0; rejected work must remain caller-owned", newCalls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() {
		t.Fatalf("final state: closing=%t closed=%t, want false/true",
			ctx.closingState.Load(), ctx.closedState.Load())
	}
}
