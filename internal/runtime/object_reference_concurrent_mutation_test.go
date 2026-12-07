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
	record := UserDefined("Record", map[string]Variant{"Value": Empty()})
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
