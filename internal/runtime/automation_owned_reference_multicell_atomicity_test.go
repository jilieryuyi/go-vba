package runtime

import "testing"

func readOwnedCellInt32(t *testing.T, cell *AutomationOwnedReferenceCell) (int32, uint64) {
	t.Helper()
	value, version, err := cell.Read()
	if err != nil {
		t.Fatalf("Read cell %q: %v", cell.Identity(), err)
	}
	defer func() {
		if err := CloseOwnedAutomationValue(value); err != nil {
			t.Errorf("close Read snapshot for %q: %v", cell.Identity(), err)
		}
	}()
	if value.VARTYPE != AutomationVTI4 {
		t.Fatalf("cell %q VARTYPE = %#x, want VT_I4", cell.Identity(), value.VARTYPE)
	}
	result, ok := value.Value.(int32)
	if !ok {
		t.Fatalf("cell %q value has type %T, want int32", cell.Identity(), value.Value)
	}
	return result, version
}

func TestAutomationOwnedReferenceMultiCellCommitPublishesEveryStagedCell(t *testing.T) {
	first, err := NewAutomationOwnedReferenceCell(
		"com/transaction/multicell/first",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
	)
	if err != nil { t.Fatal(err) }
	second, err := NewAutomationOwnedReferenceCell(
		"com/transaction/multicell/second",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
	)
	if err != nil {
		_ = first.Close()
		t.Fatal(err)
	}
	defer func() {
		if err := first.Close(); err != nil { t.Errorf("close first cell: %v", err) }
		if err := second.Close(); err != nil { t.Errorf("close second cell: %v", err) }
	}()

	tx, err := BeginAutomationOwnedReferenceTransaction(first, second)
	if err != nil { t.Fatal(err) }
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		first: {VARTYPE: AutomationVTI4, Value: int32(10)},
		second: {VARTYPE: AutomationVTI4, Value: int32(20)},
	}); err != nil {
		t.Fatalf("StageBatch: %v", err)
	}
	if err := tx.Commit(); err != nil { t.Fatalf("Commit: %v", err) }

	if value, version := readOwnedCellInt32(t, first); value != 10 || version != 1 {
		t.Fatalf("first cell = (%d, version %d), want (10, 1)", value, version)
	}
	if value, version := readOwnedCellInt32(t, second); value != 20 || version != 1 {
		t.Fatalf("second cell = (%d, version %d), want (20, 1)", value, version)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("transaction lifecycle = (%s, %v), want (committed, true)", state, complete)
	}
}

func TestAutomationOwnedReferenceMultiCellConflictPublishesNoStagedCell(t *testing.T) {
	first, err := NewAutomationOwnedReferenceCell(
		"com/transaction/multicell-conflict/first",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
	)
	if err != nil { t.Fatal(err) }
	second, err := NewAutomationOwnedReferenceCell(
		"com/transaction/multicell-conflict/second",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
	)
	if err != nil {
		_ = first.Close()
		t.Fatal(err)
	}
	defer func() {
		if err := first.Close(); err != nil { t.Errorf("close first cell: %v", err) }
		if err := second.Close(); err != nil { t.Errorf("close second cell: %v", err) }
	}()

	tx, err := BeginAutomationOwnedReferenceTransaction(first, second)
	if err != nil { t.Fatal(err) }
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		first: {VARTYPE: AutomationVTI4, Value: int32(10)},
		second: {VARTYPE: AutomationVTI4, Value: int32(20)},
	}); err != nil {
		t.Fatalf("StageBatch: %v", err)
	}

	// Mutate the later identity in the transaction's sorted lock order.
	// Commit must detect the version mismatch before publishing the first cell.
	if err := second.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(200)}); err != nil {
		t.Fatalf("concurrent second-cell Write: %v", err)
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded despite a multi-cell version conflict")
	}
	if value, version := readOwnedCellInt32(t, first); value != 1 || version != 0 {
		t.Fatalf("first cell changed during conflicted commit: (%d, version %d), want (1, 0)", value, version)
	}
	if value, version := readOwnedCellInt32(t, second); value != 200 || version != 1 {
		t.Fatalf("second cell = (%d, version %d), want external value (200, 1)", value, version)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionConflicted || !complete {
		t.Fatalf("transaction lifecycle = (%s, %v), want (conflicted, true)", state, complete)
	}
}
