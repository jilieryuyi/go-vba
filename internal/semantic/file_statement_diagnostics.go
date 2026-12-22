package semantic

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

const (
	diagnosticGetTargetNotVariable = "SEM030"
	diagnosticGetTargetForbiddenType = "SEM031"
)

// DiagnoseGetFileTargets enforces the MS-VBAL §5.4.5.12 declaration-type
// restriction for statically classifiable variable, array-element, and UDT/class
// data-field targets. Property accessors are not variable targets; dynamic dispatch
// and late-bound members remain unresolved.
func DiagnoseGetFileTargets(moduleName string, statements []ast.Statement, scope *Scope, scopes *ProjectScopes, references *ProjectReferenceResolver) []source.Diagnostic {
	if scope == nil || scopes == nil {
		return nil
	}
	var diagnostics []source.Diagnostic
	var withReceivers []ast.Expression
	var visit func([]ast.Statement)
	visit = func(items []ast.Statement) {
		for _, statement := range items {
			switch node := statement.(type) {
			case *ast.GetFileStatement:
				target := node.Target
				if len(withReceivers) > 0 {
					target = bindWithRelativeGetTarget(target, withReceivers[len(withReceivers)-1])
				}
				targetType, variableTarget, known := resolveGetTargetExpression(target, moduleName, scope, scopes, references)
				if !known {
					continue // The receiver or member requires unresolved dynamic binding.
				}
				targetSpan := node.Target.GetSpan()
				if !variableTarget {
					diagnostics = append(diagnostics, source.Diagnostic{
						Code: diagnosticGetTargetNotVariable, Severity: source.SeverityError,
						Message: "Get target must be classified as a variable",
						Span: targetSpan,
					})
					continue
				}
				if getTargetTypeForbidden(targetType, scopes, references, make(map[string]bool)) {
					diagnostics = append(diagnostics, source.Diagnostic{
						Code: diagnosticGetTargetForbiddenType, Severity: source.SeverityError,
						Message: fmt.Sprintf("Get target cannot have declared type %s, Object, a named class, or a UDT recursively containing either", targetType.Name),
						Span: targetSpan,
					})
				}
			case *ast.BlockStatement:
				if node != nil {
					visit(node.Statements)
				}
			case *ast.IfStatement:
				if node != nil {
					for _, branch := range node.Branches {
						if branch != nil {
							visit(branch.Body)
						}
					}
					visit(node.ElseBody)
				}
			case *ast.ForStatement:
				if node != nil {
					visit(node.Body)
				}
			case *ast.ForEachStatement:
				if node != nil {
					visit(node.Body)
				}
			case *ast.DoStatement:
				if node != nil {
					visit(node.Body)
				}
			case *ast.WhileStatement:
				if node != nil {
					visit(node.Body)
				}
			case *ast.SelectStatement:
				if node != nil {
					for _, clause := range node.Cases {
						if clause != nil {
							visit(clause.Body)
						}
					}
				}
			case *ast.WithStatement:
				if node != nil {
					receiver := node.Receiver
					if len(withReceivers) > 0 {
						receiver = bindWithRelativeGetTarget(receiver, withReceivers[len(withReceivers)-1])
					}
					withReceivers = append(withReceivers, receiver)
					visit(node.Body)
					withReceivers = withReceivers[:len(withReceivers)-1]
				}
			}
		}
	}
	visit(statements)
	return diagnostics
}


// bindWithRelativeGetTarget substitutes the nearest With receiver for a
// leading-dot member while preserving the original AST. Nested member and
// index expressions are copied only along the path that contains that member.
func bindWithRelativeGetTarget(expression, receiver ast.Expression) ast.Expression {
	switch node := expression.(type) {
	case *ast.MemberExpression:
		if node.Receiver == nil {
			// Each implicit member access is a distinct lexical reference to
			// the With receiver. Clone its expression nodes so ResolveStatements'
			// per-node de-duplication does not collapse separate occurrences.
			return &ast.MemberExpression{NodeBase: node.NodeBase, Receiver: cloneWithReceiverExpression(receiver), Name: node.Name}
		}
		bound := bindWithRelativeGetTarget(node.Receiver, receiver)
		if bound == node.Receiver {
			return expression
		}
		return &ast.MemberExpression{NodeBase: node.NodeBase, Receiver: bound, Name: node.Name}
	case *ast.IndexExpression:
		target := bindWithRelativeGetTarget(node.Target, receiver)
		indices := make([]ast.Expression, len(node.Indices))
		changed := target != node.Target
		for i, index := range node.Indices {
			indices[i] = bindWithRelativeGetTarget(index, receiver)
			changed = changed || indices[i] != index
		}
		if !changed {
			return expression
		}
		return &ast.IndexExpression{NodeBase: node.NodeBase, Target: target, Indices: indices}
	case *ast.ParenthesizedExpression:
		inner := bindWithRelativeGetTarget(node.Inner, receiver)
		if inner == node.Inner {
			return expression
		}
		return &ast.ParenthesizedExpression{NodeBase: node.NodeBase, Inner: inner}
	case *ast.UnaryExpression:
		operand := bindWithRelativeGetTarget(node.Operand, receiver)
		if operand == node.Operand {
			return expression
		}
		return &ast.UnaryExpression{NodeBase: node.NodeBase, Operator: node.Operator, Operand: operand}
	case *ast.BinaryExpression:
		left := bindWithRelativeGetTarget(node.Left, receiver)
		right := bindWithRelativeGetTarget(node.Right, receiver)
		if left == node.Left && right == node.Right {
			return expression
		}
		return &ast.BinaryExpression{NodeBase: node.NodeBase, Left: left, Operator: node.Operator, Right: right}
	case *ast.CallExpression:
		callee := bindWithRelativeGetTarget(node.Callee, receiver)
		args := make([]*ast.Argument, len(node.Arguments))
		changed := callee != node.Callee
		for i, arg := range node.Arguments {
			if arg == nil {
				continue
			}
			value := bindWithRelativeGetTarget(arg.Value, receiver)
			if value == arg.Value {
				args[i] = arg
				continue
			}
			copy := *arg
			copy.Value = value
			args[i] = &copy
			changed = true
		}
		if !changed {
			return expression
		}
		for i, arg := range node.Arguments {
			if args[i] == nil {
				args[i] = arg
			}
		}
		return &ast.CallExpression{NodeBase: node.NodeBase, Callee: callee, Arguments: args}
	case *ast.CaseTestExpression:
		value := bindWithRelativeGetTarget(node.Value, receiver)
		upper := bindWithRelativeGetTarget(node.Upper, receiver)
		if value == node.Value && upper == node.Upper {
			return expression
		}
		return &ast.CaseTestExpression{NodeBase: node.NodeBase, Kind: node.Kind, Value: value, Upper: upper, Operator: node.Operator}
	default:
		return expression
	}
}


// cloneWithReceiverExpression creates fresh AST node identities for a
// receiver inserted into an implicit With member. The expression is read-only
// input to lexical resolution; copying nodes preserves source spans and all
// expression metadata while allowing each implicit access to be counted.
func cloneWithReceiverExpression(expression ast.Expression) ast.Expression {
	switch node := expression.(type) {
	case *ast.IdentifierExpression:
		copy := *node
		return &copy
	case *ast.MemberExpression:
		copy := *node
		copy.Receiver = cloneWithReceiverExpression(node.Receiver)
		return &copy
	case *ast.IndexExpression:
		copy := *node
		copy.Target = cloneWithReceiverExpression(node.Target)
		copy.Indices = make([]ast.Expression, len(node.Indices))
		for i, index := range node.Indices {
			copy.Indices[i] = cloneWithReceiverExpression(index)
		}
		return &copy
	case *ast.ParenthesizedExpression:
		copy := *node
		copy.Inner = cloneWithReceiverExpression(node.Inner)
		return &copy
	case *ast.UnaryExpression:
		copy := *node
		copy.Operand = cloneWithReceiverExpression(node.Operand)
		return &copy
	case *ast.BinaryExpression:
		copy := *node
		copy.Left = cloneWithReceiverExpression(node.Left)
		copy.Right = cloneWithReceiverExpression(node.Right)
		return &copy
	case *ast.CallExpression:
		copy := *node
		copy.Callee = cloneWithReceiverExpression(node.Callee)
		copy.Arguments = make([]*ast.Argument, len(node.Arguments))
		for i, argument := range node.Arguments {
			if argument == nil {
				continue
			}
			argumentCopy := *argument
			argumentCopy.Value = cloneWithReceiverExpression(argument.Value)
			copy.Arguments[i] = &argumentCopy
		}
		return &copy
	case *ast.CaseTestExpression:
		copy := *node
		copy.Value = cloneWithReceiverExpression(node.Value)
		copy.Upper = cloneWithReceiverExpression(node.Upper)
		return &copy
	default:
		return expression
	}
}

// getGetTargetProjectContext returns the canonical semantic snapshots for
// a declaration owner. Rebuilding scopes here loses the reference-import
// layers attached during project analysis and can make imported UDT fields
// appear unresolved even though their export snapshot is complete.
func getGetTargetProjectContext(projectIdentity string, scopes *ProjectScopes, references *ProjectReferenceResolver) (*ProjectScopes, *ProjectReferenceResolver) {
	if projectIdentity == "" || scopes == nil || projectIdentity == scopes.ProjectIdentity {
		return scopes, references
	}
	if references == nil {
		return nil, nil
	}
	if view := references.nestedViews[projectIdentity]; view != nil && view.scopes != nil {
		return view.scopes, references.nestedResolvers[projectIdentity]
	}
	for alias, view := range references.aliases {
		if view == nil || view.ProjectIdentity != projectIdentity || view.scopes == nil {
			continue
		}
		resolver, err := references.ReferencedResolver(alias)
		if err != nil {
			return nil, nil
		}
		return view.scopes, resolver
	}
	return nil, nil
}

// resolveGetTargetUDTField resolves a UDT field in the project that owns the
// UDT declaration. Imported UDT symbols retain their source declaration, but
// their fields cannot be looked up in the consumer project's scope tree.
func resolveGetTargetUDTField(receiverType ResolvedType, fieldName string, scopes *ProjectScopes, references *ProjectReferenceResolver) (ResolvedType, *ast.VariableDeclarator, bool) {
	if receiverType.Kind != UserDefinedType || receiverType.Symbol == nil {
		return ResolvedType{}, nil, false
	}
	declaration, ok := receiverType.Symbol.Node.(*ast.UserTypeDeclaration)
	if !ok || declaration == nil {
		return ResolvedType{}, nil, false
	}
	ownerScopes, ownerReferences := getGetTargetProjectContext(receiverType.ProjectIdentity, scopes, references)
	if ownerScopes == nil {
		return ResolvedType{}, nil, false
	}
	for _, field := range declaration.Fields {
		if field == nil || !strings.EqualFold(field.Name, fieldName) {
			continue
		}
		resolved := ResolvedType{Name: "Variant", Kind: VariantType}
		if field.Type != nil {
			var err error
			if len(field.Type.ProjectAliases) > 0 {
				if ownerReferences == nil {
					return ResolvedType{}, nil, false
				}
				resolved, err = ownerReferences.ResolveQualifiedTypeReference(field.Type)
			} else {
				resolved, err = ownerScopes.ResolveTypeReference(receiverType.ModuleName, field.Type)
				// Resolve against the declaration's lexical owner as a second
				// path. This preserves module/import precedence for UDT symbols
				// even when the graph's exported snapshot and scope index were
				// assembled from different project-analysis passes.
				if err != nil && receiverType.Symbol.DeclarationScope != nil {
					var candidates []*Symbol
					for _, candidate := range receiverType.Symbol.DeclarationScope.LookupAll(field.Type.Name) {
						if candidate == nil {
							continue
						}
					switch candidate.Kind {
						case EnumSymbol, UserTypeSymbol, ClassSymbol:
							candidates = append(candidates, candidate)
						}
					}
					if len(candidates) > 0 {
						resolved, err = resolvedDeclaredType(field.Type.Name, candidates)
					}
				}
				// A referenced UDT may itself contain a field whose type is
				// exported by one of its own project references.
				if err != nil && ownerReferences != nil {
					if imported, _, importedErr := ownerReferences.ResolveUnqualifiedType(field.Type.Name); importedErr == nil {
						resolved, err = imported, nil
					}
				}
			}
			if err != nil {
				return ResolvedType{}, nil, false
			}
		}
		return resolved, field, true
	}
	return ResolvedType{}, nil, false
}

// resolveGetTargetExpression classifies variables, array elements, and
// statically resolvable UDT/class data fields. It deliberately does not treat
// property procedures as variable lvalues or guess late-bound member types.
func resolveGetTargetExpression(expression ast.Expression, moduleName string, scope *Scope, scopes *ProjectScopes, references *ProjectReferenceResolver) (ResolvedType, bool, bool) {
	switch node := expression.(type) {
	case *ast.IdentifierExpression:
		if node == nil || scope == nil {
			return ResolvedType{}, false, false
		}
		symbol, found := scope.Lookup(node.Name)
		if !found || symbol == nil {
			return ResolvedType{}, false, false
		}
		if symbol.Kind != VariableSymbol && symbol.Kind != ParameterSymbol {
			return ResolvedType{}, false, true
		}
		resolved, ok := resolveGetTargetSymbolType(symbol, moduleName, scopes, references)
		if !ok {
			return ResolvedType{}, false, false
		}
		return resolved, true, true
	case *ast.CallExpression:
		if node == nil || node.Callee == nil {
			return ResolvedType{}, false, false
		}
		// A call-shaped expression is never a variable storage location.
		// In particular, obj(args) may be an implicit invocation of the
		// class's default Property Get; do not mistake its receiver variable
		// for the property result and accept it as a Binary Get target.
		calleeType, calleeVariable, known := resolveGetTargetExpression(node.Callee, moduleName, scope, scopes, references)
		if !known {
			return ResolvedType{}, false, false
		}
		if !calleeVariable {
			return ResolvedType{}, false, true
		}
		// Parenthesized postfix syntax is shared by VBA array access and
		// procedure/property invocation. When the callee resolves to a declared
		// array variable or array parameter, it is an element lvalue; retain
		// the element type and treat it as a valid Get target.
		if identifier, ok := node.Callee.(*ast.IdentifierExpression); ok && identifier != nil && scope != nil {
			if symbol, found := scope.Lookup(identifier.Name); found && symbol != nil {
				switch declaration := symbol.Node.(type) {
				case *ast.VariableDeclarator:
					if declaration.IsArray {
						return calleeType, true, true
					}
				case *ast.Parameter:
					if declaration.IsArray {
						return calleeType, true, true
					}
				}
			}
		}
		if member, ok := node.Callee.(*ast.MemberExpression); ok && member != nil && scopes != nil {
			receiverType, receiverVariable, receiverKnown := resolveGetTargetExpression(member.Receiver, moduleName, scope, scopes, references)
			if receiverKnown && receiverVariable {
				switch receiverType.Kind {
				case UserDefinedType:
					_, field, found := resolveGetTargetUDTField(receiverType, member.Name, scopes, references)
					if found && field.IsArray {
						return calleeType, true, true
					}
				case ClassInstanceType:
					var field *Symbol
					if receiverType.ProjectIdentity == "" || receiverType.ProjectIdentity == scopes.ProjectIdentity {
						field, _ = scopes.ResolveClassInstanceMember(moduleName, receiverType.Name, member.Name)
					} else if references != nil {
						for alias, view := range references.aliases {
							if view != nil && view.ProjectIdentity == receiverType.ProjectIdentity {
								field, _ = references.ResolveClassInstanceMemberForType(alias, receiverType, member.Name)
								break
							}
						}
					}
					if field != nil {
						if declaration, ok := field.Node.(*ast.VariableDeclarator); ok && declaration.IsArray {
							return calleeType, true, true
						}
					}
				}
			}
		}
		if calleeType.Kind == ClassInstanceType && scopes != nil {
			if scopes.DefaultMembers[strings.ToLower(calleeType.Name)] != nil {
				return ResolvedType{}, false, true
			}
		}
		return ResolvedType{}, false, false
	case *ast.IndexExpression:
		if node == nil {
			return ResolvedType{}, false, false
		}
		// Array type references resolve to their element type in the current
		// declaration model, so indexing preserves the resolved element type.
		return resolveGetTargetExpression(node.Target, moduleName, scope, scopes, references)
	case *ast.MemberExpression:
		if node == nil {
			return ResolvedType{}, false, false
		}
		// A qualified standard-module lvalue (ModuleName.Variable) is a
		// variable target even though the module name is not a value in scope.
		// Prefer an actual in-scope receiver so a local variable can still
		// shadow a module name and use ordinary instance-member resolution.
		if receiver, ok := node.Receiver.(*ast.IdentifierExpression); ok && receiver != nil {
			// Module names may also be visible as non-value symbols in the
			// project scope. Only an actual value declaration shadows the
			// qualified standard-module form; module/type/procedure symbols do not.
			shadowSymbol, shadowed := scope.Lookup(receiver.Name)
			valueShadow := shadowed && shadowSymbol != nil &&
				normalizeName(shadowSymbol.ModuleName) == normalizeName(moduleName) &&
				(shadowSymbol.Kind == VariableSymbol || shadowSymbol.Kind == ParameterSymbol || shadowSymbol.Kind == ConstantSymbol)
			if !valueShadow {
				if target, exists := scopes.ModuleScope(receiver.Name); exists && target != nil && target.Kind == ModuleScope {
					// Resolve directly from the standard module's local
					// declarations. A merged project-member entry must not
					// affect qualified member selection.
					for _, member := range target.LookupLocalAll(node.Name) {
						if member == nil {
							continue
						}
						visible := normalizeName(moduleName) == normalizeName(receiver.Name) ||
							member.Access == ast.DefaultAccess || member.Access == ast.PublicAccess || member.Access == ast.GlobalAccess
						if !visible {
							continue
						}
						if member.Kind != VariableSymbol {
							return ResolvedType{}, false, true
						}
						resolved, ok := resolveGetTargetSymbolType(member, member.ModuleName, scopes, references)
						if !ok {
							// The module and variable declaration are already known.
							// A type-resolution failure must not turn a variable into
							// SEM030; leave only the type-specific restriction unknown.
							return ResolvedType{}, true, true
						}
						return resolved, true, true
					}
					// A known module with a missing or inaccessible member
					// cannot be classified as a target from this module. Leave
					// it unresolved instead of reporting the unrelated SEM030.
					return ResolvedType{}, false, false
				}
			}
		}
		// A project-reference-qualified module lvalue has the shape
		// ReferenceAlias.ModuleName.MemberName. Resolve it against the referenced
		// export snapshot rather than treating the alias as a runtime object.
		if qualifiedModule, ok := node.Receiver.(*ast.MemberExpression); ok && qualifiedModule != nil {
			if alias, ok := qualifiedModule.Receiver.(*ast.IdentifierExpression); ok && alias != nil {
				aliasSymbol, shadowed := scope.Lookup(alias.Name)
				// Use the resolver's alias table as the authoritative indication
				// that this syntactic qualifier is a loaded project reference. The
				// lexical lookup can encounter a same-named imported declaration
				// before the alias layer; only a value declaration shadows it.
				isReferenceAlias := false
				if references != nil {
					_, isReferenceAlias = references.aliases[normalizeName(alias.Name)]
				}
				valueShadow := shadowed && aliasSymbol != nil &&
					normalizeName(aliasSymbol.ModuleName) == normalizeName(moduleName) &&
					(aliasSymbol.Kind == VariableSymbol || aliasSymbol.Kind == ParameterSymbol || aliasSymbol.Kind == ConstantSymbol)
				if isReferenceAlias && !valueShadow {
					member, err := references.ResolveQualified(alias.Name, qualifiedModule.Name, node.Name)
					if err == nil && member != nil {
						if member.Kind != VariableSymbol {
							return ResolvedType{}, false, true
						}
						resolved, ok := resolveGetTargetSymbolType(member, member.ModuleName, scopes, references)
						if !ok {
							return ResolvedType{}, false, false
						}
						return resolved, true, true
					}
					// The alias-qualified form is unambiguously a project-reference
					// lookup. A missing module/member is unresolved, not a late-bound
					// instance property and must not produce SEM030.
					return ResolvedType{}, false, false
				}
			}
		}
		receiverType, receiverVariable, known := resolveGetTargetExpression(node.Receiver, moduleName, scope, scopes, references)
		if !known {
			return ResolvedType{}, false, false
		}
		// A member selected from a property/function result is still an
		// expression, not a writable/readable variable storage location.
		// Preserve that known non-variable classification through chains
		// such as customer(1).Name instead of losing it as "unknown".
		if !receiverVariable {
			return ResolvedType{}, false, true
		}
		switch receiverType.Kind {
		case UserDefinedType:
			fieldType, _, found := resolveGetTargetUDTField(receiverType, node.Name, scopes, references)
			if !found {
				return ResolvedType{}, false, false
			}
			return fieldType, true, true
		case ClassInstanceType:
			// A Class type imported through a project reference carries the
			// declaring project's identity. Resolve its instance members against
			// that project's snapshot instead of the importing project's scopes.
			if references != nil && receiverType.ProjectIdentity != "" {
				for alias, view := range references.aliases {
					if view == nil || view.ProjectIdentity != receiverType.ProjectIdentity {
						continue
					}
					member, err := references.ResolveClassInstanceMemberForType(alias, receiverType, node.Name)
					if err != nil || member == nil {
						return ResolvedType{}, false, false
					}
					if member.Kind != VariableSymbol {
						return ResolvedType{}, false, true
					}
					resolved, ok := resolveGetTargetSymbolType(member, member.ModuleName, scopes, references)
					if !ok {
						return ResolvedType{}, false, false
					}
					return resolved, true, true
				}
			}
			member, found := scopes.ResolveClassInstanceMember(moduleName, receiverType.Name, node.Name)
			if !found || member == nil {
				return ResolvedType{}, false, false
			}
			if member.Kind != VariableSymbol {
				return ResolvedType{}, false, true
			}
			resolved, ok := resolveGetTargetSymbolType(member, member.ModuleName, scopes, references)
			if !ok {
				return ResolvedType{}, false, false
			}
			return resolved, true, true
		default:
			return ResolvedType{}, false, false
		}
	default:
		return ResolvedType{}, false, false
	}
}

func resolveGetTargetSymbolType(symbol *Symbol, moduleName string, scopes *ProjectScopes, references *ProjectReferenceResolver) (ResolvedType, bool) {
	if symbol == nil {
		return ResolvedType{}, false
	}
	if symbol.DeclaredType != nil {
		return *symbol.DeclaredType, true
	}
	var reference *ast.TypeReference
	switch declaration := symbol.Node.(type) {
	case *ast.VariableDeclarator:
		reference = declaration.Type
	case *ast.Parameter:
		reference = declaration.Type
	}
	if reference == nil {
		return ResolvedType{Name: "Variant", Kind: VariantType}, true
	}
	var resolved ResolvedType
	var err error
	if len(reference.ProjectAliases) > 0 {
		if references == nil {
			return ResolvedType{}, false
		}
		resolved, err = references.ResolveQualifiedTypeReference(reference)
	} else {
		resolved, err = scopes.ResolveTypeReference(moduleName, reference)
	}
	if err != nil && references != nil && symbol.ProjectIdentity != "" {
		// A member declared by an imported Class is typed in that Class
		// project's own analysis snapshot. Reuse the canonical snapshot so
		// its imported-reference and project-member scope layers are intact.
		ownerScopes, ownerReferences := getGetTargetProjectContext(symbol.ProjectIdentity, scopes, references)
		if ownerScopes != nil {
			if len(reference.ProjectAliases) > 0 {
				if ownerReferences != nil {
					resolved, err = ownerReferences.ResolveQualifiedTypeReference(reference)
				}
			} else {
				resolved, err = ownerScopes.ResolveTypeReference(moduleName, reference)
			}
		}
	}
	if err != nil {
		return ResolvedType{}, false
	}
	return resolved, true
}

func getTargetTypeForbidden(resolved ResolvedType, scopes *ProjectScopes, references *ProjectReferenceResolver, active map[string]bool) bool {
	switch resolved.Kind {
	case ObjectType, ClassInstanceType:
		return true
	case UserDefinedType:
		identity := resolved.IdentityKey()
		if active[identity] {
			return false
		}
		active[identity] = true
		defer delete(active, identity)
		if resolved.Symbol == nil {
			return false
		}
		declaration, ok := resolved.Symbol.Node.(*ast.UserTypeDeclaration)
		if !ok || declaration == nil {
			return false
		}
		fieldScopes, fieldReferences := getGetTargetProjectContext(resolved.ProjectIdentity, scopes, references)
		if fieldScopes == nil {
			return false
		}
		for _, field := range declaration.Fields {
			if field == nil || field.Type == nil {
				continue
			}
			var fieldType ResolvedType
			var err error
			if len(field.Type.ProjectAliases) > 0 {
				if fieldReferences == nil {
					continue
				}
				fieldType, err = fieldReferences.ResolveQualifiedTypeReference(field.Type)
			} else {
				fieldType, err = fieldScopes.ResolveTypeReference(resolved.ModuleName, field.Type)
				if err != nil && fieldReferences != nil {
					if imported, _, importedErr := fieldReferences.ResolveUnqualifiedType(field.Type.Name); importedErr == nil {
						fieldType, err = imported, nil
					}
				}
			}
			if err == nil && getTargetTypeForbidden(fieldType, fieldScopes, fieldReferences, active) {
				return true
			}
		}
	}
	return false
}
