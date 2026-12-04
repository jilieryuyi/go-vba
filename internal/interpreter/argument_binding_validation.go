package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// validateProcedureArgumentShape performs the structural part of argument
// binding without evaluating any argument expression. This keeps calls
// transactional with respect to binding errors: an unknown/duplicate name,
// an illegal omitted argument, or a positional argument after a named one
// must not execute earlier argument expressions as a side effect.
func validateProcedureArgumentShape(
	procedure *ast.ProcedureDeclaration,
	callArguments []*ast.Argument,
	paramArrayIndex int,
) error {
	if procedure == nil {
		return ErrUnknownProcedure
	}
	parameters := procedure.Parameters
	assigned := make([]bool, len(parameters))
	nextPosition := 0
	seenNamed := false

	for i, argument := range callArguments {
		if argument == nil || argument.Value == nil {
			return fmt.Errorf("%w: missing argument at position %d", ErrUnsupportedArgument, i+1)
		}

		position := -1
		if argument.Name != "" {
			seenNamed = true
			for j, parameter := range parameters {
				if parameter != nil && strings.EqualFold(parameter.Name, argument.Name) {
					position = j
					break
				}
			}
			if position < 0 {
				return fmt.Errorf("%w: %w: %s has no parameter named %q", ErrUnsupportedArgument, runtime.ErrNamedArgumentNotFound, procedure.Name, argument.Name)
			}
			if position == paramArrayIndex {
				return fmt.Errorf("%w: ParamArray %s cannot be supplied by name", ErrUnsupportedArgument, parameters[position].Name)
			}
		} else {
			if seenNamed {
				return fmt.Errorf("%w: %w: positional argument follows named argument", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments)
			}
			for nextPosition < len(parameters) && assigned[nextPosition] {
				nextPosition++
			}
			if paramArrayIndex >= 0 && nextPosition >= paramArrayIndex {
				if _, omitted := argument.Value.(*ast.MissingExpression); omitted {
					return fmt.Errorf("%w: omitted placeholders are not valid ParamArray elements", ErrUnsupportedArgument)
				}
				continue
			}
			position = nextPosition
			nextPosition++
			if position >= len(parameters) {
				return fmt.Errorf("%w: %w: too many arguments", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments)
			}
		}

		if assigned[position] {
			return fmt.Errorf("%w: %w: parameter %s supplied more than once", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, parameters[position].Name)
		}
		parameter := parameters[position]
		if parameter == nil || parameter.ParamArray {
			return fmt.Errorf("%w: parameter %d of %s", ErrUnsupportedArgument, position+1, procedure.Name)
		}
		if _, omitted := argument.Value.(*ast.MissingExpression); omitted {
			if !parameter.Optional || !isVariantParameter(parameter) {
				return fmt.Errorf("%w: %w: omitted argument %s must be an Optional Variant", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
			}
		}
		if parameter.Passing == ast.ByVal && len(parameter.Dimensions) > 0 {
			return fmt.Errorf("%w: VBA array parameter %s cannot be passed ByVal; use a Variant parameter for value isolation", ErrUnsupportedArgument, parameter.Name)
		}
		assigned[position] = true
	}

	for i, parameter := range parameters {
		if parameter == nil {
			return fmt.Errorf("%w: nil parameter at position %d", ErrUnsupportedArgument, i+1)
		}
		if i == paramArrayIndex || parameter.Optional || assigned[i] {
			continue
		}
		return fmt.Errorf("%w: %w: omitted required parameter %s", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
	}
	return nil
}


// validateHostCallArgumentShape validates syntax-level Automation argument
// constraints before evaluating any argument expression. This prevents an
// invalid call from triggering side effects in earlier argument expressions.
func validateHostCallArgumentShape(arguments []*ast.Argument) error {
	seenNamed := false
	seenNames := make(map[string]struct{}, len(arguments))
	for index, argument := range arguments {
		if argument == nil || argument.Value == nil {
			return fmt.Errorf("%w: invalid host member argument %d", ErrUnsupportedArgument, index+1)
		}
		if strings.TrimSpace(argument.Name) == "" {
			if seenNamed {
				return fmt.Errorf("%w: positional argument follows named argument", ErrUnsupportedArgument)
			}
			continue
		}
		seenNamed = true
		key := strings.ToLower(strings.TrimSpace(argument.Name))
		if _, exists := seenNames[key]; exists {
			return fmt.Errorf("%w: duplicate named host argument %q", ErrUnsupportedArgument, argument.Name)
		}
		seenNames[key] = struct{}{}
	}
	return nil
}
