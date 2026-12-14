package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// pendingFrameCleanupTokens counts procedure-frame obligations regardless of
// which owner currently holds the token. A failed activation transfers its
// Environment token to the retry owner, so the pre-transfer owner alone is not
// a complete count.
func (c *EvaluationContext) pendingFrameCleanupTokens() int {
	if c == nil || c.cleanupDependencies == nil {
		return 0
	}
	return c.cleanupDependencies.PendingFor(cleanupOwnerProcedureFrame) +
		c.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry)
}

func TestContextCloseContinuesAfterOnePendingActivationCleanupPanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	failedState := &procedureActivationPanicNilReleaseState{}
	completedState := &procedureActivationPanicNilReleaseState{neverPanic: true}

	failedFrame := NewEnvironment()
	if err := failedFrame.Declare("owned", runtime.ObjectValue(&procedureActivationPanicNilReleaseObject{state: failedState}), false); err != nil {
		t.Fatalf("declare failing activation object: %v", err)
	}
	completedFrame := NewEnvironment()
	if err := completedFrame.Declare("owned", runtime.ObjectValue(&procedureActivationPanicNilReleaseObject{state: completedState}), false); err != nil {
		t.Fatalf("declare succeeding activation object: %v", err)
	}

	// The first frame models an inner activation whose Release panics once.
	// The second models an outer activation that must still be visited during
	// the same detached cleanup batch. Use the real handoff so each activation
	// also registers the dependency token the assertions below track.
	if err := ctx.retainPendingFrameCleanup(failedFrame); err != nil {
		t.Fatalf("retain failing activation: %v", err)
	}
	if err := ctx.retainPendingFrameCleanup(completedFrame); err != nil {
		t.Fatalf("retain completing activation: %v", err)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Context.Close should report the activation cleanup panic")
	}
	if failedState.attempts != 1 || failedState.successes != 0 {
		t.Fatalf("failing activation attempts=%d successes=%d, want 1/0", failedState.attempts, failedState.successes)
	}
	if completedState.attempts != 1 || completedState.successes != 1 {
		t.Fatalf("later activation attempts=%d successes=%d, want 1/1", completedState.attempts, completedState.successes)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activations after partial batch = %d, want only the failed activation", len(ctx.pendingFrameCleanup))
	}
	// A failed activation hands its Environment token to the retry owner, so the
	// obligation survives the batch under either key. Assert the total rather
	// than the pre-transfer owner alone.
	if got := ctx.pendingFrameCleanupTokens(); got != 1 {
		t.Fatalf("pending procedure-frame dependency tokens=%d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should retry only the failed activation: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("pending activations after retry = %d, want 0", len(ctx.pendingFrameCleanup))
	}
	if got := ctx.pendingFrameCleanupTokens(); got != 0 {
		t.Fatalf("procedure-frame dependency tokens after retry=%d, want 0", got)
	}
	if failedState.attempts != 2 || failedState.successes != 1 {
		t.Fatalf("retried activation attempts=%d successes=%d, want 2/1", failedState.attempts, failedState.successes)
	}
	if completedState.attempts != 1 || completedState.successes != 1 {
		t.Fatalf("completed activation was released again: attempts=%d successes=%d", completedState.attempts, completedState.successes)
	}
}
