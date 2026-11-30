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

	definition, _ := runtime.ErrorDefinitionFor(number)
	source := "GoVBA"
	var existing *runtime.RuntimeError
	if errors.As(err, &existing) && existing.Source != "" {
		source = existing.Source
	}
	return runtime.MapError(runtime.NewHostError(number, definition.Description, source, "", 0, err))
}
