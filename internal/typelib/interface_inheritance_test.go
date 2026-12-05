package typelib

import (
	"context"
	"strings"
	"testing"
)

func TestResolveInterfaceInheritanceWithProviderAcrossLibraries(t *testing.T) {
	baseID := Identity{GUID: "{BASE-LIB}", Version: "1.0", LCID: "0"}
	base := &Library{
		Identity: baseID, Name: "Base",
		Types: []Type{{Name: "IShared", Kind: KindInterface, GUID: "{SHARED-IID}"}, {Name: "IBase", Kind: KindInterface, GUID: "{BASE-IID}"}},
	}
	root := &Library{
		Identity: Identity{GUID: "{DERIVED-LIB}", Version: "1.0", LCID: "0"},
		Name: "Derived", References: []Identity{baseID},
		Types: []Type{{
			Name: "IDerived", Kind: KindInterface, GUID: "{DERIVED-IID}",
			ImplementedInterfaces: []ImplementedInterface{
				{Reference: TypeReference{Name: "IBase", Library: &baseID}},
				{Reference: TypeReference{Name: "IShared", Library: &baseID}},
			},
		}},
	}
	registry := NewRegistry()
	if err := registry.Register(base); err != nil { t.Fatal(err) }
	if err := registry.Register(root); err != nil { t.Fatal(err) }
	chain, err := root.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IDerived"})
	if err != nil { t.Fatalf("resolve inheritance: %v", err) }
	if len(chain) != 3 {
		t.Fatalf("chain length = %d, want 3: %#v", len(chain), chain)
	}
	if chain[0].Name != "IDerived" || chain[1].Name != "IBase" || chain[2].Name != "IShared" {
		t.Fatalf("unexpected root-first chain: %#v", chain)
	}
	if chain[1].Library.Key() != baseID.Key() || chain[2].Library.Key() != baseID.Key() {
		t.Fatalf("external interfaces lost library identity: %#v", chain)
	}
}

func TestResolveInterfaceInheritanceWithProviderDisambiguatesSameNames(t *testing.T) {
	firstID := Identity{GUID: "{SAME-A}", Version: "1.0", LCID: "0"}
	secondID := Identity{GUID: "{SAME-B}", Version: "1.0", LCID: "0"}
	first := &Library{Identity: firstID, Name: "First", Types: []Type{{Name: "ICommon", Kind: KindInterface, GUID: "{IID-A}"}}}
	second := &Library{Identity: secondID, Name: "Second", Types: []Type{{Name: "ICommon", Kind: KindInterface, GUID: "{IID-B}"}}}
	root := &Library{
		Identity: Identity{GUID: "{SAME-ROOT}", Version: "1.0", LCID: "0"},
		Name: "Root", References: []Identity{firstID, secondID},
		Types: []Type{{
			Name: "IRoot", Kind: KindInterface,
			ImplementedInterfaces: []ImplementedInterface{
				{Reference: TypeReference{Name: "ICommon", Library: &firstID}},
				{Reference: TypeReference{Name: "ICommon", Library: &secondID}},
			},
		}},
	}
	registry := NewRegistry()
	for _, library := range []*Library{first, second, root} {
		if err := registry.Register(library); err != nil { t.Fatal(err) }
	}
	chain, err := root.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IRoot"})
	if err != nil { t.Fatalf("resolve same-named interfaces: %v", err) }
	if len(chain) != 3 || chain[1].Library.Key() != firstID.Key() || chain[2].Library.Key() != secondID.Key() {
		t.Fatalf("same-named interfaces were conflated: %#v", chain)
	}
}

func TestResolveInterfaceInheritanceWithProviderDetectsCycle(t *testing.T) {
	identity := Identity{GUID: "{INTERFACE-CYCLE}", Version: "1.0", LCID: "0"}
	library := &Library{
		Identity: identity, Name: "Cycle",
		Types: []Type{
			{Name: "IA", Kind: KindInterface, ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "IB"}}}},
			{Name: "IB", Kind: KindInterface, ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "IA"}}}},
		},
	}
	registry := NewRegistry()
	if err := registry.Register(library); err != nil { t.Fatal(err) }
	_, err := library.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IA"})
	if err == nil || !strings.Contains(err.Error(), "interface inheritance cycle") {
		t.Fatalf("cycle error = %v, want interface inheritance cycle", err)
	}
}

func TestResolveInterfaceInheritanceWithProviderRejectsNonInterfaceBase(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{NON-INTERFACE-BASE}", Version: "1.0", LCID: "0"},
		Name: "NonInterface",
		Types: []Type{
			{Name: "IChild", Kind: KindInterface, ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "RecordBase"}}}},
			{Name: "RecordBase", Kind: KindRecord},
		},
	}
	registry := NewRegistry()
	if err := registry.Register(library); err != nil { t.Fatal(err) }
	_, err := library.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IChild"})
	if err == nil || !strings.Contains(err.Error(), "not an interface or dispatch") {
		t.Fatalf("non-interface base error = %v", err)
	}
}
