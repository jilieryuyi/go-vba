package project

import (
	"context"
	"errors"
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
