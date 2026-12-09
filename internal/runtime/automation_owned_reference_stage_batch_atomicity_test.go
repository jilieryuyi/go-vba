package runtime

import (
	"errors"
	"testing"
)

func TestAutomationOwnedReferenceStageBatchCloneFailureDoesNotPartiallyReplaceStagedValues(t *testing.T) {
	cellA, err := NewAutomationOwnedReferenceCell("stage-batch/atomic/a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch/atomic/b", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: {VARTYPE: AutomationVTI4, Value: int32(10)},
		cellB: {VARTYPE: AutomationVTI4, Value: int32(20)},
	}); err != nil {
		t.Fatalf("initial StageBatch: %v", err)
	}

	providerFailure := errors.New("injected second candidate clone failure")
	partial := &partialAutomationCloseOnlyObject{}
	failedProvider := &partialAutomationCloneProvider{partial: partial, cause: providerFailure}
	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: {VARTYPE: AutomationVTI4, Value: int32(100)},
		cellB: {VARTYPE: AutomationVTUnknown, Value: failedProvider},
	})
	if !errors.Is(err, providerFailure) {
		t.Fatalf("StageBatch error = %v, want provider failure", err)
	}
	if partial.calls != 1 {
		t.Fatalf("partial clone cleanup calls = %d, want 1", partial.calls)
	}

	for cell, want := range map[*AutomationOwnedReferenceCell]int32{
		cellA: 10,
		cellB: 20,
	} {
		value, readErr := tx.Read(cell)
		if readErr != nil {
			t.Fatalf("Read(%q) after failed batch: %v", cell.Identity(), readErr)
		}
		if value.VARTYPE != AutomationVTI4 || value.Value != want {
			t.Fatalf("staged value for %q = (%#x, %#v), want (VT_I4, %d)", cell.Identity(), value.VARTYPE, value.Value, want)
		}
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit after failed StageBatch: %v", err)
	}
	for cell, want := range map[*AutomationOwnedReferenceCell]int32{
		cellA: 10,
		cellB: 20,
	} {
		value, _, readErr := cell.Read()
		if readErr != nil {
			t.Fatalf("cell Read(%q): %v", cell.Identity(), readErr)
		}
		if value.VARTYPE != AutomationVTI4 || value.Value != want {
			t.Fatalf("committed value for %q = (%#x, %#v), want (VT_I4, %d)", cell.Identity(), value.VARTYPE, value.Value, want)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
			t.Fatalf("close read value for %q: %v", cell.Identity(), closeErr)
		}
	}
	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
}
