package runtime

import (
	"errors"
	"testing"
)

func TestAutomationOwnedReferenceCloneCleanupDoesNotRequeueItsInFlightIdentity(t *testing.T) {
	t.Run("successful in-flight self enqueue is coalesced", func(t *testing.T) {
		tx := &AutomationOwnedReferenceTransaction{state: AutomationOwnedReferenceTransactionCommitted}
		calls := 0
		var cloneErr *AutomationCloneError
		scope := &AutomationResourceScope{}
		if _, err := scope.Own(func() error {
			calls++
			tx.mu.Lock()
			tx.enqueueCloneCleanupLocked(cloneErr)
			tx.mu.Unlock()
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		cloneErr = &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: scope}
		tx.mu.Lock()
		tx.enqueueCloneCleanupLocked(cloneErr)
		tx.mu.Unlock()

		complete, err := tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("RetryCleanupStatus = (%t, %v), want complete", complete, err)
		}
		if calls != 1 {
			t.Fatalf("cleanup callback calls = %d, want 1", calls)
		}
		if len(tx.pendingCloneCleanup) != 0 || len(tx.pendingCloneOrder) != 0 || len(tx.inFlightCloneCleanup) != 0 {
			t.Fatalf("clone tracking not drained: queue=%d order=%d in-flight=%d", len(tx.pendingCloneCleanup), len(tx.pendingCloneOrder), len(tx.inFlightCloneCleanup))
		}
	})

	t.Run("failed in-flight self enqueue is restored once", func(t *testing.T) {
		tx := &AutomationOwnedReferenceTransaction{state: AutomationOwnedReferenceTransactionCommitted}
		transient := errors.New("transient clone release failure")
		calls := 0
		var cloneErr *AutomationCloneError
		scope := &AutomationResourceScope{}
		if _, err := scope.Own(func() error {
			calls++
			tx.mu.Lock()
			tx.enqueueCloneCleanupLocked(cloneErr)
			tx.mu.Unlock()
			if calls == 1 {
				return transient
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		cloneErr = &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: scope}
		tx.mu.Lock()
		tx.enqueueCloneCleanupLocked(cloneErr)
		tx.mu.Unlock()

		complete, err := tx.RetryCleanupStatus()
		if complete || !errors.Is(err, transient) {
			t.Fatalf("first RetryCleanupStatus = (%t, %v), want incomplete transient failure", complete, err)
		}
		if len(tx.pendingCloneCleanup) != 1 || tx.pendingCloneCleanup[0] != cloneErr {
			t.Fatalf("failed clone obligations = %v, want exactly one original identity", tx.pendingCloneCleanup)
		}
		if len(tx.pendingCloneOrder) != 1 || len(tx.inFlightCloneCleanup) != 0 {
			t.Fatalf("tracking after failure: order=%d in-flight=%d, want 1 and 0", len(tx.pendingCloneOrder), len(tx.inFlightCloneCleanup))
		}

		complete, err = tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("second RetryCleanupStatus = (%t, %v), want complete", complete, err)
		}
		if calls != 2 {
			t.Fatalf("cleanup callback calls = %d, want 2", calls)
		}
		if len(tx.pendingCloneCleanup) != 0 || len(tx.pendingCloneOrder) != 0 || len(tx.inFlightCloneCleanup) != 0 {
			t.Fatalf("tracking after retry not drained: queue=%d order=%d in-flight=%d", len(tx.pendingCloneCleanup), len(tx.pendingCloneOrder), len(tx.inFlightCloneCleanup))
		}
	})
}
