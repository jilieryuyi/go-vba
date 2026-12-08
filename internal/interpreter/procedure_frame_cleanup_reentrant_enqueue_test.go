package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type activationCleanupEnqueueState struct {
	attempts int
	releases int
}

type activationCleanupEnqueueObject struct {
	ctx       *EvaluationContext
	state     *activationCleanupEnqueueState
	nextState *activationCleanupEnqueueState
	enqueue   bool
}

func (*activationCleanupEnqueueObject) VBATypeName() string {
	return "ActivationCleanupEnqueue"
}

func (o *activationCleanupEnqueueObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &activationCleanupEnqueueObject{ctx: o.ctx, state: o.state, nextState: o.nextState, enqueue: o.enqueue}, nil
}

func (o *activationCleanupEnqueueObject) Close() error {
	o.state.attempts++
	if o.enqueue {
		o.enqueue = false
		next := NewEnvironment()
		if err := next.Declare("owned", runtime.ObjectValue(&activationCleanupEnqueueObject{
			ctx: o.ctx,
			state: o.nextState,
		}), false); err != nil {
			return err
		}
		o.ctx.pendingFrameCleanup = append(o.ctx.pendingFrameCleanup, next)
	}
	o.state.releases++
	return nil
}

func TestContextCloseRetainsActivationEnqueuedDuringDetachedCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &activationCleanupEnqueueState{}
	nextState := &activationCleanupEnqueueState{}
	first := NewEnvironment()
	if err := first.Declare("owned", runtime.ObjectValue(&activationCleanupEnqueueObject{
		ctx: ctx,
		state: state,
		nextState: nextState,
		enqueue: true,
	}), false); err != nil {
		t.Fatalf("declare first activation object: %v", err)
	}
	ctx.pendingFrameCleanup = []*Environment{first}

	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close should report newly registered activation cleanup work")
	}
	if state.attempts != 1 || state.releases != 1 {
		t.Fatalf("first activation attempts/releases = %d/%d, want 1/1", state.attempts, state.releases)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("newly enqueued activation frames = %d, want 1 retained frame", len(ctx.pendingFrameCleanup))
	}
	if ctx.closed {
		t.Fatal("context marked closed while a callback-enqueued activation remained")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain callback-enqueued activation: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("pending activation frames after retry = %d, want 0", len(ctx.pendingFrameCleanup))
	}
	if nextState.attempts != 1 || nextState.releases != 1 {
		t.Fatalf("callback-enqueued activation attempts/releases = %d/%d, want 1/1", nextState.attempts, nextState.releases)
	}
	if !ctx.closed {
		t.Fatal("context was not closed after all callback-enqueued cleanup completed")
	}
}
