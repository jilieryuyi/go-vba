package typelib

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type graphTestProvider struct {
	libraries map[string]*Library
	calls map[string]int
	err error
}

func (p *graphTestProvider) LoadTypeLibrary(ctx context.Context, identity Identity) (*Library, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.calls == nil { p.calls = make(map[string]int) }
	p.calls[identity.Key()]++
	if p.err != nil { return nil, p.err }
	library := p.libraries[identity.Key()]
	if library == nil { return nil, errors.New("missing test library") }
	return library.Clone(), nil
}

func graphTestLibrary(guid string, refs ...Identity) *Library {
	return &Library{
		Identity: Identity{GUID: guid, Version: "1", LCID: "0"},
		Name: guid,
		References: append([]Identity(nil), refs...),
	}
}

func TestBuildDependencyGraphOrdersSharedDependenciesOnce(t *testing.T) {
	a := Identity{GUID: "{A}", Version: "1", LCID: "0"}
	b := Identity{GUID: "{B}", Version: "1", LCID: "0"}
	c := Identity{GUID: "{C}", Version: "1", LCID: "0"}
	d := Identity{GUID: "{D}", Version: "1", LCID: "0"}
	root := graphTestLibrary(a.GUID, b, c)
	provider := &graphTestProvider{libraries: map[string]*Library{
		b.Key(): graphTestLibrary(b.GUID, d),
		c.Key(): graphTestLibrary(c.GUID, d),
		d.Key(): graphTestLibrary(d.GUID),
	}}

	graph, err := BuildDependencyGraph(context.Background(), provider, root)
	if err != nil { t.Fatal(err) }
	if len(graph.Order) != 4 || graph.Order[0].Key() != d.Key() ||
		graph.Order[3].Key() != a.Key() {
		t.Fatalf("dependency-first order = %#v", graph.Order)
	}
	if provider.calls[d.Key()] != 1 {
		t.Fatalf("shared dependency loaded %d times, want once", provider.calls[d.Key()])
	}
	if len(graph.Libraries) != 4 {
		t.Fatalf("graph has %d libraries, want 4", len(graph.Libraries))
	}
	copy, ok := graph.Library(d)
	if !ok { t.Fatal("dependency lookup failed") }
	copy.Name = "mutated"
	if graph.Libraries[d.Key()].Name != d.GUID {
		t.Fatal("Library accessor exposed graph-owned snapshot")
	}
}

func TestBuildDependencyGraphRejectsCycleWithPath(t *testing.T) {
	a := Identity{GUID: "{A}", Version: "1", LCID: "0"}
	b := Identity{GUID: "{B}", Version: "1", LCID: "0"}
	c := Identity{GUID: "{C}", Version: "1", LCID: "0"}
	provider := &graphTestProvider{libraries: map[string]*Library{
		b.Key(): graphTestLibrary(b.GUID, c),
		c.Key(): graphTestLibrary(c.GUID, a),
	}}
	_, err := BuildDependencyGraph(context.Background(), provider, graphTestLibrary(a.GUID, b))
	if err == nil || !strings.Contains(err.Error(), "dependency cycle") ||
		!strings.Contains(err.Error(), a.Key()) || !strings.Contains(err.Error(), b.Key()) ||
		!strings.Contains(err.Error(), c.Key()) {
		t.Fatalf("cycle error = %v", err)
	}
}

func TestBuildDependencyGraphRejectsProviderIdentitySubstitution(t *testing.T) {
	requested := Identity{GUID: "{REQUESTED}", Version: "1", LCID: "0"}
	wrong := graphTestLibrary("{WRONG}")
	provider := &graphTestProvider{libraries: map[string]*Library{requested.Key(): wrong}}
	_, err := BuildDependencyGraph(context.Background(), provider, graphTestLibrary("{ROOT}", requested))
	if err == nil || !strings.Contains(err.Error(), "mismatched identity") {
		t.Fatalf("identity substitution error = %v", err)
	}
}

func TestBuildDependencyGraphHonorsCancellationAndNilInputs(t *testing.T) {
	if _, err := BuildDependencyGraph(nil, nil, graphTestLibrary("{ROOT}")); err == nil {
		t.Fatal("nil context must fail")
	}
	if _, err := BuildDependencyGraph(context.Background(), nil, nil); err == nil {
		t.Fatal("nil root must fail")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := BuildDependencyGraph(ctx, nil, graphTestLibrary("{ROOT}")); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled context error = %v", err)
	}
}

func TestBuildDependencyGraphDoesNotPublishPartialGraphOnLoadFailure(t *testing.T) {
	a := Identity{GUID: "{A}", Version: "1", LCID: "0"}
	b := Identity{GUID: "{B}", Version: "1", LCID: "0"}
	provider := &graphTestProvider{err: errors.New("provider offline")}
	graph, err := BuildDependencyGraph(context.Background(), provider, graphTestLibrary(a.GUID, b))
	if err == nil || graph != nil {
		t.Fatalf("graph = %#v, error = %v; want nil graph on failure", graph, err)
	}
}
