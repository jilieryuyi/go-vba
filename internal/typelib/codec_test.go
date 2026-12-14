package typelib

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLibrarySnapshotRoundTripPreservesMetadataAndValueTypes(t *testing.T) {
	external := Identity{GUID: "{SNAPSHOT-REF}", Version: "2.1", LCID: "1033"}
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{SNAPSHOT}", Version: "1.2", LCID: "0"},
		Name: "SnapshotFixture", Major: 1, Minor: 2, LCID: "0",
		References: []Identity{external},
		Constants: []FunctionDescriptor{{
			Name: "Answer", Kind: MemberConstant, Value: int64(42),
		}},
		Variables: []VariableDescriptor{{
			Name: "Enabled", Type: "Boolean", Kind: VariableConstant,
			Value: true, HasValue: true,
		}},
		Types: []TypeDescriptor{{
			Name: "IExample", Kind: KindDispatch, GUID: "{I-EXAMPLE}",
			Hidden: true, Restricted: true,
			Members: []FunctionDescriptor{{
				Name: "Configure", Kind: MemberMethod, InvokeKind: InvokeMethod,
				DISPID: 17, HasDISPID: true, CallingConvention: CallConventionStdCall,
				CallingConventionCode: 4, HasCallingConventionCode: true,
				FunctionFlags: FuncFlagHidden | FuncFlagRestricted,
				Parameters: []ParameterDescriptor{
					{Name: "precision", Type: "Long", Direction: DirectionIn, Default: int16(7), HasDefault: true, Optional: true},
					{Name: "owner", Type: "IUser", TypeLibrary: &external, Direction: DirectionInOut, ByReference: true},
					{Name: "when", Type: "Date", Direction: DirectionIn, Optional: true, Default: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC), HasDefault: true},
				},
				Value: float32(1.25),
			}},
			Variables: []VariableDescriptor{{
				Name: "Count", Type: "Long", Kind: VariableStatic,
				Value: uint32(9), HasValue: true,
			}},
		}},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	before := library.Clone()
	data, err := MarshalLibrary(library)
	if err != nil {
		t.Fatalf("MarshalLibrary: %v", err)
	}
	restored, err := UnmarshalLibrary(data)
	if err != nil {
		t.Fatalf("UnmarshalLibrary: %v", err)
	}
	if !reflect.DeepEqual(before, restored) {
		t.Fatalf("snapshot round trip changed library metadata:\nbefore: %#v\nafter:  %#v", before, restored)
	}
	if _, ok := restored.Constants[0].Value.(int64); !ok {
		t.Fatalf("constant value type = %T, want int64", restored.Constants[0].Value)
	}
	typ, _ := restored.FindType("IExample")
	member, _ := typ.FindMember("Configure")
	if _, ok := member.Value.(float32); !ok {
		t.Fatalf("member value type = %T, want float32", member.Value)
	}
	if _, ok := member.Parameters[0].Default.(int16); !ok {
		t.Fatalf("parameter default type = %T, want int16", member.Parameters[0].Default)
	}
	if _, ok := member.Parameters[2].Default.(time.Time); !ok {
		t.Fatalf("date default type = %T, want time.Time", member.Parameters[2].Default)
	}
}

func TestLibrarySnapshotRoundTripPreservesNilDefaultPresence(t *testing.T) {
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{NIL-DEFAULT}", Version: "1", LCID: "0"},
		Name: "NilDefault",
		Types: []TypeDescriptor{{
			Name: "IOptional", Kind: KindInterface,
			Members: []FunctionDescriptor{{
				Name: "Run", Kind: MemberMethod, InvokeKind: InvokeMethod,
				Parameters: []ParameterDescriptor{{
					Name: "value", Type: "Variant", Direction: DirectionIn,
					Optional: true, HasDefault: true, Default: nil,
				}},
			}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := MarshalLibrary(library)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := UnmarshalLibrary(data)
	if err != nil {
		t.Fatal(err)
	}
	member, _ := restored.Types[0].FindMember("Run")
	parameter := member.Parameters[0]
	if !parameter.Optional || !parameter.HasDefault || parameter.Default != nil {
		t.Fatalf("nil default semantics changed: %#v", parameter)
	}
}

func TestLibrarySnapshotRejectsUnsupportedOpaqueValues(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{OPAQUE}", Version: "1", LCID: "0"},
		Name: "Opaque",
		Constants: []Member{{Name: "Unsupported", Kind: MemberConstant, Value: map[string]any{"answer": 42}}},
	}
	_, err := MarshalLibrary(library)
	if err == nil || !strings.Contains(err.Error(), "unsupported opaque value type") {
		t.Fatalf("MarshalLibrary error = %v, want unsupported value error", err)
	}
}

func TestLibrarySnapshotRejectsUnknownSchemaAndTaggedValueTypes(t *testing.T) {
	payload, err := json.Marshal(snapshotEnvelope{
		SchemaVersion: snapshotSchemaVersion + 1,
		Library: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UnmarshalLibrary(payload); err == nil || !strings.Contains(err.Error(), "unsupported schema version") {
		t.Fatalf("unknown schema error = %v", err)
	}

	libraryJSON := []byte(`{"Identity":{"GUID":"{BAD-TAG}","Version":"1","LCID":"0"},"Name":"BadTag","Constants":[{"Name":"X","Value":{"$go_vba_typelib_value":"complex128","data":[1,2]}}]}`)
	payload, err = json.Marshal(snapshotEnvelope{SchemaVersion: snapshotSchemaVersion, Library: libraryJSON})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UnmarshalLibrary(payload); err == nil || !strings.Contains(err.Error(), "unknown tagged value type") {
		t.Fatalf("unknown tagged value error = %v", err)
	}
}


func TestLibrarySnapshotRejectsMalformedTaggedPayloadAndTrailingJSON(t *testing.T) {
	for name, libraryJSON := range map[string]string{
		"missing payload": `{"Identity":{"GUID":"{BAD-TAG}","Version":"1","LCID":"0"},"Name":"BadTag","Constants":[{"Name":"X","Value":{"$go_vba_typelib_value":"int64"}}]}`,
		"null payload": `{"Identity":{"GUID":"{BAD-TAG}","Version":"1","LCID":"0"},"Name":"BadTag","Constants":[{"Name":"X","Value":{"$go_vba_typelib_value":"int64","data":null}}]}`,
	} {
		payload, err := json.Marshal(snapshotEnvelope{SchemaVersion: snapshotSchemaVersion, Library: json.RawMessage(libraryJSON)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := UnmarshalLibrary(payload); err == nil || !strings.Contains(err.Error(), "payload is missing or null") {
			t.Errorf("%s error = %v", name, err)
		}
	}
	valid, err := MarshalLibrary(&Library{
		Identity: Identity{GUID: "{TRAILING}", Version: "1", LCID: "0"},
		Name: "Trailing",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UnmarshalLibrary(append(valid, []byte(` {}`)...)); err == nil ||
		!strings.Contains(err.Error(), "trailing") {
		t.Fatalf("trailing JSON error = %v", err)
	}
}


func TestLibrarySnapshotRoundTripPreservesAutomationVariantValues(t *testing.T) {
	values := []AutomationValue{
		{Kind: VariantEmpty},
		{Kind: VariantNull},
		{Kind: VariantMissing},
		{Kind: VariantBool, Bool: true},
		{Kind: VariantI1, Int64: -12},
		{Kind: VariantI2, Int64: -1234},
		{Kind: VariantI4, Int64: -123456},
		{Kind: VariantI8, Int64: -1234567890123},
		{Kind: VariantUI1, Uint64: 250},
		{Kind: VariantUI2, Uint64: 65000},
		{Kind: VariantUI4, Uint64: 4000000000},
		{Kind: VariantUI8, Uint64: 9000000000000000000},
		{Kind: VariantR4, Float64: 1.25},
		{Kind: VariantR8, Float64: 1.23456789012345},
		{Kind: VariantDate, Float64: 46000.5},
		{Kind: VariantCurrency, Text: "-123456.7890"},
		{Kind: VariantDecimal, Text: "79228162514264337593543950335"},
		{Kind: VariantBSTR, Text: "Automation"},
		{Kind: VariantError, ErrorCode: -2147352571},
		{
			Kind: VariantArray, ElementKind: VariantVariant,
			Bounds: []ArrayBound{{LowerBound: -2, Length: 2}, {LowerBound: 5, Length: 2}},
			Elements: []AutomationValue{
				{Kind: VariantI2, Int64: 1},
				{Kind: VariantBSTR, Text: "two"},
				{Kind: VariantNull},
				{Kind: VariantDecimal, Text: "3.1400"},
			},
		},
	}
	members := make([]FunctionDescriptor, len(values))
	for i, value := range values {
		members[i] = FunctionDescriptor{
			Name: "Value" + string(rune('A'+i)), Kind: MemberConstant,
			Value: value,
		}
	}
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{VARIANT-VALUES}", Version: "1", LCID: "0"},
		Name: "VariantValues",
		Constants: members,
		Variables: []VariableDescriptor{{
			Name: "VariantArray", Type: "Variant", Kind: VariableConstant,
			Value: values[len(values)-1], HasValue: true,
		}},
		Types: []TypeDescriptor{{
			Name: "IVariant", Kind: KindInterface,
			Members: []FunctionDescriptor{{
				Name: "SetValue", Kind: MemberMethod, InvokeKind: InvokeMethod,
				Parameters: []ParameterDescriptor{{
					Name: "value", Type: "Variant", Direction: DirectionIn,
					Optional: true, Default: values[17], HasDefault: true,
				}},
			}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := MarshalLibrary(library)
	if err != nil {
		t.Fatalf("MarshalLibrary: %v", err)
	}
	restored, err := UnmarshalLibrary(data)
	if err != nil {
		t.Fatalf("UnmarshalLibrary: %v", err)
	}
	if !reflect.DeepEqual(library, restored) {
		t.Fatalf("Automation VARIANT values changed during round trip")
	}
	array := restored.Constants[len(values)-1].Value.(AutomationValue)
	if array.Kind != VariantArray || array.Bounds[0].LowerBound != -2 || array.Bounds[1].LowerBound != 5 {
		t.Fatalf("SAFEARRAY bounds were not preserved: %#v", array)
	}
}

func TestAutomationValueRejectsInvalidPayloads(t *testing.T) {
	cases := []AutomationValue{
		{Kind: VariantEmpty, Text: "not empty"},
		{Kind: VariantI1, Int64: 128},
		{Kind: VariantUI1, Uint64: 256},
		{Kind: VariantCurrency, Text: ""},
		{Kind: VariantArray, Bounds: []ArrayBound{{LowerBound: 0, Length: 2}}, Elements: []AutomationValue{{Kind: VariantNull}}},
		{Kind: "unknown"},
	}
	for i, value := range cases {
		if err := value.Validate(); err == nil {
			t.Errorf("case %d (%#v) unexpectedly validated", i, value)
		}
	}
}

func TestLibrarySnapshotRejectsInvalidAutomationVariant(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{INVALID-VARIANT}", Version: "1", LCID: "0"},
		Name: "InvalidVariant",
		Constants: []Member{{
			Name: "Bad", Kind: MemberConstant,
			Value: AutomationValue{Kind: VariantI1, Int64: 999},
		}},
	}
	if _, err := MarshalLibrary(library); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("MarshalLibrary error = %v, want invalid VARIANT payload error", err)
	}
}


func TestAutomationValueRejectsR4AndArrayBoundOverflow(t *testing.T) {
	cases := []AutomationValue{
		{Kind: VariantR4, Float64: 1.1},
		{Kind: VariantR4, Float64: 1e100},
		{Kind: VariantArray, ElementKind: VariantVariant, Bounds: []ArrayBound{{LowerBound: 2147483647, Length: 2}}, Elements: []AutomationValue{{Kind: VariantNull}, {Kind: VariantNull}}},
		{Kind: VariantArray, ElementKind: VariantVariant, Bounds: []ArrayBound{{LowerBound: 0, Length: 4294967295}, {LowerBound: 0, Length: 4294967295}}},
	}
	for i, value := range cases {
		if err := value.Validate(); err == nil {
			t.Errorf("case %d (%#v) unexpectedly validated", i, value)
		}
	}
}


func TestAutomationCurrencyAndDecimalRangeValidation(t *testing.T) {
	valid := []AutomationValue{
		{Kind: VariantCurrency, Text: "922337203685477.5807"},
		{Kind: VariantCurrency, Text: "-922337203685477.5808"},
		{Kind: VariantCurrency, Text: "0.0001"},
		{Kind: VariantDecimal, Text: "79228162514264337593543950335"},
		{Kind: VariantDecimal, Text: "-79228162514264337593543950335"},
		{Kind: VariantDecimal, Text: "0.0000000000000000000000000001"},
	}
	for _, value := range valid {
		if err := value.Validate(); err != nil {
			t.Errorf("%s %q unexpectedly invalid: %v", value.Kind, value.Text, err)
		}
	}

	invalid := []AutomationValue{
		{Kind: VariantCurrency, Text: "922337203685477.5808"},
		{Kind: VariantCurrency, Text: "-922337203685477.5809"},
		{Kind: VariantCurrency, Text: "1.00000"},
		{Kind: VariantCurrency, Text: "1e3"},
		{Kind: VariantDecimal, Text: "79228162514264337593543950336"},
		{Kind: VariantDecimal, Text: "0.00000000000000000000000000001"},
		{Kind: VariantDecimal, Text: "+1"},
		{Kind: VariantDecimal, Text: "01"},
		{Kind: VariantDecimal, Text: "1."},
	}
	for _, value := range invalid {
		if err := value.Validate(); err == nil {
			t.Errorf("%s %q unexpectedly validated", value.Kind, value.Text)
		}
	}
}


func TestLibrarySnapshotRoundTripPreservesByRefAndNestedVariant(t *testing.T) {
	byRef := AutomationValue{Kind: VariantI4, ByRef: true, ReferenceID: "call-1:arg-0", Referent: &AutomationValue{Kind: VariantI4, Int64: 41}}
	nested := AutomationValue{Kind: VariantVariant, Inner: &AutomationValue{Kind: VariantVariant, Inner: &AutomationValue{Kind: VariantBSTR, Text: "nested"}}}
	library := &Library{
		Identity: Identity{GUID: "{BYREF-VARIANT}", Version: "1", LCID: "0"},
		Name: "ByRefVariant",
		Constants: []Member{
			{Name: "Reference", Kind: MemberConstant, Value: byRef},
			{Name: "Nested", Kind: MemberConstant, Value: nested},
		},
	}
	data, err := MarshalLibrary(library)
	if err != nil { t.Fatalf("MarshalLibrary: %v", err) }
	restored, err := UnmarshalLibrary(data)
	if err != nil { t.Fatalf("UnmarshalLibrary: %v", err) }
	// MarshalLibrary serializes a normalized Clone(), so the comparison
	// baseline must be the clone rather than the caller's raw struct.
	if before := library.Clone(); !reflect.DeepEqual(before, restored) {
		t.Fatal("ByRef/nested Variant changed during snapshot round trip")
	}
	gotRef := restored.Constants[0].Value.(AutomationValue)
	if !gotRef.ByRef || gotRef.ReferenceID != "call-1:arg-0" || gotRef.Referent.Int64 != 41 { t.Fatalf("ByRef metadata lost: %#v", gotRef) }
	gotNested := restored.Constants[1].Value.(AutomationValue)
	if gotNested.Inner.Inner.Text != "nested" { t.Fatalf("nested VT_VARIANT lost: %#v", gotNested) }
}

func TestAutomationValueValidatesByRefAndNestedVariantSemantics(t *testing.T) {
	valid := AutomationValue{
		Kind: VariantArray, ByRef: true, ReferenceID: "array-ref",
		Referent: &AutomationValue{Kind: VariantArray, ElementKind: VariantI2, Bounds: []ArrayBound{{LowerBound: 1, Length: 2}}, Elements: []AutomationValue{{Kind: VariantI2, Int64: 3}, {Kind: VariantI2, Int64: 4}}},
	}
	if err := valid.Validate(); err != nil { t.Fatalf("valid VT_BYREF|VT_ARRAY rejected: %v", err) }
	if err := (AutomationValue{Kind: VariantVariant}).Validate(); err == nil { t.Fatal("empty VT_VARIANT unexpectedly validated") }
	if err := (AutomationValue{Kind: VariantI4, ByRef: true, Referent: &AutomationValue{Kind: VariantI4, Int64: 1}}).Validate(); err == nil { t.Fatal("VT_BYREF without reference ID unexpectedly validated") }
	if err := (AutomationValue{Kind: VariantI4, ByRef: true, ReferenceID: "wrong-kind", Referent: &AutomationValue{Kind: VariantI2, Int64: 1}}).Validate(); err == nil { t.Fatal("mismatched VT_BYREF referent unexpectedly validated") }
	if err := (AutomationValue{Kind: VariantR8, Float64: math.Inf(1)}).Validate(); err == nil { t.Fatal("infinite R8 unexpectedly validated") }
}


func TestAutomationArrayElementKindValidation(t *testing.T) {
	homogeneous := AutomationValue{
		Kind: VariantArray, ElementKind: VariantI2,
		Bounds: []ArrayBound{{LowerBound: 0, Length: 2}},
		Elements: []AutomationValue{{Kind: VariantI2, Int64: 10}, {Kind: VariantI2, Int64: 20}},
	}
	if err := homogeneous.Validate(); err != nil { t.Fatalf("homogeneous typed array rejected: %v", err) }
	mismatch := homogeneous
	mismatch.Elements = []AutomationValue{{Kind: VariantI2, Int64: 10}, {Kind: VariantBSTR, Text: "wrong"}}
	if err := mismatch.Validate(); err == nil { t.Fatal("homogeneous array with mismatched element type validated") }
	variantArray := AutomationValue{
		Kind: VariantArray, ElementKind: VariantVariant,
		Bounds: []ArrayBound{{LowerBound: 1, Length: 2}},
		Elements: []AutomationValue{{Kind: VariantI2, Int64: 1}, {Kind: VariantBSTR, Text: "two"}},
	}
	if err := variantArray.Validate(); err != nil { t.Fatalf("SAFEARRAY(VARIANT) rejected: %v", err) }
	missingKind := homogeneous
	missingKind.ElementKind = ""
	if err := missingKind.Validate(); err == nil { t.Fatal("array without element VARTYPE validated") }
}


func TestAutomationDateRejectsValuesOutsideOLECalendarRange(t *testing.T) {
	for _, value := range []float64{-657435, 2958467, math.NaN(), math.Inf(-1)} {
		if err := (AutomationValue{Kind: VariantDate, Float64: value}).Validate(); err == nil {
			t.Errorf("OLE DATE %v unexpectedly validated", value)
		}
	}
	for _, value := range []float64{-657434, 0, 46000.5, 2958466} {
		if err := (AutomationValue{Kind: VariantDate, Float64: value}).Validate(); err != nil {
			t.Errorf("OLE DATE %v unexpectedly rejected: %v", value, err)
		}
	}
}


func TestLibrarySnapshotRoundTripPreservesRawAutomationDescriptorFlags(t *testing.T) {
    external := Identity{GUID:"{RAW-FLAG-REF}", Version:"2", LCID:"1033"}
    library, err := ImportLibrary(LibraryDescriptor{
        Identity: Identity{GUID:"{RAW-FLAGS}", Version:"1", LCID:"0"},
        Name:"RawDescriptorFlags",
        References: []Identity{external},
        Variables: []VariableDescriptor{{
            Name:"Global", Type:"Long", Kind:VariableStatic,
            Flags:VarFlagReadOnly | VarFlagHidden | 0x8000,
        }},
        Types: []TypeDescriptor{{
            Name:"IFlags", Kind:KindInterface,
            Variables: []VariableDescriptor{{
                Name:"External", Type:"IExternal", TypeLibrary:&external,
                Kind:VariableDispatch, Flags:VarFlagSource | VarFlagRestricted | 0x4000,
            }},
            Members: []FunctionDescriptor{{
                Name:"Invoke", Kind:MemberMethod, InvokeKind:InvokeMethod,
                FunctionFlags:FuncFlagHidden | FuncFlagBindable | 0x8000,
                Parameters: []ParameterDescriptor{{
                    Name:"value", Type:"Long", Direction:DirectionInOut,
                    ByReference:true, ParamFlags:ParamFlagIn | ParamFlagOut |
                        ParamFlagOptional | ParamFlagHasDefault | 0x8000,
                    HasParamFlags:true, Optional:true, HasDefault:true, Default:int32(17),
                }},
            }},
        }},
    })
    if err != nil { t.Fatalf("ImportLibrary: %v", err) }

    encoded, err := MarshalLibrary(library)
    if err != nil { t.Fatalf("MarshalLibrary: %v", err) }
    restored, err := UnmarshalLibrary(encoded)
    if err != nil { t.Fatalf("UnmarshalLibrary: %v", err) }
    if !reflect.DeepEqual(library, restored) {
        t.Fatalf("raw descriptor flags changed during snapshot round trip:\nbefore: %#v\nafter: %#v", library, restored)
    }

    global, _ := restored.FindVariable("Global")
    if !global.IsReadOnly() || !global.IsHidden() || !global.HasFlag(0x8000) {
        t.Fatalf("global VARFLAGS semantics/raw bits lost: %#v", global)
    }
    typ, _ := restored.FindType("IFlags")
    field, _ := typ.FindVariable("External")
    if !field.IsSource() || !field.IsRestricted() || !field.HasFlag(0x4000) {
        t.Fatalf("type-level VARFLAGS semantics/raw bits lost: %#v", field)
    }
    member, _ := typ.FindMember("Invoke")
    parameter := member.Parameters[0]
    if member.FunctionFlags != FuncFlagHidden|FuncFlagBindable|0x8000 ||
        parameter.ParamFlags != ParamFlagIn|ParamFlagOut|ParamFlagOptional|ParamFlagHasDefault|0x8000 ||
        !parameter.HasParamFlags || !parameter.ByReference || !parameter.HasDefault ||
        parameter.Default != int32(17) {
        t.Fatalf("FUNCDESC/PARAMDESC raw metadata lost: member=%#v parameter=%#v", member, parameter)
    }
}


func TestPropertyAccessorFamilySnapshotRoundTripAndLookup(t *testing.T) {
    library, err := ImportLibrary(LibraryDescriptor{
        Identity: Identity{GUID:"{PROPERTY-ROUNDTRIP}", Version:"1.0", LCID:"0"},
        Name:"PropertyRoundTrip",
        Types: []TypeDescriptor{{
            Name:"IWidget", Kind:KindDispatch, GUID:"{I-WIDGET}",
            Members: []FunctionDescriptor{
                {
                    Name:"Item", Kind:MemberProperty, InvokeKind:InvokePropertyGet,
                    DISPID:42, HasDISPID:true, ReturnType:"Variant", DefaultMember:true,
                    FunctionFlags:FuncFlagHidden, OptionalParameterCount:1,
                    Parameters: []ParameterDescriptor{{
                        Name:"row", Type:"Long", Direction:DirectionIn,
                        ParamFlags:ParamFlagIn|ParamFlagOptional|ParamFlagHasDefault,
                        HasParamFlags:true, Optional:true, HasDefault:true, Default:int16(2),
                    }},
                },
                {
                    Name:"Item", Kind:MemberProperty, InvokeKind:InvokePropertyPut,
                    DISPID:42, HasDISPID:true, DefaultMember:true,
                    Parameters: []ParameterDescriptor{
                        {
                            Name:"row", Type:"Long", Direction:DirectionIn,
                            ParamFlags:ParamFlagIn|ParamFlagOptional|ParamFlagHasDefault,
                            HasParamFlags:true, Optional:true, HasDefault:true, Default:int16(2),
                        },
                        {Name:"rhs", Type:"Variant", Direction:DirectionIn, ByReference:true},
                    },
                },
                {
                    Name:"Item", Kind:MemberProperty, InvokeKind:InvokePropertyPutRef,
                    DISPID:42, HasDISPID:true, DefaultMember:true,
                    Parameters: []ParameterDescriptor{
                        {
                            Name:"row", Type:"Long", Direction:DirectionIn,
                            ParamFlags:ParamFlagIn|ParamFlagOptional|ParamFlagHasDefault,
                            HasParamFlags:true, Optional:true, HasDefault:true, Default:int16(2),
                        },
                        {Name:"rhs", Type:"Object", Direction:DirectionIn, ByReference:true},
                    },
                },
            },
        }},
    })
    if err != nil { t.Fatalf("ImportLibrary: %v", err) }

    encoded, err := MarshalLibrary(library)
    if err != nil { t.Fatalf("MarshalLibrary: %v", err) }
    restored, err := UnmarshalLibrary(encoded)
    if err != nil { t.Fatalf("UnmarshalLibrary: %v", err) }
    if !reflect.DeepEqual(library, restored) {
        t.Fatalf("property accessor family changed during snapshot round trip:\nbefore: %#v\nafter: %#v", library, restored)
    }

    typ, ok := restored.FindType("IWidget")
    if !ok { t.Fatal("IWidget missing after round trip") }
    get, let, set := typ.FindPropertyAccessors("item")
    if get == nil || let == nil || set == nil {
        t.Fatalf("property accessors missing after round trip: get=%v let=%v set=%v", get, let, set)
    }
    if get.InvokeKind != InvokePropertyGet || let.InvokeKind != InvokePropertyPut ||
        set.InvokeKind != InvokePropertyPutRef {
        t.Fatalf("accessor kinds changed: %q %q %q", get.InvokeKind, let.InvokeKind, set.InvokeKind)
    }
    if get.DISPID != 42 || let.DISPID != 42 || set.DISPID != 42 ||
        !get.DefaultMember || !let.DefaultMember || !set.DefaultMember {
        t.Fatalf("shared dispatch/default metadata changed: %#v %#v %#v", get, let, set)
    }
    if got, ok := typ.FindDefaultMember(InvokePropertyGet); !ok || got != get {
        t.Fatalf("default Property Get lookup = %#v, %v", got, ok)
    }
    if !let.Parameters[0].HasDefault || let.Parameters[0].Default != int16(2) ||
        !let.Parameters[0].Optional || !let.Parameters[0].HasParamFlags {
        t.Fatalf("setter index optional/default metadata lost: %#v", let.Parameters[0])
    }

    clone := restored.Clone()
    clonedType, _ := clone.FindType("IWidget")
    clonedGet, clonedLet, clonedSet := clonedType.FindPropertyAccessors("Item")
    if clonedGet == get || clonedLet == let || clonedSet == set {
        t.Fatal("clone accessor pointers unexpectedly alias original member slice")
    }
    clonedLet.Parameters[0].Default = int16(9)
    if let.Parameters[0].Default != int16(2) {
        t.Fatal("mutating cloned accessor changed original parameter default")
    }
}
