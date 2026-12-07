package runtime

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceTransactionReentrantStageDuringCommitQueuesCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	stageResult := make(chan error, 1)
	var tx *AutomationOwnedReferenceTransaction
	var cell *AutomationOwnedReferenceCell
	var err error
	var startOnce sync.Once
	var reenterOnce sync.Once
	var lateMu sync.Mutex
	lateReleaseCount := 0

	lateValue := AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &closeDuringRetryReference{onClose: func() error {
			lateMu.Lock()
			lateReleaseCount++
			lateMu.Unlock()
			return nil
		}},
	}
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/reentrant-stage", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &closeDuringRetryReference{onClose: func() error {
			startOnce.Do(func() { close(started) })
			reenterOnce.Do(func() {
				<-release
				stageResult <- tx.Stage(cell, lateValue)
			})
			return nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		t.Fatalf("Stage replacement: %v", err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter the old owner's Release callback")
	}

	rollbackDone := make(chan error, 1)
	go func() { rollbackDone <- tx.Rollback() }()
	select {
	case err := <-rollbackDone:
		if err == nil {
			t.Fatal("Rollback succeeded after Commit had already published the transaction")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Rollback blocked behind Commit's external Release callback")
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- tx.RetryCleanup() }()
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("concurrent RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanup blocked behind Commit's active Release callback")
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("LifecycleStatus during Commit cleanup = (%v, %v), want (committed, false)", state, complete)
	}

	close(release)
	select {
	case err := <-commitDone:
		if err != nil {
			t.Fatalf("Commit: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after Release callback was unblocked")
	}
	if err := <-stageResult; err == nil {
		t.Fatal("reentrant Stage after Commit unexpectedly succeeded")
	}

	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("LifecycleStatus after reentrant Stage = (%v, %v), want (committed, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup for reentrant rejected Stage: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("final LifecycleStatus = (%v, %v), want (committed, true)", state, complete)
	}

	lateMu.Lock()
	defer lateMu.Unlock()
	if lateReleaseCount != 1 {
		t.Fatalf("late owner's Release count = %d, want 1", lateReleaseCount)
	}
}


func TestAutomationOwnedReferenceTransactionReentrantStageReleaseFailureIsRetryable(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	stageResult := make(chan error, 1)
	var tx *AutomationOwnedReferenceTransaction
	var cell *AutomationOwnedReferenceCell
	var err error
	var startOnce sync.Once
	var lateMu sync.Mutex
	lateReleaseCount := 0

	lateOwner := &closeDuringRetryReference{onClose: func() error {
		lateMu.Lock()
		defer lateMu.Unlock()
		lateReleaseCount++
		if lateReleaseCount == 1 {
			return errors.New("injected late Release failure")
		}
		return nil
	}}
	lateValue := AutomationValue{VARTYPE: AutomationVTUnknown, Value: lateOwner}
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/reentrant-stage-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &closeDuringRetryReference{onClose: func() error {
			startOnce.Do(func() { close(started) })
			<-release
			stageResult <- tx.Stage(cell, lateValue)
			return nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil {
		t.Fatalf("Stage replacement: %v", err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter the old owner's Release callback")
	}
	close(release)
	select {
	case err := <-commitDone:
		if err != nil {
			t.Fatalf("Commit: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after callback release")
	}
	if err := <-stageResult; err == nil {
		t.Fatal("Stage after Commit unexpectedly succeeded")
	}

	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("status before retry = (%v, %v), want (committed, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err == nil {
		t.Fatal("first RetryCleanup succeeded; want injected Release failure")
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("status after failed retry = (%v, %v), want (committed, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("second RetryCleanup: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("final status = (%v, %v), want (committed, true)", state, complete)
	}
	lateMu.Lock()
	defer lateMu.Unlock()
	if lateReleaseCount != 2 {
		t.Fatalf("late owner Release count = %d, want 2 (failed attempt + successful retry)", lateReleaseCount)
	}
}
