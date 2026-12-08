package interpreter

import (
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
		{name: "object", value: runtime.ObjectValue(&testHostObject{})},
		{name: "Nothing", value: runtime.Nothing()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bound, slots := propertyPutRefAssignmentFixture(tc.value, false)
			if err := validateExternalPropertyAssignmentValue(bound, slots); err != nil {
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
			if err := validateExternalPropertyAssignmentValue(bound, slots); err == nil {
				t.Fatal("expected Property Set to reject a non-object value")
			}
		})
	}
}

func TestValidateExternalPropertyAssignmentValueRejectsMissingAndUnboundSlots(t *testing.T) {
	bound, slots := propertyPutRefAssignmentFixture(runtime.Nothing(), true)
	if err := validateExternalPropertyAssignmentValue(bound, slots); err == nil {
		t.Fatal("expected omitted Property Set value to be rejected")
	}
	if err := validateExternalPropertyAssignmentValue(bound, nil); err == nil {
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
		runtime.String("text"), runtime.Long(42), runtime.ObjectValue(&testHostObject{}),
	} {
		if err := validateExternalPropertyAssignmentValue(bound, []semantic.BoundExternalArgument{{
			Parameter: parameter, Value: value,
		}}); err != nil {
			t.Fatalf("Property Let value kind %v was unexpectedly constrained: %v", value.Kind(), err)
		}
	}
}
