package runtime

import (
	"errors"
	"reflect"
	"testing"
)

var (
	errArrayLeaseOne   = errors.New("array lease one release failed")
	errArrayLeaseThree = errors.New("array lease three release failed")
)

type arrayMultiFailureState struct {
	attempts map[int]int
	order    []int
}

type arrayMultiFailureOwner struct {
	state *arrayMultiFailureState
	id    int
}

type arrayMultiFailureLease struct {
	state *arrayMultiFailureState
	id    int
}

func (owner *arrayMultiFailureOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return &arrayMultiFailureLease{state: owner.state, id: owner.id}, nil
}

func (lease *arrayMultiFailureLease) Close() error {
	lease.state.attempts[lease.id]++
	lease.state.order = append(lease.state.order, lease.id)
	if lease.state.attempts[lease.id] == 1 {
		switch lease.id {
		case 1:
			return errArrayLeaseOne
		case 3:
			return errArrayLeaseThree
		}
	}
	return nil
}

func TestCloseOwnedObjectReferencesAggregatesAndRetriesMultipleArrayReleaseFailures(t *testing.T) {
	state := &arrayMultiFailureState{attempts: make(map[int]int)}
	source := Array([]Variant{
		ObjectValue(&arrayMultiFailureOwner{state: state, id: 1}),
		ObjectValue(&arrayMultiFailureOwner{state: state, id: 2}),
		ObjectValue(&arrayMultiFailureOwner{state: state, id: 3}),
	})
	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("clone array references: %v", err)
	}

	err = CloseOwnedObjectReferences(owned)
	if !errors.Is(err, errArrayLeaseOne) || !errors.Is(err, errArrayLeaseThree) {
		t.Fatalf("close error = %v, want both independent Release failures", err)
	}
	if want := []int{3, 2, 1}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("first close order = %v, want %v", state.order, want)
	}
	if state.attempts[1] != 1 || state.attempts[2] != 1 || state.attempts[3] != 1 {
		t.Fatalf("first close attempts = %#v, want one attempt per element", state.attempts)
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry array cleanup: %v", err)
	}
	if want := []int{3, 2, 1, 3, 1}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("release order after retry = %v, want %v", state.order, want)
	}
	if state.attempts[1] != 2 || state.attempts[2] != 1 || state.attempts[3] != 2 {
		t.Fatalf("attempts after retry = %#v, want failed elements twice and successful element once", state.attempts)
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent array close: %v", err)
	}
	if want := []int{3, 2, 1, 3, 1}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("idempotent close changed release order = %v, want %v", state.order, want)
	}
}
