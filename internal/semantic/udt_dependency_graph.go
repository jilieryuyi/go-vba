package semantic

import (
	"errors"
	"fmt"
	"sort"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
)

var (
	ErrNilUDTDependencyProject   = errors.New("UDT dependency graph project is nil")
	ErrInvalidUDTDependencyGraph = errors.New("invalid UDT dependency graph")
)

type UDTDependencyNode struct {
	ProjectIdentity string
	ProjectName     string
	ModuleName      string
	TypeName        string
}

type UDTFieldStorageKind uint8

const (
	UDTFieldStorageUnknown UDTFieldStorageKind = iota
	UDTFieldStorageInline
	UDTFieldStorageFixedArray
	UDTFieldStorageDynamicArray
)

type UDTDependencyEdge struct {
	From        UDTDependencyNode
	To          UDTDependencyNode
	Field       string
	StorageKind UDTFieldStorageKind
}

type UDTDependencyCycle struct {
	Nodes  []UDTDependencyNode
	Fields []string
}

type UDTDependencyGraph struct {
	Root         string
	Nodes        []UDTDependencyNode
	Edges        []UDTDependencyEdge
	Cycles       []UDTDependencyCycle
	LayoutCycles []UDTDependencyCycle
}

func (g *UDTDependencyGraph) HasCycles() bool {
	return g != nil && len(g.Cycles) > 0
}

func (g *UDTDependencyGraph) HasLayoutCycles() bool {
	return g != nil && len(g.LayoutCycles) > 0
}

// Validate checks graph referential integrity without imposing VBA legality rules.
func (g *UDTDependencyGraph) Validate() error {
	if g == nil {
		return fmt.Errorf("%w: graph is nil", ErrInvalidUDTDependencyGraph)
	}
	known := make(map[string]struct{}, len(g.Nodes))
	for _, node := range g.Nodes {
		key := udtNodeKey(node)
		if node.ProjectIdentity == "" || node.ModuleName == "" || node.TypeName == "" {
			return fmt.Errorf("%w: incomplete node identity", ErrInvalidUDTDependencyGraph)
		}
		if _, exists := known[key]; exists {
			return fmt.Errorf("%w: duplicate node %s.%s.%s", ErrInvalidUDTDependencyGraph, node.ProjectName, node.ModuleName, node.TypeName)
		}
		known[key] = struct{}{}
	}
	for _, edge := range g.Edges {
		if _, ok := known[udtNodeKey(edge.From)]; !ok {
			return fmt.Errorf("%w: edge source is not indexed", ErrInvalidUDTDependencyGraph)
		}
		if _, ok := known[udtNodeKey(edge.To)]; !ok {
			return fmt.Errorf("%w: edge target is not indexed", ErrInvalidUDTDependencyGraph)
		}
		if normalizeName(edge.Field) == "" {
			return fmt.Errorf("%w: edge field name is empty", ErrInvalidUDTDependencyGraph)
		}
		if edge.StorageKind > UDTFieldStorageDynamicArray {
			return fmt.Errorf("%w: unknown storage kind %d", ErrInvalidUDTDependencyGraph, edge.StorageKind)
		}
	}
	cycles := append(append([]UDTDependencyCycle(nil), g.Cycles...), g.LayoutCycles...)
	for _, cycle := range cycles {
		if len(cycle.Nodes) < 2 || len(cycle.Fields) != len(cycle.Nodes)-1 {
			return fmt.Errorf("%w: malformed cycle path", ErrInvalidUDTDependencyGraph)
		}
		for _, node := range cycle.Nodes {
			if _, ok := known[udtNodeKey(node)]; !ok {
				return fmt.Errorf("%w: cycle contains an unindexed node", ErrInvalidUDTDependencyGraph)
			}
		}
		if udtNodeKey(cycle.Nodes[0]) != udtNodeKey(cycle.Nodes[len(cycle.Nodes)-1]) {
			return fmt.Errorf("%w: cycle path is not closed", ErrInvalidUDTDependencyGraph)
		}
	}
	return nil
}

type udtProjectIndex struct {
	model      *project.Project
	scopes     *ProjectScopes
	references *ProjectReferenceResolver
}

func (node UDTDependencyNode) Identity() TypeIdentity {
	return TypeIdentity{
		Kind: UserDefinedType, ProjectIdentity: node.ProjectIdentity,
		ModuleName: node.ModuleName, Name: node.TypeName,
	}
}

func udtNodeKey(node UDTDependencyNode) string {
	return node.Identity().Key()
}

// BuildUDTDependencyGraph indexes UDT declarations in every transitively
// reachable loaded project. Field references are resolved in the declaring
// project's scope and retain the referenced declaration's project identity.
func BuildUDTDependencyGraph(root *project.Project) (*UDTDependencyGraph, error) {
	if root == nil {
		return nil, ErrNilUDTDependencyProject
	}
	projectGraph, err := BuildProjectReferenceGraph(root)
	if err != nil {
		return nil, err
	}
	graph := &UDTDependencyGraph{Root: root.Identity()}
	indexes := make(map[string]udtProjectIndex, len(projectGraph.Projects))
	names := make(map[string]string, len(projectGraph.Projects))
	for _, model := range projectGraph.Projects {
		scopes, buildErr := BuildProjectScopes(model)
		if buildErr != nil {
			return nil, fmt.Errorf("project %s scopes: %w", model.Name, buildErr)
		}
		references, buildErr := BuildProjectReferenceResolver(model)
		if buildErr != nil {
			return nil, fmt.Errorf("project %s references: %w", model.Name, buildErr)
		}
		indexes[model.Identity()] = udtProjectIndex{model: model, scopes: scopes, references: references}
		names[model.Identity()] = model.Name
	}
	nodesByKey := make(map[string]UDTDependencyNode)
	for _, model := range projectGraph.Projects {
		item := indexes[model.Identity()]
		for declaration, typeScope := range item.scopes.Types {
			if declaration == nil || typeScope == nil || typeScope.Parent == nil {
				continue
			}
			node := UDTDependencyNode{
				ProjectIdentity: model.Identity(), ProjectName: model.Name,
				ModuleName: typeScope.Parent.Name, TypeName: declaration.Name,
			}
			key := udtNodeKey(node)
			if _, exists := nodesByKey[key]; !exists {
				nodesByKey[key] = node
				graph.Nodes = append(graph.Nodes, node)
			}
		}
	}
	for _, model := range projectGraph.Projects {
		item := indexes[model.Identity()]
		for declaration, typeScope := range item.scopes.Types {
			if declaration == nil || typeScope == nil || typeScope.Parent == nil {
				continue
			}
			from := UDTDependencyNode{
				ProjectIdentity: model.Identity(), ProjectName: model.Name,
				ModuleName: typeScope.Parent.Name, TypeName: declaration.Name,
			}
			for _, field := range declaration.Fields {
				if field == nil || field.Type == nil {
					continue
				}
				var resolved ResolvedType
				var resolveErr error
				if len(field.Type.ProjectAliases) > 0 {
					if item.references == nil {
						resolveErr = ErrUnknownProjectReference
					} else {
						resolved, resolveErr = item.references.ResolveQualifiedTypeReference(field.Type)
					}
				} else {
					resolved, resolveErr = item.scopes.ResolveTypeReference(from.ModuleName, field.Type)
					if resolveErr != nil && item.references != nil {
						if imported, _, importedErr := item.references.ResolveUnqualifiedType(field.Type.Name); importedErr == nil {
							resolved, resolveErr = imported, nil
						}
					}
				}
				if resolveErr != nil || resolved.Kind != UserDefinedType {
					continue
				}
				to := UDTDependencyNode{
					ProjectIdentity: resolved.ProjectIdentity, ProjectName: names[resolved.ProjectIdentity],
					ModuleName: resolved.ModuleName, TypeName: resolved.Name,
				}
				if to.ProjectName == "" {
					to.ProjectName = to.ProjectIdentity
				}
				if _, exists := nodesByKey[udtNodeKey(to)]; !exists {
					nodesByKey[udtNodeKey(to)] = to
					graph.Nodes = append(graph.Nodes, to)
				}
				storageKind := UDTFieldStorageInline
				if field.IsArray {
					shapeOnly := *field
					if len(field.Type.ProjectAliases) > 0 {
						shapeOnly.Type = nil
					}
					descriptor, arrayErr := item.scopes.ResolveArrayTypeDescriptor(from.ModuleName, &shapeOnly)
					switch {
					case arrayErr != nil:
						storageKind = UDTFieldStorageUnknown
					case descriptor.Dynamic:
						storageKind = UDTFieldStorageDynamicArray
					default:
						storageKind = UDTFieldStorageFixedArray
					}
				}
				graph.Edges = append(graph.Edges, UDTDependencyEdge{
					From: from, To: to, Field: field.Name, StorageKind: storageKind,
				})
			}
		}
	}
	sort.Slice(graph.Nodes, func(i, j int) bool {
		return udtNodeKey(graph.Nodes[i]) < udtNodeKey(graph.Nodes[j])
	})
	sort.Slice(graph.Edges, func(i, j int) bool {
		left, right := graph.Edges[i], graph.Edges[j]
		if udtNodeKey(left.From) != udtNodeKey(right.From) {
			return udtNodeKey(left.From) < udtNodeKey(right.From)
		}
		if normalizeName(left.Field) != normalizeName(right.Field) {
			return normalizeName(left.Field) < normalizeName(right.Field)
		}
		return udtNodeKey(left.To) < udtNodeKey(right.To)
	})
	graph.Cycles = findUDTDependencyCycles(graph.Edges)
	layoutEdges := make([]UDTDependencyEdge, 0, len(graph.Edges))
	for _, edge := range graph.Edges {
		if edge.StorageKind == UDTFieldStorageInline || edge.StorageKind == UDTFieldStorageFixedArray {
			layoutEdges = append(layoutEdges, edge)
		}
	}
	graph.LayoutCycles = findUDTDependencyCycles(layoutEdges)
	if err := graph.Validate(); err != nil {
		return nil, err
	}
	return graph, nil
}

func findUDTDependencyCycles(edges []UDTDependencyEdge) []UDTDependencyCycle {
	adjacency := make(map[string][]UDTDependencyEdge)
	nodes := make(map[string]UDTDependencyNode)
	for _, edge := range edges {
		from, to := udtNodeKey(edge.From), udtNodeKey(edge.To)
		nodes[from], nodes[to] = edge.From, edge.To
		adjacency[from] = append(adjacency[from], edge)
	}
	keys := make([]string, 0, len(adjacency))
	for key := range adjacency {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	state := make(map[string]uint8)
	stack := make([]string, 0)
	stackFields := make([]string, 0)
	var cycles []UDTDependencyCycle
	seen := make(map[string]bool)
	var visit func(string)
	visit = func(current string) {
		state[current] = 1
		stack = append(stack, current)
		for _, edge := range adjacency[current] {
			next := udtNodeKey(edge.To)
			switch state[next] {
			case 0:
				stackFields = append(stackFields, edge.Field)
				visit(next)
				stackFields = stackFields[:len(stackFields)-1]
			case 1:
				start := -1
				for index, value := range stack {
					if value == next {
						start = index
						break
					}
				}
				if start < 0 {
					continue
				}
				cycle := UDTDependencyCycle{}
				for _, value := range stack[start:] {
					cycle.Nodes = append(cycle.Nodes, nodes[value])
				}
				cycle.Nodes = append(cycle.Nodes, nodes[next])
				for _, field := range stackFields[start:] {
					cycle.Fields = append(cycle.Fields, field)
				}
				cycle.Fields = append(cycle.Fields, edge.Field)
				signature := ""
				for _, value := range stack[start:] {
					signature += value + "\x01"
				}
				signature += edge.Field
				if !seen[signature] {
					seen[signature] = true
					cycles = append(cycles, cycle)
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[current] = 2
	}
	for _, key := range keys {
		if state[key] == 0 {
			visit(key)
		}
	}
	return cycles
}

// DiagnoseUDTLayoutCycles reports only cycles that imply recursive inline layout.
// It remains opt-in until the supported VBA dialect's recursive UDT rules are finalized.
func DiagnoseUDTLayoutCycles(graph *UDTDependencyGraph) []source.Diagnostic {
	if graph == nil {
		return nil
	}
	copy := *graph
	copy.Cycles = graph.LayoutCycles
	return DiagnoseUDTDependencyCycles(&copy)
}

// DiagnoseUDTDependencyCycles is opt-in while recursive UDT compatibility
// rules are being finalized. It emits one SEM019 error for each detected cycle.
func DiagnoseUDTDependencyCycles(graph *UDTDependencyGraph) []source.Diagnostic {
	if graph == nil {
		return nil
	}
	var diagnostics []source.Diagnostic
	for _, cycle := range graph.Cycles {
		if len(cycle.Nodes) < 2 {
			continue
		}
		path := ""
		for index, node := range cycle.Nodes {
			if index > 0 {
				path += " -> "
			}
			path += node.ProjectName + "." + node.ModuleName + "." + node.TypeName
			if index < len(cycle.Fields) {
				path += "." + cycle.Fields[index]
			}
		}
		diagnostics = append(diagnostics, source.Diagnostic{
			Code: "SEM019", Severity: source.SeverityError,
			Message: "cyclic UDT field dependency: " + path,
		})
	}
	return diagnostics
}
