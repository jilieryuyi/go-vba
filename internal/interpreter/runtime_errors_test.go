package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestMapExecutionErrorClassifiesInterpreterFailures(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		number      int
		description string
	}{
		{name: "procedure call depth", err: ErrProcedureDepth, number: 28, description: "Out of stack space"},
		{name: "unknown procedure", err: ErrUnknownProcedure, number: 35, description: "Sub or Function not defined"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mapped := MapExecutionError(test.err)
			if mapped == nil {
				t.Fatal("MapExecutionError returned nil")
			}
			if mapped.Number != test.number {
				t.Fatalf("error number = %d, want %d", mapped.Number, test.number)
			}
			if mapped.Description != test.description {
				t.Fatalf("description = %q, want %q", mapped.Description, test.description)
			}
			if mapped.Source != "GoVBA" {
				t.Fatalf("source = %q, want GoVBA", mapped.Source)
			}
			if !errors.Is(mapped.Cause, test.err) {
				t.Fatalf("mapped cause %v does not retain original error %v", mapped.Cause, test.err)
			}
		})
	}
}

func TestMapExecutionErrorPreservesExistingRuntimeError(t *testing.T) {
	original := &runtime.RuntimeError{
		Number:      440,
		Description: "Automation error",
		Source:      "TestHost",
	}
	mapped := MapExecutionError(original)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != original.Number || mapped.Description != original.Description || mapped.Source != original.Source {
		t.Fatalf("existing RuntimeError metadata was not preserved: %#v", mapped)
	}
}

func TestMapExecutionErrorNil(t *testing.T) {
	if mapped := MapExecutionError(nil); mapped != nil {
		t.Fatalf("MapExecutionError(nil) = %#v, want nil", mapped)
	}
}
