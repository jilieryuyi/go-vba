package semantic

import (
	"errors"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/project"
)

var ErrNilProjectReferenceGraph = errors.New("project reference graph root is nil")

// ProjectReferenceEdge describes one loaded project-reference edge. Alias is
// the name visible to the importing project; project identities remain the
// authoritative type-ownership keys.
type ProjectReferenceEdge struct {
	FromIdentity string
	FromName     string
	Alias        string
	ToIdentity   string
	ToName       string
}

// ProjectReferenceCycle describes a directed cycle. Projects contains the
// project names in traversal order and repeats the first project at the end.
// Aliases[i] is the reference alias used to move Projects[i] to Projects[i+1].
type ProjectReferenceCycle struct {
	// Projects contains display names in traversal order and repeats the first
	// project at the end. Names are not unique across independently loaded
	// projects, so Identities is the authoritative parallel sequence.
	Projects   []string
	Identities []string
	Aliases    []string
}

// ProjectReferenceGraph is a deterministic, loaded-project view of a root
// project's transitive reference graph. Unloaded metadata-only references are
// intentionally omitted. The graph preserves every edge present in loaded
// metadata, including legacy duplicate-target aliases; Project.AddReference
// rejects creating those duplicates through the public mutation API.
type ProjectReferenceGraph struct {
	Root     string
	Projects []*project.Project
	Edges    []ProjectReferenceEdge
	Cycles   []ProjectReferenceCycle
}

// HasCycles reports whether the loaded graph contains at least one directed
// reference cycle. Cycles are reported, not rejected: callers decide whether a
// host's project-loading policy permits mutually-referencing projects.
func (g *ProjectReferenceGraph) HasCycles() bool {
	return g != nil && len(g.Cycles) != 0
}

// BuildProjectReferenceGraph walks all loaded references reachable from root.
// Each project is indexed once by Project.Identity; edges preserve declaration
// order. A depth-first back-edge produces a cycle with its corresponding alias
// path. The traversal never recursively builds semantic scopes, so cycles are
// safe to inspect before semantic analysis.
func BuildProjectReferenceGraph(root *project.Project) (*ProjectReferenceGraph, error) {
	if root == nil {
		return nil, ErrNilProjectReferenceGraph
	}
	graph := &ProjectReferenceGraph{Root: root.Identity()}
	state := make(map[string]uint8) // 0 unseen, 1 active, 2 complete
	stack := make([]*project.Project, 0)
	stackEdges := make([]ProjectReferenceEdge, 0)
	cycleKeys := make(map[string]bool)

	var visit func(*project.Project)
	visit = func(current *project.Project) {
		identity := current.Identity()
		if state[identity] == 2 {
			return
		}
		state[identity] = 1
		graph.Projects = append(graph.Projects, current)
		stack = append(stack, current)
		// Record every edge declared by this project before descending, so the
		// edge list preserves the declaration order of each project's
		// references instead of interleaving them with nested traversals.
		for _, reference := range current.References {
			target := reference.Target
			if target == nil {
				continue
			}
			graph.Edges = append(graph.Edges, ProjectReferenceEdge{
				FromIdentity: identity, FromName: current.Name,
				Alias: reference.Name, ToIdentity: target.Identity(), ToName: target.Name,
			})
		}
		for _, reference := range current.References {
			target := reference.Target
			if target == nil {
				continue
			}
			edge := ProjectReferenceEdge{
				FromIdentity: identity, FromName: current.Name,
				Alias: reference.Name, ToIdentity: target.Identity(), ToName: target.Name,
			}
			switch state[edge.ToIdentity] {
			case 0:
				stackEdges = append(stackEdges, edge)
				visit(target)
				stackEdges = stackEdges[:len(stackEdges)-1]
			case 1:
				start := -1
				for index, ancestor := range stack {
					if ancestor.Identity() == edge.ToIdentity {
						start = index
						break
					}
				}
				if start < 0 {
					continue
				}
				cycle := ProjectReferenceCycle{}
				for index := start; index < len(stack); index++ {
					cycle.Projects = append(cycle.Projects, stack[index].Name)
					cycle.Identities = append(cycle.Identities, stack[index].Identity())
				}
				cycle.Projects = append(cycle.Projects, target.Name)
				cycle.Identities = append(cycle.Identities, target.Identity())
				for index := start; index < len(stackEdges); index++ {
					cycle.Aliases = append(cycle.Aliases, stackEdges[index].Alias)
				}
				cycle.Aliases = append(cycle.Aliases, reference.Name)
				key := strings.Join(cycle.Identities, "\x00") + "\x01" + strings.Join(cycle.Aliases, "\x00")
				if !cycleKeys[key] {
					cycleKeys[key] = true
					graph.Cycles = append(graph.Cycles, cycle)
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[identity] = 2
	}
	visit(root)
	return graph, nil
}
