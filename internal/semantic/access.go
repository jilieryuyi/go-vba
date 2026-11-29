package semantic

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// EffectiveAccess returns the visibility VBA assigns when a declaration omits
// an access modifier. The result is contextual: module variables/constants are
// Private by default, while procedures and other public module declarations
// default to Public. Explicit modifiers are preserved for validation.
func EffectiveAccess(moduleKind ast.ModuleKind, declaration ast.Declaration) ast.AccessModifier {
	switch node := declaration.(type) {
	case *ast.VariableDeclaration:
		if node.Access != ast.DefaultAccess {
			return node.Access
		}
		return ast.PrivateAccess
	case *ast.ConstantDeclaration:
		if node.Access != ast.DefaultAccess {
			return node.Access
		}
		return ast.PrivateAccess
	case *ast.ProcedureDeclaration:
		if node.Access != ast.DefaultAccess {
			return node.Access
		}
		return ast.PublicAccess
	case *ast.EnumDeclaration:
		if node.Access != ast.DefaultAccess {
			return node.Access
		}
		return ast.PublicAccess
	case *ast.UserTypeDeclaration:
		if node.Access != ast.DefaultAccess {
			return node.Access
		}
		return ast.PublicAccess
	case *ast.EventDeclaration:
		if node.Access != ast.DefaultAccess {
			return node.Access
		}
		return ast.PublicAccess
	case *ast.ExternalDeclaration:
		if node.Access != ast.DefaultAccess {
			return node.Access
		}
		return ast.PublicAccess
	default:
		_ = moduleKind
		return ast.DefaultAccess
	}
}

// DiagnoseDeclarationAccess validates access modifiers whose legality depends
// on the containing VBA module. SEM008 is reserved for illegal Friend use;
// SEM009 covers class/form constants; SEM010 enforces a consistent access
// level across a Property Get/Let/Set accessor group.
func DiagnoseDeclarationAccess(module *ast.Module) []source.Diagnostic {
	if module == nil {
		return nil
	}
	var diagnostics []source.Diagnostic
	propertyAccess := make(map[string]ast.AccessModifier)
	propertySpans := make(map[string]source.Span)
	propertyNames := make(map[string]string)
	propertySeen := make(map[string]bool)
	propertyMismatch := make(map[string]bool)
	propertyOrder := make([]string, 0)

	for _, declaration := range module.Declarations {
		if declaration == nil {
			continue
		}
		access := declarationAccess(declaration)
		if access == ast.FriendAccess {
			procedure, isProcedure := declaration.(*ast.ProcedureDeclaration)
			if module.Kind == ast.StandardModule || !isProcedure || procedure == nil {
				diagnostics = append(diagnostics, source.Diagnostic{
					Code:     "SEM008",
					Severity: source.SeverityError,
					Message:  "Friend is valid only on procedures in class or form modules",
					Span:     declaration.GetSpan(),
				})
			}
		}
		if constant, isConstant := declaration.(*ast.ConstantDeclaration); isConstant &&
			module.Kind != ast.StandardModule &&
			(access == ast.PublicAccess || access == ast.GlobalAccess) {
			diagnostics = append(diagnostics, source.Diagnostic{
				Code:     "SEM009",
				Severity: source.SeverityError,
				Message:  "constants in class and form modules must be Private",
				Span:     constant.GetSpan(),
			})
		}

		procedure, isProcedure := declaration.(*ast.ProcedureDeclaration)
		if !isProcedure || procedure == nil || !isPropertyAccessor(procedure.Kind) {
			continue
		}
		key := normalizeName(procedure.Name)
		if key == "" {
			continue
		}
		effective := EffectiveAccess(module.Kind, procedure)
		if !propertySeen[key] {
			propertySeen[key] = true
			propertyOrder = append(propertyOrder, key)
			propertyAccess[key] = effective
			propertySpans[key] = procedure.GetSpan()
			propertyNames[key] = procedure.Name
			continue
		}
		if propertyAccess[key] != effective {
			propertyMismatch[key] = true
		}
	}
	for _, name := range propertyOrder {
		if propertyMismatch[name] {
			diagnostics = append(diagnostics, source.Diagnostic{
				Code:     "SEM010",
				Severity: source.SeverityError,
				Message:  "Property Get/Let/Set access levels must match: " + propertyNames[name],
				Span:     propertySpans[name],
			})
		}
	}
	return diagnostics
}

func declarationAccess(declaration ast.Declaration) ast.AccessModifier {
	switch node := declaration.(type) {
	case *ast.VariableDeclaration:
		return node.Access
	case *ast.ConstantDeclaration:
		return node.Access
	case *ast.ProcedureDeclaration:
		return node.Access
	case *ast.EnumDeclaration:
		return node.Access
	case *ast.UserTypeDeclaration:
		return node.Access
	case *ast.EventDeclaration:
		return node.Access
	case *ast.ExternalDeclaration:
		return node.Access
	default:
		return ast.DefaultAccess
	}
}

func isPropertyAccessor(kind ast.ProcedureKind) bool {
	return kind == ast.PropertyGetProcedure ||
		kind == ast.PropertyLetProcedure ||
		kind == ast.PropertySetProcedure
}
