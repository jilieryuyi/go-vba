package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type reentrantCleanupRegistrationState struct {
	ctx          *EvaluationContext
	attempts     int
	registered   bool
	variant      *crossQueueCloseObject
	frameObject  *crossQueueCloseObject
	frame        *Environment
	registerErr  error
}

type reentrantCleanupRegistrationLease struct {
	state *reentrantCleanupRegistrationState
}

func (l *reentrantCleanupRegistrationLease) Close() error {
	l.state.attempts++
	if l.state.attempts == 1 {
		return errors.New("injected first rollback release failure")
	}
	if l.state.registered {
		return nil
	}
	l.state.registered = true

	l.state.variant = &crossQueueCloseObject{}
	entry := l.state.ctx.trackVariantCleanup(runtime.ObjectValue(l.state.variant))
	l.state.ctx.pendingVariantCleanup = append(l.state.ctx.pendingVariantCleanup, entry)

	l.state.frameObject = &crossQueueCloseObject{}
	l.state.frame = NewEnvironment()
	if err := l.state.frame.Declare("late", runtime.ObjectValue(l.state.frameObject), false); err != nil {
		l.state.registerErr = err
		return err
	}
	l.state.registerErr = l.state.ctx.retainPendingFrameCleanup(l.state.frame)
	return l.state.registerErr
}

type reentrantCleanupRegistrationOwner struct {
	state *reentrantCleanupRegistrationState
}

func (o *reentrantCleanupRegistrationOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &reentrantCleanupRegistrationLease{state: o.state}, errors.New("injected partial clone retain failure")
}

func TestCloneRollbackRecoveryDrainsFreshVariantAndFrameRegistrations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &reentrantCleanupRegistrationState{ctx: ctx}

	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&reentrantCleanupRegistrationOwner{state: state}))
	if cloneErr == nil {
		t.Fatal("clone error = nil, want partial retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	ctx.retainPendingCloneCleanup(pending)

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should recover Clone Rollback and drain freshly registered work: %v", err)
	}
	if state.registerErr != nil {
		t.Fatalf("reentrant cleanup registration failed: %v", state.registerErr)
	}
	if state.attempts != 2 {
		t.Fatalf("rollback release attempts=%d, want 2", state.attempts)
	}
	if !state.registered || state.variant == nil || state.frame == nil || state.frameObject == nil {
		t.Fatal("Clone Rollback callback did not register both dependent cleanup classes")
	}
	if state.variant.attempts != 1 || !state.variant.closed {
		t.Fatalf("fresh Variant cleanup attempts=%d closed=%v, want 1/true",
			state.variant.attempts, state.variant.closed)
	}
	if state.frameObject.attempts != 1 || !state.frameObject.closed {
		t.Fatalf("fresh Procedure Frame cleanup attempts=%d closed=%v, want 1/true",
			state.frameObject.attempts, state.frameObject.closed)
	}
	if state.frame.contextCleanupToken != nil {
		t.Fatal("successfully closed fresh frame retained its cleanup token")
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}
