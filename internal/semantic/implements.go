package semantic

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
)

const (
	diagSEM041 = "SEM041"
	diagSEM042 = "SEM042"
	diagSEM043 = "SEM043"
	diagSEM044 = "SEM044"
	diagSEM045 = "SEM045"
	diagSEM046 = "SEM046"
	diagSEM047 = "SEM047"
	diagSEM048 = "SEM048"
)

// DiagnoseImplementsDirectives validates the project-local static constraints
// of MS-VBAL §5.2.4.2. Qualified referenced-project interfaces are intentionally
// left to a later reference-aware conformance pass; this function never
// collapses a qualified name to a potentially unrelated local class.
func DiagnoseImplementsDirectives(model *project.Project) []source.Diagnostic {
	if model == nil {
		return nil
	}
	var diagnostics []source.Diagnostic
	projectScopes, _ := BuildProjectScopes(model)
	for _, implementation := range model.Modules {
		if implementation == nil || implementation.Syntax == nil || len(implementation.Syntax.Implements) == 0 {
			continue
		}
		if implementation.Kind != ast.ClassModule {
			diagnostics = append(diagnostics, source.Diagnostic{
				Code: diagSEM041, Severity: source.SeverityError,
				Message: "Implements directives are valid only in class modules",
				Span: implementation.Syntax.GetSpan(),
			})
			continue
		}

		type interfacePrefix struct {
			name   string
			prefix string
		}
		var prefixes []interfacePrefix
		seenNames := make(map[string]bool)
		seenTargets := make(map[string]bool)
		for _, targetName := range implementation.Syntax.Implements {
			// The uniqueness and prefix rules use the unqualified class name,
			// even when the class is reached through a project-reference path.
			unqualifiedName := targetName
			if separator := strings.LastIndex(targetName, "."); separator >= 0 {
				unqualifiedName = targetName[separator+1:]
			}
			key := normalizeName(unqualifiedName)
			if seenNames[key] {
				diagnostics = append(diagnostics, source.Diagnostic{
					Code: diagSEM042, Severity: source.SeverityError,
					Message: fmt.Sprintf("duplicate Implements interface name %q", targetName),
					Span: implementation.Syntax.GetSpan(),
				})
				continue
			}
			seenNames[key] = true
			prefixes = append(prefixes, interfacePrefix{name: unqualifiedName, prefix: unqualifiedName + "_"})
			// Qualified names are resolved by the reference-aware pass. Their
			// local prefix still participates in the distinctness rules here.
			if strings.Contains(targetName, ".") {
				continue
			}

			target, ok := model.FindModule(targetName)
			if !ok || target == nil || target.Syntax == nil || target.Kind != ast.ClassModule {
				diagnostics = append(diagnostics, source.Diagnostic{
					Code: diagSEM043, Severity: source.SeverityError,
					Message: fmt.Sprintf("Implements target %q is not a class module in this project", targetName),
					Span: implementation.Syntax.GetSpan(),
				})
				continue
			}
			if strings.EqualFold(target.Name, implementation.Name) {
				diagnostics = append(diagnostics, source.Diagnostic{
					Code: diagSEM044, Severity: source.SeverityError,
					Message: fmt.Sprintf("class %q cannot implement itself", target.Name),
					Span: implementation.Syntax.GetSpan(),
				})
				continue
			}
			identity := normalizeName(target.Name)
			if seenTargets[identity] {
				diagnostics = append(diagnostics, source.Diagnostic{
					Code: diagSEM042, Severity: source.SeverityError,
					Message: fmt.Sprintf("interface class %q is listed more than once", target.Name),
					Span: implementation.Syntax.GetSpan(),
				})
				continue
			}
			seenTargets[identity] = true
			for _, declaration := range target.Syntax.Declarations {
				switch member := declaration.(type) {
				case *ast.VariableDeclaration:
					if EffectiveAccess(target.Kind, member) != ast.PublicAccess {
						continue
					}
					for _, variable := range member.Variables {
						if variable != nil && strings.ContainsRune(variable.Name, '_') {
							diagnostics = append(diagnostics, source.Diagnostic{
								Code: diagSEM045, Severity: source.SeverityError,
								Message: fmt.Sprintf("public interface variable %q contains an underscore", variable.Name),
								Span: variable.GetSpan(),
							})
						}
					}
				case *ast.ProcedureDeclaration:
					if EffectiveAccess(target.Kind, member) != ast.PublicAccess {
						continue
					}
					if strings.ContainsRune(member.Name, '_') {
						diagnostics = append(diagnostics, source.Diagnostic{
							Code: diagSEM045, Severity: source.SeverityError,
							Message: fmt.Sprintf("public interface method %q contains an underscore", member.Name),
							Span: member.GetSpan(),
						})
					}
					diagnostics = append(diagnostics, requireImplementedMethod(implementation, target, member, projectScopes)...)
				}
			}
			for _, declaration := range target.Syntax.Declarations {
				variableDeclaration, ok := declaration.(*ast.VariableDeclaration)
				if !ok || variableDeclaration == nil || EffectiveAccess(target.Kind, variableDeclaration) != ast.PublicAccess {
					continue
				}
				for _, variable := range variableDeclaration.Variables {
					if variable == nil {
						continue
					}
					diagnostics = append(diagnostics, requireImplementedVariable(model, implementation, target, variable)...)
				}
			}
		}
		for i := range prefixes {
			for j := range prefixes {
				if i == j {
					continue
				}
				if strings.HasPrefix(normalizeName(prefixes[i].prefix), normalizeName(prefixes[j].prefix)) {
					diagnostics = append(diagnostics, source.Diagnostic{
						Code: diagSEM046, Severity: source.SeverityError,
						Message: fmt.Sprintf("implemented interface prefixes %q and %q overlap", prefixes[i].prefix, prefixes[j].prefix),
						Span: implementation.Syntax.GetSpan(),
					})
					break
				}
			}
		}
	}
	return diagnostics
}

func requireImplementedMethod(implementation, interfaceModule *project.Module, required *ast.ProcedureDeclaration, scopes *ProjectScopes) []source.Diagnostic {
	if implementation == nil || implementation.Syntax == nil || required == nil {
		return nil
	}
	name := normalizeName(interfaceModule.Name + "_" + required.Name)
	for _, declaration := range implementation.Syntax.Declarations {
		candidate, ok := declaration.(*ast.ProcedureDeclaration)
		if !ok || candidate == nil || normalizeName(candidate.Name) != name {
			continue
		}
		if candidate.Kind == required.Kind {
			if sameImplementedProcedureSignature(candidate, required, scopes, implementation.Name, interfaceModule.Name) {
				return nil
			}
			return []source.Diagnostic{{
				Code: diagSEM048, Severity: source.SeverityError,
				Message: fmt.Sprintf("implemented member %q has a signature that does not match interface member %q", candidate.Name, required.Name),
				Span: candidate.GetSpan(),
			}}
		}
	}
	return []source.Diagnostic{{
		Code: diagSEM047, Severity: source.SeverityError,
		Message: fmt.Sprintf("class %q is missing implemented member %q for interface %q", implementation.Name, interfaceModule.Name+"_"+required.Name, interfaceModule.Name),
		Span: required.GetSpan(),
	}}
}



func implementedVariableAccessorMatches(accessor *ast.ProcedureDeclaration, variableType *ast.TypeReference) bool {
	if accessor == nil {
		return false
	}
	switch accessor.Kind {
	case ast.PropertyGetProcedure:
		return len(accessor.Parameters) == 0 && sameTypeReference(accessor.ReturnType, variableType)
	case ast.PropertyLetProcedure, ast.PropertySetProcedure:
		return len(accessor.Parameters) == 1 && accessor.Parameters[0] != nil &&
			sameTypeReference(accessor.Parameters[0].Type, variableType)
	default:
		return false
	}
}

func sameImplementedProcedureSignature(implementation, required *ast.ProcedureDeclaration, scopes *ProjectScopes, implementationModule, interfaceModule string) bool {
	if implementation == nil || required == nil || len(implementation.Parameters) != len(required.Parameters) {
		return false
	}
	var implementationScope, interfaceScope *Scope
	if scopes != nil {
		implementationScope, _ = scopes.ModuleScope(implementationModule)
		interfaceScope, _ = scopes.ModuleScope(interfaceModule)
	}
	for index := range required.Parameters {
		left, right := implementation.Parameters[index], required.Parameters[index]
		if left == nil || right == nil {
			if left != right { return false }
			continue
		}
		if !sameTypeReference(left.Type, right.Type) ||
			left.Passing != right.Passing ||
			left.Optional != right.Optional ||
			left.ParamArray != right.ParamArray ||
			left.IsArray != right.IsArray ||
			len(left.Dimensions) != len(right.Dimensions) {
			return false
		}
		for boundIndex := range left.Dimensions {
			lb, rb := left.Dimensions[boundIndex], right.Dimensions[boundIndex]
			if lb == nil || rb == nil {
				if lb != rb { return false }
				continue
			}
			if !sameExpressionContract(lb.Lower, rb.Lower) || !sameExpressionContract(lb.Upper, rb.Upper) {
				return false
			}
		}
		if left.Optional && !sameImplementedDefault(left.Default, right.Default, implementationScope, interfaceScope) {
			return false
		}
	}
	if required.Kind == ast.FunctionProcedure || required.Kind == ast.PropertyGetProcedure {
		return sameTypeReference(implementation.ReturnType, required.ReturnType)
	}
	return true
}

func sameImplementedDefault(left, right ast.Expression, leftScope, rightScope *Scope) bool {
	if left == nil || right == nil {
		return left == right
	}
	leftValue, leftErr := EvaluateConstantExpression(left, leftScope)
	rightValue, rightErr := EvaluateConstantExpression(right, rightScope)
	if leftErr == nil && rightErr == nil {
		return leftValue == rightValue
	}
	return sameExpressionContract(left, right)
}

func requireImplementedVariable(model *project.Project, implementation, interfaceModule *project.Module, required *ast.VariableDeclarator) []source.Diagnostic {
	if implementation == nil || implementation.Syntax == nil || required == nil {
		return nil
	}
	base := normalizeName(interfaceModule.Name + "_" + required.Name)
	needGet, needLet, needSet := true, false, false
	if required.Type == nil || required.Type.IsVariant || normalizeName(required.Type.Name) == "variant" {
		needLet, needSet = true, true
	} else if required.Type.IsObject || normalizeName(required.Type.Name) == "object" {
		needSet = true
	} else if required.Type.Name != "" {
		// Only a named class type requires Get/Set. Intrinsic, Enum, and UDT
		// value types require Get/Let.
		if model != nil {
			if classModule, ok := model.FindModule(required.Type.Name); ok && classModule != nil && classModule.Kind == ast.ClassModule {
				needSet = true
			} else {
				needLet = true
			}
		} else {
			needLet = true
		}
	} else {
		needLet = true
	}
	found := map[ast.ProcedureKind]bool{}
	var diagnostics []source.Diagnostic
	for _, declaration := range implementation.Syntax.Declarations {
		candidate, ok := declaration.(*ast.ProcedureDeclaration)
		if !ok || candidate == nil || normalizeName(candidate.Name) != base {
			continue
		}
		found[candidate.Kind] = true
		if !implementedVariableAccessorMatches(candidate, required.Type) {
			diagnostics = append(diagnostics, source.Diagnostic{
				Code: diagSEM048, Severity: source.SeverityError,
				Message: fmt.Sprintf("implemented property %q has a signature that does not match interface variable %q", candidate.Name, required.Name),
				Span: candidate.GetSpan(),
			})
		}
	}
	for _, requiredKind := range []ast.ProcedureKind{ast.PropertyGetProcedure, ast.PropertyLetProcedure, ast.PropertySetProcedure} {
		needed := requiredKind == ast.PropertyGetProcedure && needGet ||
			requiredKind == ast.PropertyLetProcedure && needLet ||
			requiredKind == ast.PropertySetProcedure && needSet
		if needed && !found[requiredKind] {
			kindName := map[ast.ProcedureKind]string{
				ast.PropertyGetProcedure: "Property Get",
				ast.PropertyLetProcedure: "Property Let",
				ast.PropertySetProcedure: "Property Set",
			}[requiredKind]
			diagnostics = append(diagnostics, source.Diagnostic{
				Code: diagSEM047, Severity: source.SeverityError,
				Message: fmt.Sprintf("class %q is missing %s %q for interface variable %q", implementation.Name, kindName, interfaceModule.Name+"_"+required.Name, required.Name),
				Span: required.GetSpan(),
			})
		}
	}
	return diagnostics
}

