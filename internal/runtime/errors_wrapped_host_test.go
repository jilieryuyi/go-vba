package runtime

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

func TestMapErrorPreservesWrappersOutsideHostError(t *testing.T) {
	outerCause := errors.New("outer adapter sentinel")
	hostCause := errors.New("host transport failure")
	host := NewHostError(91, "host object failure", "Office.Range", "", 0, hostCause)
	wrapped := fmt.Errorf("dispatch boundary: %w", host)
	wrapped = fmt.Errorf("request boundary: %w", errors.Join(outerCause, wrapped))

	mapped := MapError(wrapped)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 || mapped.Description != "host object failure" {
		t.Fatalf("mapped host metadata = %#v", mapped)
	}
	for _, cause := range []error{outerCause, hostCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain does not preserve %v", cause)
		}
	}
	var gotHost *HostError
	if !errors.As(mapped, &gotHost) {
		t.Fatal("mapped wrapped error chain does not expose the original HostError")
	}
	if gotHost.Description != "host object failure" || gotHost.Source != "Office.Range" {
		t.Errorf("errors.As HostError = %#v, want original host metadata", gotHost)
	}
}

func TestMapErrorPreservesOuterWrapperAroundHostWithoutCause(t *testing.T) {
	sentinel := errors.New("adapter sentinel")
	host := NewHostError(0, "adapter supplied description", "Office.Workbook", "", 0, nil)
	mapped := MapError(fmt.Errorf("adapter context: %w", errors.Join(sentinel, host)))
	if mapped == nil || mapped.Description != "adapter supplied description" {
		t.Fatalf("mapped error = %#v", mapped)
	}
	if !errors.Is(mapped, sentinel) {
		t.Fatal("outer adapter sentinel was lost from the mapped cause chain")
	}
}


func TestMapErrorPreservesDirectHostErrorTypeAndCause(t *testing.T) {
	providerSentinel := errors.New("provider diagnostic")
	host := &HostError{
		Number: 438,
		Description: "host member failure",
		Source: "Office.Range.Value",
		HelpFile: "office-help.chm",
		HelpContext: 4380,
		Cause: providerSentinel,
	}
	mapped := MapError(host)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	var gotHost *HostError
	if !errors.As(mapped, &gotHost) {
		t.Fatalf("mapped error chain does not expose original *HostError: %T %v", mapped, mapped)
	}
	if gotHost != host {
		t.Fatalf("errors.As returned HostError %p, want original %p", gotHost, host)
	}
	if !errors.Is(mapped, providerSentinel) {
		t.Fatal("mapped error chain does not preserve provider cause")
	}
	if mapped.Number != host.Number || mapped.Description != host.Description ||
		mapped.Source != host.Source || mapped.HelpFile != host.HelpFile || mapped.HelpContext != host.HelpContext {
		t.Fatalf("mapped VBA metadata = %#v, want HostError metadata", mapped)
	}
}


func TestMapErrorPreservesNestedHostErrorMetadataAndCauseChain(t *testing.T) {
	providerSentinel := errors.New("inner provider sentinel")
	inner := &HostError{
		Number: 438,
		Description: "inner dispatch failure",
		Source: "Office.Range.Value",
		HelpFile: "inner.chm",
		HelpContext: 4380,
		Cause: providerSentinel,
	}
	outer := &HostError{
		Number: 91,
		Description: "outer object failure",
		Source: "Office.Workbook",
		HelpFile: "outer.chm",
		HelpContext: 9100,
		Cause: fmt.Errorf("adapter invocation: %w", inner),
	}

	mapped := MapError(outer)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 || mapped.Description != "outer object failure" ||
		mapped.Source != "Office.Workbook" || mapped.HelpFile != "outer.chm" ||
		mapped.HelpContext != 9100 {
		t.Fatalf("outer HostError metadata was not given precedence: %#v", mapped)
	}
	var gotOuter *HostError
	if !errors.As(mapped, &gotOuter) || gotOuter != outer {
		t.Fatalf("outer HostError not discoverable: got %#v", gotOuter)
	}
	var gotInner *HostError
	if !errors.As(errors.Unwrap(gotOuter), &gotInner) || gotInner != inner {
		t.Fatalf("inner HostError not discoverable through outer cause: got %#v", gotInner)
	}
	if !errors.Is(mapped, providerSentinel) {
		t.Fatal("nested provider sentinel was lost")
	}
}

func TestMapErrorPreservesEveryHostErrorInJoinedCauses(t *testing.T) {
	firstCause := errors.New("first provider sentinel")
	secondCause := errors.New("second provider sentinel")
	first := &HostError{Number: 438, Description: "first host failure", Source: "Office.Range", Cause: firstCause}
	second := &HostError{Number: 91, Description: "second host failure", Source: "Office.Workbook", Cause: secondCause}

	mapped := MapError(errors.Join(first, second))
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != first.Number || mapped.Description != first.Description || mapped.Source != first.Source {
		t.Fatalf("first HostError should supply primary VBA metadata: %#v", mapped)
	}
	var gotFirst *HostError
	if !errors.As(mapped, &gotFirst) || gotFirst != first {
		t.Fatalf("first HostError not discoverable: %#v", gotFirst)
	}
	joined, ok := mapped.Cause.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("mapped cause = %T, want joined multi-error", mapped.Cause)
	}
	causes := joined.Unwrap()
	if len(causes) != 2 {
		t.Fatalf("joined causes = %d, want 2", len(causes))
	}
	var gotSecond *HostError
	if !errors.As(causes[1], &gotSecond) || gotSecond != second {
		t.Fatalf("second HostError = %#v, want original %#v", gotSecond, second)
	}
	for _, sentinel := range []error{firstCause, secondCause} {
		if !errors.Is(mapped, sentinel) {
			t.Errorf("joined provider sentinel %v was lost", sentinel)
		}
	}
}


func TestMapErrorKnownPrimaryFailureWinsOverLaterCleanupHostError(t *testing.T) {
	cleanupCause := errors.New("cleanup close failure")
	cleanup := NewHostError(440, "cleanup automation failure", "Office.Close", "", 0, cleanupCause)
	joined := errors.Join(
		fmt.Errorf("procedure execution: %w", ErrReturnWithoutGoSub),
		fmt.Errorf("deferred cleanup: %w", cleanup),
	)

	mapped := MapError(joined)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 3 || mapped.Description != "Return without GoSub" {
		t.Fatalf("primary error = (%d, %q), want VBA error 3", mapped.Number, mapped.Description)
	}
	if !errors.Is(mapped, ErrReturnWithoutGoSub) || !errors.Is(mapped, cleanupCause) {
		t.Fatalf("mapped cause chain lost primary or cleanup failure: %v", mapped)
	}
	var gotCleanup *HostError
	if !errors.As(mapped, &gotCleanup) || gotCleanup.Number != 440 || gotCleanup.Source != "Office.Close" {
		t.Fatalf("cleanup HostError not retained: %#v", gotCleanup)
	}
}

func TestMapErrorUnclassifiedFirstJoinBranchDoesNotHideTypedHostError(t *testing.T) {
	adapterDiagnostic := errors.New("adapter supplied context without VBA classification")
	host := NewHostError(91, "object not set", "Office.Range.Value", "", 0, errors.New("provider failure"))
	mapped := MapError(errors.Join(adapterDiagnostic, host))
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 || mapped.Description != "object not set" || mapped.Source != "Office.Range.Value" {
		t.Fatalf("typed HostError metadata was not retained: %#v", mapped)
	}
	if !errors.Is(mapped, adapterDiagnostic) {
		t.Fatal("outer adapter diagnostic was lost from cause chain")
	}
}


func TestMapErrorNestedJoinKeepsPrimaryRuntimeErrorAndAllCleanupCauses(t *testing.T) {
	primaryCause := errors.New("procedure body failure")
	firstCleanupCause := errors.New("rollback failure")
	secondCleanupCause := errors.New("close failure")
	primary := &RuntimeError{
		Number:      35,
		Description: "Sub or Function not defined",
		Source:      "Module1.Worker",
		Cause:       primaryCause,
		CallStack:   []ErrorFrame{{}},
	}
	rollback := NewHostError(440, "rollback automation failure", "Office.Transaction.Rollback", "", 0, firstCleanupCause)
	closeErr := NewHostError(91, "close object failure", "Office.Range.Close", "", 0, secondCleanupCause)

	// The operation error is nested under both a join and a single-error
	// wrapper. Cleanup failures are retained, but must not replace error 35.
	inner := errors.Join(fmt.Errorf("execution wrapper: %w", primary), rollback)
	outer := fmt.Errorf("evaluation teardown: %w", errors.Join(inner, closeErr))

	mapped := MapError(outer)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 35 || mapped.Description != primary.Description || mapped.Source != primary.Source {
		t.Fatalf("primary runtime metadata = %#v, want error 35 from procedure execution", mapped)
	}
	for _, cause := range []error{primaryCause, firstCleanupCause, secondCleanupCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped cause chain lost %v", cause)
		}
	}
	var gotRollback *HostError
	if !errors.As(mapped, &gotRollback) || gotRollback.Source != "Office.Transaction.Rollback" {
		t.Fatalf("rollback HostError not retained: %#v", gotRollback)
	}
	var gotClose *HostError
	if !errors.As(mapped, &gotClose) || gotClose.Source != "Office.Range.Close" {
		t.Fatalf("close HostError not retained: %#v", gotClose)
	}

	// RuntimeError values are copied at the mapping boundary. Mutating the
	// returned stack must not mutate the error object supplied by the caller.
	originalFrame := primary.CallStack[0]
	mapped.CallStack[0] = ErrorFrame{}
	if !reflect.DeepEqual(primary.CallStack[0], originalFrame) {
		t.Fatal("mapped CallStack aliases the original RuntimeError")
	}
}


func TestMapErrorPrimaryHostErrorWinsOverLaterRuntimeCleanupError(t *testing.T) {
	operationCause := errors.New("Office document save failed")
	cleanupCause := errors.New("VBA teardown failed")
	primary := NewHostError(4605, "Document is locked", "Office.Document.Save", "office-help.chm", 88, operationCause)
	cleanup := &RuntimeError{
		Number:      91,
		Description: "Object variable or With block variable not set",
		Source:      "Module1.Cleanup",
		Cause:       cleanupCause,
	}
	joined := fmt.Errorf("evaluation boundary: %w", errors.Join(
		fmt.Errorf("host operation: %w", primary),
		fmt.Errorf("deferred cleanup: %w", cleanup),
	))

	mapped := MapError(joined)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 4605 || mapped.Description != "Document is locked" ||
		mapped.Source != "Office.Document.Save" || mapped.HelpFile != "office-help.chm" ||
		mapped.HelpContext != 88 {
		t.Fatalf("primary HostError metadata = %#v, want operation error 4605", mapped)
	}
	for _, cause := range []error{operationCause, cleanupCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain lost %v", cause)
		}
	}
	var gotPrimary *HostError
	if !errors.As(mapped, &gotPrimary) || gotPrimary.Number != 4605 {
		t.Fatalf("primary HostError not discoverable: %#v", gotPrimary)
	}
	var gotCleanup *RuntimeError
	if !errors.As(mapped, &gotCleanup) || gotCleanup.Number != 91 {
		t.Fatalf("cleanup RuntimeError not discoverable: %#v", gotCleanup)
	}
}


func TestMapErrorUnclassifiedPrimaryDiagnosticDoesNotHideTypedRuntimeCleanupError(t *testing.T) {
	operationDiagnostic := errors.New("adapter returned an unclassified operation diagnostic")
	cleanupCause := errors.New("cleanup procedure failed")
	cleanup := &RuntimeError{
		Number:      91,
		Description: "Object variable or With block variable not set",
		Source:      "Module1.Cleanup",
		Cause:       cleanupCause,
		CallStack:   []ErrorFrame{{}},
	}
	joined := fmt.Errorf("evaluation teardown: %w", errors.Join(
		fmt.Errorf("operation adapter: %w", operationDiagnostic),
		fmt.Errorf("cleanup adapter: %w", cleanup),
	))

	mapped := MapError(joined)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 || mapped.Description != cleanup.Description || mapped.Source != cleanup.Source {
		t.Fatalf("typed cleanup RuntimeError metadata = %#v, want VBA error 91", mapped)
	}
	for _, cause := range []error{operationDiagnostic, cleanupCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain lost %v", cause)
		}
	}
	var gotRuntime *RuntimeError
	if !errors.As(mapped, &gotRuntime) || gotRuntime.Number != 91 {
		t.Fatalf("typed cleanup RuntimeError not discoverable: %#v", gotRuntime)
	}
}


func TestMapErrorRecognizedAutomationHRESULT440RemainsPrimaryOverCleanupHostError(t *testing.T) {
	operationCause := errors.New("IDispatch operation raised DISP_E_EXCEPTION")
	cleanupCause := errors.New("cleanup object release failed")
	operation := NewHRESULTError(int32(0x80020009), operationCause)
	cleanup := NewHostError(91, "cleanup object not set", "Office.Range.Close", "", 0, cleanupCause)

	joined := fmt.Errorf("evaluation teardown: %w", errors.Join(
		fmt.Errorf("host invocation: %w", operation),
		fmt.Errorf("deferred cleanup: %w", cleanup),
	))
	mapped := MapError(joined)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 440 || mapped.Description != "Automation error" {
		t.Fatalf("primary HRESULT mapping = (%d, %q), want VBA Automation error 440", mapped.Number, mapped.Description)
	}
	for _, cause := range []error{operationCause, cleanupCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped cause chain lost %v", cause)
		}
	}
	var gotCleanup *HostError
	if !errors.As(mapped, &gotCleanup) || gotCleanup.Number != 91 {
		t.Fatalf("cleanup HostError not retained: %#v", gotCleanup)
	}
}
