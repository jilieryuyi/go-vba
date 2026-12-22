package typelib

import (
	"context"
	"fmt"
	"strings"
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
			{Name: "EventsAliasAlternate", Kind: KindAlias, BaseType: "IEvents"},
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
				{Reference: TypeReference{Name: "EventsAliasAlternate", Library: &extID}, Source: true, Default: true}, // distinct aliases resolving to one identity must deduplicate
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
	externalID := Identity{GUID: "{COCLASS-CONFLICT-EXT}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: externalID, Name: "ExternalConflict",
		Types: []Type{{Name: "ISecond", Kind: KindInterface, GUID: "{EXTERNAL-SECOND-IID}"}},
	}
	// The structural validator can reject this raw identity mismatch
	// before provider resolution. Keep the root deliberately unregistered
	// below so this test also exercises the resolver's independent identity
	// check against the two resolved interface identities.
	library := &Library{
		Identity: Identity{GUID: "{COCLASS-CONFLICT}", Version: "1.0", LCID: "0"},
		Name: "Conflict", References: []Identity{externalID},
		Types: []Type{
			{Name: "ILocalSecond", Kind: KindInterface, GUID: "{LOCAL-SECOND-IID}"},
			{
				Name: "WidgetClass", Kind: KindCoClass,
				DefaultInterfaceRef: &TypeReference{Name: "ISecond", Library: &externalID},
				ImplementedInterfaces: []ImplementedInterface{{
					Reference: TypeReference{Name: "ILocalSecond"},
					Default:   true,
				}},
			},
		},
	}
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "conflicts with default interface reference") {
		t.Fatalf("structural validation error = %v, want early default identity conflict", err)
	}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil {
		t.Fatal(err)
	}
	// Do not register the intentionally invalid root snapshot: Registry
	// correctly validates every registered library. The resolver itself does
	// not require the root to come from Provider and must still reject the
	// conflicting canonical identities.
	_, err := library.ResolveCoClassInterfacesWithProvider(context.Background(), registry, "WidgetClass")
	if err == nil || !strings.Contains(err.Error(), "conflicts with default implemented interface") {
		t.Fatalf("resolution error = %v, want default interface identity conflict", err)
	}
}

func TestResolveCoClassInterfacesWithProviderBoundsAliasDepth(t *testing.T) {
	buildChain := func(aliasCount int) (*Library, *Registry) {
		libraries := make([]*Library, aliasCount+1)
		for index := range libraries {
			identity := Identity{
				GUID: fmt.Sprintf("{COCLASS-ALIAS-DEPTH-%03d}", index),
				Version: "1.0", LCID: "0",
			}
			library := &Library{
				Identity: identity,
				Name: fmt.Sprintf("CoClassAliasDepth%03d", index),
			}
			if index < aliasCount {
				next := Identity{
					GUID: fmt.Sprintf("{COCLASS-ALIAS-DEPTH-%03d}", index+1),
					Version: "1.0", LCID: "0",
				}
				library.References = []Identity{next}
				library.Types = []Type{{
					Name: "Alias000", Kind: KindAlias,
					BaseType: "Alias000", BaseTypeLibrary: &next,
				}}
			} else {
				library.Types = []Type{{Name: "Alias000", Kind: KindInterface, GUID: "{COCLASS-ALIAS-TARGET}"}}
			}
			libraries[index] = library
		}
		libraries[0].Types = append(libraries[0].Types, Type{
			Name: "WidgetClass", Kind: KindCoClass,
			ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "Alias000"}}},
		})
		registry := NewRegistry()
		for _, library := range libraries {
			if err := registry.Register(library); err != nil {
				t.Fatalf("register %s: %v", library.Name, err)
			}
		}
		return libraries[0], registry
	}
	t.Run("maximum depth accepted", func(t *testing.T) {
		root, registry := buildChain(maxTypeAliasResolutionDepth)
		got, err := root.ResolveCoClassInterfacesWithProvider(context.Background(), registry, "WidgetClass")
		if err != nil {
			t.Fatalf("resolve CoClass alias chain at limit: %v", err)
		}
		if len(got.Implemented) != 1 || got.Implemented[0].Library.GUID != fmt.Sprintf("{COCLASS-ALIAS-DEPTH-%03d}", maxTypeAliasResolutionDepth) {
			t.Fatalf("resolved interfaces = %#v", got.Implemented)
		}
	})
	t.Run("depth over limit rejected", func(t *testing.T) {
		root, registry := buildChain(maxTypeAliasResolutionDepth + 1)
		_, err := root.ResolveCoClassInterfacesWithProvider(context.Background(), registry, "WidgetClass")
		if err == nil || !strings.Contains(err.Error(), "exceeds maximum depth") {
			t.Fatalf("CoClass alias depth error = %v, want bounded-depth error", err)
		}
	})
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


func TestResolveCoClassInterfacesWithProviderHandlesAliasCyclesAndCanceledContext(t *testing.T) {
	identityA := Identity{GUID: "{COCLASS-CYCLE-A}", Version: "1.0", LCID: "0"}
	identityB := Identity{GUID: "{COCLASS-CYCLE-B}", Version: "1.0", LCID: "0"}
	libraryA := &Library{
		Identity: identityA,
		Name: "CoClassCycleA",
		References: []Identity{identityB},
		Types: []Type{{Name: "AliasA", Kind: KindAlias, BaseType: "AliasB", BaseTypeLibrary: &identityB}},
	}
	libraryB := &Library{
		Identity: identityB,
		Name: "CoClassCycleB",
		References: []Identity{identityA},
		Types: []Type{{Name: "AliasB", Kind: KindAlias, BaseType: "AliasA", BaseTypeLibrary: &identityA}},
	}
	root := &Library{
		Identity: Identity{GUID: "{COCLASS-CYCLE-ROOT}", Version: "1.0", LCID: "0"},
		Name: "CoClassCycleRoot",
		References: []Identity{identityA},
		Types: []Type{{
			Name: "CycleObject",
			Kind: KindCoClass,
			ImplementedInterfaces: []ImplementedInterface{{
				Reference: TypeReference{Name: "AliasA", Library: &identityA},
			}},
		}},
	}
	registry := NewRegistry()
	for _, library := range []*Library{libraryA, libraryB} {
		if err := registry.Register(library); err != nil {
			t.Fatalf("register %s: %v", library.Name, err)
		}
	}
	t.Run("cross-library alias cycle", func(t *testing.T) {
		_, err := root.ResolveCoClassInterfacesWithProvider(context.Background(), registry, "CycleObject")
		if err == nil || !strings.Contains(err.Error(), "type alias cycle") {
			t.Fatalf("CoClass alias cycle error = %v, want type alias cycle", err)
		}
	})
	t.Run("canceled context avoids provider call", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		loads := 0
		provider := resolverProviderFunc(func(context.Context, Identity) (*Library, error) {
			loads++
			return nil, fmt.Errorf("provider must not be called")
		})
		_, err := root.ResolveCoClassInterfacesWithProvider(ctx, provider, "CycleObject")
		if err == nil || !strings.Contains(err.Error(), context.Canceled.Error()) {
			t.Fatalf("canceled CoClass resolution error = %v, want context canceled", err)
		}
		if loads != 0 {
			t.Fatalf("provider loads = %d, want 0 for canceled context", loads)
		}
	})
}
