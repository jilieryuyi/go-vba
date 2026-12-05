//go:build windows && amd64

package runtime

import (
    "encoding/binary"
    "fmt"
    "math"
    "runtime"
    "sync"
    "syscall"
    "unsafe"
)

var (
    oleaut32Variant = syscall.NewLazyDLL("oleaut32.dll")
    procVariantClear = oleaut32Variant.NewProc("VariantClear")
)

// NativeAutomationVariantArg is an owned 64-bit Windows VARIANTARG buffer.
// The explicit uint64 alignment field places the VARIANT union at offset 8.
// This first implementation deliberately supports only portable scalar types
// and BSTR; arrays and interface pointers require separate ownership rules.
type NativeAutomationVariantArg struct {
    mu sync.Mutex
    vt uint16
    reserved [3]uint16
    alignment uint64
    payload [8]byte
    initialized bool
}

// BuildNativeAutomationVariantArg converts a validated portable value into
// an owned native VARIANTARG. BSTR ownership transfers to VariantClear.
func BuildNativeAutomationVariantArg(value AutomationValue, scope *AutomationResourceScope) (*NativeAutomationVariantArg, error) {
    if scope == nil { return nil, fmt.Errorf("nil Automation resource scope") }
    if err := value.Validate(); err != nil { return nil, err }
    if value.VARTYPE&AutomationVTByRef != 0 || value.VARTYPE&AutomationVTArray != 0 || value.VARTYPE == AutomationVTDispatch || value.VARTYPE == AutomationVTDecimal {
        return nil, fmt.Errorf("native VARIANTARG marshalling does not yet support VARTYPE %#x", value.VARTYPE)
    }
    result := &NativeAutomationVariantArg{vt: uint16(value.VARTYPE), initialized: true}
    switch value.VARTYPE {
    case AutomationVTEmpty, AutomationVTNull:
    case AutomationVTError, AutomationVTI4:
        binary.LittleEndian.PutUint32(result.payload[:4], uint32(value.Value.(int32)))
    case AutomationVTBool:
        var raw uint16
        if value.Value.(bool) { raw = 0xffff }
        binary.LittleEndian.PutUint16(result.payload[:2], raw)
    case AutomationVTUI1:
        result.payload[0] = value.Value.(uint8)
    case AutomationVTI2:
        binary.LittleEndian.PutUint16(result.payload[:2], uint16(value.Value.(int16)))
    case AutomationVTI8, AutomationVTCurrency:
        binary.LittleEndian.PutUint64(result.payload[:], uint64(value.Value.(int64)))
    case AutomationVTR4:
        binary.LittleEndian.PutUint32(result.payload[:4], math.Float32bits(value.Value.(float32)))
    case AutomationVTR8:
        binary.LittleEndian.PutUint64(result.payload[:], math.Float64bits(value.Value.(float64)))
    case AutomationVTDate:
        date, err := automationTimeToOLEDate(value.Value.(time.Time))
        if err != nil { return nil, err }
        binary.LittleEndian.PutUint64(result.payload[:], math.Float64bits(date))
    case AutomationVTBSTR:
        bstr, err := AutomationValueToBSTR(value)
        if err != nil { return nil, err }
        native, err := AllocNativeAutomationBSTR(bstr)
        if err != nil { return nil, err }
        binary.LittleEndian.PutUint64(result.payload[:], uint64(native.Pointer()))
        if err := native.Disown(); err != nil { _ = native.Close(); return nil, err }
    default:
        return nil, fmt.Errorf("native VARIANTARG marshalling does not support VARTYPE %#x", value.VARTYPE)
    }
    if _, err := scope.Own(result.Clear); err != nil { _ = result.Clear(); return nil, err }
    return result, nil
}

// Pointer returns the address passed as a VARIANTARG to a synchronous COM call.
// The value must remain owned by its resource scope until the call returns.
func (value *NativeAutomationVariantArg) Pointer() uintptr {
    if value == nil { return 0 }
    return uintptr(unsafe.Pointer(value))
}

// VARTYPE returns the current native VARTYPE.
func (value *NativeAutomationVariantArg) VARTYPE() uint16 {
    if value == nil { return 0 }
    value.mu.Lock(); defer value.mu.Unlock()
    return value.vt
}

// Clear invokes VariantClear exactly once. It releases native BSTR payloads.
func (value *NativeAutomationVariantArg) Clear() error {
    if value == nil { return nil }
    value.mu.Lock()
    if !value.initialized { value.mu.Unlock(); return nil }
    value.initialized = false
    value.mu.Unlock()
    if err := procVariantClear.Find(); err != nil { return err }
    hr, _, _ := procVariantClear.Call(uintptr(unsafe.Pointer(value)))
    runtime.KeepAlive(value)
    if int32(hr) < 0 { return fmt.Errorf("VariantClear failed with HRESULT %#x", uint32(hr)) }
    return nil
}

// NativeAutomationVariantArgSize reports the ABI size for Windows/amd64.
func NativeAutomationVariantArgSize() uintptr { return unsafe.Sizeof(NativeAutomationVariantArg{}) }
