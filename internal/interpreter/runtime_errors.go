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

	// Explicit RuntimeError and HostError metadata is authoritative. In
	// particular, do not replace a host's error number merely because its
	// wrapped cause happens to match an interpreter sentinel.
	var existing *runtime.RuntimeError
	if errors.As(err, &existing) {
		return runtime.MapError(err)
	}
	var host *runtime.HostError
	if errors.As(err, &host) && host.Number != 0 {
		return runtime.MapError(err)
	}

	number := 0
	switch {
	case errors.Is(err, ErrProcedureDepth):
		number = 28 // Out of stack space.
	case errors.Is(err, ErrUnknownProcedure):
		number = 35 // Sub or Function not defined.
	case errors.Is(err, ErrPathNotFound):
		number = 76 // Path not found.
	case errors.Is(err, fs.ErrNotExist):
		number = 53 // File not found.
	case errors.Is(err, fs.ErrExist):
		number = 58 // File already exists.
	case errors.Is(err, fs.ErrPermission):
		number = 70 // Permission denied.
	case errors.Is(err, ErrBadFileNumber):
		number = 52 // Bad file name or number.
	case errors.Is(err, ErrFileAlreadyOpen):
		number = 55 // File already open.
	case errors.Is(err, ErrInputPastEnd), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		number = 62 // Input past end of file.
	case errors.Is(err, ErrBadFileMode):
		number = 54 // Bad file mode.
	case errors.Is(err, ErrDifferentDrive):
		number = 74 // Can't rename with different drive.
	case errors.Is(err, ErrPathFileAccess):
		number = 75 // Path/File access error.
	case errors.Is(err, ErrDiskFull), errors.Is(err, io.ErrShortWrite):
		number = 61 // Disk full.
	}
	if number == 0 {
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
