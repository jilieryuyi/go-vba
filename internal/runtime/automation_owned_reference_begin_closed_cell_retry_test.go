package runtime

import (
	"errors"
	"testing"
)

func TestAutomationOwnedReferenceBeginCleanupRetriesSnapshotAfterSourceCellClosed(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/begin-closed-cell", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   &beginRetryAutomationObject{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source cell: %v", err)
	}

	releaseCalls := 0
	snapshot, err := AdoptAutomationOwnedValue(AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   &beginRetryAutomationObject{closeCalls: &releaseCalls},
	})
	if err != nil {
		t.Fatalf("adopt partial Begin snapshot: %v", err)
	}
	tx := &AutomationOwnedReferenceTransaction{
		snapshots: map[*AutomationOwnedReferenceCell]automationOwnedReferenceSnapshot{
			cell: {owner: snapshot},
		},
	}

	err = tx.cleanupBeginSnapshots()
	if !errors.Is(err, errors.New("injected snapshot Release failure")) && err == nil {
		t.Fatal("cleanupBeginSnapshots should preserve the initial Release failure")
	}
	if releaseCalls != 2 {
		t.Fatalf("snapshot Release attempts = %d, want failed cleanup plus immediate closed-cell retry", releaseCalls)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("closed source cell retained %d pending owners after immediate retry, want 0", len(cell.pending))
	}
	if len(tx.snapshots) != 0 {
		t.Fatalf("partial transaction retained %d snapshots after cleanup", len(tx.snapshots))
	}
}
