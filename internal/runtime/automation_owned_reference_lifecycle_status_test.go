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
	var cleanupErr *AutomationOwnedReferenceCommitCleanupError
	if !isAutomationCommitCleanupError(commitErr, &cleanupErr) {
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

func isAutomationCommitCleanupError(err error, target **AutomationOwnedReferenceCommitCleanupError) bool {
	for err != nil {
		if value, ok := err.(*AutomationOwnedReferenceCommitCleanupError); ok {
			*target = value
			return true
		}
		type unwrapper interface { Unwrap() error }
		w, ok := err.(unwrapper)
		if !ok { return false }
		err = w.Unwrap()
	}
	return false
}
