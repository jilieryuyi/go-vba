package semantic

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

var ErrNilUDTDependencyProject = fmt.Errorf("UDT dependency graph project is nil")

// UDTDependencyNode identifies one user-defined type by its declaring project
// identity and module/name. Names alone are insufficient across VBA projects.
type UDTDependencyNode struct {
	ProjectIdentity string
	ProjectName     string
	ModuleName      string
	TypeName        string
}

// UDTDependencyEdge records a field whose declared type refers to another UDT.
type UDTDependencyEdge struct {
	From  UDTDependencyNode
	To    UDTDependencyNode
	Field string
}

// UDTDependencyCycle is a directed field-type cycle. Nodes repeats the first
// node at the end; Fields[i] labels the edge Nodes[i] -> Nodes[i+1].
type UDTDependencyCycle struct {
	Nodes  []UDTDependencyNode
	Fields []string
}

// UDTDependencyGraph is a deterministic dependency snapshot for UDTs in the
// root project and all transitively loaded project references.
type UDTDependencyGraph struct {
	Root   string
	Nodes  []UDTDependencyNode
	Edges  []UDTDependencyEdge
	Cycles []UDTDependencyCycle
}

func (g *UDTDependencyGraph) HasCycles() bool {
	return g != nil && len(g.Cycles) > 0
}

// BuildUDTDependencyGraph indexes UDT declarations in every reachable loaded
// project and resolves field types in the declaring project's own scope. A
// referenced UDT edge retains the referenced declaration's original identity.
// Unknown, intrinsic, object, Enum, and non-UDT field types do not create UDT
// dependency edges; declaration diagnostics remain responsible for invalid
// type references.
func BuildUDTDependencyGraph(root *project.Project) (*UDTDependencyGraph, error) {
	if root == nil {
		return nil, ErrNilUDTDependencyProject
	}
	projectGraph, err := BuildProjectReferenceGraph(root)
	if err != nil {
		return nil, err
	}
	graph := &UDTDependencyGraph{Root: root.Identity()}
	type projectIndex struct {
		model     *project.Project
		scopes    *ProjectScopes
		references *ProjectReferenceResolver
	}
	indexes := make(map[string]projectIndex, len(projectGraph.Projects))
	for _, model := range projectGraph.Projects {
		scopes, buildErr := BuildProjectScopes(model)
		if buildErr != nil {
			return nil, fmt.Errorf("project %s scopes: %w", model.Name, buildErr)
		}
		references, buildErr := BuildProjectReferenceResolver(model)
		if buildErr != nil {
			return nil, fmt.Errorf("project %s references: %w", model.Name, buildErr)
		}
		indexes[model.Identity()] = projectIndex{model: model, scopes: scopes, references: references}
	}
	nodesByKey := make(map[string]UDTDependencyNode)
	nodeKey := func(node UDTDependencyNode) string {
		return node.ProjectIdentity + "\x00" + normalizeName(node.ModuleName) + "\x00" + normalizeName(node.TypeName)
	}
	for _, item := range indexes {
		for declaration, scope := range item.scopes.Types {
			if declaration == nil || scope == nil {
				continue
			}
			node := UDTDependencyNode{
				ProjectIdentity: item.model.Identity(), ProjectName: item.model.Name,
				ModuleName: scope.Parent.Name, TypeName: declaration.Name,
			}
			nodesByKey[nodeKey(node)] = node
			graph.Nodes = append(graph.Nodes, node)
		}
	}
	for _, item := range indexes {
		for declaration, scope := range item.scopes.Types {
			if declaration == nil || scope == nil {
				continue
			}
			from := UDTDependencyNode{
				ProjectIdentity: item.model.Identity(), ProjectName: item.model.Name,
				ModuleName: scope.Parent.Name, TypeName: declaration.Name,
			}
			for _, field := range declaration.Fields {
				if field == nil || field.Type == nil {
					continue
				}
				resolved, resolveErr := item.scopes.ResolveTypeReference(from.ModuleName, field.Type)
				if resolveErr != nil && item.references != nil {
					if imported, _, importedErr := item.references.ResolveUnqualifiedType(field.Type.Name); importedErr == nil {
						resolved = imported
						resolveErr = nil
					}
				}
				if resolveErr != nil || resolved.Kind != UserDefinedType {
					continue
				}
				to := UDTDependencyNode{
					ProjectIdentity: resolved.ProjectIdentity,
					ProjectName: projectNameForIdentity(indexes, resolved.ProjectIdentity),
					ModuleName: resolved.ModuleName, TypeName: resolved.Name,
				}
				if _, exists := nodesByKey[nodeKey(to)]; !exists {
					// A type may be imported through an alias path not directly
					// reachable as a direct export; retain its declaration identity.
					nodesByKey[nodeKey(to)] = to
					graph.Nodes = append(graph.Nodes, to)
				}
				graph.Edges = append(graph.Edges, UDTDependencyEdge{From: from, To: to, Field: field.Name})
			}
		}
	}
	graph.Cycles = findUDTDependencyCycles(graph.Edges)
	return graph, nil
}

func projectNameForIdentity(indexes map[string]struct {
	model *project.Project
	scopes *ProjectScopes
	references *ProjectReferenceResolver
}, identity string) string {
	if item, ok := indexes[identity]; ok && item.model != nil {
		return item.model.Name
	}
	return identity
}

func findUDTDependencyCycles(edges []UDTDependencyEdge) []UDTDependencyCycle {
	adjacency := make(map[string][]UDTDependencyEdge)
	nodes := make(map[string]UDTDependencyNode)
	key := func(node UDTDependencyNode) string {
		return node.ProjectIdentity + "\x00" + normalizeName(node.ModuleName) + "\x00" + normalizeName(node.TypeName)
	}
	for _, edge := range edges {
		from, to := key(edge.From), key(edge.To)
		nodes[from], nodes[to] = edge.From, edge.To
		adjacency[from] = append(adjacency[from], edge)
	}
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
			next := key(edge.To)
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
				if start < 0 { continue }
				cycle := UDTDependencyCycle{}
				for _, value := range stack[start:] { cycle.Nodes = append(cycle.Nodes, nodes[value]) }
				cycle.Nodes = append(cycle.Nodes, nodes[next])
				for _, field := range stackFields[start:] { cycle.Fields = append(cycle.Fields, field) }
				cycle.Fields = append(cycle.Fields, edge.Field)
				signature := ""
				for _, value := range stack[start:] { signature += value + "\x01" }
				signature += edge.Field
				if !seen[signature] { seen[signature] = true; cycles = append(cycles, cycle) }
			}
		}
		stack = stack[:len(stack)-1]
		state[current] = 2
	}
	for from := range adjacency {
		if state[from] == 0 { visit(from) }
	}
	return cycles
}

// DiagnoseUDTDependencyCycles reports each discovered cycle as a stable
// semantic diagnostic. It is opt-in until the language's exact recursive UDT
// compatibility rules are finalized.
func DiagnoseUDTDependencyCycles(graph *UDTDependencyGraph) []source.Diagnostic {
	if graph == nil { return nil }
	var diagnostics []source.Diagnostic
	for _, cycle := range graph.Cycles {
		if len(cycle.Nodes) < 2 { continue }
		path := ""
		for index, node := range cycle.Nodes {
			if index > 0 { path += " -> " }
			path += node.ProjectName + "." + node.ModuleName + "." + node.TypeName
			if index < len(cycle.Fields) { path += "." + cycle.Fields[index] }
		}
		diagnostics = append(diagnostics, source.Diagnostic{
			Code: "SEM019", Severity: source.SeverityError,
			Message: "cyclic UDT field dependency: " + path,
		})
	}
	return diagnostics
}

var _ ast.Node
