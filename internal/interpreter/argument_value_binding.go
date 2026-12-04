package interpreter

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// bindProcedureArgumentValue applies the shared VBA ByRef/ByVal rules to an
// explicitly supplied argument. Parenthesized ByRef expressions are evaluated
// into a temporary value and deliberately do not retain caller storage.
func bindProcedureArgumentValue(caller *EvaluationContext, parameter *ast.Parameter, expression ast.Expression, position int) (procedureArgument, error) {
	if caller == nil || parameter == nil || expression == nil {
		return procedureArgument{}, fmt.Errorf("%w: invalid argument binding at position %d", ErrUnsupportedArgument, position)
	}
	if _, missing := expression.(*ast.MissingExpression); missing {
		if !parameter.Optional || !isVariantParameter(parameter) {
			return procedureArgument{}, fmt.Errorf("%w: %w: omitted argument %s must be an Optional Variant", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
		}
		return procedureArgument{value: runtime.Missing(), missing: true}, nil
	}
	if parameter.Passing == ast.ByRef {
		if _, forced := expression.(*ast.ParenthesizedExpression); forced {
			value, err := caller.Evaluate(expression)
			if err != nil {
				return procedureArgument{}, err
			}
			return procedureArgument{value: value, forcedByVal: true}, nil
		}
		cell, err := caller.resolveLValue(expression)
		if err != nil {
			return procedureArgument{}, fmt.Errorf("%w: ByRef argument %d: %v", ErrUnsupportedArgument, position, err)
		}
		if cell.constant {
			return procedureArgument{}, fmt.Errorf("%w: ByRef argument %d is constant", ErrUnsupportedArgument, position)
		}
		value, err := cell.currentValue()
		if err != nil {
			return procedureArgument{}, err
		}
		return procedureArgument{value: value, cell: cell}, nil
	}
	if parameter.Passing == ast.ByVal {
		value, err := caller.Evaluate(expression)
		if err != nil {
			return procedureArgument{}, err
		}
		return procedureArgument{value: value}, nil
	}
	return procedureArgument{}, fmt.Errorf("%w: invalid parameter passing mode for %s", ErrUnsupportedArgument, parameter.Name)
}
