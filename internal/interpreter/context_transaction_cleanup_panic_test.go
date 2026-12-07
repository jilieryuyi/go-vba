package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextClosePreservesPanicCauseAndRetriesTransactionCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	panicCause := errors.New("adapter cleanup panic cause")
	calls := 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			panic(panicCause)
		}
		return nil
	}); err != nil {
		t.Fatalf("retain cleanup: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want panic cause preserved for errors.Is", firstErr)
	}
	if calls != 1 || len(ctx.pendingTransactionCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after panic: calls=%d pending=%d closed=%v closing=%v",
			calls, len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if calls != 2 || len(ctx.pendingTransactionCleanup) != 0 || !ctx.closed || ctx.closing {
		t.Fatalf("after retry: calls=%d pending=%d closed=%v closing=%v",
			calls, len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}
}
