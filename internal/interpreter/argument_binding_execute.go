package interpreter

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// bindPlannedProcedureArguments executes a previously validated binding plan.
// Explicit expressions are evaluated in source order; their resulting values
// are stored by parameter position. Missing Optional slots are then initialized
// in the callee's declaration scope, and ParamArray elements are packed once.
func bindPlannedProcedureArguments(
	caller *EvaluationContext,
	parameters []*ast.Parameter,
	supplied []*ast.Argument,
	positions []int,
	paramArrayIndex int,
	procedureName string,
	procedureOwner *moduleRuntime,
	moduleTarget *moduleRuntime,
	referencedProjectTarget *EvaluationContext,
	optionalBinder func(*ast.Parameter) (procedureArgument, error),
) ([]procedureArgument, error) {
	if caller == nil || len(supplied) != len(positions) {
		return nil, fmt.Errorf("%w: invalid argument binding plan for %s", ErrUnsupportedArgument, procedureName)
	}
	// Revalidate the declaration contract at the execution boundary. Registration
	// normally validates it, but plans can outlive declarations and internal
	// callers must not bypass the same rules used by Host Automation.
	_, declaredParamArrayIndex, signatureErr := validateProcedureParameters(parameters, true)
	if signatureErr != nil {
		return nil, signatureErr
	}
	if declaredParamArrayIndex != paramArrayIndex {
		return nil, fmt.Errorf("%w: ParamArray index %d does not match declaration index %d in %s", ErrUnsupportedArgument, paramArrayIndex, declaredParamArrayIndex, procedureName)
	}
	// The position slice is an internal execution contract, not trusted input.
	// Recompute it from the declarations and syntax before evaluating anything
	// so stale, forged, or mismatched plans cannot redirect argument values.
	expectedPositions, err := planProcedureArgumentPositions(parameters, supplied, paramArrayIndex, procedureName)
	if err != nil {
		return nil, err
	}
	for i, expected := range expectedPositions {
		if positions[i] != expected {
			return nil, fmt.Errorf("%w: stale argument binding plan for %s at argument %d: got parameter %d, want %d", ErrUnsupportedArgument, procedureName, i+1, positions[i], expected)
		}
	}
	arguments := make([]procedureArgument, len(parameters))
	assigned := make([]bool, len(parameters))
	paramArrayValues := make([]runtime.Variant, 0)
	for inputIndex, argument := range supplied {
		if argument == nil || argument.Value == nil {
			return nil, fmt.Errorf("%w: missing argument at position %d", ErrUnsupportedArgument, inputIndex+1)
		}
		position := positions[inputIndex]
		if position == omittedParamArrayArgumentPosition {
			if paramArrayIndex < 0 {
				return nil, fmt.Errorf("%w: omitted ParamArray element without ParamArray in call to %s", ErrUnsupportedArgument, procedureName)
			}
			continue
		}
		if position < -1 {
			return nil, fmt.Errorf("%w: invalid negative parameter position %d for %s", ErrUnsupportedArgument, position, procedureName)
		}
		if position == -1 {
			if paramArrayIndex < 0 {
				return nil, fmt.Errorf("%w: unexpected variadic argument in call to %s", ErrUnsupportedArgument, procedureName)
			}
			value, err := caller.Evaluate(argument.Value)
			if err != nil {
				return nil, err
			}
			paramArrayValues = append(paramArrayValues, value)
			continue
		}
		if position >= len(parameters) || parameters[position] == nil || parameters[position].ParamArray {
			return nil, fmt.Errorf("%w: invalid parameter position %d for %s", ErrUnsupportedArgument, position+1, procedureName)
		}
		if assigned[position] {
			return nil, fmt.Errorf("%w: %w: parameter %s supplied more than once", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, parameters[position].Name)
		}
		parameter := parameters[position]
		if _, omitted := argument.Value.(*ast.MissingExpression); omitted {
			// A syntactic omission occupies the slot but is not a supplied value.
			// The optional-binding phase below evaluates its declared default,
			// or produces Missing for an Optional Variant without a default.
			continue
		}
		bound, err := bindProcedureArgumentValue(caller, parameter, argument.Value, position+1)
		if err != nil {
			return nil, err
		}
		arguments[position] = bound
		assigned[position] = true
	}
	if paramArrayIndex >= 0 {
		if paramArrayIndex >= len(parameters) || parameters[paramArrayIndex] == nil || !parameters[paramArrayIndex].ParamArray {
			return nil, fmt.Errorf("%w: invalid ParamArray declaration in %s", ErrUnsupportedArgument, procedureName)
		}
		arguments[paramArrayIndex].value = runtime.ParamArray(paramArrayValues)
		assigned[paramArrayIndex] = true
	}
	defaultEvaluator := caller
	defaultModule := procedureOwner
	if moduleTarget != nil {
		defaultModule = moduleTarget
		if referencedProjectTarget != nil {
			defaultEvaluator = referencedProjectTarget
		}
	}
	for i, parameter := range parameters {
		if assigned[i] {
			continue
		}
		if parameter == nil {
			return nil, fmt.Errorf("%w: nil parameter at position %d", ErrUnsupportedArgument, i+1)
		}
		if !parameter.Optional && !parameter.ParamArray {
			return nil, fmt.Errorf("%w: %w: omitted required parameter %s", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
		}
		if parameter.ParamArray {
			return nil, fmt.Errorf("%w: ParamArray parameter %s has no binding slot", ErrUnsupportedArgument, parameter.Name)
		}
		var bound procedureArgument
		var err error
		if optionalBinder != nil {
			bound, err = optionalBinder(parameter)
		} else {
			bound, err = bindOptionalProcedureArgumentInModule(defaultEvaluator, defaultModule, parameter)
		}
		if err != nil {
			return nil, err
		}
		arguments[i] = bound
	}
	return arguments, nil
}
