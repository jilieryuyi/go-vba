package semantic

import (
	"fmt"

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
func DiagnosePropertySignatures(module *ast.Module) []source.Diagnostic {
	if module == nil {
		return nil
	}
	groups := make(map[string]*propertySignatureGroup)
	var order []string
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
			group.get = procedure
		case ast.PropertyLetProcedure:
			group.let = procedure
		case ast.PropertySetProcedure:
			group.set = procedure
		}
	}

	var diagnostics []source.Diagnostic
	for _, key := range order {
		group := groups[key]
		for _, setter := range []*ast.ProcedureDeclaration{group.let, group.set} {
			if setter == nil {
				continue
			}
			if len(setter.Parameters) == 0 {
				diagnostics = append(diagnostics, propertySignatureDiagnostic(
					"SEM017", setter, fmt.Sprintf("Property %s must declare a final value parameter", group.name)))
				continue
			}
			if group.get != nil {
				diagnostics = append(diagnostics, comparePropertyIndexParameters(group.name, group.get, setter)...)
				diagnostics = append(diagnostics, comparePropertyValueType(group.name, group.get, setter)...)
			}
		}
		if group.let != nil && group.set != nil && len(group.let.Parameters) > 0 && len(group.set.Parameters) > 0 {
			diagnostics = append(diagnostics, compareSetterIndexParameters(group.name, group.let, group.set)...)
		}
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

func comparePropertyValueType(name string, getter, setter *ast.ProcedureDeclaration) []source.Diagnostic {
	valueParameter := setter.Parameters[len(setter.Parameters)-1]
	if !sameTypeReference(getter.ReturnType, valueParameter.Type) {
		return []source.Diagnostic{propertySignatureDiagnostic(
			"SEM019", setter,
			fmt.Sprintf("Property %s value parameter type does not match Property Get return type", name))}
	}
	return nil
}

func sameParameterContract(left, right *ast.Parameter) bool {
	if left == nil || right == nil {
		return left == right
	}
	return sameTypeReference(left.Type, right.Type) &&
		left.Passing == right.Passing &&
		left.Optional == right.Optional &&
		left.ParamArray == right.ParamArray
}

func sameTypeReference(left, right *ast.TypeReference) bool {
	typeName := func(reference *ast.TypeReference) string {
		if reference == nil || reference.IsVariant || normalizeName(reference.Name) == "" {
			return "variant"
		}
		return normalizeName(reference.Name)
	}
	return typeName(left) == typeName(right)
}

func propertySignatureDiagnostic(code string, procedure *ast.ProcedureDeclaration, message string) source.Diagnostic {
	return source.Diagnostic{
		Code:     code,
		Severity: source.SeverityError,
		Message:  message,
		Span:     procedure.GetSpan(),
	}
}
