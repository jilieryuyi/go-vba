package runtime

import (
	"errors"
	"fmt"
	"testing"
)

type nonComparableRuntimeWrapper []string

func (e nonComparableRuntimeWrapper) Error() string { return fmt.Sprint([]string(e)) }

func TestMapErrorPreservesWrappersAroundRuntimeError(t *testing.T) {
	outer := errors.New("outer adapter context")
	innerCause := errors.New("runtime cause")
	original := &RuntimeError{
		Number: 13,
		Description: "Type mismatch",
		Cause: innerCause,
		CallStack: []ErrorFrame{{Procedure: "Workbook.Save"}},
	}
	wrapped := fmt.Errorf("dispatch operation: %w", original)
	err := errors.Join(outer, wrapped)

	mapped := MapError(err)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 13 || mapped.Description != "Type mismatch" {
		t.Fatalf("mapped metadata = %#v", mapped)
	}
	for _, cause := range []error{outer, innerCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain does not preserve %v", cause)
		}
	}
	mapped.CallStack[0].Procedure = "changed"
	if original.CallStack[0].Procedure != "Workbook.Save" {
		t.Fatal("MapError shared the original call-stack backing array")
	}
}

func TestMapErrorPreservesNonComparableWrapperAroundRuntimeError(t *testing.T) {
	outer := nonComparableRuntimeWrapper{"adapter", "context"}
	original := &RuntimeError{Number: 91, Description: "Object variable not set"}
	err := errors.Join(outer, fmt.Errorf("runtime boundary: %w", original))

	mapped := MapError(err)
	if mapped == nil || mapped.Number != 91 {
		t.Fatalf("mapped error = %#v", mapped)
	}
	if !errors.As(mapped, new(nonComparableRuntimeWrapper)) {
		t.Fatal("non-comparable outer wrapper was lost")
	}
}


func TestMapErrorPrefersPrimaryRuntimeErrorOverJoinedCleanupHostError(t *testing.T) {
	primaryCause := errors.New("original VBA evaluation cause")
	cleanupCause := errors.New("Office adapter Close failed")
	primary := &RuntimeError{
		Number: 728,
		Description: "primary VBA failure",
		CallStack: []ErrorFrame{{Procedure: "Workbook.Save"}},
		Cause: primaryCause,
	}
	cleanup := &HostError{
		Number: 91,
		Description: "cleanup object failure",
		Source: "Office.Workbook.Close",
		Cause: cleanupCause,
	}

	// This mirrors HostArgumentTransactionError: primary first, followed by
	// cleanup failures. An outer adapter wrapper must not change precedence.
	err := fmt.Errorf("Host transaction boundary: %w", errors.Join(primary, cleanup))
	mapped := MapError(err)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != primary.Number || mapped.Description != primary.Description {
		t.Fatalf("mapped metadata = (%d, %q), want primary VBA metadata (%d, %q)",
			mapped.Number, mapped.Description, primary.Number, primary.Description)
	}
	if len(mapped.CallStack) != 1 || mapped.CallStack[0].Procedure != "Workbook.Save" {
		t.Fatalf("primary call stack = %#v, want original VBA frame", mapped.CallStack)
	}
	for _, cause := range []error{primaryCause, cleanupCause, primary, cleanup} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain lost cause %v", cause)
		}
	}
	var gotHost *HostError
	if !errors.As(mapped, &gotHost) || gotHost != cleanup {
		t.Fatalf("cleanup HostError should remain inspectable: got %#v", gotHost)
	}
}


func TestMapErrorKeepsPrimaryRuntimeErrorAcrossMultipleNestedCleanupErrors(t *testing.T) {
	primaryCause := errors.New("VBA calculation failed")
	rollbackCause := errors.New("Host Rollback failed")
	closeCause := errors.New("Host Close failed")
	primary := &RuntimeError{
		Number: 6,
		Description: "Overflow",
		Source: "Module.Calculate",
		Cause: primaryCause,
	}
	rollback := &HostError{
		Number: 91,
		Description: "rollback cleanup failure",
		Source: "Office.Transaction.Rollback",
		Cause: rollbackCause,
	}
	closeFailure := &HostError{
		Number: 440,
		Description: "close cleanup failure",
		Source: "Office.Transaction.Close",
		Cause: closeCause,
	}

	// Exercise both a non-comparable error value and nested joined cleanup
	// branches before mapping the primary VBA error.
	outer := nonComparableRuntimeWrapper{"adapter", "dispatch"}
	err := fmt.Errorf("transaction boundary: %w", errors.Join(
		outer,
		fmt.Errorf("primary invocation: %w", primary),
		errors.Join(rollback, closeFailure),
	))
	mapped := MapError(err)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != primary.Number || mapped.Description != primary.Description ||
		mapped.Source != primary.Source {
		t.Fatalf("mapped metadata = %#v; want primary RuntimeError metadata", mapped)
	}
	// A slice-backed value is not comparable, so errors.Is can never match it.
	for _, cause := range []error{primary, primaryCause, rollback, rollbackCause, closeFailure, closeCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain lost cause %v", cause)
		}
	}
	if !errors.As(mapped, new(nonComparableRuntimeWrapper)) {
		t.Error("mapped error chain lost the non-comparable adapter wrapper")
	}
	var gotRollback *HostError
	if !errors.As(mapped, &gotRollback) || gotRollback != rollback {
		t.Errorf("first cleanup HostError should remain discoverable: %#v", gotRollback)
	}
	if !errors.Is(mapped, closeFailure) {
		t.Error("later Close HostError is not discoverable through the joined cause tree")
	}
}
