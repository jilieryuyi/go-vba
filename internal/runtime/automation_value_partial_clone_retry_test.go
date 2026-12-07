package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type partialAutomationCloneRetryObject struct {
	name string
	state *partialAutomationCloneRetryState
	returnClone *partialAutomationCloneRetryObject
	returnErr error
	failCloseOnce bool
}

type partialAutomationCloneRetryState struct {
	order []string
	calls map[string]int
}

func (object *partialAutomationCloneRetryObject) CloneAutomationObjectReference() (Object, error) {
	if object.returnClone != nil || object.returnErr != nil {
		return object.returnClone, object.returnErr
	}
	clone := &partialAutomationCloneRetryObject{name: object.name, state: object.state}
	object.returnClone = clone
	return clone, nil
}

func (object *partialAutomationCloneRetryObject) Close() error {
	if object.state == nil {
		return nil
	}
	object.state.calls[object.name]++
	object.state.order = append(object.state.order, object.name)
	if object.failCloseOnce && object.state.calls[object.name] == 1 {
		return errors.New("injected partial clone Close failure")
	}
	return nil
}

func TestCloneOwnedAutomationValueRetainsPartialCloneReturnedWithError(t *testing.T) {
	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	earlierClone := &partialAutomationCloneRetryObject{name: "EarlierClone", state: state}
	partialClone := &partialAutomationCloneRetryObject{name: "PartialClone", state: state, failCloseOnce: true}
	providerErr := errors.New("provider returned a partial clone")
	earlierSource := &partialAutomationCloneRetryObject{name: "EarlierSource", state: state}
	partialSource := &partialAutomationCloneRetryObject{
		name: "PartialSource", state: state,
		returnClone: partialClone, returnErr: providerErr,
	}
	// The first source returns an ordinary successful clone. The second source
	// returns a non-nil owned clone together with an error.
	earlierSource.returnClone = earlierClone
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: earlierSource},
			{VARTYPE: AutomationVTDispatch, Value: partialSource},
		},
	}

	_, err := CloneOwnedAutomationValue(value)
	if !errors.Is(err, providerErr) {
		t.Fatalf("clone error = %v, want provider error", err)
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) {
		t.Fatalf("clone error type = %T, want *AutomationCloneError", err)
	}
	if got, want := state.order, []string{"PartialClone", "EarlierClone"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rollback order = %v, want %v", got, want)
	}
	if state.calls["PartialClone"] != 1 || state.calls["EarlierClone"] != 1 {
		t.Fatalf("rollback calls = %#v, want one attempt for each acquired clone", state.calls)
	}

	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("retry partial clone cleanup: %v", err)
	}
	if got, want := state.order, []string{"PartialClone", "EarlierClone", "PartialClone"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("release order after retry = %v, want %v", got, want)
	}
	if state.calls["PartialClone"] != 2 || state.calls["EarlierClone"] != 1 {
		t.Fatalf("release calls after retry = %#v, want PartialClone=2 EarlierClone=1", state.calls)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("idempotent cleanup retry: %v", err)
	}
	if state.calls["PartialClone"] != 2 || state.calls["EarlierClone"] != 1 {
		t.Fatalf("release calls after idempotent retry = %#v", state.calls)
	}
}
