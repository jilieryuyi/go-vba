package runtime

import (
	"errors"
	"reflect"
	"testing"
)

func TestAutomationOwnedReferenceCleanupCallbacksCanEnqueueOtherObligationClass(t *testing.T) {
	t.Run("owner callback enqueues clone cleanup", func(t *testing.T) {
		var tx *AutomationOwnedReferenceTransaction
		var order []string
		cloneScope := &AutomationResourceScope{}
		if _, err := cloneScope.Own(func() error {
			order = append(order, "clone")
			return nil
		}); err != nil {
			t.Fatalf("register clone cleanup: %v", err)
		}
		cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: cloneScope}
		ownerScope := &AutomationResourceScope{}
		if _, err := ownerScope.Own(func() error {
			order = append(order, "owner")
			tx.mu.Lock()
			tx.enqueueCloneCleanupLocked(cloneErr)
			tx.mu.Unlock()
			return nil
		}); err != nil {
			t.Fatalf("register owner cleanup: %v", err)
		}
		owner := &AutomationOwnedValue{cleanup: ownerScope}
		tx = &AutomationOwnedReferenceTransaction{
			state: AutomationOwnedReferenceTransactionCommitted,
			pending: []*AutomationOwnedValue{owner},
		}
		complete, err := tx.RetryCleanupStatus()
		if err != nil || complete {
			t.Fatalf("first cleanup = (%t, %v), want incomplete because callback enqueued clone work", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"owner"}) {
			t.Fatalf("first pass order = %v, want [owner]", order)
		}
		complete, err = tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("second cleanup = (%t, %v), want complete", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"owner", "clone"}) {
			t.Fatalf("all callback order = %v, want [owner clone]", order)
		}
	})

	t.Run("clone callback enqueues owner cleanup", func(t *testing.T) {
		var tx *AutomationOwnedReferenceTransaction
		var order []string
		ownerScope := &AutomationResourceScope{}
		if _, err := ownerScope.Own(func() error {
			order = append(order, "owner")
			return nil
		}); err != nil {
			t.Fatalf("register owner cleanup: %v", err)
		}
		owner := &AutomationOwnedValue{cleanup: ownerScope}
		cloneScope := &AutomationResourceScope{}
		if _, err := cloneScope.Own(func() error {
			order = append(order, "clone")
			tx.retainPending(owner)
			return nil
		}); err != nil {
			t.Fatalf("register clone cleanup: %v", err)
		}
		cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: cloneScope}
		tx = &AutomationOwnedReferenceTransaction{
			state: AutomationOwnedReferenceTransactionCommitted,
			pendingCloneCleanup: []*AutomationCloneError{cloneErr},
		}
		complete, err := tx.RetryCleanupStatus()
		if err != nil || complete {
			t.Fatalf("first cleanup = (%t, %v), want incomplete because callback enqueued owner work", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"clone"}) {
			t.Fatalf("first pass order = %v, want [clone]", order)
		}
		complete, err = tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("second cleanup = (%t, %v), want complete", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"clone", "owner"}) {
			t.Fatalf("all callback order = %v, want [clone owner]", order)
		}
	})
}
