package typelib

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// DependencyGraph is an immutable-by-convention snapshot of a Type Library
// dependency closure. Order is dependency-first: every referenced library
// appears before the library that depends on it. Libraries is keyed by
// Identity.Key and contains independent structural snapshots.
type DependencyGraph struct {
	Root      Identity
	Order     []Identity
	Libraries map[string]*Library
}

// BuildDependencyGraph loads the transitive closure of root.References.
//
// Each library is loaded at most once, shared dependencies are represented by
// one node, and cycles are rejected with a readable dependency path. The
// provider's returned identity must exactly match the requested identity;
// silently substituting a different registered version is unsafe for type
// resolution. The root is supplied by the caller and is never reloaded.
func BuildDependencyGraph(ctx context.Context, provider Provider, root *Library) (*DependencyGraph, error) {
	if ctx == nil {
		return nil, fmt.Errorf("type library dependency graph: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("type library dependency graph: root library is nil")
	}
	if provider == nil && len(root.References) > 0 {
		return nil, fmt.Errorf("type library dependency graph: provider is required for %d root references", len(root.References))
	}
	if err := root.Validate(); err != nil {
		return nil, fmt.Errorf("type library dependency graph: invalid root: %w", err)
	}

	graph := &DependencyGraph{
		Root: root.Identity,
		Libraries: make(map[string]*Library),
	}
	state := make(map[string]uint8) // 1 = visiting, 2 = complete
	type frame struct {
		library    *Library
		references []Identity
		next       int
	}
	makeFrame := func(library *Library) frame {
		references := append([]Identity(nil), library.References...)
		sort.Slice(references, func(i, j int) bool {
			return references[i].Key() < references[j].Key()
		})
		return frame{library: library, references: references}
	}

	rootKey := root.Identity.Key()
	state[rootKey] = 1
	stack := []frame{makeFrame(root)}
	for len(stack) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		current := &stack[len(stack)-1]
		if current.next < len(current.references) {
			reference := current.references[current.next]
			current.next++
			dependencyKey := reference.Key()
			switch state[dependencyKey] {
			case 1:
				cycle := make([]Identity, 0, len(stack))
				for _, item := range stack {
					cycle = append(cycle, item.library.Identity)
				}
				return nil, dependencyCycleError(cycle, reference)
			case 2:
				continue
			}

			dependency, err := provider.LoadTypeLibrary(ctx, reference)
			if err != nil {
				return nil, fmt.Errorf("load dependency %q of %q: %w", dependencyKey, current.library.Identity.Key(), err)
			}
			if dependency == nil {
				return nil, fmt.Errorf("load dependency %q of %q: provider returned nil library", dependencyKey, current.library.Identity.Key())
			}
			if dependency.Identity.Key() != dependencyKey {
				return nil, fmt.Errorf("load dependency %q: provider returned mismatched identity %q", dependencyKey, dependency.Identity.Key())
			}
			if err := dependency.Validate(); err != nil {
				return nil, fmt.Errorf("load dependency %q: invalid library: %w", dependencyKey, err)
			}
			state[dependencyKey] = 1
			stack = append(stack, makeFrame(dependency))
			continue
		}

		key := current.library.Identity.Key()
		graph.Libraries[key] = current.library.Clone()
		graph.Order = append(graph.Order, current.library.Identity)
		state[key] = 2
		stack = stack[:len(stack)-1]
	}

	return graph, nil
}

func dependencyCycleError(stack []Identity, repeated Identity) error {
	start := 0
	for i := range stack {
		if stack[i].Key() == repeated.Key() {
			start = i
			break
		}
	}
	path := make([]string, 0, len(stack)-start+1)
	for _, identity := range stack[start:] {
		path = append(path, identity.Key())
	}
	path = append(path, repeated.Key())
	return fmt.Errorf("type library dependency cycle: %s", strings.Join(path, " -> "))
}


 
// Validate checks the public graph snapshot for structural consistency. The
// graph's fields are exported for inspection and serialization, so callers
// may mutate them; consumers must not assume that a previously built graph
// remains trustworthy forever.
func (g *DependencyGraph) Validate() error {
	if g == nil {
		return fmt.Errorf("type library dependency graph is nil")
	}
	if len(g.Order) == 0 {
		return fmt.Errorf("type library dependency graph has no ordered libraries")
	}
	// The per-entry and unordered-library checks below already cover both
	// directions of a length mismatch, and they report which identity is
	// actually missing or stray. A coarse count comparison here would mask
	// those diagnostics.
	positions := make(map[string]int, len(g.Order))
	for index, identity := range g.Order {
		key := identity.Key()
		if _, exists := positions[key]; exists {
			return fmt.Errorf("type library dependency graph repeats identity %q in order", key)
		}
		library, exists := g.Libraries[key]
		if !exists || library == nil {
			return fmt.Errorf("type library dependency graph order references missing library %q", key)
		}
		if library.Identity.Key() != key {
			return fmt.Errorf("type library dependency graph key %q contains library identity %q", key, library.Identity.Key())
		}
		if err := library.Validate(); err != nil {
			return fmt.Errorf("type library dependency graph library %q is invalid: %w", key, err)
		}
		positions[key] = index
	}
	for key, library := range g.Libraries {
		if library == nil {
			return fmt.Errorf("type library dependency graph contains nil library at %q", key)
		}
		if _, exists := positions[key]; !exists {
			return fmt.Errorf("type library dependency graph contains unordered library %q", key)
		}
		if library.Identity.Key() != key {
			return fmt.Errorf("type library dependency graph key %q contains library identity %q", key, library.Identity.Key())
		}
		for _, reference := range library.References {
			dependencyKey := reference.Key()
			dependencyPosition, exists := positions[dependencyKey]
			if !exists {
				return fmt.Errorf("type library dependency graph library %q has missing dependency %q", key, dependencyKey)
			}
			if dependencyPosition >= positions[key] {
				return fmt.Errorf("type library dependency graph order places dependency %q after dependent %q", dependencyKey, key)
			}
		}
	}
	if g.Order[len(g.Order)-1].Key() != g.Root.Key() {
		return fmt.Errorf("type library dependency graph root %q is not the final dependency-first entry", g.Root.Key())
	}
	return nil
}

// Library returns an independent snapshot for the requested identity.
func (g *DependencyGraph) Library(identity Identity) (*Library, bool) {
	if g == nil {
		return nil, false
	}
	library, ok := g.Libraries[identity.Key()]
	if !ok {
		return nil, false
	}
	return library.Clone(), true
}
