package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestResolveRegisteredTypeReferenceLocalAndQualified(t *testing.T) {
	localIdentity := typelib.Identity{GUID: "{RESOLVER-LOCAL}", Version: "1.0", LCID: "0"}
	externalIdentity := typelib.Identity{GUID: "{RESOLVER-EXTERNAL}", Version: "2.0", LCID: "0"}
	local := &typelib.Library{
		Identity: localIdentity,
		References: []typelib.Identity{externalIdentity},
		Types: []typelib.Type{{Name: "ILocal", GUID: "{RESOLVER-IID-LOCAL}", Kind: typelib.KindDispatch}},
	}
	externalType := typelib.Type{Name: "IExternal", GUID: "{RESOLVER-IID-EXTERNAL}", Kind: typelib.KindInterface}
	externalKey := externalType.Identity(externalIdentity).Key()
	registry := map[string]typelib.Type{externalKey: externalType}

	gotLocal, localKey, err := resolveRegisteredTypeReference(local, typelib.TypeReference{Name: "ILocal"}, registry)
	if err != nil {
		t.Fatalf("resolve local reference: %v", err)
	}
	if localKey != local.Types[0].Identity(localIdentity).Key() || gotLocal.Name != "ILocal" {
		t.Fatalf("local resolution = (%q, %q), want local declaration", gotLocal.Name, localKey)
	}

	gotExternal, gotExternalKey, err := resolveRegisteredTypeReference(local, typelib.TypeReference{Name: "IExternal", Library: &externalIdentity}, registry)
	if err != nil {
		t.Fatalf("resolve qualified external reference: %v", err)
	}
	if gotExternal.Name != "IExternal" || gotExternalKey != externalKey {
		t.Fatalf("external resolution = (%q, %q), want exact registered declaration", gotExternal.Name, gotExternalKey)
	}
}

func TestResolveRegisteredTypeReferenceFailsClosed(t *testing.T) {
	localIdentity := typelib.Identity{GUID: "{RESOLVER-LOCAL-FAIL}", Version: "1.0", LCID: "0"}
	externalIdentity := typelib.Identity{GUID: "{RESOLVER-EXTERNAL-FAIL}", Version: "1.0", LCID: "0"}
	unreferencedIdentity := typelib.Identity{GUID: "{RESOLVER-UNREFERENCED}", Version: "1.0", LCID: "0"}
	local := &typelib.Library{Identity: localIdentity, References: []typelib.Identity{externalIdentity}}
	first := typelib.Type{Name: "IShared", GUID: "{RESOLVER-SHARED-A}", Kind: typelib.KindDispatch}
	second := typelib.Type{Name: "ishared", GUID: "{RESOLVER-SHARED-B}", Kind: typelib.KindInterface}
	registry := map[string]typelib.Type{
		first.Identity(externalIdentity).Key(): first,
		second.Identity(externalIdentity).Key(): second,
	}

	cases := []struct {
		name string
		ref typelib.TypeReference
		want string
	}{
		{name: "unreferenced library", ref: typelib.TypeReference{Name: "IShared", Library: &unreferencedIdentity}, want: "not referenced"},
		{name: "missing type", ref: typelib.TypeReference{Name: "IMissing", Library: &externalIdentity}, want: "not registered"},
		{name: "ambiguous name", ref: typelib.TypeReference{Name: "IShared", Library: &externalIdentity}, want: "ambiguous"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := resolveRegisteredTypeReference(local, test.ref, registry)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("resolution error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestResolveRegisteredTypeReferenceRejectsInconsistentRegistryIdentity(t *testing.T) {
	localIdentity := typelib.Identity{GUID: "{RESOLVER-LOCAL-STALE}", Version: "1.0", LCID: "0"}
	externalIdentity := typelib.Identity{GUID: "{RESOLVER-EXTERNAL-STALE}", Version: "1.0", LCID: "0"}
	local := &typelib.Library{Identity: localIdentity, References: []typelib.Identity{externalIdentity}}
	candidate := typelib.Type{Name: "IWidget", GUID: "{ACTUAL-IID}", Kind: typelib.KindDispatch}
	registry := map[string]typelib.Type{
		(externalIdentity.Key() + "|stale-identity"): candidate,
	}
	_, _, err := resolveRegisteredTypeReference(local, typelib.TypeReference{Name: "IWidget", Library: &externalIdentity}, registry)
	if err == nil || !strings.Contains(err.Error(), "inconsistent canonical identity") {
		t.Fatalf("inconsistent registry error = %v", err)
	}
}
