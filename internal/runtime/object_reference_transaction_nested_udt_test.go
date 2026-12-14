package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type nestedUDTRollbackState struct {
	retains    int
	closeCalls map[int]int
	closeOrder []int
}

type nestedUDTRollbackLease struct {
	state *nestedUDTRollbackState
	id    int
}

func (lease *nestedUDTRollbackLease) Close() error {
	lease.state.closeCalls[lease.id]++
	lease.state.closeOrder = append(lease.state.closeOrder, lease.id)
	if lease.id == 2 && lease.state.closeCalls[lease.id] == 1 {
		return errors.New("injected nested UDT rollback Release failure")
	}
	return nil
}

type nestedUDTRollbackOwner struct {
	state *nestedUDTRollbackState
}

func (owner *nestedUDTRollbackOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	id := owner.state.retains
	lease := &nestedUDTRollbackLease{state: owner.state, id: id}
	if id == 2 {
		return lease, errors.New("injected nested UDT retain failure")
	}
	return lease, nil
}

func TestCloneOwnedObjectReferencesRollsBackDuplicateUDTFieldsInReverseAcquisitionOrder(t *testing.T) {
	state := &nestedUDTRollbackState{closeCalls: make(map[int]int)}
	owner := &nestedUDTRollbackOwner{state: state}

	// The UDT constructor preserves the same Host object in two declared
	// fields. The clone path must visit fields in stable ascending-name order,
	// independent of Go map iteration order.
	record := UserDefinedValueWithIdentity("TRecord", "module:TRecord", map[string]Variant{
		"B": ObjectValue(owner),
		"A": ObjectValue(owner),
	})
	source := Array([]Variant{record})

	_, err := CloneOwnedObjectReferences(source)
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences succeeded; want nested UDT retain failure")
	}
	if state.retains != 2 {
		t.Fatalf("retain calls = %d, want 2", state.retains)
	}
	// A is acquired first, B returns a partial lease and fails. Rollback must
	// release B and then A, exactly reversing the acquisition sequence.
	if want := []int{2, 1}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("rollback release order = %v, want %v", state.closeOrder, want)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 1 {
		t.Fatalf("rollback close calls = %#v, want one close per acquired lease", state.closeCalls)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %v, want PendingObjectReferenceCleanup", err)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry pending cleanup: %v", err)
	}
	if want := []int{2, 1, 2}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("release order after retry = %v, want %v", state.closeOrder, want)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 2 {
		t.Fatalf("close calls after retry = %#v, want A once and B twice", state.closeCalls)
	}
}
