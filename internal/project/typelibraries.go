package project

import (
	"context"
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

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
	seen := make(map[string]struct{}, len(p.TypeLibraries)+len(p.References))
	for _, library := range p.TypeLibraries {
		if library == nil {
			return fmt.Errorf("project type libraries: existing library is nil")
		}
		if err := library.Validate(); err != nil {
			return fmt.Errorf("project type libraries: existing library: %w", err)
		}
		key := library.Identity.Key()
		if _, exists := seen[key]; !exists {
			seen[key] = struct{}{}
			staged = append(staged, library.Clone())
		}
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
	if err := ctx.Err(); err != nil {
		return err
	}
	p.TypeLibraries = staged
	return nil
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

	type stagedProject struct {
		project  *Project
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
				library, err = provider.LoadTypeLibrary(ctx, identity)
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
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, item := range staged {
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
