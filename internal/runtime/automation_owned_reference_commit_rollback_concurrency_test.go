package runtime

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceRollbackCannotRaceCommittedCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var callbackCalls atomic.Int32

	old := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/commit-vs-rollback",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: old},
	)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	old.failFirst = true
	old.onClose = func() error {
		if callbackCalls.Add(1) == 1 {
			close(started)
			<-release
		}
		return nil
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(91)}); err != nil {
		t.Fatal(err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter the superseded owner's Release callback")
	}

	// Commit has already published the staged value and marked the
	// transaction terminal before running external cleanup callbacks.
	rollbackDone := make(chan error, 1)
	go func() { rollbackDone <- tx.Rollback() }()
	select {
	case rollbackErr := <-rollbackDone:
		if rollbackErr == nil {
			t.Fatal("Rollback unexpectedly succeeded after Commit became terminal")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Rollback blocked behind Commit's external Release callback")
	}
	if got := callbackCalls.Load(); got != 1 {
		t.Fatalf("Release callback calls while Commit is blocked = %d, want 1", got)
	}

	value, version, err := cell.Read()
	if err != nil {
		t.Fatalf("Read committed cell while cleanup is blocked: %v", err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(91) || version != 1 {
		t.Fatalf("cell during Commit cleanup = (%#x, %#v), version %d; want VT_I4 91, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}

	close(release)
	select {
	case commitErr := <-commitDone:
		if commitErr == nil {
			t.Fatal("Commit should report the injected first Release failure")
		}
		if _, ok := commitErr.(*AutomationOwnedReferenceCommitCleanupError); !ok {
			t.Fatalf("Commit error = %T (%v), want *AutomationOwnedReferenceCommitCleanupError", commitErr, commitErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after Release callback was unblocked")
	}
	if got := callbackCalls.Load(); got != 1 {
		t.Fatalf("Release callback calls after Commit = %d, want 1", got)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after committed cleanup failure: %v", err)
	}
	if got := callbackCalls.Load(); got != 2 {
		t.Fatalf("Release callback calls after retry = %d, want 2", got)
	}
	value, version, err = cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(91) || version != 1 {
		t.Fatalf("cell after cleanup retry = (%#x, %#v), version %d; committed value changed", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}
