package typelib

import (
	"context"
	"strings"
	"testing"
)

// Interface inheritance, inherited member enumeration, and member binding tests.
func TestResolveInterfaceInheritanceWithProviderAcrossLibraries(t *testing.T) {
	baseID := Identity{GUID: "{BASE-LIB}", Version: "1.0", LCID: "0"}
	base := &Library{Identity: baseID, Name: "Base", Types: []Type{{Name: "IShared", Kind: KindInterface, GUID: "{SHARED-IID}"}, {Name: "IBase", Kind: KindInterface, GUID: "{BASE-IID}"}}}
	root := &Library{Identity: Identity{GUID: "{DERIVED-LIB}", Version: "1.0", LCID: "0"}, Name: "Derived", References: []Identity{baseID}, Types: []Type{{Name: "IDerived", Kind: KindInterface, GUID: "{DERIVED-IID}", ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "IBase", Library: &baseID}}, {Reference: TypeReference{Name: "IShared", Library: &baseID}}}}}}
	registry := NewRegistry()
	if err := registry.Register(base); err != nil { t.Fatal(err) }
	if err := registry.Register(root); err != nil { t.Fatal(err) }
	chain, err := root.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IDerived"})
	if err != nil { t.Fatalf("resolve inheritance: %v", err) }
	if len(chain) != 3 || chain[0].Name != "IDerived" || chain[1].Name != "IBase" || chain[2].Name != "IShared" { t.Fatalf("unexpected root-first chain: %#v", chain) }
	if chain[1].Library.Key() != baseID.Key() || chain[2].Library.Key() != baseID.Key() { t.Fatalf("external interfaces lost library identity: %#v", chain) }
}

func TestResolveInterfaceInheritanceWithProviderDisambiguatesSameNames(t *testing.T) {
	firstID := Identity{GUID: "{SAME-A}", Version: "1.0", LCID: "0"}
	secondID := Identity{GUID: "{SAME-B}", Version: "1.0", LCID: "0"}
	first := &Library{Identity: firstID, Name: "First", Types: []Type{{Name: "ICommon", Kind: KindInterface, GUID: "{IID-A}"}}}
	second := &Library{Identity: secondID, Name: "Second", Types: []Type{{Name: "ICommon", Kind: KindInterface, GUID: "{IID-B}"}}}
	root := &Library{Identity: Identity{GUID: "{SAME-ROOT}", Version: "1.0", LCID: "0"}, Name: "Root", References: []Identity{firstID, secondID}, Types: []Type{{Name: "IRoot", Kind: KindInterface, ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "ICommon", Library: &firstID}}, {Reference: TypeReference{Name: "ICommon", Library: &secondID}}}}}}
	registry := NewRegistry()
	for _, library := range []*Library{first, second, root} { if err := registry.Register(library); err != nil { t.Fatal(err) } }
	chain, err := root.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IRoot"})
	if err != nil { t.Fatalf("resolve same-named interfaces: %v", err) }
	if len(chain) != 3 || chain[1].Library.Key() != firstID.Key() || chain[2].Library.Key() != secondID.Key() { t.Fatalf("same-named interfaces were conflated: %#v", chain) }
}

func TestResolveInterfaceInheritanceWithProviderDetectsCycle(t *testing.T) {
	identity := Identity{GUID: "{INTERFACE-CYCLE}", Version: "1.0", LCID: "0"}
	library := &Library{Identity: identity, Name: "Cycle", Types: []Type{{Name: "IA", Kind: KindInterface, ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "IB"}}}}, {Name: "IB", Kind: KindInterface, ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "IA"}}}}}}
	registry := NewRegistry()
	if err := registry.Register(library); err != nil { t.Fatal(err) }
	_, err := library.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IA"})
	if err == nil || !strings.Contains(err.Error(), "interface inheritance cycle") { t.Fatalf("cycle error = %v, want interface inheritance cycle", err) }
}

func TestResolveInterfaceInheritanceWithProviderRejectsNonInterfaceBase(t *testing.T) {
	library := &Library{Identity: Identity{GUID: "{NON-INTERFACE-BASE}", Version: "1.0", LCID: "0"}, Name: "NonInterface", Types: []Type{{Name: "IChild", Kind: KindInterface, ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "RecordBase"}}}}, {Name: "RecordBase", Kind: KindRecord}}}
	registry := NewRegistry()
	if err := registry.Register(library); err != nil { t.Fatal(err) }
	_, err := library.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IChild"})
	if err == nil || !strings.Contains(err.Error(), "not an interface or dispatch") { t.Fatalf("non-interface base error = %v", err) }
}

func TestResolveInterfaceInheritanceWithProviderFollowsLocalAndExternalAliases(t *testing.T) {
	externalID := Identity{GUID: "{ALIAS-BASE-LIB}", Version: "1.0", LCID: "0"}
	external := &Library{Identity: externalID, Name: "AliasBase", Types: []Type{{Name: "IBase", Kind: KindInterface, GUID: "{ALIAS-BASE-IID}"}}}
	root := &Library{Identity: Identity{GUID: "{ALIAS-ROOT-LIB}", Version: "1.0", LCID: "0"}, Name: "AliasRoot", References: []Identity{externalID}, Types: []Type{{Name: "IExternalAlias", Kind: KindAlias, BaseType: "IBase", BaseTypeLibrary: &externalID}, {Name: "IDerived", Kind: KindInterface, GUID: "{ALIAS-DERIVED-IID}", ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "IExternalAlias"}}}}, {Name: "IChildAlias", Kind: KindAlias, BaseType: "IDerived"}}}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil { t.Fatal(err) }
	if err := registry.Register(root); err != nil { t.Fatal(err) }
	chain, err := root.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IChildAlias"})
	if err != nil { t.Fatalf("resolve alias inheritance: %v", err) }
	if len(chain) != 2 || chain[0].Name != "IDerived" || chain[1].Name != "IBase" { t.Fatalf("unexpected alias-resolved chain: %#v", chain) }
	if chain[1].Library.Key() != externalID.Key() { t.Fatalf("external alias target identity = %#v, want library %q", chain[1], externalID.Key()) }
}

func TestResolveInterfaceInheritanceWithProviderRejectsAliasCycle(t *testing.T) {
	identity := Identity{GUID: "{ALIAS-INTERFACE-CYCLE}", Version: "1.0", LCID: "0"}
	library := &Library{Identity: identity, Name: "AliasCycle", Types: []Type{{Name: "IAliasA", Kind: KindAlias, BaseType: "IAliasB"}, {Name: "IAliasB", Kind: KindAlias, BaseType: "IAliasA"}}}
	registry := NewRegistry()
	if err := registry.Register(library); err != nil { t.Fatal(err) }
	_, err := library.ResolveInterfaceInheritanceWithProvider(context.Background(), registry, TypeReference{Name: "IAliasA"})
	if err == nil { t.Fatal("expected alias cycle error") }
}

func TestResolveInterfaceMembersWithProviderPreservesDeclaringIdentity(t *testing.T) {
	identity := Identity{GUID: "{MEMBER-INHERITANCE}", Version: "1.0", LCID: "0"}
	library := &Library{Identity: identity, Name: "MemberInheritance", Types: []Type{
		{Name: "IBase", Kind: KindInterface, GUID: "{BASE-MEMBER-IID}", Members: []Member{{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DISPID: 10, HasDISPID: true, ReturnType: "Long"}, {Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut, DISPID: 10, HasDISPID: true, Parameters: []Parameter{{Name: "rhs", Type: "Long", Direction: DirectionIn}}}, {Name: "Refresh", Kind: MemberMethod, InvokeKind: InvokeMethod, DISPID: 11, HasDISPID: true}}},
		{Name: "IChild", Kind: KindInterface, GUID: "{CHILD-MEMBER-IID}", ImplementedInterfaces: []ImplementedInterface{{Reference: TypeReference{Name: "IBase"}}}, Members: []Member{{Name: "Refresh", Kind: MemberMethod, InvokeKind: InvokeMethod, DISPID: 21, HasDISPID: true}, {Name: "Reset", Kind: MemberMethod, InvokeKind: InvokeMethod, DISPID: 22, HasDISPID: true}}},
	}}
	registry := NewRegistry()
	if err := registry.Register(library); err != nil { t.Fatal(err) }
	got, err := library.ResolveInterfaceMembersWithProvider(context.Background(), registry, TypeReference{Name: "IChild"})
	if err != nil { t.Fatalf("resolve interface members: %v", err) }
	if len(got) != 5 { t.Fatalf("member count = %d, want 5: %#v", len(got), got) }
	if got[0].DeclaringType.Name != "IChild" || got[2].DeclaringType.Name != "IBase" { t.Fatalf("member order or declaring identities are wrong: %#v", got) }
	refresh := FindInterfaceMembers(got, "refresh", InvokeMethod)
	if len(refresh) != 2 || refresh[0].Member.DISPID != 21 || refresh[1].Member.DISPID != 11 { t.Fatalf("same-named declarations were collapsed or reordered: %#v", refresh) }
	accessors := FindInterfaceMembers(got, "VALUE", "")
	if len(accessors) != 2 || accessors[0].Member.InvokeKind != InvokePropertyGet || accessors[1].Member.InvokeKind != InvokePropertyPut { t.Fatalf("property accessor family was not preserved: %#v", accessors) }
	baseType, _ := library.FindType("IBase")
	if refresh[1].DeclaringType.Key() != baseType.Identity(identity).Key() { t.Fatalf("base declaration identity = %#v, want %#v", refresh[1].DeclaringType, baseType.Identity(identity)) }
}

func TestFindInterfaceMembersFiltersByInvokeKind(t *testing.T) {
	members := []InterfaceMember{{Member: Member{Name: "Item", InvokeKind: InvokePropertyGet}}, {Member: Member{Name: "Item", InvokeKind: InvokePropertyPut}}, {Member: Member{Name: "Other", InvokeKind: InvokeMethod}}}
	got := FindInterfaceMembers(members, "item", InvokePropertyPut)
	if len(got) != 1 || got[0].Member.InvokeKind != InvokePropertyPut { t.Fatalf("filtered matches = %#v", got) }
}

func TestResolveInterfaceMemberCandidatesUsesNameDISPIDAndInvokeKind(t *testing.T) {
	base := TypeIdentity{Library: Identity{GUID: "{BINDING-LIB}", Version: "1", LCID: "0"}, Name: "IBase", Kind: KindInterface}
	child := TypeIdentity{Library: base.Library, Name: "IChild", Kind: KindInterface}
	members := []InterfaceMember{{DeclaringType: child, Member: Member{Name: "Refresh", Kind: MemberMethod, InvokeKind: InvokeMethod, DISPID: 20, HasDISPID: true}}, {DeclaringType: base, Member: Member{Name: "Refresh", Kind: MemberMethod, InvokeKind: InvokeMethod, DISPID: 10, HasDISPID: true}}, {DeclaringType: base, Member: Member{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DISPID: 30, HasDISPID: true}}, {DeclaringType: base, Member: Member{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut, DISPID: 30, HasDISPID: true}}}
	if _, err := ResolveInterfaceMember(members, InterfaceMemberQuery{Name: "refresh", InvokeKind: InvokeMethod}); err == nil { t.Fatal("expected ambiguous same-name declarations") }
	id := int32(10)
	got, err := ResolveInterfaceMember(members, InterfaceMemberQuery{Name: "REFRESH", DISPID: &id, InvokeKind: InvokeMethod})
	if err != nil { t.Fatalf("resolve by name, DISPID and invocation kind: %v", err) }
	if got.DeclaringType.Name != "IBase" || got.Member.DISPID != 10 { t.Fatalf("resolved declaration = %#v", got) }
	put, err := ResolveInterfaceMember(members, InterfaceMemberQuery{Name: "value", DISPID: func() *int32 { v := int32(30); return &v }(), InvokeKind: InvokePropertyPut})
	if err != nil || put.Member.InvokeKind != InvokePropertyPut { t.Fatalf("resolve property put accessor: %#v, %v", put, err) }
}

func TestValidateInterfaceMemberFamiliesChecksPropertyAccessors(t *testing.T) {
	identity := TypeIdentity{Library: Identity{GUID: "{PROPERTY-FAMILY}", Version: "1", LCID: "0"}, Name: "IProperties", Kind: KindInterface}
	valid := []InterfaceMember{{DeclaringType: identity, Member: Member{Name: "Caption", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DISPID: 5, HasDISPID: true}}, {DeclaringType: identity, Member: Member{Name: "Caption", Kind: MemberProperty, InvokeKind: InvokePropertyPut, DISPID: 5, HasDISPID: true}}, {DeclaringType: identity, Member: Member{Name: "Caption", Kind: MemberProperty, InvokeKind: InvokePropertyPutRef, DISPID: 5, HasDISPID: true}}}
	if err := ValidateInterfaceMemberFamilies(valid); err != nil { t.Fatalf("valid accessor family rejected: %v", err) }
	invalid := append([]InterfaceMember(nil), valid...); invalid[2].Member.DISPID = 6
	if err := ValidateInterfaceMemberFamilies(invalid); err == nil { t.Fatal("expected conflicting accessor DISPIDs to be rejected") }
	duplicate := append([]InterfaceMember(nil), valid[:2]...); duplicate = append(duplicate, valid[0])
	if err := ValidateInterfaceMemberFamilies(duplicate); err == nil { t.Fatal("expected duplicate accessor kind to be rejected") }
	mixed := append([]InterfaceMember(nil), valid[:1]...); mixed = append(mixed, InterfaceMember{DeclaringType: identity, Member: Member{Name: "caption", Kind: MemberMethod, InvokeKind: InvokeMethod}})
	if err := ValidateInterfaceMemberFamilies(mixed); err == nil { t.Fatal("expected mixed property/method family to be rejected") }
}

func TestResolveInterfaceMemberRejectsEmptyAndMissingQueries(t *testing.T) {
	if _, err := ResolveInterfaceMember(nil, InterfaceMemberQuery{}); err == nil { t.Fatal("expected empty query error") }
	if _, err := ResolveInterfaceMember(nil, InterfaceMemberQuery{Name: "Missing"}); err == nil { t.Fatal("expected missing member error") }
	if _, err := ResolveInterfaceMemberCandidates(nil, InterfaceMemberQuery{Name: "Name", InvokeKind: "unknown"}); err == nil { t.Fatal("expected invalid invocation kind error") }
}
