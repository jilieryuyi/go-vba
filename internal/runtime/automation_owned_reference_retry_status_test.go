package runtime

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceRetryCleanupStatusReportsActivePass(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	old := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/retry-status/inflight",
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
	var callbackCalls atomic.Int32
	old.onClose = func() error {
		if callbackCalls.Add(1) == 1 {
			close(started)
			<-release
		}
		return nil
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		t.Fatal(err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter the old owner's Release callback")
	}

	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || cleanupComplete {
		t.Fatalf("lifecycle during Commit Release = (%s, %v), want (committed, false)", state, cleanupComplete)
	}

	complete, retryErr := tx.RetryCleanupStatus()
	if retryErr != nil {
		t.Fatalf("RetryCleanupStatus during active callback: %v", retryErr)
	}
	if complete {
		t.Fatal("RetryCleanupStatus reported complete while Commit cleanup was active")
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
		t.Fatal("Commit did not finish after Release callback returned")
	}

	complete, retryErr = tx.RetryCleanupStatus()
	if retryErr != nil {
		t.Fatalf("RetryCleanupStatus after Commit: %v", retryErr)
	}
	if !complete {
		t.Fatal("RetryCleanupStatus reported pending work after successful retry")
	}

	value, version, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(42) || version != 1 {
		t.Fatalf("committed cell = (%#x, %#v), version %d; want VT_I4 42, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}
