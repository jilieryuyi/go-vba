package interpreter

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// validatePlannedRequiredParameters rejects calls whose syntactic argument
// mapping leaves a required parameter unassigned. It must run before evaluating
// any supplied argument so invalid calls cannot trigger expression side effects.
func validatePlannedRequiredParameters(parameters []*ast.Parameter, positions []int, paramArrayIndex int, procedureName string) error {
	assigned := make([]bool, len(parameters))
	for _, position := range positions {
		if position < 0 {
			continue // a ParamArray element
		}
		if position >= len(parameters) || parameters[position] == nil {
			return fmt.Errorf("%w: invalid parameter position in call to %s", ErrUnsupportedArgument, procedureName)
		}
		assigned[position] = true
	}
	if paramArrayIndex >= 0 {
		if paramArrayIndex >= len(parameters) {
			return fmt.Errorf("%w: invalid ParamArray position in call to %s", ErrUnsupportedArgument, procedureName)
		}
		assigned[paramArrayIndex] = true
	}
	for i, parameter := range parameters {
		if parameter == nil {
			return fmt.Errorf("%w: nil parameter at position %d", ErrUnsupportedArgument, i+1)
		}
		if !assigned[i] && !parameter.Optional && !parameter.ParamArray {
			return fmt.Errorf("%w: %w: omitted required parameter %s", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
		}
	}
	return nil
}
