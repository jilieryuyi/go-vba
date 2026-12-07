package runtime

import (
	"errors"
	"testing"
)

type setFieldLeaseState struct {
	retains    int
	closeCalls int
	failFirst  bool
}

type setFieldLeaseOwner struct {
	state *setFieldLeaseState
}

type setFieldLease struct {
	state *setFieldLeaseState
}

func (lease *setFieldLease) Close() error {
	lease.state.closeCalls++
	if lease.state.failFirst && lease.state.closeCalls == 1 {
		return errors.New("injected replaced field Release failure")
	}
	return nil
}

func (owner *setFieldLeaseOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	return &setFieldLease{state: owner.state}, nil
}

func TestSetFieldCommitsReplacementAndRetriesPreviousObjectLease(t *testing.T) {
	oldState := &setFieldLeaseState{failFirst: true}
	newState := &setFieldLeaseState{}
	oldOwner := &setFieldLeaseOwner{state: oldState}
	newOwner := &setFieldLeaseOwner{state: newState}

	record := UserDefinedValueWithIdentity("TRecord", "module:TRecord", map[string]Variant{
		"Value": ObjectValue(oldOwner),
	})
	if err := record.SetField("value", ObjectValue(oldOwner)); err != nil {
		t.Fatalf("initialize owned field: %v", err)
	}
	if oldState.retains != 1 {
		t.Fatalf("old owner retain calls = %d, want 1", oldState.retains)
	}

	err := record.SetField("VALUE", ObjectValue(newOwner))
	if err == nil {
		t.Fatal("SetField succeeded; want replaced-field Release failure")
	}
	if newState.retains != 1 {
		t.Fatalf("new owner retain calls = %d, want 1", newState.retains)
	}
	if oldState.closeCalls != 1 {
		t.Fatalf("old owner close calls after failed assignment = %d, want 1", oldState.closeCalls)
	}

	current, getErr := record.Field("value")
	if getErr != nil {
		t.Fatalf("read committed field: %v", getErr)
	}
	object, objectErr := current.Object()
	if objectErr != nil {
		t.Fatalf("read replacement object: %v", objectErr)
	}
	if object != newOwner {
		t.Fatal("replacement was not committed after old reference cleanup failed")
	}

	// Closing the record retries the queued old lease before releasing the
	// currently assigned field. The old lease must not be lost or double
	// released, and the new lease must be released exactly once.
	if err := CloseOwnedObjectReferences(record); err != nil {
		t.Fatalf("close record and retry pending field cleanup: %v", err)
	}
	if oldState.closeCalls != 2 {
		t.Fatalf("old owner close calls after retry = %d, want 2", oldState.closeCalls)
	}
	if newState.closeCalls != 1 {
		t.Fatalf("new owner close calls = %d, want 1", newState.closeCalls)
	}
}
