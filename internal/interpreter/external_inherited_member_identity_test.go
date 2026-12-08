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


func TestRegisteredExternalMemberResolvesCoClassDefaultBeforeAdditionalInterfaces(t *testing.T) {
	defaultLibrary := typelib.Identity{GUID: "{COCLASS-DEFAULT-LIB}", Version: "1.0", LCID: "0"}
	additionalLibrary := typelib.Identity{GUID: "{COCLASS-ADDITIONAL-LIB}", Version: "1.0", LCID: "0"}
	classLibrary := typelib.Identity{GUID: "{COCLASS-CLASS-LIB}", Version: "1.0", LCID: "0"}
	classIdentity := (typelib.TypeIdentity{
		Library: classLibrary, GUID: "{COCLASS-CLASS-IID}", Name: "Widget", Kind: typelib.KindCoClass,
	}).Key()
	defaultIdentity := (typelib.TypeIdentity{
		Library: defaultLibrary, GUID: "{COCLASS-DEFAULT-IID}", Name: "IWidget", Kind: typelib.KindInterface,
	}).Key()
	additionalIdentity := (typelib.TypeIdentity{
		Library: additionalLibrary, GUID: "{COCLASS-ADDITIONAL-IID}", Name: "IWidgetAdmin", Kind: typelib.KindInterface,
	}).Key()

	defaultMember := &semantic.BoundExternalMember{
		TypeName: "IWidget",
		TypeIdentity: typelib.TypeIdentity{Library: defaultLibrary, GUID: "{COCLASS-DEFAULT-IID}", Name: "IWidget", Kind: typelib.KindInterface},
		Member: typelib.Member{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
	}
	additionalMember := &semantic.BoundExternalMember{
		TypeName: "IWidgetAdmin",
		TypeIdentity: typelib.TypeIdentity{Library: additionalLibrary, GUID: "{COCLASS-ADDITIONAL-IID}", Name: "IWidgetAdmin", Kind: typelib.KindInterface},
		Member: typelib.Member{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.externalMembersByIdentity = map[string]map[string]map[string]*semantic.BoundExternalMember{
		defaultIdentity: { "refresh": {string(typelib.InvokeMethod): defaultMember} },
		additionalIdentity: { "refresh": {string(typelib.InvokeMethod): additionalMember} },
	}
	// Registration preserves CoClass implemented-interface declaration order:
	// the default interface is traversed before additional interfaces.
	ctx.externalObjectInterfacesByIdentity = map[string][]string{
		classIdentity: {defaultIdentity, additionalIdentity},
	}
	object := externalInheritedMemberTestObject{typeName: "Widget", identity: classIdentity}
	got := ctx.registeredExternalMember(object, "Refresh", typelib.InvokeMethod)
	if got != defaultMember {
		t.Fatalf("CoClass member = %#v, want default-interface binding %#v", got, defaultMember)
	}
}

func TestRegisteredExternalPropertyAccessorTripletUsesCanonicalInterfaceIdentity(t *testing.T) {
	library := typelib.Identity{GUID: "{COCLASS-PROPERTY-LIB}", Version: "1.0", LCID: "0"}
	identity := (typelib.TypeIdentity{
		Library: library, GUID: "{COCLASS-PROPERTY-IID}", Name: "IWidget", Kind: typelib.KindInterface,
	}).Key()
	typeIdentity := typelib.TypeIdentity{Library: library, GUID: "{COCLASS-PROPERTY-IID}", Name: "IWidget", Kind: typelib.KindInterface}
	makeBound := func(kind typelib.InvokeKind) *semantic.BoundExternalMember {
		return &semantic.BoundExternalMember{
			TypeName: "IWidget", TypeIdentity: typeIdentity,
			Member: typelib.Member{Name: "Caption", Kind: typelib.MemberProperty, InvokeKind: kind},
		}
	}
	getter := makeBound(typelib.InvokePropertyGet)
	putter := makeBound(typelib.InvokePropertyPut)
	putRef := makeBound(typelib.InvokePropertyPutRef)
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.externalMembersByIdentity = map[string]map[string]map[string]*semantic.BoundExternalMember{
		identity: {"caption": {
			string(typelib.InvokePropertyGet): getter,
			string(typelib.InvokePropertyPut): putter,
			string(typelib.InvokePropertyPutRef): putRef,
		}},
	}
	object := externalInheritedMemberTestObject{typeName: "IWidget", identity: identity}
	for _, test := range []struct {
		kind typelib.InvokeKind
		want *semantic.BoundExternalMember
	}{
		{typelib.InvokePropertyGet, getter},
		{typelib.InvokePropertyPut, putter},
		{typelib.InvokePropertyPutRef, putRef},
	} {
		if got := ctx.registeredExternalMember(object, "Caption", test.kind); got != test.want {
			t.Errorf("accessor %s resolved %#v, want %#v", test.kind, got, test.want)
		}
	}
}
