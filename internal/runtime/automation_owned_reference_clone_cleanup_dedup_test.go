package runtime

import (
	"errors"
	"testing"
)

func TestAutomationOwnedReferenceCloneCleanupQueueDeduplicatesIdentity(t *testing.T) {
	scope := &AutomationResourceScope{}
	calls := 0
	if _, err := scope.Own(func() error {
		calls++
		return errors.New("retry required")
	}); err != nil {
		t.Fatalf("register cleanup: %v", err)
	}
	cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: scope}
	tx := &AutomationOwnedReferenceTransaction{
		state: AutomationOwnedReferenceTransactionCommitted,
	}

	tx.mu.Lock()
	tx.enqueueCloneCleanupLocked(nil)
	tx.enqueueCloneCleanupLocked(&AutomationCloneError{Cause: errors.New("no cleanup")})
	tx.enqueueCloneCleanupLocked(cloneErr)
	tx.enqueueCloneCleanupLocked(cloneErr)
	tx.enqueueCloneCleanupLocked(cloneErr)
	queued := len(tx.pendingCloneCleanup)
	tx.mu.Unlock()
	if queued != 1 {
		t.Fatalf("queued clone cleanup obligations = %d, want 1", queued)
	}

	complete, err := tx.RetryCleanupStatus()
	if err == nil {
		t.Fatal("first cleanup should report the injected failure")
	}
	if complete {
		t.Fatal("first cleanup reported complete with a failed obligation")
	}
	if calls != 1 {
		t.Fatalf("cleanup callback calls after first pass = %d, want 1", calls)
	}

	// Duplicate references must not be restored when a failed obligation is
	// re-enqueued after the detached retry batch is processed.
	tx.mu.Lock()
	queued = len(tx.pendingCloneCleanup)
	tx.mu.Unlock()
	if queued != 1 {
		t.Fatalf("restored clone cleanup obligations = %d, want 1", queued)
	}
}
