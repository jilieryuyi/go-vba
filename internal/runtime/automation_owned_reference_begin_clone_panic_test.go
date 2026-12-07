package runtime

import (
	"errors"
	"testing"
)

type beginSnapshotPanicReference struct {
	closeCalls *int
	panicCause error
}

func (reference *beginSnapshotPanicReference) CloneAutomationObjectReference() (Object, error) {
	panic(reference.panicCause)
}

func (reference *beginSnapshotPanicReference) Close() error {
	*reference.closeCalls++
	return nil
}

func TestAutomationOwnedReferenceBeginReleasesSnapshotPinAfterClonePanic(t *testing.T) {
	panicCause := errors.New("injected Begin snapshot AddRef panic")
	closeCalls := 0
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/begin-clone-panic", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &beginSnapshotPanicReference{
			closeCalls: &closeCalls,
			panicCause: panicCause,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err == nil {
		t.Fatal("Begin should fail when the snapshot clone panics")
	}
	if !errors.Is(err, panicCause) {
		t.Fatalf("Begin error %v does not preserve the native clone panic", err)
	}

	// If snapshotPinned failed to balance beginSnapshot, Close would only
	// defer cleanup and the source reference would remain unreleased.
	if err := cell.Close(); err != nil {
		t.Fatalf("close source cell after failed Begin: %v", err)
	}
	if closeCalls != 1 {
		t.Fatalf("source reference Release calls = %d, want 1", closeCalls)
	}
}
