package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// planProcedureArgumentPositions resolves the structural mapping before any
// argument expression is evaluated. A position of -1 denotes a variadic
// ParamArray element; all other positions index the declared parameter list.
func planProcedureArgumentPositions(parameters []*ast.Parameter, supplied []*ast.Argument, paramArrayIndex int, procedureName string) ([]int, error) {
	if paramArrayIndex < -1 || paramArrayIndex >= len(parameters) {
		return nil, fmt.Errorf("%w: invalid ParamArray position for %s", ErrUnsupportedArgument, procedureName)
	}
	positions := make([]int, len(supplied))
	assigned := make([]bool, len(parameters))
	nextPosition := 0
	seenNamed := false
	for i, argument := range supplied {
		if argument == nil || argument.Value == nil {
			return nil, fmt.Errorf("%w: missing argument at position %d", ErrUnsupportedArgument, i+1)
		}
		position := -1
		if strings.TrimSpace(argument.Name) != "" {
			seenNamed = true
			position = findNamedParameterIndex(parameters, strings.TrimSpace(argument.Name), len(parameters))
			if position < 0 {
				return nil, fmt.Errorf("%w: %w: %s has no parameter named %q", ErrUnsupportedArgument, runtime.ErrNamedArgumentNotFound, procedureName, argument.Name)
			}
		} else {
			if seenNamed {
				return nil, fmt.Errorf("%w: %w: positional argument follows named argument", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments)
			}
			nextPosition = nextUnassignedParameterIndex(assigned, nextPosition, len(parameters))
			if paramArrayIndex >= 0 && nextPosition >= paramArrayIndex {
				if _, omitted := argument.Value.(*ast.MissingExpression); omitted {
					return nil, fmt.Errorf("%w: omitted placeholders are not valid ParamArray elements", ErrUnsupportedArgument)
				}
				positions[i] = -1
				continue
			}
			position = nextPosition
			nextPosition++
			if position >= len(parameters) {
				return nil, fmt.Errorf("%w: %w: too many arguments", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments)
			}
		}
		if position < 0 || position >= len(parameters) || parameters[position] == nil || parameters[position].ParamArray {
			return nil, fmt.Errorf("%w: parameter %d of %s", ErrUnsupportedArgument, position+1, procedureName)
		}
		parameter := parameters[position]
		if assigned[position] {
			return nil, fmt.Errorf("%w: %w: parameter %s supplied more than once", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, parameter.Name)
		}
		if _, omitted := argument.Value.(*ast.MissingExpression); omitted && (!parameter.Optional || !isVariantParameter(parameter)) {
			return nil, fmt.Errorf("%w: %w: omitted argument %s must be an Optional Variant", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
		}
		if parameter.Passing == ast.ByVal && len(parameter.Dimensions) > 0 {
			return nil, fmt.Errorf("%w: VBA array parameter %s cannot be passed ByVal; use a Variant parameter for value isolation", ErrUnsupportedArgument, parameter.Name)
		}
		assigned[position] = true
		positions[i] = position
	}
	if err := validatePlannedRequiredParameters(parameters, positions, paramArrayIndex, procedureName); err != nil {
		return nil, err
	}
	return positions, nil
}

type hostArgumentBindingInput struct {
	Name         string
	Missing      bool
	HasReference bool
}

// planHostProcedureArgumentPositions shares the same named/positional slot
// rules and required-parameter preflight as source-level procedure calls.
func planHostProcedureArgumentPositions(parameters []*ast.Parameter, supplied []hostArgumentBindingInput, paramArrayIndex int, procedureName string) ([]int, error) {
	if paramArrayIndex < -1 || paramArrayIndex >= len(parameters) {
		return nil, fmt.Errorf("%w: invalid ParamArray position for %s", ErrUnsupportedArgument, procedureName)
	}
	positions := make([]int, len(supplied))
	assigned := make([]bool, len(parameters))
	nextPosition := 0
	seenNamed := false
	for i, input := range supplied {
		position := -1
		if strings.TrimSpace(input.Name) != "" {
			seenNamed = true
			position = findNamedParameterIndex(parameters, strings.TrimSpace(input.Name), len(parameters))
			if position < 0 {
				return nil, fmt.Errorf("%w: %w: %s has no parameter named %q", ErrUnsupportedArgument, runtime.ErrNamedArgumentNotFound, procedureName, input.Name)
			}
			if parameters[position].ParamArray {
				return nil, fmt.Errorf("%w: ParamArray %s cannot be supplied by name", ErrUnsupportedArgument, parameters[position].Name)
			}
		} else {
			if seenNamed {
				return nil, fmt.Errorf("%w: %w: positional argument follows named argument", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments)
			}
			nextPosition = nextUnassignedParameterIndex(assigned, nextPosition, len(parameters))
			if paramArrayIndex >= 0 && nextPosition >= paramArrayIndex {
				if input.Missing {
					return nil, fmt.Errorf("%w: omitted placeholders are not valid ParamArray elements", ErrUnsupportedArgument)
				}
				positions[i] = -1
				continue
			}
			position = nextPosition
			nextPosition++
			if position >= len(parameters) {
				return nil, fmt.Errorf("%w: %w: too many arguments", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments)
			}
		}
		if position < 0 || position >= len(parameters) || parameters[position] == nil || parameters[position].ParamArray {
			return nil, fmt.Errorf("%w: invalid parameter position %d for %s", ErrUnsupportedArgument, position+1, procedureName)
		}
		parameter := parameters[position]
		if assigned[position] {
			return nil, fmt.Errorf("%w: %w: parameter %s supplied more than once", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, parameter.Name)
		}
		if input.Missing && (!parameter.Optional || !isVariantParameter(parameter) || input.HasReference) {
			return nil, fmt.Errorf("%w: %w: parameter %s cannot be omitted", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
		}
		if parameter.Passing == ast.ByVal && len(parameter.Dimensions) > 0 {
			return nil, fmt.Errorf("%w: VBA array parameter %s cannot be passed ByVal; use a Variant parameter for value isolation", ErrUnsupportedArgument, parameter.Name)
		}
		assigned[position] = true
		positions[i] = position
	}
	if err := validatePlannedRequiredParameters(parameters, positions, paramArrayIndex, procedureName); err != nil {
		return nil, err
	}
	return positions, nil
}
