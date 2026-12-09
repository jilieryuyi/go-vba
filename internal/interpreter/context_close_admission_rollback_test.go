package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextCloseRejectedPreflightRestoresFreshAdmission(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.executeDepth = 1

	if err := ctx.Close(); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("Close during execution = %v, want ErrResetDuringExecution", err)
	}
	if ctx.closingState.Load() {
		t.Fatal("rejected first Close left operation admission sealed")
	}
	if ctx.closedState.Load() {
		t.Fatal("rejected first Close marked the context closed")
	}

	release, err := ctx.beginOperation()
	if err != nil {
		t.Fatalf("operation admission after rejected first Close: %v", err)
	}
	release()
	ctx.executeDepth = 0

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after execution completed: %v", err)
	}
}

func TestContextCloseRejectedPreflightPreservesRetryableClosingState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.operationMu.Lock()
	ctx.closing = true
	ctx.closingState.Store(true)
	ctx.operationMu.Unlock()
	ctx.executeDepth = 1

	if err := ctx.Close(); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("retry Close during execution = %v, want ErrResetDuringExecution", err)
	}
	if !ctx.closingState.Load() {
		t.Fatal("rejected retry Close reopened a context whose teardown had already started")
	}

	if release, err := ctx.beginOperation(); !errors.Is(err, ErrEvaluationContextClosed) {
		if err == nil {
			release()
		}
		t.Fatalf("operation admission during retryable teardown = %v, want ErrEvaluationContextClosed", err)
	}
	ctx.executeDepth = 0
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after execution completed: %v", err)
	}
}
