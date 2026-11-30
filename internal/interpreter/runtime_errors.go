package interpreter

import (
	"errors"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// MapExecutionError converts an interpreter execution error into the stable
// VBA RuntimeError representation used by Err handling and Host Adapters.
func MapExecutionError(err error) *runtime.RuntimeError {
	if err == nil {
		return nil
	}

	number := 0
	switch {
	case errors.Is(err, ErrProcedureDepth):
		number = 28 // Out of stack space.
	case errors.Is(err, ErrUnknownProcedure):
		number = 35 // Sub or Function not defined.
	}
	if number == 0 {
		return runtime.MapError(err)
	}
	return runtime.MapError(runtime.NewHostError(number, "", "GoVBA", "", 0, err))
}
