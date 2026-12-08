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
	_, err := planProcedureArgumentPositions(procedure.Parameters, callArguments, paramArrayIndex, procedure.Name)
	return err
}

// validateHostCallArgumentShape validates syntax-level Automation argument
// constraints before evaluating any argument expression. This prevents an
// invalid call from triggering side effects in earlier argument expressions.
func validateHostCallArgumentShape(arguments []*ast.Argument) error {
	inputs := make([]argumentPositionInput, len(arguments))
	for i, argument := range arguments {
		if argument == nil || argument.Value == nil {
			return fmt.Errorf("%w: invalid host member argument %d", ErrUnsupportedArgument, i+1)
		}
		_, missing := argument.Value.(*ast.MissingExpression)
		inputs[i] = argumentPositionInput{
			Name: strings.TrimSpace(argument.Name), Missing: missing, HasValue: true,
		}
	}
	return validateArgumentOrdering(inputs)
}
