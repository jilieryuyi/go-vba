package semantic

import (
	"errors"
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// DiagnoseEnumValues validates VBA Enum members as compile-time Long values.
// Enum's implicit members are evaluated from the preceding member, so an
// explicit value also changes the following implicit ordinal.
func DiagnoseEnumValues(declaration *ast.EnumDeclaration, scope *Scope) []source.Diagnostic {
	return DiagnoseEnumValuesWithReferences(declaration, scope, nil)
}

// DiagnoseEnumValuesWithReferences suppresses the secondary non-constant
// diagnostic when an expression contains an ambiguous imported name. The
// reference diagnostic is more precise and is emitted by the project binding
// pass; reporting SEM029 as well would misclassify an unresolved expression
// as an invalid constant.
func DiagnoseEnumValuesWithReferences(declaration *ast.EnumDeclaration, scope *Scope, references *ProjectReferenceResolver) []source.Diagnostic {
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
		if references != nil && member.Value != nil && hasAmbiguousProjectReferenceName(member.Value, references) {
			continue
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


// hasAmbiguousProjectReferenceName reports whether a constant expression
// contains an unqualified identifier that cannot be selected uniquely from
// the referenced projects.
func hasAmbiguousProjectReferenceName(expression ast.Expression, references *ProjectReferenceResolver) bool {
	if expression == nil || references == nil {
		return false
	}
	// Use the same expression walker as project binding diagnostics. This
	// keeps suppression aligned with the identifiers that can actually emit
	// SEM013, including expression node forms added to the AST over time.
	for _, binding := range ResolveExpression(expression, nil) {
		if binding.Name == "" {
			continue
		}
		if _, err := references.ResolveUnqualified(binding.Name); errors.Is(err, ErrAmbiguousReferencedName) {
			return true
		}
	}
	switch node := expression.(type) {
	case *ast.IdentifierExpression:
		_, err := references.ResolveUnqualified(node.Name)
		return errors.Is(err, ErrAmbiguousReferencedName)
	case *ast.MemberExpression:
		return hasAmbiguousProjectReferenceName(node.Receiver, references)
	case *ast.UnaryExpression:
		return hasAmbiguousProjectReferenceName(node.Operand, references)
	case *ast.BinaryExpression:
		return hasAmbiguousProjectReferenceName(node.Left, references) ||
			hasAmbiguousProjectReferenceName(node.Right, references)
	case *ast.ParenthesizedExpression:
		return hasAmbiguousProjectReferenceName(node.Inner, references)
	case *ast.CallExpression:
		if hasAmbiguousProjectReferenceName(node.Callee, references) {
			return true
		}
		for _, argument := range node.Arguments {
			if argument != nil && hasAmbiguousProjectReferenceName(argument.Value, references) {
				return true
			}
		}
	case *ast.IndexExpression:
		if hasAmbiguousProjectReferenceName(node.Target, references) {
			return true
		}
		for _, index := range node.Indices {
			if hasAmbiguousProjectReferenceName(index, references) {
				return true
			}
		}
	}
	return false
}
