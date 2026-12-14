package runtime

import (
	"errors"
	"testing"
	"time"
)

type blockingCloseLeaseState struct {
	entered chan struct{}
	release chan struct{}
}

type blockingCloseOwner struct {
	state *blockingCloseLeaseState
}

type blockingCloseLease struct {
	state *blockingCloseLeaseState
}

func (owner *blockingCloseOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return &blockingCloseLease{state: owner.state}, nil
}

func (lease *blockingCloseLease) Close() error {
	select {
	case <-lease.state.entered:
	default:
		close(lease.state.entered)
	}
	<-lease.state.release
	return nil
}

func waitForCloseEntry(t *testing.T, entered <-chan struct{}) {
	t.Helper()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for object Release to begin")
	}
}

func TestSetArrayAtRejectsMutationWhileOwnedArrayIsClosing(t *testing.T) {
	state := &blockingCloseLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	array := Array([]Variant{Empty()})
	if err := array.SetArrayAt([]int64{0}, ObjectValue(&blockingCloseOwner{state: state})); err != nil {
		t.Fatalf("initialize array element: %v", err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- CloseOwnedObjectReferences(array) }()
	waitForCloseEntry(t, state.entered)

	err := array.SetArrayAt([]int64{0}, Integer(42))
	if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("SetArrayAt during Close error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}

	close(state.release)
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("close array: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for array close to finish")
	}
}

func TestSetFieldRejectsMutationWhileOwnedUDTIsClosing(t *testing.T) {
	state := &blockingCloseLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	record := UserDefinedValue("Record", map[string]Variant{"Value": Empty()})
	if err := record.SetField("Value", ObjectValue(&blockingCloseOwner{state: state})); err != nil {
		t.Fatalf("initialize UDT field: %v", err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- CloseOwnedObjectReferences(record) }()
	waitForCloseEntry(t, state.entered)

	err := record.SetField("Value", Integer(42))
	if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("SetField during Close error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}

	close(state.release)
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("close UDT: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for UDT close to finish")
	}
}


func TestCloseOwnedObjectReferencesRejectsActiveAssignmentAcrossContainerKinds(t *testing.T) {
	newState := func() *blockingCloseLeaseState {
		return &blockingCloseLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	}

	tests := []struct {
		name     string
		prepare  func(*testing.T, *blockingCloseLeaseState) (func() error, func() error)
	}{
		{
			name: "array element",
			prepare: func(t *testing.T, state *blockingCloseLeaseState) (func() error, func() error) {
				array := Array([]Variant{Empty()})
				if err := array.SetArrayAt([]int64{0}, ObjectValue(&blockingCloseOwner{state: state})); err != nil {
					t.Fatalf("initialize array element: %v", err)
				}
				return func() error { return array.SetArrayAt([]int64{0}, Integer(10)) },
					func() error { return CloseOwnedObjectReferences(array) }
			},
		},
		{
			name: "UDT field",
			prepare: func(t *testing.T, state *blockingCloseLeaseState) (func() error, func() error) {
				record := UserDefinedValue("Record", map[string]Variant{"Value": Empty()})
				if err := record.SetField("Value", ObjectValue(&blockingCloseOwner{state: state})); err != nil {
					t.Fatalf("initialize UDT field: %v", err)
				}
				return func() error { return record.SetField("Value", Integer(10)) },
					func() error { return CloseOwnedObjectReferences(record) }
			},
		},
		{
			name: "object variable",
			prepare: func(t *testing.T, state *blockingCloseLeaseState) (func() error, func() error) {
				slot := Nothing()
				if err := slot.SetObjectReference(ObjectValue(&blockingCloseOwner{state: state})); err != nil {
					t.Fatalf("initialize object slot: %v", err)
				}
				return func() error { return slot.SetObjectReference(Nothing()) },
					func() error { return CloseOwnedObjectReferences(slot) }
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := newState()
			assign, closeValue := test.prepare(t, state)
			assignDone := make(chan error, 1)
			go func() { assignDone <- assign() }()
			waitForCloseEntry(t, state.entered)

			if err := closeValue(); !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
				t.Fatalf("Close during assignment error = %v, want ErrObjectReferenceReleaseInProgress", err)
			}

			close(state.release)
			select {
			case err := <-assignDone:
				if err != nil {
					t.Fatalf("finish assignment: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for assignment to finish")
			}

			if err := closeValue(); err != nil {
				t.Fatalf("close after assignment: %v", err)
			}
		})
	}
}


func TestSetObjectReferenceRejectsMutationWhileOwnedSlotIsClosing(t *testing.T) {
	state := &blockingCloseLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	slot := Nothing()
	if err := slot.SetObjectReference(ObjectValue(&blockingCloseOwner{state: state})); err != nil {
		t.Fatalf("initialize object slot: %v", err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- CloseOwnedObjectReferences(slot) }()
	waitForCloseEntry(t, state.entered)

	if err := slot.SetObjectReference(Nothing()); !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("SetObjectReference during Close error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}

	close(state.release)
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("close object slot: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for object slot close to finish")
	}
}
