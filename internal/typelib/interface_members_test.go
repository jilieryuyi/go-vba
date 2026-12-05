package typelib

import (
	"context"
	"testing"
)

func TestResolveInterfaceMembersWithProviderPreservesDeclaringIdentity(t *testing.T) {
	identity := Identity{GUID: "{MEMBER-INHERITANCE}", Version: "1.0", LCID: "0"}
	library := &Library{
		Identity: identity,
		Name: "MemberInheritance",
		Types: []Type{
			{
				Name: "IBase",
				Kind: KindInterface,
				GUID: "{BASE-MEMBER-IID}",
				Members: []Member{
					{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DISPID: 10, HasDISPID: true, ReturnType: "Long"},
					{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut, DISPID: 10, HasDISPID: true, Parameters: []Parameter{{Name: "rhs", Type: "Long", Direction: DirectionIn}}},
					{Name: "Refresh", Kind: MemberMethod, InvokeKind: InvokeMethod, DISPID: 11, HasDISPID: true},
				},
			},
			{
				Name: "IChild",
				Kind: KindInterface,
				GUID: "{CHILD-MEMBER-IID}",
				ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "IBase"}}},
				Members: []Member{
					{Name: "Refresh", Kind: MemberMethod, InvokeKind: InvokeMethod, DISPID: 21, HasDISPID: true},
					{Name: "Reset", Kind: MemberMethod, InvokeKind: InvokeMethod, DISPID: 22, HasDISPID: true},
				},
			},
		},
	}
	registry := NewRegistry()
	if err := registry.Register(library); err != nil {
		t.Fatal(err)
	}
	got, err := library.ResolveInterfaceMembersWithProvider(context.Background(), registry, TypeReference{Name: "IChild"})
	if err != nil {
		t.Fatalf("resolve interface members: %v", err)
	}
	if len(got) != 5 {
		t.Fatalf("member count = %d, want 5: %#v", len(got), got)
	}
	if got[0].DeclaringType.Name != "IChild" || got[2].DeclaringType.Name != "IBase" {
		t.Fatalf("member order or declaring identities are wrong: %#v", got)
	}
	refresh := FindInterfaceMembers(got, "refresh", InvokeMethod)
	if len(refresh) != 2 {
		t.Fatalf("Refresh declarations = %d, want both child and base declarations", len(refresh))
	}
	if refresh[0].Member.DISPID != 21 || refresh[1].Member.DISPID != 11 {
		t.Fatalf("same-named declarations were collapsed or reordered: %#v", refresh)
	}
	accessors := FindInterfaceMembers(got, "VALUE", "")
	if len(accessors) != 2 || accessors[0].Member.InvokeKind != InvokePropertyGet || accessors[1].Member.InvokeKind != InvokePropertyPut {
		t.Fatalf("property accessor family was not preserved: %#v", accessors)
	}
	baseType, _ := library.FindType("IBase")
	if refresh[1].DeclaringType.Key() != baseType.Identity(identity).Key() {
		t.Fatalf("base declaration identity = %#v, want %#v", refresh[1].DeclaringType, baseType.Identity(identity))
	}
}

func TestFindInterfaceMembersFiltersByInvokeKind(t *testing.T) {
	members := []InterfaceMember{
		{Member: Member{Name: "Item", InvokeKind: InvokePropertyGet}},
		{Member: Member{Name: "Item", InvokeKind: InvokePropertyPut}},
		{Member: Member{Name: "Other", InvokeKind: InvokeMethod}},
	}
	got := FindInterfaceMembers(members, "item", InvokePropertyPut)
	if len(got) != 1 || got[0].Member.InvokeKind != InvokePropertyPut {
		t.Fatalf("filtered matches = %#v", got)
	}
}
