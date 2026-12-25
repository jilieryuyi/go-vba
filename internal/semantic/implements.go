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

// DiagnoseImplementsDirectives validates the static constraints of
// MS-VBAL §5.2.4.2, including interfaces exported by loaded referenced projects.
func DiagnoseImplementsDirectives(model *project.Project) []source.Diagnostic {
	if model == nil {
		return nil
	}
	var diagnostics []source.Diagnostic
	implementationContext, resolverErr := buildImplementsProjectContext(model)
	var projectResolver *ProjectReferenceResolver
	if implementationContext != nil {
		projectResolver = implementationContext.references
	}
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
			prefixes = append(prefixes, interfacePrefix{name: unqualifiedName, prefix: "_" + unqualifiedName + "_"})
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
				if !ok && resolverErr == nil && projectResolver != nil {
					// Unqualified Implements names may resolve through a loaded
					// project reference. Preserve local-project precedence, then
					// validate the referenced export as a Class Module.
					if symbol, resolveErr := projectResolver.ResolveUnqualified(targetName); resolveErr == nil &&
						symbol != nil && symbol.Kind == ClassSymbol {
						for _, reference := range model.References {
							if reference.Target == nil || reference.Target.Identity() != symbol.ProjectIdentity {
								continue
							}
							if referenced, found := reference.Target.FindModule(symbol.ModuleName); found &&
								referenced != nil && referenced.Syntax != nil && referenced.Kind == ast.ClassModule {
								target, targetProject, ok = referenced, reference.Target, true
							}
							break
						}
					}
				}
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
			targetContext, _ := buildImplementsProjectContext(targetProject)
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
					diagnostics = append(diagnostics, requireImplementedMethod(implementation, target, member, implementationContext, targetContext)...)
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
					diagnostics = append(diagnostics, requireImplementedVariable(implementation, target, variable, implementationContext, targetContext)...)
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



type implementsProjectContext struct {
	scopes     *ProjectScopes
	references *ProjectReferenceResolver
}

func buildImplementsProjectContext(model *project.Project) (*implementsProjectContext, error) {
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		return nil, err
	}
	references, err := BuildProjectReferenceResolver(model)
	if err != nil {
		return nil, err
	}
	referenceScope := NewScope("project reference aliases", ProjectScope, scopes.TypeLibraries)
	for _, reference := range model.References {
		if strings.TrimSpace(reference.Name) == "" {
			continue
		}
		if err := referenceScope.Declare(projectReferenceAliasSymbol(reference.Name)); err != nil {
			return nil, err
		}
	}
	importScope := references.importScope(referenceScope)
	if scopes.ProjectMembers != nil {
		// Preserve VBA name precedence: module-local declarations, exported
		// project members, project-wide declarations (including class types),
		// referenced-project exports, reference aliases, external type-library
		// declarations, then built-ins. The owning project's class type must
		// not be shadowed by a same-named class exported by a reference.
		scopes.ProjectMembers.Parent = scopes.Project
		scopes.Project.Parent = importScope
		importScope.Parent = referenceScope
		referenceScope.Parent = scopes.TypeLibraries
		scopes.TypeLibraries.Parent = scopes.Builtins
	}
	for _, module := range model.Modules {
		if module == nil {
			continue
		}
		if moduleScope, ok := scopes.ModuleScope(module.Name); ok {
			moduleScope.Parent = scopes.ProjectMembers
		}
	}
	scopes.bindDeclaredTypesWithReferences(references)
	return &implementsProjectContext{scopes: scopes, references: references}, nil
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

func implementedMemberNameMatches(candidate, expected string) bool {
	candidateName, expectedName := normalizeName(candidate), normalizeName(expected)
	if candidateName == expectedName {
		return true
	}
	// Source declarations commonly omit the implementation-prefix marker
	// when constructed through the AST API, while parsed declarations retain
	// it as part of the identifier. Treat exactly one leading marker as
	// equivalent; the interface and member portions must still match fully.
	return strings.TrimPrefix(candidateName, "_") == strings.TrimPrefix(expectedName, "_")
}

func requireImplementedMethod(implementation, interfaceModule *project.Module, required *ast.ProcedureDeclaration, implementationContext, interfaceContext *implementsProjectContext) []source.Diagnostic {
	if implementation == nil || implementation.Syntax == nil || required == nil || interfaceModule == nil {
		return nil
	}
	name := "_" + interfaceModule.Name + "_" + required.Name
	for _, declaration := range implementation.Syntax.Declarations {
		candidate, ok := declaration.(*ast.ProcedureDeclaration)
		if !ok || candidate == nil || !implementedMemberNameMatches(candidate.Name, name) {
			continue
		}
		if candidate.Kind == required.Kind &&
			sameImplementedProcedureSignature(candidate, required, implementationContext, interfaceContext, implementation.Name, interfaceModule.Name) {
			return nil
		}
		return []source.Diagnostic{{
			Code: diagSEM048, Severity: source.SeverityError,
			Message: fmt.Sprintf("implemented member %q has a signature that does not match interface member %q", candidate.Name, required.Name),
			Span: candidate.GetSpan(),
		}}
	}
	return []source.Diagnostic{{
		Code: diagSEM047, Severity: source.SeverityError,
		Message: fmt.Sprintf("class %q is missing implemented member %q for interface %q", implementation.Name, name, interfaceModule.Name),
		Span: required.GetSpan(),
	}}
}



func implementedVariableAccessorMatches(accessor *ast.ProcedureDeclaration, variableType *ast.TypeReference, implementationContext *implementsProjectContext, implementationModule string, interfaceContext *implementsProjectContext, interfaceModule string) bool {
	if accessor == nil {
		return false
	}
	switch accessor.Kind {
	case ast.PropertyGetProcedure:
		return len(accessor.Parameters) == 0 && sameImplementedTypeReference(accessor.ReturnType, variableType, implementationContext, implementationModule, interfaceContext, interfaceModule)
	case ast.PropertyLetProcedure, ast.PropertySetProcedure:
		return len(accessor.Parameters) == 1 && accessor.Parameters[0] != nil &&
			!accessor.Parameters[0].Optional && !accessor.Parameters[0].ParamArray &&
			!accessor.Parameters[0].IsArray && len(accessor.Parameters[0].Dimensions) == 0 &&
			sameImplementedTypeReference(accessor.Parameters[0].Type, variableType, implementationContext, implementationModule, interfaceContext, interfaceModule)
	default:
		return false
	}
}

func sameImplementedProcedureSignature(implementation, required *ast.ProcedureDeclaration, implementationContext, interfaceContext *implementsProjectContext, implementationModule, interfaceModule string) bool {
	if implementation == nil || required == nil || len(implementation.Parameters) != len(required.Parameters) {
		return false
	}
	var implementationScope, interfaceScope *Scope
	if implementationContext != nil && implementationContext.scopes != nil {
		implementationScope, _ = implementationContext.scopes.ModuleScope(implementationModule)
	}
	if interfaceContext != nil && interfaceContext.scopes != nil {
		interfaceScope, _ = interfaceContext.scopes.ModuleScope(interfaceModule)
	}
	for index := range required.Parameters {
		left, right := implementation.Parameters[index], required.Parameters[index]
		if left == nil || right == nil {
			if left != right { return false }
			continue
		}
		if !sameImplementedTypeReference(left.Type, right.Type, implementationContext, implementationModule, interfaceContext, interfaceModule) ||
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
		return sameImplementedTypeReference(implementation.ReturnType, required.ReturnType, implementationContext, implementationModule, interfaceContext, interfaceModule)
	}
	return true
}

func resolveImplementsType(context *implementsProjectContext, moduleName string, reference *ast.TypeReference) (ResolvedType, error) {
	if context == nil || context.scopes == nil {
		return ResolvedType{}, ErrUnknownType
	}
	if len(reference.ProjectAliases) > 0 {
		if context.references == nil {
			return ResolvedType{}, ErrUnknownProjectReference
		}
		return context.references.ResolveQualifiedTypeReference(reference)
	}
	return context.scopes.ResolveTypeReference(moduleName, reference)
}

func sameImplementedTypeReference(left, right *ast.TypeReference, leftContext *implementsProjectContext, leftModule string, rightContext *implementsProjectContext, rightModule string) bool {
	if left == nil || right == nil {
		return left == right
	}
	leftResolved, leftErr := resolveImplementsType(leftContext, leftModule, left)
	rightResolved, rightErr := resolveImplementsType(rightContext, rightModule, right)
	if leftErr == nil && rightErr == nil {
		return leftResolved.IdentityKey() == rightResolved.IdentityKey()
	}
	// If either side cannot be resolved, its declaration identity is
	// unknown. Matching spellings alone are insufficient for conformance.
	return false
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

func requireImplementedVariable(implementation, interfaceModule *project.Module, required *ast.VariableDeclarator, implementationContext, interfaceContext *implementsProjectContext) []source.Diagnostic {
	if implementation == nil || implementation.Syntax == nil || required == nil {
		return nil
	}
	base := "_" + interfaceModule.Name + "_" + required.Name
	needGet, needLet, needSet := true, false, false
	if required.Type == nil || required.Type.IsVariant || normalizeName(required.Type.Name) == "variant" {
		needLet, needSet = true, true
	} else if required.Type.IsObject || normalizeName(required.Type.Name) == "object" {
		needSet = true
	} else if required.Type.Name != "" {
		// Only a resolved class-instance type requires Get/Set. Intrinsic,
		// Enum, and UDT value types require Get/Let, including qualified types
		// declared by a referenced project.
		resolved, resolveErr := resolveImplementsType(interfaceContext, interfaceModule.Name, required.Type)
		if resolveErr == nil && resolved.Kind == ClassInstanceType {
			needSet = true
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
		if !ok || candidate == nil || !implementedMemberNameMatches(candidate.Name, base) {
			continue
		}
		found[candidate.Kind] = true
		if !implementedVariableAccessorMatches(candidate, required.Type, implementationContext, implementation.Name, interfaceContext, interfaceModule.Name) {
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
				Message: fmt.Sprintf("class %q is missing %s %q for interface variable %q", implementation.Name, kindName, "_"+interfaceModule.Name+"_"+required.Name, required.Name),
				Span: required.GetSpan(),
			})
		}
	}
	return diagnostics
}

