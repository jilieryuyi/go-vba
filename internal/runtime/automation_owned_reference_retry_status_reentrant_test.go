package runtime

import (
	"testing"
)

func TestAutomationOwnedReferenceRetryCleanupStatusIsReentrantAndNonBlocking(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	var callbackCalls int
	var reentrantComplete bool
	var reentrantErr error

	object := &reentrantAutomationOwnedValueObject{failFirst: true}
	object.onClose = func() error {
		callbackCalls++
		complete, err := tx.RetryCleanupStatus()
		reentrantComplete = complete
		reentrantErr = err
		return nil
	}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   object,
	})
	if err != nil {
		t.Fatalf("adopt pending owner: %v", err)
	}

	tx = &AutomationOwnedReferenceTransaction{
		state:   AutomationOwnedReferenceTransactionCommitted,
		pending: []*AutomationOwnedValue{owner},
	}

	complete, err := tx.RetryCleanupStatus()
	if err == nil {
		t.Fatal("first cleanup should preserve the injected Release failure")
	}
	if complete {
		t.Fatal("cleanup reported complete after a failed Release")
	}
	if reentrantComplete {
		t.Fatal("reentrant RetryCleanupStatus reported complete while the outer pass was active")
	}
	if reentrantErr != nil {
		t.Fatalf("reentrant RetryCleanupStatus error = %v, want nil and incomplete status", reentrantErr)
	}
	if callbackCalls != 1 {
		t.Fatalf("Release callback calls after first pass = %d, want 1", callbackCalls)
	}
	if len(tx.pending) != 1 || tx.pending[0] != owner {
		t.Fatalf("pending after failed pass = %v, want the original owner retained once", tx.pending)
	}

	complete, err = tx.RetryCleanupStatus()
	if err != nil {
		t.Fatalf("second cleanup: %v", err)
	}
	if !complete {
		t.Fatal("cleanup did not report complete after the owner was released")
	}
	if callbackCalls != 2 {
		t.Fatalf("Release callback calls after retry = %d, want 2", callbackCalls)
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("LifecycleStatus = (%s, %t), want (committed, true)", state, cleanupComplete)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending after successful retry = %d, want 0", len(tx.pending))
	}
}
