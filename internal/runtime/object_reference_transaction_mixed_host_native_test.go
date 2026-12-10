package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type mixedHostNativeState struct {
	retains    int
	closeCalls map[int]int
	closeOrder []int
	hostCloses int
}

type mixedHostNativeLease struct {
	state *mixedHostNativeState
	id    int
}

func (lease *mixedHostNativeLease) Close() error {
	lease.state.closeCalls[lease.id]++
	lease.state.closeOrder = append(lease.state.closeOrder, lease.id)
	if lease.id == 2 && lease.state.closeCalls[lease.id] == 1 {
		return errors.New("injected mixed graph Release failure")
	}
	return nil
}

type mixedHostNativeOwner struct {
	state *mixedHostNativeState
	failAt int
}

func (owner *mixedHostNativeOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	id := owner.state.retains
	lease := &mixedHostNativeLease{state: owner.state, id: id}
	if id == owner.failAt {
		return lease, errors.New("injected mixed graph Retain failure")
	}
	return lease, nil
}

type mixedOrdinaryHostObject struct {
	state *mixedHostNativeState
}

func (object *mixedOrdinaryHostObject) Close() error {
	object.state.hostCloses++
	return nil
}

func TestCloneOwnedObjectReferencesMixedHostAndNativeGraphRollback(t *testing.T) {
	state := &mixedHostNativeState{closeCalls: make(map[int]int)}
	hostObject := &mixedOrdinaryHostObject{state: state}
	nativeOwner := &mixedHostNativeOwner{state: state, failAt: 2}

	// Field names establish deterministic acquisition order: Host is an
	// ordinary identity-preserving object; NativeA acquires a lease; NativeB
	// returns a partial lease and an error. Rollback must touch native leases
	// only and retain the failed cleanup obligation for retry.
	source := UserDefinedValueWithIdentity("MixedRecord", "mixed:MixedRecord:v1", map[string]Variant{
		"NativeB": ObjectValue(nativeOwner),
		"Host":    ObjectValue(hostObject),
		"NativeA": ObjectValue(nativeOwner),
	})

	_, err := CloneOwnedObjectReferences(source)
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences succeeded; want partial native Retain failure")
	}
	if state.retains != 2 {
		t.Fatalf("native Retain calls = %d, want 2", state.retains)
	}
	if want := []int{2, 1}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("native rollback order = %v, want %v", state.closeOrder, want)
	}
	if state.hostCloses != 0 {
		t.Fatalf("ordinary Host object Close calls during rollback = %d, want 0", state.hostCloses)
	}

	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %v, want PendingObjectReferenceCleanup", err)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry native cleanup: %v", err)
	}
	if want := []int{2, 1, 2}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("native release order after retry = %v, want %v", state.closeOrder, want)
	}
	if state.hostCloses != 0 {
		t.Fatalf("ordinary Host object Close calls after retry = %d, want 0", state.hostCloses)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 2 {
		t.Fatalf("native lease close calls after retry = %#v, want lease 1 once and partial lease 2 twice", state.closeCalls)
	}
}


func TestCloneOwnedObjectReferencesMixedHostAndNativeArrayRollback(t *testing.T) {
	state := &mixedHostNativeState{closeCalls: make(map[int]int)}
	hostObject := &mixedOrdinaryHostObject{state: state}
	nativeOwner := &mixedHostNativeOwner{state: state, failAt: 2}

	// Exercise the same ownership boundary through an array container: ordinary
	// Host values preserve identity, while native values acquire independent
	// leases. The second native occurrence returns a partial lease and fails.
	source := Array([]Variant{
		ObjectValue(nativeOwner),
		ObjectValue(hostObject),
		ObjectValue(nativeOwner),
	})

	_, err := CloneOwnedObjectReferences(source)
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences succeeded; want partial native Retain failure")
	}
	if state.retains != 2 {
		t.Fatalf("native Retain calls = %d, want 2", state.retains)
	}
	if want := []int{2, 1}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("array rollback order = %v, want %v", state.closeOrder, want)
	}
	if state.hostCloses != 0 {
		t.Fatalf("ordinary Host object Close calls during array rollback = %d, want 0", state.hostCloses)
	}

	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %v, want PendingObjectReferenceCleanup", err)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry array native cleanup: %v", err)
	}
	if want := []int{2, 1, 2}; !reflect.DeepEqual(state.closeOrder, want) {
		t.Fatalf("array release order after retry = %v, want %v", state.closeOrder, want)
	}
	if state.hostCloses != 0 {
		t.Fatalf("ordinary Host object Close calls after array retry = %d, want 0", state.hostCloses)
	}
	if state.closeCalls[1] != 1 || state.closeCalls[2] != 2 {
		t.Fatalf("array native lease close calls after retry = %#v, want lease 1 once and partial lease 2 twice", state.closeCalls)
	}
}
