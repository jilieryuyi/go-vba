package runtime

import (
	"reflect"
	"testing"
)

func TestAutomationOwnedReferenceCommitCleanupOrderIsDeterministicAcrossCells(t *testing.T) {
	a := &reentrantAutomationOwnedValueObject{}
	b := &reentrantAutomationOwnedValueObject{}
	cellA, err := NewAutomationOwnedReferenceCell(
		"com/transaction/order/a",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: a},
	)
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell(
		"com/transaction/order/b",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: b},
	)
	if err != nil { t.Fatal(err) }

	tx, err := BeginAutomationOwnedReferenceTransaction(cellB, cellA)
	if err != nil { t.Fatal(err) }

	// Begin-time snapshot clones have already been made. Attach callbacks only
	// to the superseded Cell owners so this test observes Commit's old-owner
	// release order without counting snapshot cleanup.
	var events []string
	a.failFirst, b.failFirst = true, true
	a.onClose = func() error { events = append(events, "A"); return nil }
	b.onClose = func() error { events = append(events, "B"); return nil }

	if err := tx.Stage(cellA, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(10)}); err != nil { t.Fatal(err) }
	if err := tx.Stage(cellB, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(20)}); err != nil { t.Fatal(err) }

	err = tx.Commit()
	if err == nil { t.Fatal("Commit should report both old-owner cleanup failures") }
	if _, ok := err.(*AutomationOwnedReferenceCommitCleanupError); !ok {
		t.Fatalf("Commit error = %T (%v), want *AutomationOwnedReferenceCommitCleanupError", err, err)
	}
	if !reflect.DeepEqual(events, []string{"B", "A"}) {
		t.Fatalf("first cleanup order = %v, want [B A] (reverse identity order)", events)
	}
	if len(tx.pending) != 2 { t.Fatalf("pending owners = %d, want 2", len(tx.pending)) }

	events = nil
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if !reflect.DeepEqual(events, []string{"B", "A"}) {
		t.Fatalf("retry cleanup order = %v, want [B A]", events)
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after retry = %d, want 0", len(tx.pending)) }

	for _, cell := range []*AutomationOwnedReferenceCell{cellA, cellB} {
		value, version, err := cell.Read()
		if err != nil { t.Fatal(err) }
		if value.VARTYPE != AutomationVTI4 || version != 1 {
			t.Fatalf("cell %q after Commit = VARTYPE %#x version %d, want VT_I4 version 1", cell.identity, value.VARTYPE, version)
		}
		if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
		if err := cell.Close(); err != nil { t.Fatal(err) }
	}
}
