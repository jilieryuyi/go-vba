package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// argumentPositionInput is the normalized, side-effect-free shape consumed by
// the shared source/Host argument slot planner.
type argumentPositionInput struct {
	Name         string
	Missing      bool
	HasReference bool
	HasValue     bool
}

// planProcedureArgumentPositions resolves the structural mapping before any
// argument expression is evaluated. A position of -1 denotes a variadic
// ParamArray element; all other positions index the declared parameter list.
func planProcedureArgumentPositions(parameters []*ast.Parameter, supplied []*ast.Argument, paramArrayIndex int, procedureName string) ([]int, error) {
	inputs := make([]argumentPositionInput, len(supplied))
	for i, argument := range supplied {
		if argument == nil || argument.Value == nil {
			return nil, fmt.Errorf("%w: missing argument at position %d", ErrUnsupportedArgument, i+1)
		}
		_, missing := argument.Value.(*ast.MissingExpression)
		inputs[i] = argumentPositionInput{
			Name: strings.TrimSpace(argument.Name), Missing: missing, HasValue: true,
		}
	}
	return planArgumentPositions(parameters, inputs, paramArrayIndex, procedureName)
}

type hostArgumentBindingInput struct {
	Name         string
	Missing      bool
	HasReference bool
}

// planHostProcedureArgumentPositions uses the same slot allocator as source
// calls. Host references add one extra constraint for Missing placeholders.
func planHostProcedureArgumentPositions(parameters []*ast.Parameter, supplied []hostArgumentBindingInput, paramArrayIndex int, procedureName string) ([]int, error) {
	inputs := make([]argumentPositionInput, len(supplied))
	for i, input := range supplied {
		inputs[i] = argumentPositionInput{
			Name: strings.TrimSpace(input.Name), Missing: input.Missing,
			HasReference: input.HasReference, HasValue: true,
		}
	}
	return planArgumentPositions(parameters, inputs, paramArrayIndex, procedureName)
}

// planArgumentPositions owns all positional/named slot assignment rules.
// Keeping source and Automation callers on this path prevents subtle drift in
// duplicate detection, ParamArray handling, and required-parameter preflight.
func planArgumentPositions(parameters []*ast.Parameter, supplied []argumentPositionInput, paramArrayIndex int, procedureName string) ([]int, error) {
	if paramArrayIndex < -1 || paramArrayIndex >= len(parameters) {
		return nil, fmt.Errorf("%w: invalid ParamArray position for %s", ErrUnsupportedArgument, procedureName)
	}
	// Validate the declaration slice before name lookup or slot allocation.
	// A malformed AST must produce a binding error, never a nil dereference
	// inside findNamedParameterIndex or later parameter validation.
	for i, parameter := range parameters {
		if parameter == nil {
			return nil, fmt.Errorf("%w: nil parameter at position %d in %s", ErrUnsupportedArgument, i+1, procedureName)
		}
	}
	positions := make([]int, len(supplied))
	assigned := make([]bool, len(parameters))
	nextPosition := 0
	seenNamed := false
	for i, input := range supplied {
		if !input.HasValue {
			return nil, fmt.Errorf("%w: missing argument at position %d", ErrUnsupportedArgument, i+1)
		}
		position := -1
		if input.Name != "" {
			seenNamed = true
			position = findNamedParameterIndex(parameters, input.Name, len(parameters))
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
