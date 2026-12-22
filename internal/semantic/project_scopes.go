package semantic

import (
	"errors"
	"fmt"
	"sort"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

var ErrNilProject = errors.New("project is nil")

// ProjectScopes is the semantic scope index built from a parsed project.
type ProjectScopes struct {
	Project         *Scope
	ProjectIdentity string
	Builtins        *Scope
	TypeLibraries   *Scope
	// ExternalLibraries retains every loaded Type Library snapshot, including
	// same-named types hidden by ordinary unqualified name precedence.
	ExternalLibraries []*typelib.Library
	// ProjectMembers is the merged visibility layer that exposes the
	// Public/Global members of every standard module to the whole project.
	// Module scopes chain through it so an unqualified name may refer to a
	// declaration owned by a sibling module.
	ProjectMembers *Scope
	Modules         map[string]*Scope
	Procedures      map[*ast.ProcedureDeclaration]*Scope
	Types           map[*ast.UserTypeDeclaration]*Scope
	TypeRegistry              *TypeRegistry
	ModuleOptions             map[string]ModuleOptions
	DefaultMembers            map[string]*DefaultMember
	DefaultMemberDiagnostics  []source.Diagnostic
}

// BuildProjectScopes creates project, module, procedure and user-type scopes.
// It reports duplicate declarations instead of silently replacing symbols.
func BuildProjectScopes(model *project.Project) (*ProjectScopes, error) {
	if model == nil {
		return nil, ErrNilProject
	}
	builtins := NewScope("VBA built-ins", BuiltinScope, nil)
	RegisterVBABuiltins(builtins)
	result := &ProjectScopes{
		ProjectIdentity: model.Identity(),
		Builtins:        builtins,
		Project:         NewScope(model.Name, ProjectScope, builtins),
		TypeLibraries:   NewScope("external type libraries", TypeScope, nil),
		ExternalLibraries: append([]*typelib.Library(nil), model.TypeLibraries...),
		Modules:         make(map[string]*Scope),
		Procedures:      make(map[*ast.ProcedureDeclaration]*Scope),
		Types:           make(map[*ast.UserTypeDeclaration]*Scope),
		ModuleOptions:   make(map[string]ModuleOptions),
		DefaultMembers: make(map[string]*DefaultMember),
	}
	result.TypeLibraries.Parent = result.Project
	seenExternalNames := make(map[string]bool)
	for _, library := range model.TypeLibraries {
		if library == nil {
			return nil, fmt.Errorf("type library scope: nil library")
		}
		if err := library.Validate(); err != nil {
			return nil, fmt.Errorf("type library %q: %w", library.Name, err)
		}
		for index := range library.Types {
			externalType := &library.Types[index]
			key := normalizeName(externalType.Name)
			if seenExternalNames[key] {
				continue
			}
			if err := result.TypeLibraries.Declare(&Symbol{
				Name: externalType.Name, Kind: ExternalTypeSymbol,
				ExternalLibrary: library, ExternalType: externalType,
				ProjectIdentity: library.Identity.Key(),
				DeclarationScope: result.TypeLibraries,
			}); err != nil {
				return nil, fmt.Errorf("type library %q type %q: %w", library.Name, externalType.Name, err)
			}
			seenExternalNames[key] = true
			if externalType.Kind == typelib.KindEnum {
				for memberIndex := range externalType.Members {
					externalMember := &externalType.Members[memberIndex]
					if externalMember.Kind != typelib.MemberConstant {
						continue
					}
					memberKey := normalizeName(externalMember.Name)
					if seenExternalNames[memberKey] {
						continue
					}
					if err := result.TypeLibraries.Declare(&Symbol{
						Name: externalMember.Name, Kind: ExternalMemberSymbol,
						ContainerName: externalType.Name,
						ExternalLibrary: library, ExternalType: externalType,
						ExternalMember: externalMember,
						ProjectIdentity: library.Identity.Key(),
						DeclarationScope: result.TypeLibraries,
					}); err != nil {
						return nil, fmt.Errorf("type library %q enum %q member %q: %w", library.Name, externalType.Name, externalMember.Name, err)
					}
					seenExternalNames[memberKey] = true
				}
			}
		}
		for index := range library.Constants {
			externalMember := &library.Constants[index]
			key := normalizeName(externalMember.Name)
			if seenExternalNames[key] {
				continue
			}
			if err := result.TypeLibraries.Declare(&Symbol{
				Name: externalMember.Name, Kind: ExternalMemberSymbol,
				ExternalLibrary: library, ExternalMember: externalMember,
				ProjectIdentity: library.Identity.Key(),
				DeclarationScope: result.TypeLibraries,
			}); err != nil {
				return nil, fmt.Errorf("type library %q constant %q: %w", library.Name, externalMember.Name, err)
			}
			seenExternalNames[key] = true
		}
	}
	for _, module := range model.Modules {
		if module == nil || module.Syntax == nil {
			continue
		}
		options, _ := AnalyzeModuleOptions(module.Syntax)
		result.ModuleOptions[normalizeName(module.Name)] = options
		moduleKind := ModuleSymbol
		if module.Class != nil {
			moduleKind = ClassSymbol
		}
		if err := result.Project.Declare(&Symbol{
			Name:             module.Name,
			Kind:             moduleKind,
			Node:             module.Syntax,
			ModuleName:       module.Name,
			ProjectIdentity:  result.ProjectIdentity,
			DeclarationScope: result.Project,
		}); err != nil {
			return nil, fmt.Errorf("project module %q: %w", module.Name, err)
		}
		scopeKind := ModuleScope
		if module.Class != nil {
			scopeKind = ClassScope
		}
		moduleScope := result.Project.Child(module.Name, scopeKind)
		moduleScope.Parent = result.TypeLibraries
		result.Modules[normalizeName(module.Name)] = moduleScope
		if err := indexModuleDeclarations(result, module, moduleScope); err != nil {
			return nil, fmt.Errorf("module %q: %w", module.Name, err)
		}
	}
	// Default-member metadata is derived only after module procedures have
	// been indexed, so attributes can be validated against their declarations.
	for _, module := range model.Modules {
		member, diagnostics := collectDefaultMemberMetadata(module)
		result.DefaultMemberDiagnostics = append(result.DefaultMemberDiagnostics, diagnostics...)
		if member != nil {
			result.DefaultMembers[normalizeName(module.Name)] = member
		}
	}
	// Every module must be indexed before the merged member layer can be
	// built, because it republishes members owned by sibling modules.
	result.ProjectMembers = buildProjectMemberScope(result)
	for _, moduleScope := range result.Modules {
		moduleScope.Parent = result.ProjectMembers
	}
	result.bindDeclaredTypes()
	registry, err := buildTypeRegistry(result)
	if err != nil {
		return nil, err
	}
	result.TypeRegistry = registry
	return result, nil
}

// buildProjectMemberScope merges every standard module's exported members into
// one visibility layer placed between a module's own declarations and the
// project/type-library scopes. VBA resolves an unqualified name anywhere in a
// project against the Public/Global members of all modules, so a sibling
// module's constant or procedure must be reachable without qualification.
// Duplicate names stay grouped so lookup can report ambiguity instead of
// silently selecting the first declaration.
func buildProjectMemberScope(result *ProjectScopes) *Scope {
	if result == nil {
		return nil
	}
	members := NewScope("project module members", ProjectScope, result.TypeLibraries)
	keys := make([]string, 0, len(result.Modules))
	for key := range result.Modules {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		moduleScope := result.Modules[key]
		if moduleScope == nil || moduleScope.Kind != ModuleScope {
			continue
		}
		for _, symbol := range moduleScope.LocalSymbols() {
			if symbol == nil || !isExportedStandardModuleMember(symbol) {
				continue
			}
			if err := members.DeclareGrouped(symbol); err != nil {
				continue
			}
		}
	}
	return members
}

// bindDeclaredTypes attaches successfully resolved declaration types to their symbols.
// Unresolved names remain the responsibility of declaration diagnostics.
func (p *ProjectScopes) bindDeclaredTypes() {
	p.bindDeclaredTypesWithReferences(nil)
}

// bindDeclaredTypesWithReferences binds declaration metadata using the
// project-reference graph when a declaration names an explicitly qualified
// external type. Without a resolver, qualified references are deliberately
// left unbound rather than being collapsed to their short local name.
func (p *ProjectScopes) bindDeclaredTypesWithReferences(references *ProjectReferenceResolver) {
	if p == nil {
		return
	}
	bind := func(symbol *Symbol, reference *ast.TypeReference, isReturn bool) {
		if symbol == nil {
			return
		}
		if isReturn {
			symbol.ReturnType = nil
		} else {
			symbol.DeclaredType = nil
		}
		if reference == nil {
			return
		}
		var resolved ResolvedType
		var err error
		if len(reference.ProjectAliases) > 0 {
			if references == nil {
				return
			}
			resolved, err = references.ResolveQualifiedTypeReference(reference)
		} else {
			resolved, err = p.ResolveTypeReference(symbol.ModuleName, reference)
		}
		if err != nil {
			return
		}
		if isReturn {
			symbol.ReturnType = &resolved
		} else {
			symbol.DeclaredType = &resolved
		}
	}
	for _, moduleScope := range p.Modules {
		for _, symbol := range moduleScope.LocalSymbols() {
			switch node := symbol.Node.(type) {
			case *ast.VariableDeclarator:
				bind(symbol, node.Type, false)
			case *ast.ConstantDeclaration:
				bind(symbol, node.Type, false)
			case *ast.ProcedureDeclaration:
				bind(symbol, node.ReturnType, true)
			}
		}
	}
	for procedure, scope := range p.Procedures {
		if procedure == nil || scope == nil {
			continue
		}
		for _, symbol := range scope.LocalSymbols() {
			switch node := symbol.Node.(type) {
			case *ast.Parameter:
				bind(symbol, node.Type, false)
			case *ast.VariableDeclarator:
				bind(symbol, node.Type, false)
			case *ast.ConstantDeclaration:
				bind(symbol, node.Type, false)
			}
		}
	}
	for declaration, scope := range p.Types {
		if declaration == nil || scope == nil {
			continue
		}
		for _, symbol := range scope.LocalSymbols() {
			if field, ok := symbol.Node.(*ast.VariableDeclarator); ok {
				bind(symbol, field.Type, false)
			}
		}
	}
}

// ModuleScope returns the indexed scope for a module name.
func (p *ProjectScopes) ModuleScope(name string) (*Scope, bool) {
	scope, ok := p.Modules[normalizeName(name)]
	return scope, ok
}

// ModuleMember returns declarations owned by a module, without falling back
// to project-level names. This is the basis for qualified module-member lookup.
func (p *ProjectScopes) ModuleMember(moduleName, memberName string) ([]*Symbol, bool) {
	moduleScope, ok := p.ModuleScope(moduleName)
	if !ok {
		return nil, false
	}
	members := moduleScope.LookupLocalAll(memberName)
	return members, len(members) > 0
}

// ResolveUnqualified resolves a name from a module. Local module declarations
// take precedence; otherwise only explicitly Public/Global members of standard
// modules are candidates. More than one exported candidate is ambiguous.
func (p *ProjectScopes) ResolveUnqualified(moduleName, name string) (*Symbol, error) {
	moduleScope, ok := p.ModuleScope(moduleName)
	if !ok {
		return nil, nil
	}
	if symbol, found := moduleScope.LookupLocal(name); found {
		return symbol, nil
	}
	var candidates []*Symbol
	for key, scope := range p.Modules {
		if key == normalizeName(moduleName) || scope.Kind != ModuleScope {
			continue
		}
		for _, symbol := range scope.LookupLocalAll(name) {
			if isExportedStandardModuleMember(symbol) {
				candidates = append(candidates, symbol)
			}
		}
	}
	switch len(candidates) {
	case 0:
		return nil, nil
	case 1:
		return candidates[0], nil
	default:
		return nil, fmt.Errorf("%w: %s", ErrAmbiguousName, name)
	}
}

// ResolveQualifiedModuleMember resolves ModuleName.MemberName. Private members
// remain accessible from their declaring module but are hidden from other
// modules. Class members are intentionally excluded: they require an instance
// receiver and are resolved by object/member semantics, not module lookup.
func (p *ProjectScopes) ResolveQualifiedModuleMember(fromModule, targetModule, memberName string) (*Symbol, bool) {
	if p == nil || p.Project == nil {
		return nil, false
	}
	target, ok := p.ModuleScope(targetModule)
	if !ok || target == nil {
		return nil, false
	}
	// The project namespace is authoritative for distinguishing a standard
	// module from a Class module. Do not infer module-ness solely from the
	// cached child-scope kind: scope graphs may be wrapped/reused while their
	// owning declaration identity remains stable.
	module, found := p.Project.LookupLocal(targetModule)
	if !found || module == nil || module.Kind != ModuleSymbol {
		return nil, false
	}
	members := target.LookupLocalAll(memberName)
	for _, symbol := range members {
		if symbol == nil {
			continue
		}
		if normalizeName(fromModule) == normalizeName(targetModule) || isExportedStandardModuleMember(symbol) {
			return symbol, true
		}
	}
	return nil, false
}

func isExportedStandardModuleMember(symbol *Symbol) bool {
	if symbol == nil {
		return false
	}
	return symbol.Access == ast.DefaultAccess || symbol.Access == ast.PublicAccess || symbol.Access == ast.GlobalAccess
}

// ResolveClassInstanceMember resolves a member through a class instance whose
// declared class module is targetClass. Public members are visible throughout
// the current VBA project. Friend procedures are visible to other modules in
// the same project, while Private and DefaultAccess members remain confined
// to their declaring class module. Global is not treated as a valid class
// instance visibility modifier. This API does not resolve the receiver type;
// callers must supply the class module established by expression/type analysis.
func (p *ProjectScopes) ResolveClassInstanceMember(fromModule, targetClass, memberName string) (*Symbol, bool) {
	classScope, ok := p.ModuleScope(targetClass)
	if !ok || classScope.Kind != ClassScope {
		return nil, false
	}
	sameModule := normalizeName(fromModule) == normalizeName(targetClass)
	for _, symbol := range classScope.LookupLocalAll(memberName) {
		if sameModule {
			return symbol, true
		}
		switch symbol.Access {
		case ast.PublicAccess:
			return symbol, true
		case ast.FriendAccess:
			if isFriendProcedure(symbol) {
				return symbol, true
			}
		}
	}
	return nil, false
}

func isFriendProcedure(symbol *Symbol) bool {
	if symbol == nil || symbol.Kind != ProcedureSymbol {
		return false
	}
	procedure, ok := symbol.Node.(*ast.ProcedureDeclaration)
	return ok && procedure != nil
}

// ProcedureScope returns the local scope associated with a procedure declaration.
func (p *ProjectScopes) ProcedureScope(declaration *ast.ProcedureDeclaration) (*Scope, bool) {
	scope, ok := p.Procedures[declaration]
	return scope, ok
}

func indexModuleDeclarations(result *ProjectScopes, module *project.Module, scope *Scope) error {
	for _, declaration := range module.Syntax.Declarations {
		switch item := declaration.(type) {
		case *ast.VariableDeclaration:
			for _, variable := range item.Variables {
				if variable == nil {
					continue
				}
				if err := scope.Declare(&Symbol{Name: variable.Name, Kind: VariableSymbol, Node: variable, IsStatic: item.IsStatic, Access: EffectiveAccess(module.Kind, item), ModuleName: module.Name, ProjectIdentity: result.ProjectIdentity, DeclarationScope: scope}); err != nil {
					return fmt.Errorf("variable %q: %w", variable.Name, err)
				}
			}
		case *ast.ConstantDeclaration:
			if err := scope.Declare(&Symbol{Name: item.Name, Kind: ConstantSymbol, Node: item, Access: EffectiveAccess(module.Kind, item), ModuleName: module.Name, ProjectIdentity: result.ProjectIdentity, DeclarationScope: scope}); err != nil {
				return fmt.Errorf("constant %q: %w", item.Name, err)
			}
		case *ast.ProcedureDeclaration:
			if err := scope.Declare(&Symbol{Name: item.Name, Kind: ProcedureSymbol, Node: item, Access: EffectiveAccess(module.Kind, item), ModuleName: module.Name, ProjectIdentity: result.ProjectIdentity, DeclarationScope: scope}); err != nil {
				return fmt.Errorf("procedure %q: %w", item.Name, err)
			}
			procedureScope := scope.Child(item.Name, ProcedureScope)
			for _, parameter := range item.Parameters {
				if parameter == nil {
					continue
				}
				if err := procedureScope.Declare(&Symbol{Name: parameter.Name, Kind: ParameterSymbol, Node: parameter, ModuleName: module.Name, ProjectIdentity: result.ProjectIdentity, DeclarationScope: procedureScope}); err != nil {
					return fmt.Errorf("procedure %q parameter %q: %w", item.Name, parameter.Name, err)
				}
			}
			if err := indexProcedureLocals(procedureScope, item.Body, module.Name, result.ProjectIdentity); err != nil {
				return fmt.Errorf("procedure %q local declaration: %w", item.Name, err)
			}
			result.Procedures[item] = procedureScope
		case *ast.EnumDeclaration:
			if err := scope.Declare(&Symbol{Name: item.Name, Kind: EnumSymbol, Node: item, Access: EffectiveAccess(module.Kind, item), ModuleName: module.Name, ProjectIdentity: result.ProjectIdentity, DeclarationScope: scope}); err != nil {
				return fmt.Errorf("enum %q: %w", item.Name, err)
			}
			for _, member := range item.Members {
				if member == nil {
					continue
				}
				if err := scope.Declare(&Symbol{Name: member.Name, Kind: EnumMemberSymbol, Node: member, ContainerName: item.Name, Access: EffectiveAccess(module.Kind, item), ModuleName: module.Name, ProjectIdentity: result.ProjectIdentity, DeclarationScope: scope}); err != nil {
					return fmt.Errorf("enum member %q: %w", member.Name, err)
				}
			}
		case *ast.UserTypeDeclaration:
			if err := scope.Declare(&Symbol{Name: item.Name, Kind: UserTypeSymbol, Node: item, Access: EffectiveAccess(module.Kind, item), ModuleName: module.Name, ProjectIdentity: result.ProjectIdentity, DeclarationScope: scope}); err != nil {
				return fmt.Errorf("user type %q: %w", item.Name, err)
			}
			typeScope := scope.Child(item.Name, TypeScope)
			for _, field := range item.Fields {
				if field == nil {
					continue
				}
				if err := typeScope.Declare(&Symbol{Name: field.Name, Kind: VariableSymbol, Node: field}); err != nil {
					return fmt.Errorf("type %q field %q: %w", item.Name, field.Name, err)
				}
			}
			result.Types[item] = typeScope
		case *ast.EventDeclaration:
			if err := scope.Declare(&Symbol{Name: item.Name, Kind: EventSymbol, Node: item, Access: EffectiveAccess(module.Kind, item), ModuleName: module.Name, ProjectIdentity: result.ProjectIdentity, DeclarationScope: scope}); err != nil {
				return fmt.Errorf("event %q: %w", item.Name, err)
			}
		case *ast.ExternalDeclaration:
			if err := scope.Declare(&Symbol{Name: item.Name, Kind: ExternalProcedureSymbol, Node: item, Access: EffectiveAccess(module.Kind, item), ModuleName: module.Name, ProjectIdentity: result.ProjectIdentity, DeclarationScope: scope}); err != nil {
				return fmt.Errorf("external procedure %q: %w", item.Name, err)
			}
		}
	}
	return nil
}

// indexProcedureLocals collects declarations throughout a procedure body.
// VBA procedure variables have procedure scope even when their declaration
// appears inside a control-flow block.
func indexProcedureLocals(scope *Scope, statements []ast.Statement, moduleName, projectIdentity string) error {
	for _, statement := range statements {
		if statement == nil {
			continue
		}
		switch node := statement.(type) {
		case *ast.LocalDeclarationStatement:
			switch declaration := node.Declaration.(type) {
			case *ast.VariableDeclaration:
				for _, variable := range declaration.Variables {
					if variable == nil {
						continue
					}
					if err := scope.Declare(&Symbol{Name: variable.Name, Kind: VariableSymbol, Node: variable, IsStatic: declaration.IsStatic, ModuleName: moduleName, ProjectIdentity: projectIdentity, DeclarationScope: scope}); err != nil {
						return fmt.Errorf("variable %q: %w", variable.Name, err)
					}
				}
			case *ast.ConstantDeclaration:
				if err := scope.Declare(&Symbol{Name: declaration.Name, Kind: ConstantSymbol, Node: declaration, ModuleName: moduleName, ProjectIdentity: projectIdentity, DeclarationScope: scope}); err != nil {
					return fmt.Errorf("constant %q: %w", declaration.Name, err)
				}
			}
		case *ast.IfStatement:
			for _, branch := range node.Branches {
				if branch != nil {
					if err := indexProcedureLocals(scope, branch.Body, moduleName, projectIdentity); err != nil {
						return err
					}
				}
			}
			if err := indexProcedureLocals(scope, node.ElseBody, moduleName, projectIdentity); err != nil {
				return err
			}
		case *ast.ForStatement:
			if err := indexProcedureLocals(scope, node.Body, moduleName, projectIdentity); err != nil {
				return err
			}
		case *ast.ForEachStatement:
			if err := indexProcedureLocals(scope, node.Body, moduleName, projectIdentity); err != nil {
				return err
			}
		case *ast.DoStatement:
			if err := indexProcedureLocals(scope, node.Body, moduleName, projectIdentity); err != nil {
				return err
			}
		case *ast.WhileStatement:
			if err := indexProcedureLocals(scope, node.Body, moduleName, projectIdentity); err != nil {
				return err
			}
		case *ast.SelectStatement:
			for _, clause := range node.Cases {
				if clause != nil {
					if err := indexProcedureLocals(scope, clause.Body, moduleName, projectIdentity); err != nil {
						return err
					}
				}
			}
		case *ast.WithStatement:
			if err := indexProcedureLocals(scope, node.Body, moduleName, projectIdentity); err != nil {
				return err
			}
		case *ast.BlockStatement:
			if err := indexProcedureLocals(scope, node.Statements, moduleName, projectIdentity); err != nil {
				return err
			}
		}
	}
	return nil
}
