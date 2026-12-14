package runtime

import (
	"errors"
	"testing"
	"time"
)

type blockingMutationLeaseState struct {
	entered chan struct{}
	release chan struct{}
}

type blockingMutationOwner struct {
	state *blockingMutationLeaseState
}

type blockingMutationLease struct {
	state *blockingMutationLeaseState
}

func (owner *blockingMutationOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return &blockingMutationLease{state: owner.state}, nil
}

func (lease *blockingMutationLease) Close() error {
	select {
	case <-lease.state.entered:
	default:
		close(lease.state.entered)
	}
	<-lease.state.release
	return nil
}

func waitForMutationRelease(t *testing.T, entered <-chan struct{}) {
	t.Helper()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for replaced reference Release")
	}
}

func TestSetFieldRejectsConcurrentMutationWhilePreviousReferenceIsReleasing(t *testing.T) {
	state := &blockingMutationLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	record := UserDefinedValue("Record", map[string]Variant{"Value": Empty()})
	if err := record.SetField("Value", ObjectValue(&blockingMutationOwner{state: state})); err != nil {
		t.Fatalf("initialize UDT field: %v", err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- record.SetField("Value", Integer(10)) }()
	waitForMutationRelease(t, state.entered)

	err := record.SetField("Value", Integer(20))
	if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("overlapping SetField error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}

	close(state.release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first SetField: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first SetField to finish")
	}

	value, err := record.Field("Value")
	if err != nil {
		t.Fatalf("read committed field: %v", err)
	}
	got, err := value.Int64()
	if err != nil {
		t.Fatalf("read committed integer: %v", err)
	}
	if got != 10 {
		t.Fatalf("committed field value = %d, want 10; overlapping mutation must not commit", got)
	}
}

func TestSetArrayAtRejectsConcurrentMutationWhilePreviousReferenceIsReleasing(t *testing.T) {
	state := &blockingMutationLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Empty())
	if err != nil {
		t.Fatalf("create array: %v", err)
	}
	if err := array.SetArrayAt([]int64{0}, ObjectValue(&blockingMutationOwner{state: state})); err != nil {
		t.Fatalf("initialize array element: %v", err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- array.SetArrayAt([]int64{0}, Integer(10)) }()
	waitForMutationRelease(t, state.entered)

	overlapErr := array.SetArrayAt([]int64{0}, Integer(20))
	if !errors.Is(overlapErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("overlapping SetArrayAt error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}

	close(state.release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first SetArrayAt: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first SetArrayAt to finish")
	}

	value, err := array.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read committed element: %v", err)
	}
	got, err := value.Int64()
	if err != nil {
		t.Fatalf("read committed integer: %v", err)
	}
	if got != 10 {
		t.Fatalf("committed array element = %d, want 10; overlapping mutation must not commit", got)
	}
}

func TestSetObjectReferenceRejectsConcurrentMutationWhilePreviousReferenceIsReleasing(t *testing.T) {
	state := &blockingMutationLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	slot := Nothing()
	if err := slot.SetObjectReference(ObjectValue(&blockingMutationOwner{state: state})); err != nil {
		t.Fatalf("initialize object slot: %v", err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- slot.SetObjectReference(Nothing()) }()
	waitForMutationRelease(t, state.entered)

	err := slot.SetObjectReference(Nothing())
	if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("overlapping SetObjectReference error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}

	close(state.release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first SetObjectReference: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first SetObjectReference to finish")
	}
	if slot.Kind() != NothingKind {
		t.Fatalf("committed object slot kind = %v, want Nothing; overlapping mutation must not commit", slot.Kind())
	}
}
