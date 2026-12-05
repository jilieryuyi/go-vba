//go:build windows && amd64

package runtime

import (
    "fmt"
    "runtime"
    "unsafe"
)

// nativeDISPPARAMSLayout matches the Windows/amd64 DISPPARAMS structure.
type nativeDISPPARAMSLayout struct {
    rgvarg uintptr
    rgdispidNamedArgs uintptr
    cArgs uint32
    cNamedArgs uint32
}

// NativeAutomationDispatchParameters owns the native DISPPARAMS descriptor,
// its contiguous VARIANTARG array, and the named-DISPID backing storage.
type NativeAutomationDispatchParameters struct {
    layout nativeDISPPARAMSLayout
    arguments *NativeAutomationVariantArgBuffer
    namedDISPIDs []int32
}

// BuildNativeAutomationDispatchParameters converts the portable Invoke call
// into native DISPPARAMS. The argument order must already be the COM rgvarg
// order produced by BuildAutomationInvokeCall. ByRef arguments are rejected
// until native pointer-cell marshalling is implemented.
func BuildNativeAutomationDispatchParameters(call AutomationInvokeCall, scope *AutomationResourceScope) (*NativeAutomationDispatchParameters, error) {
    if scope == nil { return nil, fmt.Errorf("nil Automation resource scope") }
    if uint64(len(call.Parameters.Arguments)) > uint64(^uint32(0)) || uint64(len(call.Parameters.NamedDISPIDs)) > uint64(^uint32(0)) {
        return nil, fmt.Errorf("DISPPARAMS argument count exceeds UINT limit")
    }
    if len(call.Parameters.NamedDISPIDs) > len(call.Parameters.Arguments) {
        return nil, fmt.Errorf("DISPPARAMS has %d named DISPIDs for %d arguments", len(call.Parameters.NamedDISPIDs), len(call.Parameters.Arguments))
    }
    values := make([]AutomationValue, len(call.Parameters.Arguments))
    for i, argument := range call.Parameters.Arguments {
        if argument.ByReference { return nil, fmt.Errorf("native DISPPARAMS argument %d is ByRef; native reference cells are not implemented", i) }
        variant := argument.Value
        if argument.Missing { variant = Missing() }
        encoded, err := VariantToAutomationValue(variant)
        if err != nil { return nil, fmt.Errorf("encode DISPPARAMS argument %d: %w", i, err) }
        values[i] = encoded
    }
    buffer, err := BuildNativeAutomationVariantArgBuffer(values, scope)
    if err != nil { return nil, err }
    result := &NativeAutomationDispatchParameters{
        arguments: buffer,
        namedDISPIDs: append([]int32(nil), call.Parameters.NamedDISPIDs...),
    }
    if buffer.Len() > 0 { result.layout.rgvarg = buffer.Pointer() }
    if len(result.namedDISPIDs) > 0 { result.layout.rgdispidNamedArgs = uintptr(unsafe.Pointer(&result.namedDISPIDs[0])) }
    result.layout.cArgs = uint32(buffer.Len())
    result.layout.cNamedArgs = uint32(len(result.namedDISPIDs))
    return result, nil
}

// Pointer returns the address passed as DISPPARAMS to IDispatch::Invoke.
// Keep this wrapper alive until Invoke returns.
func (value *NativeAutomationDispatchParameters) Pointer() uintptr {
    if value == nil { return 0 }
    return uintptr(unsafe.Pointer(&value.layout))
}

// KeepAlive pins all Go backing objects through the end of a synchronous COM call.
func (value *NativeAutomationDispatchParameters) KeepAlive() {
    if value == nil { return }
    runtime.KeepAlive(value.namedDISPIDs)
    runtime.KeepAlive(value.arguments)
    runtime.KeepAlive(value)
}

// NativeAutomationDISPPARAMSSize reports the Windows/amd64 ABI size.
func NativeAutomationDISPPARAMSSize() uintptr { return unsafe.Sizeof(nativeDISPPARAMSLayout{}) }
