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
		!strings.Contains(err.Error(), "not present in dependency graph") {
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
