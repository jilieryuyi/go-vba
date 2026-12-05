package typelib

import (
	"context"
	"strings"
	"testing"
)

func TestResolveTypeReferenceWithProviderFollowsCrossLibraryAliasChain(t *testing.T) {
	libC := &Library{
		Identity: Identity{GUID: "{LIB-C}", Version: "1.0", LCID: "0"},
		Name: "LibraryC",
		Types: []Type{{Name: "IWidget", Kind: KindInterface, GUID: "{WIDGET-IID}"}},
	}
	libBIdentity := Identity{GUID: "{LIB-B}", Version: "1.0", LCID: "0"}
	libB := &Library{
		Identity: libBIdentity, Name: "LibraryB",
		References: []Identity{libC.Identity},
		Types: []Type{{
			Name: "WidgetAlias", Kind: KindAlias, BaseType: "IWidget",
			BaseTypeLibrary: &libC.Identity,
		}},
	}
	libA := &Library{
		Identity: Identity{GUID: "{LIB-A}", Version: "1.0", LCID: "0"},
		Name: "LibraryA",
		References: []Identity{libBIdentity},
		Types: []Type{{
			Name: "PublicWidget", Kind: KindAlias, BaseType: "WidgetAlias",
			BaseTypeLibrary: &libBIdentity,
		}},
	}
	registry := NewRegistry()
	for _, library := range []*Library{libA, libB, libC} {
		if err := registry.Register(library); err != nil {
			t.Fatalf("register %s: %v", library.Name, err)
		}
	}
	key, resolved, err := libA.ResolveTypeReferenceWithProvider(context.Background(), registry, "PublicWidget")
	if err != nil {
		t.Fatalf("resolve cross-library alias chain: %v", err)
	}
	if resolved == nil || resolved.Name != "IWidget" {
		t.Fatalf("resolved type = %#v, want IWidget", resolved)
	}
	if key != resolved.Identity(libC.Identity).Key() {
		t.Fatalf("resolved identity = %q, want %q", key, resolved.Identity(libC.Identity).Key())
	}
}

func TestResolveTypeReferenceWithProviderDetectsCrossLibraryAliasCycle(t *testing.T) {
	identityA := Identity{GUID: "{CYCLE-A}", Version: "1.0", LCID: "0"}
	identityB := Identity{GUID: "{CYCLE-B}", Version: "1.0", LCID: "0"}
	libA := &Library{
		Identity: identityA, Name: "CycleA", References: []Identity{identityB},
		Types: []Type{{Name: "AliasA", Kind: KindAlias, BaseType: "AliasB", BaseTypeLibrary: &identityB}},
	}
	libB := &Library{
		Identity: identityB, Name: "CycleB", References: []Identity{identityA},
		Types: []Type{{Name: "AliasB", Kind: KindAlias, BaseType: "AliasA", BaseTypeLibrary: &identityA}},
	}
	registry := NewRegistry()
	if err := registry.Register(libA); err != nil { t.Fatal(err) }
	if err := registry.Register(libB); err != nil { t.Fatal(err) }
	_, _, err := libA.ResolveTypeReferenceWithProvider(context.Background(), registry, "AliasA")
	if err == nil || !strings.Contains(err.Error(), "type alias cycle") {
		t.Fatalf("cycle error = %v, want type alias cycle", err)
	}
}

func TestResolveTypeReferenceWithProviderRejectsWrongLibraryIdentity(t *testing.T) {
	requested := Identity{GUID: "{REQUESTED}", Version: "1.0", LCID: "0"}
	root := &Library{
		Identity: Identity{GUID: "{ROOT}", Version: "1.0", LCID: "0"},
		Name: "Root", References: []Identity{requested},
		Types: []Type{{Name: "ExternalAlias", Kind: KindAlias, BaseType: "IThing", BaseTypeLibrary: &requested}},
	}
	wrong := &Library{
		Identity: Identity{GUID: "{WRONG}", Version: "1.0", LCID: "0"},
		Name: "Wrong", Types: []Type{{Name: "IThing", Kind: KindInterface}},
	}
	provider := fixedLibraryProvider{library: wrong}
	_, _, err := root.ResolveTypeReferenceWithProvider(context.Background(), provider, "ExternalAlias")
	if err == nil || !strings.Contains(err.Error(), "provider returned type library") {
		t.Fatalf("wrong identity error = %v, want provider identity mismatch", err)
	}
}

type fixedLibraryProvider struct { library *Library }

func (p fixedLibraryProvider) LoadTypeLibrary(context.Context, Identity) (*Library, error) {
	return p.library, nil
}


func TestResolveTypeReferenceWithProviderRejectsUndeclaredLibrary(t *testing.T) {
	requested := Identity{GUID: "{UNDECLARED}", Version: "1.0", LCID: "0"}
	root := &Library{
		Identity: Identity{GUID: "{ROOT-UNDECLARED}", Version: "1.0", LCID: "0"},
		Name: "Root",
		Types: []Type{{Name: "ExternalAlias", Kind: KindAlias, BaseType: "IThing", BaseTypeLibrary: &requested}},
	}
	external := &Library{
		Identity: requested, Name: "External",
		Types: []Type{{Name: "IThing", Kind: KindInterface}},
	}
	_, _, err := root.ResolveTypeReferenceWithProvider(context.Background(),
		fixedLibraryProvider{library: external}, "ExternalAlias")
	if err == nil || !strings.Contains(err.Error(), "is not declared") {
		t.Fatalf("undeclared reference error = %v, want undeclared-library error", err)
	}
}

func TestResolveTypeReferenceWithProviderRejectsInvalidLoadedLibrary(t *testing.T) {
	requested := Identity{GUID: "{INVALID-EXTERNAL}", Version: "1.0", LCID: "0"}
	root := &Library{
		Identity: Identity{GUID: "{ROOT-INVALID}", Version: "1.0", LCID: "0"},
		Name: "Root", References: []Identity{requested},
		Types: []Type{{Name: "ExternalAlias", Kind: KindAlias, BaseType: "IThing", BaseTypeLibrary: &requested}},
	}
	invalid := &Library{Identity: requested, Name: ""}
	_, _, err := root.ResolveTypeReferenceWithProvider(context.Background(),
		fixedLibraryProvider{library: invalid}, "ExternalAlias")
	if err == nil || !strings.Contains(err.Error(), "is invalid") {
		t.Fatalf("invalid library error = %v, want invalid-library error", err)
	}
}


func TestResolveTypeReferenceWithProviderRejectsStructurallyInvalidLoadedLibrary(t *testing.T) {
	requested := Identity{GUID: "{INVALID-STRUCTURE}", Version: "1.0", LCID: "0"}
	root := &Library{
		Identity: Identity{GUID: "{ROOT-INVALID-STRUCTURE}", Version: "1.0", LCID: "0"},
		Name: "Root", References: []Identity{requested},
		Types: []Type{{Name: "ExternalAlias", Kind: KindAlias, BaseType: "IThing", BaseTypeLibrary: &requested}},
	}
	invalid := &Library{
		Identity: requested, Name: "Broken",
		Types: []Type{{Name: "IThing", Kind: KindInterface}, {Name: "IThing", Kind: KindDispatch}},
	}
	_, _, err := root.ResolveTypeReferenceWithProvider(context.Background(),
		fixedLibraryProvider{library: invalid}, "ExternalAlias")
	if err == nil || !strings.Contains(err.Error(), "provider returned invalid type library") {
		t.Fatalf("invalid provider library error = %v, want structural validation failure", err)
	}
}
