package semantic

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// DiagnoseEnumValues validates VBA Enum members as compile-time Long values.
// Enum's implicit members are evaluated from the preceding member, so an
// explicit value also changes the following implicit ordinal.
func DiagnoseEnumValues(declaration *ast.EnumDeclaration, scope *Scope) []source.Diagnostic {
	if declaration == nil {
		return nil
	}
	var diagnostics []source.Diagnostic
	for _, member := range declaration.Members {
		if member == nil {
			continue
		}
		expression := member.Value
		if expression == nil {
			expression = &ast.MemberExpression{
				NodeBase: member.NodeBase,
				Receiver: &ast.IdentifierExpression{Name: declaration.Name},
				Name:     member.Name,
			}
		}
		value, err := EvaluateConstantExpression(expression, scope)
		if err == nil && value.Kind == ConstantInteger {
			if value.Int >= -2147483648 && value.Int <= 2147483647 {
				continue
			}
			err = fmt.Errorf("enum value %d is outside the signed 32-bit Long range", value.Int)
		} else if err == nil {
			err = fmt.Errorf("enum value must be an integer constant")
		}
		diagnostics = append(diagnostics, source.Diagnostic{
			Code: "SEM029", Severity: source.SeverityError,
			Message: "invalid Enum member value: " + err.Error(),
			Span:    member.GetSpan(),
		})
	}
	return diagnostics
}
