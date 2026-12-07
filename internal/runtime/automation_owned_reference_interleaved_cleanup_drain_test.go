package runtime

import (
	"errors"
	"reflect"
	"testing"
)

func TestAutomationOwnedReferenceCleanupInterleavingDeduplicatesAndDrainsOrders(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	var order []string
	var nestedComplete bool
	var nestedErr error

	newCloneScope := &AutomationResourceScope{}
	newCloneCalls := 0
	if _, err := newCloneScope.Own(func() error {
		newCloneCalls++
		order = append(order, "new-clone")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	newClone := &AutomationCloneError{Cause: errors.New("new clone"), Cleanup: newCloneScope}

	oldOwnerScope := &AutomationResourceScope{}
	if _, err := oldOwnerScope.Own(func() error {
		order = append(order, "old-owner")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	oldOwner := &AutomationOwnedValue{cleanup: oldOwnerScope}

	originalCloneScope := &AutomationResourceScope{}
	if _, err := originalCloneScope.Own(func() error {
		order = append(order, "original-clone")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	originalClone := &AutomationCloneError{Cause: errors.New("original clone"), Cleanup: originalCloneScope}

	attempts := 0
	failingOwnerScope := &AutomationResourceScope{}
	if _, err := failingOwnerScope.Own(func() error {
		attempts++
		order = append(order, "failing-owner")
		if attempts == 1 {
			nestedComplete, nestedErr = tx.RetryCleanupStatus()
			tx.mu.Lock()
			tx.enqueueCloneCleanupLocked(newClone)
			tx.enqueueCloneCleanupLocked(newClone)
			tx.mu.Unlock()
			return errors.New("transient release failure")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	failingOwner := &AutomationOwnedValue{cleanup: failingOwnerScope}

	tx = &AutomationOwnedReferenceTransaction{
		state: AutomationOwnedReferenceTransactionCommitted,
		pending: []*AutomationOwnedValue{oldOwner, failingOwner},
		pendingCloneCleanup: []*AutomationCloneError{originalClone},
	}
	// Seed acquisition order explicitly so this test checks the ordering
	// contract rather than relying on legacy queue initialization order.
	tx.mu.Lock()
	tx.assignPendingOrderLocked(oldOwner)      // sequence 1
	tx.assignCloneCleanupOrderLocked(originalClone) // sequence 2
	tx.assignPendingOrderLocked(failingOwner)  // sequence 3
	tx.mu.Unlock()

	complete, err := tx.RetryCleanupStatus()
	if complete || err == nil {
		t.Fatalf("first cleanup = (%t, %v), want incomplete with transient failure", complete, err)
	}
	if nestedComplete || nestedErr != nil {
		t.Fatalf("reentrant cleanup status = (%t, %v), want (false, nil)", nestedComplete, nestedErr)
	}
	if !reflect.DeepEqual(order, []string{"failing-owner", "original-clone", "old-owner"}) {
		t.Fatalf("first pass order = %v", order)
	}
	if len(tx.pending) != 1 || tx.pending[0] != failingOwner {
		t.Fatalf("pending owners after first pass = %v, want only failing owner", tx.pending)
	}
	if len(tx.pendingCloneCleanup) != 1 || tx.pendingCloneCleanup[0] != newClone {
		t.Fatalf("pending clone cleanup after first pass = %v, want one deduplicated new clone", tx.pendingCloneCleanup)
	}
	if len(tx.pendingOrder) != 1 || len(tx.pendingCloneOrder) != 1 {
		t.Fatalf("order maps after first pass = owners:%d clones:%d, want 1 each", len(tx.pendingOrder), len(tx.pendingCloneOrder))
	}

	complete, err = tx.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("second cleanup = (%t, %v), want complete", complete, err)
	}
	want := []string{"failing-owner", "original-clone", "old-owner", "new-clone", "failing-owner"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("all cleanup order = %v, want %v", order, want)
	}
	if newCloneCalls != 1 || attempts != 2 {
		t.Fatalf("new clone calls=%d failing owner attempts=%d, want 1 and 2", newCloneCalls, attempts)
	}
	if len(tx.pending) != 0 || len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("queues not drained: owners=%d clones=%d", len(tx.pending), len(tx.pendingCloneCleanup))
	}
	if len(tx.pendingOrder) != 0 || len(tx.pendingCloneOrder) != 0 {
		t.Fatalf("order maps not drained: owners=%d clones=%d", len(tx.pendingOrder), len(tx.pendingCloneOrder))
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("LifecycleStatus = (%s, %t), want committed and complete", state, cleanupComplete)
	}
}
