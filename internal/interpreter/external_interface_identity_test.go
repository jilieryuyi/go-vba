package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

type externalInterfaceIdentityHost struct {
	id string
}

func (*externalInterfaceIdentityHost) VBATypeName() string { return "HostAutomationObject" }
func (*externalInterfaceIdentityHost) VBATypeIdentity() string { return "host-project|HostAutomationObject" }
func (*externalInterfaceIdentityHost) ImplementsVBAType(name string) bool {
	switch normalizeIdentifier(name) {
	case "ialpha", "ibeta":
		return true
	default:
		return false
	}
}
func (*externalInterfaceIdentityHost) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func TestQueryExternalInterfacePreservesHostIdentityAcrossViews(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	host := &externalInterfaceIdentityHost{id: "one"}
	concrete := runtime.ObjectValue(host)

	alpha, err := ctx.QueryExternalInterface(concrete, "IAlpha")
	if err != nil {
		t.Fatalf("query IAlpha: %v", err)
	}
	beta, err := ctx.QueryExternalInterface(alpha, "IBeta")
	if err != nil {
		t.Fatalf("query IBeta from IAlpha view: %v", err)
	}

	same, err := runtime.ObjectIs(alpha, beta)
	if err != nil {
		t.Fatalf("compare interface views: %v", err)
	}
	if got, _ := same.Bool(); !got {
		t.Fatal("IAlpha and IBeta views of one host object must compare equal with Is")
	}
	same, err = runtime.ObjectIs(concrete, beta)
	if err != nil {
		t.Fatalf("compare concrete host object and interface view: %v", err)
	}
	if got, _ := same.Bool(); !got {
		t.Fatal("concrete host object and interface view must compare equal with Is")
	}

	object, err := beta.Object()
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("second view %T does not expose ObjectTypeProvider", object)
	}
	if got := typed.VBATypeName(); got != "IBeta" {
		t.Fatalf("second view type = %q, want IBeta", got)
	}
	identity, ok := object.(interface{ VBATypeIdentity() string })
	if !ok {
		t.Fatalf("second view %T does not expose VBATypeIdentity", object)
	}
	if got := identity.VBATypeIdentity(); got != "host-project|HostAutomationObject" {
		t.Fatalf("host type identity = %q, want forwarded concrete identity", got)
	}
}

func TestExternalInterfaceViewUnwrapsNestedHostIdentityProviders(t *testing.T) {
	host := &externalInterfaceIdentityHost{id: "nested"}
	inner := &externalInterfaceView{instance: host, interfaceName: "IAlpha"}
	outer := &externalInterfaceView{instance: inner, interfaceName: "IBeta"}

	got, err := runtime.ObjectIs(
		runtime.ObjectValue(outer),
		runtime.ObjectValue(host),
	)
	if err != nil {
		t.Fatalf("compare nested host view: %v", err)
	}
	if equal, _ := got.Bool(); !equal {
		t.Fatal("nested external views must retain the original host object identity")
	}
}

func TestQueryExternalInterfaceFullyUnwrapsNestedViewsAndTrimsName(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	host := &externalInterfaceIdentityHost{id: "nested-query"}
	inner := &externalInterfaceView{instance: host, interfaceName: "IAlpha"}
	outer := &externalInterfaceView{instance: inner, interfaceName: "IAlpha"}

	view, err := ctx.QueryExternalInterface(runtime.ObjectValue(outer), "  IBeta  ")
	if err != nil {
		t.Fatalf("query IBeta through nested views: %v", err)
	}
	object, err := view.Object()
	if err != nil {
		t.Fatal(err)
	}
	projected, ok := object.(*externalInterfaceView)
	if !ok {
		t.Fatalf("query returned %T, want external interface view", object)
	}
	if projected.interfaceName != "IBeta" {
		t.Fatalf("projected interface name = %q, want IBeta", projected.interfaceName)
	}
	if projected.instance != host {
		t.Fatalf("projection retained intermediate wrapper %T; want original host object", projected.instance)
	}
}

func TestQueryExternalInterfaceRejectsCyclicAndDisposedNestedViews(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	host := &externalInterfaceIdentityHost{id: "cycle"}
	first := &externalInterfaceView{instance: host, interfaceName: "IAlpha"}
	second := &externalInterfaceView{instance: first, interfaceName: "IBeta"}
	first.instance = second

	if _, err := ctx.QueryExternalInterface(runtime.ObjectValue(first), "IOther"); err != ErrObjectDisposed {
		t.Fatalf("cyclic external view error = %v, want ErrObjectDisposed", err)
	}

	disposed := &externalInterfaceView{interfaceName: "IBeta"}
	outer := &externalInterfaceView{instance: disposed, interfaceName: "IAlpha"}
	if _, err := ctx.QueryExternalInterface(runtime.ObjectValue(outer), "IOther"); err != ErrObjectDisposed {
		t.Fatalf("nested disposed view error = %v, want ErrObjectDisposed", err)
	}
}


type interfaceSpecificIdentityHost struct {
	externalInterfaceIdentityHost
}
func (h *interfaceSpecificIdentityHost) VBAInterfaceTypeIdentity(name string) string {
	switch normalizeIdentifier(name) {
	case "ialpha":
		return (typelib.TypeIdentity{
			Library: typelib.Identity{GUID: "{INTERFACE-LIB}", Version: "1.0", LCID: "0"},
			GUID: "{I-ALPHA}", Name: "IAlpha", Kind: typelib.KindDispatch,
		}).Key()
	case "ibeta":
		return (typelib.TypeIdentity{
			Library: typelib.Identity{GUID: "{INTERFACE-LIB}", Version: "1.0", LCID: "0"},
			GUID: "{I-BETA}", Name: "IBeta", Kind: typelib.KindDispatch,
		}).Key()
	default:
		return ""
	}
}

func TestExternalInterfaceViewUsesProjectedInterfaceIdentityForDispatchLookup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	host := &interfaceSpecificIdentityHost{}
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INTERFACE-LIB}", Version: "1.0", LCID: "0"},
		Name: "InterfaceLibrary",
		Types: []typelib.Type{
			{Name: "IAlpha", GUID: "{I-ALPHA}", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
			}},
			{Name: "IBeta", GUID: "{I-BETA}", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
			}},
		},
	}
	for i := range library.Types {
		symbol := &semantic.Symbol{
			Name: "Run", Kind: semantic.ExternalMemberSymbol,
			ExternalLibrary: library, ExternalType: &library.Types[i],
			ExternalMember: &library.Types[i].Members[0],
		}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register %s.Run: %v", library.Types[i].Name, err)
		}
	}
	projected, err := ctx.QueryExternalInterface(runtime.ObjectValue(host), "IAlpha")
	if err != nil {
		t.Fatalf("query IAlpha: %v", err)
	}
	object, err := projected.Object()
	if err != nil {
		t.Fatal(err)
	}
	bound := ctx.registeredExternalMember(object, "Run", typelib.InvokeMethod)
	if bound == nil || bound.TypeName != "IAlpha" {
		t.Fatalf("projected interface resolved binding %#v, want IAlpha.Run", bound)
	}
}

func TestExternalPropertyReferenceIdentityRetainsHostPointer(t *testing.T) {
	first := &externalInterfaceIdentityHost{id: "first"}
	second := &externalInterfaceIdentityHost{id: "second"}

	firstIdentity := externalPropertyReferenceIdentity(first, nil, "Value", nil)
	reconstructed := externalPropertyReferenceIdentity(first, nil, "value", nil)
	secondIdentity := externalPropertyReferenceIdentity(second, nil, "Value", nil)

	firstKey, ok := firstIdentity.(externalPropertyReferenceKey)
	if !ok {
		t.Fatalf("first identity type = %T, want externalPropertyReferenceKey", firstIdentity)
	}
	receiver, ok := firstKey.receiver.(externalPointerObjectIdentityKey)
	if !ok {
		t.Fatalf("receiver identity type = %T, want externalPointerObjectIdentityKey", firstKey.receiver)
	}
	if receiver.object != first {
		t.Fatal("pointer identity key must retain the actual Host object")
	}
	if firstIdentity != reconstructed {
		t.Fatal("reconstructed property location for the same Host object must have equal identity")
	}
	if firstIdentity == secondIdentity {
		t.Fatal("different Host objects must not share property storage identity")
	}
}

func TestExternalVariantArgumentIdentityCanonicalizesArraysAndUDTs(t *testing.T) {
	arrayA, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -2, Upper: 0}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	arrayClone := arrayA.Clone()
	arrayIdentity, ok := externalVariantArgumentIdentity(arrayA)
	if !ok { t.Fatal("array identity unexpectedly unavailable") }
	cloneIdentity, ok := externalVariantArgumentIdentity(arrayClone)
	if !ok || cloneIdentity != arrayIdentity {
		t.Fatalf("cloned array identity = (%q, %v), want %q", cloneIdentity, ok, arrayIdentity)
	}
	otherBounds, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	otherIdentity, ok := externalVariantArgumentIdentity(otherBounds)
	if !ok || otherIdentity == arrayIdentity {
		t.Fatal("arrays with different lower bounds must have different identities")
	}

	udt := runtime.UserDefinedValueWithIdentity("Record", "ProjectA.Module.Record", map[string]runtime.Variant{
		"Value": runtime.Long(42),
		"Items": arrayA,
	})
	udtClone := udt.Clone()
	udtIdentity, ok := externalVariantArgumentIdentity(udt)
	if !ok { t.Fatal("UDT identity unexpectedly unavailable") }
	udtCloneIdentity, ok := externalVariantArgumentIdentity(udtClone)
	if !ok || udtCloneIdentity != udtIdentity {
		t.Fatalf("cloned UDT identity = (%q, %v), want %q", udtCloneIdentity, ok, udtIdentity)
	}
	otherUDT := runtime.UserDefinedValueWithIdentity("Record", "ProjectB.Module.Record", map[string]runtime.Variant{
		"Value": runtime.Long(42),
		"Items": arrayA,
	})
	otherUDTIdentity, ok := externalVariantArgumentIdentity(otherUDT)
	if !ok || otherUDTIdentity == udtIdentity {
		t.Fatal("same-named UDT declarations from different projects must have different identities")
	}
}

func TestExternalVariantArgumentIdentityRejectsNestedObjectValues(t *testing.T) {
	host := &externalInterfaceIdentityHost{id: "nested-object"}
	udt := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Child": runtime.ObjectValue(host),
	})
	if identity, ok := externalVariantArgumentIdentity(udt); ok || identity != "" {
		t.Fatalf("UDT containing an object must not receive guessed value identity %q", identity)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 1}}, runtime.ObjectValue(host))
	if err != nil { t.Fatal(err) }
	if identity, ok := externalVariantArgumentIdentity(array); ok || identity != "" {
		t.Fatalf("array containing an object must not receive guessed value identity %q", identity)
	}
}

func TestExternalPropertyReferenceIdentityCanonicalizesInterfaceViews(t *testing.T) {
	host := &externalInterfaceIdentityHost{id: "shared-property"}
	alpha := &externalInterfaceView{instance: host, interfaceName: "IAlpha"}
	beta := &externalInterfaceView{instance: host, interfaceName: "IBeta"}
	nested := &externalInterfaceView{instance: alpha, interfaceName: "IBeta"}

	concreteIdentity := externalPropertyReferenceIdentity(host, nil, "Value", nil)
	alphaIdentity := externalPropertyReferenceIdentity(alpha, nil, "value", nil)
	betaIdentity := externalPropertyReferenceIdentity(beta, nil, "VALUE", nil)
	nestedIdentity := externalPropertyReferenceIdentity(nested, nil, "Value", nil)

	for label, identity := range map[string]any{
		"alpha view": alphaIdentity,
		"beta view": betaIdentity,
		"nested view": nestedIdentity,
	} {
		if identity == nil || identity != concreteIdentity {
			t.Errorf("%s identity = %#v, want concrete Host property identity %#v", label, identity, concreteIdentity)
		}
	}
}

type externalValueIdentityHostA struct{}
type externalValueIdentityHostB struct{}

func (externalValueIdentityHostA) VBATypeName() string { return "ValueHost" }
func (externalValueIdentityHostA) VBATypeIdentity() string { return "value-host" }
func (externalValueIdentityHostA) ImplementsVBAType(string) bool { return true }
func (externalValueIdentityHostA) HostObjectIdentity() string { return "shared-adapter-key" }
func (externalValueIdentityHostA) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func (externalValueIdentityHostB) VBATypeName() string { return "ValueHost" }
func (externalValueIdentityHostB) VBATypeIdentity() string { return "value-host" }
func (externalValueIdentityHostB) ImplementsVBAType(string) bool { return true }
func (externalValueIdentityHostB) HostObjectIdentity() string { return "shared-adapter-key" }
func (externalValueIdentityHostB) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func TestExternalPropertyReferenceIdentityScopesAdapterKeyByConcreteType(t *testing.T) {
	first := externalPropertyReferenceIdentity(externalValueIdentityHostA{}, nil, "Value", nil)
	sameType := externalPropertyReferenceIdentity(externalValueIdentityHostA{}, nil, "value", nil)
	otherType := externalPropertyReferenceIdentity(externalValueIdentityHostB{}, nil, "Value", nil)

	if first == nil || first != sameType {
		t.Fatalf("same concrete adapter type identities differ: %#v vs %#v", first, sameType)
	}
	if first == otherType {
		t.Fatal("equal adapter keys from different concrete Host types must not alias")
	}
}
