package runtime

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceCommitMergesReentrantCleanupAcrossConcurrentRetries(t *testing.T) {
	nestedRelease := make(chan struct{})
	nestedStarted := make(chan struct{})
	stageReturned := make(chan struct{})
	outerRelease := make(chan struct{})
	var nestedCallbacks atomic.Int32
	var outerCallbacks atomic.Int32

	outer := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/concurrent-reentrant-retry",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: outer},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	// The transaction is terminal before Commit starts releasing the old
	// cell owner. Its callback re-enters Stage, whose rejected candidate must
	// become a new pending cleanup obligation.
	outer.failFirst = true
	outer.onClose = func() error {
		if outerCallbacks.Add(1) == 1 {
			nested := &reentrantAutomationOwnedValueObject{
				failFirst: true,
				onClose: func() error {
					if nestedCallbacks.Add(1) == 1 {
						close(nestedStarted)
						<-nestedRelease
					}
					return nil
				},
			}
			stageErr := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: nested})
			if stageErr == nil { return errExpectedClosedTransactionStage }
			close(stageReturned)
			<-outerRelease
			return nil
		}
		return nil
	}

	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(77)}); err != nil {
		t.Fatal(err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case <-nestedStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not reach the reentrant rejected Stage cleanup")
	}

	// First concurrent retry runs while the rejected candidate's first Close
	// is still executing. It must not see or duplicate that in-flight owner.
	firstRetryDone := make(chan error, 1)
	go func() { firstRetryDone <- tx.RetryCleanup() }()
	select {
	case err := <-firstRetryDone:
		if err != nil { t.Fatalf("RetryCleanup during nested Release: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanup blocked behind the nested Release callback")
	}
	if got := nestedCallbacks.Load(); got != 1 {
		t.Fatalf("nested Release callbacks while first attempt is blocked = %d, want 1", got)
	}

	close(nestedRelease)
	select {
	case <-stageReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("reentrant Stage did not return after nested Release completed")
	}
	if len(tx.pending) != 1 {
		t.Fatalf("pending after rejected Stage cleanup = %d, want 1", len(tx.pending))
	}

	// The outer Release remains blocked, while a second retry drains the
	// newly queued rejected candidate. This obligation must not be overwritten
	// when Commit later queues the outer owner's failed Release.
	secondRetryDone := make(chan error, 1)
	go func() { secondRetryDone <- tx.RetryCleanup() }()
	select {
	case err := <-secondRetryDone:
		if err != nil { t.Fatalf("RetryCleanup for reentrant candidate: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanup did not finish while the outer Release was blocked")
	}
	if got := nestedCallbacks.Load(); got != 2 {
		t.Fatalf("nested Release callbacks after retry = %d, want 2", got)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending after nested candidate retry = %d, want 0", len(tx.pending))
	}

	close(outerRelease)
	select {
	case err := <-commitDone:
		if err == nil { t.Fatal("Commit should retain the outer owner's injected Release failure") }
		if _, ok := err.(*AutomationOwnedReferenceCommitCleanupError); !ok {
			t.Fatalf("Commit error = %T (%v), want *AutomationOwnedReferenceCommitCleanupError", err, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after releasing the outer callback")
	}
	if got := outerCallbacks.Load(); got != 1 {
		t.Fatalf("outer Release callbacks after Commit = %d, want 1", got)
	}
	if len(tx.pending) != 1 {
		t.Fatalf("pending after Commit = %d, want only the outer owner", len(tx.pending))
	}

	if err := tx.RetryCleanup(); err != nil { t.Fatalf("final RetryCleanup: %v", err) }
	if got := outerCallbacks.Load(); got != 2 {
		t.Fatalf("outer Release callbacks after final retry = %d, want 2", got)
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after final retry = %d, want 0", len(tx.pending)) }

	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(77) || version != 1 {
		t.Fatalf("committed cell = (%#x, %#v), version %d; want VT_I4 77, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

var errExpectedClosedTransactionStage = &automationOwnedReferenceTestError{message: "expected closed transaction"}

type automationOwnedReferenceTestError struct { message string }

func (err *automationOwnedReferenceTestError) Error() string { return err.message }
