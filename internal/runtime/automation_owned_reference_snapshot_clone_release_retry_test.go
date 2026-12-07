package runtime

import (
	"errors"
	"testing"
)

type beginDoubleReleaseFailureObject struct {
	closeCalls *int
	onClone    func()
}

func (o *beginDoubleReleaseFailureObject) CloneAutomationObjectReference() (Object, error) {
	if o.onClone != nil {
		o.onClone()
	}
	return &beginDoubleReleaseFailureObject{closeCalls: o.closeCalls}, nil
}

func (o *beginDoubleReleaseFailureObject) Close() error {
	if o.closeCalls == nil {
		return nil
	}
	*o.closeCalls++
	if *o.closeCalls <= 2 {
		return errors.New("injected first two Release failures")
	}
	return nil
}

func TestAutomationOwnedReferenceBeginRetainsSnapshotCloneReleaseFailure(t *testing.T) {
	closeCalls := 0
	var cell *AutomationOwnedReferenceCell
	object := &beginDoubleReleaseFailureObject{closeCalls: &closeCalls}
	object.onClone = func() {
		if err := cell.Close(); err != nil {
			t.Errorf("reentrant cell Close: %v", err)
		}
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/snapshot-clone-release-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   object,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err == nil {
		t.Fatal("Begin should fail after source cleanup and snapshot cleanup fail")
	}
	if len(cell.pending) != 1 {
		t.Fatalf("retained source owners = %d, want 1", len(cell.pending))
	}
	if closeCalls != 2 {
		t.Fatalf("Release calls before retry = %d, want 2", closeCalls)
	}

	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending source owners after retry = %d, want 0", len(cell.pending))
	}
	if closeCalls != 4 {
		t.Fatalf("Release calls after retry = %d, want 4", closeCalls)
	}
}


func TestAutomationOwnedByRefValidationRetainsSnapshotReleaseFailure(t *testing.T) {
	source := &automationOwnedObjectFixture{failClose: true}
	cell, err := NewAutomationOwnedReferenceCell("byref/validation-snapshot-release-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   source,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := AutomationOwnedByRefValue(cell, AutomationVTUnknown); err == nil {
		t.Fatal("ByRef descriptor construction succeeded despite validation snapshot Release failure")
	}
	snapshot := source.lastClone
	if snapshot == nil || snapshot.closed != 1 {
		t.Fatalf("validation snapshot Release attempts = %v, want one failed attempt", snapshot)
	}
	if len(cell.pending) != 1 {
		t.Fatalf("retained cleanup owners = %d, want 1", len(cell.pending))
	}

	snapshot.failClose = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("retry validation snapshot cleanup: %v", err)
	}
	if snapshot.closed != 2 {
		t.Fatalf("validation snapshot Release attempts after retry = %d, want 2", snapshot.closed)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending cleanup owners after retry = %d, want 0", len(cell.pending))
	}
	source.failClose = false
	if err := cell.Close(); err != nil {
		t.Fatalf("close reference cell: %v", err)
	}
	if source.closed != 1 {
		t.Fatalf("source Release attempts = %d, want 1", source.closed)
	}
}
