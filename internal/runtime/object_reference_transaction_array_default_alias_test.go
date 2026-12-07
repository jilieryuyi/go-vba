package runtime

import (
	"reflect"
	"testing"
)

type arrayDefaultAliasState struct {
	retains int
	releases []int
}

type arrayDefaultAliasLease struct {
	state *arrayDefaultAliasState
	id int
}

func (lease *arrayDefaultAliasLease) Close() error {
	lease.state.releases = append(lease.state.releases, lease.id)
	return nil
}

type arrayDefaultAliasOwner struct{ state *arrayDefaultAliasState }

func (owner *arrayDefaultAliasOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	return &arrayDefaultAliasLease{state: owner.state, id: owner.state.retains}, nil
}

func TestCloneOwnedObjectReferencesRetainsArrayDefaultAndElementsSeparately(t *testing.T) {
	state := &arrayDefaultAliasState{}
	owner := &arrayDefaultAliasOwner{state: state}
	source, err := ArrayWithBounds([]ArrayBound{{Lower: -1, Upper: 1}}, ObjectValue(owner))
	if err != nil {
		t.Fatalf("ArrayWithBounds: %v", err)
	}

	cloned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}
	// The declared element default and each allocated element are distinct
	// ownership positions, even though all contain the same Host object.
	if state.retains != 4 {
		t.Fatalf("RetainObjectReference calls = %d, want default + three elements (4)", state.retains)
	}

	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences: %v", err)
	}
	// Clone acquires the default first, then elements from low to high;
	// teardown releases elements high to low, then the default.
	want := []int{4, 3, 2, 1}
	if !reflect.DeepEqual(state.releases, want) {
		t.Fatalf("release order = %v, want reverse acquisition order %v", state.releases, want)
	}
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("idempotent CloseOwnedObjectReferences: %v", err)
	}
	if !reflect.DeepEqual(state.releases, want) {
		t.Fatalf("repeated close changed releases = %v, want %v", state.releases, want)
	}
}

type arrayDefaultAliasPanicState struct {
	attempts map[int]int
	order    []int
}

type arrayDefaultAliasPanicLease struct {
	state *arrayDefaultAliasPanicState
	id    int
}

func (lease *arrayDefaultAliasPanicLease) Close() error {
	lease.state.attempts[lease.id]++
	lease.state.order = append(lease.state.order, lease.id)
	if lease.id == 1 && lease.state.attempts[lease.id] == 1 {
		panic("injected allocated array default Release panic")
	}
	return nil
}

type arrayDefaultAliasPanicOwner struct {
	state *arrayDefaultAliasPanicState
	next  int
}

func (owner *arrayDefaultAliasPanicOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.next++
	return &arrayDefaultAliasPanicLease{state: owner.state, id: owner.next}, nil
}

func TestCloseOwnedObjectReferencesRetriesAllocatedArrayDefaultAfterElementCleanup(t *testing.T) {
	state := &arrayDefaultAliasPanicState{attempts: make(map[int]int)}
	owner := &arrayDefaultAliasPanicOwner{state: state}
	source, err := ArrayWithBounds([]ArrayBound{{Lower: -1, Upper: 1}}, ObjectValue(owner))
	if err != nil {
		t.Fatalf("ArrayWithBounds: %v", err)
	}
	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}

	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = CloseOwnedObjectReferences(owned)
	}()
	if !panicked {
		t.Fatal("CloseOwnedObjectReferences did not propagate allocated array default Release panic")
	}
	if want := []int{4, 3, 2, 1}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("release order before retry = %v, want %v", state.order, want)
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry allocated array default cleanup: %v", err)
	}
	want := []int{4, 3, 2, 1, 1}
	if !reflect.DeepEqual(state.order, want) {
		t.Fatalf("release order across retry = %v, want %v", state.order, want)
	}
	for id := 2; id <= 4; id++ {
		if state.attempts[id] != 1 {
			t.Errorf("element lease %d Release attempts = %d, want 1", id, state.attempts[id])
		}
	}
	if state.attempts[1] != 2 {
		t.Fatalf("default lease Release attempts = %d, want 2", state.attempts[1])
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent allocated array cleanup: %v", err)
	}
	if !reflect.DeepEqual(state.order, want) {
		t.Fatalf("idempotent close changed release order = %v, want %v", state.order, want)
	}
}
