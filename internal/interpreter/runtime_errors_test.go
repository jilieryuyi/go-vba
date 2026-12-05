package interpreter

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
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
		{name: "bad file mode", err: ErrBadFileMode, number: 54, description: "Bad file mode"},
		{name: "rename across drives", err: ErrDifferentDrive, number: 74, description: "Can't rename with different drive"},
		{name: "path file access", err: ErrPathFileAccess, number: 75, description: "Path/File access error"},
		{name: "path not found", err: fmt.Errorf("parent directory: %w", ErrPathNotFound), number: 76, description: "Path not found"},
		{name: "disk full", err: io.ErrShortWrite, number: 61, description: "Disk full"},
		{name: "end of file", err: io.EOF, number: 62, description: "Input past end of file"},
		{name: "unexpected end of file", err: io.ErrUnexpectedEOF, number: 62, description: "Input past end of file"},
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



func TestMapExecutionErrorClassifiesFilesystemFailures(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		number      int
		description string
	}{
		{name: "missing path", err: fs.ErrNotExist, number: 53, description: "File not found"},
		{name: "existing destination", err: fs.ErrExist, number: 58, description: "File already exists"},
		{name: "permission denied", err: fs.ErrPermission, number: 70, description: "Permission denied"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wrapped := fmt.Errorf("provider operation: %w", test.err)
			mapped := MapExecutionError(wrapped)
			if mapped == nil {
				t.Fatal("MapExecutionError returned nil")
			}
			if mapped.Number != test.number || mapped.Description != test.description {
				t.Fatalf("mapped error = (%d, %q), want (%d, %q)", mapped.Number, mapped.Description, test.number, test.description)
			}
			if !errors.Is(mapped.Cause, test.err) {
				t.Fatalf("mapped cause %v does not retain %v", mapped.Cause, test.err)
			}
		})
	}
}

func TestMapExecutionErrorPreservesExplicitHostFilesystemError(t *testing.T) {
	hostErr := runtime.NewHostError(440, "Office storage denied", "Office.FileSystem", "", 0, fs.ErrPermission)
	mapped := MapExecutionError(hostErr)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 440 || mapped.Description != "Office storage denied" || mapped.Source != "Office.FileSystem" {
		t.Fatalf("host metadata was not preserved: %#v", mapped)
	}
}

func TestMapExecutionErrorPreservesHostDescriptionForClassifiedFilesystemCause(t *testing.T) {
	hostErr := runtime.NewHostError(0, "Virtual store reports missing item", "Office.VirtualFS", "", 0, fs.ErrNotExist)
	mapped := MapExecutionError(hostErr)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 53 || mapped.Description != "Virtual store reports missing item" || mapped.Source != "Office.VirtualFS" {
		t.Fatalf("mapped host error = %#v", mapped)
	}
}


func TestMapExecutionErrorPreservesWrappedHostMetadata(t *testing.T) {
	hostErr := runtime.NewHostError(
		0,
		"Office storage access denied",
		"Office.FileSystem.Close",
		"office-help.chm",
		91,
		fs.ErrPermission,
	)
	wrapped := fmt.Errorf("Close 12: provider rejected close: %w", hostErr)
	mapped := MapExecutionError(wrapped)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 70 || mapped.Description != "Office storage access denied" ||
		mapped.Source != "Office.FileSystem.Close" || mapped.HelpFile != "office-help.chm" ||
		mapped.HelpContext != 91 {
		t.Fatalf("wrapped HostError metadata was not preserved: %#v", mapped)
	}
	if !errors.Is(mapped.Cause, fs.ErrPermission) {
		t.Fatalf("mapped cause %v does not retain fs.ErrPermission", mapped.Cause)
	}
}

func TestMapExecutionErrorPreservesWrappedExplicitHostNumber(t *testing.T) {
	hostErr := runtime.NewHostError(
		440,
		"Office provider close failed",
		"Office.FileSystem.Close",
		"",
		0,
		fs.ErrPermission,
	)
	wrapped := fmt.Errorf("Close 12: %w", hostErr)
	mapped := MapExecutionError(wrapped)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 440 || mapped.Description != "Office provider close failed" ||
		mapped.Source != "Office.FileSystem.Close" {
		t.Fatalf("explicit wrapped HostError metadata was not preserved: %#v", mapped)
	}
}


func TestMapExecutionErrorPreservesHostMetadataAcrossJoinedCauses(t *testing.T) {
	secondaryCause := errors.New("provider diagnostic context")
	hostErr := runtime.NewHostError(
		0,
		"Office virtual filesystem rejected the operation",
		"Office.FileSystem.Open",
		"office-help.chm",
		117,
		errors.Join(fs.ErrPermission, secondaryCause),
	)
	wrapped := fmt.Errorf("dispatch Invoke failed: %w", hostErr)

	mapped := MapExecutionError(wrapped)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 70 {
		t.Fatalf("error number = %d, want 70", mapped.Number)
	}
	if mapped.Description != "Office virtual filesystem rejected the operation" ||
		mapped.Source != "Office.FileSystem.Open" ||
		mapped.HelpFile != "office-help.chm" ||
		mapped.HelpContext != 117 {
		t.Fatalf("joined HostError metadata was not preserved: %#v", mapped)
	}
	if !errors.Is(mapped.Cause, fs.ErrPermission) {
		t.Fatal("mapped cause lost filesystem permission classification")
	}
	if !errors.Is(mapped.Cause, secondaryCause) {
		t.Fatal("mapped cause lost secondary provider diagnostic")
	}
}

func TestMapExecutionErrorDoesNotReplaceExplicitHostNumberForJoinedCause(t *testing.T) {
	secondaryCause := errors.New("provider-specific failure")
	hostErr := runtime.NewHostError(
		440,
		"Office automation provider failure",
		"Office.Application.Run",
		"",
		0,
		errors.Join(ErrUnknownProcedure, secondaryCause),
	)

	mapped := MapExecutionError(hostErr)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 440 || mapped.Description != "Office automation provider failure" {
		t.Fatalf("explicit HostError metadata was replaced: %#v", mapped)
	}
	if !errors.Is(mapped.Cause, ErrUnknownProcedure) || !errors.Is(mapped.Cause, secondaryCause) {
		t.Fatalf("joined HostError causes were not retained: %#v", mapped.Cause)
	}
}
