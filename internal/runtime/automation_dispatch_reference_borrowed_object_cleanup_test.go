package runtime

import (
	"testing"
)

type dispatchBorrowedOwnedObject struct {
	closeCalls int
}

func (object *dispatchBorrowedOwnedObject) CloneAutomationObjectReference() (Object, error) {
	return &dispatchBorrowedOwnedObject{}, nil
}

func (object *dispatchBorrowedOwnedObject) Close() error {
	object.closeCalls++
	return nil
}

func TestAutomationDispatchWriteBackPreparationFailureDoesNotCloseBorrowedCellObject(t *testing.T) {
	borrowed := &dispatchBorrowedOwnedObject{}
	firstValue := ObjectValue(borrowed)
	secondValue := Long(2)
	first := &automationDispatchReferenceStub{identity: "borrowed-object", value: &firstValue}
	second := &automationDispatchReferenceStub{identity: "malformed-later-value", value: &secondValue}

	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "object", ByReference: true, Reference: first},
			{Name: "number", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTDispatch, AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}

	// The ordinary AutomationReferenceCell stores a shallow value snapshot.
	// Its object payload is borrowed from the caller reference, not an
	// independently acquired COM reference owned by this dispatch set.
	cell := set.ByArgument[1].Cell
	cell.mu.Lock()
	cell.value = AutomationValue{VARTYPE: AutomationVTI4, Value: "malformed"}
	cell.mu.Unlock()

	if err := set.WriteBack(); err == nil {
		t.Fatal("WriteBack unexpectedly accepted malformed later cell value")
	}
	if borrowed.closeCalls != 0 {
		t.Fatalf("preparation rollback closed borrowed caller object %d times, want 0", borrowed.closeCalls)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatalf("preparation failure performed host writes: first=%d second=%d", first.writes, second.writes)
	}
	if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetBound || status.PendingCompensations != 0 {
		t.Fatalf("status after preparation failure = %+v, want open bound set without compensations", status)
	}
}
