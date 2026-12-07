package runtime

import (
	"errors"
	"testing"
)

type reentrantCleanupOwner struct {
	onClose func() error
}

type reentrantCleanupLease struct {
	onClose func() error
}

func (owner *reentrantCleanupOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return &reentrantCleanupLease{onClose: owner.onClose}, nil
}

func (lease *reentrantCleanupLease) Close() error {
	return lease.onClose()
}

func TestCloseOwnedObjectReferencesRejectsReentrantCloseAndMutation(t *testing.T) {
	array := Array([]Variant{Empty()})
	var nestedCloseErr, mutationErr error
	owner := &reentrantCleanupOwner{}
	owner.onClose = func() error {
		nestedCloseErr = CloseOwnedObjectReferences(array)
		mutationErr = array.SetArrayAt([]int64{0}, Integer(99))
		return nil
	}
	if err := array.SetArrayAt([]int64{0}, ObjectValue(owner)); err != nil {
		t.Fatalf("initialize array element: %v", err)
	}

	if err := CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("outer close: %v", err)
	}
	if !errors.Is(nestedCloseErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("reentrant Close error = %v, want ErrObjectReferenceReleaseInProgress", nestedCloseErr)
	}
	if !errors.Is(mutationErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("reentrant SetArrayAt error = %v, want ErrObjectReferenceReleaseInProgress", mutationErr)
	}
	if err := CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("idempotent close after reentrant callbacks: %v", err)
	}
}
