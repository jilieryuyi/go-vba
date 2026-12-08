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
	if !errors.Is(mapped, outer) {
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
