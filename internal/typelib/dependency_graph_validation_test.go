package typelib

import (
	"context"
	"strings"
	"testing"
)

func TestValidateWithDependencyGraphResolvesQualifiedMemberTypes(t *testing.T) {
	dependencyIdentity := Identity{GUID: "{DEPENDENCY}", Version: "1", LCID: "0"}
	rootIdentity := Identity{GUID: "{ROOT}", Version: "1", LCID: "0"}
	dependency := graphTestLibrary(dependencyIdentity.GUID)
	dependency.Types = []Type{{Name: "IExternal", Kind: KindInterface, GUID: "{I-EXTERNAL}"}}
	root := graphTestLibrary(rootIdentity.GUID, dependencyIdentity)
	root.Types = []Type{{
		Name: "IService", Kind: KindInterface, GUID: "{I-SERVICE}",
		Members: []Member{{
			Name: "Execute", Kind: MemberMethod, InvokeKind: InvokeMethod,
			ReturnType: "IExternal", ReturnTypeLibrary: &dependencyIdentity,
		}},
	}}
	provider := &graphTestProvider{libraries: map[string]*Library{dependencyIdentity.Key(): dependency}}
	graph, err := BuildDependencyGraph(context.Background(), provider, root)
	if err != nil {
		t.Fatalf("BuildDependencyGraph: %v", err)
	}
	if err := root.ValidateWithDependencyGraph(context.Background(), graph); err != nil {
		t.Fatalf("ValidateWithDependencyGraph: %v", err)
	}
	if provider.calls[dependencyIdentity.Key()] != 1 {
		t.Fatalf("dependency provider called %d times while building graph, want 1", provider.calls[dependencyIdentity.Key()])
	}
}

func TestValidateWithDependencyGraphRejectsWrongRootAndMissingDependency(t *testing.T) {
	root := graphTestLibrary("{ROOT}")
	other := graphTestLibrary("{OTHER}")
	graph, err := BuildDependencyGraph(context.Background(), nil, other)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.ValidateWithDependencyGraph(context.Background(), graph); err == nil ||
		!strings.Contains(err.Error(), "does not match") {
		t.Fatalf("wrong-root error = %v", err)
	}

	dependency := Identity{GUID: "{MISSING}", Version: "1", LCID: "0"}
	root.References = []Identity{dependency}
	root.Types = []Type{{
		Name: "IService", Kind: KindInterface, GUID: "{I-SERVICE}",
		Members: []Member{{
			Name: "Execute", Kind: MemberMethod, InvokeKind: InvokeMethod,
			ReturnType: "IExternal", ReturnTypeLibrary: &dependency,
		}},
	}}
	emptyGraph, err := BuildDependencyGraph(context.Background(), &graphTestProvider{libraries: map[string]*Library{
		dependency.Key(): graphTestLibrary(dependency.GUID),
	}}, root)
	if err != nil {
		t.Fatal(err)
	}
	delete(emptyGraph.Libraries, dependency.Key())
	if err := root.ValidateWithDependencyGraph(context.Background(), emptyGraph); err == nil ||
		!strings.Contains(err.Error(), "missing dependency") {
		t.Fatalf("missing-dependency error = %v", err)
	}
}

func TestValidateWithDependencyGraphHonorsCanceledContext(t *testing.T) {
	root := graphTestLibrary("{ROOT}")
	graph, err := BuildDependencyGraph(context.Background(), nil, root)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := root.ValidateWithDependencyGraph(ctx, graph); err == nil {
		t.Fatal("expected context cancellation")
	}
}


func TestValidateWithDependencyGraphResolvesTransitiveExternalAlias(t *testing.T) {
	rootID := Identity{GUID: "{ROOT-ALIAS}", Version: "1", LCID: "0"}
	middleID := Identity{GUID: "{MIDDLE-ALIAS}", Version: "1", LCID: "0"}
	targetID := Identity{GUID: "{TARGET-ALIAS}", Version: "1", LCID: "0"}

	target := graphTestLibrary(targetID.GUID)
	target.Types = []Type{{
		Name: "IResolved", Kind: KindInterface, GUID: "{I-RESOLVED}",
	}}
	middle := graphTestLibrary(middleID.GUID, targetID)
	middle.Types = []Type{{
		Name: "ExternalAlias", Kind: KindAlias, GUID: "{ALIAS-MIDDLE}",
		BaseType: "IResolved", BaseTypeLibrary: &targetID,
	}}
	root := graphTestLibrary(rootID.GUID, middleID)
	root.Types = []Type{{
		Name: "IConsumer", Kind: KindInterface, GUID: "{I-CONSUMER}",
		Members: []Member{{
			Name: "Resolve", Kind: MemberMethod, InvokeKind: InvokeMethod,
			ReturnType: "ExternalAlias", ReturnTypeLibrary: &middleID,
		}},
	}}
	provider := &graphTestProvider{libraries: map[string]*Library{
		middleID.Key(): middle,
		targetID.Key(): target,
	}}
	graph, err := BuildDependencyGraph(context.Background(), provider, root)
	if err != nil {
		t.Fatalf("BuildDependencyGraph: %v", err)
	}
	if err := root.ValidateWithDependencyGraph(context.Background(), graph); err != nil {
		t.Fatalf("ValidateWithDependencyGraph: %v", err)
	}
	if provider.calls[middleID.Key()] != 1 || provider.calls[targetID.Key()] != 1 {
		t.Fatalf("provider calls = %#v, want one load per transitive dependency", provider.calls)
	}
}

func TestDependencyGraphValidateRejectsMutatedOrderAndMissingEdge(t *testing.T) {
	a := Identity{GUID: "{GRAPH-A}", Version: "1", LCID: "0"}
	b := Identity{GUID: "{GRAPH-B}", Version: "1", LCID: "0"}
	provider := &graphTestProvider{libraries: map[string]*Library{
		b.Key(): graphTestLibrary(b.GUID),
	}}
	graph, err := BuildDependencyGraph(context.Background(), provider, graphTestLibrary(a.GUID, b))
	if err != nil {
		t.Fatal(err)
	}
	graph.Order[0], graph.Order[1] = graph.Order[1], graph.Order[0]
	if err := graph.Validate(); err == nil || !strings.Contains(err.Error(), "places dependency") {
		t.Fatalf("mutated order error = %v", err)
	}

	graph, err = BuildDependencyGraph(context.Background(), provider, graphTestLibrary(a.GUID, b))
	if err != nil {
		t.Fatal(err)
	}
	delete(graph.Libraries, b.Key())
	if err := graph.Validate(); err == nil || !strings.Contains(err.Error(), "order references missing") {
		t.Fatalf("missing edge node error = %v", err)
	}
}
