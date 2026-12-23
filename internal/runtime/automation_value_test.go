package runtime

import (
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"
)

// ---- Consolidated from automation_value_clone_ownership_contract_test.go ----

type nilCloneAutomationReference struct{}

func (*nilCloneAutomationReference) CloneAutomationObjectReference() (Object, error) {
	var clone *nilCloneAutomationReference
	return clone, nil
}

func (*nilCloneAutomationReference) Close() error { return nil }

func TestCloneOwnedAutomationValueRejectsTypedNilCloneResult(t *testing.T) {
	source := &nilCloneAutomationReference{}
	_, err := CloneOwnedAutomationValue(AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: source,
	})
	if err == nil || !strings.Contains(err.Error(), "nil clone") {
		t.Fatalf("clone error = %v, want explicit nil-clone contract error", err)
	}
}

func TestCloneOwnedAutomationValueRejectsSourceWrapperAsClone(t *testing.T) {
	source := &partialAutomationCloneRetryObject{name: "source"}
	source.returnClone = source

	_, err := CloneOwnedAutomationValue(AutomationValue{
		VARTYPE: AutomationVTDispatch,
		Value: source,
	})
	if err == nil || !strings.Contains(err.Error(), "source wrapper") {
		t.Fatalf("clone error = %v, want independent-wrapper contract error", err)
	}
	if source.state != nil {
		t.Fatalf("unexpected test state: %#v", source.state)
	}
}


// ---- Consolidated from automation_value_clone_panic_rollback_test.go ----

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


// ---- Consolidated from automation_value_conversion_panic_error_test.go ----

type automationConversionPanicStringer struct{}

func (automationConversionPanicStringer) String() string {
	panic("secondary formatting panic")
}

func TestAutomationValueConversionPanicErrorSafelyFormatsPanicPayload(t *testing.T) {
	err := (&AutomationValueConversionPanicError{
		Value: automationConversionPanicStringer{},
	}).Error()
	if !strings.Contains(err, "formatting panicked") {
		t.Fatalf("Error() = %q, want safe formatting-panic description", err)
	}
	if !strings.Contains(err, "automationConversionPanicStringer") {
		t.Fatalf("Error() = %q, want original panic payload type", err)
	}
}


// ---- Consolidated from automation_value_partial_clone_contract_test.go ----

type partialAutomationCloseOnlyObject struct {
	calls int
	fail bool
}

func (object *partialAutomationCloseOnlyObject) Close() error {
	object.calls++
	if object.fail {
		return errors.New("close-only partial clone release failed")
	}
	return nil
}

type partialAutomationCloneProvider struct {
	partial Object
	cause error
}

func (provider *partialAutomationCloneProvider) CloneAutomationObjectReference() (Object, error) {
	return provider.partial, provider.cause
}

func (provider *partialAutomationCloneProvider) Close() error { return nil }

func TestCloneOwnedAutomationValueRetainsMalformedPartialCloneCleanup(t *testing.T) {
	cause := errors.New("provider failed after creating malformed wrapper")
	partial := &partialAutomationCloseOnlyObject{fail: true}
	provider := &partialAutomationCloneProvider{partial: partial, cause: cause}
	value := AutomationValue{VARTYPE: AutomationVTUnknown, Value: provider}

	_, err := CloneOwnedAutomationValue(value)
	if !errors.Is(err, cause) {
		t.Fatalf("clone error = %v, want provider cause", err)
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) {
		t.Fatalf("clone error type = %T, want *AutomationCloneError", err)
	}
	if cloneErr.Cleanup == nil {
		t.Fatal("failed cleanup for malformed partial clone was not retained")
	}
	if partial.calls != 1 {
		t.Fatalf("immediate Close attempts = %d, want 1", partial.calls)
	}

	partial.fail = false
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if partial.calls != 2 {
		t.Fatalf("Close attempts after retry = %d, want 2", partial.calls)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("idempotent RetryCleanup: %v", err)
	}
	if partial.calls != 2 {
		t.Fatalf("Close attempts after idempotent retry = %d, want 2", partial.calls)
	}
}


// ---- Consolidated from automation_value_partial_clone_retry_test.go ----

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

type partialOwnedAutomationSnapshotReference struct {
	value       AutomationValue
	readErr     error
	closeCalls  int
	closePanic  any
}

func (*partialOwnedAutomationSnapshotReference) Identity() string { return "partial-owned-snapshot" }
func (reference *partialOwnedAutomationSnapshotReference) Read() (AutomationValue, uint64, error) {
	return reference.value, 1, reference.readErr
}
func (*partialOwnedAutomationSnapshotReference) Write(AutomationValue) error { return nil }
func (*partialOwnedAutomationSnapshotReference) ownsAutomationReferenceSnapshots() {}
func (reference *partialOwnedAutomationSnapshotReference) closeSnapshot(value AutomationValue) error {
	reference.closeCalls++
	if reference.closePanic != nil {
		panic(reference.closePanic)
	}
	return CloseOwnedAutomationValue(value)
}

func TestOwnedByRefReadErrorContainsPartialSnapshotCleanupPanic(t *testing.T) {
	readErr := errors.New("snapshot provider read failed")
	cleanupPanic := errors.New("snapshot cleanup panicked")
	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	partial := &partialAutomationCloneRetryObject{name: "PanicCleanupSnapshot", state: state}
	reference := &partialOwnedAutomationSnapshotReference{
		value: AutomationValue{VARTYPE: AutomationVTUnknown, Value: partial},
		readErr: readErr,
		closePanic: cleanupPanic,
	}
	descriptor := AutomationValue{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: reference}

	err := descriptor.Validate()
	if !errors.Is(err, readErr) {
		t.Fatalf("Validate error = %v, want original read error", err)
	}
	var callbackPanic *AutomationReferenceCallbackPanicError
	if !errors.As(err, &callbackPanic) {
		t.Fatalf("Validate error = %T, want contained cleanup callback panic", err)
	}
	if callbackPanic.Operation != "AutomationReference.closeSnapshot" {
		t.Fatalf("cleanup panic operation = %q, want AutomationReference.closeSnapshot", callbackPanic.Operation)
	}
	if reference.closeCalls != 1 {
		t.Fatalf("partial snapshot cleanup calls = %d, want 1", reference.closeCalls)
	}
}

func TestOwnedByRefReadErrorReleasesPartialSnapshot(t *testing.T) {
	for _, operation := range []struct {
		name string
		run func(AutomationValue) error
	}{
		{
			name: "validate",
			run: func(value AutomationValue) error { return value.Validate() },
		},
		{
			name: "convert",
			run: func(value AutomationValue) error {
				_, err := AutomationValueToVariant(value)
				return err
			},
			},
	} {
		t.Run(operation.name, func(t *testing.T) {
			state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
			partial := &partialAutomationCloneRetryObject{name: "PartialSnapshot", state: state}
			readErr := errors.New("snapshot provider failed after acquiring resources")
			reference := &partialOwnedAutomationSnapshotReference{
				value: AutomationValue{VARTYPE: AutomationVTUnknown, Value: partial},
				readErr: readErr,
			}
			descriptor := AutomationValue{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: reference}
			if err := operation.run(descriptor); !errors.Is(err, readErr) {
				t.Fatalf("operation error = %v, want wrapped read error", err)
			}
			if reference.closeCalls != 1 {
				t.Fatalf("partial snapshot cleanup calls = %d, want 1", reference.closeCalls)
			}
			if state.calls["PartialSnapshot"] != 1 {
				t.Fatalf("partial snapshot object Close calls = %d, want 1", state.calls["PartialSnapshot"])
			}
		})
	}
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


func TestCloneOwnedAutomationValueDoesNotReleaseSourceWhenProviderReturnsItWithError(t *testing.T) {
	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	providerErr := errors.New("provider failed after returning source wrapper")
	earlierClone := &partialAutomationCloneRetryObject{name: "EarlierClone", state: state}
	earlierSource := &partialAutomationCloneRetryObject{
		name: "EarlierSource", state: state, returnClone: earlierClone,
	}
	source := &partialAutomationCloneRetryObject{name: "Source", state: state}
	source.returnClone = source
	source.returnErr = providerErr

	_, err := CloneOwnedAutomationValue(AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: earlierSource},
			{VARTYPE: AutomationVTDispatch, Value: source},
		},
	})
	if err == nil {
		t.Fatal("expected clone contract error")
	}
	if !errors.Is(err, providerErr) {
		t.Fatalf("clone error %v does not preserve provider error", err)
	}
	if !strings.Contains(err.Error(), "source wrapper") {
		t.Fatalf("clone error %v does not identify source-wrapper reuse", err)
	}
	if state.calls["Source"] != 0 {
		t.Fatalf("source wrapper Close calls = %d, want 0; caller ownership must remain intact", state.calls["Source"])
	}
	if state.calls["EarlierClone"] != 1 {
		t.Fatalf("earlier acquired clone Close calls = %d, want 1 rollback", state.calls["EarlierClone"])
	}
	if got, want := state.order, []string{"EarlierClone"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rollback order = %v, want %v", got, want)
	}
}

// ---- Consolidated from automation_value_typed_nil_owned_reference_test.go ----

func TestCloneOwnedAutomationValueRejectsTypedNilOwnedReference(t *testing.T) {
	var reference *partialAutomationCloneRetryObject

	_, err := CloneOwnedAutomationValue(AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: reference,
	})
	if err == nil {
		t.Fatal("CloneOwnedAutomationValue accepted a typed nil owned reference")
	}
	if !strings.Contains(err.Error(), "nil owned reference") {
		t.Fatalf("error = %v, want explicit typed-nil diagnostic", err)
	}
}

func TestCloneOwnedAutomationValueRejectsNestedTypedNilOwnedReference(t *testing.T) {
	var reference *partialAutomationCloneRetryObject
	_, err := CloneOwnedAutomationValue(AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{
			VARTYPE: AutomationVTDispatch,
			Value: reference,
		}},
	})
	if err == nil {
		t.Fatal("CloneOwnedAutomationValue accepted a nested typed nil owned reference")
	}
	if !strings.Contains(err.Error(), "nil owned reference") {
		t.Fatalf("error = %v, want explicit typed-nil diagnostic", err)
	}
}


// ---- Consolidated from automation_value_test.go ----

func TestVariantAutomationValueScalarRoundTrips(t *testing.T) {
	date := time.Date(2026, 12, 5, 10, 30, 0, 0, time.UTC)
	decimal, _ := Decimal(big.NewRat(12345, 100))
	tests := []struct{name string; value Variant; want AutomationVARTYPE}{
		{"empty", Empty(), AutomationVTEmpty},
		{"null", Null(), AutomationVTNull},
		{"missing", Missing(), AutomationVTError},
		{"error", ErrorValue(2042), AutomationVTError},
		{"boolean", Boolean(true), AutomationVTBool},
		{"byte", Byte(255), AutomationVTUI1},
		{"integer", Integer(-12), AutomationVTI2},
		{"long", Long(123456), AutomationVTI4},
		{"longlong", LongLong(1<<40), AutomationVTI8},
		{"single", Single(1.25), AutomationVTR4},
		{"double", Double(2.5), AutomationVTR8},
		{"currency", Currency(123456), AutomationVTCurrency},
		{"decimal", decimal, AutomationVTDecimal},
		{"date", Date(date), AutomationVTDate},
		{"string", String("hello"), AutomationVTBSTR},
		{"nothing", Nothing(), AutomationVTDispatch},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := VariantToAutomationValue(test.value)
			if err != nil { t.Fatal(err) }
			if encoded.VARTYPE != test.want { t.Fatalf("VARTYPE=%#x want %#x", encoded.VARTYPE, test.want) }
			if test.name == "missing" && encoded.Value != AutomationDISP_E_PARAMNOTFOUND {
				t.Fatalf("Missing HRESULT payload=%v want %d", encoded.Value, AutomationDISP_E_PARAMNOTFOUND)
			}
			decoded, err := AutomationValueToVariant(encoded)
			if err != nil { t.Fatal(err) }
			if decoded.Kind() != test.value.Kind() { t.Fatalf("kind=%v want %v", decoded.Kind(), test.value.Kind()) }
		})
	}
}

func TestVariantAutomationValueArrayRoundTripPreservesBounds(t *testing.T) {
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}, {Lower: -1, Upper: 0}}, Empty())
	if err != nil { t.Fatal(err) }
	_ = array.SetArrayAt([]int64{1, -1}, String("a"))
	_ = array.SetArrayAt([]int64{1, 0}, Long(2))
	_ = array.SetArrayAt([]int64{2, -1}, Boolean(true))
	_ = array.SetArrayAt([]int64{2, 0}, Null())
	encoded, err := VariantToAutomationValue(array)
	if err != nil { t.Fatal(err) }
	decoded, err := AutomationValueToVariant(encoded)
	if err != nil { t.Fatal(err) }
	bounds, err := decoded.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 2 || bounds[0] != (ArrayBound{Lower:1, Upper:2}) || bounds[1] != (ArrayBound{Lower:-1, Upper:0}) {
		t.Fatalf("bounds = %#v", bounds)
	}
	for _, index := range [][]int64{{1,-1},{1,0},{2,-1},{2,0}} {
		if _, err := decoded.ArrayAt(index); err != nil { t.Fatalf("ArrayAt(%v): %v", index, err) }
	}
}

func TestAutomationValueRejectsByRefAndMalformedPayload(t *testing.T) {
	if _, err := AutomationValueToVariant(AutomationValue{VARTYPE: AutomationVTByRef | AutomationVTI4, Value: int32(1)}); err == nil {
		t.Fatal("expected ByRef conversion to require reference adapter")
	}
	if _, err := AutomationValueToVariant(AutomationValue{VARTYPE: AutomationVTI4, Value: "not an integer"}); err == nil {
		t.Fatal("expected malformed VT_I4 payload rejection")
	}
}

func TestVariantToAutomationValueRejectsUnsupportedVBAOnlyKind(t *testing.T) {
	udt := UserDefinedValueWithIdentity("Record", "record-id", map[string]Variant{"Value": Long(1)})
	if _, err := VariantToAutomationValue(udt); err == nil {
		t.Fatal("expected unsupported UDT conversion error")
	}
}


func TestAutomationValueValidateRejectsMalformedPayloads(t *testing.T) {
	tests := []struct {
		name string
		value AutomationValue
	}{
		{name: "scalar with bounds", value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7), Bounds: []ArrayBound{{Lower: 0, Upper: 0}}}},
		{name: "empty with payload", value: AutomationValue{VARTYPE: AutomationVTEmpty, Value: int32(1)}},
		{name: "wrong scalar payload", value: AutomationValue{VARTYPE: AutomationVTI4, Value: int64(7)}},
		{name: "array count mismatch", value: AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant, Value: []AutomationValue{}, Bounds: []ArrayBound{{Lower: 0, Upper: 1}}}},
		{name: "array without bounds", value: AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant, Value: []AutomationValue{{VARTYPE: AutomationVTEmpty}}}},
		{name: "unsupported typed array", value: AutomationValue{VARTYPE: AutomationVTArray | AutomationVTI4, Value: []AutomationValue{}, Bounds: []ArrayBound{{Lower: 0, Upper: -1}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.value.Validate(); err == nil {
				t.Fatal("Validate accepted malformed Automation value")
			}
			if _, err := AutomationValueToVariant(test.value); err == nil {
				t.Fatal("AutomationValueToVariant accepted malformed Automation value")
			}
		})
	}
}

func TestAutomationValueValidateBoundsNestedVariantDepth(t *testing.T) {
	value := AutomationValue{VARTYPE: AutomationVTEmpty}
	for i := 0; i < maxAutomationVariantDepth+2; i++ {
		value = AutomationValue{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Value: []AutomationValue{value},
			Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		}
	}
	if err := value.Validate(); err == nil {
		t.Fatal("Validate accepted excessive nested SAFEARRAY depth")
	}
	if _, err := AutomationValueToVariant(value); err == nil {
		t.Fatal("AutomationValueToVariant accepted excessive nested SAFEARRAY depth")
	}
}

func TestVariantToAutomationValueRejectsExcessiveNestedArrayDepth(t *testing.T) {
	value := Long(1)
	for i := 0; i < maxAutomationVariantDepth+2; i++ {
		var err error
		value, err = ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, value)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := VariantToAutomationValue(value); err == nil {
		t.Fatal("VariantToAutomationValue accepted excessive nested array depth")
	}
}


func TestUnallocatedArrayAutomationRoundTripPreservesUnallocatedState(t *testing.T) {
	value := UnallocatedArray()
	encoded, err := VariantToAutomationValue(value)
	if err != nil {
		t.Fatal(err)
	}
	if encoded.VARTYPE != AutomationVTArray|AutomationVTVariant {
		t.Fatalf("VARTYPE=%#x, want VT_ARRAY|VT_VARIANT", encoded.VARTYPE)
	}
	if encoded.Value == nil {
		t.Fatal("unallocated array payload must be an empty AutomationValue slice, not nil")
	}
	items, ok := encoded.Value.([]AutomationValue)
	if !ok || len(items) != 0 {
		t.Fatalf("unallocated array payload=%#v, want empty []AutomationValue", encoded.Value)
	}
	if len(encoded.Bounds) != 0 {
		t.Fatalf("unallocated array bounds=%v, want no dimensions", encoded.Bounds)
	}
	decoded, err := AutomationValueToVariant(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Kind() != ArrayKind || decoded.IsArrayAllocated() {
		t.Fatalf("decoded array kind=%v allocated=%v, want unallocated Array", decoded.Kind(), decoded.IsArrayAllocated())
	}
}

type automationOwnedObjectFixture struct {
	clones int
	closed int
	failClone bool
	failCloneAt int
	failClose bool
	lastClone *automationOwnedObjectFixture
	cloneValues []*automationOwnedObjectFixture
}

func (fixture *automationOwnedObjectFixture) CloneAutomationObjectReference() (Object, error) {
	if fixture.failClone || (fixture.failCloneAt > 0 && fixture.clones+1 == fixture.failCloneAt) {
		return nil, fmt.Errorf("fixture clone failure")
	}
	fixture.clones++
	clone := &automationOwnedObjectFixture{failClose: fixture.failClose}
	fixture.lastClone = clone
	fixture.cloneValues = append(fixture.cloneValues, clone)
	return clone, nil
}

func (fixture *automationOwnedObjectFixture) Close() error {
	fixture.closed++
	if fixture.failClose {
		return fmt.Errorf("fixture close failure")
	}
	return nil
}

func TestCloneOwnedAutomationValueDuplicatesObjectReferences(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	value := AutomationValue{VARTYPE: AutomationVTUnknown, Value: object}
	clone, err := CloneOwnedAutomationValue(value)
	if err != nil {
		t.Fatal(err)
	}
	if object.clones != 1 {
		t.Fatalf("clone calls = %d, want 1", object.clones)
	}
	if clone.Value == object {
		t.Fatal("owned object clone reused the original wrapper")
	}
	if err := CloseOwnedAutomationValue(clone); err != nil {
		t.Fatal(err)
	}
	if object.closed != 0 {
		t.Fatalf("closing cloned value closed original wrapper %d times", object.closed)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if object.closed != 1 {
		t.Fatalf("original close count = %d, want 1", object.closed)
	}
}

func TestCloneOwnedAutomationValueRecursesArraysAndPreservesHostIdentity(t *testing.T) {
	owned := &automationOwnedObjectFixture{}
	hostObject := &struct{ value int }{value: 42}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: -1, Upper: 0}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: owned},
			{VARTYPE: AutomationVTDispatch, Value: hostObject},
		},
	}
	clone, err := CloneOwnedAutomationValue(value)
	if err != nil {
		t.Fatal(err)
	}
	items := clone.Value.([]AutomationValue)
	if items[0].Value == owned {
		t.Fatal("nested owned object wrapper was not cloned")
	}
	if items[1].Value != hostObject {
		t.Fatal("ordinary Host object identity was not preserved")
	}
	if err := CloseOwnedAutomationValue(clone); err != nil {
		t.Fatal(err)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if owned.closed != 1 {
		t.Fatalf("original nested wrapper close count = %d, want 1", owned.closed)
	}
}

func TestCloneOwnedAutomationValueRetainsFailedRollbackForRetry(t *testing.T) {
	released := &automationOwnedObjectFixture{}
	failedRelease := &automationOwnedObjectFixture{failClose: true}
	failingClone := &automationOwnedObjectFixture{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 2}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: released},
			{VARTYPE: AutomationVTUnknown, Value: failedRelease},
			{VARTYPE: AutomationVTUnknown, Value: failingClone},
		},
	}
	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("expected nested clone failure")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) {
		t.Fatalf("error type = %T, want *AutomationCloneError", err)
	}
	if released.lastClone == nil || released.lastClone.closed != 1 {
		t.Fatal("successfully rolled back first clone was not released exactly once")
	}
	if failedRelease.lastClone == nil || failedRelease.lastClone.closed != 1 {
		t.Fatal("failed rollback clone was not attempted exactly once")
	}
	if err := cloneErr.RetryCleanup(); err == nil {
		t.Fatal("RetryCleanup succeeded while Release still fails")
	}
	if failedRelease.lastClone.closed != 2 {
		t.Fatalf("failed wrapper close attempts after unsuccessful retry = %d, want 2", failedRelease.lastClone.closed)
	}
	failedRelease.lastClone.failClose = false
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if failedRelease.lastClone.closed != 3 {
		t.Fatalf("failed wrapper close attempts after successful retry = %d, want 3", failedRelease.lastClone.closed)
	}
	if released.lastClone.closed != 1 {
		t.Fatalf("successful wrapper was released again: %d", released.lastClone.closed)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatal(err)
	}
	if failedRelease.lastClone.closed != 3 {
		t.Fatal("successful retry was repeated")
	}
}

func TestCloneOwnedAutomationValueReportsRollbackReleaseFailure(t *testing.T) {
	first := &automationOwnedObjectFixture{failClose: true}
	failing := &automationOwnedObjectFixture{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTUnknown, Value: failing},
		},
	}
	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("expected nested clone failure")
	}
	if !strings.Contains(err.Error(), "fixture clone failure") {
		t.Fatalf("clone error does not preserve the original failure: %v", err)
	}
	if !strings.Contains(err.Error(), "fixture close failure") {
		t.Fatalf("clone error does not report rollback Release failure: %v", err)
	}
	if first.closed != 0 {
		t.Fatalf("source object was closed during rollback: %d", first.closed)
	}
	if first.clones != 1 {
		t.Fatalf("first clone attempts = %d, want 1", first.clones)
	}
}

func TestCloneOwnedAutomationValueCleansPartialArrayOnFailure(t *testing.T) {
	first := &automationOwnedObjectFixture{}
	failing := &automationOwnedObjectFixture{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTUnknown, Value: failing},
		},
	}
	if _, err := CloneOwnedAutomationValue(value); err == nil {
		t.Fatal("expected nested clone failure")
	}
	// The temporary clone was closed; the original wrapper remains owned by
	// the source value and must not be closed as part of rollback.
	if first.closed != 0 {
		t.Fatalf("source object closed during failed clone: %d", first.closed)
	}
	if first.clones != 1 {
		t.Fatalf("first clone attempts = %d, want 1", first.clones)
	}
}

func TestCloneOwnedAutomationValueByRefDoesNotCloneBorrowedTarget(t *testing.T) {
	cell, err := NewAutomationReferenceCell("object-byref", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &automationOwnedObjectFixture{},
	})
	if err != nil {
		t.Fatal(err)
	}
	byref, err := AutomationByRefValue(cell, AutomationVTUnknown)
	if err != nil {
		t.Fatal(err)
	}
	clone, err := CloneOwnedAutomationValue(byref)
	if err != nil {
		t.Fatal(err)
	}
	if clone.Reference != cell {
		t.Fatal("ByRef clone did not preserve shared reference-cell identity")
	}
	if err := CloseOwnedAutomationValue(clone); err != nil {
		t.Fatal(err)
	}
	current, _, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if current.Value.(*automationOwnedObjectFixture).closed != 0 {
		t.Fatal("closing ByRef descriptor closed borrowed target")
	}
}

func TestAutomationOwnedValueSnapshotAndCloseHaveIndependentOwnership(t *testing.T) {
	source := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := owner.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	snapshotObject := snapshot.Value.(*automationOwnedObjectFixture)
	if snapshotObject == source || source.clones != 1 {
		t.Fatal("Snapshot did not create an independent object reference")
	}
	if err := CloseOwnedAutomationValue(snapshot); err != nil {
		t.Fatal(err)
	}
	if source.closed != 0 {
		t.Fatal("closing snapshot released the owner's object")
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if source.closed != 1 {
		t.Fatalf("source close count = %d, want 1", source.closed)
	}
	if _, err := owner.Snapshot(); err == nil {
		t.Fatal("Snapshot succeeded after owner Close")
	}
}

func TestAutomationOwnedValueTakeTransfersWithoutClosing(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
	if err != nil {
		t.Fatal(err)
	}
	transferred, err := owner.Take()
	if err != nil {
		t.Fatal(err)
	}
	if transferred.Value != object {
		t.Fatal("Take did not preserve the owned object wrapper")
	}
	if object.closed != 0 {
		t.Fatal("Take released the transferred object")
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if object.closed != 0 {
		t.Fatal("closing a consumed owner released the transferred object")
	}
	if err := CloseOwnedAutomationValue(transferred); err != nil {
		t.Fatal(err)
	}
	if object.closed != 1 {
		t.Fatalf("transferred object close count = %d, want 1", object.closed)
	}
}

func TestAutomationOwnedValueReplaceReturnsPreviousOwnership(t *testing.T) {
	previous := &automationOwnedObjectFixture{}
	replacement := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: previous})
	if err != nil {
		t.Fatal(err)
	}
	old, err := owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: replacement})
	if err != nil {
		t.Fatal(err)
	}
	if old.Value != previous || previous.closed != 0 {
		t.Fatal("Replace did not transfer previous value to caller")
	}
	if err := CloseOwnedAutomationValue(old); err != nil {
		t.Fatal(err)
	}
	if previous.closed != 1 {
		t.Fatalf("previous close count = %d, want 1", previous.closed)
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if replacement.closed != 1 {
		t.Fatalf("replacement close count = %d, want 1", replacement.closed)
	}
}

func TestAutomationOwnedValueCloseFailureCanBeRetried(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Close(); err == nil {
		t.Fatal("expected first Close to fail")
	}
	object.failClose = false
	if err := owner.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if object.closed != 2 {
		t.Fatalf("close attempts = %d, want 2", object.closed)
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if object.closed != 2 {
		t.Fatalf("successful Close repeated cleanup: %d calls", object.closed)
	}
}

func TestAdoptAutomationVariantResultOwnsReturnedCOMWrapper(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	result := ObjectValue(object)
	owner, err := AdoptAutomationVariantResult(result)
	if err != nil { t.Fatal(err) }
	if object.closed != 0 { t.Fatal("adoption closed the returned COM wrapper") }
	snapshot, err := SnapshotAutomationVariantResult(owner)
	if err != nil { t.Fatal(err) }
	snapshotObject, err := snapshot.Object()
	if err != nil { t.Fatal(err) }
	if snapshotObject == object { t.Fatal("owned result snapshot reused the original COM wrapper") }
	if err := CloseAutomationVariantObjects(snapshot); err != nil { t.Fatal(err) }
	if object.closed != 0 { t.Fatal("closing snapshot released the owner's original wrapper") }
	if err := owner.Close(); err != nil { t.Fatal(err) }
	if object.closed != 1 { t.Fatalf("owner close count = %d, want 1", object.closed) }
	if _, err := SnapshotAutomationVariantResult(owner); err == nil { t.Fatal("snapshot succeeded after owner Close") }
}

func TestAdoptAutomationVariantResultPreservesOrdinaryHostObjectIdentity(t *testing.T) {
	object := new(int)
	owner, err := AdoptAutomationVariantResult(ObjectValue(object))
	if err != nil { t.Fatal(err) }
	snapshot, err := SnapshotAutomationVariantResult(owner)
	if err != nil { t.Fatal(err) }
	got, err := snapshot.Object()
	if err != nil { t.Fatal(err) }
	if got != object { t.Fatal("ordinary Host object identity changed while snapshotting") }
	if err := owner.Close(); err != nil { t.Fatal(err) }
}



type failingAutomationSnapshotObject struct {
	closeErr error
}

func (o *failingAutomationSnapshotObject) CloneAutomationObjectReference() (Object,error) {
	return &failingAutomationSnapshotObject{closeErr:o.closeErr},nil
}

func (o *failingAutomationSnapshotObject) Close() error { return o.closeErr }

func TestAutomationValueValidatePropagatesOwnedByRefSnapshotReleaseFailure(t *testing.T) {
	wantErr:=fmt.Errorf("snapshot Release failed")
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		return &failingAutomationSnapshotObject{closeErr:wantErr},nil
	}}
	cell,err:=NewAutomationOwnedReferenceCell("validate/byref-release",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	descriptor:=AutomationValue{VARTYPE:AutomationVTUnknown|AutomationVTByRef,Reference:cell}
	if err:=descriptor.Validate();err==nil || !strings.Contains(err.Error(),wantErr.Error()) {
		t.Fatalf("Validate error=%v, want owned snapshot Release failure",err)
	}
	if err:=cell.Close();err!=nil {t.Fatalf("close source cell: %v",err)}
	if source.closed!=1 {t.Fatalf("source Close count=%d, want 1",source.closed)}
}


func TestAutomationValueToVariantClosesOwnedByRefSnapshotOnTypeMismatch(t *testing.T) {
	var snapshot *snapshotReentrantOwnedObject
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		snapshot=&snapshotReentrantOwnedObject{}
		return snapshot,nil
	}}
	cell,err:=NewAutomationOwnedReferenceCell("convert/byref-type-mismatch",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	descriptor:=AutomationValue{VARTYPE:AutomationVTI4|AutomationVTByRef,Reference:cell}
	if _,err:=AutomationValueToVariant(descriptor);err==nil {
		t.Fatal("conversion succeeded for a ByRef descriptor with mismatched base VARTYPE")
	}
	if snapshot==nil || snapshot.closed!=1 {
		t.Fatalf("owned ByRef snapshot close count=%v, want 1",snapshot)
	}
	if err:=cell.Close();err!=nil {t.Fatal(err)}
}


func TestAutomationValueToVariantReleasesOwnedByRefArraySnapshotOnNestedConversionFailure(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	initial := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: object},
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("convert/byref-array-decimal-overflow", initial)
	if err != nil { t.Fatal(err) }
	descriptor := AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant | AutomationVTByRef, Reference: cell}
	if _, err := AutomationValueToVariant(descriptor); err == nil {
		t.Fatal("expected nested Decimal conversion overflow")
	}
	if object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("snapshot COM wrapper close count=%v, want 1", object.lastClone)
	}
	if object.closed != 0 {
		t.Fatal("failed ByRef conversion released the cell's source object")
	}
	if err := cell.Close(); err != nil { t.Fatal(err) }
	if object.closed != 1 {
		t.Fatalf("source COM wrapper close count=%d, want 1", object.closed)
	}
}


func TestAutomationValueToVariantRetainsFailedOwnedByRefArraySnapshotCleanup(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	initial := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: object},
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("convert/byref-array-release-retry", initial)
	if err != nil {
		t.Fatal(err)
	}
	descriptor := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant | AutomationVTByRef,
		Reference: cell,
	}
	if _, err := AutomationValueToVariant(descriptor); err == nil {
		t.Fatal("expected nested Decimal conversion overflow")
	}
	if object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("snapshot wrapper close count=%v, want one failed attempt", object.lastClone)
	}
	if object.closed != 0 {
		t.Fatal("failed snapshot cleanup released the cell's original wrapper")
	}

	object.lastClone.failClose = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("retry snapshot cleanup: %v", err)
	}
	if object.lastClone.closed != 2 {
		t.Fatalf("snapshot wrapper close count=%d, want failed attempt plus one retry", object.lastClone.closed)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("idempotent cleanup retry: %v", err)
	}
	if object.lastClone.closed != 2 {
		t.Fatalf("successful snapshot cleanup was repeated: close count=%d", object.lastClone.closed)
	}

	object.failClose = false
	if err := cell.Close(); err != nil {
		t.Fatalf("close source cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source wrapper close count=%d, want 1", object.closed)
	}
}

func TestAutomationUnsignedIntegerVARTYPEConversionsPreserveValue(t *testing.T) {
	tests := []struct { name string; value AutomationValue; wantKind Kind; want string }{
		{"I1", AutomationValue{VARTYPE:AutomationVTI1,Value:int8(-128)}, IntegerKind, "-128"},
		{"UI2", AutomationValue{VARTYPE:AutomationVTUI2,Value:uint16(65535)}, LongKind, "65535"},
		{"UI4", AutomationValue{VARTYPE:AutomationVTUI4,Value:uint32(4294967295)}, LongLongKind, "4294967295"},
		{"UI8", AutomationValue{VARTYPE:AutomationVTUI8,Value:uint64(18446744073709551615)}, DecimalKind, "18446744073709551615"},
	}
	for _, test := range tests { t.Run(test.name,func(t *testing.T){
		got,err:=AutomationValueToVariant(test.value); if err!=nil { t.Fatal(err) }
		if got.Kind()!=test.wantKind { t.Fatalf("kind=%v want %v",got.Kind(),test.wantKind) }
		var text string
		switch got.Kind(){case IntegerKind: v,_:=got.Int64();text=fmt.Sprint(v);case LongKind:v,_:=got.Int64();text=fmt.Sprint(v);case LongLongKind:v,_:=got.Int64();text=fmt.Sprint(v);case DecimalKind:v,err:=got.DecimalValue();if err!=nil{t.Fatal(err)};text=v.RatString()}
		if text!=test.want { t.Fatalf("value=%s want %s",text,test.want) }
	}) }
}


func TestCloneOwnedAutomationValuePreservesRepeatedWrapperAliases(t *testing.T) {
	shared := &automationOwnedObjectFixture{}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: shared},
			{VARTYPE: AutomationVTDispatch, Value: shared},
		},
	}
	clone, err := CloneOwnedAutomationValue(value)
	if err != nil {
		t.Fatalf("CloneOwnedAutomationValue: %v", err)
	}
	items := clone.Value.([]AutomationValue)
	first, ok := items[0].Value.(AutomationOwnedObjectReference)
	if !ok {
		t.Fatalf("first clone has type %T", items[0].Value)
	}
	second, ok := items[1].Value.(AutomationOwnedObjectReference)
	if !ok {
		t.Fatalf("second clone has type %T", items[1].Value)
	}
	if first != second {
		t.Fatal("repeated source wrapper alias was not preserved in clone")
	}
	if shared.clones != 1 {
		t.Fatalf("source Clone calls = %d, want 1", shared.clones)
	}
	if err := CloseOwnedAutomationValue(clone); err != nil {
		t.Fatalf("close clone: %v", err)
	}
	if shared.closed != 0 {
		t.Fatal("closing cloned aliases released the source wrapper")
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatalf("close source: %v", err)
	}
	if shared.closed != 1 {
		t.Fatalf("source Close calls = %d, want 1", shared.closed)
	}
}


type invalidAutomationCloneSource struct {
	clone *invalidAutomationClone
}

func (source *invalidAutomationCloneSource) CloneAutomationObjectReference() (Object, error) {
	return source.clone, nil
}

func (source *invalidAutomationCloneSource) Close() error { return nil }

type invalidAutomationClone struct {
	closeCalls int
	failClose  bool
}

func (clone *invalidAutomationClone) Close() error {
	clone.closeCalls++
	if clone.failClose {
		return fmt.Errorf("invalid clone close failure")
	}
	return nil
}

func TestCloneOwnedAutomationValueRetainsInvalidCloneCleanupForRetry(t *testing.T) {
	invalid := &invalidAutomationClone{failClose: true}
	source := &invalidAutomationCloneSource{clone: invalid}
	_, err := CloneOwnedAutomationValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err == nil {
		t.Fatal("expected invalid cloned wrapper contract error")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) {
		t.Fatalf("error type = %T, want *AutomationCloneError", err)
	}
	if invalid.closeCalls != 1 {
		t.Fatalf("invalid clone cleanup attempts = %d, want 1", invalid.closeCalls)
	}
	if cloneErr.Cleanup == nil {
		t.Fatal("failed invalid clone cleanup was not retained for retry")
	}
	invalid.failClose = false
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if invalid.closeCalls != 2 {
		t.Fatalf("invalid clone cleanup attempts after retry = %d, want 2", invalid.closeCalls)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatal(err)
	}
	if invalid.closeCalls != 2 {
		t.Fatal("successful invalid clone cleanup was repeated")
	}
}


func TestCloneOwnedAutomationValueAggregatesNestedAndOuterRollbackFailures(t *testing.T) {
	firstSource := &automationOwnedObjectFixture{failClose: true}
	invalid := &invalidAutomationClone{failClose: true}
	invalidSource := &invalidAutomationCloneSource{clone: invalid}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: firstSource},
			{VARTYPE: AutomationVTDispatch, Value: invalidSource},
		},
	}
	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("expected nested clone and rollback failures")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("error does not expose aggregate retryable cleanup: %T %v", err, err)
	}
	firstClone := firstSource.lastClone
	if firstClone == nil || firstClone.closed != 1 {
		t.Fatal("outer rollback did not attempt to release the earlier clone exactly once")
	}
	if invalid.closeCalls != 1 {
		t.Fatalf("nested invalid clone cleanup attempts = %d, want 1", invalid.closeCalls)
	}

	// Both cleanup callbacks failed independently. One top-level retry must
	// retry both, in reverse acquisition order, without losing either scope.
	invalid.failClose = false
	firstClone.failClose = false
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("aggregate RetryCleanup: %v", err)
	}
	if invalid.closeCalls != 2 || firstClone.closed != 2 {
		t.Fatalf("retry counts: invalid=%d earlierClone=%d, want 2 each", invalid.closeCalls, firstClone.closed)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatal(err)
	}
	if invalid.closeCalls != 2 || firstClone.closed != 2 {
		t.Fatal("successful aggregate cleanup was repeated")
	}
}


func TestAutomationResourceScopeReentrantCloseDoesNotDeadlock(t *testing.T) {
	var scope AutomationResourceScope
	calls := 0
	if _, err := scope.Own(func() error {
		calls++
		// A cleanup callback may indirectly trigger cleanup of the same
		// owner. Re-entrant Close must not wait on its own active pass.
		return scope.Close()
	}); err != nil {
		t.Fatal(err)
	}

	closed := make(chan error, 1)
	go func() { closed <- scope.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("outer Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("re-entrant Close deadlocked")
	}
	if err := scope.WaitForClose(); err != nil {
		t.Fatalf("WaitForClose: %v", err)
	}
	if calls != 1 {
		t.Fatalf("cleanup callback calls = %d, want exactly one", calls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if calls != 1 {
		t.Fatalf("cleanup callback repeated after successful close: %d calls", calls)
	}
}

func TestAutomationCloneErrorConcurrentRetryWaitsForActiveCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	cleanupFailure := fmt.Errorf("retry cleanup failure")
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		close(started)
		<-release
		return cleanupFailure
	}); err != nil {
		t.Fatal(err)
	}
	cloneErr := &AutomationCloneError{Cause: fmt.Errorf("clone failed"), Cleanup: &scope}
	first := make(chan error, 1)
	go func() { first <- cloneErr.RetryCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first cleanup attempt did not start")
	}

	secondStarted := make(chan struct{})
	second := make(chan error, 1)
	go func() {
		close(secondStarted)
		second <- cloneErr.RetryCleanup()
	}()
	<-secondStarted
	select {
	case err := <-second:
		t.Fatalf("concurrent RetryCleanup returned before active cleanup completed: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	for name, result := range map[string]<-chan error{"first": first, "second": second} {
		select {
		case err := <-result:
			if !errors.Is(err, cleanupFailure) {
				t.Fatalf("%s RetryCleanup error = %v, want cleanup failure", name, err)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s RetryCleanup did not finish", name)
		}
	}
}


type panicOnceAutomationCloseObject struct {
	calls int
	panicValue error
}

func (object *panicOnceAutomationCloseObject) CloneAutomationObjectReference() (Object, error) {
	return &panicOnceAutomationCloseObject{panicValue: object.panicValue}, nil
}

func (object *panicOnceAutomationCloseObject) Close() error {
	object.calls++
	if object.calls == 1 {
		panic(object.panicValue)
	}
	return nil
}

func TestCloseOwnedAutomationValueRetainsReleaseErrorForRetry(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	value := AutomationValue{VARTYPE: AutomationVTUnknown, Value: object}

	err := CloseOwnedAutomationValue(value)
	var closeErr *AutomationCloseError
	if !errors.As(err, &closeErr) {
		t.Fatalf("close error = %T (%v), want *AutomationCloseError", err, err)
	}
	if closeErr.Cleanup == nil {
		t.Fatal("failed Release cleanup was not retained")
	}
	if object.closed != 1 {
		t.Fatalf("first Release attempts = %d, want 1", object.closed)
	}

	object.failClose = false
	if err := closeErr.RetryCleanup(); err != nil {
		t.Fatalf("retry Release: %v", err)
	}
	if object.closed != 2 {
		t.Fatalf("Release attempts after retry = %d, want 2", object.closed)
	}
	if err := closeErr.RetryCleanup(); err != nil {
		t.Fatalf("idempotent retry: %v", err)
	}
	if object.closed != 2 {
		t.Fatalf("successful Release repeated: %d calls", object.closed)
	}
}

func TestCloseOwnedAutomationValueContinuesAfterReleasePanicAndRetries(t *testing.T) {
	panicCause := errors.New("provider Release panic")
	first := &automationOwnedObjectFixture{}
	panicking := &panicOnceAutomationCloseObject{panicValue: panicCause}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTDispatch, Value: panicking},
		},
	}

	err := CloseOwnedAutomationValue(value)
	if !errors.Is(err, panicCause) {
		t.Fatalf("close error = %v, want original Release panic cause", err)
	}
	var closeErr *AutomationCloseError
	if !errors.As(err, &closeErr) || closeErr.Cleanup == nil {
		t.Fatalf("close error = %T (%v), want retryable *AutomationCloseError", err, err)
	}
	if panicking.calls != 1 {
		t.Fatalf("panicking Release attempts = %d, want 1", panicking.calls)
	}
	if first.closed != 1 {
		t.Fatalf("later array element cleanup prevented by panic: first Release count = %d, want 1", first.closed)
	}

	if err := closeErr.RetryCleanup(); err != nil {
		t.Fatalf("retry panicked Release: %v", err)
	}
	if panicking.calls != 2 {
		t.Fatalf("panicking Release attempts after retry = %d, want 2", panicking.calls)
	}
	if first.closed != 1 {
		t.Fatalf("successful sibling Release repeated during retry: %d", first.closed)
	}
	if err := closeErr.RetryCleanup(); err != nil {
		t.Fatalf("idempotent retry: %v", err)
	}
	if panicking.calls != 2 {
		t.Fatalf("successful Release repeated: %d calls", panicking.calls)
	}
}


func TestAutomationValueToVariantRollsBackEarlierNestedByRefSnapshotsOnLaterFailure(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/nested-byref-transaction",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell},
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}

	if _, err := AutomationValueToVariant(value); err == nil {
		t.Fatal("expected later array element Decimal conversion to fail")
	}
	if object.lastClone == nil {
		t.Fatal("nested ByRef conversion did not create an independent snapshot")
	}
	if object.lastClone.closed != 1 {
		t.Fatalf("earlier successful ByRef snapshot Release calls = %d, want 1 after later failure", object.lastClone.closed)
	}
	if object.closed != 0 {
		t.Fatal("failed array conversion released the reference cell's source object")
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}

func TestAutomationValueToVariantTransfersNestedByRefSnapshotsOnSuccess(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/nested-byref-success",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell},
		},
	}
	converted, err := AutomationValueToVariant(value)
	if err != nil {
		t.Fatalf("convert nested ByRef array: %v", err)
	}
	if object.lastClone == nil || object.lastClone.closed != 0 {
		t.Fatalf("successful conversion snapshot should remain owned by result; clone=%v", object.lastClone)
	}
	if err := CloseAutomationVariantObjects(converted); err != nil {
		t.Fatalf("close converted Variant objects: %v", err)
	}
	if object.lastClone.closed != 1 {
		t.Fatalf("converted snapshot Release calls = %d, want 1", object.lastClone.closed)
	}
	if object.closed != 0 {
		t.Fatal("closing converted result released the reference cell's source object")
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}


type secondSnapshotReleaseFailureObject struct {
	clones    int
	lastClone *secondSnapshotReleaseFailureObject
	closed    int
	failClose bool
}

func (object *secondSnapshotReleaseFailureObject) CloneAutomationObjectReference() (Object, error) {
	object.clones++
	clone := &secondSnapshotReleaseFailureObject{failClose: object.clones == 2}
	object.lastClone = clone
	return clone, nil
}

func (object *secondSnapshotReleaseFailureObject) Close() error {
	object.closed++
	if object.failClose {
		return errors.New("injected second snapshot Release failure")
	}
	return nil
}

func TestAutomationValueToVariantRetainsNestedByRefRollbackFailure(t *testing.T) {
	object := &secondSnapshotReleaseFailureObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/nested-byref-rollback-retry",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell},
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}
	if _, err := AutomationValueToVariant(value); err == nil {
		t.Fatal("expected later array element Decimal conversion to fail")
	}
	if object.clones != 2 || object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("conversion snapshots=%d, last snapshot=%v; want validation snapshot plus one failed conversion snapshot", object.clones, object.lastClone)
	}
	if object.closed != 0 {
		t.Fatal("rollback failure released the source reference-cell object")
	}

	object.lastClone.failClose = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("retry nested snapshot rollback: %v", err)
	}
	if object.lastClone.closed != 2 {
		t.Fatalf("nested snapshot Release attempts after retry = %d, want 2", object.lastClone.closed)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("idempotent nested snapshot retry: %v", err)
	}
	if object.lastClone.closed != 2 {
		t.Fatal("successful nested snapshot Release was repeated")
	}

	object.failClose = false
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}


type panicOnReadAutomationReference struct {
	identity  string
	value     AutomationValue
	reads     int
	panicAt   int
	panicNil  bool
}

func (reference *panicOnReadAutomationReference) Identity() string { return reference.identity }

func (reference *panicOnReadAutomationReference) Read() (AutomationValue, uint64, error) {
	reference.reads++
	if reference.reads == reference.panicAt {
		if reference.panicNil {
			panic(nil)
		}
		panic(errors.New("injected Automation reference Read panic"))
	}
	return cloneAutomationValue(reference.value), uint64(reference.reads), nil
}

func (reference *panicOnReadAutomationReference) Write(value AutomationValue) error {
	reference.value = cloneAutomationValue(value)
	return nil
}

func TestAutomationValueToVariantConvertsPanicNilAndRollsBackSnapshots(t *testing.T) {
	const helperEnv = "GOVBA_CONVERSION_PANICNIL_HELPER"
	if os.Getenv(helperEnv) == "1" {
		object := &automationOwnedObjectFixture{}
		cell, err := NewAutomationOwnedReferenceCell(
			"convert/provider-panic-nil-snapshot",
			AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
		)
		if err != nil {
			t.Fatal(err)
		}
		secondReference := &panicOnReadAutomationReference{
			identity:  "convert/provider-panic-nil",
			value:     AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)},
			// The second array element is read once during conversion. Panic
			// immediately there, after the first element has acquired a snapshot.
			panicAt:   1,
			panicNil:  true,
		}
		value := AutomationValue{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
			Value: []AutomationValue{
				{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell},
				{VARTYPE: AutomationVTI4 | AutomationVTByRef, Reference: secondReference},
			},
		}
		_, err = AutomationValueToVariant(value)
		var panicErr *AutomationReferenceCallbackPanicError
		if !errors.As(err, &panicErr) {
			t.Fatalf("conversion error = %v, want AutomationReferenceCallbackPanicError for panic(nil)", err)
		}
		if panicErr.Value != nil {
			t.Fatalf("GODEBUG=panicnil=1 should preserve nil panic payload, got %#v", panicErr.Value)
		}
		if object.lastClone == nil || object.lastClone.closed != 1 {
			t.Fatalf("acquired snapshot = %v, want one Release during panic(nil) rollback", object.lastClone)
		}
		if err := cell.Close(); err != nil {
			t.Fatalf("close source reference cell: %v", err)
		}
		if object.closed != 1 {
			t.Fatalf("source object Release calls = %d, want 1", object.closed)
		}
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestAutomationValueToVariantConvertsPanicNilAndRollsBackSnapshots$")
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
		t.Fatalf("panicnil conversion compatibility subprocess failed: %v\\n%s", err, output)
	}
}

func TestAutomationValueToVariantRecoversProviderPanicAndRollsBackSnapshots(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/provider-panic-snapshot",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	first := AutomationValue{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell}
	secondReference := &panicOnReadAutomationReference{
		identity: "convert/provider-panic",
		value:    AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)},
		panicAt:  1,
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			first,
			{VARTYPE: AutomationVTI4 | AutomationVTByRef, Reference: secondReference},
		},
	}

	_, err = AutomationValueToVariant(value)
	var panicErr *AutomationReferenceCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("conversion error = %v, want AutomationReferenceCallbackPanicError", err)
	}
	if object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("last acquired snapshot = %v, want one Release during panic rollback", object.lastClone)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
}


type panickingAutomationCloneStringer struct{}

func (panickingAutomationCloneStringer) String() string { panic("clone String panic") }

func TestAutomationClonePanicErrorFormattingCannotRepanic(t *testing.T) {
	err := &AutomationPanicError{Value: panickingAutomationCloneStringer{}}
	message := err.Error()
	if !strings.Contains(message, "formatting panicked") {
		t.Fatalf("clone panic diagnostic = %q, want safe formatting fallback", message)
	}
}


func TestVariantAutomationSafeArrayPreservesBSTRUTF16Units(t *testing.T) {
	firstUnits := []uint16{'A', 0xD800, 0, 'Z'}
	secondUnits := []uint16{0xDC00, 'B'}
	array, err := ArrayWithBounds([]ArrayBound{{Lower: -2, Upper: -1}}, Empty())
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{-2}, StringFromUTF16(firstUnits)); err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{-1}, StringFromUTF16(secondUnits)); err != nil {
		t.Fatal(err)
	}

	encoded, err := VariantToAutomationValue(array)
	if err != nil {
		t.Fatal(err)
	}
	items, ok := encoded.Value.([]AutomationValue)
	if !ok || len(items) != 2 {
		t.Fatalf("SAFEARRAY payload=%T (%v), want two AutomationValue elements", encoded.Value, encoded.Value)
	}
	for i, want := range [][]uint16{firstUnits, secondUnits} {
		if items[i].VARTYPE != AutomationVTBSTR {
			t.Fatalf("element %d VARTYPE=%#x, want VT_BSTR", i, items[i].VARTYPE)
		}
		payload, ok := items[i].Value.(AutomationBSTR)
		if !ok {
			t.Fatalf("element %d BSTR payload type=%T", i, items[i].Value)
		}
		if !reflect.DeepEqual(payload.Units, want) {
			t.Fatalf("element %d UTF-16=%#v want %#v", i, payload.Units, want)
		}
	}

	cloned, err := CloneOwnedAutomationValue(encoded)
	if err != nil {
		t.Fatal(err)
	}
	clonedItems := cloned.Value.([]AutomationValue)
	clonedBSTR := clonedItems[0].Value.(AutomationBSTR)
	clonedBSTR.Units[0] = 'X'
	if items[0].Value.(AutomationBSTR).Units[0] != 'A' {
		t.Fatal("cloned SAFEARRAY BSTR aliases source UTF-16 storage")
	}

	decoded, err := AutomationValueToVariant(encoded)
	if err != nil {
		t.Fatal(err)
	}
	for i, index := range [][]int64{{-2}, {-1}} {
		value, err := decoded.ArrayAt(index)
		if err != nil {
			t.Fatalf("ArrayAt(%v): %v", index, err)
		}
		got, err := value.TextUTF16()
		if err != nil {
			t.Fatal(err)
		}
		want := [][]uint16{firstUnits, secondUnits}[i]
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("decoded element %d UTF-16=%#v want %#v", i, got, want)
		}
	}
}


func TestAutomationBSTRAndSafeArrayPreserveAllocatedEmptyUTF16Payload(t *testing.T) {
	empty := StringFromUTF16(make([]uint16, 0))
	encoded, err := VariantToAutomationValue(empty)
	if err != nil { t.Fatalf("VariantToAutomationValue(empty): %v", err) }
	payload, ok := encoded.Value.(AutomationBSTR)
	if !ok { t.Fatalf("BSTR payload type = %T", encoded.Value) }
	if payload.Units == nil { t.Fatal("VariantToAutomationValue collapsed allocated-empty BSTR") }

	cloned, err := CloneOwnedAutomationValue(encoded)
	if err != nil { t.Fatalf("CloneOwnedAutomationValue: %v", err) }
	clonedPayload := cloned.Value.(AutomationBSTR)
	if clonedPayload.Units == nil { t.Fatal("Automation clone collapsed allocated-empty BSTR") }

	decoded, err := AutomationValueToVariant(cloned)
	if err != nil { t.Fatalf("AutomationValueToVariant: %v", err) }
	decodedUnits, err := decoded.TextUTF16()
	if err != nil { t.Fatalf("TextUTF16: %v", err) }
	if decodedUnits == nil { t.Fatal("BSTR round trip collapsed allocated-empty UTF-16 payload") }

	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Empty())
	if err != nil { t.Fatalf("ArrayWithBounds: %v", err) }
	if err := array.SetArrayAt([]int64{0}, empty); err != nil { t.Fatalf("SetArrayAt: %v", err) }
	encodedArray, err := VariantToAutomationValue(array)
	if err != nil { t.Fatalf("encode SAFEARRAY: %v", err) }
	clonedArray, err := CloneOwnedAutomationValue(encodedArray)
	if err != nil { t.Fatalf("clone SAFEARRAY: %v", err) }
	decodedArray, err := AutomationValueToVariant(clonedArray)
	if err != nil { t.Fatalf("decode SAFEARRAY: %v", err) }
	item, err := decodedArray.ArrayAt([]int64{0})
	if err != nil { t.Fatalf("ArrayAt: %v", err) }
	itemUnits, err := item.TextUTF16()
	if err != nil { t.Fatalf("SAFEARRAY item TextUTF16: %v", err) }
	if itemUnits == nil { t.Fatal("nested SAFEARRAY BSTR round trip collapsed allocated-empty payload") }
}


func TestAutomationValueToVariantRollsBackDeeplyNestedByRefSnapshotOnOuterFailure(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/deep-nested-byref-rollback",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	inner := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: -1, Upper: -1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell},
		},
	}
	outer := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 3, Upper: 4}},
		Value: []AutomationValue{
			inner,
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}

	if _, err := AutomationValueToVariant(outer); err == nil {
		t.Fatal("expected outer sibling Decimal conversion to fail")
	}
	if object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("deeply nested ByRef snapshot cleanup = %v, want exactly one Release", object.lastClone)
	}
	if object.closed != 0 {
		t.Fatal("deeply nested rollback released the source reference-cell object")
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}

func TestAutomationValueToVariantTransfersDeeplyNestedByRefSnapshotOnSuccess(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/deep-nested-byref-success",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	inner := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 2, Upper: 2}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell},
		},
	}
	outer := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value:   []AutomationValue{inner},
	}
	converted, err := AutomationValueToVariant(outer)
	if err != nil {
		t.Fatalf("convert deeply nested ByRef arrays: %v", err)
	}
	if object.lastClone == nil || object.lastClone.closed != 0 {
		t.Fatalf("successful deeply nested snapshot should remain owned by result; clone=%v", object.lastClone)
	}
	if err := CloseAutomationVariantObjects(converted); err != nil {
		t.Fatalf("close deeply nested converted Variant: %v", err)
	}
	if object.lastClone.closed != 1 {
		t.Fatalf("deeply nested snapshot Release calls = %d, want 1", object.lastClone.closed)
	}
	if object.closed != 0 {
		t.Fatal("closing converted result released the source reference-cell object")
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}


func TestAutomationValueToVariantRetainsDeeplyNestedByRefRollbackFailure(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/deep-nested-byref-rollback-retry",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	inner := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 1, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell},
		},
	}
	outer := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			inner,
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}

	if _, err := AutomationValueToVariant(outer); err == nil {
		t.Fatal("expected outer sibling Decimal conversion and nested snapshot rollback to fail")
	}
	if object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("nested snapshot Release attempts = %v, want one failed attempt", object.lastClone)
	}
	if object.closed != 0 {
		t.Fatal("nested rollback released the source reference-cell object")
	}

	object.lastClone.failClose = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("retry deeply nested snapshot rollback: %v", err)
	}
	if object.lastClone.closed != 2 {
		t.Fatalf("nested snapshot Release attempts after retry = %d, want 2", object.lastClone.closed)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("idempotent nested snapshot cleanup retry: %v", err)
	}
	if object.lastClone.closed != 2 {
		t.Fatal("successful nested snapshot Release was repeated")
	}

	object.failClose = false
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}


func TestAutomationValueToVariantSnapshotsRepeatedOwnedByRefAliasesIndependently(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/repeated-byref-aliases",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	byRef := AutomationValue{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value:   []AutomationValue{byRef, byRef},
	}

	converted, err := AutomationValueToVariant(value)
	if err != nil {
		t.Fatalf("convert repeated ByRef aliases: %v", err)
	}
	if object.clones != 2 || len(object.cloneValues) != 2 {
		t.Fatalf("repeated alias snapshot clones = %d (%d recorded), want two independent snapshots", object.clones, len(object.cloneValues))
	}
	if converted.kind != ArrayKind || len(converted.array) != 2 {
		t.Fatalf("converted repeated aliases = %#v, want two-element array", converted)
	}
	for i, item := range converted.array {
		if item.kind != ObjectKind || item.object != object.cloneValues[i] {
			t.Fatalf("converted alias %d = %#v, want its independently owned snapshot %p", i, item, object.cloneValues[i])
		}
	}
	if err := CloseAutomationVariantObjects(converted); err != nil {
		t.Fatalf("close repeated alias snapshots: %v", err)
	}
	for i, clone := range object.cloneValues {
		if clone.closed != 1 {
			t.Fatalf("snapshot %d Release calls = %d, want exactly one", i, clone.closed)
		}
	}
	if object.closed != 0 {
		t.Fatal("closing repeated alias snapshots released the source object")
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}


func TestAutomationValueToVariantRollsBackRepeatedOwnedByRefAliasesIndependently(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/repeated-byref-aliases-rollback",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	byRef := AutomationValue{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 2}},
		Value: []AutomationValue{
			byRef,
			byRef,
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}

	if _, err := AutomationValueToVariant(value); err == nil {
		t.Fatal("expected later Decimal conversion to fail")
	}
	if object.clones != 2 || len(object.cloneValues) != 2 {
		t.Fatalf("snapshot clones = %d (%d recorded), want two", object.clones, len(object.cloneValues))
	}
	for i, clone := range object.cloneValues {
		if clone.closed != 1 {
			t.Fatalf("snapshot %d rollback Release attempts = %d, want one failed attempt", i, clone.closed)
		}
	}
	if object.closed != 0 {
		t.Fatal("failed conversion released the source reference-cell object")
	}

	for _, clone := range object.cloneValues {
		clone.failClose = false
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("retry both failed alias snapshot releases: %v", err)
	}
	for i, clone := range object.cloneValues {
		if clone.closed != 2 {
			t.Fatalf("snapshot %d Release attempts after retry = %d, want 2", i, clone.closed)
		}
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("idempotent cleanup retry: %v", err)
	}
	for i, clone := range object.cloneValues {
		if clone.closed != 2 {
			t.Fatalf("snapshot %d Release repeated after successful retry: %d", i, clone.closed)
		}
	}

	object.failClose = false
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}


func TestAutomationValueToVariantRollsBackEarlierAliasWhenLaterSnapshotCloneFails(t *testing.T) {
	object := &automationOwnedObjectFixture{failCloneAt: 2}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/repeated-byref-alias-clone-failure",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	byRef := AutomationValue{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value:   []AutomationValue{byRef, byRef},
	}

	if _, err := AutomationValueToVariant(value); err == nil {
		t.Fatal("expected second alias snapshot clone to fail")
	}
	if object.clones != 1 || len(object.cloneValues) != 1 {
		t.Fatalf("successful snapshot clones = %d (%d recorded), want one", object.clones, len(object.cloneValues))
	}
	if object.cloneValues[0].closed != 1 {
		t.Fatalf("first alias rollback Release calls = %d, want exactly one", object.cloneValues[0].closed)
	}
	if object.closed != 0 {
		t.Fatal("failed second snapshot clone released the source object")
	}

	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}


func TestAutomationValueToVariantRollsBackRepeatedAliasesAcrossNestedArrays(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/nested-repeated-byref-aliases",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	byRef := AutomationValue{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell}
	inner := func(item AutomationValue) AutomationValue {
		return AutomationValue{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds:  []ArrayBound{{Lower: -1, Upper: -1}},
			Value:   []AutomationValue{item},
		}
	}
	outer := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 4, Upper: 6}},
		Value: []AutomationValue{
			inner(byRef),
			inner(byRef),
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}

	if _, err := AutomationValueToVariant(outer); err == nil {
		t.Fatal("expected outer sibling conversion to fail")
	}
	if object.clones != 2 || len(object.cloneValues) != 2 {
		t.Fatalf("nested repeated-alias snapshot clones = %d (%d recorded), want two", object.clones, len(object.cloneValues))
	}
	for i, clone := range object.cloneValues {
		if clone.closed != 1 {
			t.Fatalf("nested snapshot %d rollback Release calls = %d, want exactly one", i, clone.closed)
		}
	}
	if object.closed != 0 {
		t.Fatal("nested rollback released the source reference-cell object")
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}


func TestAutomationValueToVariantRetriesFailedNestedRepeatedAliasRollbackIndependently(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/nested-repeated-byref-aliases-retry",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	byRef := AutomationValue{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell}
	inner := func() AutomationValue {
		return AutomationValue{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds:  []ArrayBound{{Lower: 1, Upper: 1}},
			Value:   []AutomationValue{byRef},
		}
	}
	outer := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 2}},
		Value: []AutomationValue{
			inner(),
			inner(),
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}

	if _, err := AutomationValueToVariant(outer); err == nil {
		t.Fatal("expected outer sibling conversion to fail")
	}
	if object.clones != 2 || len(object.cloneValues) != 2 {
		t.Fatalf("nested snapshot clones = %d (%d recorded), want two", object.clones, len(object.cloneValues))
	}
	for i, clone := range object.cloneValues {
		if clone.closed != 1 {
			t.Fatalf("nested snapshot %d initial Release attempts = %d, want one failed attempt", i, clone.closed)
		}
	}
	if object.closed != 0 {
		t.Fatal("nested rollback released the source reference-cell object")
	}

	for _, clone := range object.cloneValues {
		clone.failClose = false
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("retry both nested snapshot cleanup obligations: %v", err)
	}
	for i, clone := range object.cloneValues {
		if clone.closed != 2 {
			t.Fatalf("nested snapshot %d Release attempts after retry = %d, want 2", i, clone.closed)
		}
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("idempotent nested cleanup retry: %v", err)
	}
	for i, clone := range object.cloneValues {
		if clone.closed != 2 {
			t.Fatalf("nested snapshot %d Release repeated after success: %d", i, clone.closed)
		}
	}

	object.failClose = false
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}

type recursiveAutomationValueReference struct{}

func (*recursiveAutomationValueReference) Identity() string { return "recursive" }

func (reference *recursiveAutomationValueReference) Read() (AutomationValue, uint64, error) {
	return AutomationValue{
		VARTYPE: AutomationVTVariant | AutomationVTByRef,
		Reference: reference,
	}, 1, nil
}

func (*recursiveAutomationValueReference) Write(AutomationValue) error { return nil }

func TestAutomationValueByRefValidationEnforcesDepthLimitAcrossReferenceChain(t *testing.T) {
	reference := &recursiveAutomationValueReference{}
	value := AutomationValue{
		VARTYPE: AutomationVTVariant | AutomationVTByRef,
		Reference: reference,
	}

	if err := value.Validate(); err == nil || !strings.Contains(err.Error(), "nesting exceeds") {
		t.Fatalf("Validate error = %v, want ByRef nesting depth limit", err)
	}
	if _, err := AutomationValueToVariant(value); err == nil || !strings.Contains(err.Error(), "nesting exceeds") {
		t.Fatalf("AutomationValueToVariant error = %v, want ByRef nesting depth limit", err)
	}
}

type depthLimitedAutomationReference struct {
	next AutomationValue
	identity string
}

func (reference *depthLimitedAutomationReference) Identity() string { return reference.identity }

func (reference *depthLimitedAutomationReference) Read() (AutomationValue, uint64, error) {
	return reference.next, 1, nil
}

func (*depthLimitedAutomationReference) Write(AutomationValue) error { return nil }

func automationValueWithByRefDepth(depth int) AutomationValue {
	value := AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)}
	for i := 0; i < depth; i++ {
		reference := &depthLimitedAutomationReference{
			next: value,
			identity: fmt.Sprintf("depth/%d", i),
		}
		value = AutomationValue{
			VARTYPE: AutomationVTVariant | AutomationVTByRef,
			Reference: reference,
		}
	}
	return value
}

func TestAutomationValueByRefDepthLimitIsConsistentDuringConversion(t *testing.T) {
	const limit = maxAutomationVariantDepth

	withinLimit := automationValueWithByRefDepth(limit)
	if err := withinLimit.Validate(); err != nil {
		t.Fatalf("Validate at depth limit: %v", err)
	}
	converted, err := AutomationValueToVariant(withinLimit)
	if err != nil {
		t.Fatalf("AutomationValueToVariant at depth limit: %v", err)
	}
	if got, err := converted.Int64(); err != nil || got != 7 {
		t.Fatalf("converted value = %v, %v; want 7", got, err)
	}

	overLimit := automationValueWithByRefDepth(limit + 1)
	if err := overLimit.Validate(); err == nil || !strings.Contains(err.Error(), "nesting exceeds") {
		t.Fatalf("Validate above depth limit = %v, want nesting error", err)
	}
	if _, err := AutomationValueToVariant(overLimit); err == nil || !strings.Contains(err.Error(), "nesting exceeds") {
		t.Fatalf("AutomationValueToVariant above depth limit = %v, want nesting error", err)
	}
}

type growingAutomationValueReference struct {
	reads int
	identity string
	next *growingAutomationValueReference
}

func (reference *growingAutomationValueReference) Identity() string { return reference.identity }

func (reference *growingAutomationValueReference) Read() (AutomationValue, uint64, error) {
	reference.reads++
	if reference.reads == 1 {
		return AutomationValue{VARTYPE: AutomationVTI4, Value: int32(9)}, 1, nil
	}
	if reference.next == nil {
		reference.next = &growingAutomationValueReference{identity: reference.identity + "/next"}
	}
	return AutomationValue{
		VARTYPE: AutomationVTVariant | AutomationVTByRef,
		Reference: reference.next,
	}, 1, nil
}

func (*growingAutomationValueReference) Write(AutomationValue) error { return nil }

func TestAutomationValueConversionBoundsChangingByRefSnapshots(t *testing.T) {
	progressive := &growingAutomationValueReference{identity: "changing/0"}
	outer := &depthLimitedAutomationReference{
		next: AutomationValue{
			VARTYPE: AutomationVTVariant | AutomationVTByRef,
			Reference: progressive,
		},
		identity: "changing/outer",
	}
	value := AutomationValue{
		VARTYPE: AutomationVTVariant | AutomationVTByRef,
		Reference: outer,
	}

	if _, err := AutomationValueToVariant(value); err == nil || !strings.Contains(err.Error(), "nesting exceeds") {
		t.Fatalf("conversion error = %v, want depth error for changing ByRef snapshots", err)
	}
}

