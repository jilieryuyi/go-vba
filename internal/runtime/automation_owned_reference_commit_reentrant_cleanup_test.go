package runtime

import (
	"reflect"
	"testing"
)

func TestAutomationOwnedReferenceCommitRetainsReentrantRejectedStageCleanup(t *testing.T) {
	outer := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/commit-reentrant-stage",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: outer},
	)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	outer.failFirst = true // Keep the begin-time snapshot releasable; only the superseded Cell owner fails.
	var events []string
	reentered := false
	var nestedStageErr error
	outer.onClose = func() error {
		events = append(events, "O")
		if reentered {
			return nil
		}
		reentered = true
		nestedStageErr = tx.Stage(cell, AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &reentrantAutomationOwnedValueObject{
				failFirst: true,
				onClose: func() error {
					events = append(events, "N")
					return nil
				},
			},
		})
		return nil
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)}); err != nil {
		t.Fatalf("Stage replacement: %v", err)
	}

	err = tx.Commit()
	if err == nil {
		t.Fatal("Commit should report post-publication cleanup failure")
	}
	if _, ok := err.(*AutomationOwnedReferenceCommitCleanupError); !ok {
		t.Fatalf("Commit error = %T (%v), want *AutomationOwnedReferenceCommitCleanupError", err, err)
	}
	if nestedStageErr == nil {
		t.Fatal("Stage re-entered after Commit should report rejection and cleanup failure")
	}
	if !reflect.DeepEqual(events, []string{"O"}) {
		t.Fatalf("terminal cleanup events = %v, want [O] before queued re-entrant cleanup retry", events)
	}
	if len(tx.pending) != 2 {
		t.Fatalf("pending after Commit = %d, want original and reentrant owners", len(tx.pending))
	}
	if tx.pending[0] == tx.pending[1] {
		t.Fatal("pending cleanup owners unexpectedly alias")
	}

	// Commit is already published: cleanup retry must not undo the new cell value.
	value, version, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(2) || version != 1 {
		t.Fatalf("cell after committed cleanup failure = (%#x, %#v), version %d; want VT_I4 2, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}

	events = nil
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after Commit: %v", err)
	}
	if !reflect.DeepEqual(events, []string{"N", "O"}) {
		t.Fatalf("retry events = %v, want [N O] in reverse acquisition order", events)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending after retry = %d, want 0", len(tx.pending))
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("second Commit should continue rejecting terminal transaction")
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}
