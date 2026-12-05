package typelib

import (
	"context"
	"testing"
)

func TestResolveInterfaceInheritanceWithProviderFollowsLocalAndExternalAliases(t *testing.T) {
	externalID := Identity{GUID: "{ALIAS-BASE-LIB}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: externalID,
		Name: "AliasBase",
		Types: []Type{{Name: "IBase", Kind: KindInterface, GUID: "{ALIAS-BASE-IID}"}},
	}
	root := &Library{
		Identity: Identity{GUID: "{ALIAS-ROOT-LIB}", Version: "1.0", LCID: "0"},
		Name: "AliasRoot",
		References: []Identity{externalID},
		Types: []Type{
			{Name: "IExternalAlias", Kind: KindAlias, BaseType: "IBase", BaseTypeLibrary: &externalID},
			{Name: "IDerived", Kind: KindInterface, GUID: "{ALIAS-DERIVED-IID}", ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "IExternalAlias"}}}},
			{Name: "IChildAlias", Kind: KindAlias, BaseType: "IDerived"},
		},
	}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(root); err != nil {
		t.Fatal(err)
	}
	chain, err := root.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IChildAlias"})
	if err != nil {
		t.Fatalf("resolve alias inheritance: %v", err)
	}
	if len(chain) != 2 || chain[0].Name != "IDerived" || chain[1].Name != "IBase" {
		t.Fatalf("unexpected alias-resolved chain: %#v", chain)
	}
	if chain[1].Library.Key() != externalID.Key() {
		t.Fatalf("external alias target identity = %#v, want library %q", chain[1], externalID.Key())
	}
}

func TestResolveInterfaceInheritanceWithProviderRejectsAliasCycle(t *testing.T) {
	identity := Identity{GUID: "{ALIAS-INTERFACE-CYCLE}", Version: "1.0", LCID: "0"}
	library := &Library{
		Identity: identity,
		Name: "AliasCycle",
		Types: []Type{
			{Name: "IAliasA", Kind: KindAlias, BaseType: "IAliasB"},
			{Name: "IAliasB", Kind: KindAlias, BaseType: "IAliasA"},
		},
	}
	registry := NewRegistry()
	if err := registry.Register(library); err != nil {
		t.Fatal(err)
	}
	_, err := library.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IAliasA"})
	if err == nil {
		t.Fatal("expected alias cycle error")
	}
}
