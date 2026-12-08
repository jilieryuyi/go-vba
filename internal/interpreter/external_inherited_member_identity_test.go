package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

type externalInheritedMemberTestObject struct {
	typeName string
	identity string
}

func (o externalInheritedMemberTestObject) VBATypeName() string { return o.typeName }
func (o externalInheritedMemberTestObject) VBATypeIdentity() string { return o.identity }

func TestRegisteredExternalMemberResolvesQualifiedBaseMemberByIdentity(t *testing.T) {
	baseLibrary := typelib.Identity{GUID: "{INHERITED-MEMBER-BASE}", Version: "1.0", LCID: "0"}
	derivedLibrary := typelib.Identity{GUID: "{INHERITED-MEMBER-DERIVED}", Version: "1.0", LCID: "0"}
	unrelatedLibrary := typelib.Identity{GUID: "{INHERITED-MEMBER-UNRELATED}", Version: "1.0", LCID: "0"}
	baseIdentity := (typelib.TypeIdentity{
		Library: baseLibrary, GUID: "{INHERITED-BASE-IID}", Name: "IBase", Kind: typelib.KindInterface,
	}).Key()
	derivedIdentity := (typelib.TypeIdentity{
		Library: derivedLibrary, GUID: "{INHERITED-DERIVED-IID}", Name: "IDerived", Kind: typelib.KindInterface,
	}).Key()
	unrelatedIdentity := (typelib.TypeIdentity{
		Library: unrelatedLibrary, GUID: "{INHERITED-UNRELATED-IID}", Name: "IUnrelated", Kind: typelib.KindInterface,
	}).Key()

	baseMember := &semantic.BoundExternalMember{
		TypeName: "IBase",
		TypeIdentity: typelib.TypeIdentity{Library: baseLibrary, GUID: "{INHERITED-BASE-IID}", Name: "IBase", Kind: typelib.KindInterface},
		Member: typelib.Member{Name: "Ping", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
	}
	unrelatedMember := &semantic.BoundExternalMember{
		TypeName: "IUnrelated",
		TypeIdentity: typelib.TypeIdentity{Library: unrelatedLibrary, GUID: "{INHERITED-UNRELATED-IID}", Name: "IUnrelated", Kind: typelib.KindInterface},
		Member: typelib.Member{Name: "Ping", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.externalMembersByIdentity = map[string]map[string]map[string]*semantic.BoundExternalMember{
		baseIdentity: {"ping": {string(typelib.InvokeMethod): baseMember}},
		unrelatedIdentity: {"ping": {string(typelib.InvokeMethod): unrelatedMember}},
	}
	ctx.externalObjectBasesByIdentity = map[string]string{derivedIdentity: baseIdentity}
	object := externalInheritedMemberTestObject{typeName: "IDerived", identity: derivedIdentity}

	var runtimeObject runtime.Object = object
	got := ctx.registeredExternalMember(runtimeObject, "Ping", typelib.InvokeMethod)
	if got != baseMember {
		t.Fatalf("resolved inherited member = %#v, want canonical base binding %#v", got, baseMember)
	}
	if got.TypeIdentity.Key() == unrelatedIdentity {
		t.Fatal("member lookup selected an unrelated same-named interface")
	}
}

func TestRegisteredExternalMemberDoesNotFallBackFromUnknownCanonicalIdentity(t *testing.T) {
	library := typelib.Identity{GUID: "{UNKNOWN-IDENTITY-LIB}", Version: "1.0", LCID: "0"}
	identity := (typelib.TypeIdentity{
		Library: library, GUID: "{UNKNOWN-IDENTITY-IID}", Name: "IUnknownHostType", Kind: typelib.KindInterface,
	}).Key()
	legacyMember := &semantic.BoundExternalMember{
		TypeName: "IUnknownHostType",
		TypeIdentity: typelib.TypeIdentity{Library: library, GUID: "{OTHER-IID}", Name: "IUnknownHostType", Kind: typelib.KindInterface},
		Member: typelib.Member{Name: "Ping", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.externalMembers = map[string]map[string]map[string]*semantic.BoundExternalMember{
		"iunknownhosttype": {"ping": {string(typelib.InvokeMethod): legacyMember}},
	}
	object := externalInheritedMemberTestObject{typeName: "IUnknownHostType", identity: identity}
	if got := ctx.registeredExternalMember(object, "Ping", typelib.InvokeMethod); got != nil {
		t.Fatalf("unknown canonical identity fell back to legacy name binding: %#v", got)
	}
}
