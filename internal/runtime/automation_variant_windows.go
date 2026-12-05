//go:build windows && amd64

package runtime

import (
    "encoding/binary"
    "fmt"
    "math"
    "runtime"
    "sync"
    "time"
    "syscall"
    "unsafe"
)

var (
    oleaut32Variant = syscall.NewLazyDLL("oleaut32.dll")
    procVariantClear = oleaut32Variant.NewProc("VariantClear")
)

// nativeVARIANTARGLayout matches the 24-byte Windows/amd64 VARIANT ABI.
// The uint64 field guarantees 8-byte alignment for the union at offset 8.
type nativeVARIANTARGLayout struct {
    vt uint16
    reserved [3]uint16
    alignment uint64
    unionTail [8]byte
}

// NativeAutomationVariantArg owns one native Windows/amd64 VARIANTARG.
// The layout is the first field so Pointer addresses the ABI structure, not
// the Go synchronization metadata. Only scalars and BSTR are currently supported.
func (value *nativeVARIANTARGLayout) unionBytes() []byte {\n    return unsafe.Slice((*byte)(unsafe.Pointer(&value.alignment)), 16)\n}\n\ntype NativeAutomationVariantArg struct {
    layout nativeVARIANTARGLayout
    mu sync.Mutex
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
    result := &NativeAutomationVariantArg{layout: nativeVARIANTARGLayout{vt: uint16(value.VARTYPE)}, initialized: true}
    switch value.VARTYPE {
    case AutomationVTEmpty, AutomationVTNull:
    case AutomationVTError, AutomationVTI4:
        binary.LittleEndian.PutUint32(result.layout.unionBytes()[:4], uint32(value.Value.(int32)))
    case AutomationVTBool:
        var raw uint16
        if value.Value.(bool) { raw = 0xffff }
        binary.LittleEndian.PutUint16(result.layout.unionBytes()[:2], raw)
    case AutomationVTUI1:
        result.layout.unionBytes()[0] = value.Value.(uint8)
    case AutomationVTI2:
        binary.LittleEndian.PutUint16(result.layout.unionBytes()[:2], uint16(value.Value.(int16)))
    case AutomationVTI8, AutomationVTCurrency:
        binary.LittleEndian.PutUint64(result.layout.unionBytes()[:], uint64(value.Value.(int64)))
    case AutomationVTR4:
        binary.LittleEndian.PutUint32(result.layout.unionBytes()[:4], math.Float32bits(value.Value.(float32)))
    case AutomationVTR8:
        binary.LittleEndian.PutUint64(result.layout.unionBytes()[:], math.Float64bits(value.Value.(float64)))
    case AutomationVTDate:
        date, err := automationTimeToOLEDate(value.Value.(time.Time))
        if err != nil { return nil, err }
        binary.LittleEndian.PutUint64(result.layout.unionBytes()[:], math.Float64bits(date))
    case AutomationVTBSTR:
        bstr, err := AutomationValueToBSTR(value)
        if err != nil { return nil, err }
        native, err := AllocNativeAutomationBSTR(bstr)
        if err != nil { return nil, err }
        ptr, err := native.TransferToVariant()
        if err != nil { _ = native.Close(); return nil, err }
        binary.LittleEndian.PutUint64(result.layout.unionBytes()[:], uint64(ptr))
    default:
        return nil, fmt.Errorf("native VARIANTARG marshalling does not support VARTYPE %#x", value.VARTYPE)
    }
    if _, err := scope.Own(result.Clear); err != nil { _ = result.Clear(); return nil, err }
    return result, nil
}

// Pointer returns the ABI address for a synchronous native call. Keep the
// value owned by its resource scope until the call has completely returned.
func (value *NativeAutomationVariantArg) Pointer() uintptr {
    if value == nil { return 0 }
    return uintptr(unsafe.Pointer(&value.layout))
}

// VARTYPE returns the native VARTYPE.
func (value *NativeAutomationVariantArg) VARTYPE() uint16 {
    if value == nil { return 0 }
    value.mu.Lock(); defer value.mu.Unlock()
    return value.layout.vt
}

// Clear invokes VariantClear exactly once and releases owned BSTR payloads.
func (value *NativeAutomationVariantArg) Clear() error {
    if value == nil { return nil }
    value.mu.Lock()
    if !value.initialized { value.mu.Unlock(); return nil }
    value.initialized = false
    value.mu.Unlock()
    if err := procVariantClear.Find(); err != nil { return err }
    hr, _, _ := procVariantClear.Call(uintptr(unsafe.Pointer(&value.layout)))
    runtime.KeepAlive(value)
    if int32(hr) < 0 { return fmt.Errorf("VariantClear failed with HRESULT %#x", uint32(hr)) }
    return nil
}

// NativeAutomationVariantArgSize reports the Windows/amd64 VARIANT ABI size.
func NativeAutomationVariantArgSize() uintptr { return unsafe.Sizeof(nativeVARIANTARGLayout{}) }

// automationTimeToOLEDate converts a wall-clock timestamp to an OLE DATE.
// Dates before the OLE epoch are rejected until negative DATE semantics are
// covered by dedicated compatibility tests.
func automationTimeToOLEDate(value time.Time) (float64, error) {
    year, month, day := value.Date()
    epoch := time.Date(1899, time.December, 30, 0, 0, 0, 0, value.Location())
    date := time.Date(year, month, day, 0, 0, 0, 0, value.Location())
    if date.Before(epoch) { return 0, fmt.Errorf("OLE DATE before 1899-12-30 is not yet supported") }
    days := date.Sub(epoch).Hours() / 24
    fraction := float64(value.Hour()*3600+value.Minute()*60+value.Second())/86400 + float64(value.Nanosecond())/86400e9
    return days + fraction, nil
}
