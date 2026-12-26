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

// omittedParamArrayArgumentPosition marks a positional omission that skips a
// ParamArray element. It is distinct from -1, which denotes a supplied element.
const omittedParamArrayArgumentPosition = -2

// planProcedureArgumentPositions resolves the structural mapping before any
// argument expression is evaluated. A position of -1 denotes a supplied
// ParamArray element; -2 denotes an omitted ParamArray element; all other
// positions index the declared parameter list.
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
	declaredParamArray := -1
	for i, parameter := range parameters {
		if parameter == nil {
			return nil, fmt.Errorf("%w: nil parameter at position %d in %s", ErrUnsupportedArgument, i+1, procedureName)
		}
		if parameter.ParamArray {
			if declaredParamArray >= 0 {
				return nil, fmt.Errorf("%w: multiple ParamArray declarations in %s", ErrUnsupportedArgument, procedureName)
			}
			declaredParamArray = i
		}
	}
	if declaredParamArray != paramArrayIndex {
		return nil, fmt.Errorf("%w: ParamArray index %d does not match declaration index %d in %s", ErrUnsupportedArgument, paramArrayIndex, declaredParamArray, procedureName)
	}
	if paramArrayIndex >= 0 && paramArrayIndex != len(parameters)-1 {
		return nil, fmt.Errorf("%w: ParamArray must be the final parameter in %s", ErrUnsupportedArgument, procedureName)
	}
	// Ordering errors are independent of ParamArray's named-argument
	// restriction and must retain the same precedence for source and Host calls.
	// In particular, a positional argument after a named one is always a
	// wrong-number-of-arguments error, even for a ParamArray declaration.
	if err := validateArgumentOrdering(supplied); err != nil {
		return nil, err
	}
	// VBA procedure calls with a ParamArray cannot use named arguments at
	// all, including names that target otherwise ordinary fixed parameters.
	// Reject the complete call shape here, before any argument is evaluated.
	if paramArrayIndex >= 0 {
		for _, input := range supplied {
			if strings.TrimSpace(input.Name) != "" {
				return nil, fmt.Errorf("%w: named arguments are not supported for procedures with ParamArray", ErrUnsupportedArgument)
			}
		}
	}
	positions := make([]int, len(supplied))
	assigned := make([]bool, len(parameters))
	nextPosition := 0
	for i, input := range supplied {
		position := -1
		if input.Name != "" {
			position = findNamedParameterIndex(parameters, input.Name, len(parameters))
			if position < 0 {
				return nil, fmt.Errorf("%w: %w: %s has no parameter named %q", ErrUnsupportedArgument, runtime.ErrNamedArgumentNotFound, procedureName, input.Name)
			}
			if parameters[position].ParamArray {
				return nil, fmt.Errorf("%w: ParamArray %s cannot be supplied by name", ErrUnsupportedArgument, parameters[position].Name)
			}
		} else {
			nextPosition = nextUnassignedParameterIndex(assigned, nextPosition, len(parameters))
			if paramArrayIndex >= 0 && nextPosition >= paramArrayIndex {
				if input.Missing {
					positions[i] = omittedParamArrayArgumentPosition
					continue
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
		if input.Missing && (!parameter.Optional || (parameter.Default == nil && !isVariantParameter(parameter)) || input.HasReference) {
			return nil, fmt.Errorf("%w: %w: parameter %s cannot be omitted", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
		}
		assigned[position] = true
		positions[i] = position
	}
	// A Missing placeholder inside the positional ParamArray tail represents
	// an omitted element only when a later supplied element makes the hole
	// meaningful. A trailing Missing value is not a ParamArray element.
	for i, position := range positions {
		if position != omittedParamArrayArgumentPosition {
			continue
		}
		hasLaterElement := false
		for _, later := range positions[i+1:] {
			if later == -1 {
				hasLaterElement = true
				break
			}
		}
		if !hasLaterElement {
			return nil, fmt.Errorf("%w: omitted ParamArray element at trailing argument position %d", ErrUnsupportedArgument, i+1)
		}
	}
	if err := validatePlannedRequiredParameters(parameters, positions, paramArrayIndex, procedureName); err != nil {
		return nil, err
	}
	// Named fixed parameters are valid even when the procedure also declares
	// ParamArray. The slot-mapping branch above rejects only a named argument
	// that targets the ParamArray parameter itself.
	return positions, nil
}
