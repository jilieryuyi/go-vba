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
	diagSEM049 = "SEM049"
	diagSEM050 = "SEM050"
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
	projectResolver, resolverErr := BuildProjectReferenceResolver(model)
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
			// Qualified names retain their unqualified prefix but are also
			// resolved below against the referenced project's export surface.
			var target *project.Module
			targetProject := model
			var ok bool
			if strings.Contains(targetName, ".") {
				if resolverErr == nil {
					target, targetProject, ok = resolveQualifiedImplementsTarget(projectResolver, targetName)
				}
				if !ok {
					message := fmt.Sprintf("qualified Implements target %q cannot be resolved to a loaded class module", targetName)
					if resolverErr != nil {
						message = fmt.Sprintf("qualified Implements target %q cannot be resolved: %v", targetName, resolverErr)
					}
					diagnostics = append(diagnostics, source.Diagnostic{
						Code: diagSEM049, Severity: source.SeverityError,
						Message: message, Span: implementation.Syntax.GetSpan(),
					})
					continue
				}
			} else {
				target, ok = model.FindModule(targetName)
			}
			if !ok || target == nil || target.Syntax == nil || target.Kind != ast.ClassModule {
				code := diagSEM043
				message := fmt.Sprintf("Implements target %q is not a class module in this project", targetName)
				if strings.Contains(targetName, ".") {
					code = diagSEM050
					message = fmt.Sprintf("qualified Implements target %q does not identify a class module", targetName)
				}
				diagnostics = append(diagnostics, source.Diagnostic{
					Code: code, Severity: source.SeverityError,
					Message: message, Span: implementation.Syntax.GetSpan(),
				})
				continue
			}
			if targetProject == model && strings.EqualFold(target.Name, implementation.Name) {
				diagnostics = append(diagnostics, source.Diagnostic{
					Code: diagSEM044, Severity: source.SeverityError,
					Message: fmt.Sprintf("class %q cannot implement itself", target.Name),
					Span: implementation.Syntax.GetSpan(),
				})
				continue
			}
			identity := strings.ToLower(targetProject.Identity()) + "|" + normalizeName(target.Name)
			if seenTargets[identity] {
				diagnostics = append(diagnostics, source.Diagnostic{
					Code: diagSEM042, Severity: source.SeverityError,
					Message: fmt.Sprintf("interface class %q is listed more than once", target.Name),
					Span: implementation.Syntax.GetSpan(),
				})
				continue
			}
			seenTargets[identity] = true
			targetScopes, _ := BuildProjectScopes(targetProject)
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
					diagnostics = append(diagnostics, requireImplementedMethod(implementation, target, member, projectScopes, targetScopes)...)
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
					diagnostics = append(diagnostics, requireImplementedVariable(targetProject, implementation, target, variable, projectScopes, targetScopes)...)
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


func resolveQualifiedImplementsTarget(resolver *ProjectReferenceResolver, targetName string) (*project.Module, *project.Project, bool) {
	if resolver == nil {
		return nil, nil, false
	}
	parts := strings.Split(targetName, ".")
	if len(parts) < 2 {
		return nil, nil, false
	}
	aliases := parts[:len(parts)-2]
	moduleName, typeName := parts[len(parts)-2], parts[len(parts)-1]
	if len(parts) == 2 {
		// Alias.ClassName is the class-module shorthand.
		aliases = parts[:1]
		moduleName = typeName
	}
	resolved, err := resolver.ResolveQualifiedTypePath(aliases, moduleName, typeName)
	if err != nil || resolved.Kind != ClassInstanceType || resolved.Symbol == nil {
		return nil, nil, false
	}
	targetProject, err := resolver.ReferencedProjectPath(aliases)
	if err != nil || targetProject == nil {
		return nil, nil, false
	}
	target, ok := targetProject.FindModule(resolved.Symbol.ModuleName)
	if !ok || target == nil || target.Kind != ast.ClassModule {
		return nil, targetProject, false
	}
	return target, targetProject, true
}

func requireImplementedMethod(implementation, interfaceModule *project.Module, required *ast.ProcedureDeclaration, implementationScopes, interfaceScopes *ProjectScopes) []source.Diagnostic {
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
			if sameImplementedProcedureSignature(candidate, required, implementationScopes, interfaceScopes, implementation.Name, interfaceModule.Name) {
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



func implementedVariableAccessorMatches(accessor *ast.ProcedureDeclaration, variableType *ast.TypeReference, implementationScopes *ProjectScopes, implementationModule string, interfaceScopes *ProjectScopes, interfaceModule string) bool {
	if accessor == nil {
		return false
	}
	switch accessor.Kind {
	case ast.PropertyGetProcedure:
		return len(accessor.Parameters) == 0 && sameImplementedTypeReference(accessor.ReturnType, variableType, implementationScopes, implementationModule, interfaceScopes, interfaceModule)
	case ast.PropertyLetProcedure, ast.PropertySetProcedure:
		return len(accessor.Parameters) == 1 && accessor.Parameters[0] != nil &&
			sameImplementedTypeReference(accessor.Parameters[0].Type, variableType, implementationScopes, implementationModule, interfaceScopes, interfaceModule)
	default:
		return false
	}
}

func sameImplementedProcedureSignature(implementation, required *ast.ProcedureDeclaration, implementationScopes, interfaceScopes *ProjectScopes, implementationModule, interfaceModule string) bool {
	if implementation == nil || required == nil || len(implementation.Parameters) != len(required.Parameters) {
		return false
	}
	var implementationScope, interfaceScope *Scope
	if implementationScopes != nil {
		implementationScope, _ = implementationScopes.ModuleScope(implementationModule)
	}
	if interfaceScopes != nil {
		interfaceScope, _ = interfaceScopes.ModuleScope(interfaceModule)
	}
	for index := range required.Parameters {
		left, right := implementation.Parameters[index], required.Parameters[index]
		if left == nil || right == nil {
			if left != right { return false }
			continue
		}
		if !sameImplementedTypeReference(left.Type, right.Type, implementationScopes, implementationModule, interfaceScopes, interfaceModule) ||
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
		return sameImplementedTypeReference(implementation.ReturnType, required.ReturnType, implementationScopes, implementationModule, interfaceScopes, interfaceModule)
	}
	return true
}

func sameImplementedTypeReference(left, right *ast.TypeReference, leftScopes *ProjectScopes, leftModule string, rightScopes *ProjectScopes, rightModule string) bool {
	if left == nil || right == nil {
		return left == right
	}
	var leftResolved, rightResolved ResolvedType
	var leftErr, rightErr error
	if leftScopes != nil {
		leftResolved, leftErr = leftScopes.ResolveTypeReference(leftModule, left)
	} else {
		leftErr = ErrUnknownType
	}
	if rightScopes != nil {
		rightResolved, rightErr = rightScopes.ResolveTypeReference(rightModule, right)
	} else {
		rightErr = ErrUnknownType
	}
	if leftErr == nil && rightErr == nil {
		return leftResolved.IdentityKey() == rightResolved.IdentityKey()
	}
	// Keep syntactic comparison for unresolved forward declarations, but do
	// not equate a resolved declaration with an unresolved spelling.
	if leftErr == nil || rightErr == nil {
		return false
	}
	return sameTypeReference(left, right)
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

func requireImplementedVariable(model *project.Project, implementation, interfaceModule *project.Module, required *ast.VariableDeclarator, implementationScopes, interfaceScopes *ProjectScopes) []source.Diagnostic {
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
		if !implementedVariableAccessorMatches(candidate, required.Type, implementationScopes, implementation.Name, interfaceScopes, interfaceModule.Name) {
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

