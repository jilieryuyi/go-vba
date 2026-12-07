package runtime

import (
	"reflect"
	"testing"
)

func TestAutomationOwnedReferenceCommitConflictCleanupUsesReverseAcquisitionOrder(t *testing.T) {
	var events []string
	newCell := func(identity, event string) *AutomationOwnedReferenceCell {
		t.Helper()
		object := &reentrantAutomationOwnedValueObject{onClose: func() error {
			events = append(events, event)
			return nil
		}}
		cell, err := NewAutomationOwnedReferenceCell(identity, AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: object,
		})
		if err != nil {
			t.Fatal(err)
		}
		return cell
	}

	cellA := newCell("com/transaction/conflict-order/a", "snapshot-A")
	cellB := newCell("com/transaction/conflict-order/b", "snapshot-B")
	tx, err := BeginAutomationOwnedReferenceTransaction(cellB, cellA)
	if err != nil {
		t.Fatal(err)
	}

	stageA := &reentrantAutomationOwnedValueObject{onClose: func() error {
		events = append(events, "staged-A")
		return nil
	}}
	stageB := &reentrantAutomationOwnedValueObject{onClose: func() error {
		events = append(events, "staged-B")
		return nil
	}}
	if err := tx.Stage(cellA, AutomationValue{VARTYPE: AutomationVTUnknown, Value: stageA}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cellB, AutomationValue{VARTYPE: AutomationVTUnknown, Value: stageB}); err != nil {
		t.Fatal(err)
	}

	// Advance one source cell after Begin so Commit must reject the complete
	// transaction. Exclude the superseded source owner's independent release;
	// this assertion concerns only transaction-private staged values/snapshots.
	if err := cellA.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil {
		t.Fatal(err)
	}
	events = nil

	if err := tx.Commit(); err == nil {
		t.Fatal("Commit should reject a stale snapshot")
	}
	want := []string{"staged-B", "staged-A", "snapshot-B", "snapshot-A"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("conflict cleanup order = %v, want %v (reverse acquisition order)", events, want)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending cleanup owners = %d, want 0", len(tx.pending))
	}

	valueA, versionA, err := cellA.Read()
	if err != nil {
		t.Fatal(err)
	}
	if valueA.VARTYPE != AutomationVTI4 || valueA.Value != int32(99) || versionA != 1 {
		t.Fatalf("conflicting cell = (%#x, %#v), version %d; want VT_I4 99, version 1", valueA.VARTYPE, valueA.Value, versionA)
	}
	if err := CloseOwnedAutomationValue(valueA); err != nil {
		t.Fatal(err)
	}
	valueB, versionB, err := cellB.Read()
	if err != nil {
		t.Fatal(err)
	}
	if valueB.VARTYPE != AutomationVTUnknown || versionB != 0 {
		t.Fatalf("unmodified cell = VARTYPE %#x, version %d; want original VT_UNKNOWN, version 0", valueB.VARTYPE, versionB)
	}
	if err := CloseOwnedAutomationValue(valueB); err != nil {
		t.Fatal(err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
}
