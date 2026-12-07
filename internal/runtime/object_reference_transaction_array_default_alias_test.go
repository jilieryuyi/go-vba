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
