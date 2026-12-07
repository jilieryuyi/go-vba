package runtime

import (
	"errors"
	"testing"
)

type panicCloneAutomationReferenceState struct {
	closeCalls int
}

type panicCloneAutomationReference struct {
	state *panicCloneAutomationReferenceState
	failFirstClose bool
	panicValue error
}

func (reference *panicCloneAutomationReference) CloneAutomationObjectReference() (Object, error) {
	if reference.panicValue != nil {
		panic(reference.panicValue)
	}
	return &panicCloneAutomationReference{state: reference.state, failFirstClose: reference.failFirstClose}, nil
}

func (reference *panicCloneAutomationReference) Close() error {
	reference.state.closeCalls++
	if reference.failFirstClose && reference.state.closeCalls == 1 {
		return errors.New("injected rollback Release failure after clone panic")
	}
	return nil
}

func TestCloneOwnedAutomationValueRollsBackEarlierReferencesWhenLaterClonePanics(t *testing.T) {
	panicCause := errors.New("injected native AddRef panic")
	state := &panicCloneAutomationReferenceState{}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: &panicCloneAutomationReference{
				state: state,
				failFirstClose: true,
			}},
			{VARTYPE: AutomationVTDispatch, Value: &panicCloneAutomationReference{
				state: state,
				panicValue: panicCause,
			}},
		},
	}

	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("CloneOwnedAutomationValue should return an error when a native clone panics")
	}
	if !errors.Is(err, panicCause) {
		t.Fatalf("clone error %v does not preserve the original panic", err)
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("clone error should retain failed rollback cleanup, got %T: %v", err, err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("rollback Release calls = %d, want one failed attempt", state.closeCalls)
	}

	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("retry rollback cleanup: %v", err)
	}
	if state.closeCalls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", state.closeCalls)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("idempotent rollback cleanup retry: %v", err)
	}
	if state.closeCalls != 2 {
		t.Fatalf("idempotent retry repeated successful Release: %d calls", state.closeCalls)
	}
}
