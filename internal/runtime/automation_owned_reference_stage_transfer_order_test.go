package runtime

import "testing"

func TestAutomationOwnedReferenceCommitClearsStagedCleanupSequence(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("sequence-transfer", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(1),
	})
	if err != nil { t.Fatalf("create cell: %v", err) }

	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatalf("begin transaction: %v", err) }

	object := &reentrantAutomationOwnedValueObject{}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: object}); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	staged := tx.staged[cell]
	if staged == nil { t.Fatal("staged owner is nil") }
	if _, ok := tx.pendingOrder[staged]; !ok {
		t.Fatal("staged owner has no acquisition sequence")
	}

	if err := tx.Commit(); err != nil { t.Fatalf("Commit: %v", err) }
	if _, ok := tx.pendingOrder[staged]; ok {
		t.Fatal("committed cell owner retained transaction cleanup metadata")
	}
	if len(tx.pendingOrder) != 0 {
		t.Fatalf("transaction cleanup metadata entries = %d, want 0", len(tx.pendingOrder))
	}

	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
	if object.closeCalls != 0 {
		// NewAutomationOwnedValue clones object references, so the cell owns
		// the clone rather than the caller's source wrapper.
		t.Fatalf("source wrapper close calls = %d, want 0", object.closeCalls)
	}
}
