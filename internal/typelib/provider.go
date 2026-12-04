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
