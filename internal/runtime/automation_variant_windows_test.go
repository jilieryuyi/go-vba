//go:build windows && amd64

package runtime

import (
    "encoding/binary"
    "math"
    "testing"
    "unsafe"
)

func TestNativeAutomationVariantArgABIShape(t *testing.T) {
    if got := NativeAutomationVariantArgSize(); got != 24 { t.Fatalf("VARIANTARG size = %d, want 24", got) }
    if got := unsafe.Offsetof(nativeVARIANTARGLayout{}.payload); got != 16 { t.Fatalf("union payload offset = %d, want 16-byte payload field after alignment slot?", got) }
}

func TestBuildNativeAutomationVariantArgScalarPayloads(t *testing.T) {
    cases := []struct { name string; value AutomationValue; wantType uint16; check func([]byte) bool }{
        {"i4", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(-123)}, uint16(AutomationVTI4), func(b []byte) bool { return int32(binary.LittleEndian.Uint32(b[:4])) == -123 }},
        {"bool", AutomationValue{VARTYPE: AutomationVTBool, Value: true}, uint16(AutomationVTBool), func(b []byte) bool { return binary.LittleEndian.Uint16(b[:2]) == 0xffff }},
        {"r8", AutomationValue{VARTYPE: AutomationVTR8, Value: float64(3.25)}, uint16(AutomationVTR8), func(b []byte) bool { return math.Float64frombits(binary.LittleEndian.Uint64(b[:])) == 3.25 }},
    }
    for _, test := range cases { t.Run(test.name, func(t *testing.T) {
        var scope AutomationResourceScope
        value, err := BuildNativeAutomationVariantArg(test.value, &scope)
        if err != nil { t.Fatal(err) }
        if value.VARTYPE() != test.wantType { t.Fatalf("VARTYPE = %#x, want %#x", value.VARTYPE(), test.wantType) }
        if !test.check(value.layout.payload[:]) { t.Fatalf("unexpected native payload: %x", value.layout.payload) }
        if err := scope.Close(); err != nil { t.Fatal(err) }
    }) }
}

func TestBuildNativeAutomationVariantArgTransfersBSTRToVariantClear(t *testing.T) {
    var scope AutomationResourceScope
    value, err := BuildNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "A\x00中🙂Z"}, &scope)
    if err != nil { t.Fatal(err) }
    pointer := uintptr(binary.LittleEndian.Uint64(value.layout.payload[:]))
    if pointer == 0 { t.Fatal("BSTR pointer is NULL") }
    length, _, _ := procSysStringLen.Call(pointer)
    if length != uintptr(NewAutomationBSTR("A\x00中🙂Z").Len()) { t.Fatalf("BSTR length = %d", length) }
    if err := scope.Close(); err != nil { t.Fatal(err) }
    if value.VARTYPE() != uint16(AutomationVTEmpty) { t.Fatalf("VariantClear left VARTYPE %#x", value.VARTYPE()) }
}

func TestBuildNativeAutomationVariantArgRejectsUnsupportedPayloadKinds(t *testing.T) {
    cases := []AutomationValue{
        {VARTYPE: AutomationVTArray | AutomationVTVariant, Value: []AutomationValue{}},
        {VARTYPE: AutomationVTDispatch, Value: nil},
        {VARTYPE: AutomationVTDecimal, Value: "1/2"},
    }
    for _, value := range cases {
        var scope AutomationResourceScope
        if _, err := BuildNativeAutomationVariantArg(value, &scope); err == nil { t.Fatalf("unsupported VARTYPE %#x accepted", value.VARTYPE) }
    }
}
