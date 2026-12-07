package runtime

import (
	"errors"
	"testing"
)

type setArrayLeaseState struct {
	retains    int
	closeCalls int
	failFirst  bool
}

type setArrayLeaseOwner struct {
	state *setArrayLeaseState
}

type setArrayLease struct {
	state *setArrayLeaseState
}

func (lease *setArrayLease) Close() error {
	lease.state.closeCalls++
	if lease.state.failFirst && lease.state.closeCalls == 1 {
		return errors.New("injected replaced array element Release failure")
	}
	return nil
}

func (owner *setArrayLeaseOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	return &setArrayLease{state: owner.state}, nil
}

func TestSetArrayAtCommitsReplacementAndRetriesPreviousObjectLease(t *testing.T) {
	oldState := &setArrayLeaseState{failFirst: true}
	newState := &setArrayLeaseState{}
	oldOwner := &setArrayLeaseOwner{state: oldState}
	newOwner := &setArrayLeaseOwner{state: newState}

	array := Array([]Variant{Empty()})
	if err := array.SetArrayAt([]int64{0}, ObjectValue(oldOwner)); err != nil {
		t.Fatalf("initialize owned array element: %v", err)
	}
	if oldState.retains != 1 {
		t.Fatalf("old owner retain calls = %d, want 1", oldState.retains)
	}

	err := array.SetArrayAt([]int64{0}, ObjectValue(newOwner))
	if err == nil {
		t.Fatal("SetArrayAt succeeded; want replaced-element Release failure")
	}
	if newState.retains != 1 {
		t.Fatalf("new owner retain calls = %d, want 1", newState.retains)
	}
	if oldState.closeCalls != 1 {
		t.Fatalf("old owner close calls after failed assignment = %d, want 1", oldState.closeCalls)
	}

	current, getErr := array.ArrayAt([]int64{0})
	if getErr != nil {
		t.Fatalf("read committed array element: %v", getErr)
	}
	object, objectErr := current.Object()
	if objectErr != nil {
		t.Fatalf("read replacement object: %v", objectErr)
	}
	if object != newOwner {
		t.Fatal("replacement was not committed after old reference cleanup failed")
	}

	// Closing the array retries the queued old lease before releasing the
	// currently assigned element.
	if err := CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("close array and retry pending element cleanup: %v", err)
	}
	if oldState.closeCalls != 2 {
		t.Fatalf("old owner close calls after retry = %d, want 2", oldState.closeCalls)
	}
	if newState.closeCalls != 1 {
		t.Fatalf("new owner close calls = %d, want 1", newState.closeCalls)
	}
}
