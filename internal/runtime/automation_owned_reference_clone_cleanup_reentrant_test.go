package runtime

import (
	"errors"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceCloneCleanupStatusIsReentrant(t *testing.T) {
	tx := &AutomationOwnedReferenceTransaction{
		state: AutomationOwnedReferenceTransactionCommitted,
	}
	scope := &AutomationResourceScope{}
	callbackCalls := 0
	reentrantComplete := true
	var reentrantErr error
	_, err := scope.Own(func() error {
		callbackCalls++
		complete, nestedErr := tx.RetryCleanupStatus()
		reentrantComplete = complete
		reentrantErr = nestedErr
		if callbackCalls == 1 {
			return errors.New("transient clone rollback Release failure")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("register clone rollback cleanup: %v", err)
	}
	cloneErr := &AutomationCloneError{
		Cause:   errors.New("clone provider failed"),
		Cleanup: scope,
	}
	tx.pendingCloneCleanup = []*AutomationCloneError{cloneErr}

	firstDone := make(chan struct {
		complete bool
		err      error
	}, 1)
	go func() {
		complete, retryErr := tx.RetryCleanupStatus()
		firstDone <- struct {
			complete bool
			err      error
		}{complete: complete, err: retryErr}
	}()
	select {
	case first := <-firstDone:
		if first.err == nil {
			t.Fatal("first retry should preserve the injected clone rollback failure")
		}
		if first.complete {
			t.Fatal("first retry reported complete with clone cleanup pending")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanupStatus deadlocked when clone cleanup re-entered the transaction")
	}
	if reentrantComplete {
		t.Fatal("reentrant status reported complete while clone cleanup was active")
	}
	if reentrantErr != nil {
		t.Fatalf("reentrant status error = %v, want nil", reentrantErr)
	}
	if callbackCalls != 1 {
		t.Fatalf("clone cleanup callback calls after first pass = %d, want 1", callbackCalls)
	}
	if len(tx.pendingCloneCleanup) != 1 || tx.pendingCloneCleanup[0] != cloneErr {
		t.Fatalf("pending clone cleanup = %v, want original clone error retained once", tx.pendingCloneCleanup)
	}

	complete, err := tx.RetryCleanupStatus()
	if err != nil {
		t.Fatalf("second retry: %v", err)
	}
	if !complete {
		t.Fatal("second retry did not drain clone cleanup")
	}
	if callbackCalls != 2 {
		t.Fatalf("clone cleanup callback calls after retry = %d, want 2", callbackCalls)
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("LifecycleStatus = (%s, %t), want (committed, true)", state, cleanupComplete)
	}
	if len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup after retry = %d, want 0", len(tx.pendingCloneCleanup))
	}
}
