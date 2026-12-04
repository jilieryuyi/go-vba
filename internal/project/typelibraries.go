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
