//go:build windows && amd64

package runtime

import (
    "encoding/binary"
    "errors"
    "fmt"
    "math"
    "runtime"
    "syscall"
    "time"
    "unicode/utf16"
    "unsafe"
)

const automationLocaleUserDefault uint32 = 0x0400

// nativeEXCEPINFOLayout matches EXCEPINFO on Windows/amd64.
type nativeEXCEPINFOLayout struct {
    wCode uint16
    wReserved uint16
    bstrSource uintptr
    bstrDescription uintptr
    bstrHelpFile uintptr
    dwHelpContext uint32
    pvReserved uintptr
    pfnDeferredFillIn uintptr
    scode int32
}

// InvokeNativeAutomationDispatch performs one synchronous IDispatch::Invoke.
// The caller owns the COM reference and must initialize the correct apartment.
// The supplied resource scope must remain open until the returned Variant has
// been copied and all call resources have been released.
func InvokeNativeAutomationDispatch(dispatch uintptr, call AutomationInvokeCall, scope *AutomationResourceScope) (Variant, error) {
    if dispatch == 0 { return Variant{}, fmt.Errorf("IDispatch pointer is NULL") }
    if scope == nil { return Variant{}, fmt.Errorf("nil Automation resource scope") }
    parameters, err := BuildNativeAutomationDispatchParameters(call, scope)
    if err != nil { return Variant{}, err }
    result := &NativeAutomationVariantArg{initialized: true}
    if _, err := scope.Own(result.Clear); err != nil { _ = result.Clear(); return Variant{}, err }
    var exception nativeEXCEPINFOLayout
    var argumentError uint32
    var iidNull [16]byte
    vtable := *(*uintptr)(unsafe.Pointer(dispatch))
    if vtable == 0 { return Variant{}, fmt.Errorf("IDispatch vtable pointer is NULL") }
    invoke := *(*uintptr)(unsafe.Pointer(vtable + 6*unsafe.Sizeof(uintptr(0))))
    if invoke == 0 { return Variant{}, fmt.Errorf("IDispatch::Invoke vtable entry is NULL") }
    lcid := call.LCID
    if !call.HasLCID { lcid = automationLocaleUserDefault }
    hr, _, _ := syscall.SyscallN(invoke,
        dispatch,
        uintptr(uint32(call.DISPID)),
        uintptr(unsafe.Pointer(&iidNull[0])),
        uintptr(lcid),
        uintptr(call.Flags),
        parameters.Pointer(),
        result.Pointer(),
        uintptr(unsafe.Pointer(&exception)),
        uintptr(unsafe.Pointer(&argumentError)),
    )
    runtime.KeepAlive(parameters)
    parameters.KeepAlive()
    runtime.KeepAlive(result)
    runtime.KeepAlive(&exception)
    runtime.KeepAlive(&argumentError)
    runtime.KeepAlive(iidNull)
    runtime.KeepAlive(dispatch)
    fillErr := completeNativeEXCEPINFO(&exception)
    if int32(uint32(hr)) < 0 {
        info, copyErr := copyNativeEXCEPINFO(&exception)
        cleanupErr := clearNativeEXCEPINFO(&exception)
        invokeErr := NewAutomationExceptionError(int32(uint32(hr)), info)
        combined := errors.Join(invokeErr, fillErr, copyErr, cleanupErr)
        hresult := uint32(hr)
        if hresult == 0x80020005 || hresult == 0x80020004 {
            return Variant{}, fmt.Errorf("IDispatch::Invoke failed at argument index %d: %w", argumentError, combined)
        }
        return Variant{}, combined
    }
    if fillErr != nil {
        _ = clearNativeEXCEPINFO(&exception)
        return Variant{}, fmt.Errorf("complete successful Invoke EXCEPINFO: %w", fillErr)
    }
    if err := clearNativeEXCEPINFO(&exception); err != nil { return Variant{}, fmt.Errorf("clear successful Invoke EXCEPINFO: %w", err) }
    value, err := automationValueFromNativeVariant(&result.layout)
    if err != nil { return Variant{}, fmt.Errorf("decode IDispatch::Invoke result: %w", err) }
    converted, err := AutomationValueToVariant(value)
    if err != nil { return Variant{}, fmt.Errorf("convert IDispatch::Invoke result: %w", err) }
    return converted, nil
}

func automationValueFromNativeVariant(layout *nativeVARIANTARGLayout) (AutomationValue, error) {
    if layout == nil { return AutomationValue{}, fmt.Errorf("nil native VARIANT result") }
    union := layout.unionBytes()
    value := AutomationValue{VARTYPE: AutomationVARTYPE(layout.vt)}
    switch value.VARTYPE {
    case AutomationVTEmpty, AutomationVTNull:
    case AutomationVTError, AutomationVTI4:
        value.Value = int32(binary.LittleEndian.Uint32(union[:4]))
    case AutomationVTBool:
        raw := int16(binary.LittleEndian.Uint16(union[:2]))
        value.Value = raw != 0
    case AutomationVTUI1:
        value.Value = union[0]
    case AutomationVTI2:
        value.Value = int16(binary.LittleEndian.Uint16(union[:2]))
    case AutomationVTI8, AutomationVTCurrency:
        value.Value = int64(binary.LittleEndian.Uint64(union))
    case AutomationVTR4:
        value.Value = math.Float32frombits(binary.LittleEndian.Uint32(union[:4]))
    case AutomationVTR8:
        value.Value = math.Float64frombits(binary.LittleEndian.Uint64(union))
    case AutomationVTDate:
        date := math.Float64frombits(binary.LittleEndian.Uint64(union))
        converted, err := oleDateToAutomationTime(date)
        if err != nil { return AutomationValue{}, err }
        value.Value = converted
    case AutomationVTBSTR:
        text, err := copyNativeBSTR(uintptr(binary.LittleEndian.Uint64(union)))
        if err != nil { return AutomationValue{}, err }
        value.Value = text
    default:
        return AutomationValue{}, fmt.Errorf("native Invoke result VARTYPE %#x is not yet supported", value.VARTYPE)
    }
    if err := value.Validate(); err != nil { return AutomationValue{}, err }
    return value, nil
}

func copyNativeBSTR(pointer uintptr) (string, error) {
    if pointer == 0 { return "", nil }
    length, _, _ := procSysStringLen.Call(pointer)
    if uint64(length) > uint64(^uint(0)>>1) { return "", fmt.Errorf("native BSTR length %d exceeds platform int limit", length) }
    if length == 0 { return "", nil }
    units := unsafe.Slice((*uint16)(unsafe.Pointer(pointer)), int(length))
    return string(utf16.Decode(units)), nil
}

func copyNativeEXCEPINFO(value *nativeEXCEPINFOLayout) (*AutomationExceptionInfo, error) {
    if value == nil { return nil, nil }
    source, sourceErr := copyNativeBSTR(value.bstrSource)
    description, descriptionErr := copyNativeBSTR(value.bstrDescription)
    helpFile, helpErr := copyNativeBSTR(value.bstrHelpFile)
    if sourceErr != nil || descriptionErr != nil || helpErr != nil {
        return nil, errors.Join(sourceErr, descriptionErr, helpErr)
    }
    return &AutomationExceptionInfo{
        Code: value.wCode,
        Source: source,
        Description: description,
        HelpFile: helpFile,
        HelpContext: value.dwHelpContext,
        SCODE: value.scode,
    }, nil
}

func clearNativeEXCEPINFO(value *nativeEXCEPINFOLayout) error {
    if value == nil { return nil }
    var result error
    for _, pointer := range []uintptr{value.bstrHelpFile, value.bstrDescription, value.bstrSource} {
        if pointer == 0 { continue }
        if err := procSysFreeString.Find(); err != nil { result = errors.Join(result, err); continue }
        procSysFreeString.Call(pointer)
    }
    value.bstrSource = 0
    value.bstrDescription = 0
    value.bstrHelpFile = 0
    return result
}

func oleDateToAutomationTime(value float64) (time.Time, error) {
    if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 { return time.Time{}, fmt.Errorf("OLE DATE value %v is not supported", value) }
    epoch := time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)
    nanos := value * float64(24*time.Hour)
    if nanos > float64(math.MaxInt64) { return time.Time{}, fmt.Errorf("OLE DATE value %v exceeds time range", value) }
    return epoch.Add(time.Duration(math.Round(nanos))), nil
}

func completeNativeEXCEPINFO(value *nativeEXCEPINFOLayout) error {
    if value == nil || value.pfnDeferredFillIn == 0 {
        return nil
    }
    callback := value.pfnDeferredFillIn
    value.pfnDeferredFillIn = 0
    hr, _, _ := syscall.SyscallN(callback, uintptr(unsafe.Pointer(value)))
    runtime.KeepAlive(value)
    if int32(uint32(hr)) < 0 {
        return fmt.Errorf("EXCEPINFO deferred fill-in failed with HRESULT %#x", uint32(hr))
    }
    return nil
}
