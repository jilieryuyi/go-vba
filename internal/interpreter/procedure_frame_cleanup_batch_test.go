package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextCloseContinuesAfterOnePendingActivationCleanupPanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	failedState := &procedureActivationPanicNilReleaseState{}
	completedState := &procedureActivationPanicNilReleaseState{}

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
	// the same detached cleanup batch.
	ctx.pendingFrameCleanup = []*Environment{failedFrame, completedFrame}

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
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerProcedureFrame); got != 1 {
		t.Fatalf("pending procedure-frame dependency tokens=%d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should retry only the failed activation: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("pending activations after retry = %d, want 0", len(ctx.pendingFrameCleanup))
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerProcedureFrame); got != 0 {
		t.Fatalf("procedure-frame dependency tokens after retry=%d, want 0", got)
	}
	if failedState.attempts != 2 || failedState.successes != 1 {
		t.Fatalf("retried activation attempts=%d successes=%d, want 2/1", failedState.attempts, failedState.successes)
	}
	if completedState.attempts != 1 || completedState.successes != 1 {
		t.Fatalf("completed activation was released again: attempts=%d successes=%d", completedState.attempts, completedState.successes)
	}
}
