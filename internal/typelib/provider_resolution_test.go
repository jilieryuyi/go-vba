package typelib

import (
	"errors"
	"context"
	"fmt"
	"strings"
	"testing"
)

// ---- Consolidated from provider_resolution_test.go ----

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
	resolved, err := libA.ResolveTypeReferenceWithProvider(context.Background(), registry, "PublicWidget")
	if err != nil {
		t.Fatalf("resolve cross-library alias chain: %v", err)
	}
	widget, ok := libC.FindType("IWidget")
	if !ok {
		t.Fatal("LibraryC is missing IWidget")
	}
	want := widget.Identity(libC.Identity)
	if resolved != want {
		t.Fatalf("resolved identity = %#v, want %#v", resolved, want)
	}
	if resolved.Name != "IWidget" {
		t.Fatalf("resolved type name = %q, want IWidget", resolved.Name)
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
	_, err := libA.ResolveTypeReferenceWithProvider(context.Background(), registry, "AliasA")
	if err == nil || !strings.Contains(err.Error(), "type alias cycle") {
		t.Fatalf("cycle error = %v, want type alias cycle", err)
	}
}

func TestResolveTypeReferenceWithProviderBoundsAliasDepth(t *testing.T) {
	buildLibrary := func(aliasCount int) *Library {
		library := &Library{
			Identity: Identity{GUID: "{ALIAS-DEPTH}", Version: "1.0", LCID: "0"},
			Name: "AliasDepth",
			Types: make([]Type, 0, aliasCount+1),
		}
		for index := 0; index < aliasCount; index++ {
			target := fmt.Sprintf("Alias%03d", index+1)
			library.Types = append(library.Types, Type{
				Name: fmt.Sprintf("Alias%03d", index), Kind: KindAlias, BaseType: target,
			})
		}
		library.Types = append(library.Types, Type{
			Name: fmt.Sprintf("Alias%03d", aliasCount), Kind: KindInterface,
		})
		return library
	}

	t.Run("maximum depth accepted", func(t *testing.T) {
		library := buildLibrary(maxTypeAliasResolutionDepth)
		got, err := library.ResolveTypeReferenceWithProvider(context.Background(), nil, "Alias000")
		if err != nil {
			t.Fatalf("resolve alias chain at limit: %v", err)
		}
		if got.Name != fmt.Sprintf("Alias%03d", maxTypeAliasResolutionDepth) {
			t.Fatalf("resolved name = %q", got.Name)
		}
	})
	t.Run("depth over limit rejected", func(t *testing.T) {
		library := buildLibrary(maxTypeAliasResolutionDepth + 1)
		_, err := library.ResolveTypeReferenceWithProvider(context.Background(), nil, "Alias000")
		if err == nil || !strings.Contains(err.Error(), "exceeds maximum depth") {
			t.Fatalf("depth error = %v, want bounded-depth error", err)
		}
	})
	t.Run("external alias chain boundary", func(t *testing.T) {
		buildExternalChain := func(aliasCount int) (*Library, *Registry) {
			libraries := make([]*Library, aliasCount+1)
			for index := range libraries {
				identity := Identity{
					GUID: fmt.Sprintf("{ALIAS-DEPTH-%03d}", index),
					Version: "1.0", LCID: "0",
				}
				library := &Library{
					Identity: identity, Name: fmt.Sprintf("AliasDepth%03d", index),
					Types: []Type{{Name: "Alias000", Kind: KindInterface}},
				}
				if index < aliasCount {
					next := Identity{
						GUID: fmt.Sprintf("{ALIAS-DEPTH-%03d}", index+1),
						Version: "1.0", LCID: "0",
					}
					library.References = []Identity{next}
					library.Types[0] = Type{
						Name: "Alias000", Kind: KindAlias,
						BaseType: "Alias000", BaseTypeLibrary: &next,
					}
				}
				libraries[index] = library
			}
			registry := NewRegistry()
			for _, library := range libraries {
				if err := registry.Register(library); err != nil {
					t.Fatalf("register %s: %v", library.Name, err)
				}
			}
			return libraries[0], registry
		}
		t.Run("maximum depth accepted", func(t *testing.T) {
			root, registry := buildExternalChain(maxTypeAliasResolutionDepth)
			got, err := root.ResolveTypeReferenceWithProvider(context.Background(), registry, "Alias000")
			if err != nil {
				t.Fatalf("resolve external alias chain at limit: %v", err)
			}
			if got.Library.GUID != fmt.Sprintf("{ALIAS-DEPTH-%03d}", maxTypeAliasResolutionDepth) {
				t.Fatalf("resolved library = %q", got.Library.GUID)
			}
		})
		t.Run("depth over limit rejected", func(t *testing.T) {
			root, registry := buildExternalChain(maxTypeAliasResolutionDepth + 1)
			_, err := root.ResolveTypeReferenceWithProvider(context.Background(), registry, "Alias000")
			if err == nil || !strings.Contains(err.Error(), "exceeds maximum depth") {
				t.Fatalf("external depth error = %v, want bounded-depth error", err)
			}
		})
	})
}

func TestResolveInterfaceInheritanceWithProviderBoundsAliasDepth(t *testing.T) {
	buildExternalChain := func(aliasCount int) (*Library, *Registry) {
		libraries := make([]*Library, aliasCount+1)
		for index := range libraries {
			identity := Identity{
				GUID: fmt.Sprintf("{INHERIT-ALIAS-%03d}", index),
				Version: "1.0", LCID: "0",
			}
			library := &Library{
				Identity: identity, Name: fmt.Sprintf("InheritanceAlias%03d", index),
				Types: []Type{{Name: "Alias000", Kind: KindInterface}},
			}
			if index < aliasCount {
				next := Identity{
					GUID: fmt.Sprintf("{INHERIT-ALIAS-%03d}", index+1),
					Version: "1.0", LCID: "0",
				}
				library.References = []Identity{next}
				library.Types[0] = Type{
					Name: "Alias000", Kind: KindAlias,
					BaseType: "Alias000", BaseTypeLibrary: &next,
				}
			}
			libraries[index] = library
		}
		registry := NewRegistry()
		for _, library := range libraries {
			if err := registry.Register(library); err != nil {
				t.Fatalf("register %s: %v", library.Name, err)
			}
		}
		return libraries[0], registry
	}
	t.Run("maximum depth accepted", func(t *testing.T) {
		root, registry := buildExternalChain(maxTypeAliasResolutionDepth)
		got, err := root.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "Alias000"})
		if err != nil {
			t.Fatalf("resolve interface alias chain at limit: %v", err)
		}
		if len(got) != 1 || got[0].Library.GUID != fmt.Sprintf("{INHERIT-ALIAS-%03d}", maxTypeAliasResolutionDepth) {
			t.Fatalf("resolved inheritance = %#v", got)
		}
	})
	t.Run("depth over limit rejected", func(t *testing.T) {
		root, registry := buildExternalChain(maxTypeAliasResolutionDepth + 1)
		_, err := root.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "Alias000"})
		if err == nil || !strings.Contains(err.Error(), "exceeds maximum depth") {
			t.Fatalf("interface alias depth error = %v, want bounded-depth error", err)
		}
	})
}

func TestResolveInterfaceInheritanceWithProviderHandlesDeepGraphsIteratively(t *testing.T) {
	const interfaceCount = 8192
	library := &Library{
		Identity: Identity{GUID: "{DEEP-INHERITANCE}", Version: "1.0", LCID: "0"},
		Name: "DeepInheritance",
		Types: make([]Type, interfaceCount),
	}
	for index := range library.Types {
		library.Types[index] = Type{
			Name: fmt.Sprintf("ILevel%05d", index),
			Kind: KindInterface,
		}
		if index+1 < interfaceCount {
			library.Types[index].ImplementedInterfaces = []ImplementedInterface{{
				Reference: TypeReference{Name: fmt.Sprintf("ILevel%05d", index+1)},
			}}
		}
	}
	got, err := library.ResolveInterfaceInheritanceWithProvider(
		context.Background(), nil, TypeReference{Name: "ILevel00000"},
	)
	if err != nil {
		t.Fatalf("resolve deep interface inheritance: %v", err)
	}
	if len(got) != interfaceCount {
		t.Fatalf("resolved %d interfaces, want %d", len(got), interfaceCount)
	}
	if got[0].Name != "ILevel00000" || got[len(got)-1].Name != fmt.Sprintf("ILevel%05d", interfaceCount-1) {
		t.Fatalf("inheritance order endpoints = %q ... %q", got[0].Name, got[len(got)-1].Name)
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
	_, err := root.ResolveTypeReferenceWithProvider(context.Background(), provider, "ExternalAlias")
	if err == nil || !strings.Contains(err.Error(), "provider returned mismatched identity") {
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
	_, err := root.ResolveTypeReferenceWithProvider(context.Background(),
		fixedLibraryProvider{library: external}, "ExternalAlias")
	if err == nil || !strings.Contains(err.Error(), "undeclared type library") {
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
	_, err := root.ResolveTypeReferenceWithProvider(context.Background(),
		fixedLibraryProvider{library: invalid}, "ExternalAlias")
	if err == nil || !strings.Contains(err.Error(), "invalid type library") {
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
	_, err := root.ResolveTypeReferenceWithProvider(context.Background(),
		fixedLibraryProvider{library: invalid}, "ExternalAlias")
	if err == nil || !strings.Contains(err.Error(), "provider returned invalid type library") {
		t.Fatalf("invalid provider library error = %v, want structural validation failure", err)
	}
}

func TestResolveEnumValueWithProviderFollowsExternalAliasChain(t *testing.T) {
	enumIdentity := Identity{GUID: "{EXTERNAL-ENUM-LIB}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: enumIdentity,
		Name: "ExternalEnums",
		Types: []Type{{
			Name: "Color",
			Kind: KindEnum,
			Members: []Member{
				{Name: "Red", Kind: MemberConstant, Value: int64(1)},
				{Name: "Blue", Kind: MemberConstant, Value: int64(2)},
			},
		}},
	}
	aliasIdentity := Identity{GUID: "{ALIAS-LIB}", Version: "1.0", LCID: "0"}
	root := &Library{
		Identity: aliasIdentity,
		Name: "Consumer",
		References: []Identity{enumIdentity},
		Types: []Type{{
			Name: "PaletteColor",
			Kind: KindAlias,
			BaseType: "Color",
			BaseTypeLibrary: &enumIdentity,
		}},
	}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil {
		t.Fatal(err)
	}
	value, err := root.ResolveEnumValueWithProvider(context.Background(), registry, "palettecolor", "BLUE")
	if err != nil {
		t.Fatalf("resolve external enum member: %v", err)
	}
	if value != int64(2) {
		t.Fatalf("external enum value = %#v, want int64(2)", value)
	}
}

func TestResolveEnumValueWithProviderRejectsNonEnumAliasTarget(t *testing.T) {
	externalIdentity := Identity{GUID: "{EXTERNAL-NON-ENUM}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: externalIdentity,
		Name: "ExternalTypes",
		Types: []Type{{Name: "IWidget", Kind: KindInterface}},
	}
	root := &Library{
		Identity: Identity{GUID: "{NON-ENUM-ROOT}", Version: "1.0", LCID: "0"},
		Name: "Consumer",
		References: []Identity{externalIdentity},
		Types: []Type{{
			Name: "WidgetAlias", Kind: KindAlias,
			BaseType: "IWidget", BaseTypeLibrary: &externalIdentity,
		}},
	}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil {
		t.Fatal(err)
	}
	if _, err := root.ResolveEnumValueWithProvider(context.Background(), registry, "WidgetAlias", "Open"); err == nil || !strings.Contains(err.Error(), "not an enum") {
		t.Fatalf("non-enum alias error = %v, want not-an-enum", err)
	}
}


// ---- Consolidated from resolver_provider_regression_test.go ----

type resolverProviderFunc func(context.Context, Identity) (*Library, error)

func (f resolverProviderFunc) LoadTypeLibrary(ctx context.Context, identity Identity) (*Library, error) {
	return f(ctx, identity)
}

func TestResolveTypeReferenceRejectsInvalidProviderSnapshots(t *testing.T) {
	dependencyID := Identity{GUID: "{RESOLVER-DEPENDENCY}", Version: "1", LCID: "0"}
	wrongID := Identity{GUID: "{RESOLVER-WRONG}", Version: "1", LCID: "0"}
	target := graphTestLibrary(dependencyID.GUID)
	target.Types = []Type{{Name: "IService", Kind: KindInterface, GUID: "{RESOLVER-I-SERVICE}"}}

	tests := []struct {
		name    string
		resolve func(*Library, Provider) error
	}{
		{
			name: "qualified member type",
			resolve: func(root *Library, provider Provider) error {
				_, err := root.ResolveTypeReferenceInLibrary(context.Background(), provider, &dependencyID, "IService")
				return err
			},
		},
		{
			name: "external alias target",
			resolve: func(root *Library, provider Provider) error {
				_, err := root.ResolveTypeReferenceWithProvider(context.Background(), provider, "ServiceAlias")
				return err
			},
		},
	}

	for _, test := range tests {
		for _, providerCase := range []struct {
			name     string
			provider Provider
			want     string
		}{
			{
				name: "nil snapshot",
				provider: resolverProviderFunc(func(context.Context, Identity) (*Library, error) {
					return nil, nil
				}),
				want: "nil type library",
			},
			{
				name: "identity substitution",
				provider: resolverProviderFunc(func(context.Context, Identity) (*Library, error) {
					return graphTestLibrary(wrongID.GUID), nil
				}),
				want: "mismatched identity",
			},
		} {
			t.Run(test.name+"/"+providerCase.name, func(t *testing.T) {
				root := graphTestLibrary("{RESOLVER-ROOT}", dependencyID)
				root.Types = []Type{{
					Name: "ServiceAlias", Kind: KindAlias, BaseType: "IService",
					BaseTypeLibrary: &dependencyID,
				}}
				err := test.resolve(root, providerCase.provider)
				if err == nil || !strings.Contains(err.Error(), providerCase.want) {
					t.Fatalf("resolution error = %v, want substring %q", err, providerCase.want)
				}
			})
		}
	}

	// A correctly identified snapshot remains resolvable through both paths.
	root := graphTestLibrary("{RESOLVER-ROOT}", dependencyID)
	root.Types = []Type{{
		Name: "ServiceAlias", Kind: KindAlias, BaseType: "IService",
		BaseTypeLibrary: &dependencyID,
	}}
	provider := resolverProviderFunc(func(context.Context, Identity) (*Library, error) {
		return target.Clone(), nil
	})
	if _, err := root.ResolveTypeReferenceWithProvider(context.Background(), provider, "ServiceAlias"); err != nil {
		t.Fatalf("valid external alias resolution: %v", err)
	}
	if _, err := root.ResolveTypeReferenceInLibrary(context.Background(), provider, &dependencyID, "IService"); err != nil {
		t.Fatalf("valid qualified type resolution: %v", err)
	}
}


func TestResolveInterfaceInheritanceWithProviderRequiresProviderOnlyForExternalReferences(t *testing.T) {
	externalIdentity := Identity{GUID: "{NO-PROVIDER-EXTERNAL}", Version: "1.0", LCID: "0"}
	root := &Library{
		Identity: Identity{GUID: "{NO-PROVIDER-ROOT}", Version: "1.0", LCID: "0"},
		Name: "NoProviderRoot",
		References: []Identity{externalIdentity},
		Types: []Type{
			{Name: "ILocal", Kind: KindInterface},
			{
				Name: "IExternalAlias", Kind: KindAlias,
				BaseType: "IExternal", BaseTypeLibrary: &externalIdentity,
			},
		},
	}
	if _, err := root.ResolveInterfaceInheritanceWithProvider(context.Background(), nil, TypeReference{Name: "ILocal"}); err != nil {
		t.Fatalf("resolve local interface without provider: %v", err)
	}
	_, err := root.ResolveInterfaceInheritanceWithProvider(context.Background(), nil, TypeReference{Name: "IExternalAlias"})
	if err == nil || !strings.Contains(err.Error(), "requires a provider") {
		t.Fatalf("external resolution error = %v, want missing-provider error", err)
	}
}


func TestResolveCoClassInterfacesWithProviderAllowsProviderFreeLocalReferences(t *testing.T) {
	local := &Library{
		Identity: Identity{GUID: "{LOCAL-COCLASS}", Version: "1.0", LCID: "0"},
		Name: "LocalCoClass",
		Types: []Type{
			{Name: "ILocal", Kind: KindInterface},
			{
				Name: "LocalObject", Kind: KindCoClass,
				ImplementedInterfaces: []ImplementedInterface{{
					Reference: TypeReference{Name: "ILocal"},
					Default: true,
				}},
			},
		},
	}
	resolved, err := local.ResolveCoClassInterfacesWithProvider(context.Background(), nil, "LocalObject")
	if err != nil {
		t.Fatalf("resolve local CoClass without provider: %v", err)
	}
	if resolved.Default == nil || resolved.Default.Name != "ILocal" {
		t.Fatalf("default interface = %#v, want ILocal", resolved.Default)
	}
	if len(resolved.Implemented) != 1 || resolved.Implemented[0].Name != "ILocal" {
		t.Fatalf("implemented interfaces = %#v, want ILocal", resolved.Implemented)
	}

	externalIdentity := Identity{GUID: "{EXTERNAL-COCLASS}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: Identity{GUID: "{EXTERNAL-COCLASS-ROOT}", Version: "1.0", LCID: "0"},
		Name: "ExternalCoClass",
		References: []Identity{externalIdentity},
		Types: []Type{{
			Name: "ExternalObject", Kind: KindCoClass,
			ImplementedInterfaces: []ImplementedInterface{{
				Reference: TypeReference{Name: "IExternal", Library: &externalIdentity},
			}},
		}},
	}
	_, err = external.ResolveCoClassInterfacesWithProvider(context.Background(), nil, "ExternalObject")
	if err == nil || !strings.Contains(err.Error(), "requires a provider") {
		t.Fatalf("external CoClass resolution error = %v, want missing-provider error", err)
	}
}


func TestResolveInterfaceInheritanceWithProviderHonorsCanceledContextBeforeExternalLoad(t *testing.T) {
	externalIdentity := Identity{GUID: "{CANCELED-EXTERNAL}", Version: "1.0", LCID: "0"}
	root := &Library{
		Identity: Identity{GUID: "{CANCELED-ROOT}", Version: "1.0", LCID: "0"},
		Name: "CanceledRoot",
		References: []Identity{externalIdentity},
		Types: []Type{{
			Name: "IExternal", Kind: KindInterface,
		}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := root.ResolveInterfaceInheritanceWithProvider(ctx, NewRegistry(), TypeReference{
		Name: "IExternal", Library: &externalIdentity,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("resolution error = %v, want context.Canceled", err)
	}
}


func TestResolveInterfaceMembersWithProviderReusesDeclaringLibrarySnapshot(t *testing.T) {
	externalIdentity := Identity{GUID: "{MEMBER-SNAPSHOT-EXTERNAL}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: externalIdentity,
		Name: "MemberSnapshotExternal",
		Types: []Type{
			{Name: "IFirst", Kind: KindInterface, Members: []Member{{Name: "First", Kind: MemberMethod, InvokeKind: InvokeMethod}}},
			{Name: "ISecond", Kind: KindInterface, Members: []Member{{Name: "Second", Kind: MemberMethod, InvokeKind: InvokeMethod}}},
		},
	}
	root := &Library{
		Identity: Identity{GUID: "{MEMBER-SNAPSHOT-ROOT}", Version: "1.0", LCID: "0"},
		Name: "MemberSnapshotRoot",
		References: []Identity{externalIdentity},
		Types: []Type{{
			Name: "IRoot", Kind: KindInterface,
			Members: []Member{{Name: "Root", Kind: MemberMethod, InvokeKind: InvokeMethod}},
			ImplementedInterfaces: []ImplementedInterface{
				{Reference: TypeReference{Name: "IFirst", Library: &externalIdentity}},
				{Reference: TypeReference{Name: "ISecond", Library: &externalIdentity}},
			},
		}},
	}
	loads := 0
	provider := resolverProviderFunc(func(context.Context, Identity) (*Library, error) {
		loads++
		return external.Clone(), nil
	})
	members, err := root.ResolveInterfaceMembersWithProvider(context.Background(), provider, TypeReference{Name: "IRoot"})
	if err != nil {
		t.Fatalf("resolve inherited members: %v", err)
	}
	if loads != 1 {
		t.Fatalf("external snapshot loads = %d, want 1 shared snapshot across inheritance and member materialization", loads)
	}
	if len(members) != 3 {
		t.Fatalf("resolved members = %d, want root plus two external declarations", len(members))
	}
}


func TestResolveCoClassInterfacesWithProviderReusesReferencedSnapshots(t *testing.T) {
	externalIdentity := Identity{GUID: "{COCLASS-SNAPSHOT-EXTERNAL}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: externalIdentity,
		Name: "CoClassSnapshotExternal",
		Types: []Type{{Name: "IShared", Kind: KindInterface}},
	}
	root := &Library{
		Identity: Identity{GUID: "{COCLASS-SNAPSHOT-ROOT}", Version: "1.0", LCID: "0"},
		Name: "CoClassSnapshotRoot",
		References: []Identity{externalIdentity},
		Types: []Type{{
			Name: "SnapshotObject",
			Kind: KindCoClass,
			ImplementedInterfaces: []ImplementedInterface{{
				Reference: TypeReference{Name: "IShared", Library: &externalIdentity},
				Default: true,
			}},
			DefaultInterfaceRef: &TypeReference{Name: "IShared", Library: &externalIdentity},
			SourceInterfaceRefs: []TypeReference{{Name: "IShared", Library: &externalIdentity}},
		}},
	}
	loads := 0
	provider := resolverProviderFunc(func(context.Context, Identity) (*Library, error) {
		loads++
		return external.Clone(), nil
	})
	resolved, err := root.ResolveCoClassInterfacesWithProvider(context.Background(), provider, "SnapshotObject")
	if err != nil {
		t.Fatalf("resolve CoClass interfaces: %v", err)
	}
	if loads != 1 {
		t.Fatalf("external snapshot loads = %d, want 1 across implemented/default/source references", loads)
	}
	if resolved.Default == nil || resolved.Default.Key() != (TypeIdentity{Library: externalIdentity, Name: "IShared", Kind: KindInterface}).Key() {
		t.Fatalf("default interface = %#v, want external IShared", resolved.Default)
	}
	if len(resolved.Implemented) != 1 || len(resolved.Sources) != 1 {
		t.Fatalf("resolved interfaces = implemented:%d sources:%d, want 1 each", len(resolved.Implemented), len(resolved.Sources))
	}
}


func TestResolveCoClassInterfacesWithProviderChecksTransitiveDeclarationsBeforeCacheReuse(t *testing.T) {
	build := func(cDeclaresB bool) (*Library, map[string]*Library) {
		identityA := Identity{GUID: "{COCLASS-TRANSITIVE-A}", Version: "1.0", LCID: "0"}
		identityB := Identity{GUID: "{COCLASS-TRANSITIVE-B}", Version: "1.0", LCID: "0"}
		identityC := Identity{GUID: "{COCLASS-TRANSITIVE-C}", Version: "1.0", LCID: "0"}
		libB := &Library{
			Identity: identityB,
			Name: "TransitiveB",
			Types: []Type{
				{Name: "IShared", Kind: KindInterface},
				{Name: "ISharedC", Kind: KindInterface},
			},
		}
		libA := &Library{
			Identity: identityA,
			Name: "TransitiveA",
			References: []Identity{identityB},
			Types: []Type{{Name: "AliasA", Kind: KindAlias, BaseType: "IShared", BaseTypeLibrary: &identityB}},
		}
		libC := &Library{
			Identity: identityC,
			Name: "TransitiveC",
			Types: []Type{{Name: "AliasC", Kind: KindAlias, BaseType: "ISharedC", BaseTypeLibrary: &identityB}},
		}
		if cDeclaresB {
			libC.References = []Identity{identityB}
		}
		root := &Library{
			Identity: Identity{GUID: "{COCLASS-TRANSITIVE-ROOT}", Version: "1.0", LCID: "0"},
			Name: "TransitiveRoot",
			References: []Identity{identityA, identityC},
			Types: []Type{{
				Name: "TransitiveObject",
				Kind: KindCoClass,
				ImplementedInterfaces: []ImplementedInterface{
					{Reference: TypeReference{Name: "AliasA", Library: &identityA}},
					{Reference: TypeReference{Name: "AliasC", Library: &identityC}},
				},
			}},
		}
		return root, map[string]*Library{
			identityA.Key(): libA,
			identityB.Key(): libB,
			identityC.Key(): libC,
		}
	}

	t.Run("shared transitive dependency is loaded once", func(t *testing.T) {
		root, libraries := build(true)
		loads := make(map[string]int)
		provider := resolverProviderFunc(func(_ context.Context, identity Identity) (*Library, error) {
			loads[identity.Key()]++
			library := libraries[identity.Key()]
			if library == nil {
				return nil, fmt.Errorf("unexpected library %q", identity.Key())
			}
			return library.Clone(), nil
		})
		resolved, err := root.ResolveCoClassInterfacesWithProvider(context.Background(), provider, "TransitiveObject")
		if err != nil {
			t.Fatalf("resolve CoClass with shared transitive dependency: %v", err)
		}
		if len(resolved.Implemented) != 2 {
			t.Fatalf("implemented interfaces = %d, want 2", len(resolved.Implemented))
		}
		identityB := Identity{GUID: "{COCLASS-TRANSITIVE-B}", Version: "1.0", LCID: "0"}
		if loads[identityB.Key()] != 1 {
			t.Fatalf("shared transitive library loads = %#v, want B loaded once", loads)
		}
	})

	t.Run("invalid transitive dependency is rejected despite cached snapshot", func(t *testing.T) {
		root, libraries := build(false)
		loads := make(map[string]int)
		provider := resolverProviderFunc(func(_ context.Context, identity Identity) (*Library, error) {
			loads[identity.Key()]++
			library := libraries[identity.Key()]
			if library == nil {
				return nil, fmt.Errorf("unexpected library %q", identity.Key())
			}
			return library.Clone(), nil
		})
		_, err := root.ResolveCoClassInterfacesWithProvider(context.Background(), provider, "TransitiveObject")
		if err == nil || !strings.Contains(err.Error(), "undeclared base type library") {
			t.Fatalf("invalid transitive dependency error = %v, want snapshot validation error", err)
		}
		identityB := Identity{GUID: "{COCLASS-TRANSITIVE-B}", Version: "1.0", LCID: "0"}
		if loads[identityB.Key()] != 1 {
			t.Fatalf("shared transitive library loads = %#v, want B loaded once before declaration rejection", loads)
		}
	})
}

// TestResolveCoClassInterfacesWithProviderHonorsCanceledContextBeforeExternalLoad
// keeps CoClass resolution consistent with interface-inheritance resolution.
func TestResolveCoClassInterfacesWithProviderHonorsCanceledContextBeforeExternalLoad(t *testing.T) {
	externalIdentity := Identity{GUID: "{CANCELED-COCLASS-EXTERNAL}", Version: "1.0", LCID: "0"}
	root := &Library{
		Identity: Identity{GUID: "{CANCELED-COCLASS-ROOT}", Version: "1.0", LCID: "0"},
		Name: "CanceledCoClassRoot",
		References: []Identity{externalIdentity},
		Types: []Type{{
			Name: "CanceledObject",
			Kind: KindCoClass,
			ImplementedInterfaces: []ImplementedInterface{{
				Reference: TypeReference{Name: "IExternal", Library: &externalIdentity},
			}},
		}},
	}
	calls := 0
	provider := resolverProviderFunc(func(context.Context, Identity) (*Library, error) {
		calls++
		return nil, fmt.Errorf("provider must not be called for canceled context")
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := root.ResolveCoClassInterfacesWithProvider(ctx, provider, "CanceledObject")
	if err != context.Canceled {
		t.Fatalf("resolution error = %v, want context.Canceled", err)
	}
	if calls != 0 {
		t.Fatalf("provider calls = %d, want 0 for canceled context", calls)
	}
}

func TestResolveCoClassInterfacesWithProviderHonorsCanceledContextWithoutReferences(t *testing.T) {
	root := &Library{
		Identity: Identity{GUID: "{CANCELED-EMPTY-COCLASS-ROOT}", Version: "1.0", LCID: "0"},
		Name: "CanceledEmptyCoClassRoot",
		Types: []Type{{
			Name: "EmptyObject",
			Kind: KindCoClass,
		}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	resolved, err := root.ResolveCoClassInterfacesWithProvider(ctx, nil, "EmptyObject")
	if err != context.Canceled {
		t.Fatalf("resolution error = %v, want context.Canceled", err)
	}
	if resolved.Default != nil || len(resolved.Implemented) != 0 || len(resolved.Sources) != 0 {
		t.Fatalf("partial result = %#v, want empty result on canceled context", resolved)
	}
}

func TestResolveCoClassInterfacesWithProviderDeduplicatesRepeatedDefaultIdentity(t *testing.T) {
	root := &Library{
		Identity: Identity{GUID: "{DUPLICATE-DEFAULT-ROOT}", Version: "1.0", LCID: "0"},
		Name: "DuplicateDefaultRoot",
		Types: []Type{
			{Name: "IDefault", Kind: KindInterface},
			{
				Name: "DuplicateDefaultObject",
				Kind: KindCoClass,
				ImplementedInterfaces: []ImplementedInterface{
					{Reference: TypeReference{Name: "IDefault"}, Default: true},
					{Reference: TypeReference{Name: "IDefault"}, Default: true},
				},
			},
		},
	}

	resolved, err := root.ResolveCoClassInterfacesWithProvider(context.Background(), nil, "DuplicateDefaultObject")
	if err != nil {
		t.Fatalf("resolve repeated default interface: %v", err)
	}
	want := (TypeIdentity{Library: root.Identity, Name: "IDefault", Kind: KindInterface}).Key()
	if resolved.Default == nil || resolved.Default.Key() != want {
		t.Fatalf("default interface = %#v, want %q", resolved.Default, want)
	}
	if len(resolved.Implemented) != 1 {
		t.Fatalf("implemented interfaces = %#v, want one deduplicated identity", resolved.Implemented)
	}
}

func TestResolveCoClassInterfacesWithProviderSeparatesDefaultAndDefaultSource(t *testing.T) {
	root := &Library{
		Identity: Identity{GUID: "{DEFAULT-SOURCE-ROOT}", Version: "1.0", LCID: "0"},
		Name: "DefaultSourceRoot",
		Types: []Type{
			{Name: "IEvents", Kind: KindDispatch},
			{
				Name: "EventSourceObject",
				Kind: KindCoClass,
				ImplementedInterfaces: []ImplementedInterface{{
					Reference: TypeReference{Name: "IEvents"},
					Source: true,
					Default: true,
				}},
			},
		},
	}

	resolved, err := root.ResolveCoClassInterfacesWithProvider(context.Background(), nil, "EventSourceObject")
	if err != nil {
		t.Fatalf("resolve default source interface: %v", err)
	}
	if resolved.Default != nil {
		t.Fatalf("default interface = %#v, want nil for a source-only default", resolved.Default)
	}
	if len(resolved.Sources) != 1 || resolved.Sources[0].Name != "IEvents" {
		t.Fatalf("source interfaces = %#v, want IEvents", resolved.Sources)
	}
	if len(resolved.DefaultSources) != 1 || resolved.DefaultSources[0].Name != "IEvents" {
		t.Fatalf("default source interfaces = %#v, want IEvents", resolved.DefaultSources)
	}
}

func TestResolveCoClassInterfacesWithProviderRejectsConflictingDefaultReference(t *testing.T) {
	root := &Library{
		Identity: Identity{GUID: "{CONFLICTING-DEFAULT-ROOT}", Version: "1.0", LCID: "0"},
		Name: "ConflictingDefaultRoot",
		Types: []Type{
			{Name: "IFirst", Kind: KindInterface},
			{Name: "ISecond", Kind: KindInterface},
			{
				Name: "ConflictingObject",
				Kind: KindCoClass,
				ImplementedInterfaces: []ImplementedInterface{{
					Reference: TypeReference{Name: "IFirst"},
					Default: true,
				}},
				DefaultInterfaceRef: &TypeReference{Name: "ISecond"},
			},
		},
	}

	_, err := root.ResolveCoClassInterfacesWithProvider(context.Background(), nil, "ConflictingObject")
	if err == nil || !strings.Contains(err.Error(), "conflicts with default implemented interface") {
		t.Fatalf("resolution error = %v, want conflicting default-interface error", err)
	}
}

func TestResolveCoClassInterfacesWithProviderRejectsDistinctDefaultIdentities(t *testing.T) {
	root := &Library{
		Identity: Identity{GUID: "{DISTINCT-DEFAULT-ROOT}", Version: "1.0", LCID: "0"},
		Name: "DistinctDefaultRoot",
		Types: []Type{
			{Name: "IFirst", Kind: KindInterface},
			{Name: "ISecond", Kind: KindDispatch},
			{
				Name: "AmbiguousDefaultObject",
				Kind: KindCoClass,
				ImplementedInterfaces: []ImplementedInterface{
					{Reference: TypeReference{Name: "IFirst"}, Default: true},
					{Reference: TypeReference{Name: "ISecond"}, Default: true},
				},
			},
		},
	}

	_, err := root.ResolveCoClassInterfacesWithProvider(context.Background(), nil, "AmbiguousDefaultObject")
	if err == nil || !strings.Contains(err.Error(), "multiple default interfaces") {
		t.Fatalf("resolution error = %v, want multiple-default-interface error", err)
	}
}
