package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type partialRetainRollbackState struct {
	retainCalls int
	closeCalls  map[int]int
	closeOrder  []int
}

type partialRetainRollbackLease struct {
	state *partialRetainRollbackState
	id    int
}

func (lease *partialRetainRollbackLease) Close() error {
	lease.state.closeCalls[lease.id]++
	lease.state.closeOrder = append(lease.state.closeOrder, lease.id)
	if lease.id == 2 && lease.state.closeCalls[lease.id] == 1 {
		return errors.New("injected partial-retain Release failure")
	}
	return nil
}

type partialRetainRollbackOwner struct {
	state *partialRetainRollbackState
}

func (owner *partialRetainRollbackOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retainCalls++
	id := owner.state.retainCalls
	lease := &partialRetainRollbackLease{state: owner.state, id: id}
	if id == 2 {
		// A lease returned together with an error is still an acquired
		// resource and must participate in transaction rollback.
		return lease, errors.New("injected retain failure after partial acquisition")
	}
	return lease, nil
}

func TestCloneOwnedObjectReferencesRollsBackPartialRetainAndPreservesFailedRelease(t *testing.T) {
	state := &partialRetainRollbackState{closeCalls: make(map[int]int)}
	owner := &partialRetainRollbackOwner{state: state}
	source := Array([]Variant{ObjectValue(owner), ObjectValue(owner)})

	_, err := CloneOwnedObjectReferences(source)
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences succeeded; want partial retain failure")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %v, want PendingObjectReferenceCleanup", err)
	}
	if state.retainCalls != 2 {
		t.Fatalf("retain calls = %d, want 2", state.retainCalls)
	}
	// Rollback walks acquisitions backward. The second (partially acquired)
	// lease fails to release; the first lease must still be released.
	if want := []int{2, 1}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("rollback release order = %v, want %v", state.closeOrder, want)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 1 {
		t.Fatalf("rollback close calls = %#v, want one attempt per lease", state.closeCalls)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry pending rollback cleanup: %v", err)
	}
	if want := []int{2, 1, 2}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("release order after retry = %v, want %v", state.closeOrder, want)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 2 {
		t.Fatalf("close calls after retry = %#v, want lease 1 once and lease 2 twice", state.closeCalls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent pending cleanup retry: %v", err)
	}
	if want := []int{2, 1, 2}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("idempotent retry changed release order = %v, want %v", state.closeOrder, want)
	}
}
