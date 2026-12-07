package runtime

import (
	"errors"
	"testing"
)

type panicOnceOwnedAutomationObject struct {
	attempts int
	panicErr error
}

func (object *panicOnceOwnedAutomationObject) CloneAutomationObjectReference() (Object, error) {
	return &panicOnceOwnedAutomationObject{panicErr: object.panicErr}, nil
}

func (object *panicOnceOwnedAutomationObject) Close() error {
	object.attempts++
	if object.attempts == 1 {
		panic(object.panicErr)
	}
	return nil
}

func TestAutomationOwnedValueRetriesOnlyPanickingCOMLeaf(t *testing.T) {
	panicCause := errors.New("native IUnknown::Release panic")
	completed := &automationOwnedObjectFixture{}
	panicking := &panicOnceOwnedAutomationObject{panicErr: panicCause}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: completed},
			{VARTYPE: AutomationVTDispatch, Value: panicking},
		},
	}
	owner, err := AdoptAutomationOwnedValue(value)
	if err != nil {
		t.Fatal(err)
	}

	firstErr := owner.Close()
	if !errors.Is(firstErr, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("first Close error = %v, want cleanup panic classification", firstErr)
	}
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want original panic cause", firstErr)
	}
	if completed.closed != 1 {
		t.Fatalf("completed leaf releases = %d, want 1", completed.closed)
	}
	if panicking.attempts != 1 {
		t.Fatalf("panicking leaf attempts = %d, want 1", panicking.attempts)
	}

	if err := owner.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if completed.closed != 1 {
		t.Fatalf("successful leaf was released again: %d", completed.closed)
	}
	if panicking.attempts != 2 {
		t.Fatalf("panicking leaf attempts after retry = %d, want 2", panicking.attempts)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("Close after successful retry: %v", err)
	}
	if panicking.attempts != 2 {
		t.Fatalf("successful retry repeated Release: attempts=%d", panicking.attempts)
	}
}
