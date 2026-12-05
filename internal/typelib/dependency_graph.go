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
	stack := make([]Identity, 0, 8)

	var visit func(*Library) error
	visit = func(library *Library) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		key := library.Identity.Key()
		switch state[key] {
		case 2:
			return nil
		case 1:
			return dependencyCycleError(stack, library.Identity)
		}
		state[key] = 1
		stack = append(stack, library.Identity)

		references := append([]Identity(nil), library.References...)
		sort.Slice(references, func(i, j int) bool {
			return references[i].Key() < references[j].Key()
		})
		for _, reference := range references {
			if err := ctx.Err(); err != nil {
				return err
			}
			dependencyKey := reference.Key()
			switch state[dependencyKey] {
			case 1:
				return dependencyCycleError(stack, reference)
			case 2:
				continue
			}
			dependency, err := provider.LoadTypeLibrary(ctx, reference)
			if err != nil {
				return fmt.Errorf("load dependency %q of %q: %w", reference.Key(), library.Identity.Key(), err)
			}
			if dependency == nil {
				return fmt.Errorf("load dependency %q of %q: provider returned nil library", reference.Key(), library.Identity.Key())
			}
			if dependency.Identity.Key() != dependencyKey {
				return fmt.Errorf("load dependency %q: provider returned mismatched identity %q", dependencyKey, dependency.Identity.Key())
			}
			if err := dependency.Validate(); err != nil {
				return fmt.Errorf("load dependency %q: invalid library: %w", dependencyKey, err)
			}
			if err := visit(dependency); err != nil {
				return err
			}
		}

		stack = stack[:len(stack)-1]
		state[key] = 2
		graph.Libraries[key] = library.Clone()
		graph.Order = append(graph.Order, library.Identity)
		return nil
	}

	if err := visit(root); err != nil {
		return nil, err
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
