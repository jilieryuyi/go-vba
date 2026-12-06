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
					Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, ReturnType: "Long",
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
		view runtime.Variant
		want int64
	}{
		{name: "library A", view: viewA, want: 101},
		{name: "library B", view: viewB, want: 202},
	} {
		object, err := test.view.Object()
		if err != nil {
			t.Fatal(err)
		}
		bound := ctx.registeredExternalMember(object, "Run", typelib.InvokeMethod)
		if bound == nil {
			t.Fatalf("%s: no identity-qualified Run binding found", test.name)
		}
		request, err := BuildExternalDispatchRequest(bound, nil)
		if err != nil {
			t.Fatalf("%s: build dispatch request: %v", test.name, err)
		}
		result, err := host.InvokeDispatch(request)
		if err != nil {
			t.Fatalf("%s: invoke dispatch: %v", test.name, err)
		}
		if got, _ := result.Int64(); got != test.want {
			t.Fatalf("%s result = %d, want %d", test.name, got, test.want)
		}
	}
}
