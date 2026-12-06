package semantic

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/project"
)

func graphProject(t *testing.T, name, guid string) *project.Project {
	t.Helper()
	p, err := project.New(name)
	if err != nil {
		t.Fatal(err)
	}
	p.GUID = guid
	return p
}

func TestBuildProjectReferenceGraphFindsTransitiveCycle(t *testing.T) {
	a := graphProject(t, "A", "{GRAPH-A}")
	b := graphProject(t, "B", "{GRAPH-B}")
	c := graphProject(t, "C", "{GRAPH-C}")
	if err := a.AddProjectReference("ToB", b); err != nil { t.Fatal(err) }
	if err := b.AddProjectReference("ToC", c); err != nil { t.Fatal(err) }
	if err := c.AddProjectReference("BackToA", a); err != nil { t.Fatal(err) }

	graph, err := BuildProjectReferenceGraph(a)
	if err != nil { t.Fatal(err) }
	if !graph.HasCycles() { t.Fatal("expected a transitive cycle") }
	if len(graph.Projects) != 3 || len(graph.Edges) != 3 {
		t.Fatalf("graph sizes: projects=%d edges=%d", len(graph.Projects), len(graph.Edges))
	}
	want := ProjectReferenceCycle{
		Projects: []string{"A", "B", "C", "A"},
		Aliases: []string{"ToB", "ToC", "BackToA"},
	}
	if !reflect.DeepEqual(graph.Cycles[0], want) {
		t.Fatalf("cycle = %#v, want %#v", graph.Cycles[0], want)
	}
}

func TestBuildProjectReferenceGraphKeepsAcyclicDiamondAndDuplicateEdges(t *testing.T) {
	root := graphProject(t, "Root", "{GRAPH-ROOT}")
	left := graphProject(t, "Left", "{GRAPH-LEFT}")
	right := graphProject(t, "Right", "{GRAPH-RIGHT}")
	shared := graphProject(t, "Shared", "{GRAPH-SHARED}")
	for _, edge := range []struct{ from *project.Project; alias string; to *project.Project }{
		{root, "L", left}, {root, "R", right}, {root, "LAgain", left},
		{left, "Shared", shared}, {right, "Shared", shared},
	} {
		if err := edge.from.AddProjectReference(edge.alias, edge.to); err != nil { t.Fatal(err) }
	}
	graph, err := BuildProjectReferenceGraph(root)
	if err != nil { t.Fatal(err) }
	if graph.HasCycles() { t.Fatalf("unexpected cycles: %#v", graph.Cycles) }
	if len(graph.Projects) != 4 { t.Fatalf("projects = %d, want 4", len(graph.Projects)) }
	if len(graph.Edges) != 5 { t.Fatalf("edges = %d, want 5", len(graph.Edges)) }
	if graph.Edges[0].Alias != "L" || graph.Edges[2].Alias != "LAgain" {
		t.Fatalf("declared edge order was not preserved: %#v", graph.Edges)
	}
}

func TestBuildProjectReferenceGraphFindsSelfReferenceAndRejectsNil(t *testing.T) {
	self := graphProject(t, "Self", "{GRAPH-SELF}")
	if err := self.AddProjectReference("SelfRef", self); err != nil { t.Fatal(err) }
	graph, err := BuildProjectReferenceGraph(self)
	if err != nil { t.Fatal(err) }
	if len(graph.Cycles) != 1 || !reflect.DeepEqual(graph.Cycles[0].Projects, []string{"Self", "Self"}) {
		t.Fatalf("self cycle = %#v", graph.Cycles)
	}
	if _, err := BuildProjectReferenceGraph(nil); !errors.Is(err, ErrNilProjectReferenceGraph) {
		t.Fatalf("nil root error = %v", err)
	}
}
