package typelib

import (
	"context"
	"testing"
)

func TestResolveCoClassInterfacesWithProviderResolvesQualifiedAliases(t *testing.T) {
	extID := Identity{GUID: "{COCLASS-EXT}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: extID, Name: "ExternalInterfaces",
		Types: []Type{
			{Name: "IWidget", Kind: KindInterface, GUID: "{COCLASS-WIDGET-IID}"},
			{Name: "IEvents", Kind: KindDispatch, GUID: "{COCLASS-EVENTS-IID}"},
			{Name: "WidgetAlias", Kind: KindAlias, BaseType: "IWidget"},
			{Name: "EventsAlias", Kind: KindAlias, BaseType: "IEvents"},
		},
	}
	root := &Library{
		Identity: Identity{GUID: "{COCLASS-ROOT}", Version: "1.0", LCID: "0"},
		Name: "Root", References: []Identity{extID},
		Types: []Type{{
			Name: "WidgetClass", Kind: KindCoClass,
			DefaultInterfaceRef: &TypeReference{Name: "WidgetAlias", Library: &extID},
			ImplementedInterfaces: []ImplementedInterface{
				{Reference: TypeReference{Name: "WidgetAlias", Library: &extID}, Default: true},
				{Reference: TypeReference{Name: "EventsAlias", Library: &extID}, Source: true, Default: true},
			},
			SourceInterfaceRefs: []TypeReference{{Name: "EventsAlias", Library: &extID}},
		}},
	}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil { t.Fatal(err) }
	if err := registry.Register(root); err != nil { t.Fatal(err) }
	got, err := root.ResolveCoClassInterfacesWithProvider(context.Background(), registry, "WidgetClass")
	if err != nil { t.Fatalf("resolve CoClass interfaces: %v", err) }
	widget, _ := external.FindType("IWidget")
	events, _ := external.FindType("IEvents")
	if got.Default == nil || got.Default.Key() != widget.Identity(extID).Key() {
		t.Fatalf("default interface = %#v, want %q", got.Default, widget.Identity(extID).Key())
	}
	if len(got.Implemented) != 2 || got.Implemented[0].Key() != widget.Identity(extID).Key() {
		t.Fatalf("implemented interfaces = %#v", got.Implemented)
	}
	if len(got.Sources) != 1 || got.Sources[0].Key() != events.Identity(extID).Key() {
		t.Fatalf("source interfaces should be identity-deduplicated: %#v", got.Sources)
	}
	if len(got.DefaultSources) != 1 || got.DefaultSources[0].Key() != events.Identity(extID).Key() {
		t.Fatalf("default source interfaces = %#v, want %q", got.DefaultSources, events.Identity(extID).Key())
	}
}

func TestResolveCoClassInterfacesWithProviderRejectsDefaultIdentityConflict(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{COCLASS-CONFLICT}", Version: "1.0", LCID: "0"},
		Name: "Conflict",
		Types: []Type{
			{Name: "IFirst", Kind: KindInterface, GUID: "{FIRST-IID}"},
			{Name: "ISecond", Kind: KindInterface, GUID: "{SECOND-IID}"},
			{
				Name: "WidgetClass", Kind: KindCoClass,
				DefaultInterfaceRef: &TypeReference{Name: "ISecond"},
				ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "IFirst"}, Default: true}},
			},
		},
	}
	registry := NewRegistry()
	if err := registry.Register(library); err != nil { t.Fatal(err) }
	_, err := library.ResolveCoClassInterfacesWithProvider(context.Background(), registry, "WidgetClass")
	if err == nil { t.Fatal("expected default interface identity conflict") }
}

func TestResolveCoClassInterfacesWithProviderRequiresCoClass(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{NOT-COCLASS}", Version: "1.0", LCID: "0"},
		Name: "NotCoClass",
		Types: []Type{{Name: "IWidget", Kind: KindInterface}},
	}
	_, err := library.ResolveCoClassInterfacesWithProvider(context.Background(), NewRegistry(), "IWidget")
	if err == nil { t.Fatal("expected non-CoClass error") }
}
