package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

type sameNamedInterfaceHost struct {
	identities map[string]string
}

func (*sameNamedInterfaceHost) VBATypeName() string { return "ConcreteSharedHost" }
func (*sameNamedInterfaceHost) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, "IShared")
}
func (host *sameNamedInterfaceHost) VBAInterfaceTypeIdentity(name string) string {
	return host.identities[strings.ToLower(strings.TrimSpace(name))]
}
func (*sameNamedInterfaceHost) ImplementsVBAInterfaceIdentity(identity string) bool {
	return identity == (typelib.TypeIdentity{
		Library: typelib.Identity{GUID: "{SHARED-LIB-A}", Version: "1.0", LCID: "0"},
		GUID: "{SHARED-IID-A}", Name: "IShared", Kind: typelib.KindDispatch,
	}).Key() || identity == (typelib.TypeIdentity{
		Library: typelib.Identity{GUID: "{SHARED-LIB-B}", Version: "1.0", LCID: "0"},
		GUID: "{SHARED-IID-B}", Name: "IShared", Kind: typelib.KindDispatch,
	}).Key()
}
func (*sameNamedInterfaceHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	switch request.TypeIdentity {
	case (typelib.TypeIdentity{
		Library: typelib.Identity{GUID: "{SHARED-LIB-A}", Version: "1.0", LCID: "0"},
		GUID: "{SHARED-IID-A}", Name: "IShared", Kind: typelib.KindDispatch,
	}).Key():
		return runtime.Long(101), nil
	case (typelib.TypeIdentity{
		Library: typelib.Identity{GUID: "{SHARED-LIB-B}", Version: "1.0", LCID: "0"},
		GUID: "{SHARED-IID-B}", Name: "IShared", Kind: typelib.KindDispatch,
	}).Key():
		return runtime.Long(202), nil
	default:
		return runtime.Variant{}, ErrUnsupportedMember
	}
}

func TestRegisterSameNamedExternalInterfacesByDistinctIdentity(t *testing.T) {
	libraryAID := typelib.Identity{GUID: "{SHARED-LIB-A}", Version: "1.0", LCID: "0"}
	libraryBID := typelib.Identity{GUID: "{SHARED-LIB-B}", Version: "1.0", LCID: "0"}
	makeLibrary := func(identity typelib.Identity, iid string) *typelib.Library {
		return &typelib.Library{
			Identity: identity,
			Name: identity.GUID,
			Types: []typelib.Type{{
				Name: "IShared", GUID: iid, Kind: typelib.KindDispatch,
				Members: []typelib.Member{{
					Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, ReturnType: "Long", DefaultMember: true,
				}},
			}},
		}
	}
	libraryA := makeLibrary(libraryAID, "{SHARED-IID-A}")
	libraryB := makeLibrary(libraryBID, "{SHARED-IID-B}")
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{libraryA, libraryB}); err != nil {
		t.Fatalf("register same-named interfaces from separate libraries: %v", err)
	}

	identityA := (typelib.TypeIdentity{
		Library: libraryAID, GUID: "{SHARED-IID-A}", Name: "IShared", Kind: typelib.KindDispatch,
	}).Key()
	identityB := (typelib.TypeIdentity{
		Library: libraryBID, GUID: "{SHARED-IID-B}", Name: "IShared", Kind: typelib.KindDispatch,
	}).Key()

	identities := ctx.ExternalTypeDefinitionIdentitiesByName("IShared")
	if len(identities) != 2 || identities[0] == identities[1] {
		t.Fatalf("same-named interface identities = %#v, want two distinct identities", identities)
	}
	if _, ok := ctx.ExternalTypeDefinitionByName("IShared"); ok {
		t.Fatal("ambiguity-aware name lookup accepted a name shared by two Type Libraries")
	}
	definitions := ctx.ExternalTypeDefinitionsByName("IShared")
	if len(definitions) != 2 {
		t.Fatalf("same-named interface definitions = %d, want 2", len(definitions))
	}
	definitions[0].Name = "mutated"
	if _, ok := ctx.ExternalTypeDefinitionByIdentity(identities[0]); !ok {
		t.Fatal("identity lookup failed after mutating a returned name-based snapshot")
	}

	host := &sameNamedInterfaceHost{identities: map[string]string{"ishared": identityA}}

	viewA, err := ctx.QueryExternalInterfaceByIdentity(runtime.ObjectValue(host), identityA)
	if err != nil {
		t.Fatalf("query library A IShared: %v", err)
	}
	viewB, err := ctx.QueryExternalInterfaceByIdentity(runtime.ObjectValue(host), identityB)
	if err != nil {
		t.Fatalf("query library B IShared: %v", err)
	}
	for _, test := range []struct {
		name string
		variable string
		view runtime.Variant
		want int64
	}{
		{name: "library A", variable: "sharedA", view: viewA, want: 101},
		{name: "library B", variable: "sharedB", view: viewB, want: 202},
	} {
		if err := ctx.DeclareVariable(test.variable, test.view); err != nil {
			t.Fatalf("%s: declare projected interface: %v", test.name, err)
		}
		result, err := ctx.Evaluate(parseExpressionForContext(test.variable + ".Run()"))
		if err != nil {
			t.Fatalf("%s: invoke identity-qualified member: %v", test.name, err)
		}
		if got, _ := result.Int64(); got != test.want {
			t.Fatalf("%s result = %d, want %d", test.name, got, test.want)
		}
		defaultResult, err := ctx.Evaluate(parseExpressionForContext(test.variable + "()"))
		if err != nil {
			t.Fatalf("%s: invoke identity-qualified default member: %v", test.name, err)
		}
		if got, _ := defaultResult.Int64(); got != test.want {
			t.Fatalf("%s default result = %d, want %d", test.name, got, test.want)
		}
	}
}

type nameOnlySameNamedInterfaceHost struct{}

func (*nameOnlySameNamedInterfaceHost) VBATypeName() string { return "NameOnlySharedHost" }
func (*nameOnlySameNamedInterfaceHost) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, "IShared")
}

func TestQuerySameNamedExternalInterfaceRequiresIdentityEvidence(t *testing.T) {
	libraryAID := typelib.Identity{GUID: "{SHARED-LIB-A}", Version: "1.0", LCID: "0"}
	libraryBID := typelib.Identity{GUID: "{SHARED-LIB-B}", Version: "1.0", LCID: "0"}
	makeLibrary := func(identity typelib.Identity, iid string) *typelib.Library {
		return &typelib.Library{
			Identity: identity,
			Name: identity.GUID,
			Types: []typelib.Type{{
				Name: "IShared", GUID: iid, Kind: typelib.KindDispatch,
			}},
		}
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{
		makeLibrary(libraryAID, "{SHARED-IID-A}"),
		makeLibrary(libraryBID, "{SHARED-IID-B}"),
	}); err != nil {
		t.Fatalf("register duplicate interface names: %v", err)
	}
	identityA := (typelib.TypeIdentity{
		Library: libraryAID, GUID: "{SHARED-IID-A}", Name: "IShared", Kind: typelib.KindDispatch,
	}).Key()
	if _, err := ctx.QueryExternalInterfaceByIdentity(runtime.ObjectValue(&nameOnlySameNamedInterfaceHost{}), identityA); err == nil {
		t.Fatal("identity query accepted a name-only host for an ambiguous interface name")
	}
}

func TestValidateExternalObjectBaseIdentityGraphDetectsCyclesAcrossSameNamedInterfaces(t *testing.T) {
	libraryA := typelib.Identity{GUID: "{CYCLE-LIB-A}", Version: "1.0", LCID: "0"}
	libraryB := typelib.Identity{GUID: "{CYCLE-LIB-B}", Version: "1.0", LCID: "0"}
	identityA := (typelib.TypeIdentity{Library: libraryA, GUID: "{CYCLE-IID-A}", Name: "IShared", Kind: typelib.KindDispatch}).Key()
	identityB := (typelib.TypeIdentity{Library: libraryB, GUID: "{CYCLE-IID-B}", Name: "IShared", Kind: typelib.KindDispatch}).Key()
	err := validateExternalObjectBaseIdentityGraph(nil, []pendingExternalObjectType{
		{identityKey: identityA, baseIdentity: identityB},
		{identityKey: identityB, baseIdentity: identityA},
	})
	if err == nil {
		t.Fatal("identity graph accepted a cross-library inheritance cycle")
	}
}

func TestCoClassExposesDefaultAdditionalAndSourceInterfaceIdentities(t *testing.T) {
	libraryIdentity := typelib.Identity{GUID: "{COCLASS-MULTI-LIB}", Version: "1.0", LCID: "0"}
	library := &typelib.Library{
		Identity: libraryIdentity,
		Name:     "CoClassMultiInterface",
		Types: []typelib.Type{
			{Name: "IPrimary", GUID: "{COCLASS-IID-PRIMARY}", Kind: typelib.KindDispatch},
			{Name: "ISecondary", GUID: "{COCLASS-IID-SECONDARY}", Kind: typelib.KindInterface},
			{Name: "IEvents", GUID: "{COCLASS-IID-EVENTS}", Kind: typelib.KindDispatch, SourceInterface: true},
			{
				Name: "Widget", GUID: "{COCLASS-CLSID-WIDGET}", Kind: typelib.KindCoClass,
				ImplementedInterfaces: []typelib.ImplementedInterface{
					{Reference: typelib.TypeReference{Name: "IPrimary"}, Default: true},
					{Reference: typelib.TypeReference{Name: "ISecondary"}},
					{Reference: typelib.TypeReference{Name: "IEvents"}, Source: true},
				},
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register multi-interface CoClass: %v", err)
	}

	coClassIdentity := (typelib.TypeIdentity{
		Library: libraryIdentity, GUID: "{COCLASS-CLSID-WIDGET}", Name: "Widget", Kind: typelib.KindCoClass,
	}).Key()
	primaryIdentity := (typelib.TypeIdentity{
		Library: libraryIdentity, GUID: "{COCLASS-IID-PRIMARY}", Name: "IPrimary", Kind: typelib.KindDispatch,
	}).Key()
	secondaryIdentity := (typelib.TypeIdentity{
		Library: libraryIdentity, GUID: "{COCLASS-IID-SECONDARY}", Name: "ISecondary", Kind: typelib.KindInterface,
	}).Key()
	eventsIdentity := (typelib.TypeIdentity{
		Library: libraryIdentity, GUID: "{COCLASS-IID-EVENTS}", Name: "IEvents", Kind: typelib.KindDispatch,
	}).Key()

	if got := ctx.ExternalDefaultInterfaceIdentity(coClassIdentity); got != primaryIdentity {
		t.Fatalf("default interface identity = %q, want %q", got, primaryIdentity)
	}
	gotImplemented := ctx.ExternalImplementedInterfaceIdentities(coClassIdentity)
	if len(gotImplemented) != 2 || gotImplemented[0] != primaryIdentity || gotImplemented[1] != secondaryIdentity {
		t.Fatalf("implemented interface identities = %#v, want default then additional interfaces", gotImplemented)
	}
	gotSources := ctx.ExternalSourceInterfaceIdentities(coClassIdentity)
	if len(gotSources) != 1 || gotSources[0] != eventsIdentity {
		t.Fatalf("source interface identities = %#v, want [%q]", gotSources, eventsIdentity)
	}

	// Returned slices must be detached from registry storage.
	gotImplemented[0] = "corrupted"
	gotSources[0] = "corrupted"
	if ctx.ExternalDefaultInterfaceIdentity(coClassIdentity) != primaryIdentity {
		t.Fatal("mutating returned interface identities changed the registered default interface")
	}
	if got := ctx.ExternalSourceInterfaceIdentities(coClassIdentity); len(got) != 1 || got[0] != eventsIdentity {
		t.Fatalf("mutating returned source identities changed registry storage: %#v", got)
	}
}

func TestRegisterExternalTypeLibraryRejectsDuplicateCanonicalTypeIdentity(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DUPLICATE-TYPE-ID-LIB}", Version: "1.0", LCID: "0"},
		Name:     "DuplicateTypeIdentity",
		Types: []typelib.Type{
			{Name: "IFirst", GUID: "{DUPLICATE-IID}", Kind: typelib.KindDispatch},
			{Name: "ISecond", GUID: "{DUPLICATE-IID}", Kind: typelib.KindInterface},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err == nil {
		t.Fatal("registration accepted two declarations with the same canonical TypeIdentity")
	}
	if _, exists := ctx.ExternalTypeDefinition("IFirst"); exists {
		t.Fatal("failed registration partially mutated the external type registry")
	}
	if _, exists := ctx.ExternalTypeDefinition("ISecond"); exists {
		t.Fatal("failed registration partially mutated the external type registry")
	}
}
