package runtime

import "testing"

func TestAutomationOwnedReferenceTransactionLifecycleSeparatesCommitFromCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/lifecycle/commit",
		AutomationValue{VARTYPE:AutomationVTUnknown, Value:&reentrantAutomationOwnedValueObject{failFirst:true}},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("initial lifecycle = (%s, %v), want (active, false)", state, complete)
	}

	if err := tx.Stage(cell, AutomationValue{VARTYPE:AutomationVTUnknown, Value:&reentrantAutomationOwnedValueObject{}}); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	commitErr := tx.Commit()
	if commitErr == nil { t.Fatal("Commit should report injected Release failures") }
	if _, ok := commitErr.(*AutomationOwnedReferenceCommitCleanupError); !ok {
		t.Fatalf("Commit error = %T, want *AutomationOwnedReferenceCommitCleanupError", commitErr)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("after Commit lifecycle = (%s, %v), want (committed, false)", state, complete)
	}

	complete, err = tx.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("after retry lifecycle = (%s, %v), want (committed, true)", state, complete)
	}
	if err := cell.Close(); err != nil { t.Fatalf("cell Close: %v", err) }
}

func TestAutomationOwnedReferenceTransactionLifecycleReportsRollback(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/lifecycle/rollback",
		AutomationValue{VARTYPE:AutomationVTI4, Value:int32(1)},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !complete {
		t.Fatalf("rollback lifecycle = (%s, %v), want (rolled_back, true)", state, complete)
	}
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceTransactionLifecycleReportsConflict(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/lifecycle/conflict",
		AutomationValue{VARTYPE:AutomationVTI4, Value:int32(1)},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:int32(2)}); err != nil {
		t.Fatalf("concurrent Write: %v", err)
	}
	if err := tx.Commit(); err == nil { t.Fatal("Commit succeeded despite version conflict") }
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionConflicted || !complete {
		t.Fatalf("conflict lifecycle = (%s, %v), want (conflicted, true)", state, complete)
	}
	if err := cell.Close(); err != nil { t.Fatal(err) }
}



func TestAutomationOwnedReferenceTransactionLifecyclePreservesRollbackWithPendingCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/lifecycle/rollback-cleanup",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: &reentrantAutomationOwnedValueObject{failFirst: true}},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	rollbackErr := tx.Rollback()
	if rollbackErr == nil { t.Fatal("Rollback should report injected snapshot Release failure") }
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || complete {
		t.Fatalf("after failed Rollback lifecycle = (%s, %v), want (rolled_back, false)", state, complete)
	}

	complete, err = tx.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !complete {
		t.Fatalf("after retry lifecycle = (%s, %v), want (rolled_back, true)", state, complete)
	}
	// The source owner is distinct from the transaction snapshot and has its
	// own fail-first Release. Cell.Close must retain that late obligation too.
	if err := cell.Close(); err == nil {
		t.Fatal("cell Close should report the source owner's injected Release failure")
	}
	if complete, err := cell.RetryCleanupStatus(); err != nil || !complete {
		t.Fatalf("cell RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
}

func TestAutomationOwnedReferenceTransactionLifecyclePreservesConflictWithPendingCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/lifecycle/conflict-cleanup",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: &reentrantAutomationOwnedValueObject{failFirst: true}},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	// Write publishes the new value before the old owner's injected Release
	// failure is reported. The version change must still force a conflict.
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)}); err == nil {
		t.Fatal("Write should report the injected old-owner Release failure")
	}
	if value, version := readOwnedCellInt32(t, cell); value != 2 || version != 1 {
		t.Fatalf("cell after Write cleanup error = (%d, version %d), want published value (2, 1)", value, version)
	}
	commitErr := tx.Commit()
	if commitErr == nil { t.Fatal("Commit should report conflict and snapshot cleanup failure") }
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionConflicted || complete {
		t.Fatalf("after conflicted Commit lifecycle = (%s, %v), want (conflicted, false)", state, complete)
	}

	complete, err = tx.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionConflicted || !complete {
		t.Fatalf("after retry lifecycle = (%s, %v), want (conflicted, true)", state, complete)
	}
	if err := cell.Close(); err != nil { t.Fatalf("cell Close: %v", err) }
}
