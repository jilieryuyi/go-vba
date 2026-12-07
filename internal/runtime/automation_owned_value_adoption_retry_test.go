package runtime

import (
	"errors"
	"testing"
)

type lateSnapshotCleanupObject struct {
	closeCalls int
}

func (o *lateSnapshotCleanupObject) CloneAutomationObjectReference() (Object, error) {
	return &lateSnapshotCleanupObject{}, nil
}

func (o *lateSnapshotCleanupObject) Close() error {
	o.closeCalls++
	if o.closeCalls == 1 {
		return errors.New("injected first Release failure")
	}
	return nil
}

func TestAutomationOwnedValueRetainsSnapshotCleanupAfterOwnerClose(t *testing.T) {
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTEmpty})
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close source owner: %v", err)
	}

	snapshotObject := &lateSnapshotCleanupObject{}
	err = owner.retainSnapshotCleanup(AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   snapshotObject,
	})
	if err == nil {
		t.Fatal("expected injected snapshot Release failure")
	}
	if snapshotObject.closeCalls != 1 {
		t.Fatalf("Release calls = %d, want 1", snapshotObject.closeCalls)
	}

	if err := owner.RetryPendingCleanup(); err != nil {
		t.Fatalf("retry cleanup on closed owner: %v", err)
	}
	if snapshotObject.closeCalls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", snapshotObject.closeCalls)
	}
}

func TestAutomationAdoptionErrorRetriesRollbackScope(t *testing.T) {
	object := &lateSnapshotCleanupObject{}
	var scope AutomationResourceScope
	if _, err := scope.Own(object.Close); err != nil {
		t.Fatal(err)
	}
	firstErr := scope.Close()
	if firstErr == nil {
		t.Fatal("expected initial cleanup failure")
	}
	adoptionErr := &AutomationAdoptionError{
		Cause:   errors.New("injected adoption failure"),
		Cleanup: &scope,
	}
	var recovered *AutomationAdoptionError
	if !errors.As(adoptionErr, &recovered) {
		t.Fatalf("errors.As did not find AutomationAdoptionError: %T", adoptionErr)
	}
	if err := recovered.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if object.closeCalls != 2 {
		t.Fatalf("Release calls = %d, want 2", object.closeCalls)
	}
}


func TestAutomationAdoptionErrorNilReceiverAndCauseUnwrap(t *testing.T) {
	var nilErr *AutomationAdoptionError
	if got := nilErr.Error(); got != "<nil>" {
		t.Fatalf("Error() = %q, want %q", got, "<nil>")
	}
	if got := nilErr.Unwrap(); got != nil {
		t.Fatalf("Unwrap() = %v, want nil", got)
	}
	if err := nilErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup() = %v, want nil", err)
	}

	cause := errors.New("adoption provider failed")
	adoptionErr := &AutomationAdoptionError{Cause: cause}
	if got := adoptionErr.Unwrap(); got != cause {
		t.Fatalf("Unwrap() = %v, want original cause %v", got, cause)
	}
	if !errors.Is(adoptionErr, cause) {
		t.Fatal("errors.Is did not find the original adoption cause")
	}
}
