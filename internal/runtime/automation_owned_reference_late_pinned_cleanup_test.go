package runtime

import "testing"

func TestAutomationOwnedReferenceRetainPendingOwnerAfterCloseRetriesImmediately(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/late-pinned-cleanup", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	late := &reentrantOwnedReferenceObject{failFirst: true}
	owner, err := NewAutomationOwnedValue(AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: late,
	})
	if err != nil {
		t.Fatal(err)
	}
	lateClone := late.lastClone
	if lateClone == nil {
		t.Fatal("owner construction did not clone the native reference")
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close cell: %v", err)
	}

	if err := cell.retainPendingOwner(owner); err == nil {
		t.Fatal("late cleanup retention should report the first transient Release failure")
	}
	if lateClone.closeCalls != 2 {
		t.Fatalf("late owner Release attempts = %d, want failed attempt plus immediate retry", lateClone.closeCalls)
	}
	cell.mu.Lock()
	pending := len(cell.pending)
	cell.mu.Unlock()
	if pending != 0 {
		t.Fatalf("pending owners after immediate retry = %d, want 0", pending)
	}
}
