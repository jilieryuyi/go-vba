package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func externalAliasTestTypeKey(library typelib.Identity, definition typelib.Type) string {
	return (typelib.TypeIdentity{
		Library: library, GUID: definition.GUID, Name: definition.Name, Kind: definition.Kind,
	}).Key()
}

func TestExternalPropertyInterfaceIdentityResolvesMultiLibraryAliasChain(t *testing.T) {
	first := typelib.Identity{GUID: "{ALIAS-CHAIN-FIRST}", Version: "1.0", LCID: "0"}
	second := typelib.Identity{GUID: "{ALIAS-CHAIN-SECOND}", Version: "1.0", LCID: "0"}
	third := typelib.Identity{GUID: "{ALIAS-CHAIN-THIRD}", Version: "1.0", LCID: "0"}
	firstAlias := typelib.Type{Name: "IFirstAlias", Kind: typelib.KindAlias, BaseType: "ISecondAlias", BaseTypeLibrary: &second}
	secondAlias := typelib.Type{Name: "ISecondAlias", Kind: typelib.KindAlias, BaseType: "IActualInterface", BaseTypeLibrary: &third}
	actual := typelib.Type{Name: "IActualInterface", GUID: "{ALIAS-CHAIN-ACTUAL-IID}", Kind: typelib.KindInterface}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.externalTypeReferencesByIdentity = map[string]typelib.Type{
		externalAliasTestTypeKey(first, firstAlias): firstAlias,
		externalAliasTestTypeKey(second, secondAlias): secondAlias,
		externalAliasTestTypeKey(third, actual): actual,
	}
	bound := &semantic.BoundExternalMember{TypeIdentity: typelib.TypeIdentity{Library: first}}
	got, found, err := ctx.externalPropertyInterfaceIdentity(bound, typelib.Parameter{Name: "value", Type: "IFirstAlias"})
	if err != nil {
		t.Fatalf("resolve multi-library alias chain: %v", err)
	}
	want := externalAliasTestTypeKey(third, actual)
	if !found || got != want {
		t.Fatalf("resolved interface = (%q, %v), want (%q, true)", got, found, want)
	}
}

func TestExternalPropertyInterfaceIdentityRejectsCrossLibraryAliasCycle(t *testing.T) {
	first := typelib.Identity{GUID: "{ALIAS-CYCLE-FIRST}", Version: "1.0", LCID: "0"}
	second := typelib.Identity{GUID: "{ALIAS-CYCLE-SECOND}", Version: "1.0", LCID: "0"}
	firstAlias := typelib.Type{Name: "IFirstCycleAlias", Kind: typelib.KindAlias, BaseType: "ISecondCycleAlias", BaseTypeLibrary: &second}
	secondAlias := typelib.Type{Name: "ISecondCycleAlias", Kind: typelib.KindAlias, BaseType: "IFirstCycleAlias", BaseTypeLibrary: &first}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.externalTypeReferencesByIdentity = map[string]typelib.Type{
		externalAliasTestTypeKey(first, firstAlias): firstAlias,
		externalAliasTestTypeKey(second, secondAlias): secondAlias,
	}
	bound := &semantic.BoundExternalMember{TypeIdentity: typelib.TypeIdentity{Library: first}}
	_, found, err := ctx.externalPropertyInterfaceIdentity(bound, typelib.Parameter{Name: "value", Type: "IFirstCycleAlias"})
	if err == nil || !strings.Contains(err.Error(), "cyclic setter type alias") {
		t.Fatalf("cycle resolution error = %v, found = %v; want cyclic alias error", err, found)
	}
}

func TestExternalPropertyInterfaceIdentityRejectsAmbiguousAliasTarget(t *testing.T) {
	library := typelib.Identity{GUID: "{ALIAS-AMBIGUOUS-LIB}", Version: "1.0", LCID: "0"}
	alias := typelib.Type{Name: "IRequestedAlias", Kind: typelib.KindAlias, BaseType: "ISharedName"}
	first := typelib.Type{Name: "ISharedName", GUID: "{ALIAS-AMBIGUOUS-IID-1}", Kind: typelib.KindInterface}
	second := typelib.Type{Name: "ISharedName", GUID: "{ALIAS-AMBIGUOUS-IID-2}", Kind: typelib.KindDispatch}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.externalTypeReferencesByIdentity = map[string]typelib.Type{
		externalAliasTestTypeKey(library, alias): alias,
		externalAliasTestTypeKey(library, first): first,
		externalAliasTestTypeKey(library, second): second,
	}
	bound := &semantic.BoundExternalMember{TypeIdentity: typelib.TypeIdentity{Library: library}}
	_, found, err := ctx.externalPropertyInterfaceIdentity(bound, typelib.Parameter{Name: "value", Type: "IRequestedAlias"})
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("ambiguous alias resolution error = %v, found = %v; want ambiguity error", err, found)
	}
}
