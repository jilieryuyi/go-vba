package interpreter

import (
	"errors"
	"io"
	"io/fs"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

var (
	ErrBadFileNumber = errors.New("VBA bad file name or number")
	ErrFileAlreadyOpen = errors.New("VBA file already open")
	ErrInputPastEnd = errors.New("VBA input past end of file")
	ErrBadFileMode = errors.New("VBA bad file mode")
	ErrBadRecordLength = errors.New("VBA bad record length")
	ErrDiskFull = errors.New("VBA disk full")
	ErrDifferentDrive = errors.New("VBA cannot rename across different drives")
	ErrPathFileAccess = errors.New("VBA path/file access error")
	ErrPathNotFound = errors.New("VBA path not found")
)

// MapExecutionError converts an interpreter execution error into the stable
// VBA RuntimeError representation used by Err handling and Host Adapters.
func MapExecutionError(err error) *runtime.RuntimeError {
	if err == nil {
		return nil
	}

	// errors.Join keeps the operation failure in its first branch and cleanup
	// diagnostics in later ones. When that first branch is an interpreter
	// failure this package recognizes, it is the primary VBA outcome; a cleanup
	// HostError reached later in the tree must not replace it.
	if primary := interpreterPrimaryJoinBranch(err); primary != nil {
		if mapped := MapExecutionError(primary); mapped != nil {
			copy := *mapped
			copy.CallStack = append([]runtime.ErrorFrame(nil), mapped.CallStack...)
			copy.Cause = err
			return &copy
		}
	}

	// Explicit RuntimeError and HostError metadata is authoritative. In
	// particular, do not replace a host's error number merely because its
	// wrapped cause happens to match an interpreter sentinel.
	var existing *runtime.RuntimeError
	if errors.As(err, &existing) {
		return runtime.MapError(err)
	}
	var host *runtime.HostError
	if errors.As(err, &host) && host.Number != 0 {
		// runtime.MapError preserves the complete wrapper chain while keeping
		// the provider's original cause text. Do not replace RuntimeError.Cause
		// with host.Cause here: AutomationExceptionError (and any surrounding
		// adapter/join context) may carry metadata that must remain discoverable
		// through errors.As, including EXCEPINFO and the original HRESULT.
		return runtime.MapError(err)
	}

	number, classified := interpreterErrorNumber(err)
	if !classified {
		return runtime.MapError(err)
	}

	// Let the runtime mapper retain Source, HelpFile, HelpContext and the
	// original cause from any wrapping HostError, then specialize only the
	// interpreter error number/description.
	mapped := runtime.MapError(err)
	if mapped == nil {
		return nil
	}
	definition, ok := runtime.ErrorDefinitionFor(number)
	mapped.Number = number
	// VBA sources report GoVBA as the origin unless the failure itself named
	// a host adapter.
	if mapped.Source == "" {
		mapped.Source = "GoVBA"
	}
	// A recognized interpreter error must expose the canonical VBA
	// description. A host-provided description remains authoritative even
	// when the host asks GoVBA to classify the wrapped cause (Number == 0).
	var hostWithDescription *runtime.HostError
	hasHostDescription := errors.As(err, &hostWithDescription) && hostWithDescription.Description != ""
	if ok && !hasHostDescription {
		mapped.Description = definition.Description
	}
	return mapped
}

// interpreterPrimaryJoinBranch returns the first branch of an errors.Join tree
// when that branch carries an interpreter error classification. Wrappers around
// the join are transparent; typed VBA errors are handled by MapExecutionError's
// own precedence rules.
func interpreterPrimaryJoinBranch(err error) error {
	if err == nil {
		return nil
	}
	switch err.(type) {
	case *runtime.RuntimeError, *runtime.HostError:
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		causes := joined.Unwrap()
		if len(causes) == 0 {
			return nil
		}
		if _, classified := interpreterErrorNumber(causes[0]); classified {
			return causes[0]
		}
		return nil
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return interpreterPrimaryJoinBranch(wrapped.Unwrap())
	}
	return nil
}

// interpreterErrorNumber reports the VBA number this package assigns to a
// recognized interpreter or filesystem failure.
func interpreterErrorNumber(err error) (int, bool) {
	switch {
	case errors.Is(err, ErrProcedureDepth):
		return 28, true // Out of stack space.
	case errors.Is(err, ErrUnknownProcedure):
		return 35, true // Sub or Function not defined.
	case errors.Is(err, runtime.ErrForLoopNotInitialized):
		return 92, true // For loop not initialized.
	case errors.Is(err, ErrPathNotFound):
		return 76, true // Path not found.
	case errors.Is(err, fs.ErrNotExist):
		return 53, true // File not found.
	case errors.Is(err, fs.ErrExist):
		return 58, true // File already exists.
	case errors.Is(err, fs.ErrPermission):
		return 70, true // Permission denied.
	case errors.Is(err, ErrBadFileNumber):
		return 52, true // Bad file name or number.
	case errors.Is(err, ErrFileAlreadyOpen):
		return 55, true // File already open.
	case errors.Is(err, ErrInputPastEnd), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return 62, true // Input past end of file.
	case errors.Is(err, ErrBadFileMode):
		return 54, true // Bad file mode.
	case errors.Is(err, ErrBadRecordLength):
		return 59, true // Bad record length.
	case errors.Is(err, ErrDifferentDrive):
		return 74, true // Can't rename with different drive.
	case errors.Is(err, ErrPathFileAccess):
		return 75, true // Path/File access error.
	case errors.Is(err, ErrDiskFull), errors.Is(err, io.ErrShortWrite):
		return 61, true // Disk full.
	}
	return 0, false
}
