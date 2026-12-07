package runtime

import (
	"errors"
	"testing"
)

func TestAutomationOwnedReferenceCommitOutcomeSurvivesCleanupRetry(t *testing.T) {
	transient := errors.New("transient committed old-owner release failure")
	initial := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/commit-outcome-retry",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: initial},
	)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	// Fail only the superseded cell owner; begin-time snapshot cleanup remains
	// successful, so this isolates the post-publication cleanup contract.
	closeCalls := 0
	initial.onClose = func() error {
		closeCalls++
		if closeCalls == 1 {
			return transient
		}
		return nil
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		t.Fatal(err)
	}

	commitErr := tx.Commit()
	var cleanupErr *AutomationOwnedReferenceCommitCleanupError
	if !errors.As(commitErr, &cleanupErr) || !errors.Is(commitErr, transient) {
		t.Fatalf("Commit error = %v, want CommitCleanupError wrapping transient failure", commitErr)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("status after Commit cleanup failure = (%v, %t), want (Committed, false)", state, complete)
	}

	read, version, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if read.VARTYPE != AutomationVTI4 || read.Value != int32(42) || version != 1 {
		t.Fatalf("published cell = (%#x, %#v), version %d; want VT_I4 42 version 1", read.VARTYPE, read.Value, version)
	}
	if err := CloseOwnedAutomationValue(read); err != nil {
		t.Fatal(err)
	}

	if err := tx.Commit(); err == nil {
		t.Fatal("second Commit should reject an already committed transaction")
	}
	if err := tx.Rollback(); err == nil {
		t.Fatal("Rollback should reject an already committed transaction")
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("status after cleanup retry = (%v, %t), want (Committed, true)", state, complete)
	}
	if closeCalls != 2 {
		t.Fatalf("old-owner cleanup callback calls = %d, want 2", closeCalls)
	}
	if len(tx.pending) != 0 || len(tx.pendingOrder) != 0 {
		t.Fatalf("pending tracking after retry: owners=%d order=%d, want empty", len(tx.pending), len(tx.pendingOrder))
	}

	// A cleanup retry is not a second publication: value and version remain
	// unchanged after the transaction's cleanup obligations are discharged.
	read, version, err = cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if read.VARTYPE != AutomationVTI4 || read.Value != int32(42) || version != 1 {
		t.Fatalf("cell after cleanup retry = (%#x, %#v), version %d; want VT_I4 42 version 1", read.VARTYPE, read.Value, version)
	}
	if err := CloseOwnedAutomationValue(read); err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}
