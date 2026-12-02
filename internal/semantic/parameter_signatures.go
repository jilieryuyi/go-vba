package semantic

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// DiagnoseParameterSignatures validates parameter-list invariants for ASTs
// supplied by hosts as well as ASTs produced by the parser.
func DiagnoseParameterSignatures(declaration ast.Declaration) []source.Diagnostic {
	var parameters []*ast.Parameter
	switch node := declaration.(type) {
	case *ast.ProcedureDeclaration:
		parameters = node.Parameters
	case *ast.EventDeclaration:
		parameters = node.Parameters
	case *ast.ExternalDeclaration:
		parameters = node.Parameters
	default:
		return nil
	}

	var diagnostics []source.Diagnostic
	optionalSeen := false
	paramArraySeen := false
	add := func(parameter *ast.Parameter, code, message string) {
		diagnostics = append(diagnostics, source.Diagnostic{
			Code: code, Severity: source.SeverityError,
			Message: message, Span: parameter.GetSpan(),
		})
	}
	for i, parameter := range parameters {
		if parameter == nil {
			continue
		}
		if parameter.ParamArray {
			paramArraySeen = true
			if optionalSeen {
				add(parameter, "SEM018", "ParamArray cannot be combined with Optional parameters")
			}
			if i != len(parameters)-1 {
				add(parameter, "SEM019", "ParamArray must be the final parameter")
			}
			if parameter.Type == nil || (!parameter.Type.IsVariant && !strings.EqualFold(parameter.Type.Name, "Variant")) {
				add(parameter, "SEM020", "ParamArray parameter must have Variant element type")
			}
			if !parameter.IsArray || parameter.Default != nil {
				add(parameter, "SEM021", "ParamArray must use an empty array suffix and cannot have a default value")
			}
			if parameter.Optional {
				add(parameter, "SEM022", "ParamArray cannot be Optional")
			}
			continue
		}
		if paramArraySeen {
			add(parameter, "SEM019", "ParamArray must be the final parameter")
		}
		if optionalSeen && !parameter.Optional {
			add(parameter, "SEM023", "required parameter cannot follow an Optional parameter")
		}
		if parameter.Optional {
			optionalSeen = true
			if parameter.Default == nil && parameter.Type != nil && !parameter.Type.IsVariant && !strings.EqualFold(parameter.Type.Name, "Variant") {
				add(parameter, "SEM024", "Optional parameter without a default value must be Variant")
			}
		}
		if parameter.Default != nil && !parameter.Optional {
			add(parameter, "SEM025", "default value requires the Optional modifier")
		}
		if parameter.ParamArray && parameter.Optional {
			add(parameter, "SEM022", fmt.Sprintf("ParamArray parameter %q cannot be Optional", parameter.Name))
		}
	}
	return diagnostics
}
