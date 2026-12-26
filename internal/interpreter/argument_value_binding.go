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
		cell, value, err := caller.resolveLValueAndValue(expression)
		if err != nil {
			return procedureArgument{}, fmt.Errorf("%w: ByRef argument %d: %w", ErrUnsupportedArgument, position, err)
		}
		// A fixed-length String storage location has a padded, declared-width
		// representation that cannot be exposed as a writable Variant alias.
		// Keep the check on the resolved cell so it covers both ordinary array
		// elements and UDT fields (including their proxy storage metadata).
		if isVariantParameter(parameter) && cell != nil &&
			(cell.fixedStringLength > 0 || cell.arrayElementFixedStringLength > 0) {
			return procedureArgument{}, fmt.Errorf("%w: ByRef Variant argument %d cannot alias fixed-length String storage", ErrUnsupportedArgument, position)
		}
		if cell.constant {
			return procedureArgument{}, fmt.Errorf("%w: ByRef argument %d is constant", ErrUnsupportedArgument, position)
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


// bindPropertySetValueArgument binds the already evaluated RHS snapshot of a
// source-level Property Set. Unlike the ordinary ByRef binder, it must not
// read a getter-backed property a second time merely to obtain the argument's
// initial value: the assignment evaluator already owns that snapshot.
// Writable non-property storage still aliases the original caller cell.
func bindPropertySetValueArgument(caller *EvaluationContext, parameter *ast.Parameter, expression ast.Expression, value runtime.Variant, position int) (procedureArgument, error) {
	if caller == nil || parameter == nil || expression == nil {
		return procedureArgument{}, fmt.Errorf("%w: invalid argument binding at position %d", ErrUnsupportedArgument, position)
	}
	if parameter.Passing != ast.ByRef {
		return bindProcedureArgumentValue(caller, parameter, expression, position)
	}
	if _, forced := expression.(*ast.ParenthesizedExpression); forced {
		return procedureArgument{value: value.Clone(), forcedByVal: true}, nil
	}
	cell, err := caller.resolveLValue(expression)
	if err != nil {
		return procedureArgument{}, fmt.Errorf("%w: ByRef argument %d: %w", ErrUnsupportedArgument, position, err)
	}
	if cell == nil {
		return procedureArgument{}, fmt.Errorf("%w: ByRef argument %d has no storage cell", ErrUnsupportedArgument, position)
	}
	if isVariantParameter(parameter) && (cell.fixedStringLength > 0 || cell.arrayElementFixedStringLength > 0) {
		return procedureArgument{}, fmt.Errorf("%w: ByRef Variant argument %d cannot alias fixed-length String storage", ErrUnsupportedArgument, position)
	}
	if cell.constant {
		return procedureArgument{}, fmt.Errorf("%w: ByRef argument %d is constant", ErrUnsupportedArgument, position)
	}
	if cell.propertyGetLocation {
		return procedureArgument{value: value.Clone(), forcedByVal: true}, nil
	}
	return procedureArgument{value: value.Clone(), cell: cell}, nil
}
