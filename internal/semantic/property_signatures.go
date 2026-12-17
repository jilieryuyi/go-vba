package semantic

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

type propertySignatureGroup struct {
	name string
	get  *ast.ProcedureDeclaration
	let  *ast.ProcedureDeclaration
	set  *ast.ProcedureDeclaration
}

// DiagnosePropertySignatures checks the shared index/value parameter contract
// of Property Get/Let/Set declarations in one module.
func DiagnosePropertySignatures(module *ast.Module, scope ...*ProjectScopes) []source.Diagnostic {
	if module == nil {
		return nil
	}
	var projectScopes *ProjectScopes
	if len(scope) > 0 {
		projectScopes = scope[0]
	}
	groups := make(map[string]*propertySignatureGroup)
	var order []string
	var diagnostics []source.Diagnostic
	propertyNames := make(map[string]bool)
	for _, declaration := range module.Declarations {
		if procedure, ok := declaration.(*ast.ProcedureDeclaration); ok && procedure != nil && isPropertyAccessor(procedure.Kind) {
			propertyNames[normalizeName(procedure.Name)] = true
		}
	}
	reportedNameConflicts := make(map[string]bool)
	for _, declaration := range module.Declarations {
		procedure, ok := declaration.(*ast.ProcedureDeclaration)
		if !ok || procedure == nil || !isPropertyAccessor(procedure.Kind) {
			continue
		}
		key := normalizeName(procedure.Name)
		if key == "" {
			continue
		}
		group := groups[key]
		if group == nil {
			group = &propertySignatureGroup{name: procedure.Name}
			groups[key] = group
			order = append(order, key)
		}
		switch procedure.Kind {
		case ast.PropertyGetProcedure:
			if group.get != nil {
				diagnostics = append(diagnostics, propertySignatureDiagnostic(
					"SEM030", procedure, fmt.Sprintf("Property %s has more than one Get accessor", group.name)))
			} else {
				group.get = procedure
			}
		case ast.PropertyLetProcedure:
			if group.let != nil {
				diagnostics = append(diagnostics, propertySignatureDiagnostic(
					"SEM030", procedure, fmt.Sprintf("Property %s has more than one Let accessor", group.name)))
			} else {
				group.let = procedure
			}
		case ast.PropertySetProcedure:
			if group.set != nil {
				diagnostics = append(diagnostics, propertySignatureDiagnostic(
					"SEM030", procedure, fmt.Sprintf("Property %s has more than one Set accessor", group.name)))
			} else {
				group.set = procedure
			}
		}
	}

	for _, key := range order {
		group := groups[key]
		if !reportedNameConflicts[key] && propertyNameConflictsWithOtherDeclaration(module, key) {
			accessor := group.get
			if accessor == nil { accessor = group.let }
			if accessor == nil { accessor = group.set }
			if accessor != nil {
				diagnostics = append(diagnostics, propertySignatureDiagnostic(
					"SEM033", accessor, fmt.Sprintf("Property %s conflicts with another declaration in the same module", group.name)))
				reportedNameConflicts[key] = true
			}
		}
		for _, setter := range []*ast.ProcedureDeclaration{group.let, group.set} {
			if setter == nil {
				continue
			}
			if len(setter.Parameters) == 0 {
				diagnostics = append(diagnostics, propertySignatureDiagnostic(
					"SEM017", setter, fmt.Sprintf("Property %s must declare a final value parameter", group.name)))
				continue
			}
			diagnostics = append(diagnostics, diagnosePropertySetterValueParameter(group.name, setter)...)
			if setter.Kind == ast.PropertySetProcedure {
				diagnostics = append(diagnostics, diagnosePropertySetValueType(group.name, setter, projectScopes)...)
			}
			if group.get != nil {
				diagnostics = append(diagnostics, comparePropertyIndexParameters(group.name, group.get, setter)...)
				if setter.Kind == ast.PropertyLetProcedure {
					diagnostics = append(diagnostics, comparePropertyValueType(group.name, group.get, setter)...)
				}
			}
		}
		if group.let != nil && group.set != nil && len(group.let.Parameters) > 0 && len(group.set.Parameters) > 0 {
			diagnostics = append(diagnostics, compareSetterIndexParameters(group.name, group.let, group.set)...)
		}
	}
	return diagnostics
}


func propertyNameConflictsWithOtherDeclaration(module *ast.Module, propertyName string) bool {
	if module == nil {
		return false
	}
	for _, declaration := range module.Declarations {
		switch node := declaration.(type) {
		case *ast.VariableDeclaration:
			for _, variable := range node.Variables {
				if variable != nil && normalizeName(variable.Name) == propertyName {
					return true
				}
			}
		case *ast.ConstantDeclaration:
			if normalizeName(node.Name) == propertyName { return true }
		case *ast.EnumDeclaration:
			if normalizeName(node.Name) == propertyName { return true }
		case *ast.UserTypeDeclaration:
			if normalizeName(node.Name) == propertyName { return true }
		case *ast.EventDeclaration:
			if normalizeName(node.Name) == propertyName { return true }
		case *ast.ExternalDeclaration:
			if normalizeName(node.Name) == propertyName { return true }
		case *ast.ProcedureDeclaration:
			if node != nil && !isPropertyAccessor(node.Kind) && normalizeName(node.Name) == propertyName {
				return true
			}
		}
	}
	return false
}

func diagnosePropertySetterValueParameter(name string, setter *ast.ProcedureDeclaration) []source.Diagnostic {
	if setter == nil || len(setter.Parameters) == 0 {
		return nil
	}
	parameter := setter.Parameters[len(setter.Parameters)-1]
	if parameter == nil {
		return []source.Diagnostic{propertySignatureDiagnostic(
			"SEM026", setter, fmt.Sprintf("Property %s final value parameter cannot be nil", name))}
	}
	var diagnostics []source.Diagnostic
	add := func(code, message string) {
		diagnostics = append(diagnostics, propertySignatureDiagnostic(code, setter, message))
	}
	if parameter.Optional {
		add("SEM026", fmt.Sprintf("Property %s final value parameter cannot be Optional", name))
	}
	if parameter.ParamArray {
		add("SEM027", fmt.Sprintf("Property %s final value parameter cannot be ParamArray", name))
	}
	if parameter.Default != nil {
		add("SEM028", fmt.Sprintf("Property %s final value parameter cannot declare a default value", name))
	}
	if parameter.IsArray && parameter.Passing == ast.ByVal {
		add("SEM029", fmt.Sprintf("Property %s final array value parameter must be ByRef", name))
	}
	return diagnostics
}

func comparePropertyIndexParameters(name string, getter, setter *ast.ProcedureDeclaration) []source.Diagnostic {
	getCount := len(getter.Parameters)
	setCount := len(setter.Parameters) - 1
	if getCount != setCount {
		return []source.Diagnostic{propertySignatureDiagnostic(
			"SEM017", setter,
			fmt.Sprintf("Property %s index parameter count differs: Get has %d, Let/Set has %d", name, getCount, setCount))}
	}
	var diagnostics []source.Diagnostic
	for index := 0; index < getCount; index++ {
		if !sameParameterContract(getter.Parameters[index], setter.Parameters[index]) {
			diagnostics = append(diagnostics, propertySignatureDiagnostic(
				"SEM018", setter,
				fmt.Sprintf("Property %s index parameter %d is incompatible with Property Get", name, index+1)))
		}
	}
	return diagnostics
}

func compareSetterIndexParameters(name string, left, right *ast.ProcedureDeclaration) []source.Diagnostic {
	leftCount, rightCount := len(left.Parameters)-1, len(right.Parameters)-1
	if leftCount != rightCount {
		return []source.Diagnostic{propertySignatureDiagnostic(
			"SEM017", right,
			fmt.Sprintf("Property %s Let/Set index parameter counts differ: %d and %d", name, leftCount, rightCount))}
	}
	var diagnostics []source.Diagnostic
	for index := 0; index < leftCount; index++ {
		if !sameParameterContract(left.Parameters[index], right.Parameters[index]) {
			diagnostics = append(diagnostics, propertySignatureDiagnostic(
				"SEM018", right,
				fmt.Sprintf("Property %s Let/Set index parameter %d is incompatible", name, index+1)))
		}
	}
	return diagnostics
}


// diagnosePropertySetValueType enforces the distinct Property Set value
// contract: the assigned value must be an object reference (or Variant), and
// unlike Property Let it need not match the Property Get return type.
func diagnosePropertySetValueType(name string, setter *ast.ProcedureDeclaration, scopes *ProjectScopes) []source.Diagnostic {
	if setter == nil || len(setter.Parameters) == 0 {
		return nil
	}
	parameter := setter.Parameters[len(setter.Parameters)-1]
	if parameter == nil || parameter.Type == nil {
		return []source.Diagnostic{propertySignatureDiagnostic(
			"SEM032", setter, fmt.Sprintf("Property %s Set value parameter must have an object, class, or Variant type", name))}
	}
	if scopes != nil {
		resolved, err := scopes.ResolveTypeReference("", parameter.Type)
		if err == nil {
			switch resolved.Kind {
			case VariantType, ObjectType, ClassInstanceType, ExternalLibraryType:
				return nil
			}
		}
	} else if parameter.Type.IsVariant || parameter.Type.IsObject ||
		strings.EqualFold(parameter.Type.Name, "Variant") ||
		strings.EqualFold(parameter.Type.Name, "Object") {
		return nil
	}
	return []source.Diagnostic{propertySignatureDiagnostic(
		"SEM032", setter, fmt.Sprintf("Property %s Set value parameter must have an object, class, or Variant type", name))}
}

func comparePropertyValueType(name string, getter, setter *ast.ProcedureDeclaration) []source.Diagnostic {
	if getter == nil || setter == nil || len(setter.Parameters) == 0 {
		return nil
	}
	valueParameter := setter.Parameters[len(setter.Parameters)-1]
	if valueParameter == nil {
		// diagnosePropertySetterValueParameter reports the malformed final
		// parameter. Avoid dereferencing it while comparing accessor types.
		return nil
	}
	if !sameTypeReference(getter.ReturnType, valueParameter.Type) {
		return []source.Diagnostic{propertySignatureDiagnostic(
			"SEM019", setter,
			fmt.Sprintf("Property %s value parameter type does not match Property Get return type", name))}
	}
	return nil
}

// sameParameterContract compares all source-visible metadata that affects
// binding an index argument across the Get/Let/Set accessor family.
func sameParameterContract(left, right *ast.Parameter) bool {
	if left == nil || right == nil {
		return left == right
	}
	if !strings.EqualFold(left.Name, right.Name) ||
		!sameTypeReference(left.Type, right.Type) ||
		left.Passing != right.Passing ||
		left.Optional != right.Optional ||
		left.ParamArray != right.ParamArray ||
		left.IsArray != right.IsArray ||
		!sameExpressionContract(left.Default, right.Default) ||
		len(left.Dimensions) != len(right.Dimensions) {
		return false
	}
	for index := range left.Dimensions {
		leftBound, rightBound := left.Dimensions[index], right.Dimensions[index]
		if leftBound == nil || rightBound == nil {
			if leftBound != rightBound {
				return false
			}
			continue
		}
		if !sameExpressionContract(leftBound.Lower, rightBound.Lower) ||
			!sameExpressionContract(leftBound.Upper, rightBound.Upper) {
			return false
		}
	}
	return true
}

func sameTypeReference(left, right *ast.TypeReference) bool {
	typeShape := func(reference *ast.TypeReference) (name string, object bool, fixedLength ast.Expression, aliases []string, module string) {
		if reference == nil {
			return "variant", false, nil, nil, ""
		}
		name = normalizeName(reference.Name)
		if reference.IsVariant || name == "" {
			name = "variant"
		}
		aliases = make([]string, len(reference.ProjectAliases))
		for index, alias := range reference.ProjectAliases {
			aliases[index] = normalizeName(alias)
		}
		return name, reference.IsObject, reference.FixedLength, aliases, normalizeName(reference.ModuleName)
	}
	leftName, leftObject, leftFixed, leftAliases, leftModule := typeShape(left)
	rightName, rightObject, rightFixed, rightAliases, rightModule := typeShape(right)
	if leftName != rightName || leftObject != rightObject ||
		leftModule != rightModule || len(leftAliases) != len(rightAliases) ||
		!sameExpressionContract(leftFixed, rightFixed) {
		return false
	}
	for index := range leftAliases {
		if leftAliases[index] != rightAliases[index] {
			return false
		}
	}
	return true
}

// sameExpressionContract compares the constant-expression forms used by
// parameter defaults, fixed-length declarations, and array bounds. Source
// spans are intentionally ignored.
func sameExpressionContract(left, right ast.Expression) bool {
	if left == nil || right == nil {
		return left == right
	}
	switch l := left.(type) {
	case *ast.IdentifierExpression:
		r, ok := right.(*ast.IdentifierExpression)
		return ok && strings.EqualFold(l.Name, r.Name)
	case *ast.LiteralExpression:
		r, ok := right.(*ast.LiteralExpression)
		return ok && l.Token.Kind == r.Token.Kind && l.Token.Lexeme == r.Token.Lexeme
	case *ast.UnaryExpression:
		r, ok := right.(*ast.UnaryExpression)
		return ok && l.Operator.Kind == r.Operator.Kind && l.Operator.Lexeme == r.Operator.Lexeme &&
			sameExpressionContract(l.Operand, r.Operand)
	case *ast.BinaryExpression:
		r, ok := right.(*ast.BinaryExpression)
		return ok && l.Operator.Kind == r.Operator.Kind && l.Operator.Lexeme == r.Operator.Lexeme &&
			sameExpressionContract(l.Left, r.Left) && sameExpressionContract(l.Right, r.Right)
	case *ast.ParenthesizedExpression:
		r, ok := right.(*ast.ParenthesizedExpression)
		return ok && sameExpressionContract(l.Inner, r.Inner)
	case *ast.MissingExpression:
		_, ok := right.(*ast.MissingExpression)
		return ok
	default:
		return false
	}
}

func propertySignatureDiagnostic(code string, procedure *ast.ProcedureDeclaration, message string) source.Diagnostic {
	return source.Diagnostic{
		Code:     code,
		Severity: source.SeverityError,
		Message:  message,
		Span:     procedure.GetSpan(),
	}
}
