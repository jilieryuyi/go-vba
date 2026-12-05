package typelib

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// Provider loads a type library by its stable registered identity.
// Implementations may use Windows OLE Automation, embedded metadata, or a
// user-supplied Office-kernel adapter; this package makes no OS assumptions.
type Provider interface {
	LoadTypeLibrary(ctx context.Context, identity Identity) (*Library, error)
}

 
// ResolveTypeReferenceWithProvider resolves aliases across declared Type Library
// references. Unlike ResolveTypeReference, it can follow BaseTypeLibrary into
// another library. Every loaded library is checked against the requested
// identity, and cycles are detected using library-qualified type identities.
func (l *Library) ResolveTypeReferenceWithProvider(ctx context.Context, provider Provider, name string) (string, *Type, error) {
	if l == nil {
		return "", nil, fmt.Errorf("type library is nil")
	}
	if ctx == nil {
		return "", nil, fmt.Errorf("type library resolution: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if provider == nil {
		return "", nil, fmt.Errorf("type library resolution: provider is nil")
	}
	currentLibrary := l
	currentName := strings.TrimSpace(name)
	if currentName == "" {
		return "", nil, fmt.Errorf("type reference is empty")
	}
	seen := make(map[string]struct{})
	for {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		typ, ok := currentLibrary.FindType(currentName)
		if !ok {
			return strings.ToLower(currentName), nil, nil
		}
		identity := typ.Identity(currentLibrary.Identity)
		if _, exists := seen[identity.Key()]; exists {
			return "", nil, fmt.Errorf("type alias cycle at %s.%s", currentLibrary.Identity.Key(), typ.Name)
		}
		seen[identity.Key()] = struct{}{}
		if typ.Kind != KindAlias {
			return identity.Key(), typ, nil
		}
		target := strings.TrimSpace(typ.BaseType)
		if target == "" {
			return "", nil, fmt.Errorf("type alias %q has no base type", typ.Name)
		}
		if typ.BaseTypeLibrary == nil {
			currentName = target
			continue
		}
		expected := *typ.BaseTypeLibrary
		declared := false
		for _, reference := range currentLibrary.References {
			if reference.Key() == expected.Key() {
				declared = true
				break
			}
		}
		if !declared {
			return "", nil, fmt.Errorf("resolve alias %q: referenced type library %q is not declared by %q",
				typ.Name, expected.Key(), currentLibrary.Identity.Key())
		}
		loaded, err := provider.LoadTypeLibrary(ctx, expected)
		if err != nil {
			return "", nil, fmt.Errorf("resolve alias %q through type library %q: %w", typ.Name, expected.Key(), err)
		}
		if loaded == nil {
			return "", nil, fmt.Errorf("resolve alias %q: provider returned a nil type library for %q", typ.Name, expected.Key())
		}
		if loaded.Identity.Key() != expected.Key() {
			return "", nil, fmt.Errorf("resolve alias %q: provider returned type library %q, want %q", typ.Name, loaded.Identity.Key(), expected.Key())
		}
		if err := loaded.Validate(); err != nil {
			return "", nil, fmt.Errorf("resolve alias %q: referenced type library %q is invalid: %w", typ.Name, expected.Key(), err)
		}
		if _, exists := loaded.FindType(target); !exists {
			return "", nil, fmt.Errorf("resolve alias %q: type %q does not exist in referenced library %q", typ.Name, target, expected.Key())
		}
		currentLibrary = loaded
		currentName = target
	}
}

// Registry is an in-memory Provider useful for tests, embedded libraries,
// and adapters that populate metadata from another source.
type Registry struct {
	mu        sync.RWMutex
	libraries map[string]*Library
}

// NewRegistry creates an empty type-library registry.
func NewRegistry() *Registry {
	return &Registry{libraries: make(map[string]*Library)}
}

// Register validates and registers an isolated structural snapshot.
// Re-registering the same identity replaces the previous snapshot.
func (r *Registry) Register(library *Library) error {
	if r == nil {
		return fmt.Errorf("type library registry is nil")
	}
	if err := library.Validate(); err != nil {
		return err
	}
	key := library.Identity.Key()
	if strings.Trim(key, "|") == "" {
		return fmt.Errorf("type library identity is empty")
	}
	snapshot := library.Clone()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.libraries == nil {
		r.libraries = make(map[string]*Library)
	}
	r.libraries[key] = snapshot
	return nil
}

// LoadTypeLibrary implements Provider. Each caller receives an independent
// structural snapshot so mutations cannot affect the registry or other callers.
func (r *Registry) LoadTypeLibrary(ctx context.Context, identity Identity) (*Library, error) {
	if ctx == nil {
		return nil, fmt.Errorf("type library registry: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil {
		return nil, fmt.Errorf("type library registry is nil")
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	library, ok := r.libraries[identity.Key()]
	if !ok {
		return nil, fmt.Errorf("type library %q version %q LCID %q is not registered", identity.GUID, identity.Version, identity.LCID)
	}
	return library.Clone(), nil
}
