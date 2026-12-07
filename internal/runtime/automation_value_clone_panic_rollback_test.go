package runtime

import (
	"errors"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

type panicCloneAutomationReferenceState struct {
	closeCalls int
	events *[]string
}

type panicCloneAutomationReference struct {
	state *panicCloneAutomationReferenceState
	failFirstClose bool
	panicValue error
	panicPayload any
	panicEnabled bool
	panicClose bool
	closePanic error
	label string
}

func (reference *panicCloneAutomationReference) CloneAutomationObjectReference() (Object, error) {
	if reference.panicEnabled {
		panic(reference.panicPayload)
	}
	if reference.panicValue != nil {
		panic(reference.panicValue)
	}
	return &panicCloneAutomationReference{state: reference.state, failFirstClose: reference.failFirstClose, panicClose: reference.panicClose, closePanic: reference.closePanic, label: reference.label}, nil
}

func (reference *panicCloneAutomationReference) Close() error {
	reference.state.closeCalls++
	if reference.state.events != nil { *reference.state.events = append(*reference.state.events, reference.label) }
	if reference.panicClose {
		reference.panicClose = false
		panic(reference.closePanic)
	}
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

func TestCloneOwnedAutomationValueRetainsRollbackReleasePanicForRetry(t *testing.T) {
	clonePanic := errors.New("injected native clone panic")
	releasePanic := errors.New("injected native Release panic")
	state := &panicCloneAutomationReferenceState{}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: &panicCloneAutomationReference{
				state: state,
				panicClose: true,
				closePanic: releasePanic,
			}},
			{VARTYPE: AutomationVTDispatch, Value: &panicCloneAutomationReference{
				state: state,
				panicValue: clonePanic,
			}},
		},
	}

	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("CloneOwnedAutomationValue should return an error after clone panic")
	}
	if !errors.Is(err, clonePanic) {
		t.Fatalf("clone panic cause was lost: %v", err)
	}
	if !errors.Is(err, releasePanic) || !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("rollback Release panic was not retained: %v", err)
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("expected retryable clone cleanup, got %T: %v", err, err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("Release calls after initial rollback = %d, want 1", state.closeCalls)
	}
	if retryErr := cloneErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("retry cleanup after Release panic: %v", retryErr)
	}
	if state.closeCalls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", state.closeCalls)
	}
	if retryErr := cloneErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("idempotent cleanup retry: %v", retryErr)
	}
	if state.closeCalls != 2 {
		t.Fatalf("successful Release was repeated: %d calls", state.closeCalls)
	}
}


type panicCloneCloseOnlyResult struct {
	closeCalls int
	panicCause error
	panicOnce bool
}

func (result *panicCloneCloseOnlyResult) Close() error {
	result.closeCalls++
	if result.panicOnce {
		result.panicOnce = false
		panic(result.panicCause)
	}
	return nil
}

type panicCloneInvalidResultProvider struct {
	result Object
}

func (provider *panicCloneInvalidResultProvider) CloneAutomationObjectReference() (Object, error) {
	return provider.result, nil
}

func (provider *panicCloneInvalidResultProvider) Close() error { return nil }

func TestCloneOwnedAutomationValueRetainsPanicClosingInvalidCloneForRetry(t *testing.T) {
	releasePanic := errors.New("invalid clone Release panic")
	invalid := &panicCloneCloseOnlyResult{panicCause: releasePanic, panicOnce: true}
	value := AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &panicCloneInvalidResultProvider{result: invalid},
	}

	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("CloneOwnedAutomationValue should reject an invalid clone result")
	}
	if !errors.Is(err, releasePanic) || !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("invalid clone Release panic was not preserved: %v", err)
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("invalid clone cleanup should remain retryable, got %T: %v", err, err)
	}
	if invalid.closeCalls != 1 {
		t.Fatalf("initial invalid clone Release calls = %d, want 1", invalid.closeCalls)
	}
	if retryErr := cloneErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("retry invalid clone cleanup: %v", retryErr)
	}
	if invalid.closeCalls != 2 {
		t.Fatalf("invalid clone Release calls after retry = %d, want 2", invalid.closeCalls)
	}
	if retryErr := cloneErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("idempotent invalid clone cleanup retry: %v", retryErr)
	}
	if invalid.closeCalls != 2 {
		t.Fatalf("successful invalid clone Release repeated: %d calls", invalid.closeCalls)
	}
}


func TestCloneOwnedAutomationValueAttemptsEveryRollbackReleasePanicAndRetriesInReverseOrder(t *testing.T) {
	clonePanic := errors.New("later branch clone panic")
	firstReleasePanic := errors.New("first acquired Release panic")
	secondReleasePanic := errors.New("second acquired Release panic")
	var events []string
	firstState := &panicCloneAutomationReferenceState{events: &events}
	secondState := &panicCloneAutomationReferenceState{events: &events}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 2}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: &panicCloneAutomationReference{
				state: firstState, panicClose: true, closePanic: firstReleasePanic, label: "first",
			}},
			{VARTYPE: AutomationVTDispatch, Value: &panicCloneAutomationReference{
				state: secondState, panicClose: true, closePanic: secondReleasePanic, label: "second",
			}},
			{VARTYPE: AutomationVTUnknown, Value: &panicCloneAutomationReference{
				state: &panicCloneAutomationReferenceState{}, panicValue: clonePanic,
			}},
		},
	}

	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("expected clone failure")
	}
	for _, cause := range []error{clonePanic, firstReleasePanic, secondReleasePanic, ErrAutomationResourceCleanupPanicked} {
		if !errors.Is(err, cause) {
			t.Errorf("error chain does not retain %v: %v", cause, err)
		}
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("expected pending cleanup for both references, got %T: %v", err, err)
	}
	if len(events) != 2 || events[0] != "second" || events[1] != "first" {
		t.Fatalf("initial rollback order/events = %v, want [second first]", events)
	}
	if firstState.closeCalls != 1 || secondState.closeCalls != 1 {
		t.Fatalf("both rollback callbacks must be attempted: first=%d second=%d", firstState.closeCalls, secondState.closeCalls)
	}
	if retryErr := cloneErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("retry both pending releases: %v", retryErr)
	}
	if len(events) != 4 || events[2] != "second" || events[3] != "first" {
		t.Fatalf("retry rollback order/events = %v, want [second first second first]", events)
	}
	if firstState.closeCalls != 2 || secondState.closeCalls != 2 {
		t.Fatalf("each pending release must be retried once: first=%d second=%d", firstState.closeCalls, secondState.closeCalls)
	}
	if retryErr := cloneErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("idempotent retry: %v", retryErr)
	}
	if len(events) != 4 {
		t.Fatalf("successful Release callbacks were repeated: %v", events)
	}
}

func TestCloneOwnedAutomationValuePreservesNonErrorPanicPayloadAndRollbackRetry(t *testing.T) {
	panicPayload := struct {
		Operation string
		Token     int
	}{Operation: "QueryInterface", Token: 73}
	state := &panicCloneAutomationReferenceState{}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: &panicCloneAutomationReference{
				state: state,
				panicClose: true,
				closePanic: errors.New("first rollback Release panic"),
			}},
			{VARTYPE: AutomationVTDispatch, Value: &panicCloneAutomationReference{
				state: &panicCloneAutomationReferenceState{},
				panicPayload: panicPayload,
				panicEnabled: true,
			}},
		},
	}

	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("CloneOwnedAutomationValue should return an error after provider panic")
	}
	var panicErr *AutomationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("clone error %T (%v) does not expose AutomationPanicError", err, err)
	}
	if !reflect.DeepEqual(panicErr.Value, panicPayload) {
		t.Fatalf("panic payload = %#v, want %#v", panicErr.Value, panicPayload)
	}
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("rollback Release panic classification missing: %v", err)
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("failed rollback should remain retryable, got %T: %v", err, err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("initial rollback Release calls = %d, want 1", state.closeCalls)
	}
	if retryErr := cloneErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("retry rollback cleanup: %v", retryErr)
	}
	if state.closeCalls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", state.closeCalls)
	}
	if retryErr := cloneErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("idempotent cleanup retry: %v", retryErr)
	}
	if state.closeCalls != 2 {
		t.Fatalf("successful Release repeated after retry: %d calls", state.closeCalls)
	}
}

func TestCloneOwnedAutomationValueConvertsPanicNilToTypedError(t *testing.T) {
	const helperEnv = "GOVBA_PANICNIL_HELPER"
	if os.Getenv(helperEnv) == "1" {
		value := AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &panicCloneAutomationReference{
				state: &panicCloneAutomationReferenceState{},
				panicEnabled: true,
				panicPayload: nil,
			},
		}
		_, err := CloneOwnedAutomationValue(value)
		if err == nil {
			t.Fatal("panic(nil) must be converted to a typed clone error")
		}
		var panicErr *AutomationPanicError
		if !errors.As(err, &panicErr) {
			t.Fatalf("panic(nil) error %T does not expose AutomationPanicError: %v", err, err)
		}
		if panicErr.Value != nil {
			t.Fatalf("GODEBUG=panicnil=1 should expose a nil panic payload, got %#v", panicErr.Value)
		}
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestCloneOwnedAutomationValueConvertsPanicNilToTypedError$")
	env := os.Environ()
	found := false
	for i, entry := range env {
		if strings.HasPrefix(entry, "GODEBUG=") {
			env[i] = "GODEBUG=panicnil=1"
			found = true
			break
		}
	}
	if !found {
		env = append(env, "GODEBUG=panicnil=1")
	}
	cmd.Env = append(env, helperEnv+"=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("panicnil compatibility subprocess failed: %v\n%s", err, output)
	}
}
