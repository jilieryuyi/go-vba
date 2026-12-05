//go:build windows && amd64

package runtime

import (
    "encoding/binary"
    "math"
    "testing"
    "time"
    "unsafe"
)

func TestNativeEXCEPINFOABISizeAndOffsets(t *testing.T) {
    if got := unsafe.Sizeof(nativeEXCEPINFOLayout{}); got != 64 { t.Fatalf("EXCEPINFO size = %d, want 64", got) }
    if got := unsafe.Offsetof(nativeEXCEPINFOLayout{}.bstrSource); got != 8 { t.Fatalf("bstrSource offset = %d, want 8", got) }
    if got := unsafe.Offsetof(nativeEXCEPINFOLayout{}.dwHelpContext); got != 32 { t.Fatalf("dwHelpContext offset = %d, want 32", got) }
    if got := unsafe.Offsetof(nativeEXCEPINFOLayout{}.scode); got != 56 { t.Fatalf("scode offset = %d, want 56", got) }
}

func TestAutomationValueFromNativeVariantScalars(t *testing.T) {
    cases := []struct { name string; vt AutomationVARTYPE; payload func([]byte); check func(AutomationValue) bool }{
        {"i4", AutomationVTI4, func(b []byte) { binary.LittleEndian.PutUint32(b, uint32(int32(-37))) }, func(v AutomationValue) bool { return v.Value.(int32) == -37 }},
        {"bool", AutomationVTBool, func(b []byte) { binary.LittleEndian.PutUint16(b, 0xffff) }, func(v AutomationValue) bool { return v.Value.(bool) }},
        {"r8", AutomationVTR8, func(b []byte) { binary.LittleEndian.PutUint64(b, math.Float64bits(2.5)) }, func(v AutomationValue) bool { return v.Value.(float64) == 2.5 }},
    }
    for _, test := range cases { t.Run(test.name, func(t *testing.T) {
        var layout nativeVARIANTARGLayout
        layout.vt = uint16(test.vt)
        test.payload(layout.unionBytes())
        got, err := automationValueFromNativeVariant(&layout)
        if err != nil { t.Fatal(err) }
        if !test.check(got) { t.Fatalf("decoded value = %#v", got) }
    }) }
}

func TestAutomationValueFromNativeVariantCopiesCountedBSTR(t *testing.T) {
    native, err := AllocNativeAutomationBSTR(NewAutomationBSTR("left\x00中🙂right"))
    if err != nil { t.Fatal(err) }
    pointer, err := native.TransferToVariant()
    if err != nil { t.Fatal(err) }
    var layout nativeVARIANTARGLayout
    layout.vt = uint16(AutomationVTBSTR)
    binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(pointer))
    got, err := automationValueFromNativeVariant(&layout)
    if err != nil { t.Fatal(err) }
    if got.Value.(string) != "left\x00中🙂right" { t.Fatalf("BSTR = %q", got.Value) }
    if err := (&NativeAutomationVariantArg{layout: layout, initialized: true}).Clear(); err != nil { t.Fatal(err) }
}

func TestCopyAndClearNativeEXCEPINFO(t *testing.T) {
    allocate := func(value string) uintptr {
        native, err := AllocNativeAutomationBSTR(NewAutomationBSTR(value))
        if err != nil { t.Fatal(err) }
        pointer, err := native.TransferToVariant()
        if err != nil { t.Fatal(err) }
        return pointer
    }
    native := nativeEXCEPINFOLayout{
        wCode: 91,
        bstrSource: allocate("Excel.Application"),
        bstrDescription: allocate("failed\x00operation"),
        bstrHelpFile: allocate("excel.chm"),
        dwHelpContext: 77,
        scode: int32(0x800A0009),
    }
    copied, err := copyNativeEXCEPINFO(&native)
    if err != nil { t.Fatal(err) }
    if copied.Code != 91 || copied.Source != "Excel.Application" || copied.Description != "failed\x00operation" || copied.HelpFile != "excel.chm" || copied.HelpContext != 77 || copied.SCODE != int32(0x800A0009) {
        t.Fatalf("EXCEPINFO copy = %#v", copied)
    }
    if err := clearNativeEXCEPINFO(&native); err != nil { t.Fatal(err) }
    if native.bstrSource != 0 || native.bstrDescription != 0 || native.bstrHelpFile != 0 { t.Fatal("EXCEPINFO BSTR pointers were not cleared") }
}

func TestOLEDateRoundTripAfterEpoch(t *testing.T) {
    original := time.Date(2026, time.December, 5, 13, 14, 15, 123000000, time.UTC)
    encoded, err := automationTimeToOLEDate(original)
    if err != nil { t.Fatal(err) }
    decoded, err := oleDateToAutomationTime(encoded)
    if err != nil { t.Fatal(err) }
    if delta := decoded.Sub(original); delta < -time.Microsecond || delta > time.Microsecond { t.Fatalf("OLE DATE round trip delta = %s", delta) }
}
