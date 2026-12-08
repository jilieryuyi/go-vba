package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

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
