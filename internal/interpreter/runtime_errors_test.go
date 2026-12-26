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
		{name: "uninitialized For loop", err: ErrForLoopNotInitialized, number: 92, description: "For loop not initialized"},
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


func TestMapExecutionErrorClassifiesWrappedAutomationHRESULTAndPreservesHostMetadata(t *testing.T) {
	cause := errors.New("native dispatch type mismatch")
	hresult := runtime.NewHRESULTError(int32(-2147352571), cause) // DISP_E_TYPEMISMATCH
	host := runtime.NewHostError(
		0,
		"",
		"Office.Range.Value",
		"office-help.chm",
		1305,
		hresult,
	)
	wrapped := fmt.Errorf("invoke Office property: %w", host)

	mapped := MapExecutionError(wrapped)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 13 || mapped.Description != "Type mismatch" {
		t.Fatalf("mapped VBA error = (%d, %q), want (13, Type mismatch)", mapped.Number, mapped.Description)
	}
	if mapped.Source != "Office.Range.Value" || mapped.HelpFile != "office-help.chm" || mapped.HelpContext != 1305 {
		t.Fatalf("host metadata = %#v, want source/help metadata preserved", mapped)
	}
	if !errors.Is(mapped, cause) {
		t.Fatal("mapped error chain lost native Automation cause")
	}
	var gotHRESULT interface{ HRESULT() int32 }
	if !errors.As(mapped, &gotHRESULT) || gotHRESULT.HRESULT() != int32(-2147352571) {
		t.Fatal("mapped error chain lost original HRESULT")
	}
}

func TestMapExecutionErrorExplicitHostNumberOverridesAutomationHRESULT(t *testing.T) {
	cause := errors.New("native dispatch type mismatch")
	hresult := runtime.NewHRESULTError(int32(-2147352571), cause)
	host := runtime.NewHostError(91, "host selected object error", "Office.Range", "", 0, hresult)

	mapped := MapExecutionError(host)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 91 || mapped.Description != "host selected object error" {
		t.Fatalf("explicit host error metadata = (%d, %q), want (91, host selected object error)", mapped.Number, mapped.Description)
	}
	if !errors.Is(mapped, cause) {
		t.Fatal("mapped error chain lost native cause")
	}
	var gotHRESULT interface{ HRESULT() int32 }
	if !errors.As(mapped, &gotHRESULT) || gotHRESULT.HRESULT() != int32(-2147352571) {
		t.Fatal("explicit host mapping discarded original HRESULT")
	}
}


func TestMapExecutionErrorPreservesAutomationExceptionInfo(t *testing.T) {
	tests := []struct {
		name        string
		info        runtime.AutomationExceptionInfo
		wantNumber  int
		wantHRESULT int32
	}{
		{
			name: "EXCEPINFO SCODE overrides Invoke HRESULT",
			info: runtime.AutomationExceptionInfo{
				SCODE:         int32(-2147352571),
				InvokeHRESULT: int32(-2147352567),
				Description:   "Invalid property value",
				Source:        "Example.Range.Value",
				HelpFile:      "example.chm",
				HelpContext:   73,
				ArgumentIndex: 2, HasArgumentIndex: true,
			},
			wantNumber: 13, wantHRESULT: int32(-2147352571),
		},
		{
			// SCODE takes precedence when present; wCode only governs the
			// number when the server supplied no exception SCODE.
			name: "EXCEPINFO wCode is authoritative when SCODE is absent",
			info: runtime.AutomationExceptionInfo{
				WCode:         17,
				InvokeHRESULT: int32(-2147352567),
				Description:   "Provider-specific failure",
				Source:        "Example.Provider",
				ArgumentIndex: 1, HasArgumentIndex: true,
			},
			wantNumber: 17, wantHRESULT: int32(-2147352567),
		},
		{
			name: "Invoke HRESULT fallback",
			info: runtime.AutomationExceptionInfo{
				InvokeHRESULT: int32(-2147352567),
				Description:   "Dispatch exception",
				Source:        "Example.Dispatch",
			},
			wantNumber: 440, wantHRESULT: int32(-2147352567),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mapped := MapExecutionError(runtime.NewAutomationExceptionHostError(test.info))
			if mapped == nil {
				t.Fatal("MapExecutionError returned nil")
			}
			if mapped.Number != test.wantNumber {
				t.Fatalf("VBA error number = %d, want %d", mapped.Number, test.wantNumber)
			}
			if mapped.Description != test.info.Description || mapped.Source != test.info.Source ||
				mapped.HelpFile != test.info.HelpFile || mapped.HelpContext != int(test.info.HelpContext) {
				t.Fatalf("EXCEPINFO metadata was not preserved: %#v", mapped)
			}

			var exception *runtime.AutomationExceptionError
			if !errors.As(mapped, &exception) {
				t.Fatal("mapped error chain does not expose AutomationExceptionError")
			}
			if exception.HRESULT() != test.wantHRESULT {
				t.Fatalf("preserved HRESULT = %#x, want %#x", uint32(exception.HRESULT()), uint32(test.wantHRESULT))
			}
			if exception.Info.ArgumentIndex != test.info.ArgumentIndex ||
				exception.Info.HasArgumentIndex != test.info.HasArgumentIndex {
				t.Fatalf("puArgErr metadata changed: %#v", exception.Info)
			}
		})
	}
}


func TestMapExecutionErrorPreservesWrappedAutomationExceptionInfo(t *testing.T) {
	info := runtime.AutomationExceptionInfo{
		WCode: 17,
		InvokeHRESULT: int32(-2147352567),
		Description: "Wrapped provider failure",
		Source: "Example.WrappedProvider",
	}
	wrapped := fmt.Errorf("dispatch operation: %w", runtime.NewAutomationExceptionHostError(info))

	mapped := MapExecutionError(wrapped)
	if mapped == nil || mapped.Number != 17 || mapped.Description != info.Description ||
		mapped.Source != info.Source {
		t.Fatalf("wrapped Automation exception metadata = %#v", mapped)
	}
	var exception *runtime.AutomationExceptionError
	if !errors.As(mapped, &exception) {
		t.Fatal("wrapped AutomationExceptionError is not discoverable after mapping")
	}
	if exception.HRESULT() != info.InvokeHRESULT {
		t.Fatalf("wrapped Automation HRESULT = %#x, want %#x",
			uint32(exception.HRESULT()), uint32(info.InvokeHRESULT))
	}
}


// A cleanup HostError in a later errors.Join branch must not override the
// primary VBA error. The full joined tree remains available for diagnostics.
func TestMapExecutionErrorKeepsPrimaryVBAErrorAheadOfCleanupHostError(t *testing.T) {
	cleanupCause := errors.New("cleanup close failed")
	cleanupErr := runtime.NewHostError(
		440,
		"cleanup automation failure",
		"Office.Document.Close",
		"office-help.chm",
		91,
		cleanupCause,
	)
	joined := errors.Join(
		fmt.Errorf("procedure dispatch: %w", ErrUnknownProcedure),
		fmt.Errorf("deferred cleanup: %w", cleanupErr),
	)

	mapped := MapExecutionError(joined)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 35 || mapped.Description != "Sub or Function not defined" {
		t.Fatalf("primary VBA error = (%d, %q), want (35, Sub or Function not defined)", mapped.Number, mapped.Description)
	}
	if !errors.Is(mapped, ErrUnknownProcedure) || !errors.Is(mapped, cleanupCause) {
		t.Fatalf("mapped error chain lost primary or cleanup cause: %v", mapped)
	}
	var retainedHost *runtime.HostError
	if !errors.As(mapped, &retainedHost) {
		t.Fatal("mapped error chain lost cleanup HostError metadata")
	}
	if retainedHost.Number != 440 || retainedHost.Source != "Office.Document.Close" {
		t.Fatalf("cleanup HostError changed in error chain: %#v", retainedHost)
	}
}

// Wrapping the join in operation context must preserve the same primary-error
// ordering; adapters commonly add fmt.Errorf context around joined failures.
func TestMapExecutionErrorKeepsPrimaryErrorThroughWrappedJoin(t *testing.T) {
	cleanupErr := runtime.NewHostError(440, "cleanup failed", "Office.Close", "", 0, errors.New("close"))
	joined := fmt.Errorf("transaction failed: %w", errors.Join(runtime.ErrReturnWithoutGoSub, cleanupErr))

	mapped := MapExecutionError(joined)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 3 || mapped.Description != "Return without GoSub" {
		t.Fatalf("mapped primary error = (%d, %q), want (3, Return without GoSub)", mapped.Number, mapped.Description)
	}
	var retainedHost *runtime.HostError
	if !errors.As(mapped, &retainedHost) || retainedHost.Number != 440 {
		t.Fatal("wrapped join lost secondary cleanup HostError")
	}
}


func TestMapExecutionErrorClassifiesBadRecordLength(t *testing.T) {
	err := fmt.Errorf("Put record: %w", ErrBadRecordLength)
	mapped := MapExecutionError(err)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 59 || mapped.Description != "Bad record length" {
		t.Fatalf("mapped error = (%d, %q), want (59, Bad record length)", mapped.Number, mapped.Description)
	}
	if !errors.Is(mapped, ErrBadRecordLength) {
		t.Fatalf("mapped error lost ErrBadRecordLength cause: %v", mapped)
	}
}

func TestInterpreterForLoopErrorSentinelAliasesRuntimeSentinel(t *testing.T) {
	if !errors.Is(ErrForLoopNotInitialized, runtime.ErrForLoopNotInitialized) {
		t.Fatalf("interpreter For loop error %v does not match runtime sentinel %v", ErrForLoopNotInitialized, runtime.ErrForLoopNotInitialized)
	}
}
