package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
	"strings"
	"testing"
)

// Source: internal/interpreter/external_property_accessor_mapping_test.go
func externalAccessorForTest(kind typelib.InvokeKind, parameters ...typelib.Parameter) *semantic.BoundExternalMember {
	return &semantic.BoundExternalMember{
		TypeName: "IIndexedStore",
		Member: typelib.Member{
			Name:       "Item",
			Kind:       typelib.MemberProperty,
			InvokeKind: kind,
			Parameters: parameters,
		},
	}
}

func TestExternalPropertySetterIndexArgumentsMapsVisibleSlotsByPosition(t *testing.T) {
	getter := externalAccessorForTest(typelib.InvokePropertyGet,
		typelib.Parameter{Name: "row", Type: "I4"},
		typelib.Parameter{Name: "locale", Type: "I4", IsLCID: true},
		typelib.Parameter{Name: "result", Type: "BSTR", IsRetval: true, Direction: typelib.DirectionOut},
	)
	setter := externalAccessorForTest(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "rowKey", Type: "I4"},
		typelib.Parameter{Name: "locale", Type: "I4", IsLCID: true},
		typelib.Parameter{Name: "assignedText", Type: "BSTR"},
	)

	got, err := externalPropertySetterIndexArguments(
		getter, setter,
		[]semantic.ExternalArgument{{Name: "row", Value: int32(12)}},
	)
	if err != nil {
		t.Fatalf("externalPropertySetterIndexArguments() error = %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("mapped arguments = %#v, want one visible index argument", got)
	}
	if got[0].Name != "" || got[0].Missing || got[0].Value != int32(12) {
		t.Fatalf("mapped index argument = %#v, want positional row value 12", got[0])
	}
}

func TestExternalPropertySetterIndexArgumentsPreservesOmittedOptional(t *testing.T) {
	getter := externalAccessorForTest(typelib.InvokePropertyGet,
		typelib.Parameter{Name: "localeName", Type: "BSTR", Optional: true, HasDefault: true, Default: "en"},
	)
	setter := externalAccessorForTest(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "culture", Type: "BSTR", Optional: true, HasDefault: true, Default: "en"},
		typelib.Parameter{Name: "assignedValue", Type: "I4"},
	)

	got, err := externalPropertySetterIndexArguments(
		getter, setter,
		[]semantic.ExternalArgument{{Name: "localeName", Missing: true}},
	)
	if err != nil {
		t.Fatalf("externalPropertySetterIndexArguments() error = %v", err)
	}
	if len(got) != 1 || !got[0].Missing || got[0].Value != nil {
		t.Fatalf("mapped omitted argument = %#v, want Missing with no payload", got)
	}
}

func TestExternalPropertySetterIndexArgumentsRejectsOmittedRequiredSetterSlot(t *testing.T) {
	getter := externalAccessorForTest(typelib.InvokePropertyGet,
		typelib.Parameter{Name: "optionalIndex", Type: "I4", Optional: true},
	)
	setter := externalAccessorForTest(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "requiredIndex", Type: "I4"},
		typelib.Parameter{Name: "assignedValue", Type: "I4"},
	)

	_, err := externalPropertySetterIndexArguments(
		getter, setter,
		[]semantic.ExternalArgument{{Name: "optionalIndex", Missing: true}},
	)
	if err == nil {
		t.Fatal("expected omitted getter argument to be rejected for a required setter slot")
	}
}

func TestExternalPropertySetterIndexArgumentsRejectsParamArrayShapeDrift(t *testing.T) {
	getter := externalAccessorForTest(typelib.InvokePropertyGet,
		typelib.Parameter{Name: "indices", Type: "Variant", IsParamArray: true},
	)
	setter := externalAccessorForTest(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "index", Type: "I4"},
		typelib.Parameter{Name: "assignedValue", Type: "I4"},
	)

	_, err := externalPropertySetterIndexArguments(getter, setter, nil)
	if err == nil {
		t.Fatal("expected mismatched ParamArray shape to be rejected")
	}
}

func TestExternalPropertySetterIndexArgumentsRejectsWrongAccessorKinds(t *testing.T) {
	getter := externalAccessorForTest(typelib.InvokeMethod,
		typelib.Parameter{Name: "row", Type: "I4"},
	)
	setter := externalAccessorForTest(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "rowKey", Type: "I4"},
		typelib.Parameter{Name: "assignedValue", Type: "I4"},
	)

	if _, err := externalPropertySetterIndexArguments(getter, setter, nil); err == nil {
		t.Fatal("expected non-Property-Get descriptor to be rejected")
	}

	getter = externalAccessorForTest(typelib.InvokePropertyGet,
		typelib.Parameter{Name: "row", Type: "I4"},
	)
	setter = externalAccessorForTest(typelib.InvokeMethod,
		typelib.Parameter{Name: "rowKey", Type: "I4"},
		typelib.Parameter{Name: "assignedValue", Type: "I4"},
	)
	if _, err := externalPropertySetterIndexArguments(getter, setter, nil); err == nil {
		t.Fatal("expected non-Property-Put descriptor to be rejected")
	}
}

func TestExternalPropertySetterIndexArgumentsRejectsMismatchedDISPID(t *testing.T) {
	getter := externalAccessorForTest(typelib.InvokePropertyGet,
		typelib.Parameter{Name: "row", Type: "I4"},
	)
	getter.Member.HasDISPID = true
	getter.Member.DISPID = 7

	setter := externalAccessorForTest(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "rowKey", Type: "I4"},
		typelib.Parameter{Name: "assignedValue", Type: "I4"},
	)
	setter.Member.HasDISPID = true
	setter.Member.DISPID = 8

	if _, err := externalPropertySetterIndexArguments(getter, setter, nil); err == nil {
		t.Fatal("expected accessors with different DISPIDs to be rejected")
	}
}

func TestExternalPropertySetterIndexArgumentsRejectsMismatchedOmittedDefaults(t *testing.T) {
	getter := externalAccessorForTest(typelib.InvokePropertyGet,
		typelib.Parameter{Name: "locale", Type: "BSTR", Optional: true, HasDefault: true, Default: "en"},
	)
	setter := externalAccessorForTest(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "culture", Type: "BSTR", Optional: true, HasDefault: true, Default: "fr"},
		typelib.Parameter{Name: "assignedValue", Type: "I4"},
	)

	_, err := externalPropertySetterIndexArguments(
		getter, setter,
		[]semantic.ExternalArgument{{Name: "locale", Missing: true}},
	)
	if err == nil {
		t.Fatal("expected differing getter/setter defaults to be rejected for an omitted index")
	}
}

func TestExternalPropertySetterIndexArgumentsRejectsDefaultPresenceDrift(t *testing.T) {
	getter := externalAccessorForTest(typelib.InvokePropertyGet,
		typelib.Parameter{Name: "locale", Type: "BSTR", Optional: true},
	)
	setter := externalAccessorForTest(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "culture", Type: "BSTR", Optional: true, HasDefault: true, Default: "en"},
		typelib.Parameter{Name: "assignedValue", Type: "I4"},
	)

	_, err := externalPropertySetterIndexArguments(
		getter, setter,
		[]semantic.ExternalArgument{{Name: "locale", Missing: true}},
	)
	if err == nil {
		t.Fatal("expected getter/setter default-presence drift to be rejected")
	}
}

// Source: internal/interpreter/external_property_alias_resolution_test.go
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

// Source: internal/interpreter/external_property_assignment_value_test.go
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

// Source: internal/interpreter/external_property_identity_adapter_failure_test.go
type externalPanickingIdentityHost struct {
	state []int
}

func (externalPanickingIdentityHost) VBATypeName() string { return "PanickingIdentityHost" }
func (externalPanickingIdentityHost) VBATypeIdentity() string { return "panicking-identity-host" }
func (externalPanickingIdentityHost) ImplementsVBAType(string) bool { return true }
func (externalPanickingIdentityHost) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}
func (externalPanickingIdentityHost) HostObjectIdentity() string {
	panic("broken adapter identity provider")
}

func TestExternalPropertyReferenceIdentityFailsClosedForPanickingAdapterIdentity(t *testing.T) {
	host := externalPanickingIdentityHost{state: []int{1}}
	if identity := externalPropertyReferenceIdentity(host, nil, "Value", nil); identity != nil {
		t.Fatalf("panicking identity provider produced identity %#v", identity)
	}
}

type externalNilPointerIdentityHost struct{}

func (*externalNilPointerIdentityHost) VBATypeName() string { return "NilPointerIdentityHost" }
func (*externalNilPointerIdentityHost) VBATypeIdentity() string { return "nil-pointer-identity-host" }
func (*externalNilPointerIdentityHost) ImplementsVBAType(string) bool { return true }
func (*externalNilPointerIdentityHost) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}
func (*externalNilPointerIdentityHost) HostObjectIdentity() string {
	panic("nil receiver")
}

func TestExternalPropertyReferenceIdentityFailsClosedForTypedNilAdapter(t *testing.T) {
	var host *externalNilPointerIdentityHost
	if identity := externalPropertyReferenceIdentity(host, nil, "Value", nil); identity != nil {
		t.Fatalf("typed nil adapter produced identity %#v", identity)
	}
}

// Source: internal/interpreter/external_property_identity_argument_binding_test.go
func TestExternalBoundPropertyArgumentsIdentityCanonicalizesNamedOrder(t *testing.T) {
    bound := &semantic.BoundExternalMember{
        TypeName: "IIndexedProperties",
        Member: typelib.Member{Name: "Item", InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{
            {Name: "row", Type: "Long", Optional: true},
            {Name: "column", Type: "Long", Optional: true},
        }},
    }
    first, ok := externalBoundPropertyArgumentsIdentity(bound, []semantic.ExternalArgument{
        {Name: "row", Value: runtime.Long(4)},
        {Name: "column", Value: runtime.Long(9)},
    })
    if !ok { t.Fatal("first named argument tuple did not produce an identity") }
    reordered, ok := externalBoundPropertyArgumentsIdentity(bound, []semantic.ExternalArgument{
        {Name: "COLUMN", Value: runtime.Long(9)},
        {Name: "ROW", Value: runtime.Long(4)},
    })
    if !ok { t.Fatal("reordered named argument tuple did not produce an identity") }
    if first != reordered {
        t.Fatalf("named argument order changed property identity:\nfirst:    %s\nreordered: %s", first, reordered)
    }
}

func TestExternalBoundPropertyArgumentsIdentityCanonicalizesOptionalHoles(t *testing.T) {
    bound := &semantic.BoundExternalMember{
        TypeName: "IIndexedProperties",
        Member: typelib.Member{Name: "Item", InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{
            {Name: "row", Type: "Variant", Optional: true},
            {Name: "column", Type: "Long", Optional: true},
        }},
    }
    omitted, ok := externalBoundPropertyArgumentsIdentity(bound, nil)
    if !ok { t.Fatal("omitted Optional arguments did not produce an identity") }
    explicitHoles, ok := externalBoundPropertyArgumentsIdentity(bound, []semantic.ExternalArgument{
        {Name: "row", Missing: true},
        {Name: "column", Missing: true},
    })
    if !ok { t.Fatal("explicit Optional holes did not produce an identity") }
    if omitted != explicitHoles {
        t.Fatalf("omitted and explicit Missing Optional slots differ:\nomitted: %s\nexplicit: %s", omitted, explicitHoles)
    }
}

func TestExternalBoundPropertyArgumentsIdentityDistinguishesOptionalValues(t *testing.T) {
    bound := &semantic.BoundExternalMember{
        TypeName: "IIndexedProperties",
        Member: typelib.Member{Name: "Item", InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{
            {Name: "row", Type: "Long", Optional: true},
        }},
    }
    first, ok := externalBoundPropertyArgumentsIdentity(bound, []semantic.ExternalArgument{{Name: "row", Value: runtime.Long(1)}})
    if !ok { t.Fatal("first value did not produce an identity") }
    second, ok := externalBoundPropertyArgumentsIdentity(bound, []semantic.ExternalArgument{{Name: "row", Value: runtime.Long(2)}})
    if !ok { t.Fatal("second value did not produce an identity") }
    if first == second { t.Fatal("different Optional index values must not share property identity") }
}

// Source: internal/interpreter/external_property_identity_receiver_kind_test.go
type externalPointerValueIdentityHost struct{}

func (externalPointerValueIdentityHost) VBATypeName() string { return "PointerValueHost" }
func (externalPointerValueIdentityHost) VBATypeIdentity() string { return "pointer-value-host" }
func (externalPointerValueIdentityHost) ImplementsVBAType(string) bool { return true }
func (externalPointerValueIdentityHost) HostObjectIdentity() string { return "same-local-key" }
func (externalPointerValueIdentityHost) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func TestExternalPropertyReferenceIdentitySeparatesPointerAndValueReceivers(t *testing.T) {
	value := externalPointerValueIdentityHost{}
	valueIdentity := externalPropertyReferenceIdentity(value, nil, "Value", nil)
	sameValueIdentity := externalPropertyReferenceIdentity(value, nil, "value", nil)
	pointerIdentity := externalPropertyReferenceIdentity(&value, nil, "VALUE", nil)
	samePointerIdentity := externalPropertyReferenceIdentity(&value, nil, "Value", nil)

	if valueIdentity == nil || valueIdentity != sameValueIdentity {
		t.Fatalf("same value receiver identity differs: %#v vs %#v", valueIdentity, sameValueIdentity)
	}
	if pointerIdentity == nil || pointerIdentity != samePointerIdentity {
		t.Fatalf("same pointer receiver identity differs: %#v vs %#v", pointerIdentity, samePointerIdentity)
	}
	if valueIdentity == pointerIdentity {
		t.Fatal("value and pointer receivers with the same adapter key must not alias")
	}
}

// Source: internal/interpreter/external_property_value_parameter_test.go
func propertySetterForValueParameterTest(invoke typelib.InvokeKind, parameter typelib.Parameter) *semantic.BoundExternalMember {
	return &semantic.BoundExternalMember{
		TypeName: "IValueStore",
		Member: typelib.Member{
			Name: "Value", Kind: typelib.MemberProperty, InvokeKind: invoke,
			Parameters: []typelib.Parameter{parameter},
		},
	}
}

func TestExternalPropertyValueParameterAcceptsRequiredInputValue(t *testing.T) {
	for _, invoke := range []typelib.InvokeKind{typelib.InvokePropertyPut, typelib.InvokePropertyPutRef} {
		bound := propertySetterForValueParameterTest(invoke, typelib.Parameter{
			Name: "assignedValue", Type: "Variant", Direction: typelib.DirectionIn,
		})
		name, err := externalPropertyValueParameter(bound)
		if err != nil {
			t.Fatalf("%s: externalPropertyValueParameter() error = %v", invoke, err)
		}
		if name != "assignedValue" {
			t.Fatalf("%s: value parameter = %q, want assignedValue", invoke, name)
		}
	}
}

func TestExternalPropertyValueParameterRejectsMalformedSetterSlots(t *testing.T) {
	tests := []struct {
		name string
		bound *semantic.BoundExternalMember
	}{
		{
			name: "optional",
			bound: propertySetterForValueParameterTest(typelib.InvokePropertyPut,
				typelib.Parameter{Name: "value", Optional: true}),
		},
		{
			name: "default",
			bound: propertySetterForValueParameterTest(typelib.InvokePropertyPut,
				typelib.Parameter{Name: "value", HasDefault: true, Default: int32(1)}),
		},
		{
			name: "output-only",
			bound: propertySetterForValueParameterTest(typelib.InvokePropertyPutRef,
				typelib.Parameter{Name: "value", Direction: typelib.DirectionOut}),
		},
		{
			name: "input-output",
			bound: propertySetterForValueParameterTest(typelib.InvokePropertyPut,
				typelib.Parameter{Name: "value", Direction: typelib.DirectionInOut, ByReference: true}),
		},
		{
			name: "by-reference-input",
			bound: propertySetterForValueParameterTest(typelib.InvokePropertyPutRef,
				typelib.Parameter{Name: "value", Direction: typelib.DirectionIn, ByReference: true}),
		},
		{
			name: "param-array",
			bound: propertySetterForValueParameterTest(typelib.InvokePropertyPut,
				typelib.Parameter{Name: "value", IsParamArray: true}),
		},
		{
			name: "wrong-invoke-kind",
			bound: propertySetterForValueParameterTest(typelib.InvokePropertyGet,
				typelib.Parameter{Name: "value"}),
		},
		{
			name: "wrong-member-kind",
			bound: func() *semantic.BoundExternalMember {
				bound := propertySetterForValueParameterTest(typelib.InvokePropertyPut,
					typelib.Parameter{Name: "value"})
				bound.Member.Kind = typelib.MemberMethod
				return bound
			}(),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := externalPropertyValueParameter(test.bound); err == nil {
				t.Fatal("expected malformed setter value slot to be rejected")
			}
		})
	}
}

func TestExternalPropertyValueParameterRejectsUnavailableDescriptor(t *testing.T) {
	if _, err := externalPropertyValueParameter(nil); err == nil {
		t.Fatal("expected nil setter descriptor to be rejected")
	}
	bound := propertySetterForValueParameterTest(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "value", Optional: true})
	if _, err := externalPropertyValueParameter(bound); err == nil {
		t.Fatal("expected setter without a visible value parameter to be rejected")
	}
}
