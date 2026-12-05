package typelib

import (
	"context"
	"fmt"
)

// ValidateWithProvider captures the complete declared dependency closure once,
// then performs all cross-library validation against those stable snapshots.
// This prevents a mutable Provider from returning different metadata for
// repeated references during one validation pass.
func (l *Library) ValidateWithProvider(ctx context.Context, provider Provider) error {
	if l == nil {
		return fmt.Errorf("type library validator: library is nil")
	}
	graph, err := BuildDependencyGraph(ctx, provider, l)
	if err != nil {
		return err
	}
	return l.ValidateWithDependencyGraph(ctx, graph)
}

// ValidateWithDependencyGraph validates this library against a previously
// captured dependency closure. It avoids consulting the underlying Provider
// repeatedly and ensures every cross-library lookup in this validation pass
// observes the same dependency snapshots.
//
// The graph must have been built for this library's exact identity. The
// receiver remains the authoritative root snapshot; only referenced
// libraries are served from the graph.
func (l *Library) ValidateWithDependencyGraph(ctx context.Context, graph *DependencyGraph) error {
	if l == nil {
		return fmt.Errorf("type library graph validator: library is nil")
	}
	if graph == nil {
		return fmt.Errorf("type library graph validator: dependency graph is nil")
	}
	if err := graph.Validate(); err != nil {
		return fmt.Errorf("type library graph validator: invalid dependency graph: %w", err)
	}
	if graph.Root.Key() != l.Identity.Key() {
		return fmt.Errorf("type library graph validator: graph root %q does not match library %q", graph.Root.Key(), l.Identity.Key())
	}
	if ctx == nil {
		return fmt.Errorf("type library graph validator: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return l.validateWithProvider(ctx, dependencyGraphProvider{graph: graph})
}

type dependencyGraphProvider struct {
	graph *DependencyGraph
}

func (p dependencyGraphProvider) LoadTypeLibrary(ctx context.Context, identity Identity) (*Library, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.graph == nil {
		return nil, fmt.Errorf("type library dependency graph is nil")
	}
	library, ok := p.graph.Library(identity)
	if !ok {
		return nil, fmt.Errorf("type library %q is not present in dependency graph rooted at %q", identity.Key(), p.graph.Root.Key())
	}
	if library.Identity.Key() != identity.Key() {
		return nil, fmt.Errorf("dependency graph identity mismatch: requested %q, stored %q", identity.Key(), library.Identity.Key())
	}
	return library, nil
}
