package runtime

import (
	"errors"
	"testing"
)

type beginPinnedCloseAutomationObject struct {
	closeCalls *int
	onClone    func()
}

func (o *beginPinnedCloseAutomationObject) CloneAutomationObjectReference() (Object, error) {
	if o.onClone != nil {
		o.onClone()
	}
	return &beginPinnedCloseAutomationObject{}, nil
}

func (o *beginPinnedCloseAutomationObject) Close() error {
	if o.closeCalls == nil {
		return nil
	}
	*o.closeCalls++
	if *o.closeCalls == 1 {
		return errors.New("injected pinned source Release failure")
	}
	return nil
}

func TestAutomationOwnedReferenceBeginRetainsPinnedOwnerAfterFinishSnapshotFailure(t *testing.T) {
	closeCalls := 0
	var cell *AutomationOwnedReferenceCell
	object := &beginPinnedCloseAutomationObject{closeCalls: &closeCalls}
	object.onClone = func() {
		if err := cell.Close(); err != nil {
			t.Errorf("reentrant cell Close: %v", err)
		}
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/pinned-finish-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   object,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err == nil {
		t.Fatal("Begin should fail after the cell closes during snapshot cloning")
	}
	if !cell.closed {
		t.Fatal("cell should have been closed by the clone callback")
	}
	if len(cell.pending) != 1 {
		t.Fatalf("retained source owners = %d, want 1", len(cell.pending))
	}
	if closeCalls != 1 {
		t.Fatalf("source Release calls = %d, want 1 failed attempt", closeCalls)
	}

	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending source owners after retry = %d, want 0", len(cell.pending))
	}
	if closeCalls != 2 {
		t.Fatalf("source Release calls after retry = %d, want 2", closeCalls)
	}
}
