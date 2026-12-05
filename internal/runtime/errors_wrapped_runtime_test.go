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
