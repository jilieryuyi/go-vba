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


// bindOptionalProcedureArgumentInModule evaluates a declaration default in
// the environment that owns the procedure, never in the caller's module or
// local scope. The caller's execution state is restored before returning.
func bindOptionalProcedureArgumentInModule(caller *EvaluationContext, owner *moduleRuntime, parameter *ast.Parameter) (procedureArgument, error) {
	if caller == nil || owner == nil {
		return bindOptionalProcedureArgument(caller, parameter)
	}
	previousVariables, previousOptions, previousModule := caller.Variables, caller.Options, caller.currentModule
	caller.Variables = owner.variables
	caller.Options = owner.options
	caller.currentModule = owner
	defer func() {
		caller.Variables = previousVariables
		caller.Options = previousOptions
		caller.currentModule = previousModule
	}()
	return bindOptionalProcedureArgument(caller, parameter)
}
