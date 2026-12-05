package project

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

type failingTypeLibraryProvider struct { err error }

func (p failingTypeLibraryProvider) LoadTypeLibrary(context.Context, typelib.Identity) (*typelib.Library, error) {
	return nil, p.err
}

func TestProjectResolvesTypeLibrariesInReferenceOrder(t *testing.T) {
	project, _ := New("Client")
	registry := typelib.NewRegistry()
	first := &typelib.Library{
		Identity: typelib.Identity{GUID: "{A}", Version: "1.0", LCID: "0"},
		Name: "First", Types: []typelib.Type{{Name: "IAlpha", Kind: typelib.KindInterface}},
	}
	second := &typelib.Library{
		Identity: typelib.Identity{GUID: "{B}", Version: "2.0", LCID: "1033"},
		Name: "Second", Types: []typelib.Type{{Name: "IBeta", Kind: typelib.KindDispatch}},
	}
	if err := registry.Register(first); err != nil { t.Fatal(err) }
	if err := registry.Register(second); err != nil { t.Fatal(err) }
	if err := project.AddReference(Reference{Name: "Alpha", GUID: "{A}", Version: "1.0", LCID: "0"}); err != nil { t.Fatal(err) }
	if err := project.AddReference(Reference{Name: "Beta", GUID: "{B}", Version: "2.0", LCID: "1033"}); err != nil { t.Fatal(err) }
	if err := project.ResolveTypeLibraries(context.Background(), registry); err != nil { t.Fatal(err) }
	if len(project.TypeLibraries) != 2 ||
		project.TypeLibraries[0].Identity.Key() != first.Identity.Key() ||
		project.TypeLibraries[1].Identity.Key() != second.Identity.Key() {
		t.Fatalf("resolved libraries = %#v", project.TypeLibraries)
	}
	if project.TypeLibraries[0] == first || project.TypeLibraries[1] == second {
		t.Fatal("project must own snapshots rather than provider pointers")
	}
	typ, library, ok := project.FindExternalType("ibeta")
	if !ok || typ.Name != "IBeta" || library != project.TypeLibraries[1] {
		t.Fatalf("external type lookup = %#v, %#v, %v", typ, library, ok)
	}
}

func TestProjectTypeLibraryResolutionIsAtomic(t *testing.T) {
	project, _ := New("Client")
	existing := &typelib.Library{
		Identity: typelib.Identity{GUID: "{OLD}"}, Name: "Existing",
	}
	project.TypeLibraries = []*typelib.Library{existing}
	_ = project.AddReference(Reference{Name: "Missing", GUID: "{MISSING}"})
	errExpected := errors.New("provider offline")
	if err := project.ResolveTypeLibraries(context.Background(), failingTypeLibraryProvider{err: errExpected}); !errors.Is(err, errExpected) {
		t.Fatalf("resolution error = %v", err)
	}
	if len(project.TypeLibraries) != 1 || project.TypeLibraries[0] != existing {
		t.Fatalf("partial resolution was published: %#v", project.TypeLibraries)
	}
}

func TestProjectSkipsOpaqueAndProjectReferencesAndDeduplicates(t *testing.T) {
	project, _ := New("Client")
	library := &typelib.Library{Identity: typelib.Identity{GUID: "{A}", Version: "1", LCID: "0"}, Name: "A"}
	registry := typelib.NewRegistry()
	if err := registry.Register(library); err != nil { t.Fatal(err) }
	target, _ := New("OtherProject")
	_ = project.AddProjectReference("Other", target)
	_ = project.AddReference(Reference{Name: "Opaque", Raw: "unknown"})
	_ = project.AddReference(Reference{Name: "A", GUID: "{A}", Version: "1", LCID: "0"})
	_ = project.AddReference(Reference{Name: "A duplicate", GUID: "{a}", Version: "1", LCID: "0"})
	if err := project.ResolveTypeLibraries(context.Background(), registry); err != nil { t.Fatal(err) }
	if len(project.TypeLibraries) != 1 || project.TypeLibraries[0].Identity.Key() != library.Identity.Key() {
		t.Fatalf("resolved libraries = %#v", project.TypeLibraries)
	}
	if project.TypeLibraries[0] == library {
		t.Fatal("project must own a structural snapshot")
	}
}

func TestProjectRejectsProviderIdentityMismatch(t *testing.T) {
	project, _ := New("Client")
	_ = project.AddReference(Reference{Name: "Expected", GUID: "{EXPECTED}", Version: "1", LCID: "0"})
	wrong := &typelib.Library{Identity: typelib.Identity{GUID: "{OTHER}", Version: "1", LCID: "0"}, Name: "Wrong"}
	registry := typelib.NewRegistry()
	if err := registry.Register(wrong); err != nil { t.Fatal(err) }
	if err := project.ResolveTypeLibraries(context.Background(), registry); err == nil {
		t.Fatal("expected provider identity mismatch")
	}
}

 
type countingTypeLibraryProvider struct {
	libraries map[string]*typelib.Library
	calls map[string]int
	errs map[string]error
}

func (p *countingTypeLibraryProvider) LoadTypeLibrary(_ context.Context, identity typelib.Identity) (*typelib.Library, error) {
	key := identity.Key()
	p.calls[key]++
	if err := p.errs[key]; err != nil {
		return nil, err
	}
	library := p.libraries[key]
	if library == nil {
		return nil, errors.New("type library not found")
	}
	return library, nil
}

func TestProjectGraphResolvesTypeLibrariesAcrossCyclesAndDeduplicates(t *testing.T) {
	root, _ := New("Root")
	child, _ := New("Child")
	_ = root.AddProjectReference("Child", child)
	_ = child.AddProjectReference("Root", root)
	_ = root.AddReference(Reference{Name: "Shared", GUID: "{SHARED}", Version: "1", LCID: "0"})
	_ = child.AddReference(Reference{Name: "SharedAgain", GUID: "{shared}", Version: "1", LCID: "0"})
	_ = child.AddReference(Reference{Name: "ChildOnly", GUID: "{CHILD}", Version: "1", LCID: "0"})

	shared := &typelib.Library{Identity: typelib.Identity{GUID: "{SHARED}", Version: "1", LCID: "0"}, Name: "Shared"}
	childOnly := &typelib.Library{Identity: typelib.Identity{GUID: "{CHILD}", Version: "1", LCID: "0"}, Name: "ChildOnly"}
	provider := &countingTypeLibraryProvider{
		libraries: map[string]*typelib.Library{shared.Identity.Key(): shared, childOnly.Identity.Key(): childOnly},
		calls: make(map[string]int),
		errs: make(map[string]error),
	}
	if err := root.ResolveTypeLibrariesGraph(context.Background(), provider); err != nil {
		t.Fatal(err)
	}
	if provider.calls[shared.Identity.Key()] != 1 || provider.calls[childOnly.Identity.Key()] != 1 {
		t.Fatalf("provider calls = %#v; want one call per distinct library", provider.calls)
	}
	if len(root.TypeLibraries) != 1 || len(child.TypeLibraries) != 2 {
		t.Fatalf("root/child libraries = %d/%d", len(root.TypeLibraries), len(child.TypeLibraries))
	}
	if root.TypeLibraries[0] == shared || child.TypeLibraries[0] == shared {
		t.Fatal("projects must own snapshots, not provider pointers")
	}
}

func TestProjectGraphTypeLibraryResolutionIsAtomic(t *testing.T) {
	root, _ := New("Root")
	child, _ := New("Child")
	_ = root.AddProjectReference("Child", child)
	rootOriginal := &typelib.Library{Identity: typelib.Identity{GUID: "{ROOT-OLD}"}, Name: "RootOld"}
	childOriginal := &typelib.Library{Identity: typelib.Identity{GUID: "{CHILD-OLD}"}, Name: "ChildOld"}
	root.TypeLibraries = []*typelib.Library{rootOriginal}
	child.TypeLibraries = []*typelib.Library{childOriginal}
	_ = root.AddReference(Reference{Name: "RootNew", GUID: "{ROOT-NEW}", Version: "1", LCID: "0"})
	_ = child.AddReference(Reference{Name: "ChildMissing", GUID: "{CHILD-MISSING}", Version: "1", LCID: "0"})
	expected := errors.New("provider unavailable")
	rootNew := &typelib.Library{Identity: typelib.Identity{GUID: "{ROOT-NEW}", Version: "1", LCID: "0"}, Name: "RootNew"}
	provider := &countingTypeLibraryProvider{
		libraries: map[string]*typelib.Library{rootNew.Identity.Key(): rootNew},
		calls: make(map[string]int),
		errs: map[string]error{(typelib.Identity{GUID: "{CHILD-MISSING}", Version: "1", LCID: "0"}).Key(): expected},
	}
	if err := root.ResolveTypeLibrariesGraph(context.Background(), provider); !errors.Is(err, expected) {
		t.Fatalf("resolution error = %v, want %v", err, expected)
	}
	if len(root.TypeLibraries) != 1 || root.TypeLibraries[0] != rootOriginal {
		t.Fatal("root project was partially updated")
	}
	if len(child.TypeLibraries) != 1 || child.TypeLibraries[0] != childOriginal {
		t.Fatal("referenced project was partially updated")
	}
}


func TestProjectResolvesTransitiveTypeLibraryDependencies(t *testing.T) {
	project, _ := New("Client")
	rootID := typelib.Identity{GUID: "{ROOT-TLIB}", Version: "1", LCID: "0"}
	middleID := typelib.Identity{GUID: "{MIDDLE-TLIB}", Version: "1", LCID: "0"}
	leafID := typelib.Identity{GUID: "{LEAF-TLIB}", Version: "1", LCID: "0"}
	root := &typelib.Library{
		Identity: rootID, Name: "Root", References: []typelib.Identity{middleID},
		Types: []typelib.Type{{Name: "IClient", Kind: typelib.KindInterface}},
	}
	middle := &typelib.Library{
		Identity: middleID, Name: "Middle", References: []typelib.Identity{leafID},
		Types: []typelib.Type{{Name: "ExternalNumber", Kind: typelib.KindAlias, BaseType: "Long", BaseTypeLibrary: &leafID}},
	}
	leaf := &typelib.Library{
		Identity: leafID, Name: "Leaf",
		Types: []typelib.Type{{Name: "Long", Kind: typelib.KindAlias, BaseType: "Integer"}},
	}
	provider := typelib.NewRegistry()
	for _, library := range []*typelib.Library{root, middle, leaf} {
		if err := provider.Register(library); err != nil {
			t.Fatal(err)
		}
	}
	if err := project.AddReference(Reference{Name: "Root", GUID: rootID.GUID, Version: rootID.Version, LCID: rootID.LCID}); err != nil {
		t.Fatal(err)
	}
	if err := project.ResolveTypeLibraries(context.Background(), provider); err != nil {
		t.Fatalf("resolve transitive dependencies: %v", err)
	}
	if len(project.TypeLibraries) != 3 {
		t.Fatalf("resolved library count = %d, want root + middle + leaf", len(project.TypeLibraries))
	}
	if project.TypeLibraries[0].Identity.Key() != rootID.Key() ||
		project.TypeLibraries[1].Identity.Key() != middleID.Key() ||
		project.TypeLibraries[2].Identity.Key() != leafID.Key() {
		t.Fatalf("dependency order = %#v", []string{
			project.TypeLibraries[0].Identity.Key(),
			project.TypeLibraries[1].Identity.Key(),
			project.TypeLibraries[2].Identity.Key(),
		})
	}
}

func TestProjectTransitiveTypeLibraryFailureIsAtomic(t *testing.T) {
	project, _ := New("Client")
	rootID := typelib.Identity{GUID: "{ROOT-TRANSITIVE-FAIL}", Version: "1", LCID: "0"}
	missingID := typelib.Identity{GUID: "{MISSING-TRANSITIVE}", Version: "1", LCID: "0"}
	root := &typelib.Library{Identity: rootID, Name: "Root", References: []typelib.Identity{missingID}}
	provider := typelib.NewRegistry()
	if err := provider.Register(root); err != nil {
		t.Fatal(err)
	}
	original := &typelib.Library{Identity: typelib.Identity{GUID: "{ORIGINAL}"}, Name: "Original"}
	project.TypeLibraries = []*typelib.Library{original}
	if err := project.AddReference(Reference{Name: "Root", GUID: rootID.GUID, Version: rootID.Version, LCID: rootID.LCID}); err != nil {
		t.Fatal(err)
	}
	if err := project.ResolveTypeLibraries(context.Background(), provider); err == nil {
		t.Fatal("expected missing transitive dependency error")
	}
	if len(project.TypeLibraries) != 1 || project.TypeLibraries[0] != original {
		t.Fatal("failed transitive dependency resolution published partial state")
	}
}


func TestProjectGraphMemoizesTransitiveTypeLibraryLookups(t *testing.T) {
	root, _ := New("Root")
	child, _ := New("Child")
	if err := root.AddProjectReference("Child", child); err != nil {
		t.Fatal(err)
	}

	rootID := typelib.Identity{GUID: "{GRAPH-ROOT}", Version: "1", LCID: "0"}
	childID := typelib.Identity{GUID: "{GRAPH-CHILD}", Version: "1", LCID: "0"}
	sharedID := typelib.Identity{GUID: "{GRAPH-SHARED}", Version: "1", LCID: "0"}
	rootLibrary := &typelib.Library{Identity: rootID, Name: "RootLibrary", References: []typelib.Identity{sharedID}}
	childLibrary := &typelib.Library{Identity: childID, Name: "ChildLibrary", References: []typelib.Identity{sharedID}}
	sharedLibrary := &typelib.Library{Identity: sharedID, Name: "SharedLibrary"}

	for _, item := range []struct {
		project *Project
		name    string
		id      typelib.Identity
	}{
		{root, "RootLibrary", rootID},
		{child, "ChildLibrary", childID},
	} {
		if err := item.project.AddReference(Reference{
			Name: item.name, GUID: item.id.GUID, Version: item.id.Version, LCID: item.id.LCID,
		}); err != nil {
			t.Fatal(err)
		}
	}

	provider := &countingTypeLibraryProvider{
		libraries: map[string]*typelib.Library{
			rootID.Key(): rootLibrary, childID.Key(): childLibrary, sharedID.Key(): sharedLibrary,
		},
		calls: make(map[string]int),
		errs:  make(map[string]error),
	}
	if err := root.ResolveTypeLibrariesGraph(context.Background(), provider); err != nil {
		t.Fatalf("resolve project graph: %v", err)
	}

	for _, identity := range []typelib.Identity{rootID, childID, sharedID} {
		if got := provider.calls[identity.Key()]; got != 1 {
			t.Errorf("provider calls for %s = %d, want 1", identity.Key(), got)
		}
	}
	if len(root.TypeLibraries) != 2 || len(child.TypeLibraries) != 2 {
		t.Fatalf("root/child library counts = %d/%d, want 2/2", len(root.TypeLibraries), len(child.TypeLibraries))
	}
	if root.TypeLibraries[1] == child.TypeLibraries[1] {
		t.Fatal("projects must receive independent snapshots of shared transitive dependencies")
	}
	if root.TypeLibraries[1] == sharedLibrary || child.TypeLibraries[1] == sharedLibrary {
		t.Fatal("projects must not retain provider-owned library pointers")
	}
}


func TestProjectGraphTransitiveDependencyFailureIsAtomic(t *testing.T) {
	root, _ := New("Root")
	child, _ := New("Child")
	if err := root.AddProjectReference("Child", child); err != nil {
		t.Fatal(err)
	}

	rootID := typelib.Identity{GUID: "{GRAPH-FAIL-ROOT}", Version: "1", LCID: "0"}
	childID := typelib.Identity{GUID: "{GRAPH-FAIL-CHILD}", Version: "1", LCID: "0"}
	missingID := typelib.Identity{GUID: "{GRAPH-FAIL-SHARED}", Version: "1", LCID: "0"}
	rootLibrary := &typelib.Library{Identity: rootID, Name: "RootLibrary", References: []typelib.Identity{missingID}}
	childLibrary := &typelib.Library{Identity: childID, Name: "ChildLibrary", References: []typelib.Identity{missingID}}
	rootOriginal := &typelib.Library{Identity: typelib.Identity{GUID: "{ROOT-ORIGINAL}"}, Name: "RootOriginal"}
	childOriginal := &typelib.Library{Identity: typelib.Identity{GUID: "{CHILD-ORIGINAL}"}, Name: "ChildOriginal"}
	root.TypeLibraries = []*typelib.Library{rootOriginal}
	child.TypeLibraries = []*typelib.Library{childOriginal}

	for _, item := range []struct {
		project *Project
		name    string
		id      typelib.Identity
	}{
		{root, "RootLibrary", rootID},
		{child, "ChildLibrary", childID},
	} {
		if err := item.project.AddReference(Reference{
			Name: item.name, GUID: item.id.GUID, Version: item.id.Version, LCID: item.id.LCID,
		}); err != nil {
			t.Fatal(err)
		}
	}

	expected := errors.New("shared dependency unavailable")
	provider := &countingTypeLibraryProvider{
		libraries: map[string]*typelib.Library{
			rootID.Key(): rootLibrary, childID.Key(): childLibrary,
		},
		calls: make(map[string]int),
		errs:  map[string]error{missingID.Key(): expected},
	}
	if err := root.ResolveTypeLibrariesGraph(context.Background(), provider); !errors.Is(err, expected) {
		t.Fatalf("resolution error = %v, want %v", err, expected)
	}
	if got := provider.calls[missingID.Key()]; got != 1 {
		t.Fatalf("shared missing dependency provider calls = %d, want 1", got)
	}
	if len(root.TypeLibraries) != 1 || root.TypeLibraries[0] != rootOriginal {
		t.Fatal("failed graph resolution changed the root project's libraries")
	}
	if len(child.TypeLibraries) != 1 || child.TypeLibraries[0] != childOriginal {
		t.Fatal("failed graph resolution changed the child project's libraries")
	}
}


func TestProjectRejectsConflictingExistingTypeLibraryIdentity(t *testing.T) {
	project, _ := New("Client")
	identity := typelib.Identity{GUID: "{DUPLICATE-LOCAL}", Version: "1", LCID: "0"}
	first := &typelib.Library{Identity: identity, Name: "First"}
	conflict := &typelib.Library{Identity: identity, Name: "Conflicting"}
	project.TypeLibraries = []*typelib.Library{first, conflict}

	if err := project.ResolveTypeLibraries(context.Background(), typelib.NewRegistry()); err == nil ||
		!strings.Contains(err.Error(), "conflicting metadata") {
		t.Fatalf("resolution error = %v, want conflicting metadata error", err)
	}
	if len(project.TypeLibraries) != 2 || project.TypeLibraries[0] != first || project.TypeLibraries[1] != conflict {
		t.Fatal("conflicting library detection changed the project's original state")
	}
}

func TestProjectGraphRejectsConflictingTypeLibraryIdentityAcrossProjects(t *testing.T) {
	root, _ := New("Root")
	child, _ := New("Child")
	if err := root.AddProjectReference("Child", child); err != nil {
		t.Fatal(err)
	}
	identity := typelib.Identity{GUID: "{DUPLICATE-GRAPH}", Version: "1", LCID: "0"}
	rootLibrary := &typelib.Library{Identity: identity, Name: "RootView"}
	childLibrary := &typelib.Library{Identity: identity, Name: "ChildView"}
	root.TypeLibraries = []*typelib.Library{rootLibrary}
	child.TypeLibraries = []*typelib.Library{childLibrary}

	if err := root.ResolveTypeLibrariesGraph(context.Background(), typelib.NewRegistry()); err == nil ||
		!strings.Contains(err.Error(), "conflicting metadata") {
		t.Fatalf("graph resolution error = %v, want conflicting metadata error", err)
	}
	if len(root.TypeLibraries) != 1 || root.TypeLibraries[0] != rootLibrary {
		t.Fatal("conflict changed root project state")
	}
	if len(child.TypeLibraries) != 1 || child.TypeLibraries[0] != childLibrary {
		t.Fatal("conflict changed child project state")
	}
}



func TestProjectTypeLibraryResolutionUsesNormalizedIdentity(t *testing.T) {
	for _, resolve := range []struct {
		name string
		run  func(*Project, typelib.Provider) error
	}{
		{
			name: "single project",
			run: func(p *Project, provider typelib.Provider) error {
				return p.ResolveTypeLibraries(context.Background(), provider)
			},
		},
		{
			name: "project graph",
			run: func(p *Project, provider typelib.Provider) error {
				return p.ResolveTypeLibrariesGraph(context.Background(), provider)
			},
		},
	} {
		t.Run(resolve.name, func(t *testing.T) {
			project, _ := New("Client")
			expected := typelib.Identity{GUID: "{A1B2C3D4}", Version: "1", LCID: "0"}
			actual := typelib.Identity{GUID: "a1b2c3d4", Version: "1", LCID: "0"}
			library := &typelib.Library{Identity: actual, Name: "Normalized"}
			registry := typelib.NewRegistry()
			if err := registry.Register(library); err != nil {
				t.Fatal(err)
			}
			if err := project.AddReference(Reference{
				Name: "Normalized", GUID: expected.GUID, Version: expected.Version, LCID: expected.LCID,
			}); err != nil {
				t.Fatal(err)
			}
			if err := resolve.run(project, registry); err != nil {
				t.Fatalf("resolve normalized identity: %v", err)
			}
			if len(project.TypeLibraries) != 1 || project.TypeLibraries[0].Identity.Key() != expected.Key() {
				t.Fatalf("resolved libraries = %#v", project.TypeLibraries)
			}
		})
	}
}
