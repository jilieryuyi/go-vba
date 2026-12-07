package runtime

import (
	"errors"
	"testing"
)

func TestAutomationOwnedReferenceRollbackOutcomeSurvivesCleanupRetry(t *testing.T) {
	transient := errors.New("transient rollback release failure")
	calls := 0
	scope := &AutomationResourceScope{}
	if _, err := scope.Own(func() error {
		calls++
		if calls == 1 {
			return transient
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	owner := &AutomationOwnedValue{cleanup: scope}
	tx := &AutomationOwnedReferenceTransaction{
		state: AutomationOwnedReferenceTransactionActive,
		snapshots: map[*AutomationOwnedReferenceCell]automationOwnedReferenceSnapshot{
			nil: {owner: owner},
		},
		staged: make(map[*AutomationOwnedReferenceCell]*AutomationOwnedValue),
	}

	if err := tx.Rollback(); !errors.Is(err, transient) {
		t.Fatalf("Rollback error = %v, want transient cleanup failure", err)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || complete {
		t.Fatalf("status after failed Rollback = (%v, %t), want (RolledBack, false)", state, complete)
	}
	if err := tx.Rollback(); err == nil {
		t.Fatal("second Rollback should reject an already terminal transaction")
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit should reject a rolled-back transaction")
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !complete {
		t.Fatalf("status after cleanup retry = (%v, %t), want (RolledBack, true)", state, complete)
	}
	if calls != 2 {
		t.Fatalf("cleanup callback calls = %d, want 2", calls)
	}
	if len(tx.pending) != 0 || len(tx.pendingOrder) != 0 {
		t.Fatalf("pending tracking after retry: owners=%d order=%d, want empty", len(tx.pending), len(tx.pendingOrder))
	}
}
