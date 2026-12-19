package typelib

// ---- Consolidated from internal/typelib/dependency_graph_test.go ----
import (
	"context"
	"fmt"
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


func TestBuildDependencyGraphHandlesDeepDependencyChainsIteratively(t *testing.T) {
	const depth = 4096
	identities := make([]Identity, depth)
	libraries := make(map[string]*Library, depth-1)
	for i := range identities {
		identities[i] = Identity{
			GUID: fmt.Sprintf("{DEEP-%04d}", i),
			Version: "1",
			LCID: "0",
		}
	}
	for i := 1; i < depth; i++ {
		var references []Identity
		if i+1 < depth {
			references = []Identity{identities[i+1]}
		}
		libraries[identities[i].Key()] = graphTestLibrary(identities[i].GUID, references...)
	}
	root := graphTestLibrary(identities[0].GUID, identities[1])
	provider := &graphTestProvider{libraries: libraries}
	graph, err := BuildDependencyGraph(context.Background(), provider, root)
	if err != nil {
		t.Fatalf("BuildDependencyGraph on %d-node chain: %v", depth, err)
	}
	if len(graph.Order) != depth {
		t.Fatalf("dependency order has %d entries, want %d", len(graph.Order), depth)
	}
	if graph.Order[0].Key() != identities[depth-1].Key() ||
		graph.Order[depth-1].Key() != identities[0].Key() {
		t.Fatalf("dependency-first order endpoints = %q, %q", graph.Order[0].Key(), graph.Order[depth-1].Key())
	}
	if err := graph.Validate(); err != nil {
		t.Fatalf("deep graph validation: %v", err)
	}
}


func BenchmarkBuildDependencyGraphDeepChain(b *testing.B) {
	const depth = 1024
	identities := make([]Identity, depth)
	libraries := make(map[string]*Library, depth-1)
	for i := range identities {
		identities[i] = Identity{
			GUID: fmt.Sprintf("{BENCH-DEEP-%04d}", i),
			Version: "1",
			LCID: "0",
		}
	}
	for i := 1; i < depth; i++ {
		var references []Identity
		if i+1 < depth {
			references = []Identity{identities[i+1]}
		}
		libraries[identities[i].Key()] = graphTestLibrary(identities[i].GUID, references...)
	}
	root := graphTestLibrary(identities[0].GUID, identities[1])
	provider := &graphTestProvider{libraries: libraries}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := BuildDependencyGraph(context.Background(), provider, root); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBuildDependencyGraphWideGraph(b *testing.B) {
	const width = 1024
	rootID := Identity{GUID: "{BENCH-WIDE-ROOT}", Version: "1", LCID: "0"}
	references := make([]Identity, width)
	libraries := make(map[string]*Library, width)
	for i := range references {
		references[i] = Identity{
			GUID: fmt.Sprintf("{BENCH-WIDE-%04d}", i),
			Version: "1",
			LCID: "0",
		}
		libraries[references[i].Key()] = graphTestLibrary(references[i].GUID)
	}
	root := graphTestLibrary(rootID.GUID, references...)
	provider := &graphTestProvider{libraries: libraries}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := BuildDependencyGraph(context.Background(), provider, root); err != nil {
			b.Fatal(err)
		}
	}
}


func TestBuildDependencyGraphOrderIsDeterministicAcrossReferencePermutations(t *testing.T) {
    a := Identity{GUID:"{ORDER-A}", Version:"1", LCID:"0"}
    b := Identity{GUID:"{ORDER-B}", Version:"1", LCID:"0"}
    c := Identity{GUID:"{ORDER-C}", Version:"1", LCID:"0"}
    d := Identity{GUID:"{ORDER-D}", Version:"1", LCID:"0"}
    e := Identity{GUID:"{ORDER-E}", Version:"1", LCID:"0"}
    libraries := map[string]*Library{
        a.Key(): graphTestLibrary(a.GUID, e),
        b.Key(): graphTestLibrary(b.GUID, d, e),
        c.Key(): graphTestLibrary(c.GUID, d),
        d.Key(): graphTestLibrary(d.GUID),
        e.Key(): graphTestLibrary(e.GUID),
    }
    firstProvider := &graphTestProvider{libraries:libraries}
    secondProvider := &graphTestProvider{libraries:libraries}
    firstRoot := graphTestLibrary("{ORDER-ROOT}", c, b, a)
    secondRoot := graphTestLibrary("{ORDER-ROOT}", a, c, b)

    first, err := BuildDependencyGraph(context.Background(), firstProvider, firstRoot)
    if err != nil { t.Fatalf("first graph: %v", err) }
    second, err := BuildDependencyGraph(context.Background(), secondProvider, secondRoot)
    if err != nil { t.Fatalf("second graph: %v", err) }

    if len(first.Order) != len(second.Order) {
        t.Fatalf("order lengths differ: %d vs %d", len(first.Order), len(second.Order))
    }
    for index := range first.Order {
        if first.Order[index].Key() != second.Order[index].Key() {
            t.Fatalf("order is not deterministic at %d: %q vs %q",
                index, first.Order[index].Key(), second.Order[index].Key())
        }
    }
    if err := first.Validate(); err != nil { t.Fatalf("first graph validation: %v", err) }
    if err := second.Validate(); err != nil { t.Fatalf("second graph validation: %v", err) }
    for _, identity := range []Identity{a,b,c,d,e} {
        if firstProvider.calls[identity.Key()] != 1 || secondProvider.calls[identity.Key()] != 1 {
            t.Fatalf("dependency %q loaded more than once: first=%d second=%d",
                identity.Key(), firstProvider.calls[identity.Key()], secondProvider.calls[identity.Key()])
        }
    }
}


// ---- Consolidated from internal/typelib/dependency_graph_validation_test.go ----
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
	// Corrupt the graph by dropping the dependency entirely: a library that
	// is absent from the snapshot cannot satisfy the root's reference.
	delete(emptyGraph.Libraries, dependency.Key())
	kept := emptyGraph.Order[:0]
	for _, identity := range emptyGraph.Order {
		if identity.Key() == dependency.Key() {
			continue
		}
		kept = append(kept, identity)
	}
	emptyGraph.Order = kept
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


func TestValidateWithDependencyGraphChecksCrossLibraryPropertyAccessors(t *testing.T) {
	externalID := Identity{GUID: "{GRAPH-PROPERTY-B}", Version: "1", LCID: "0"}
	external := graphTestLibrary(externalID.GUID)
	external.Types = []Type{
		{Name: "IAlpha", Kind: KindInterface, GUID: "{GRAPH-I-ALPHA}"},
		{Name: "IBeta", Kind: KindInterface, GUID: "{GRAPH-I-BETA}"},
	}
	newRoot := func(getType, letType string) *Library {
		return &Library{
			Identity: Identity{GUID: "{GRAPH-PROPERTY-A}", Version: "1", LCID: "0"},
			Name: "GraphPropertyA",
			References: []Identity{externalID},
			Types: []Type{
				{Name: "AlphaAlias", Kind: KindAlias, BaseType: "IAlpha", BaseTypeLibrary: &externalID},
				{Name: "BetaAlias", Kind: KindAlias, BaseType: "IBeta", BaseTypeLibrary: &externalID},
				{
					Name: "IWidget", Kind: KindDispatch,
					Members: []Member{
						{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyGet, ReturnType: getType},
						{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut, Parameters: []Parameter{{Name: "rhs", Type: letType}}},
					},
				},
			},
		}
	}
	provider := &graphTestProvider{libraries: map[string]*Library{externalID.Key(): external}}
	validRoot := newRoot("AlphaAlias", "AlphaAlias")
	validGraph, err := BuildDependencyGraph(context.Background(), provider, validRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := validRoot.ValidateWithDependencyGraph(context.Background(), validGraph); err != nil {
		t.Fatalf("matching graph-backed Property Get/Let rejected: %v", err)
	}

	invalidRoot := newRoot("AlphaAlias", "BetaAlias")
	invalidGraph, err := BuildDependencyGraph(context.Background(), provider, invalidRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := invalidRoot.ValidateWithDependencyGraph(context.Background(), invalidGraph); err == nil ||
		!strings.Contains(err.Error(), "differs") {
		t.Fatalf("mismatched graph-backed Property Get/Let error = %v", err)
	}
}

func TestValidateWithDependencyGraphChecksPropertySetObjectType(t *testing.T) {
	externalID := Identity{GUID: "{GRAPH-SET-B}", Version: "1", LCID: "0"}
	external := graphTestLibrary(externalID.GUID)
	external.Types = []Type{
		{Name: "IChild", Kind: KindInterface, GUID: "{GRAPH-I-CHILD}"},
		{Name: "TRecord", Kind: KindRecord, GUID: "{GRAPH-T-RECORD}"},
	}
	newRoot := func(target string) *Library {
		return &Library{
			Identity: Identity{GUID: "{GRAPH-SET-A}", Version: "1", LCID: "0"},
			Name: "GraphSetA",
			References: []Identity{externalID},
			Types: []Type{
				{Name: "ChildAlias", Kind: KindAlias, BaseType: target, BaseTypeLibrary: &externalID},
				{Name: "IParent", Kind: KindDispatch, Members: []Member{{
					Name: "Child", Kind: MemberProperty, InvokeKind: InvokePropertyPutRef,
					Parameters: []Parameter{{Name: "rhs", Type: "ChildAlias"}},
				}}},
			},
		}
	}
	provider := &graphTestProvider{libraries: map[string]*Library{externalID.Key(): external}}
	for _, test := range []struct {
		name string
		target string
		wantError bool
	}{
		{name: "interface", target: "IChild"},
		{name: "record", target: "TRecord", wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := newRoot(test.target)
			graph, err := BuildDependencyGraph(context.Background(), provider, root)
			if err != nil {
				t.Fatal(err)
			}
			err = root.ValidateWithDependencyGraph(context.Background(), graph)
			if test.wantError {
				if err == nil || !strings.Contains(err.Error(), "non-object type") {
					t.Fatalf("Property Set error = %v, want non-object rejection", err)
				}
			} else if err != nil {
				t.Fatalf("valid interface Property Set rejected: %v", err)
			}
		})
	}
}


func TestValidateWithProviderLoadsSharedTransitiveDependenciesOnce(t *testing.T) {
	rootID := Identity{GUID: "{VALIDATE-GRAPH-ROOT}", Version: "1", LCID: "0"}
	bID := Identity{GUID: "{VALIDATE-GRAPH-B}", Version: "1", LCID: "0"}
	cID := Identity{GUID: "{VALIDATE-GRAPH-C}", Version: "1", LCID: "0"}
	dID := Identity{GUID: "{VALIDATE-GRAPH-D}", Version: "1", LCID: "0"}
	provider := &graphTestProvider{libraries: map[string]*Library{
		bID.Key(): graphTestLibrary(bID.GUID, dID),
		cID.Key(): graphTestLibrary(cID.GUID, dID),
		dID.Key(): graphTestLibrary(dID.GUID),
	}}
	root := graphTestLibrary(rootID.GUID, bID, cID)
	if err := root.ValidateWithProvider(context.Background(), provider); err != nil {
		t.Fatalf("ValidateWithProvider: %v", err)
	}
	for _, identity := range []Identity{bID, cID, dID} {
		if provider.calls[identity.Key()] != 1 {
			t.Errorf("provider loaded %q %d times, want exactly once", identity.Key(), provider.calls[identity.Key()])
		}
	}
}
