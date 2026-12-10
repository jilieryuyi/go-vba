package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestTransactionCleanupTransferSurvivesRejectedCloseAndRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseOperation, err := ctx.beginOperation()
	if err != nil {
		t.Fatalf("begin operation: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close with active operation = %v, want ErrEvaluationContextCloseReentrant", err)
	}

	cleanupFailure := errors.New("transient transaction cleanup failure")
	attempts := 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		attempts++
		if attempts == 1 {
			return cleanupFailure
		}
		return nil
	}); err != nil {
		t.Fatalf("transfer cleanup after rejected Close: %v", err)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending transaction cleanup = %d, want 1", len(ctx.pendingTransactionCleanup))
	}

	releaseOperation()
	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first cleanup Close = %v, want ErrHostCleanupPending", err)
	}
	if ctx.closed {
		t.Fatal("context closed while transaction cleanup remained pending")
	}
	if attempts != 1 {
		t.Fatalf("cleanup attempts after failed Close = %d, want 1", attempts)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed || attempts != 2 || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("final state: closed=%v attempts=%d pending=%d", ctx.closed, attempts, len(ctx.pendingTransactionCleanup))
	}
	if got := ctx.HostTransactionCleanupErrors(); len(got) != 1 || !errors.Is(got[0], cleanupFailure) {
		t.Fatalf("cleanup error history = %v, want original transient failure", got)
	}
}

func TestTransactionCleanupTransferRejectedAfterCloseSealsAdmission(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	attempts := 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		attempts++
		if attempts == 1 {
			return errors.New("retry transaction cleanup")
		}
		return nil
	}); err != nil {
		t.Fatalf("initial cleanup transfer: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("Close with failed transaction cleanup = %v, want ErrHostCleanupPending", err)
	}
	if !ctx.closingState.Load() || ctx.closed {
		t.Fatalf("failed Close state: closing=%v closed=%v, want sealed and open", ctx.closingState.Load(), ctx.closed)
	}

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error { return nil }); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late cleanup transfer after admission seal = %v, want ErrEvaluationContextClosed", err)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending transaction cleanup after rejected late transfer = %d, want original 1", len(ctx.pendingTransactionCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed || attempts != 2 || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("final state: closed=%v attempts=%d pending=%d", ctx.closed, attempts, len(ctx.pendingTransactionCleanup))
	}
}
