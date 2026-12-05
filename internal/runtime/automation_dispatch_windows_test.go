//go:build windows && amd64

package runtime

import (
    "testing"
    "unsafe"
)

func TestNativeDISPPARAMSABISizeAndOffsets(t *testing.T) {
    if got := NativeAutomationDISPPARAMSSize(); got != 24 { t.Fatalf("DISPPARAMS size = %d, want 24", got) }
    if got := unsafe.Offsetof(nativeDISPPARAMSLayout{}.rgdispidNamedArgs); got != 8 { t.Fatalf("named DISPID pointer offset = %d, want 8", got) }
    if got := unsafe.Offsetof(nativeDISPPARAMSLayout{}.cArgs); got != 16 { t.Fatalf("cArgs offset = %d, want 16", got) }
    if got := unsafe.Offsetof(nativeDISPPARAMSLayout{}.cNamedArgs); got != 20 { t.Fatalf("cNamedArgs offset = %d, want 20", got) }
}

func TestBuildNativeDISPPARAMSUsesCOMArgumentOrderAndNamedIDs(t *testing.T) {
    call := AutomationInvokeCall{
        Parameters: AutomationDispatchParameters{
            Arguments: []DispatchArgument{
                {Name: "value", Value: Long(9)},
                {Name: "named", Value: String("named-value")},
                {Name: "optional", Missing: true},
            },
            NamedDISPIDs: []int32{-3, 17},
        },
    }
    var scope AutomationResourceScope
    native, err := BuildNativeAutomationDispatchParameters(call, &scope)
    if err != nil { t.Fatal(err) }
    if native.layout.cArgs != 3 || native.layout.cNamedArgs != 2 { t.Fatalf("counts = (%d, %d)", native.layout.cArgs, native.layout.cNamedArgs) }
    if native.layout.rgvarg != native.arguments.Pointer() { t.Fatal("rgvarg pointer does not reference contiguous argument buffer") }
    if native.layout.rgdispidNamedArgs == 0 { t.Fatal("named DISPID pointer is NULL") }
    if native.namedDISPIDs[0] != -3 || native.namedDISPIDs[1] != 17 { t.Fatalf("named DISPIDs = %v", native.namedDISPIDs) }
    if native.arguments.layouts[0].vt != uint16(AutomationVTI4) || native.arguments.layouts[1].vt != uint16(AutomationVTBSTR) || native.arguments.layouts[2].vt != uint16(AutomationVTError) {
        t.Fatalf("unexpected rgvarg VARTYPE order: %#v", native.arguments.layouts)
    }
    if native.arguments.layouts[2].unionBytes()[0] == 0 { t.Fatal("Missing argument was not encoded as VT_ERROR") }
    if native.Pointer() == 0 { t.Fatal("DISPPARAMS pointer is NULL") }
    native.KeepAlive()
    if err := scope.Close(); err != nil { t.Fatal(err) }
}

func TestBuildNativeDISPPARAMSRejectsByRefUntilNativeCellSupport(t *testing.T) {
    call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
        Arguments: []DispatchArgument{{Name: "ref", ByReference: true, Value: Long(1)}},
    }}
    var scope AutomationResourceScope
    if _, err := BuildNativeAutomationDispatchParameters(call, &scope); err == nil { t.Fatal("native DISPPARAMS unexpectedly accepted unimplemented ByRef argument") }
}

func TestBuildNativeDISPPARAMSRejectsNamedCountMismatch(t *testing.T) {
    call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
        Arguments: []DispatchArgument{{Value: Long(1)}},
        NamedDISPIDs: []int32{1, 2},
    }}
    var scope AutomationResourceScope
    if _, err := BuildNativeAutomationDispatchParameters(call, &scope); err == nil { t.Fatal("named DISPID count mismatch unexpectedly accepted") }
}
