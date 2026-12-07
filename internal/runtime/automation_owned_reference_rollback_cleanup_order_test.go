package runtime

import (
	"reflect"
	"testing"
)

func TestAutomationOwnedReferenceRollbackCleanupUsesReverseAcquisitionOrder(t *testing.T) {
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
		if err != nil { t.Fatal(err) }
		return cell
	}

	cellA := newCell("com/transaction/rollback-order/a", "snapshot-A")
	cellB := newCell("com/transaction/rollback-order/b", "snapshot-B")
	tx, err := BeginAutomationOwnedReferenceTransaction(cellB, cellA)
	if err != nil { t.Fatal(err) }

	stageA := &reentrantAutomationOwnedValueObject{onClose: func() error {
		events = append(events, "staged-A")
		return nil
	}}
	stageB := &reentrantAutomationOwnedValueObject{onClose: func() error {
		events = append(events, "staged-B")
		return nil
	}}
	if err := tx.Stage(cellA, AutomationValue{VARTYPE: AutomationVTUnknown, Value: stageA}); err != nil { t.Fatal(err) }
	if err := tx.Stage(cellB, AutomationValue{VARTYPE: AutomationVTUnknown, Value: stageB}); err != nil { t.Fatal(err) }

	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	want := []string{"staged-B", "staged-A", "snapshot-B", "snapshot-A"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("Rollback cleanup order = %v, want %v (reverse acquisition order)", events, want)
	}

	// The original cell owners are intentionally still live after Rollback.
	// Their cleanup is separate from transaction-private snapshot/staged work.
	events = nil
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
}
