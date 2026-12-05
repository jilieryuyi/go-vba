package typelib

import (
	"context"
	"fmt"
	"sync"
)

// CachingProvider decorates a Provider with a concurrency-safe snapshot cache.
// Cache entries are isolated from both the source provider and callers.
type CachingProvider struct {
	source Provider

	mu       sync.RWMutex
	cache    map[string]*Library
	epoch    uint64
	versions map[string]uint64
}

// NewCachingProvider wraps source with an initially empty cache.
func NewCachingProvider(source Provider) *CachingProvider {
	return &CachingProvider{
		source:   source,
		cache:    make(map[string]*Library),
		versions: make(map[string]uint64),
	}
}

// LoadTypeLibrary implements Provider. Successful, structurally valid snapshots
// are cached; errors and invalid snapshots are never cached. Concurrent cache
// misses may perform duplicate source loads, but all returned snapshots remain
// independent and cache publication is protected against concurrent invalidation.
func (p *CachingProvider) LoadTypeLibrary(ctx context.Context, identity Identity) (*Library, error) {
	if ctx == nil {
		return nil, fmt.Errorf("type library cache: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("type library cache is nil")
	}
	if p.source == nil {
		return nil, fmt.Errorf("type library cache: source provider is nil")
	}

	key := identity.Key()
	p.mu.RLock()
	cached := p.cache[key]
	p.mu.RUnlock()
	if cached != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return cached.Clone(), nil
	}

	p.mu.RLock()
	epoch := p.epoch
	version := p.versions[key]
	p.mu.RUnlock()

	loaded, err := loadResolvedTypeLibrary(ctx, p.source, identity)
	if err != nil {
		return nil, err
	}
	if err := loaded.Validate(); err != nil {
		return nil, fmt.Errorf("type library cache: source returned invalid library %q: %w", key, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	snapshot := loaded.Clone()
	p.mu.Lock()
	if p.epoch == epoch && p.versions[key] == version {
		if p.cache == nil {
			p.cache = make(map[string]*Library)
		}
		p.cache[key] = snapshot
	}
	p.mu.Unlock()
	return snapshot.Clone(), nil
}

// Invalidate removes one identity from the cache. An in-flight load started
// before invalidation is prevented from repopulating that entry.
func (p *CachingProvider) Invalidate(identity Identity) {
	if p == nil {
		return
	}
	key := identity.Key()
	p.mu.Lock()
	delete(p.cache, key)
	if p.versions == nil {
		p.versions = make(map[string]uint64)
	}
	p.versions[key]++
	p.mu.Unlock()
}

// Clear removes all cached snapshots. In-flight loads started before Clear
// cannot repopulate the cache after it returns.
func (p *CachingProvider) Clear() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.cache = make(map[string]*Library)
	p.epoch++
	p.mu.Unlock()
}
