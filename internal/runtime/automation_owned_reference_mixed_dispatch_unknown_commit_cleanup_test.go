package runtime

import (
	"errors"
	"testing"
)

type mixedInterfaceReleaseState struct {
	calls int
	fail error
}

type mixedInterfaceReleaseObject struct {
	state *mixedInterfaceReleaseState
}

func (object *mixedInterfaceReleaseObject) CloneAutomationObjectReference() (Object, error) {
	return &mixedInterfaceReleaseObject{state: object.state}, nil
}

func (object *mixedInterfaceReleaseObject) Close() error {
	object.state.calls++
	if object.state.calls == 1 {
		return object.state.fail
	}
	return nil
}

func TestAutomationMixedDispatchUnknownCommitAggregatesCleanupFailures(t *testing.T) {
	unknownFailure := errors.New("VT_UNKNOWN superseded owner Release failed")
	dispatchFailure := errors.New("VT_DISPATCH superseded owner Release failed")
	unknownState := &mixedInterfaceReleaseState{fail: unknownFailure}
	dispatchState := &mixedInterfaceReleaseState{fail: dispatchFailure}

	unknownCell, err := NewAutomationOwnedReferenceCell(
		"mixed/dispatch-unknown/unknown",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: &mixedInterfaceReleaseObject{state: unknownState}},
	)
	if err != nil {
		t.Fatal(err)
	}
	dispatchCell, err := NewAutomationOwnedReferenceCell(
		"mixed/dispatch-unknown/dispatch",
		AutomationValue{VARTYPE: AutomationVTDispatch, Value: &mixedInterfaceReleaseObject{state: dispatchState}},
	)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := BeginAutomationOwnedReferenceTransaction(unknownCell, dispatchCell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		unknownCell:  {VARTYPE: AutomationVTI4, Value: int32(41)},
		dispatchCell: {VARTYPE: AutomationVTI4, Value: int32(42)},
	}); err != nil {
		t.Fatal(err)
	}

	commitErr := tx.Commit()
	var cleanupErr *AutomationOwnedReferenceCommitCleanupError
	if !errors.As(commitErr, &cleanupErr) {
		t.Fatalf("Commit error = %T (%v), want committed cleanup error", commitErr, commitErr)
	}
	if !errors.Is(commitErr, unknownFailure) {
		t.Fatalf("Commit error %v does not preserve VT_UNKNOWN Release failure", commitErr)
	}
	if !errors.Is(commitErr, dispatchFailure) {
		t.Fatalf("Commit error %v does not preserve VT_DISPATCH Release failure", commitErr)
	}

	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("transaction status = (%v, %v), want (committed, false)", state, complete)
	}

	// Publication has already happened despite the cleanup error. Retrying
	// releases must not publish either cell a second time or advance versions.
	for cell, want := range map[*AutomationOwnedReferenceCell]int32{
		unknownCell:  41,
		dispatchCell: 42,
	} {
		value, version, readErr := cell.Read()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if value.VARTYPE != AutomationVTI4 || value.Value != want || version != 1 {
			t.Fatalf("published cell %q = (%#x, %#v, version %d), want (VT_I4, %d, version 1)", cell.Identity(), value.VARTYPE, value.Value, version, want)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
			t.Fatal(closeErr)
		}
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("status after retry = (%v, %v), want (committed, true)", state, complete)
	}
	if unknownState.calls < 2 || dispatchState.calls < 2 {
		t.Fatalf("Release attempts unknown=%d dispatch=%d, want each class retried", unknownState.calls, dispatchState.calls)
	}

	for cell, want := range map[*AutomationOwnedReferenceCell]int32{
		unknownCell:  41,
		dispatchCell: 42,
	} {
		value, version, readErr := cell.Read()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if value.VARTYPE != AutomationVTI4 || value.Value != want || version != 1 {
			t.Fatalf("cleanup retry republished cell %q: (%#x, %#v, version %d)", cell.Identity(), value.VARTYPE, value.Value, version)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	if err := unknownCell.Close(); err != nil {
		t.Fatal(err)
	}
	if err := dispatchCell.Close(); err != nil {
		t.Fatal(err)
	}
}
