package project

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)


 // resolveTypeLibraryClosure loads the transitive dependency graph for a set of
 // root libraries. It stages all snapshots before provider-aware validation,
 // so cycles and forward references are supported without partial publication.
func resolveTypeLibraryClosure(ctx context.Context, provider typelib.Provider, roots []*typelib.Library) ([]*typelib.Library, error) {
	if ctx == nil {
		return nil, fmt.Errorf("project type libraries: context is nil")
	}
	if provider == nil {
		return nil, fmt.Errorf("project type libraries: provider is nil")
	}
	loaded := make(map[string]*typelib.Library)
	ordered := make([]*typelib.Library, 0, len(roots))
	visiting := make(map[string]bool)
	var visit func(*typelib.Library) error
	visit = func(library *typelib.Library) error {
		if library == nil {
			return fmt.Errorf("project type libraries: dependency provider returned a nil library")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := library.Validate(); err != nil {
			return fmt.Errorf("project type libraries: invalid library %q: %w", library.Name, err)
		}
		key := library.Identity.Key()
		if existing, exists := loaded[key]; exists {
			if !reflect.DeepEqual(existing, library) {
				return fmt.Errorf("project type libraries: conflicting metadata for identity %q", key)
			}
			return nil
		}
		snapshot := library.Clone()
		loaded[key] = snapshot
		ordered = append(ordered, snapshot)
		visiting[key] = true
		for _, dependency := range snapshot.References {
			dependencyKey := dependency.Key()
			if _, exists := loaded[dependencyKey]; exists {
				continue
			}
			if visiting[dependencyKey] {
				continue
			}
			target, err := provider.LoadTypeLibrary(ctx, dependency)
			if err != nil {
				return fmt.Errorf("project type libraries: load dependency %q of %q: %w", dependencyKey, snapshot.Name, err)
			}
			if target == nil {
				return fmt.Errorf("project type libraries: provider returned nil dependency %q", dependencyKey)
			}
			if target.Identity.Key() != dependencyKey {
				return fmt.Errorf("project type libraries: provider identity mismatch for dependency %q", dependencyKey)
			}
			if err := visit(target); err != nil {
				return err
			}
		}
		delete(visiting, key)
		return nil
	}
	for _, root := range roots {
		if err := visit(root); err != nil {
			return nil, err
		}
	}
	registry := typelib.NewRegistry()
	for _, library := range ordered {
		if err := registry.Register(library); err != nil {
			return nil, fmt.Errorf("project type libraries: register dependency snapshot %q: %w", library.Name, err)
		}
	}
	for _, library := range ordered {
		if err := library.ValidateWithProvider(ctx, registry); err != nil {
			return nil, fmt.Errorf("project type libraries: validate dependency graph at %q: %w", library.Name, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result := make([]*typelib.Library, len(ordered))
	for i, library := range ordered {
		result[i] = library.Clone()
	}
	return result, nil
}

// ResolveTypeLibraries loads every GUID-backed type-library reference into a
// staging slice and publishes the result only if all provider calls succeed.
// Published libraries are structural snapshots owned by this Project.
// Project-to-project references (Target != nil) and opaque references without
// a GUID are retained but are not sent to the type-library provider.
func (p *Project) ResolveTypeLibraries(ctx context.Context, provider typelib.Provider) error {
	if p == nil {
		return fmt.Errorf("project type libraries: project is nil")
	}
	if ctx == nil {
		return fmt.Errorf("project type libraries: context is nil")
	}
	if provider == nil {
		return fmt.Errorf("project type libraries: provider is nil")
	}

	staged := make([]*typelib.Library, 0, len(p.TypeLibraries)+len(p.References))
seen := make(map[string]*typelib.Library, len(p.TypeLibraries)+len(p.References))
	for _, library := range p.TypeLibraries {
		if library == nil {
			return fmt.Errorf("project type libraries: existing library is nil")
		}
		if err := library.Validate(); err != nil {
			return fmt.Errorf("project type libraries: existing library: %w", err)
		}
		key := library.Identity.Key()
		if existing, exists := seen[key]; exists {
			if !reflect.DeepEqual(existing, library) {
				return fmt.Errorf("project type libraries: conflicting metadata for identity %q", key)
			}
			continue
		}
		seen[key] = library
		staged = append(staged, library.Clone())
	}

	for _, reference := range p.References {
		if reference.Target != nil || strings.TrimSpace(reference.GUID) == "" {
			continue
		}
		identity := typelib.Identity{
			GUID: reference.GUID, Version: reference.Version, LCID: reference.LCID,
		}
		key := identity.Key()
		if _, exists := seen[key]; exists {
			continue
		}
		library, err := provider.LoadTypeLibrary(ctx, identity)
		if err != nil {
			return fmt.Errorf("project type libraries: resolve %q (%s): %w", reference.Name, reference.GUID, err)
		}
		if err := library.Validate(); err != nil {
			return fmt.Errorf("project type libraries: provider returned invalid library for %q: %w", reference.Name, err)
		}
		if !strings.EqualFold(strings.TrimSpace(library.Identity.GUID), strings.TrimSpace(identity.GUID)) ||
			strings.TrimSpace(library.Identity.Version) != strings.TrimSpace(identity.Version) ||
			strings.TrimSpace(library.Identity.LCID) != strings.TrimSpace(identity.LCID) {
			return fmt.Errorf("project type libraries: provider identity mismatch for reference %q", reference.Name)
		}
		seen[key] = struct{}{}
		staged = append(staged, library.Clone())
	}
	resolved, err := resolveTypeLibraryClosure(ctx, provider, staged)
	if err != nil {
		return err
	}
	p.TypeLibraries = resolved
	return nil
}

 
// memoizedTypeLibraryProvider shares successful and failed lookups across a
// project graph resolution. Each caller receives its own structural snapshot.
type memoizedTypeLibraryProvider struct {
	provider  typelib.Provider
	loaded    map[string]bool
	libraries map[string]*typelib.Library
	errors    map[string]error
}

func newMemoizedTypeLibraryProvider(provider typelib.Provider) *memoizedTypeLibraryProvider {
	return &memoizedTypeLibraryProvider{
		provider: provider,
		loaded:    make(map[string]bool),
		libraries: make(map[string]*typelib.Library),
		errors:    make(map[string]error),
	}
}

func (p *memoizedTypeLibraryProvider) LoadTypeLibrary(ctx context.Context, identity typelib.Identity) (*typelib.Library, error) {
	key := identity.Key()
	if p.loaded[key] {
		if err := p.errors[key]; err != nil {
			return nil, err
		}
		if library := p.libraries[key]; library != nil {
			return library.Clone(), nil
		}
		return nil, nil
	}

	library, err := p.provider.LoadTypeLibrary(ctx, identity)
	p.loaded[key] = true
	if err != nil {
		p.errors[key] = err
		return nil, err
	}
	if library != nil {
		p.libraries[key] = library.Clone()
		return library.Clone(), nil
	}
	return nil, nil
}

// ResolveTypeLibrariesGraph resolves type-library references for the complete
// loaded project-reference graph. Every project's new library slice is staged
// first; no Project is mutated unless every provider lookup and validation
// succeeds. Cycles and shared Project pointers are visited once.
func (p *Project) ResolveTypeLibrariesGraph(ctx context.Context, provider typelib.Provider) error {
	if p == nil {
		return fmt.Errorf("project type libraries: project is nil")
	}
	if ctx == nil {
		return fmt.Errorf("project type libraries: context is nil")
	}
	if provider == nil {
		return fmt.Errorf("project type libraries: provider is nil")
	}
	cachedProvider := newMemoizedTypeLibraryProvider(provider)

	type stagedProject struct {
		project   *Project
		libraries []*typelib.Library
	}
	staged := make([]stagedProject, 0)
	visitedProjects := make(map[*Project]bool)
	loaded := make(map[string]*typelib.Library)

	var stage func(*Project) error
	stage = func(current *Project) error {
		if current == nil || visitedProjects[current] {
			return nil
		}
		visitedProjects[current] = true
		if err := ctx.Err(); err != nil {
			return err
		}

		libraries := make([]*typelib.Library, 0, len(current.TypeLibraries)+len(current.References))
		seen := make(map[string]bool)
		for _, library := range current.TypeLibraries {
			if library == nil {
				return fmt.Errorf("project type libraries: project %q contains a nil library", current.Name)
			}
			if err := library.Validate(); err != nil {
				return fmt.Errorf("project type libraries: project %q existing library: %w", current.Name, err)
			}
			key := library.Identity.Key()
			if existing, exists := loaded[key]; exists && !reflect.DeepEqual(existing, library) {
				return fmt.Errorf("project type libraries: project %q has conflicting metadata for identity %q", current.Name, key)
			}
			if !seen[key] {
				seen[key] = true
				libraries = append(libraries, library.Clone())
				loaded[key] = library
			}
		}

		for _, reference := range current.References {
			if reference.Target != nil || strings.TrimSpace(reference.GUID) == "" {
				continue
			}
			identity := typelib.Identity{GUID: reference.GUID, Version: reference.Version, LCID: reference.LCID}
			key := identity.Key()
			if seen[key] {
				continue
			}
			library := loaded[key]
			if library == nil {
				var err error
				library, err = cachedProvider.LoadTypeLibrary(ctx, identity)
				if err != nil {
					return fmt.Errorf("project type libraries: project %q resolve %q (%s): %w", current.Name, reference.Name, reference.GUID, err)
				}
				if err := library.Validate(); err != nil {
					return fmt.Errorf("project type libraries: provider returned invalid library for %q: %w", reference.Name, err)
				}
				if !strings.EqualFold(strings.TrimSpace(library.Identity.GUID), strings.TrimSpace(identity.GUID)) ||
					strings.TrimSpace(library.Identity.Version) != strings.TrimSpace(identity.Version) ||
					strings.TrimSpace(library.Identity.LCID) != strings.TrimSpace(identity.LCID) {
					return fmt.Errorf("project type libraries: provider identity mismatch for reference %q", reference.Name)
				}
				loaded[key] = library
			}
			seen[key] = true
			libraries = append(libraries, library.Clone())
		}
		staged = append(staged, stagedProject{project: current, libraries: libraries})

		for _, reference := range current.References {
			if reference.Target != nil {
				if err := stage(reference.Target); err != nil {
					return err
				}
			}
		}
		return nil
	}

	if err := stage(p); err != nil {
		return err
	}
	// Resolve and validate each staged project's transitive Type Library
	// dependencies before publishing any project in the graph.
	resolvedProjects := make([]stagedProject, 0, len(staged))
	for _, item := range staged {
		resolved, err := resolveTypeLibraryClosure(ctx, cachedProvider, item.libraries)
		if err != nil {
			return fmt.Errorf("project %q: %w", item.project.Name, err)
		}
		resolvedProjects = append(resolvedProjects, stagedProject{project: item.project, libraries: resolved})
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, item := range resolvedProjects {
		item.project.TypeLibraries = item.libraries
	}
	return nil
}

// FindExternalType searches the successfully resolved type libraries in
// reference order. It returns the first matching exported type.
func (p *Project) FindExternalType(name string) (*typelib.Type, *typelib.Library, bool) {
	if p == nil {
		return nil, nil, false
	}
	for _, library := range p.TypeLibraries {
		if typ, ok := library.FindType(name); ok {
			return typ, library, true
		}
	}
	return nil, nil, false
}
