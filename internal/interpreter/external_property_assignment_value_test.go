package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func propertyPutRefAssignmentFixture(value any, missing bool) (*semantic.BoundExternalMember, []semantic.BoundExternalArgument) {
	parameter := typelib.Parameter{Name: "assignedObject", Type: "IDispatch", Direction: typelib.DirectionIn}
	bound := &semantic.BoundExternalMember{
		TypeName: "IObjectProperty",
		Member: typelib.Member{
			Name: "Child", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
			Parameters: []typelib.Parameter{parameter},
		},
	}
	return bound, []semantic.BoundExternalArgument{{Parameter: parameter, Value: value, Missing: missing}}
}

func TestValidateExternalPropertyAssignmentValueAcceptsObjectAndNothing(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value runtime.Variant
	}{
		{name: "object", value: runtime.ObjectValue(struct{}{})},
		{name: "Nothing", value: runtime.Nothing()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bound, slots := propertyPutRefAssignmentFixture(tc.value, false)
			if err := NewEvaluationContext(semantic.ModuleOptions{}).validateExternalPropertyAssignmentValue(bound, slots); err != nil {
				t.Fatalf("valid Property Set value rejected: %v", err)
			}
		})
	}
}

func TestValidateExternalPropertyAssignmentValueRejectsNonObjects(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value runtime.Variant
	}{
		{name: "Empty", value: runtime.Empty()},
		{name: "Null", value: runtime.Null()},
		{name: "String", value: runtime.String("not an object")},
		{name: "Long", value: runtime.Long(42)},
		{name: "Boolean", value: runtime.Boolean(true)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bound, slots := propertyPutRefAssignmentFixture(tc.value, false)
			if err := NewEvaluationContext(semantic.ModuleOptions{}).validateExternalPropertyAssignmentValue(bound, slots); err == nil {
				t.Fatal("expected Property Set to reject a non-object value")
			}
		})
	}
}

func TestValidateExternalPropertyAssignmentValueRejectsMissingAndUnboundSlots(t *testing.T) {
	bound, slots := propertyPutRefAssignmentFixture(runtime.Nothing(), true)
	if err := NewEvaluationContext(semantic.ModuleOptions{}).validateExternalPropertyAssignmentValue(bound, slots); err == nil {
		t.Fatal("expected omitted Property Set value to be rejected")
	}
	if err := NewEvaluationContext(semantic.ModuleOptions{}).validateExternalPropertyAssignmentValue(bound, nil); err == nil {
		t.Fatal("expected absent Property Set value slot to be rejected")
	}
}

func TestValidateExternalPropertyAssignmentValueDoesNotConstrainPropertyLet(t *testing.T) {
	parameter := typelib.Parameter{Name: "assignedValue", Type: "Variant", Direction: typelib.DirectionIn}
	bound := &semantic.BoundExternalMember{
		TypeName: "IValueProperty",
		Member: typelib.Member{
			Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
			Parameters: []typelib.Parameter{parameter},
		},
	}
	for _, value := range []runtime.Variant{
		runtime.String("text"), runtime.Long(42), runtime.ObjectValue(struct{}{}),
	} {
		if err := NewEvaluationContext(semantic.ModuleOptions{}).validateExternalPropertyAssignmentValue(bound, []semantic.BoundExternalArgument{{
			Parameter: parameter, Value: value,
		}}); err != nil {
			t.Fatalf("Property Let value kind %v was unexpectedly constrained: %v", value.Kind(), err)
		}
	}
}

type propertySetTypedInterfaceHost struct{ supported bool }

func (*propertySetTypedInterfaceHost) VBATypeName() string { return "PropertySetHost" }
func (host *propertySetTypedInterfaceHost) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, "IChild") && host.supported
}
func (*propertySetTypedInterfaceHost) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func TestValidateExternalPropertyAssignmentValueChecksRegisteredInterface(t *testing.T) {
	libraryIdentity := typelib.Identity{GUID: "{PROPERTY-SET-TYPED}", Version: "1.0", LCID: "0"}
	library := &typelib.Library{
		Identity: libraryIdentity,
		Name: "PropertySetTyped",
		Types: []typelib.Type{{Name: "IChild", GUID: "{PROPERTY-SET-IID}", Kind: typelib.KindDispatch}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	parameter := typelib.Parameter{Name: "rhs", Type: "IChild", Direction: typelib.DirectionIn}
	bound := &semantic.BoundExternalMember{
		TypeName: "IParent",
		TypeIdentity: typelib.TypeIdentity{
			Library: libraryIdentity, GUID: "{PROPERTY-SET-PARENT}", Name: "IParent", Kind: typelib.KindDispatch,
		},
		Member: typelib.Member{
			Name: "Child", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
			Parameters: []typelib.Parameter{parameter},
		},
	}
	for _, tc := range []struct {
		name string
		supported bool
		wantErr bool
	}{
		{name: "implements declared interface", supported: true},
		{name: "does not implement declared interface", supported: false, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := runtime.ObjectValue(&propertySetTypedInterfaceHost{supported: tc.supported})
			err := ctx.validateExternalPropertyAssignmentValue(bound, []semantic.BoundExternalArgument{{
				Parameter: parameter, Value: value,
			}})
			if (err != nil) != tc.wantErr {
				t.Fatalf("validation error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr && !errors.Is(err, ErrInvalidInterfaceImplementation) {
				t.Fatalf("error = %v, want ErrInvalidInterfaceImplementation", err)
			}
		})
	}
}

func TestValidateExternalPropertyAssignmentValueResolvesInterfaceAliases(t *testing.T) {
	libraryIdentity := typelib.Identity{GUID: "{PROPERTY-SET-ALIAS}", Version: "1.0", LCID: "0"}
	library := &typelib.Library{
		Identity: libraryIdentity,
		Name: "PropertySetAlias",
		Types: []typelib.Type{
			{Name: "IChild", GUID: "{PROPERTY-SET-ALIAS-IID}", Kind: typelib.KindDispatch},
			{Name: "ChildAlias", GUID: "{PROPERTY-SET-ALIAS-TYPEDEF}", Kind: typelib.KindAlias, BaseType: "IChild"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	parameter := typelib.Parameter{Name: "rhs", Type: "ChildAlias", Direction: typelib.DirectionIn}
	bound := &semantic.BoundExternalMember{
		TypeName: "IParent",
		TypeIdentity: typelib.TypeIdentity{
			Library: libraryIdentity, GUID: "{PROPERTY-SET-ALIAS-PARENT}", Name: "IParent", Kind: typelib.KindDispatch,
		},
		Member: typelib.Member{
			Name: "Child", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
			Parameters: []typelib.Parameter{parameter},
		},
	}
	value := runtime.ObjectValue(&propertySetTypedInterfaceHost{supported: true})
	if err := ctx.validateExternalPropertyAssignmentValue(bound, []semantic.BoundExternalArgument{{
		Parameter: parameter, Value: value,
	}}); err != nil {
		t.Fatalf("valid aliased interface assignment rejected: %v", err)
	}
}

func TestExternalPropertyInterfaceIdentityRejectsAliasCycles(t *testing.T) {
	libraryIdentity := typelib.Identity{GUID: "{PROPERTY-SET-ALIAS-CYCLE}", Version: "1.0", LCID: "0"}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.externalTypeDefinitionsByIdentity = map[string]typelib.Type{
		(typelib.TypeIdentity{Library: libraryIdentity, Name: "AliasA", Kind: typelib.KindAlias}).Key():
			{Name: "AliasA", Kind: typelib.KindAlias, BaseType: "AliasB"},
		(typelib.TypeIdentity{Library: libraryIdentity, Name: "AliasB", Kind: typelib.KindAlias}).Key():
			{Name: "AliasB", Kind: typelib.KindAlias, BaseType: "AliasA"},
	}
	bound := &semantic.BoundExternalMember{TypeIdentity: typelib.TypeIdentity{Library: libraryIdentity}}
	_, _, err := ctx.externalPropertyInterfaceIdentity(bound, typelib.Parameter{Name: "rhs", Type: "AliasA"})
	if err == nil || !errors.Is(err, ErrInvalidInterfaceImplementation) {
		t.Fatalf("alias cycle error = %v, want ErrInvalidInterfaceImplementation", err)
	}
}

func TestExternalPropertyInterfaceIdentityFollowsQualifiedCrossLibraryAlias(t *testing.T) {
	sourceLibrary := typelib.Identity{GUID: "{PROPERTY-SET-ALIAS-SOURCE}", Version: "1.0", LCID: "0"}
	targetLibrary := typelib.Identity{GUID: "{PROPERTY-SET-ALIAS-TARGET}", Version: "2.0", LCID: "0"}
	alias := typelib.Type{
		Name: "ExternalChild", Kind: typelib.KindAlias, BaseType: "IChild",
		BaseTypeLibrary: &targetLibrary,
	}
	iface := typelib.Type{Name: "IChild", GUID: "{PROPERTY-SET-CROSS-IID}", Kind: typelib.KindInterface}
	aliasKey := (typelib.TypeIdentity{Library: sourceLibrary, Name: alias.Name, Kind: alias.Kind}).Key()
	interfaceKey := iface.Identity(targetLibrary).Key()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.externalTypeReferencesByIdentity = map[string]typelib.Type{
		aliasKey: alias,
		interfaceKey: iface,
	}
	bound := &semantic.BoundExternalMember{TypeIdentity: typelib.TypeIdentity{Library: sourceLibrary}}
	got, found, err := ctx.externalPropertyInterfaceIdentity(bound, typelib.Parameter{Name: "rhs", Type: alias.Name})
	if err != nil {
		t.Fatalf("resolve cross-library alias: %v", err)
	}
	if !found || got != interfaceKey {
		t.Fatalf("resolved identity = (%q, %v), want (%q, true)", got, found, interfaceKey)
	}
}

func TestExternalPropertyInterfaceIdentityLeavesUnregisteredAliasTargetToAdapter(t *testing.T) {
	libraryIdentity := typelib.Identity{GUID: "{PROPERTY-SET-ALIAS-UNRESOLVED}", Version: "1.0", LCID: "0"}
	alias := typelib.Type{Name: "ProviderAlias", Kind: typelib.KindAlias, BaseType: "ProviderSpecificObject"}
	aliasKey := (typelib.TypeIdentity{Library: libraryIdentity, Name: alias.Name, Kind: alias.Kind}).Key()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.externalTypeReferencesByIdentity = map[string]typelib.Type{aliasKey: alias}
	bound := &semantic.BoundExternalMember{TypeIdentity: typelib.TypeIdentity{Library: libraryIdentity}}
	_, found, err := ctx.externalPropertyInterfaceIdentity(bound, typelib.Parameter{Name: "rhs", Type: alias.Name})
	if err != nil || found {
		t.Fatalf("unregistered provider alias result = (found %v, err %v), want unresolved without error", found, err)
	}
}
