package runtime

import (
	"errors"
	"testing"
)

type nestedCloneRollbackObject struct {
	closeCalls     *int
	failClone      bool
	failFirstClose bool
}

func (o *nestedCloneRollbackObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone {
		return nil, errors.New("injected nested clone failure")
	}
	return &nestedCloneRollbackObject{closeCalls: o.closeCalls, failFirstClose: o.failFirstClose}, nil
}

func (o *nestedCloneRollbackObject) Close() error {
	if o.closeCalls == nil {
		return nil
	}
	*o.closeCalls++
	if o.failFirstClose && *o.closeCalls == 1 {
		return errors.New("injected rollback Release failure")
	}
	return nil
}

func TestAutomationOwnedValueSnapshotRetainsNestedCloneRollbackFailure(t *testing.T) {
	rollbackCalls := 0
	first := &nestedCloneRollbackObject{closeCalls: &rollbackCalls, failFirstClose: true}
	second := &nestedCloneRollbackObject{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTDispatch, Value: second},
		},
	}
	owner, err := AdoptAutomationOwnedValue(value)
	if err != nil {
		t.Fatal(err)
	}

	_, err = owner.Snapshot()
	if err == nil {
		t.Fatal("Snapshot should fail when the second nested clone fails")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("Snapshot error should expose retained clone cleanup, got %T: %v", err, err)
	}
	if rollbackCalls != 1 {
		t.Fatalf("rollback Release attempts = %d, want 1", rollbackCalls)
	}

	if err := owner.RetryPendingCleanup(); err != nil {
		t.Fatalf("RetryPendingCleanup: %v", err)
	}
	if rollbackCalls != 2 {
		t.Fatalf("rollback Release attempts after retry = %d, want 2", rollbackCalls)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("Close source owner: %v", err)
	}
}
