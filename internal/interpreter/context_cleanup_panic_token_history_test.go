package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestTrackedCleanupObligationRecordsPanicAndCompletesSameTokenOnRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	panicValue := errors.New("injected cleanup panic")
	attempts := 0

	cleanup := ctx.trackCleanupObligation("test:panic-retry", func() error {
		attempts++
		if attempts == 1 {
			panic(panicValue)
		}
		return nil
	})

	before := ctx.cleanupDependencies.PendingTokens()
	if len(before) != 1 || before[0].Owner != "test:panic-retry" {
		t.Fatalf("initial token snapshot = %#v, want one token owned by test:panic-retry", before)
	}
	tokenID := before[0].ID

	firstErr := cleanup()
	if firstErr == nil || !strings.Contains(firstErr.Error(), panicValue.Error()) {
		t.Fatalf("first cleanup error = %v, want recovered panic containing %q", firstErr, panicValue)
	}
	afterPanic := ctx.cleanupDependencies.PendingTokens()
	if len(afterPanic) != 1 || afterPanic[0].ID != tokenID || afterPanic[0].Owner != "test:panic-retry" {
		t.Fatalf("panic changed pending token identity/owner: before=%#v after=%#v", before, afterPanic)
	}

	events := ctx.cleanupDependencies.Events()
	if len(events) != 2 {
		t.Fatalf("events after panic = %#v, want registration and failure", events)
	}
	failure := events[1]
	if failure.Action != "cleanup-failed" || failure.TokenID != tokenID ||
		failure.FromOwner != "test:panic-retry" || !strings.Contains(failure.Error, panicValue.Error()) {
		t.Fatalf("panic failure event = %#v, want failure for token %d", failure, tokenID)
	}

	if err := cleanup(); err != nil {
		t.Fatalf("retry cleanup: %v", err)
	}
	if attempts != 2 || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("retry state: attempts=%d pending=%d, want 2/0", attempts, ctx.cleanupDependencies.Pending())
	}
	finalEvents := ctx.cleanupDependencies.Events()
	if len(finalEvents) != 3 || finalEvents[2].Action != "completed" ||
		finalEvents[2].TokenID != tokenID || finalEvents[2].FromOwner != "test:panic-retry" {
		t.Fatalf("completion history = %#v, want completion of original token %d", finalEvents, tokenID)
	}
}
