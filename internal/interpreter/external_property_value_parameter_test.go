package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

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
