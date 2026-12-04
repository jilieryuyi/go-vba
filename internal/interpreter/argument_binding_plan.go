package interpreter

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// planProcedureArgumentPositions resolves the structural mapping before any
// argument expression is evaluated. A position of -1 denotes a variadic
// ParamArray element; all other positions index the declared parameter list.
func planProcedureArgumentPositions(parameters []*ast.Parameter, supplied []*ast.Argument, paramArrayIndex int, procedureName string) ([]int, error) {
	positions := make([]int, len(supplied))
	assigned := make([]bool, len(parameters))
	nextPosition := 0
	seenNamed := false
	for i, argument := range supplied {
		if argument == nil || argument.Value == nil {
			return nil, fmt.Errorf("%w: missing argument at position %d", ErrUnsupportedArgument, i+1)
		}
		position := -1
		if argument.Name != "" {
			seenNamed = true
			position = findNamedParameterIndex(parameters, argument.Name, len(parameters))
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
		if assigned[position] {
			return nil, fmt.Errorf("%w: %w: parameter %s supplied more than once", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, parameters[position].Name)
		}
		assigned[position] = true
		positions[i] = position
	}
	return positions, nil
}
