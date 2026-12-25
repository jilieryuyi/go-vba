package interpreter

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// importReferencedTypesUsedByProject discovers external Enum and UDT names appearing in
// module declarations and local declarations, then imports each complete
// dependency graph before any module is registered. Local declarations retain
// precedence; only names unresolved by the consumer project's own scopes are
// considered for project-reference lookup.
func importReferencedTypesUsedByProject(context *EvaluationContext, model *project.Project, analysis *semantic.ProjectAnalysis) error {
	if context == nil || model == nil || analysis == nil || analysis.References == nil || len(model.References) == 0 {
		return nil
	}
	// Use the integrated scopes from the project analysis. Rebuilding bare
	// scopes here drops the project's imported reference layer, so a local
	// value (for example "worker") can incorrectly hide a referenced Class
	// type ("Worker") during dependency discovery.
	scopes := analysis.Scopes
	if scopes == nil {
		var err error
		scopes, err = semantic.BuildProjectScopes(model)
		if err != nil {
			return err
		}
	}

	aliasesByIdentity := make(map[string]string)
	projectsByIdentity := make(map[string]*project.Project)
	for _, reference := range model.References {
		if reference.Target == nil {
			continue
		}
		identity := reference.Target.Identity()
		if _, exists := aliasesByIdentity[identity]; !exists {
			aliasesByIdentity[identity] = reference.Name
			projectsByIdentity[identity] = reference.Target
		}
	}

	seen := make(map[string]bool)
	classModulesByIdentity := make(map[string][]*ast.Module)
	classModuleNamesByIdentity := make(map[string]map[string]bool)
	analysesByIdentity := map[string]*semantic.ProjectAnalysis{model.Identity(): analysis}
	var collectClassGraph func(*project.Project, *ast.Module) error
	collectClassGraph = func(owner *project.Project, candidate *ast.Module) error {
		if owner == nil || candidate == nil || candidate.Kind != ast.ClassModule {
			return fmt.Errorf("Class dependency must belong to a loaded project and be a Class Module")
		}
		identity := owner.Identity()
		if classModuleNamesByIdentity[identity] == nil {
			classModuleNamesByIdentity[identity] = make(map[string]bool)
		}
		key := normalizeIdentifier(candidate.Name)
		if classModuleNamesByIdentity[identity][key] {
			return nil
		}
		classModuleNamesByIdentity[identity][key] = true
		projectsByIdentity[identity] = owner
		classModulesByIdentity[identity] = append(classModulesByIdentity[identity], candidate)
		for _, interfaceName := range candidate.Implements {
			if local, found := owner.FindModule(interfaceName); found && local.Syntax != nil && local.Kind == ast.ClassModule {
				if err := collectClassGraph(owner, local.Syntax); err != nil {
					return err
				}
				continue
			}
			ownerAnalysis := analysesByIdentity[identity]
			if ownerAnalysis == nil {
				var analyzeErr error
				ownerAnalysis, analyzeErr = semantic.AnalyzeProjectSemantics(owner)
				if analyzeErr != nil {
					return fmt.Errorf("analyze project %s for Implements dependency %s: %w", owner.Name, interfaceName, analyzeErr)
				}
				analysesByIdentity[identity] = ownerAnalysis
			}
			symbol, resolveErr := ownerAnalysis.References.ResolveUnqualified(interfaceName)
			if resolveErr != nil {
				return fmt.Errorf("resolve Implements dependency %s from project %s: %w", interfaceName, owner.Name, resolveErr)
			}
			if symbol == nil || symbol.Kind != semantic.ClassSymbol {
				return fmt.Errorf("Class %s implements unavailable or non-Class type %s in project %s", candidate.Name, interfaceName, owner.Name)
			}
			var target *project.Project
			for _, reference := range owner.References {
				if reference.Target != nil && reference.Target.Identity() == symbol.ProjectIdentity {
					target = reference.Target
					if aliasesByIdentity[symbol.ProjectIdentity] == "" {
						aliasesByIdentity[symbol.ProjectIdentity] = reference.Name
					}
					break
				}
			}
			if target == nil {
				return fmt.Errorf("Implements dependency %s resolves to unknown project identity %s", interfaceName, symbol.ProjectIdentity)
			}
			projectsByIdentity[symbol.ProjectIdentity] = target
			dependency, found := target.FindModule(symbol.Name)
			if !found || dependency.Syntax == nil || dependency.Kind != ast.ClassModule {
				return fmt.Errorf("Implements dependency %s has no Class Module in project %s", interfaceName, target.Name)
			}
			if err := collectClassGraph(target, dependency.Syntax); err != nil {
				return err
			}
		}
		return nil
	}
	// Local classes can implement contracts from referenced projects even when
	// no ordinary field or procedure type mentions the contract by name.
	for _, module := range model.Modules {
		if module != nil && module.Syntax != nil && module.Kind == ast.ClassModule {
			if err := collectClassGraph(model, module.Syntax); err != nil {
				return fmt.Errorf("collect Implements graph for local Class %s: %w", module.Name, err)
			}
		}
	}
	for _, module := range model.Modules {
		if module == nil || module.Syntax == nil {
			continue
		}
		var typeReferences []*ast.TypeReference
		for _, declaration := range module.Syntax.Declarations {
			typeReferences = appendDeclarationTypeReferences(typeReferences, declaration)
			if procedure, ok := declaration.(*ast.ProcedureDeclaration); ok && procedure != nil {
				typeReferences = collectStatementTypeReferences(typeReferences, procedure.Body)
			}
		}
		typeReferences = collectStatementTypeReferences(typeReferences, module.Syntax.Body)

		for _, typeReference := range typeReferences {
			if typeReference == nil || typeReference.IsObject || typeReference.IsVariant {
				continue
			}
			name := strings.TrimSpace(typeReference.Name)
			key := normalizeIdentifier(name)
			if key == "" {
				continue
			}

			var symbol *semantic.Symbol
			var qualifiedTarget *project.Project
			alias := ""
			if len(typeReference.ProjectAliases) > 0 {
				resolved, resolveErr := analysis.References.ResolveQualifiedTypeReference(typeReference)
				if resolveErr != nil {
					return fmt.Errorf("resolve qualified referenced type %s used by module %s: %w", name, module.Name, resolveErr)
				}
				symbol = resolved.Symbol
				qualifiedTarget, resolveErr = analysis.References.ReferencedProjectPath(typeReference.ProjectAliases)
				if resolveErr != nil {
					return fmt.Errorf("resolve qualified referenced project for type %s: %w", name, resolveErr)
				}
				alias = strings.Join(typeReference.ProjectAliases, ".")
			} else {
				localType, localErr := scopes.ResolveTypeReference(module.Name, typeReference)
				if localErr == nil && localType.Kind != semantic.InvalidType && localType.ProjectIdentity == model.Identity() {
					continue
				}
				if localErr != nil && !errors.Is(localErr, semantic.ErrUnknownType) {
					// A referenced Class name can be visible as a project member
					// without being accepted by ResolveTypeReference's local type
					// scope. Resolve it through the reference export table before
					// treating the local diagnostic as fatal.
					resolvedSymbol, resolveErr := analysis.References.ResolveUnqualified(name)
					if resolveErr != nil {
						return fmt.Errorf("resolve referenced type %s used by module %s: %w", name, module.Name, resolveErr)
					}
					symbol = resolvedSymbol
					if symbol == nil || symbol.Kind != semantic.ClassSymbol {
						return fmt.Errorf("resolve local type %s in module %s: %w", name, module.Name, localErr)
					}
				} else {
					resolvedSymbol, resolveErr := analysis.References.ResolveUnqualified(name)
					if resolveErr != nil {
						return fmt.Errorf("resolve referenced type %s used by module %s: %w", name, module.Name, resolveErr)
					}
					symbol = resolvedSymbol
				}
				if symbol != nil {
					alias = aliasesByIdentity[symbol.ProjectIdentity]
				}
			}
			if symbol == nil {
				continue
			}
			if qualifiedTarget != nil {
				projectsByIdentity[symbol.ProjectIdentity] = qualifiedTarget
				if aliasesByIdentity[symbol.ProjectIdentity] == "" {
					aliasesByIdentity[symbol.ProjectIdentity] = alias
				}
			}
			dependencyKey := symbol.ProjectIdentity + "." + fmt.Sprintf("%d", symbol.Kind) + "." + key
			if seen[dependencyKey] {
				continue
			}
			switch symbol.Kind {
			case semantic.EnumSymbol:
				target := projectsByIdentity[symbol.ProjectIdentity]
				if target == nil {
					return fmt.Errorf("referenced Enum %s is exported by an unknown project identity %s", name, symbol.ProjectIdentity)
				}
				var ownerModule *ast.Module
				for _, candidate := range target.Modules {
					if candidate != nil && candidate.Syntax != nil && strings.EqualFold(candidate.Name, symbol.ModuleName) {
						ownerModule = candidate.Syntax
						break
					}
				}
				if ownerModule == nil {
					return fmt.Errorf("referenced Enum %s has no owning module %s in project %s", name, symbol.ModuleName, target.Name)
				}
				resolved := semantic.ResolvedType{
					Name: symbol.Name, Kind: semantic.EnumType, Symbol: symbol,
					ProjectIdentity: symbol.ProjectIdentity, ModuleName: symbol.ModuleName,
				}
				if err := context.ImportReferencedEnum(resolved, ownerModule); err != nil {
					return fmt.Errorf("auto-import referenced Enum %s from %s.%s: %w", name, alias, symbol.ModuleName, err)
				}
				seen[dependencyKey] = true
			case semantic.UserTypeSymbol:
				if alias == "" {
					return fmt.Errorf("referenced UDT %s is exported by an unknown project identity %s", name, symbol.ProjectIdentity)
				}
				if len(typeReference.ProjectAliases) > 0 {
					if err := context.ImportReferencedUserTypeGraphPathFromResolver(analysis.References, typeReference.ProjectAliases, symbol.ModuleName, symbol.Name); err != nil {
						return fmt.Errorf("auto-import referenced UDT %s from %s.%s: %w", name, alias, symbol.ModuleName, err)
					}
				} else if err := context.ImportReferencedUserTypeGraphFromResolver(analysis.References, alias, symbol.ModuleName, symbol.Name); err != nil {
					return fmt.Errorf("auto-import referenced UDT %s from %s.%s: %w", name, alias, symbol.ModuleName, err)
				}
				seen[dependencyKey] = true
			case semantic.ClassSymbol:
				target := projectsByIdentity[symbol.ProjectIdentity]
				if target == nil {
					return fmt.Errorf("referenced Class %s is exported by an unknown project identity %s", name, symbol.ProjectIdentity)
				}
				classModule, ok := target.FindModule(symbol.Name)
				if !ok || classModule.Syntax == nil || classModule.Kind != ast.ClassModule {
					return fmt.Errorf("referenced Class %s has no Class Module in project %s", name, target.Name)
				}
				if err := collectClassGraph(target, classModule.Syntax); err != nil {
					return fmt.Errorf("collect Implements graph for referenced Class %s: %w", name, err)
				}
				seen[dependencyKey] = true
			}
		}
	}

	// A referenced Class can itself expose fields, parameters, return values,
	// or local declarations typed by another referenced project. Walk the
	// discovered Class graph before registering any Class so all dependent
	// Enum/UDT/Class runtime declarations are available during validation.
	processedClasses := make(map[string]bool)
	for {
		progress := false
		identitiesToScan := make([]string, 0, len(classModulesByIdentity))
		for identity := range classModulesByIdentity {
			identitiesToScan = append(identitiesToScan, identity)
		}
		sort.Strings(identitiesToScan)
		for _, identity := range identitiesToScan {
			sourceProject := projectsByIdentity[identity]
			if sourceProject == nil {
				continue
			}
			sourceAnalysis := analysesByIdentity[identity]
			if sourceAnalysis == nil {
				var analysisErr error
				sourceAnalysis, analysisErr = semantic.AnalyzeProjectSemantics(sourceProject)
				if analysisErr != nil {
					return fmt.Errorf("analyze referenced project %s while resolving Class dependencies: %w", sourceProject.Name, analysisErr)
				}
				analysesByIdentity[identity] = sourceAnalysis
			}
			for _, classModule := range classModulesByIdentity[identity] {
				classKey := identity + "." + normalizeIdentifier(classModule.Name)
				if processedClasses[classKey] {
					continue
				}
				processedClasses[classKey] = true
				progress = true
				var references []*ast.TypeReference
				for _, declaration := range classModule.Declarations {
					references = appendDeclarationTypeReferences(references, declaration)
					if procedure, ok := declaration.(*ast.ProcedureDeclaration); ok && procedure != nil {
						references = collectStatementTypeReferences(references, procedure.Body)
					}
				}
				references = collectStatementTypeReferences(references, classModule.Body)
				for _, typeReference := range references {
					if typeReference == nil || typeReference.IsObject || typeReference.IsVariant {
						continue
					}
					typeName := strings.TrimSpace(typeReference.Name)
					typeKey := normalizeIdentifier(typeName)
					if typeKey == "" {
						continue
					}
					var symbol *semantic.Symbol
					localType, localErr := sourceAnalysis.Scopes.ResolveTypeReference(classModule.Name, typeReference)
					if localErr == nil && localType.Kind != semantic.InvalidType && localType.ProjectIdentity == sourceProject.Identity() {
						switch localType.Kind {
						case semantic.EnumType:
							if identity == model.Identity() {
								continue // Local declarations are registered with their owning project below.
							}
							var ownerModule *ast.Module
							for _, candidate := range sourceProject.Modules {
								if candidate != nil && candidate.Syntax != nil && strings.EqualFold(candidate.Name, localType.ModuleName) {
									ownerModule = candidate.Syntax
									break
								}
							}
							if ownerModule == nil {
								return fmt.Errorf("local Class dependency Enum %s has no owner module %s in project %s", typeName, localType.ModuleName, sourceProject.Name)
							}
							if err := context.ImportReferencedEnum(localType, ownerModule); err != nil {
								return fmt.Errorf("import Class-local Enum dependency %s from %s: %w", typeName, sourceProject.Name, err)
							}
						case semantic.UserDefinedType:
							if identity == model.Identity() {
								continue // Do not import a local UDT ahead of its own module registration.
							}
							alias := aliasesByIdentity[identity]
							if alias != "" {
								if err := context.ImportReferencedUserTypeGraphFromResolver(analysis.References, alias, localType.ModuleName, localType.Name); err != nil {
									return fmt.Errorf("import Class-local UDT dependency %s from %s: %w", typeName, sourceProject.Name, err)
								}
							} else if err := context.ImportReferencedUserType(localType); err != nil {
								return fmt.Errorf("import transitive Class-local UDT dependency %s from %s: %w", typeName, sourceProject.Name, err)
							}
						case semantic.ClassInstanceType:
							dependencyModule, found := sourceProject.FindModule(localType.Name)
							if !found || dependencyModule.Syntax == nil || dependencyModule.Kind != ast.ClassModule {
								return fmt.Errorf("local Class dependency %s has no Class Module in project %s", typeName, sourceProject.Name)
							}
							if classModuleNamesByIdentity[identity] == nil {
								classModuleNamesByIdentity[identity] = make(map[string]bool)
							}
							var collectLocalClass func(*ast.Module) error
							collectLocalClass = func(candidate *ast.Module) error {
								if candidate == nil || candidate.Kind != ast.ClassModule {
									return fmt.Errorf("local Class dependency is not a Class Module")
								}
								candidateKey := normalizeIdentifier(candidate.Name)
								if classModuleNamesByIdentity[identity][candidateKey] {
									return nil
								}
								classModuleNamesByIdentity[identity][candidateKey] = true
								classModulesByIdentity[identity] = append(classModulesByIdentity[identity], candidate)
								for _, interfaceName := range candidate.Implements {
									interfaceModule, ok := sourceProject.FindModule(interfaceName)
									if !ok || interfaceModule.Syntax == nil || interfaceModule.Kind != ast.ClassModule {
										return fmt.Errorf("Class %s implements missing Class %s in project %s", candidate.Name, interfaceName, sourceProject.Name)
									}
									if err := collectLocalClass(interfaceModule.Syntax); err != nil {
										return err
									}
								}
								return nil
							}
							if err := collectLocalClass(dependencyModule.Syntax); err != nil {
								return err
							}
						}
						continue
					} else if localErr != nil && !errors.Is(localErr, semantic.ErrUnknownType) {
						// Referenced Class declarations may be exported through the
						// project resolver even when the local type scope reports a
						// non-type name diagnostic.
						resolvedSymbol, resolveErr := sourceAnalysis.References.ResolveUnqualified(typeName)
						if resolveErr != nil {
							return fmt.Errorf("resolve referenced Class dependency %s from %s.%s: %w", typeName, sourceProject.Name, classModule.Name, resolveErr)
						}
						symbol = resolvedSymbol
						if symbol == nil || symbol.Kind != semantic.ClassSymbol {
							return fmt.Errorf("resolve local Class dependency %s in %s.%s: %w", typeName, sourceProject.Name, classModule.Name, localErr)
						}
					} else if localErr == nil && localType.Kind != semantic.InvalidType {
						// ResolveTypeReference can return an imported declaration from
						// this project's reference scope. Preserve that exact symbol
						// rather than resolving the name against a different project.
						symbol = localType.Symbol
					}
					if symbol == nil {
						var resolveErr error
						symbol, resolveErr = sourceAnalysis.References.ResolveUnqualified(typeName)
						if resolveErr != nil {
							return fmt.Errorf("resolve referenced Class dependency %s from %s.%s: %w", typeName, sourceProject.Name, classModule.Name, resolveErr)
						}
					}
					if symbol == nil {
						continue
					}
					dependencyIdentity := symbol.ProjectIdentity + "." + fmt.Sprintf("%d", symbol.Kind) + "." + typeKey
					if seen[dependencyIdentity] {
						continue
					}
					dependencyAlias := ""
					for _, reference := range sourceProject.References {
						if reference.Target != nil && reference.Target.Identity() == symbol.ProjectIdentity {
							dependencyAlias = reference.Name
							break
						}
					}
					switch symbol.Kind {
					case semantic.EnumSymbol:
						target := projectsByIdentity[symbol.ProjectIdentity]
						if target == nil {
							for _, reference := range sourceProject.References {
								if reference.Target != nil && reference.Target.Identity() == symbol.ProjectIdentity {
									target = reference.Target
									projectsByIdentity[symbol.ProjectIdentity] = target
									aliasesByIdentity[symbol.ProjectIdentity] = reference.Name
									break
								}
							}
						}
						if target == nil {
							return fmt.Errorf("referenced Enum %s is exported by unknown project identity %s", typeName, symbol.ProjectIdentity)
						}
						var ownerModule *ast.Module
						for _, candidate := range target.Modules {
							if candidate != nil && candidate.Syntax != nil && strings.EqualFold(candidate.Name, symbol.ModuleName) {
								ownerModule = candidate.Syntax
								break
							}
						}
						if ownerModule == nil {
							return fmt.Errorf("referenced Enum %s has no owner module %s in project %s", typeName, symbol.ModuleName, target.Name)
						}
						resolved := semantic.ResolvedType{Name: symbol.Name, Kind: semantic.EnumType, Symbol: symbol, ProjectIdentity: symbol.ProjectIdentity, ModuleName: symbol.ModuleName}
						if err := context.ImportReferencedEnum(resolved, ownerModule); err != nil {
							return fmt.Errorf("auto-import Class dependency Enum %s: %w", typeName, err)
						}
						seen[dependencyIdentity] = true
					case semantic.UserTypeSymbol:
						if dependencyAlias == "" {
							return fmt.Errorf("referenced UDT %s has no project reference alias", typeName)
						}
						if err := context.ImportReferencedUserTypeGraphFromResolver(sourceAnalysis.References, dependencyAlias, symbol.ModuleName, symbol.Name); err != nil {
							return fmt.Errorf("auto-import Class dependency UDT %s: %w", typeName, err)
						}
						seen[dependencyIdentity] = true
					case semantic.ClassSymbol:
						target := projectsByIdentity[symbol.ProjectIdentity]
						if target == nil {
							for _, reference := range sourceProject.References {
								if reference.Target != nil && reference.Target.Identity() == symbol.ProjectIdentity {
									target = reference.Target
									projectsByIdentity[symbol.ProjectIdentity] = target
									aliasesByIdentity[symbol.ProjectIdentity] = reference.Name
									break
								}
							}
						}
						if target == nil {
							return fmt.Errorf("referenced Class %s is exported by unknown project identity %s", typeName, symbol.ProjectIdentity)
						}
						dependency, found := target.FindModule(symbol.Name)
						if !found || dependency.Syntax == nil || dependency.Kind != ast.ClassModule {
							return fmt.Errorf("referenced Class %s has no Class Module in project %s", typeName, target.Name)
						}
						if err := collectClassGraph(target, dependency.Syntax); err != nil {
							return fmt.Errorf("collect Implements graph for Class dependency %s: %w", typeName, err)
						}
						seen[dependencyIdentity] = true
					}
				}
			}
		}
		if !progress {
			break
		}
	}

	var orderedClassModules []*ast.Module
	classIdentities := make(map[*ast.Module]string)
	identities := make([]string, 0, len(classModulesByIdentity))
	for identity := range classModulesByIdentity {
		identities = append(identities, identity)
	}
	sort.Strings(identities)
	for _, identity := range identities {
		if identity == model.Identity() {
			continue // Local Class Modules are registered by project bootstrap.
		}
		modules := append([]*ast.Module(nil), classModulesByIdentity[identity]...)
		sort.Slice(modules, func(i, j int) bool {
			return normalizeIdentifier(modules[i].Name) < normalizeIdentifier(modules[j].Name)
		})
		for _, classModule := range modules {
			orderedClassModules = append(orderedClassModules, classModule)
			classIdentities[classModule] = identity
		}
	}
	if len(orderedClassModules) > 0 {
		if err := context.registerClassModulesWithIdentities(orderedClassModules, classIdentities); err != nil {
			return fmt.Errorf("auto-register referenced Class dependency graph: %w", err)
		}
	}
	return nil
}

func appendDeclarationTypeReferences(out []*ast.TypeReference, declaration ast.Declaration) []*ast.TypeReference {
	add := func(reference *ast.TypeReference) {
		if reference != nil {
			out = append(out, reference)
		}
	}
	addParameters := func(parameters []*ast.Parameter) {
		for _, parameter := range parameters {
			if parameter != nil {
				add(parameter.Type)
			}
		}
	}
	switch node := declaration.(type) {
	case *ast.VariableDeclaration:
		for _, variable := range node.Variables {
			if variable != nil {
				add(variable.Type)
			}
		}
	case *ast.ConstantDeclaration:
		add(node.Type)
	case *ast.ProcedureDeclaration:
		add(node.ReturnType)
		addParameters(node.Parameters)
	case *ast.UserTypeDeclaration:
		for _, field := range node.Fields {
			if field != nil {
				add(field.Type)
			}
		}
	case *ast.EventDeclaration:
		addParameters(node.Parameters)
	case *ast.ExternalDeclaration:
		addParameters(node.Parameters)
		add(node.ReturnType)
	}
	return out
}

func collectNewExpressionTypeReferences(out []*ast.TypeReference, expression ast.Expression) []*ast.TypeReference {
	if expression == nil {
		return out
	}
	switch node := expression.(type) {
	case *ast.NewExpression:
		parts := strings.Split(strings.TrimSpace(node.TypeName), ".")
		if len(parts) >= 2 {
			className := strings.TrimSpace(parts[len(parts)-1])
			aliases := make([]string, 0, len(parts)-1)
			for _, part := range parts[:len(parts)-1] {
				aliases = append(aliases, strings.TrimSpace(part))
			}
			if className != "" {
				out = append(out, &ast.TypeReference{
					Name: className, ModuleName: className, ProjectAliases: aliases,
				})
			}
		}
	case *ast.ParenthesizedExpression:
		out = collectNewExpressionTypeReferences(out, node.Inner)
	case *ast.UnaryExpression:
		out = collectNewExpressionTypeReferences(out, node.Operand)
	case *ast.BinaryExpression:
		out = collectNewExpressionTypeReferences(out, node.Left)
		out = collectNewExpressionTypeReferences(out, node.Right)
	case *ast.MemberExpression:
		out = collectNewExpressionTypeReferences(out, node.Receiver)
	case *ast.IndexExpression:
		out = collectNewExpressionTypeReferences(out, node.Target)
		for _, index := range node.Indices {
			out = collectNewExpressionTypeReferences(out, index)
		}
	case *ast.CallExpression:
		out = collectNewExpressionTypeReferences(out, node.Callee)
		for _, argument := range node.Arguments {
			if argument != nil {
				out = collectNewExpressionTypeReferences(out, argument.Value)
			}
		}
	}
	return out
}

func collectStatementTypeReferences(out []*ast.TypeReference, statements []ast.Statement) []*ast.TypeReference {
	for _, statement := range statements {
		switch node := statement.(type) {
		case *ast.ExpressionStatement:
			if node != nil {
				out = collectNewExpressionTypeReferences(out, node.Expression)
			}
		case *ast.AssignmentStatement:
			if node != nil {
				out = collectNewExpressionTypeReferences(out, node.Target)
				out = collectNewExpressionTypeReferences(out, node.Value)
			}
		case *ast.RandomizeStatement:
			if node != nil {
				out = collectNewExpressionTypeReferences(out, node.Seed)
			}
		case *ast.LocalDeclarationStatement:
			if node != nil {
				out = appendDeclarationTypeReferences(out, node.Declaration)
			}
		case *ast.BlockStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Statements)
			}
		case *ast.IfStatement:
			if node == nil {
				continue
			}
			for _, branch := range node.Branches {
				if branch != nil {
					out = collectStatementTypeReferences(out, branch.Body)
				}
			}
			out = collectStatementTypeReferences(out, node.ElseBody)
		case *ast.ForStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Body)
			}
		case *ast.ForEachStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Body)
			}
		case *ast.DoStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Body)
			}
		case *ast.WhileStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Body)
			}
		case *ast.SelectStatement:
			if node == nil {
				continue
			}
			for _, clause := range node.Cases {
				if clause != nil {
					out = collectStatementTypeReferences(out, clause.Body)
				}
			}
		case *ast.WithStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Body)
			}
		}
	}
	return out
}
