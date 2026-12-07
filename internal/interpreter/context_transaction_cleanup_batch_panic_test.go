package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseContinuesBatchAfterCleanupPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	panicCause := errors.New("first adapter cleanup panicked")
	firstCalls := 0
	secondCalls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		firstCalls++
		if firstCalls == 1 {
			panic(panicCause)
		}
		return nil
	}); err != nil {
		t.Fatalf("retain first cleanup: %v", err)
	}
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		secondCalls++
		return nil
	}); err != nil {
		t.Fatalf("retain second cleanup: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want original panic cause", firstErr)
	}
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("first cleanup calls = %d/%d, want 1/1; batch must continue after panic", firstCalls, secondCalls)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want only the panicked callback", len(ctx.pendingTransactionCleanup))
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after partial cleanup: closed=%v closing=%v", ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if firstCalls != 2 || secondCalls != 1 {
		t.Fatalf("cleanup calls after retry = %d/%d, want 2/1 (successful callback must not repeat)", firstCalls, secondCalls)
	}
	if len(ctx.pendingTransactionCleanup) != 0 || !ctx.closed || ctx.closing {
		t.Fatalf("final context state: pending=%d closed=%v closing=%v",
			len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}
}


func TestEvaluationContextCloseRetainsLegacyPanicNilCleanupCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	calls := 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			panic(nil)
		}
		return nil
	}); err != nil {
		t.Fatalf("retain cleanup: %v", err)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close must report panic(nil) even when recover returns nil")
	}
	if calls != 1 || len(ctx.pendingTransactionCleanup) != 1 || ctx.closed {
		t.Fatalf("after panic(nil): calls=%d pending=%d closed=%v, want 1/1/false",
			calls, len(ctx.pendingTransactionCleanup), ctx.closed)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if calls != 2 || len(ctx.pendingTransactionCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: calls=%d pending=%d closed=%v, want 2/0/true",
			calls, len(ctx.pendingTransactionCleanup), ctx.closed)
	}
}
