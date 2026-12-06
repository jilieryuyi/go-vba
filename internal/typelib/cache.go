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

	mu       sync.Mutex
	cache    map[string]*Library
	flights  map[string]*cacheLoad
	epoch    uint64
	versions map[string]uint64
}

type cacheLoad struct {
	done    chan struct{}
	epoch   uint64
	version uint64
	waiters int
	library *Library
	err     error
}

// NewCachingProvider wraps source with an initially empty cache.
func NewCachingProvider(source Provider) *CachingProvider {
	return &CachingProvider{
		source:   source,
		cache:    make(map[string]*Library),
		flights:  make(map[string]*cacheLoad),
		versions: make(map[string]uint64),
	}
}

// LoadTypeLibrary implements Provider. Successful, structurally valid snapshots
// are cached; errors and invalid snapshots are never cached. Concurrent cache
// misses for the same identity and cache generation share one source load.
// Returned snapshots remain independent; publication is protected against
// concurrent invalidation.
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
	p.mu.Lock()
	if cached := p.cache[key]; cached != nil {
		p.mu.Unlock()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return cached.Clone(), nil
	}
	epoch := p.epoch
	version := p.versions[key]
	if flight := p.flights[key]; flight != nil && flight.epoch == epoch && flight.version == version {
		flight.waiters++
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-flight.done:
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if flight.err != nil {
				return nil, flight.err
			}
			return flight.library.Clone(), nil
		}
	}
	flight := &cacheLoad{done: make(chan struct{}), epoch: epoch, version: version}
	if p.flights == nil {
		p.flights = make(map[string]*cacheLoad)
	}
	p.flights[key] = flight
	p.mu.Unlock()

	loaded, err := loadResolvedTypeLibrary(ctx, p.source, identity)
	if err == nil {
		err = loaded.Validate()
		if err != nil {
			err = fmt.Errorf("type library cache: source returned invalid library %q: %w", key, err)
		}
	}
	if err == nil {
		err = ctx.Err()
	}

	p.mu.Lock()
	if err == nil {
		flight.library = loaded.Clone()
		if p.epoch == epoch && p.versions[key] == version {
			if p.cache == nil {
				p.cache = make(map[string]*Library)
			}
			p.cache[key] = flight.library.Clone()
		}
	}
	flight.err = err
	if p.flights[key] == flight {
		delete(p.flights, key)
	}
	close(flight.done)
	p.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return flight.library.Clone(), nil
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
