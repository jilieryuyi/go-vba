package semantic

import (
	"errors"
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/project"
)

var (
	ErrUnknownProjectReference = errors.New("project reference alias is not loaded")
	ErrUnknownReferencedModule = errors.New("referenced module is not exported")
	ErrUnknownReferencedMember = errors.New("referenced member is not exported")
	ErrAmbiguousReferencedName = errors.New("referenced name is ambiguous")
)

// ProjectReferenceResolver holds deterministic export snapshots for the
// references declared by one project. Reference slice order is significant:
// the first reference that exports an unqualified name has precedence.
type ProjectReferenceResolver struct {
	owner   *project.Project
	views   []*ProjectExportView
	aliases map[string]*ProjectExportView
}

// BuildProjectReferenceResolver resolves only loaded project references.
// Unloaded references remain metadata for a future Type Library/project loader.
func BuildProjectReferenceResolver(owner *project.Project) (*ProjectReferenceResolver, error) {
	if owner == nil {
		return nil, ErrNilProject
	}
	resolver := &ProjectReferenceResolver{
		owner:   owner,
		aliases: make(map[string]*ProjectExportView),
	}
	// A project can be reached through a cycle. Each referenced project is
	// analyzed once per resolver; its own references are not recursively
	// imported into the current project's namespace.
	viewsByProject := make(map[*project.Project]*ProjectExportView)
	for _, reference := range owner.References {
		if reference.Target == nil {
			continue
		}
		view := viewsByProject[reference.Target]
		if view == nil && reference.Target != owner {
			scopes, err := BuildProjectScopes(reference.Target)
			if err != nil {
				return nil, fmt.Errorf("reference %q: %w", reference.Name, err)
			}
			view, err = BuildProjectExportView(reference.Target, scopes)
			if err != nil {
				return nil, fmt.Errorf("reference %q: %w", reference.Name, err)
			}
			viewsByProject[reference.Target] = view
			resolver.views = append(resolver.views, view)
		}
		if view != nil {
			resolver.aliases[normalizeName(reference.Name)] = view
		}
	}
	return resolver, nil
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
			if len(symbols) != 1 {
				// An ambiguous export from the highest-priority reference must
				// not silently fall through to a lower-priority reference.
				continue
			}
			// Keep the original symbol pointer so later binding retains identity.
			imports.symbols[name] = []*Symbol{symbols[0]}
		}
	}
	return imports
}

// projectReferenceAliasSymbol registers an alias so Option Explicit does
// not misclassify a known (including currently unloaded) reference as unknown.
func projectReferenceAliasSymbol(alias string) *Symbol {
	return &Symbol{Name: alias, Kind: ProjectReferenceSymbol}
}
