package interpreter

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var (
	errUDTCloneFailureAfterAcquire = errors.New("UDT object clone failed after acquiring reference")
	errUDTRollbackReleaseTransient = errors.New("UDT rollback Release failed transiently")
)

type udtCloneRollbackState struct {
	cloneEvents   []string
	releaseEvents []string
	failCloneID   string
	failReleaseID string
	releaseFailed bool
}

type udtCloneRollbackObject struct {
	state  *udtCloneRollbackState
	id     string
	closed bool
}

func (o *udtCloneRollbackObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneEvents = append(o.state.cloneEvents, o.id)
	clone := &udtCloneRollbackObject{state: o.state, id: o.id}
	if o.id == o.state.failCloneID {
		return clone, errUDTCloneFailureAfterAcquire
	}
	return clone, nil
}

func (o *udtCloneRollbackObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.releaseEvents = append(o.state.releaseEvents, o.id)
	if o.id == o.state.failReleaseID && !o.state.releaseFailed {
		o.state.releaseFailed = true
		return errUDTRollbackReleaseTransient
	}
	o.closed = true
	return nil
}

// UDT fields are cloned in deterministic ascending-name order. If a later
// field returns a partially acquired clone, rollback must release in reverse
// order, continue past a transient Release failure, and retain only that
// failed reference for EvaluationContext.Close to retry.
func TestHostUDTPartialCloneRollbackContinuesAndRetriesOnlyFailedLeaf(t *testing.T) {
	state := &udtCloneRollbackState{
		failCloneID:   "C",
		failReleaseID: "B",
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	value := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"C": runtime.ObjectValue(&udtCloneRollbackObject{state: state, id: "C"}),
		"A": runtime.ObjectValue(&udtCloneRollbackObject{state: state, id: "A"}),
		"B": runtime.ObjectValue(&udtCloneRollbackObject{state: state, id: "B"}),
	})

	_, err := ctx.invokeHostMemberCall(nil, func() (runtime.Variant, error) {
		return value, nil
	})
	if err == nil || !errors.Is(err, errUDTCloneFailureAfterAcquire) {
		t.Fatalf("Host invocation error = %v, want partial clone failure", err)
	}
	if !errors.Is(err, errUDTRollbackReleaseTransient) {
		t.Fatalf("Host invocation error = %v, want rollback Release failure", err)
	}
	if got, want := fmt.Sprint(state.cloneEvents), "[A B C]"; got != want {
		t.Fatalf("clone order = %s, want %s", got, want)
	}
	if got, want := fmt.Sprint(state.releaseEvents), "[C B A]"; got != want {
		t.Fatalf("initial rollback order = %s, want %s", got, want)
	}
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(ctx.pendingCloneCleanup))
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending Variant cleanup entries = %d, want 0", len(ctx.pendingVariantCleanup))
	}

	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("context Close retry: %v", closeErr)
	}
	if len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup after retry = %d, want 0", len(ctx.pendingCloneCleanup))
	}
	if got, want := fmt.Sprint(state.releaseEvents), "[C B A B]"; got != want {
		t.Fatalf("Release/retry order = %s, want %s", got, want)
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("second context Close: %v", closeErr)
	}
	if got, want := fmt.Sprint(state.releaseEvents), "[C B A B]"; got != want {
		t.Fatalf("Release order after repeated Close = %s, want %s", got, want)
	}
}
