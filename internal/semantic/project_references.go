package semantic

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

var (
	ErrUnknownProjectReference = errors.New("project reference alias is not loaded")
	ErrUnknownReferencedModule = errors.New("referenced module is not exported")
	ErrUnknownReferencedMember = errors.New("referenced member is not exported")
	ErrAmbiguousReferencedName = errors.New("referenced name is ambiguous")
	ErrCyclicProjectReference  = errors.New("cyclic project reference path")
)

// ProjectReferenceResolver holds deterministic export snapshots for the
// references declared by one project. It is an immutable semantic snapshot:
// changes to Project.References or referenced module declarations are visible
// only after rebuilding the root resolver. Reference slice order is significant:
// the first reference that exports an unqualified name has precedence.
type ProjectReferenceResolver struct {
	owner   *project.Project
	views   []*ProjectExportView
	aliases map[string]*ProjectExportView
	// nestedResolvers is shared by resolvers in the same reference graph. It
	// keeps one export snapshot per project identity, which also makes Symbol
	// pointers stable while recursively evaluating cross-project constants.
	nestedResolvers map[string]*ProjectReferenceResolver
	nestedViews     map[string]*ProjectExportView
}

// BuildProjectReferenceResolver resolves only loaded project references.
// Unloaded references remain metadata for a future Type Library/project loader.
func BuildProjectReferenceResolver(owner *project.Project) (*ProjectReferenceResolver, error) {
	resolver, err := buildProjectReferenceResolver(owner, nil, nil)
	if err != nil {
		return nil, err
	}
	if err := finalizeProjectReferenceGraph(resolver); err != nil {
		return nil, err
	}
	return resolver, nil
}

func buildProjectReferenceResolver(owner *project.Project, nestedResolvers map[string]*ProjectReferenceResolver, nestedViews map[string]*ProjectExportView) (*ProjectReferenceResolver, error) {
	if owner == nil {
		return nil, ErrNilProject
	}
	if nestedResolvers == nil {
		nestedResolvers = make(map[string]*ProjectReferenceResolver)
	}
	if nestedViews == nil {
		nestedViews = make(map[string]*ProjectExportView)
	}
	resolver := &ProjectReferenceResolver{
		owner: owner, aliases: make(map[string]*ProjectExportView),
		nestedResolvers: nestedResolvers, nestedViews: nestedViews,
	}
	resolver.nestedResolvers[owner.Identity()] = resolver
	// Cache the owner's export view before traversing edges. A back-edge in a
	// cyclic graph can then resolve to the same snapshot instead of disappearing.
	if resolver.nestedViews[owner.Identity()] == nil {
		scopes, err := BuildProjectScopes(owner)
		if err != nil {
			return nil, fmt.Errorf("owner scopes: %w", err)
		}
		view, err := BuildProjectExportView(owner, scopes)
		if err != nil {
			return nil, fmt.Errorf("owner exports: %w", err)
		}
		resolver.nestedViews[owner.Identity()] = view
	}
	for _, reference := range owner.References {
		if reference.Target == nil {
			continue
		}
		view := resolver.nestedViews[reference.Target.Identity()]
		if view == nil && reference.Target != owner {
			scopes, err := BuildProjectScopes(reference.Target)
			if err != nil {
				return nil, fmt.Errorf("reference %q: %w", reference.Name, err)
			}
			view, err = BuildProjectExportView(reference.Target, scopes)
			if err != nil {
				return nil, fmt.Errorf("reference %q: %w", reference.Name, err)
			}
			resolver.nestedViews[reference.Target.Identity()] = view
		}
		if view != nil {
			resolver.views = append(resolver.views, view)
			resolver.aliases[normalizeName(reference.Name)] = view
			// Build the referenced project's own reference graph once. This
			// makes declarations in that project resolve their direct imports
			// before its UDT descriptors are indexed.
			targetIdentity := reference.Target.Identity()
			if resolver.nestedResolvers[targetIdentity] == nil && reference.Target != owner {
				if _, err := buildProjectReferenceResolver(reference.Target, resolver.nestedResolvers, resolver.nestedViews); err != nil {
					return nil, fmt.Errorf("nested reference %q: %w", reference.Name, err)
				}
			}
		}
	}
	return resolver, nil
}

// finalizeProjectReferenceGraph wires imports only after every project view
// and resolver has been created. This two-phase construction is required for
// cycles: every project sees complete snapshots for all of its direct edges.
func finalizeProjectReferenceGraph(root *ProjectReferenceResolver) error {
	if root == nil {
		return nil
	}
	identities := make([]string, 0, len(root.nestedResolvers))
	for identity := range root.nestedResolvers {
		identities = append(identities, identity)
	}
	sort.Strings(identities)
	// Phase one connects every direct import scope and binds declarations.
	// Registries are delayed until all projects in the graph are connected.
	for _, identity := range identities {
		resolver := root.nestedResolvers[identity]
		view := root.nestedViews[identity]
		if resolver == nil || view == nil || view.scopes == nil {
			continue
		}
		attachProjectReferenceImports(resolver.owner, view.scopes, resolver)
		view.scopes.bindDeclaredTypesWithReferences(resolver)
	}
	// Phase two constructs descriptors against the complete reference graph.
	for _, identity := range identities {
		resolver := root.nestedResolvers[identity]
		view := root.nestedViews[identity]
		if resolver == nil || view == nil || view.scopes == nil {
			continue
		}
		registry, err := buildTypeRegistry(view.scopes, resolver)
		if err != nil {
			return fmt.Errorf("project %q type registry: %w", resolver.owner.Name, err)
		}
		view.scopes.TypeRegistry = registry
	}
	return nil
}

// attachProjectReferenceImports installs a referenced project's own export
// layer before its declaration types are rebound. It is used while building
// graph snapshots before type descriptors are built; it does not connect an Office host.
func attachProjectReferenceImports(model *project.Project, scopes *ProjectScopes, resolver *ProjectReferenceResolver) {
	if model == nil || scopes == nil || resolver == nil {
		return
	}
	parent := NewScope("nested project reference aliases", ProjectScope, scopes.TypeLibraries)
	for _, reference := range model.References {
		if reference.Name == "" {
			continue
		}
		_ = parent.Declare(projectReferenceAliasSymbol(reference.Name))
	}
	imports := resolver.importScope(parent)
	if scopes.ProjectMembers != nil {
		scopes.ProjectMembers.Parent = parent
		imports.Parent = scopes.ProjectMembers
	}
	for _, module := range model.Modules {
		if module == nil {
			continue
		}
		if moduleScope, ok := scopes.ModuleScope(module.Name); ok {
			moduleScope.Parent = imports
		}
	}
}

// ResolveUnqualified returns the first matching export in declared reference
// order. Multiple same-name exports inside that one referenced project are
// ambiguous; later references do not override an earlier match.
func (r *ProjectReferenceResolver) ResolveUnqualified(name string) (*Symbol, error) {
	if r == nil {
		return nil, nil
	}
	for _, view := range r.views {
		matches := view.Lookup(name)
		switch len(matches) {
		case 0:
			continue
		case 1:
			return matches[0], nil
		default:
			return nil, fmt.Errorf("%w: %s in project %s", ErrAmbiguousReferencedName, name, view.ProjectName)
		}
	}
	return nil, nil
}

// ResolveQualified resolves ReferenceAlias.ModuleName.MemberName. Only the
// target project's export view is consulted, so Private declarations,
// Option Private Module members, and class-instance members stay inaccessible.
func (r *ProjectReferenceResolver) ResolveQualified(alias, moduleName, memberName string) (*Symbol, error) {
	if r == nil {
		return nil, ErrUnknownProjectReference
	}
	view := r.aliases[normalizeName(alias)]
	if view == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownProjectReference, alias)
	}
	moduleKey := normalizeName(moduleName)
	if !view.Modules[moduleKey] {
		// A VB Class Module and a referenced project's type declared directly
		// in the shorthand Alias.Type form are both addressed by a name that is
		// not a standard module. Prefer an exact type match, then fall back to
		// an exposed class module named after the terminal segment.
		if symbol := unqualifiedExportedType(view, memberName); symbol != nil {
			return symbol, nil
		}
		matches := view.Lookup(memberName)
		var classType *Symbol
		for _, candidate := range matches {
			if candidate == nil || candidate.Kind != ClassSymbol ||
				normalizeName(candidate.ModuleName) != moduleKey ||
				normalizeName(candidate.Name) != normalizeName(memberName) {
				continue
			}
			if classType != nil {
				return nil, fmt.Errorf("%w: %s.%s.%s", ErrAmbiguousReferencedName, alias, moduleName, memberName)
			}
			classType = candidate
		}
		if classType != nil {
			return classType, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrUnknownReferencedModule, moduleName)
	}
	matches := view.Lookup(memberName)
	var found *Symbol
	for _, symbol := range matches {
		if normalizeName(symbol.ModuleName) != normalizeName(moduleName) {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("%w: %s.%s.%s", ErrAmbiguousReferencedName, alias, moduleName, memberName)
		}
		found = symbol
	}
	if found == nil {
		return nil, fmt.Errorf("%w: %s.%s", ErrUnknownReferencedMember, moduleName, memberName)
	}
	return found, nil
}

// ResolveQualifiedClassMember resolves a Public instance member on an
// explicitly exposed class in a referenced project. The lookup is performed
// against the declaring project's ClassScope, never the consumer's same-named
// class. Friend and Private members are intentionally unavailable across a
// project boundary.
func (r *ProjectReferenceResolver) ResolveQualifiedClassMember(alias, className, memberName string) (*Symbol, error) {
	if r == nil {
		return nil, ErrUnknownProjectReference
	}
	view := r.aliases[normalizeName(alias)]
	if view == nil || view.project == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownProjectReference, alias)
	}
	var classSymbol *Symbol
	for _, candidate := range view.Lookup(className) {
		if candidate == nil || candidate.Kind != ClassSymbol ||
			normalizeName(candidate.Name) != normalizeName(className) {
			continue
		}
		if classSymbol != nil {
			return nil, fmt.Errorf("%w: %s.%s", ErrAmbiguousReferencedName, alias, className)
		}
		classSymbol = candidate
	}
	if classSymbol == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownReferencedMember, className)
	}
	scopes := view.scopes
	if scopes == nil {
		return nil, fmt.Errorf("%w: semantic scopes unavailable for %s", ErrUnknownProjectReference, alias)
	}
	classScope, ok := scopes.ModuleScope(classSymbol.ModuleName)
	if !ok || classScope.Kind != ClassScope {
		return nil, fmt.Errorf("%w: class scope %s", ErrUnknownReferencedModule, className)
	}
	var found *Symbol
	for _, member := range classScope.LookupLocalAll(memberName) {
		if member == nil || member.Access != ast.PublicAccess {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("%w: %s.%s.%s", ErrAmbiguousReferencedName, alias, className, memberName)
		}
		found = member
	}
	if found == nil {
		return nil, fmt.Errorf("%w: %s.%s", ErrUnknownReferencedMember, className, memberName)
	}
	return found, nil
}

// ResolveClassInstanceMemberForType binds member lookup to a previously
// resolved receiver type. It verifies that the receiver's declaration identity
// belongs to the selected reference alias before consulting that project's
// cached ClassScope. A same-named class from another reference cannot be
// substituted merely because its VBA type name matches.
func (r *ProjectReferenceResolver) ResolveClassInstanceMemberForType(alias string, receiver ResolvedType, memberName string) (*Symbol, error) {
	if r == nil {
		return nil, ErrUnknownProjectReference
	}
	if receiver.Kind != ClassInstanceType || receiver.Symbol == nil ||
		strings.TrimSpace(receiver.ProjectIdentity) == "" ||
		strings.TrimSpace(receiver.ModuleName) == "" {
		return nil, fmt.Errorf("%w: receiver is not a resolved Class instance type", ErrInvalidTypeTarget)
	}
	view := r.aliases[normalizeName(alias)]
	if view == nil || view.ProjectIdentity != receiver.ProjectIdentity {
		return nil, fmt.Errorf("%w: receiver type %s does not belong to reference %s", ErrUnknownProjectReference, receiver.Name, alias)
	}
	if receiver.Symbol.ProjectIdentity != receiver.ProjectIdentity ||
		normalizeName(receiver.Symbol.Name) != normalizeName(receiver.Name) ||
		normalizeName(receiver.Symbol.ModuleName) != normalizeName(receiver.ModuleName) {
		return nil, fmt.Errorf("%w: inconsistent Class declaration identity for %s", ErrInvalidTypeTarget, receiver.Name)
	}
	return r.ResolveQualifiedClassMember(alias, receiver.Name, memberName)
}

// ReferencedResolver returns the resolver for a referenced project while
// reusing a graph-wide cache. Reusing the resolver preserves export Symbol
// identity across recursive constant evaluation and makes cycle detection
// reliable even when a dependency points back to an earlier project.
func (r *ProjectReferenceResolver) ReferencedResolver(alias string) (*ProjectReferenceResolver, error) {
	if r == nil {
		return nil, ErrUnknownProjectReference
	}
	target, err := r.ReferencedProject(alias)
	if err != nil {
		return nil, err
	}
	identity := target.Identity()
	if cached := r.nestedResolvers[identity]; cached != nil {
		return cached, nil
	}
	resolver, err := buildProjectReferenceResolver(target, r.nestedResolvers, r.nestedViews)
	if err != nil {
		return nil, err
	}
	r.nestedResolvers[identity] = resolver
	return resolver, nil
}

// ResolveQualifiedType resolves an exported declared type by project alias and
// module name. It accepts only Enum, UDT, and Class type symbols.
func (r *ProjectReferenceResolver) ResolveQualifiedType(alias, moduleName, typeName string) (ResolvedType, error) {
	symbol, err := r.ResolveQualified(alias, moduleName, typeName)
	if err != nil {
		return ResolvedType{}, err
	}
	if symbol == nil {
		return ResolvedType{}, fmt.Errorf("%w: %s.%s.%s", ErrInvalidTypeTarget, alias, moduleName, typeName)
	}
	switch symbol.Kind {
	case EnumSymbol, UserTypeSymbol, ClassSymbol:
		return resolvedDeclaredType(symbol.Name, []*Symbol{symbol})
	default:
		return ResolvedType{}, fmt.Errorf("%w: %s.%s.%s", ErrInvalidTypeTarget, alias, moduleName, typeName)
	}
}

// OwnerIdentity returns the identity of the project whose references this resolver indexes.
func (r *ProjectReferenceResolver) OwnerIdentity() string {
	if r == nil || r.owner == nil {
		return ""
	}
	return r.owner.Identity()
}

// ReferencedProject returns the loaded project behind an explicit reference alias.
func (r *ProjectReferenceResolver) ReferencedProject(alias string) (*project.Project, error) {
	if r == nil {
		return nil, ErrUnknownProjectReference
	}
	view := r.aliases[normalizeName(alias)]
	if view == nil || view.project == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownProjectReference, alias)
	}
	return view.project, nil
}

// ReferencedProjectPath walks a loaded multi-hop alias path and returns the
// terminal project. It uses the resolver's immutable nested snapshots and
// rejects repeated project identities rather than looping through cycles.
func (r *ProjectReferenceResolver) ReferencedProjectPath(aliases []string) (*project.Project, error) {
	if r == nil || len(aliases) == 0 {
		return nil, ErrUnknownProjectReference
	}
	current := r
	visited := map[string]bool{}
	for index, alias := range aliases {
		target, err := current.ReferencedProject(alias)
		if err != nil {
			return nil, fmt.Errorf("reference path %s: %w", strings.Join(aliases[:index+1], "."), err)
		}
		identity := target.Identity()
		if visited[identity] {
			return nil, fmt.Errorf("%w: %s", ErrCyclicProjectReference, strings.Join(aliases[:index+1], "."))
		}
		visited[identity] = true
		if index == len(aliases)-1 {
			return target, nil
		}
		next, err := current.ReferencedResolver(alias)
		if err != nil {
			return nil, fmt.Errorf("reference path %s: %w", strings.Join(aliases[:index+1], "."), err)
		}
		current = next
	}
	return nil, ErrUnknownProjectReference
}

// ResolveUnqualifiedType resolves a Public UDT exported by one of this
// project's direct references and returns the project that owns its declaration.
func (r *ProjectReferenceResolver) ResolveUnqualifiedType(name string) (ResolvedType, *project.Project, error) {
	symbol, err := r.ResolveUnqualified(name)
	if err != nil {
		return ResolvedType{}, nil, err
	}
	if symbol == nil {
		return ResolvedType{}, nil, fmt.Errorf("%w: %s", ErrUnknownReferencedMember, name)
	}
	if symbol.Kind != UserTypeSymbol {
		return ResolvedType{}, nil, fmt.Errorf("%w: %s", ErrInvalidTypeTarget, name)
	}
	for _, view := range r.views {
		if view.ProjectIdentity == symbol.ProjectIdentity && view.project != nil {
			resolved, resolveErr := resolvedDeclaredType(symbol.Name, []*Symbol{symbol})
			return resolved, view.project, resolveErr
		}
	}
	return ResolvedType{}, nil, fmt.Errorf("%w: source project for %s", ErrUnknownProjectReference, name)
}

// ResolveQualifiedMemberPath resolves a member through an explicit chain of
// project-reference aliases. The final alias selects the project containing
// the module; intermediate aliases are traversed without flattening exports
// into the importing project's namespace.
func (r *ProjectReferenceResolver) ResolveQualifiedMemberPath(aliases []string, moduleName, memberName string) (*Symbol, error) {
	if r == nil || len(aliases) == 0 {
		return nil, ErrUnknownProjectReference
	}
	current := r
	visited := make(map[string]bool)
	for index, alias := range aliases {
		if current == nil {
			return nil, fmt.Errorf("%w: %s", ErrUnknownProjectReference, alias)
		}
		view := current.aliases[normalizeName(alias)]
		if view == nil {
			return nil, fmt.Errorf("%w: %s", ErrUnknownProjectReference, alias)
		}
		identity := view.ProjectIdentity
		if visited[identity] {
			return nil, fmt.Errorf("%w: %s", ErrCyclicProjectReference, alias)
		}
		visited[identity] = true
		if index == len(aliases)-1 {
			return current.ResolveQualified(alias, moduleName, memberName)
		}
		if view.project == nil {
			return nil, fmt.Errorf("%w: project metadata unavailable for %s", ErrUnknownProjectReference, alias)
		}
		var err error
		current, err = current.ReferencedResolver(alias)
		if err != nil {
			return nil, fmt.Errorf("reference path %s: %w", alias, err)
		}
	}
	return nil, ErrUnknownProjectReference
}

// ResolveQualifiedTypePath resolves a type through an explicit chain of project
// reference aliases. For A -> B -> C, aliases must be ["B", "C"]; the final
// module and type are resolved in C's own export view. The returned symbol
// retains C's original ProjectIdentity and declaration module.
func (r *ProjectReferenceResolver) ResolveQualifiedTypePath(aliases []string, moduleName, typeName string) (ResolvedType, error) {
	if r == nil || len(aliases) == 0 {
		return ResolvedType{}, ErrUnknownProjectReference
	}
	current := r
	visited := make(map[string]bool)
	for index, alias := range aliases {
		if current == nil {
			return ResolvedType{}, fmt.Errorf("%w: %s", ErrUnknownProjectReference, alias)
		}
		view := current.aliases[normalizeName(alias)]
		if view == nil {
			return ResolvedType{}, fmt.Errorf("%w: %s", ErrUnknownProjectReference, alias)
		}
		identity := view.ProjectIdentity
		if visited[identity] {
			return ResolvedType{}, fmt.Errorf("%w: %s", ErrCyclicProjectReference, alias)
		}
		visited[identity] = true
		if index == len(aliases)-1 {
			return current.ResolveQualifiedType(alias, moduleName, typeName)
		}
		if view.project == nil {
			return ResolvedType{}, fmt.Errorf("%w: project metadata unavailable for %s", ErrUnknownProjectReference, alias)
		}
		var err error
		current, err = current.ReferencedResolver(alias)
		if err != nil {
			return ResolvedType{}, fmt.Errorf("reference path %s: %w", alias, err)
		}
	}
	return ResolvedType{}, ErrUnknownProjectReference
}

// Refresh rebuilds this resolver from its owning project's current reference graph.
// The receiver and every resolver previously obtained from it remain immutable
// snapshots; callers must use the returned resolver for subsequent analysis.
// Refresh also rebuilds export views, so declaration changes in referenced
// projects become visible without mutating symbols held by existing analyses.
func (r *ProjectReferenceResolver) Refresh() (*ProjectReferenceResolver, error) {
	if r == nil || r.owner == nil {
		return nil, ErrNilProject
	}
	return BuildProjectReferenceResolver(r.owner)
}

// importScope creates the intermediate scope used by a module: its own
// declarations remain nearest, followed by imported symbols, then project
// declarations and VBA built-ins. The scope is intentionally per module so
// future module-specific reference rules can be added without shared mutation.
func (r *ProjectReferenceResolver) importScope(parent *Scope) *Scope {
	imports := NewScope("project references", ModuleScope, parent)
	if r == nil {
		return imports
	}
	seen := make(map[string]bool)
	for _, view := range r.views {
		for name, symbols := range view.Symbols {
			if seen[name] {
				continue
			}
			seen[name] = true
			// Preserve the complete export group. Type resolution must see an
			// ambiguous group and stop, rather than falling through to a lower
			// priority reference or a same-named declaration in the consumer.
			imports.symbols[name] = append([]*Symbol(nil), symbols...)
		}
	}
	return imports
}

// unqualifiedExportedType returns the single exported declared type with the
// requested name. It backs the Alias.Type shorthand, where the alias names a
// project and the terminal segment names a type declared in any of its
// standard modules. It returns nil when no single type matches, leaving the
// caller to report the failure.
func unqualifiedExportedType(view *ProjectExportView, name string) *Symbol {
	if view == nil {
		return nil
	}
	var found *Symbol
	for _, symbol := range view.Lookup(name) {
		if symbol == nil || normalizeName(symbol.Name) != normalizeName(name) {
			continue
		}
		switch symbol.Kind {
		case EnumSymbol, UserTypeSymbol, ClassSymbol:
		default:
			continue
		}
		if found != nil {
			return nil
		}
		found = symbol
	}
	return found
}

// projectReferenceAliasSymbol registers an alias so Option Explicit does
// not misclassify a known (including currently unloaded) reference as unknown.
func projectReferenceAliasSymbol(alias string) *Symbol {
	return &Symbol{Name: alias, Kind: ProjectReferenceSymbol}
}

// ResolveQualifiedTypeReference resolves a parsed project-qualified Type
// reference. The parser stores aliases in traversal order; the two-part
// Alias.Class form uses the class name as its module name, while longer forms
// explicitly name the declaration module (Alias.Module.Type).
func (r *ProjectReferenceResolver) ResolveQualifiedTypeReference(reference *ast.TypeReference) (ResolvedType, error) {
	if reference == nil || len(reference.ProjectAliases) == 0 {
		return ResolvedType{}, fmt.Errorf("%w: missing qualified project type path", ErrInvalidTypeTarget)
	}
	moduleName := reference.ModuleName
	if moduleName == "" {
		if len(reference.ProjectAliases) != 1 {
			return ResolvedType{}, fmt.Errorf("%w: class shorthand requires exactly one project alias", ErrInvalidTypeTarget)
		}
		moduleName = reference.Name
	}
	return r.ResolveQualifiedTypePath(reference.ProjectAliases, moduleName, reference.Name)
}
