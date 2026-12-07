package runtime

import (
	"errors"
	"reflect"
	"testing"
)

func TestAutomationOwnedReferenceCrossClassCleanupPanicRetainsBothObligations(t *testing.T) {
	t.Run("owner panic after enqueuing clone", func(t *testing.T) {
		var tx *AutomationOwnedReferenceTransaction
		panicCause := errors.New("owner Release panic")
		var order []string
		cloneScope := &AutomationResourceScope{}
		cloneCalls := 0
		if _, err := cloneScope.Own(func() error {
			cloneCalls++
			order = append(order, "clone")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: cloneScope}
		ownerScope := &AutomationResourceScope{}
		ownerCalls := 0
		if _, err := ownerScope.Own(func() error {
			ownerCalls++
			order = append(order, "owner")
			tx.mu.Lock()
			tx.enqueueCloneCleanupLocked(cloneErr)
			tx.mu.Unlock()
			if ownerCalls == 1 {
				panic(panicCause)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		owner := &AutomationOwnedValue{cleanup: ownerScope}
		tx = &AutomationOwnedReferenceTransaction{state: AutomationOwnedReferenceTransactionCommitted, pending: []*AutomationOwnedValue{owner}}

		complete, err := tx.RetryCleanupStatus()
		if complete || !errors.Is(err, ErrAutomationResourceCleanupPanicked) || !errors.Is(err, panicCause) {
			t.Fatalf("first cleanup = (%t, %v), want incomplete classified panic", complete, err)
		}
		if len(tx.pending) != 1 || tx.pending[0] != owner || len(tx.pendingCloneCleanup) != 1 || tx.pendingCloneCleanup[0] != cloneErr {
			t.Fatalf("pending obligations after panic: owners=%d clones=%d", len(tx.pending), len(tx.pendingCloneCleanup))
		}
		complete, err = tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("retry cleanup = (%t, %v), want complete", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"owner", "clone", "owner"}) {
			t.Fatalf("callback order = %v, want [owner clone owner]", order)
		}
		if ownerCalls != 2 || cloneCalls != 1 {
			t.Fatalf("callback attempts owner=%d clone=%d, want 2 and 1", ownerCalls, cloneCalls)
		}
	})

	t.Run("clone panic after enqueuing owner", func(t *testing.T) {
		var tx *AutomationOwnedReferenceTransaction
		panicCause := errors.New("clone Release panic")
		var order []string
		ownerScope := &AutomationResourceScope{}
		ownerCalls := 0
		if _, err := ownerScope.Own(func() error {
			ownerCalls++
			order = append(order, "owner")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		owner := &AutomationOwnedValue{cleanup: ownerScope}
		cloneScope := &AutomationResourceScope{}
		cloneCalls := 0
		if _, err := cloneScope.Own(func() error {
			cloneCalls++
			order = append(order, "clone")
			tx.retainPending(owner)
			if cloneCalls == 1 {
				panic(panicCause)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: cloneScope}
		tx = &AutomationOwnedReferenceTransaction{state: AutomationOwnedReferenceTransactionCommitted, pendingCloneCleanup: []*AutomationCloneError{cloneErr}}

		complete, err := tx.RetryCleanupStatus()
		if complete || !errors.Is(err, ErrAutomationResourceCleanupPanicked) || !errors.Is(err, panicCause) {
			t.Fatalf("first cleanup = (%t, %v), want incomplete classified panic", complete, err)
		}
		if len(tx.pending) != 1 || tx.pending[0] != owner || len(tx.pendingCloneCleanup) != 1 || tx.pendingCloneCleanup[0] != cloneErr {
			t.Fatalf("pending obligations after panic: owners=%d clones=%d", len(tx.pending), len(tx.pendingCloneCleanup))
		}
		complete, err = tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("retry cleanup = (%t, %v), want complete", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"clone", "owner", "clone"}) {
			t.Fatalf("callback order = %v, want [clone owner clone]", order)
		}
		if ownerCalls != 1 || cloneCalls != 2 {
			t.Fatalf("callback attempts owner=%d clone=%d, want 1 and 2", ownerCalls, cloneCalls)
		}
	})
}
