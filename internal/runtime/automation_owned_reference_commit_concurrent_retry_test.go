package runtime

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceCommitRetryCleanupDoesNotRaceInflightRelease(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var callbackCalls atomic.Int32

	old := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/concurrent-retry/inflight",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: old},
	)
	if err != nil { t.Fatal(err) }

	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	// Attach the failure and callback after Begin so the transaction snapshot
	// does not inherit the old Cell owner's fault injection.
	old.failFirst = true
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

	// The owner is detached and currently being released by Commit. A
	// concurrent retry must not invoke Close on that same in-flight owner.
	retryDone := make(chan error, 1)
	go func() { retryDone <- tx.RetryCleanup() }()
	select {
	case err := <-retryDone:
		if err != nil { t.Fatalf("concurrent RetryCleanup: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanup blocked behind an in-flight Release callback")
	}
	if got := callbackCalls.Load(); got != 1 {
		t.Fatalf("Release callback calls while first attempt is blocked = %d, want 1", got)
	}

	close(release)
	select {
	case err := <-commitDone:
		if err == nil { t.Fatal("Commit should retain the injected first Release failure") }
		if _, ok := err.(*AutomationOwnedReferenceCommitCleanupError); !ok {
			t.Fatalf("Commit error = %T (%v), want *AutomationOwnedReferenceCommitCleanupError", err, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after releasing the callback")
	}

	if got := callbackCalls.Load(); got != 1 {
		t.Fatalf("Release callback calls after Commit = %d, want 1", got)
	}
	if len(tx.pending) != 1 {
		t.Fatalf("pending cleanup owners = %d, want 1", len(tx.pending))
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after Commit: %v", err)
	}
	if got := callbackCalls.Load(); got != 2 {
		t.Fatalf("Release callback calls after retry = %d, want 2", got)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending cleanup owners after retry = %d, want 0", len(tx.pending))
	}

	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(42) || version != 1 {
		t.Fatalf("committed cell = (%#x, %#v), version %d; want VT_I4 42, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}
