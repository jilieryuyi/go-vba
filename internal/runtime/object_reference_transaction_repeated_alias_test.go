package runtime

import (
	"reflect"
	"testing"
)

type repeatedAliasState struct {
	retains int
	releases []int
}

type repeatedAliasLease struct {
	state *repeatedAliasState
	id int
}

func (lease *repeatedAliasLease) Close() error {
	lease.state.releases = append(lease.state.releases, lease.id)
	return nil
}

type repeatedAliasOwner struct{ state *repeatedAliasState }

func (owner *repeatedAliasOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	return &repeatedAliasLease{state: owner.state, id: owner.state.retains}, nil
}

func TestCloneOwnedObjectReferencesRetainsRepeatedArrayAliasesIndependently(t *testing.T) {
	state := &repeatedAliasState{}
	owner := &repeatedAliasOwner{state: state}
	source := Array([]Variant{
		ObjectValue(owner),
		Array([]Variant{
			ObjectValue(owner),
			ObjectValue(owner),
		}),
		ObjectValue(owner),
	})

	cloned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}
	if state.retains != 4 {
		t.Fatalf("RetainObjectReference calls = %d, want one independent lease per occurrence (4)", state.retains)
	}

	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences: %v", err)
	}
	want := []int{4, 3, 2, 1}
	if !reflect.DeepEqual(state.releases, want) {
		t.Fatalf("release order = %v, want reverse acquisition order %v", state.releases, want)
	}

	// Closing the same snapshot again must not release any occurrence twice.
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("idempotent CloseOwnedObjectReferences: %v", err)
	}
	if !reflect.DeepEqual(state.releases, want) {
		t.Fatalf("repeated close changed releases = %v, want %v", state.releases, want)
	}
}
