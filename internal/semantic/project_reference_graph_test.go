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
		Identities: []string{a.Identity(), b.Identity(), c.Identity(), a.Identity()},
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


func TestBuildProjectReferenceGraphDisambiguatesSameNamedProjectsByIdentity(t *testing.T) {
	root := graphProject(t, "Root", "{GRAPH-DUP-ROOT}")
	first := graphProject(t, "Shared", "{GRAPH-DUP-FIRST}")
	second := graphProject(t, "Shared", "{GRAPH-DUP-SECOND}")
	if err := root.AddProjectReference("First", first); err != nil {
		t.Fatal(err)
	}
	if err := first.AddProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	if err := second.AddProjectReference("Back", root); err != nil {
		t.Fatal(err)
	}

	graph, err := BuildProjectReferenceGraph(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Cycles) != 1 {
		t.Fatalf("cycles = %#v, want one cycle", graph.Cycles)
	}
	cycle := graph.Cycles[0]
	if !reflect.DeepEqual(cycle.Projects, []string{"Root", "Shared", "Shared", "Root"}) {
		t.Fatalf("display path = %#v", cycle.Projects)
	}
	wantIdentities := []string{root.Identity(), first.Identity(), second.Identity(), root.Identity()}
	if !reflect.DeepEqual(cycle.Identities, wantIdentities) {
		t.Fatalf("identity path = %#v, want %#v", cycle.Identities, wantIdentities)
	}
	if !reflect.DeepEqual(cycle.Aliases, []string{"First", "Second", "Back"}) {
		t.Fatalf("alias path = %#v", cycle.Aliases)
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
