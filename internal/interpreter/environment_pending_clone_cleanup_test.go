package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var (
	errPartialCloneForEnvironment = errors.New("partial clone failed")
	errPartialCloneRelease        = errors.New("partial clone Release failed")
)

type partialCloneCleanupState struct {
	attempts int
	cloneAttempts int
	context *EvaluationContext
}

type partialCloneCleanupObject struct {
	state *partialCloneCleanupState
}

func (o *partialCloneCleanupObject) Close() error {
	o.state.attempts++
	if o.state.attempts == 1 {
		return errPartialCloneRelease
	}
	if o.state.attempts == 2 && o.state.context != nil {
		o.state.context.retainPendingHostLeaseCleanup(func() error { return nil })
	}
	return nil
}

type partialCloneCleanupSource struct {
	partial runtime.Object
}

func (o *partialCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return o.partial, errPartialCloneForEnvironment
}

func newPartialCloneCleanupSource() (*partialCloneCleanupState, runtime.Variant) {
	state := &partialCloneCleanupState{}
	return state, runtime.ObjectValue(&partialCloneCleanupSource{
		partial: &partialCloneCleanupObject{state: state},
	})
}

func TestEnvironmentDeclareRetainsFailedPartialCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	state, source := newPartialCloneCleanupSource()

	err := env.Declare("item", source, false)
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", err)
	}
	if state.attempts != 1 {
		t.Fatalf("initial partial clone Release attempts = %d, want 1", state.attempts)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(env.pendingCloneCleanup))
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.attempts != 2 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close retry: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(env.pendingCloneCleanup))
	}
}

func TestEnvironmentAssignmentRetainsFailedPartialCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("item", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	cell, err := env.findVariable("item")
	if err != nil {
		t.Fatal(err)
	}
	state, source := newPartialCloneCleanupSource()

	err = cell.assignValue(source, ast.SetAssignment)
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("assignment error = %v, want clone and rollback Release errors", err)
	}
	if len(cell.pendingCloneCleanup) != 1 {
		t.Fatalf("variable pending clone cleanup handles = %d, want 1", len(cell.pendingCloneCleanup))
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.attempts != 2 || len(cell.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close retry: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(cell.pendingCloneCleanup))
	}
}

func TestEvaluationContextOwnsFailedCloneCleanupUntilClose(t *testing.T) {
	state, source := newPartialCloneCleanupSource()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	_, cloneErr := ctx.cloneOwnedObjectReferences(source)
	if !errors.Is(cloneErr, errPartialCloneForEnvironment) || !errors.Is(cloneErr, errPartialCloneRelease) {
		t.Fatalf("clone error = %v, want clone and rollback Release errors", cloneErr)
	}
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("context pending clone cleanup handles = %d, want 1", len(ctx.pendingCloneCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if state.attempts != 2 || len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("after context Close: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(ctx.pendingCloneCleanup))
	}
}

type getOwnedPartialCloneSource struct {
	state *partialCloneCleanupState
}

func (o *getOwnedPartialCloneSource) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneAttempts++
	partial := &partialCloneCleanupObject{state: o.state}
	if o.state.cloneAttempts == 2 {
		return partial, errPartialCloneForEnvironment
	}
	return partial, nil
}

func TestEnvironmentGetOwnedRetainsFailedPartialCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	state := &partialCloneCleanupState{}
	if err := env.Declare("item", runtime.ObjectValue(&getOwnedPartialCloneSource{state: state}), false); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	_, err := env.GetOwned("item")
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("GetOwned error = %v, want clone and rollback Release errors", err)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(env.pendingCloneCleanup))
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.cloneAttempts != 2 || state.attempts != 3 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close: clone attempts=%d Release attempts=%d pending=%d, want 2, 3, 0", state.cloneAttempts, state.attempts, len(env.pendingCloneCleanup))
	}
}

var errPartialCloneHookPanic = errors.New("clone hook panicked")

type successfulCloneCleanupSource struct {
	state *partialCloneCleanupState
}

func (o *successfulCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return &partialCloneCleanupObject{state: o.state}, nil
}

type panicCloneCleanupSource struct{}

func (o *panicCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	panic(errPartialCloneHookPanic)
}

func TestEnvironmentDeclareRetainsRollbackCleanupAfterClonePanic(t *testing.T) {
	env := NewEnvironment()
	state := &partialCloneCleanupState{}
	value := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(&successfulCloneCleanupSource{state: state}),
		runtime.ObjectValue(&panicCloneCleanupSource{}),
	})

	err := env.Declare("items", value, false)
	if !errors.Is(err, errPartialCloneHookPanic) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone panic and rollback Release errors", err)
	}
	if state.attempts != 1 || len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("after panic rollback: Release attempts=%d pending=%d, want 1 and 1", state.attempts, len(env.pendingCloneCleanup))
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.attempts != 2 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(env.pendingCloneCleanup))
	}
}
