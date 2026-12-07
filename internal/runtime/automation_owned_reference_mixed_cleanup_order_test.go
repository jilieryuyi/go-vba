package runtime

import (
	"errors"
	"reflect"
	"testing"
)

func TestAutomationOwnedReferenceRetryCleanupUsesUnifiedLIFOOrder(t *testing.T) {
	var order []string
	ownerCalls, cloneCalls := 0, 0

	ownerScope := &AutomationResourceScope{}
	if _, err := ownerScope.Own(func() error {
		order = append(order, "owner")
		ownerCalls++
		if ownerCalls == 1 {
			return errors.New("owner release retry")
		}
		return nil
	}); err != nil {
		t.Fatalf("register owner cleanup: %v", err)
	}
	cloneScope := &AutomationResourceScope{}
	if _, err := cloneScope.Own(func() error {
		order = append(order, "clone")
		cloneCalls++
		if cloneCalls == 1 {
			return errors.New("clone rollback retry")
		}
		return nil
	}); err != nil {
		t.Fatalf("register clone cleanup: %v", err)
	}

	cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: cloneScope}
	owner := &AutomationOwnedValue{cleanup: ownerScope}
	tx := &AutomationOwnedReferenceTransaction{
		state: AutomationOwnedReferenceTransactionCommitted,
		pending: []*AutomationOwnedValue{owner},
	}
	tx.mu.Lock()
	tx.enqueueCloneCleanupLocked(cloneErr) // acquired first
	tx.mu.Unlock()

	complete, err := tx.RetryCleanupStatus()
	if err == nil || complete {
		t.Fatalf("first cleanup = (%t, %v), want incomplete with both transient failures", complete, err)
	}
	want := []string{"owner", "clone"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("first cleanup order = %v, want reverse acquisition order %v", order, want)
	}

	order = nil
	complete, err = tx.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("second cleanup = (%t, %v), want complete", complete, err)
	}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", order, want)
	}
	if ownerCalls != 2 || cloneCalls != 2 {
		t.Fatalf("cleanup calls owner=%d clone=%d, want 2 each", ownerCalls, cloneCalls)
	}
	if len(tx.pending) != 0 || len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending owners=%d clone scopes=%d, want both empty", len(tx.pending), len(tx.pendingCloneCleanup))
	}
}
