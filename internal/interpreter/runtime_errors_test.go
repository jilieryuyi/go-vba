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

func TestMapExecutionErrorPreservesExplicitHostMetadataWhenCauseIsInterpreterError(t *testing.T) {
	hostErr := runtime.NewHostError(
		440,
		"host automation failure",
		"Office.Workbook.Open",
		"office-help.chm",
		73,
		ErrUnknownProcedure,
	)
	mapped := MapExecutionError(hostErr)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 440 || mapped.Description != "host automation failure" ||
		mapped.Source != "Office.Workbook.Open" || mapped.HelpFile != "office-help.chm" ||
		mapped.HelpContext != 73 {
		t.Fatalf("explicit HostError metadata was not preserved: %#v", mapped)
	}
	if !errors.Is(mapped.Cause, ErrUnknownProcedure) {
		t.Fatalf("mapped cause %v does not retain interpreter cause", mapped.Cause)
	}
}

func TestMapExecutionErrorClassifiesWrappedInterpreterCauseWithoutDroppingHostMetadata(t *testing.T) {
	hostErr := runtime.NewHostError(
		0,
		"host supplied detail",
		"Office.Workbook.Open",
		"office-help.chm",
		73,
		ErrUnknownProcedure,
	)
	mapped := MapExecutionError(hostErr)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 35 {
		t.Fatalf("error number = %d, want 35", mapped.Number)
	}
	if mapped.Description != "host supplied detail" ||
		mapped.Source != "Office.Workbook.Open" || mapped.HelpFile != "office-help.chm" ||
		mapped.HelpContext != 73 {
		t.Fatalf("host metadata was lost during interpreter classification: %#v", mapped)
	}
}

func TestMapExecutionErrorDoesNotOverrideExistingRuntimeErrorNumber(t *testing.T) {
	original := &runtime.RuntimeError{
		Number:      440,
		Description: "host automation failure",
		Source:      "Office.Workbook.Open",
		Cause:       ErrUnknownProcedure,
	}
	mapped := MapExecutionError(original)
	if mapped.Number != original.Number || mapped.Description != original.Description ||
		mapped.Source != original.Source {
		t.Fatalf("existing RuntimeError was overridden by its cause: %#v", mapped)
	}
}


func TestMapExecutionErrorUsesCanonicalDescriptionWhenHostOmitsOne(t *testing.T) {
	hostErr := runtime.NewHostError(
		0,
		"",
		"Office.Workbook.Open",
		"office-help.chm",
		73,
		ErrUnknownProcedure,
	)
	mapped := MapExecutionError(hostErr)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 35 || mapped.Description != "Sub or Function not defined" {
		t.Fatalf("mapped VBA error = %#v, want number 35 and canonical description", mapped)
	}
	if mapped.Source != "Office.Workbook.Open" || mapped.HelpFile != "office-help.chm" || mapped.HelpContext != 73 {
		t.Fatalf("host source/help metadata was lost: %#v", mapped)
	}
	if !errors.Is(mapped.Cause, ErrUnknownProcedure) {
		t.Fatalf("mapped cause %v does not retain ErrUnknownProcedure", mapped.Cause)
	}
}
