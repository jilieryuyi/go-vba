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
	if paramArrayIndex < -1 || paramArrayIndex >= len(parameters) {
		return fmt.Errorf("%w: invalid ParamArray position in call to %s", ErrUnsupportedArgument, procedureName)
	}
	declaredParamArray := -1
	for i, parameter := range parameters {
		if parameter == nil {
			return fmt.Errorf("%w: nil parameter at position %d", ErrUnsupportedArgument, i+1)
		}
		if parameter.ParamArray {
			if declaredParamArray >= 0 {
				return fmt.Errorf("%w: multiple ParamArray declarations in %s", ErrUnsupportedArgument, procedureName)
			}
			declaredParamArray = i
		}
	}
	if declaredParamArray != paramArrayIndex {
		return fmt.Errorf("%w: ParamArray index %d does not match declaration index %d in %s", ErrUnsupportedArgument, paramArrayIndex, declaredParamArray, procedureName)
	}
	if paramArrayIndex >= 0 && paramArrayIndex != len(parameters)-1 {
		return fmt.Errorf("%w: ParamArray must be the final parameter in %s", ErrUnsupportedArgument, procedureName)
	}

	assigned := make([]bool, len(parameters))
	for _, position := range positions {
		if position == -1 || position == omittedParamArrayArgumentPosition {
			if paramArrayIndex < 0 {
				return fmt.Errorf("%w: variadic slot without ParamArray in call to %s", ErrUnsupportedArgument, procedureName)
			}
			continue
		}
		if position < 0 || position >= len(parameters) || parameters[position].ParamArray {
			return fmt.Errorf("%w: invalid parameter position %d in call to %s", ErrUnsupportedArgument, position+1, procedureName)
		}
		if assigned[position] {
			return fmt.Errorf("%w: %w: parameter %s supplied more than once", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, parameters[position].Name)
		}
		assigned[position] = true
	}
	if paramArrayIndex >= 0 {
		assigned[paramArrayIndex] = true
	}
	for i, parameter := range parameters {
		if !assigned[i] && !parameter.Optional && !parameter.ParamArray {
			return fmt.Errorf("%w: %w: omitted required parameter %s", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
		}
	}
	return nil
}
