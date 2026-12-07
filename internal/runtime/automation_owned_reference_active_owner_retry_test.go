package runtime

import "testing"

func TestAutomationOwnedReferenceCellRetryCleanupDrainsActiveOwnerSnapshotRollback(t *testing.T) {
	rollbackCalls := 0
	first := &nestedCloneRollbackObject{closeCalls: &rollbackCalls, failFirstClose: true}
	second := &nestedCloneRollbackObject{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTDispatch, Value: second},
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/cell/active-owner-snapshot-retry", value)
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := cell.Read(); err == nil {
		t.Fatal("Read should fail when the second nested clone fails")
	}
	if rollbackCalls != 1 {
		t.Fatalf("nested rollback Release attempts = %d, want 1", rollbackCalls)
	}
	if got := len(cell.owner.pendingCleanup); got != 1 {
		t.Fatalf("active owner pending cleanup scopes = %d, want 1", got)
	}

	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup should drain active owner's retained snapshot rollback: %v", err)
	}
	if rollbackCalls != 2 {
		t.Fatalf("nested rollback Release attempts after retry = %d, want 2", rollbackCalls)
	}
	if got := len(cell.owner.pendingCleanup); got != 0 {
		t.Fatalf("active owner pending cleanup scopes after retry = %d, want 0", got)
	}

	if err := cell.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if rollbackCalls != 3 {
		t.Fatalf("source Release attempts after Close = %d, want 3 total", rollbackCalls)
	}
}
