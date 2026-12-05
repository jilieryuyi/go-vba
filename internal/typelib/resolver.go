package typelib

import (
	"context"
	"fmt"
	"strings"
)

// ResolveTypeReferenceWithProvider resolves a type reference across the
// declaring library and its explicitly declared references. Alias targets
// marked with BaseTypeLibrary are loaded through provider. Every hop is
// checked against the current library's References list; arbitrary library
// loading is never inferred from a type name.
func (l *Library) ResolveTypeReferenceWithProvider(ctx context.Context, provider Provider, name string) (TypeIdentity, error) {
	if l == nil {
		return TypeIdentity{}, fmt.Errorf("type library is nil")
	}
	if ctx == nil {
		return TypeIdentity{}, fmt.Errorf("type library resolver: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return TypeIdentity{}, err
	}
	visited := make(map[string]bool)
	return resolveTypeReference(ctx, provider, l, name, visited)
}

func resolveTypeReference(ctx context.Context, provider Provider, library *Library, name string, visited map[string]bool) (TypeIdentity, error) {
	if err := ctx.Err(); err != nil {
		return TypeIdentity{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return TypeIdentity{}, fmt.Errorf("type reference is empty")
	}
	typ, ok := library.FindType(name)
	if !ok {
		// An unqualified name absent from the declaring library is not enough
		// evidence to choose among referenced libraries with duplicate names.
		return TypeIdentity{Name: name}, nil
	}
	identity := typ.Identity(library.Identity)
	key := identity.Key()
	if visited[key] {
		return TypeIdentity{}, fmt.Errorf("cross-library type alias cycle at %q", typ.Name)
	}
	if typ.Kind != KindAlias {
		return identity, nil
	}
	target := strings.TrimSpace(typ.BaseType)
	if target == "" {
		return TypeIdentity{}, fmt.Errorf("type alias %q has no base type", typ.Name)
	}
	visited[key] = true
	defer delete(visited, key)
	if typ.BaseTypeLibrary == nil {
		return resolveTypeReference(ctx, provider, library, target, visited)
	}
	if provider == nil {
		return TypeIdentity{}, fmt.Errorf("type alias %q requires referenced library %q but no provider is configured", typ.Name, typ.BaseTypeLibrary.Key())
	}
	declared := false
	for _, reference := range library.References {
		if reference.Key() == typ.BaseTypeLibrary.Key() {
			declared = true
			break
		}
	}
	if !declared {
		return TypeIdentity{}, fmt.Errorf("type alias %q references undeclared type library %q", typ.Name, typ.BaseTypeLibrary.Key())
	}
	targetLibrary, err := provider.LoadTypeLibrary(ctx, *typ.BaseTypeLibrary)
	if err != nil {
		return TypeIdentity{}, fmt.Errorf("load referenced type library for alias %q: %w", typ.Name, err)
	}
	if _, exists := targetLibrary.FindType(target); !exists {
		return TypeIdentity{}, fmt.Errorf("type alias %q target %q is missing from referenced library %q", typ.Name, target, typ.BaseTypeLibrary.Key())
	}
	return resolveTypeReference(ctx, provider, targetLibrary, target, visited)
}
