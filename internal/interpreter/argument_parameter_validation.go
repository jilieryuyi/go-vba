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
			// Optional parameters may precede ParamArray; only the ParamArray
			// parameter itself is non-Optional and must be final and ByVal.
			if !allowParamArray || paramArrayIndex >= 0 ||
				i != len(parameters)-1 || parameter.Optional || parameter.Default != nil ||
				parameter.Passing != ast.ByVal || !parameter.IsArray || parameter.ArrayRank != 0 ||
				len(parameter.Dimensions) != 0 || !isVariantParameter(parameter) {
				return 0, -1, fmt.Errorf("%w: invalid ParamArray parameter %s", ErrUnsupportedArgument, parameter.Name)
			}
			paramArrayIndex = i
			continue
		}
		if parameter.Passing != ast.ByRef && parameter.Passing != ast.ByVal {
			return 0, -1, fmt.Errorf("%w: invalid passing mode for parameter %s", ErrUnsupportedArgument, parameter.Name)
		}
		// VBA allows ByVal array parameters: the callee receives a value
		// snapshot of the array container while object elements keep identity.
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
