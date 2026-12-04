package interpreter

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func bindOptionalProcedureArgument(caller *EvaluationContext, parameter *ast.Parameter) (procedureArgument, error) {
	if caller == nil || parameter == nil || !parameter.Optional {
		return procedureArgument{}, ErrUnsupportedArgument
	}
	if parameter.Default == nil {
		if !isVariantParameter(parameter) {
			return procedureArgument{}, fmt.Errorf("%w: Optional parameter %s without a default must be Variant", ErrUnsupportedArgument, parameter.Name)
		}
		return procedureArgument{value: runtime.Missing(), missing: true}, nil
	}
	value, err := caller.Evaluate(parameter.Default)
	if err != nil {
		return procedureArgument{}, fmt.Errorf("default for %s: %w", parameter.Name, err)
	}
	// Omitted Optional parameters have no caller storage, even when declared
	// ByRef. Their evaluated default is local to the callee.
	return procedureArgument{value: value, forcedByVal: parameter.Passing == ast.ByRef}, nil
}
