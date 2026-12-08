package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

// validateProcedureParameters validates declaration-level argument rules that
// are shared by ordinary procedures and Property Let/Set index parameters.
// The final setter value parameter is deliberately excluded by the caller.
func validateProcedureParameters(parameters []*ast.Parameter, allowParamArray bool) (required, paramArrayIndex int, err error) {
	paramArrayIndex = -1
	optionalSeen := false
	seenNames := make(map[string]struct{}, len(parameters))
	for i, parameter := range parameters {
		if parameter == nil {
			return 0, -1, fmt.Errorf("%w: nil parameter at position %d", ErrUnsupportedArgument, i+1)
		}
		name := strings.TrimSpace(parameter.Name)
		if name == "" {
			return 0, -1, fmt.Errorf("%w: parameter %d has an empty name", ErrUnsupportedArgument, i+1)
		}
		nameKey := strings.ToLower(name)
		if _, exists := seenNames[nameKey]; exists {
			return 0, -1, fmt.Errorf("%w: duplicate parameter name %q", ErrUnsupportedArgument, parameter.Name)
		}
		seenNames[nameKey] = struct{}{}
		if parameter.ParamArray {
			// ParamArray itself cannot be Optional or have a default, but it may
			// follow ordinary Optional parameters: it is the final variadic
			// collector, not a required positional parameter after an Optional.
			if !allowParamArray || paramArrayIndex >= 0 ||
				i != len(parameters)-1 || parameter.Optional || parameter.Default != nil ||
				parameter.Passing != ast.ByVal || !isVariantParameter(parameter) {
				return 0, -1, fmt.Errorf("%w: invalid ParamArray parameter %s", ErrUnsupportedArgument, parameter.Name)
			}
			paramArrayIndex = i
			continue
		}
		if parameter.Passing != ast.ByRef && parameter.Passing != ast.ByVal {
			return 0, -1, fmt.Errorf("%w: invalid passing mode for parameter %s", ErrUnsupportedArgument, parameter.Name)
		}
		// VBA array parameters are aliases to caller-owned array storage.
		// A ByVal array declaration is not a value-copy request; callers that
		// need value isolation must accept a Variant instead.
		if parameter.Passing == ast.ByVal && (parameter.IsArray || len(parameter.Dimensions) > 0) {
			return 0, -1, fmt.Errorf("%w: VBA array parameter %s cannot be passed ByVal; use a Variant parameter for value isolation", ErrUnsupportedArgument, parameter.Name)
		}
		if optionalSeen && !parameter.Optional {
			return 0, -1, fmt.Errorf("%w: parameter %s follows an Optional parameter but is not Optional", ErrUnsupportedArgument, parameter.Name)
		}
		if parameter.Optional {
			optionalSeen = true
			if parameter.Default == nil && !isVariantParameter(parameter) {
				return 0, -1, fmt.Errorf("%w: Optional parameter %s without a default must be Variant", ErrUnsupportedArgument, parameter.Name)
			}
		} else {
			required++
		}
	}
	return required, paramArrayIndex, nil
}
