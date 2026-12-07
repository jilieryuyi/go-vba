package runtime

import (
	"strings"
	"testing"
)

func TestAutomationOwnedReferenceConflictReportsFirstIdentityDeterministically(t *testing.T) {
	// Deliberately pass cells in reverse identity order. Commit must report
	// the same first conflict regardless of map iteration order or caller
	// argument order.
	cellB, err := NewAutomationOwnedReferenceCell(
		"z/transaction/conflict",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
	)
	if err != nil {
		t.Fatal(err)
	}
	cellA, err := NewAutomationOwnedReferenceCell(
		"a/transaction/conflict",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
	)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := BeginAutomationOwnedReferenceTransaction(cellB, cellA)
	if err != nil {
		t.Fatal(err)
	}
	if err := cellB.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(10)}); err != nil {
		t.Fatal(err)
	}
	if err := cellA.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(20)}); err != nil {
		t.Fatal(err)
	}

	commitErr := tx.Commit()
	if commitErr == nil {
		t.Fatal("Commit succeeded despite both cell versions changing")
	}
	if !strings.Contains(commitErr.Error(), `conflict at "a/transaction/conflict"`) {
		t.Fatalf("Commit conflict = %v; want lexicographically first identity a/transaction/conflict", commitErr)
	}
	if strings.Contains(commitErr.Error(), `conflict at "z/transaction/conflict"`) {
		t.Fatalf("Commit conflict selected later identity: %v", commitErr)
	}

	for _, cell := range []*AutomationOwnedReferenceCell{cellA, cellB} {
		value, version, readErr := cell.Read()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if version != 1 || value.VARTYPE != AutomationVTI4 {
			t.Fatalf("cell %q version/value = %d/%#v; want version 1 VT_I4", cell.Identity(), version, value)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
			t.Fatal(closeErr)
		}
		if closeErr := cell.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
}
