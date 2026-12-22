package semantic

import (
	"fmt"
	"strconv"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// ProjectAnalysis is the result of the first integrated project semantic pass.
type ProjectAnalysis struct {
	Scopes          *ProjectScopes
	References      *ProjectReferenceResolver
	Bindings        *BindingTable
	UDTDependencies *UDTDependencyGraph
	ModuleOptions   map[string]ModuleOptions
	Diagnostics     []source.Diagnostic
}

// AnalyzeProjectSemantics builds project scopes, evaluates per-module Option
// settings, and applies Option Explicit to procedure bodies and declaration
// expressions. It does not perform full type checking or runtime validation.
func AnalyzeProjectSemantics(model *project.Project) (*ProjectAnalysis, error) {
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		return nil, err
	}
	references, err := BuildProjectReferenceResolver(model)
	if err != nil {
		return nil, err
	}
	udtDependencies, err := BuildUDTDependencyGraph(model)
	if err != nil {
		return nil, err
	}
	// Unqualified name precedence is: this module's own declarations, imported
	// project exports, the Public/Global members of sibling modules, known
	// reference aliases, type libraries, the project scope, then VBA built-ins.
	// Each layer is linked once because every layer below the module is shared
	// by the whole project; linking them per module would close a cycle.
	referenceScope := NewScope("project reference aliases", ProjectScope, scopes.TypeLibraries)
	for _, reference := range model.References {
		if reference.Name == "" {
			continue
		}
		if err := referenceScope.Declare(projectReferenceAliasSymbol(reference.Name)); err != nil {
			return nil, err
		}
	}
	result := &ProjectAnalysis{
		Scopes:          scopes,
		References:      references,
		Bindings:        NewBindingTable(),
		UDTDependencies: udtDependencies,
		ModuleOptions:   make(map[string]ModuleOptions, len(model.Modules)),
	}
	result.Diagnostics = append(result.Diagnostics, scopes.DefaultMemberDiagnostics...)
	result.Diagnostics = append(result.Diagnostics, DiagnoseImplementsDirectives(model)...)
	// Attach the reference import layer before binding declaration types or
	// building the final registry. UDT fields and declared variables may refer
	// to public types owned by another loaded VBA project.
	importScope := references.importScope(referenceScope)
	if scopes.ProjectMembers != nil {
		scopes.ProjectMembers.Parent = referenceScope
		importScope.Parent = scopes.ProjectMembers
	}
	for _, module := range model.Modules {
		if module == nil {
			continue
		}
		if moduleScope, ok := scopes.ModuleScope(module.Name); ok {
			moduleScope.Parent = importScope
		}
	}
	scopes.bindDeclaredTypesWithReferences(references)
	registry, err := buildTypeRegistry(scopes, references)
	if err != nil {
		return nil, err
	}
	scopes.TypeRegistry = registry

	for _, module := range model.Modules {
		if module == nil || module.Syntax == nil {
			continue
		}
		key := normalizeName(module.Name)
		options, optionDiagnostics := AnalyzeModuleOptions(module.Syntax)
		result.ModuleOptions[key] = options
		result.Diagnostics = append(result.Diagnostics, optionDiagnostics...)
		result.Diagnostics = append(result.Diagnostics, DiagnoseDeclarationAccess(module.Syntax)...)
		result.Diagnostics = append(result.Diagnostics, DiagnosePropertySignatures(module.Syntax, scopes)...)
		for _, declaration := range module.Syntax.Declarations {
			result.Diagnostics = append(result.Diagnostics, DiagnoseParameterSignatures(declaration)...)
		}

		moduleScope, ok := scopes.ModuleScope(module.Name)
		if !ok {
			continue
		}
		if err := BindQualifiedTypeReferences(module.Syntax.Declarations, references, result.Bindings); err != nil {
			return nil, fmt.Errorf("bind qualified declaration types in module %s: %w", module.Name, err)
		}
		declarationDiagnosticsStart := len(result.Diagnostics)
		for _, declaration := range module.Syntax.Declarations {
			result.Diagnostics = append(result.Diagnostics, DiagnoseOptionalParameterDefaults(declaration, moduleScope, references)...)
			if enumDeclaration, ok := declaration.(*ast.EnumDeclaration); ok {
				result.Diagnostics = append(result.Diagnostics, DiagnoseEnumValuesWithReferences(enumDeclaration, moduleScope, references)...)
			}
		}
		var declarationBindings []IdentifierBinding
		for _, declaration := range module.Syntax.Declarations {
			declarationBindings = append(declarationBindings, resolveDeclarationExpressions(declaration, moduleScope)...)
			if err := BindProjectReferenceDeclarations([]ast.Declaration{declaration}, moduleScope, references, result.Bindings); err != nil {
				return nil, err
			}
			result.Diagnostics = append(result.Diagnostics, DiagnoseDeclarationTypesWithReferences(module.Name, declaration, scopes, references)...)
			if procedure, ok := declaration.(*ast.ProcedureDeclaration); ok && procedure != nil {
				if procedureScope, found := scopes.ProcedureScope(procedure); found {
					if err := BindQualifiedLocalTypeReferences(procedure.Body, references, result.Bindings); err != nil {
						return nil, fmt.Errorf("bind qualified local types in %s.%s: %w", module.Name, procedure.Name, err)
					}
					bindings := ResolveStatements(procedure.Body, procedureScope)
					if err := result.Bindings.bindIdentifiers(bindings); err != nil {
						return nil, err
					}
					if err := BindProjectReferenceStatements(procedure.Body, procedureScope, references, result.Bindings); err != nil {
						return nil, err
					}
					result.Diagnostics = append(result.Diagnostics, DiagnoseUndeclaredIdentifiersWithReferences(bindings, options, references)...)
					result.Diagnostics = append(result.Diagnostics, DiagnoseProjectReferenceStatements(procedure.Body, procedureScope, references)...)
					result.Diagnostics = append(result.Diagnostics, diagnoseLocalDeclarationExpressionsWithReferences(procedure.Body, procedureScope, options, references)...)
					result.Diagnostics = append(result.Diagnostics, DiagnoseLocalDeclarationTypesWithReferences(module.Name, procedure.Body, scopes, references)...)

					result.Diagnostics = append(result.Diagnostics, DiagnoseGetFileTargets(module.Name, procedure.Body, procedureScope, scopes, references)...)
				}
			}
		}
		result.Diagnostics = append(result.Diagnostics, DiagnoseProjectReferenceBindings(declarationBindings, references)...)
		result.Diagnostics = append(
			result.Diagnostics[:declarationDiagnosticsStart],
			suppressAmbiguousParameterDefaultDiagnostics(result.Diagnostics[declarationDiagnosticsStart:])...,
		)
		moduleBodyBindings := ResolveStatements(module.Syntax.Body, moduleScope)
		if err := result.Bindings.bindIdentifiers(moduleBodyBindings); err != nil {
			return nil, err
		}
		if err := BindProjectReferenceStatements(module.Syntax.Body, moduleScope, references, result.Bindings); err != nil {
			return nil, err
		}
		declarationBindings = append(declarationBindings, moduleBodyBindings...)
		result.Diagnostics = append(result.Diagnostics, DiagnoseLocalDeclarationTypesWithReferences(module.Name, module.Syntax.Body, scopes, references)...)
		result.Diagnostics = append(result.Diagnostics, DiagnoseUndeclaredIdentifiersWithReferences(declarationBindings, options, references)...)
		result.Diagnostics = append(result.Diagnostics, DiagnoseProjectReferenceStatements(module.Syntax.Body, moduleScope, references)...)

		result.Diagnostics = append(result.Diagnostics, DiagnoseGetFileTargets(module.Name, module.Syntax.Body, moduleScope, scopes, references)...)
	}
	return result, nil
}

// suppressAmbiguousParameterDefaultDiagnostics removes the secondary
// constant-validation error when the same source expression already has the
// authoritative SEM013 ambiguity diagnostic. The check is performed after
// reference binding so it follows the diagnostic actually emitted, rather
// than relying on a second independent resolution attempt.
func suppressAmbiguousParameterDefaultDiagnostics(diagnostics []source.Diagnostic) []source.Diagnostic {
	ambiguous := make(map[source.Span]struct{})
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "SEM013" {
			ambiguous[diagnostic.Span] = struct{}{}
		}
	}
	if len(ambiguous) == 0 {
		return diagnostics
	}
	filtered := diagnostics[:0]
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "SEM026" {
			if _, exists := ambiguous[diagnostic.Span]; exists {
				continue
			}
		}
		filtered = append(filtered, diagnostic)
	}
	return filtered
}

func resolveDeclarationExpressions(declaration ast.Declaration, scope *Scope) []IdentifierBinding {
	var bindings []IdentifierBinding
	addExpression := func(expression ast.Expression) {
		bindings = append(bindings, ResolveExpression(expression, scope)...)
	}
	addType := func(reference *ast.TypeReference) {
		if reference == nil {
			return
		}
		// Fixed-length String declarations carry a lexical expression that
		// must participate in Option Explicit just like array bounds/defaults.
		addExpression(reference.FixedLength)
		if reference.Name == "" {
			return
		}
		// Qualified type paths are validated by the reference-aware type
		// diagnostics. Their final type segment is not a lexical variable name
		// and must not be reported as undeclared under Option Explicit.
		if len(reference.ProjectAliases) > 0 {
			return
		}
		var symbol *Symbol
		if scope != nil {
			symbol, _ = scope.Lookup(reference.Name)
		}
		bindings = append(bindings, IdentifierBinding{Name: reference.Name, Node: reference, Symbol: symbol})
	}
	addBounds := func(bounds []*ast.ArrayBound) {
		for _, bound := range bounds {
			if bound != nil {
				addExpression(bound.Lower)
				addExpression(bound.Upper)
			}
		}
	}
	addParameters := func(parameters []*ast.Parameter) {
		for _, parameter := range parameters {
			if parameter == nil {
				continue
			}
			addType(parameter.Type)
			addExpression(parameter.Default)
			addBounds(parameter.Dimensions)
		}
	}
	switch node := declaration.(type) {
	case *ast.VariableDeclaration:
		for _, variable := range node.Variables {
			if variable != nil {
				addType(variable.Type)
				addBounds(variable.Dimensions)
			}
		}
	case *ast.ConstantDeclaration:
		addType(node.Type)
		addExpression(node.Value)
	case *ast.ProcedureDeclaration:
		addType(node.ReturnType)
		addParameters(node.Parameters)
	case *ast.EnumDeclaration:
		for _, member := range node.Members {
			if member != nil {
				addExpression(member.Value)
			}
		}
	case *ast.UserTypeDeclaration:
		for _, field := range node.Fields {
			if field != nil {
				addType(field.Type)
				addBounds(field.Dimensions)
			}
		}
	case *ast.EventDeclaration:
		addParameters(node.Parameters)
	case *ast.ExternalDeclaration:
		addParameters(node.Parameters)
		addType(node.ReturnType)
	}
	return bindings
}

func diagnoseLocalDeclarationExpressions(statements []ast.Statement, scope *Scope, options ModuleOptions) []source.Diagnostic {
	return diagnoseLocalDeclarationExpressionsWithReferences(statements, scope, options, nil)
}

func diagnoseLocalDeclarationExpressionsWithReferences(statements []ast.Statement, scope *Scope, options ModuleOptions, resolver *ProjectReferenceResolver) []source.Diagnostic {
	var diagnostics []source.Diagnostic
	var visit func([]ast.Statement)
	visit = func(items []ast.Statement) {
		for _, statement := range items {
			switch node := statement.(type) {
			case *ast.LocalDeclarationStatement:
				if node != nil && node.Declaration != nil {
					bindings := resolveDeclarationExpressions(node.Declaration, scope)
					diagnostics = append(diagnostics, DiagnoseUndeclaredIdentifiersWithReferences(bindings, options, resolver)...)
				}
			case *ast.BlockStatement:
				visit(node.Statements)
			case *ast.IfStatement:
				for _, branch := range node.Branches {
					if branch != nil {
						visit(branch.Body)
					}
				}
				visit(node.ElseBody)
			case *ast.ForStatement:
				visit(node.Body)
			case *ast.ForEachStatement:
				visit(node.Body)
			case *ast.DoStatement:
				visit(node.Body)
			case *ast.WhileStatement:
				visit(node.Body)
			case *ast.SelectStatement:
				for _, clause := range node.Cases {
					if clause != nil {
						visit(clause.Body)
					}
				}
			case *ast.WithStatement:
				visit(node.Body)
			}
		}
	}
	visit(statements)
	return diagnostics
}

// ProjectValidationError reports all error-severity diagnostics produced by a
// project semantic pass. The analysis is still returned by
// ValidateProjectSemantics so callers can present warnings and source details.
type ProjectValidationError struct {
	Diagnostics []source.Diagnostic
}

func (e *ProjectValidationError) Error() string {
	if e == nil || len(e.Diagnostics) == 0 {
		return "VBA project semantic validation failed"
	}
	first := e.Diagnostics[0]
	if len(e.Diagnostics) == 1 {
		return first.Code + ": " + first.Message
	}
	return first.Code + ": " + first.Message + " (and " + strconv.Itoa(len(e.Diagnostics)-1) + " more semantic error(s))"
}

// ValidateProjectSemantics runs the complete project-level semantic pass and
// returns an error when any error-severity diagnostic is present. Unlike
// AnalyzeProjectSemantics, this is intended for load/registration boundaries
// that must not publish a semantically invalid project.
func ValidateProjectSemantics(model *project.Project) (*ProjectAnalysis, error) {
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		return nil, err
	}
	var failures []source.Diagnostic
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Severity == source.SeverityError {
			failures = append(failures, diagnostic)
		}
	}
	if len(failures) > 0 {
		return analysis, &ProjectValidationError{Diagnostics: failures}
	}
	return analysis, nil
}

// ResolveTypeReference resolves a type using the complete project-analysis
// context. Qualified references must go through the reference graph; resolving
// only their short name in ProjectScopes could accidentally bind a same-named
// local declaration from a different project.
func (p *ProjectAnalysis) ResolveTypeReference(moduleName string, reference *ast.TypeReference) (ResolvedType, error) {
	if p == nil || p.Scopes == nil || reference == nil {
		return ResolvedType{}, ErrUnknownType
	}
	if len(reference.ProjectAliases) > 0 || reference.ModuleName != "" {
		if p.References == nil {
			return ResolvedType{}, fmt.Errorf("%w: qualified type reference has no project reference resolver", ErrUnknownType)
		}
		resolved, err := p.References.ResolveQualifiedTypeReference(reference)
		if err != nil {
			return ResolvedType{}, err
		}
		if err := resolved.Validate(); err != nil {
			return ResolvedType{}, err
		}
		return resolved, nil
	}
	return p.Scopes.ResolveTypeReference(moduleName, reference)
}

// ResolveIdentifierType returns the declared scalar type of an identifier in
// a module or one of its procedures. A nearer untyped, array, ambiguous, or
// otherwise unsupported declaration shadows outer names and remains
// unresolved; this method does not infer expression results or late-bound types.
func (p *ProjectAnalysis) ResolveIdentifierType(moduleName string, procedure *ast.ProcedureDeclaration, name string) (ResolvedType, bool) {
	if p == nil || p.Scopes == nil || normalizeName(name) == "" {
		return ResolvedType{}, false
	}
	var scope *Scope
	if procedure != nil {
		var ok bool
		scope, ok = p.Scopes.ProcedureScope(procedure)
		if !ok || scope == nil {
			return ResolvedType{}, false
		}
	} else {
		var ok bool
		scope, ok = p.Scopes.ModuleScope(moduleName)
		if !ok || scope == nil {
			return ResolvedType{}, false
		}
	}
	symbols := scope.LookupAll(name)
	if len(symbols) != 1 || symbols[0] == nil || symbols[0].DeclaredType == nil {
		return ResolvedType{}, false
	}
	switch declaration := symbols[0].Node.(type) {
	case *ast.VariableDeclarator:
		if declaration == nil || declaration.IsArray {
			return ResolvedType{}, false
		}
	case *ast.Parameter:
		if declaration == nil || declaration.IsArray {
			return ResolvedType{}, false
		}
	case *ast.ConstantDeclaration:
		// A typed constant has a stable declared type.
	default:
		return ResolvedType{}, false
	}
	return *symbols[0].DeclaredType, true
}

// CanInvokeDefaultMemberForIdentifier checks a declared scalar identifier's
// concrete receiver type and the supplied default-member arguments. It is a
// call-site predicate only: it does not rewrite the AST or decide whether a
// source expression is an implicit default-member access.
func (p *ProjectAnalysis) CanInvokeDefaultMemberForIdentifier(moduleName string, procedure *ast.ProcedureDeclaration, name string, arguments []*ast.Argument) bool {
	if p == nil || p.Scopes == nil {
		return false
	}
	resolved, ok := p.ResolveIdentifierType(moduleName, procedure, name)
	return ok && p.Scopes.CanInvokeDefaultMemberArguments(resolved, arguments)
}

// ResolveReceiverType resolves only expression forms whose declared class
// identity is statically explicit: scalar identifiers, parenthesized receiver
// expressions, and New expressions. Member chains and calls remain unresolved
// until their own member/signature binding is available.
func (p *ProjectAnalysis) ResolveReceiverType(moduleName string, procedure *ast.ProcedureDeclaration, expression ast.Expression) (ResolvedType, bool) {
	if p == nil || p.Scopes == nil || expression == nil {
		return ResolvedType{}, false
	}
	switch node := expression.(type) {
	case *ast.IdentifierExpression:
		return p.ResolveIdentifierType(moduleName, procedure, node.Name)
	case *ast.ParenthesizedExpression:
		return p.ResolveReceiverType(moduleName, procedure, node.Inner)
	case *ast.MemberExpression:
		if node == nil || node.Receiver == nil || normalizeName(node.Name) == "" {
			return ResolvedType{}, false
		}
		receiverType, ok := p.ResolveReceiverType(moduleName, procedure, node.Receiver)
		if !ok || receiverType.Kind != ClassInstanceType || receiverType.ProjectIdentity != p.Scopes.ProjectIdentity {
			return ResolvedType{}, false
		}
		members, found := p.Scopes.ModuleMember(receiverType.ModuleName, node.Name)
		if !found {
			return ResolvedType{}, false
		}
		var getter *ast.ProcedureDeclaration
		var getterSymbol *Symbol
		for _, candidate := range members {
			if candidate == nil || candidate.Kind != ProcedureSymbol {
				return ResolvedType{}, false
			}
			declaration, valid := candidate.Node.(*ast.ProcedureDeclaration)
			if !valid || declaration == nil {
				return ResolvedType{}, false
			}
			switch declaration.Kind {
			case ast.PropertyGetProcedure:
				if getter != nil || candidate.Access != ast.PublicAccess {
					return ResolvedType{}, false
				}
				getter, getterSymbol = declaration, candidate
			case ast.PropertyLetProcedure, ast.PropertySetProcedure:
				// Other accessors may share the Property Get's name.
			default:
				return ResolvedType{}, false
			}
		}
		if getter == nil || getterSymbol == nil ||
			!(&DefaultMember{Procedure: getter}).AcceptsArguments(nil) {
			return ResolvedType{}, false
		}
		// Resolve the source declaration in the receiver class's own module
		// scope. A cached symbol return type can have been bound before the
		// project-reference scope chain was finalized, so it is not authoritative
		// for a chained member lookup. Qualified references still use the
		// reference-aware binding produced during project analysis.
		resolved, bound := ResolvedType{}, false
		if getter.ReturnType != nil && len(getter.ReturnType.ProjectAliases) == 0 {
			var err error
			resolved, err = p.Scopes.ResolveTypeReference(receiverType.ModuleName, getter.ReturnType)
			if err != nil && p.Scopes.Project != nil {
				// A class member can share its spelling with another class
				// module (for example Property Get Child() As Child). The
				// member occupies the value/member namespace, not the project
				// class-type namespace. Try the project's class declarations
				// whenever module-scope resolution cannot bind the unqualified
				// return type; this also covers unknown/ambiguous module lookup
				// errors, not only ErrInvalidTypeTarget.
				if projectType, projectErr := resolvedDeclaredType(
					getter.ReturnType.Name,
					p.Scopes.Project.LookupLocalAll(getter.ReturnType.Name),
				); projectErr == nil {
					resolved, err = projectType, nil
				}
			}
			bound = err == nil
		} else if getterSymbol.ReturnType != nil {
			resolved, bound = *getterSymbol.ReturnType, true
		}
		if !bound || resolved.Kind != ClassInstanceType || resolved.ProjectIdentity != p.Scopes.ProjectIdentity {
			return ResolvedType{}, false
		}
		return resolved, true
	case *ast.NewExpression:
		if node.TypeName == "" || (node.ProjectIdentity != "" && node.ProjectIdentity != p.Scopes.ProjectIdentity) {
			return ResolvedType{}, false
		}
		resolved, err := p.Scopes.ResolveTypeReference(moduleName, &ast.TypeReference{Name: node.TypeName})
		if err != nil || resolved.Kind != ClassInstanceType ||
			resolved.ProjectIdentity != p.Scopes.ProjectIdentity {
			return ResolvedType{}, false
		}
		return resolved, true
	default:
		return ResolvedType{}, false
	}
}

// CanInvokeDefaultMemberForExpression validates a default-member call on an
// expression with a statically resolvable concrete class receiver. It does not
// rewrite or otherwise mutate the source expression.
func (p *ProjectAnalysis) CanInvokeDefaultMemberForExpression(moduleName string, procedure *ast.ProcedureDeclaration, receiver ast.Expression, arguments []*ast.Argument) bool {
	if p == nil || p.Scopes == nil {
		return false
	}
	resolved, ok := p.ResolveReceiverType(moduleName, procedure, receiver)
	return ok && p.Scopes.CanInvokeDefaultMemberArguments(resolved, arguments)
}

// DefaultMemberInvocation is a statically classified call through a class
// receiver's unnamed default member. The original AST is not rewritten; the
// caller retains the source expression and ordered argument queue.
type DefaultMemberInvocation struct {
	ReceiverType ResolvedType
	Member       *DefaultMember
	Arguments    []*ast.Argument
}

// ResolveDefaultMemberInvocation classifies call/index syntax whose target is
// a concrete class receiver. It deliberately does not classify named member
// access, ordinary function calls, Object/Variant receivers, or late-bound
// expressions. A nil result means the syntax is not proven to be a default
// member invocation; it is not itself a diagnostic.
func (p *ProjectAnalysis) ResolveDefaultMemberInvocation(moduleName string, procedure *ast.ProcedureDeclaration, expression ast.Expression) (*DefaultMemberInvocation, bool) {
	if p == nil || p.Scopes == nil || expression == nil {
		return nil, false
	}
	var receiver ast.Expression
	var arguments []*ast.Argument
	switch node := expression.(type) {
	case *ast.CallExpression:
		if node == nil {
			return nil, false
		}
		receiver, arguments = node.Callee, node.Arguments
	case *ast.IndexExpression:
		if node == nil {
			return nil, false
		}
		receiver = node.Target
		arguments = make([]*ast.Argument, 0, len(node.Indices))
		for _, index := range node.Indices {
			if index == nil {
				return nil, false
			}
			arguments = append(arguments, &ast.Argument{Value: index})
		}
	default:
		return nil, false
	}
	resolved, ok := p.ResolveReceiverType(moduleName, procedure, receiver)
	if !ok || resolved.Kind != ClassInstanceType || resolved.ProjectIdentity != p.Scopes.ProjectIdentity {
		return nil, false
	}
	member := p.Scopes.DefaultMembers[normalizeName(resolved.ModuleName)]
	if member == nil || !member.AcceptsArguments(arguments) {
		return nil, false
	}
	return &DefaultMemberInvocation{ReceiverType: resolved, Member: member, Arguments: arguments}, true
}

 
// ResolveImplicitDefaultMemberValue classifies an expression used as a simple
// value when its concrete class type has a default member callable with no
// explicit arguments. This is intentionally separate from explicit
// CallExpression/IndexExpression classification: required-argument defaults
// are not implicitly invoked, while Optional and ParamArray signatures may
// accept the empty argument list. The caller must invoke this only at a VBA
// use site whose context permits implicit default-member value conversion.
func (p *ProjectAnalysis) ResolveImplicitDefaultMemberValue(moduleName string, procedure *ast.ProcedureDeclaration, receiver ast.Expression) (*DefaultMemberInvocation, bool) {
	if p == nil || p.Scopes == nil || receiver == nil {
		return nil, false
	}
	resolved, ok := p.ResolveReceiverType(moduleName, procedure, receiver)
	if !ok || resolved.Kind != ClassInstanceType || resolved.ProjectIdentity != p.Scopes.ProjectIdentity {
		return nil, false
	}
	member := p.Scopes.DefaultMembers[normalizeName(resolved.ModuleName)]
	if member == nil || !member.AcceptsArguments(nil) {
		return nil, false
	}
	return &DefaultMemberInvocation{ReceiverType: resolved, Member: member}, true
}

