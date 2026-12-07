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

func TestAutomationOwnedReferenceBeginRetainsNestedCloneRollbackFailure(t *testing.T) {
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
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/nested-clone-rollback", value)
	if err != nil {
		t.Fatal(err)
	}

	_, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err == nil {
		t.Fatal("Begin should fail when the second nested clone fails")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("Begin error should expose retained clone cleanup, got %T: %v", err, err)
	}
	if rollbackCalls != 1 {
		t.Fatalf("rollback Release attempts = %d, want 1", rollbackCalls)
	}
	if len(cell.pending) != 1 {
		t.Fatalf("retained source owners = %d, want 1", len(cell.pending))
	}

	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if rollbackCalls != 3 {
		t.Fatalf("Release attempts after retry = %d, want 3 (source plus failed clone)", rollbackCalls)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending owners after retry = %d, want 0", len(cell.pending))
	}
}
