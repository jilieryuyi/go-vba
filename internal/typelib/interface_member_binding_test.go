package typelib

import (
	"testing"
)

func TestResolveInterfaceMemberCandidatesUsesNameDISPIDAndInvokeKind(t *testing.T) {
	base := TypeIdentity{Library: Identity{GUID: "{BINDING-LIB}", Version: "1", LCID: "0"}, Name: "IBase", Kind: KindInterface}
	child := TypeIdentity{Library: base.Library, Name: "IChild", Kind: KindInterface}
	members := []InterfaceMember{
		{DeclaringType: child, Member: Member{Name: "Refresh", Kind: MemberMethod, InvokeKind: InvokeMethod, DISPID: 20, HasDISPID: true}},
		{DeclaringType: base, Member: Member{Name: "Refresh", Kind: MemberMethod, InvokeKind: InvokeMethod, DISPID: 10, HasDISPID: true}},
		{DeclaringType: base, Member: Member{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DISPID: 30, HasDISPID: true}},
		{DeclaringType: base, Member: Member{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut, DISPID: 30, HasDISPID: true}},
	}
	if _, err := ResolveInterfaceMember(members, InterfaceMemberQuery{Name: "refresh", InvokeKind: InvokeMethod}); err == nil {
		t.Fatal("expected ambiguous same-name declarations")
	}
	id := int32(10)
	got, err := ResolveInterfaceMember(members, InterfaceMemberQuery{Name: "REFRESH", DISPID: &id, InvokeKind: InvokeMethod})
	if err != nil {
		t.Fatalf("resolve by name, DISPID and invocation kind: %v", err)
	}
	if got.DeclaringType.Name != "IBase" || got.Member.DISPID != 10 {
		t.Fatalf("resolved declaration = %#v", got)
	}
	put, err := ResolveInterfaceMember(members, InterfaceMemberQuery{Name: "value", DISPID: func() *int32 { v := int32(30); return &v }(), InvokeKind: InvokePropertyPut})
	if err != nil || put.Member.InvokeKind != InvokePropertyPut {
		t.Fatalf("resolve property put accessor: %#v, %v", put, err)
	}
}

func TestValidateInterfaceMemberFamiliesChecksPropertyAccessors(t *testing.T) {
	identity := TypeIdentity{Library: Identity{GUID: "{PROPERTY-FAMILY}", Version: "1", LCID: "0"}, Name: "IProperties", Kind: KindInterface}
	valid := []InterfaceMember{
		{DeclaringType: identity, Member: Member{Name: "Caption", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DISPID: 5, HasDISPID: true}},
		{DeclaringType: identity, Member: Member{Name: "Caption", Kind: MemberProperty, InvokeKind: InvokePropertyPut, DISPID: 5, HasDISPID: true}},
		{DeclaringType: identity, Member: Member{Name: "Caption", Kind: MemberProperty, InvokeKind: InvokePropertyPutRef, DISPID: 5, HasDISPID: true}},
	}
	if err := ValidateInterfaceMemberFamilies(valid); err != nil {
		t.Fatalf("valid accessor family rejected: %v", err)
	}
	invalid := append([]InterfaceMember(nil), valid...)
	invalid[2].Member.DISPID = 6
	if err := ValidateInterfaceMemberFamilies(invalid); err == nil {
		t.Fatal("expected conflicting accessor DISPIDs to be rejected")
	}
	duplicate := append([]InterfaceMember(nil), valid[:2]...)
	duplicate = append(duplicate, valid[0])
	if err := ValidateInterfaceMemberFamilies(duplicate); err == nil {
		t.Fatal("expected duplicate accessor kind to be rejected")
	}
	mixed := append([]InterfaceMember(nil), valid[:1]...)
	mixed = append(mixed, InterfaceMember{DeclaringType: identity, Member: Member{Name: "caption", Kind: MemberMethod, InvokeKind: InvokeMethod}})
	if err := ValidateInterfaceMemberFamilies(mixed); err == nil {
		t.Fatal("expected mixed property/method family to be rejected")
	}
}

func TestResolveInterfaceMemberRejectsEmptyAndMissingQueries(t *testing.T) {
	if _, err := ResolveInterfaceMember(nil, InterfaceMemberQuery{}); err == nil {
		t.Fatal("expected empty query error")
	}
	if _, err := ResolveInterfaceMember(nil, InterfaceMemberQuery{Name: "Missing"}); err == nil {
		t.Fatal("expected missing member error")
	}
	if _, err := ResolveInterfaceMemberCandidates(nil, InterfaceMemberQuery{Name: "Name", InvokeKind: "unknown"}); err == nil {
		t.Fatal("expected invalid invocation kind error")
	}
}
