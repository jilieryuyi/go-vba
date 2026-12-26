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

// nativeAutomationInvokeSyscallN is a narrow seam for deterministic lifetime tests.
var nativeAutomationInvokeSyscallN = syscall.SyscallN

type nativeEXCEPINFOLayout struct {
	wCode             uint16
	wReserved         uint16
	bstrSource        unsafe.Pointer
	bstrDescription   unsafe.Pointer
	bstrHelpFile      unsafe.Pointer
	dwHelpContext     uint32
	pvReserved        uintptr
	pfnDeferredFillIn uintptr
	scode             int32
}

// InvokeNativeAutomationDispatch synchronously calls IDispatch::Invoke. The caller owns the COM reference and apartment; scope owns temporary call resources.
// NativeAutomationInvokeResult preserves independent Invoke and ByRef outcomes.
// Value is meaningful only when the returned error is nil.
type NativeAutomationInvokeResult struct {
	Value Variant
	Invoke NativeAutomationInvokeStatus
	ByRef NativeAutomationByRefSyncStatus
	Resources AutomationResourceScopeStatus
}

// InvokeNativeAutomationDispatch retains the legacy return shape.
func InvokeNativeAutomationDispatch(dispatch uintptr, call AutomationInvokeCall, scope *AutomationResourceScope) (Variant, error) {
	result, err := invokeNativeAutomationDispatch(dispatch, call, scope, nil)
	return result, err
}

// InvokeNativeAutomationDispatchDetailed returns status snapshots even when
// Invoke or subsequent ByRef synchronization fails.
func InvokeNativeAutomationDispatchDetailed(dispatch uintptr, call AutomationInvokeCall, scope *AutomationResourceScope) (NativeAutomationInvokeResult, error) {
	var status NativeAutomationInvokeResult
	value, err := invokeNativeAutomationDispatch(dispatch, call, scope, &status)
	status.Value = value
	status.Resources = scope.Status()
	return status, err
}

func invokeNativeAutomationDispatch(dispatch uintptr, call AutomationInvokeCall, scope *AutomationResourceScope, report *NativeAutomationInvokeResult) (Variant, error) {
	if dispatch == 0 {
		return Variant{}, fmt.Errorf("IDispatch pointer is NULL")
	}
	if scope == nil {
		return Variant{}, fmt.Errorf("nil Automation resource scope")
	}
	releaseScope, err := scope.BeginUse()
	if err != nil {
		return Variant{}, fmt.Errorf("begin Automation scope use: %w", err)
	}
	defer releaseScope()
	parameters, err := BuildNativeAutomationDispatchParameters(call, scope)
	if err != nil {
		return Variant{}, err
	}
	if _, err := scope.Own(parameters.CloseTransactions); err != nil {
		return Variant{}, errors.Join(fmt.Errorf("register ByRef transaction cleanup: %w", err), parameters.CloseTransactions())
	}
	result := &NativeAutomationVariantArg{initialized: true}
	if err := ownNativeInvokeResult(scope, result); err != nil {
		return Variant{}, err
	}
	var exception nativeEXCEPINFOLayout
	if _, err := scope.Own(func() error { return clearNativeEXCEPINFO(&exception) }); err != nil {
		return Variant{}, err
	}
	var argumentError uint32
	var iidNull [16]byte
	vtable := *(*uintptr)(unsafe.Pointer(dispatch))
	if vtable == 0 {
		return Variant{}, fmt.Errorf("IDispatch vtable pointer is NULL")
	}
	invoke := *(*uintptr)(unsafe.Pointer(vtable + 6*unsafe.Sizeof(uintptr(0))))
	if invoke == 0 {
		return Variant{}, fmt.Errorf("IDispatch::Invoke vtable entry is NULL")
	}
	lcid := call.LCID
	if !call.HasLCID {
		lcid = automationLocaleUserDefault
	}
	hr, _, _ := nativeAutomationInvokeSyscallN(invoke,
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
	parameters.invokeAttempted = true
	parameters.invokeHRESULT = int32(uint32(hr))
	runtime.KeepAlive(parameters)
	parameters.KeepAlive()
	runtime.KeepAlive(result)
	runtime.KeepAlive(&exception)
	runtime.KeepAlive(&argumentError)
	runtime.KeepAlive(iidNull)
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(scope)
	if report != nil { report.Invoke = parameters.InvokeStatus() }
	byRefErr := parameters.syncByReferencesWithScopeLease(false)
	if report != nil { report.ByRef = parameters.ByRefStatus() }
	fillErr := completeNativeEXCEPINFOForHRESULT(uint32(hr), &exception)
	if int32(uint32(hr)) < 0 {
		info, copyErr := copyNativeEXCEPINFO(&exception)
		cleanupErr := clearNativeEXCEPINFO(&exception)
		exceptionInfo := AutomationExceptionInfo{InvokeHRESULT: int32(uint32(hr))}
		hresult := uint32(hr)
		// puArgErr is meaningful only for DISP_E_TYPEMISMATCH and
		// DISP_E_PARAMNOTFOUND. Its index addresses raw rgvarg order,
		// not the formal parameter order exposed by a type library.
		if hresult == 0x80020005 || hresult == 0x80020004 {
			exceptionInfo.ArgumentIndex = argumentError
			exceptionInfo.HasArgumentIndex = true
			var detailErr error
			exceptionInfo, detailErr = EnrichAutomationArgumentErrorInfo(exceptionInfo, call.Parameters)
			if detailErr == nil && exceptionInfo.ArgumentDetail != nil && exceptionInfo.ArgumentDetail.PropertyValue {
				// Native puArgErr reports the dedicated property-value slot by role;
				// retain the formal name in metadata but omit it in this diagnostic.
				exceptionInfo.ArgumentDetail.OmitParameterName = true
			}
			if detailErr != nil {
				fillErr = errors.Join(fillErr, detailErr)
			}
		}
		if info != nil {
			exceptionInfo.WCode = info.WCode
			exceptionInfo.SCODE = info.SCODE
			exceptionInfo.Description = info.Description
			exceptionInfo.Source = info.Source
			exceptionInfo.HelpFile = info.HelpFile
			exceptionInfo.HelpContext = info.HelpContext
		}
		invokeErr := NewAutomationExceptionHostError(exceptionInfo)
		combined := errors.Join(invokeErr, byRefErr, fillErr, copyErr, cleanupErr)
		// AutomationExceptionError preserves HRESULT identity for errors.Is,
		// but its host-facing message may only say "Automation error".
		// Include the raw Invoke HRESULT in the outer diagnostic as well.
		withHRESULT := fmt.Errorf("IDispatch::Invoke HRESULT %#08x: %w", hresult, combined)
		if exceptionInfo.HasArgumentIndex {
			return Variant{}, fmt.Errorf("IDispatch::Invoke failed at raw rgvarg index %d: %w", argumentError, withHRESULT)
		}
		return Variant{}, withHRESULT
	}
	if byRefErr != nil {
		_ = clearNativeEXCEPINFO(&exception)
		// A failed Invoke caller-storage callback is terminal for this call:
		// no caller received the pending output, so release every decoded
		// ByRef result now instead of leaving transient COM leases alive until
		// the caller eventually closes the encompassing scope. Explicit
		// SyncByReferences callers retain their retry behavior; this rollback
		// is specific to the Invoke boundary.
		var cleanupErr error
		for _, reference := range parameters.byReferences {
			if reference != nil {
				cleanupErr = errors.Join(cleanupErr, reference.Close())
			}
		}
		cleanupErr = errors.Join(cleanupErr, parameters.CloseTransactions())
		return Variant{}, errors.Join(fmt.Errorf("write back successful Invoke ByRef arguments: %w", byRefErr), cleanupErr)
	}
	if fillErr != nil {
		_ = clearNativeEXCEPINFO(&exception)
		return Variant{}, fmt.Errorf("complete successful Invoke EXCEPINFO: %w", fillErr)
	}
	if err := clearNativeEXCEPINFO(&exception); err != nil {
		return Variant{}, fmt.Errorf("clear successful Invoke EXCEPINFO: %w", err)
	}
	value, err := automationValueFromNativeVariantWithScopeLease(&result.layout, scope, false)
	if err != nil {
		return Variant{}, fmt.Errorf("decode IDispatch::Invoke result: %w", err)
	}
	converted, err := AutomationValueToVariant(value)
	if err != nil {
		// Decoding may have acquired interface references at any nesting
		// depth (including inside SAFEARRAY elements). None escaped to the
		// returned Variant, so release the complete decoded object graph.
		cleanupErr := cleanupDecodedAutomationValue(value, scope)
		return Variant{}, errors.Join(fmt.Errorf("convert IDispatch::Invoke result: %w", err), cleanupErr)
	}
	return converted, nil
}

 

// InvokeNativeAutomationDispatchOwned invokes IDispatch::Invoke and adopts
// the returned Variant's COM references into an explicit owner. The caller
// must close the owner when the result is no longer needed; use
// SnapshotAutomationVariantResult to obtain an independently owned Variant.
func InvokeNativeAutomationDispatchOwned(dispatch uintptr, call AutomationInvokeCall, scope *AutomationResourceScope) (*AutomationOwnedValue, error) {
	result, err := InvokeNativeAutomationDispatch(dispatch, call, scope)
	if err != nil { return nil, err }
	owner, err := AdoptAutomationVariantResult(result)
	if err != nil {
		cleanupErr := CloseAutomationVariantObjects(result)
		return nil, errors.Join(fmt.Errorf("adopt native Invoke result: %w", err), cleanupErr)
	}
	return owner, nil
}

// ownNativeInvokeResult registers the native result VARIANT with the call
// scope. A closed scope performs one immediate cleanup attempt itself and
// retains failed cleanup for a later Close; callers must not retry inline.
func ownNativeInvokeResult(scope *AutomationResourceScope, result *NativeAutomationVariantArg) error {
	if scope == nil {
		return fmt.Errorf("nil Automation resource scope")
	}
	if result == nil {
		return fmt.Errorf("nil native Invoke result")
	}
	_, err := scope.Own(result.Clear)
	return err
}

func automationValueFromNativeVariant(layout *nativeVARIANTARGLayout) (AutomationValue, error) {
	return automationValueFromNativeVariantWithScope(layout, nil)
}

func automationValueFromNativeVariantWithScope(layout *nativeVARIANTARGLayout, scope *AutomationResourceScope) (AutomationValue, error) {
	return automationValueFromNativeVariantWithScopeLease(layout, scope, true)
}

// automationValueFromNativeVariantWithScopeLease decodes a borrowed VARIANT.
// acquireScopeLease must be false only when the caller already holds a lease
// covering this read and all cleanup registration (for example, the Invoke
// call or an enclosing SAFEARRAY traversal). Re-acquiring after Close has
// started would incorrectly reject nested work even though the outer lease
// still prevents destruction of the borrowed source.
func automationValueFromNativeVariantWithScopeLease(layout *nativeVARIANTARGLayout, scope *AutomationResourceScope, acquireScopeLease bool) (AutomationValue, error) {
	if layout == nil {
		return AutomationValue{}, fmt.Errorf("nil native VARIANT result")
	}
	// A scoped decode may read a VARIANT borrowed from a scope-owned native
	// result. Hold the scope alive across every payload read and any AddRef
	// performed while wrapping interface values; otherwise Close can clear
	// the source VARIANT while this decoder is still dereferencing it.
	if scope != nil && acquireScopeLease {
		releaseScopeUse, err := scope.BeginUse()
		if err != nil {
			return AutomationValue{}, fmt.Errorf("begin native VARIANT decode scope use: %w", err)
		}
		defer releaseScopeUse()
	}
	union := layout.unionBytes()
	value := AutomationValue{VARTYPE: AutomationVARTYPE(layout.vt)}
	switch value.VARTYPE {
	case AutomationVTEmpty, AutomationVTNull:
	case AutomationVTError, AutomationVTI4:
		value.Value = int32(binary.LittleEndian.Uint32(union[:4]))
	case AutomationVTDecimal:
		decimal, err := readNativeAutomationDecimal(unsafe.Pointer(layout))
		if err != nil { return AutomationValue{}, err }
		value.Value = decimal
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
		if err != nil {
			return AutomationValue{}, err
		}
		value.Value = converted
	case AutomationVTBSTR:
		text, err := copyNativeBSTR(*(*unsafe.Pointer)(unsafe.Pointer(&union[0])))
		if err != nil {
			return AutomationValue{}, err
		}
		value.Value = text
	case AutomationVTDispatch:
		pointer := uintptr(binary.LittleEndian.Uint64(union))
		if pointer == 0 {
			value.Value = nil
			break
		}
		// Invoke's result VARIANT owns one interface reference. Acquire a
		// second reference for the returned VBA Object so scope cleanup can
		// VariantClear the native result without invalidating the caller value.
		reference, err := NewNativeAutomationDispatchReference(pointer)
		if err != nil {
			return AutomationValue{}, fmt.Errorf("retain VT_DISPATCH result: %w", err)
		}
		value.Value = reference
	case AutomationVTUnknown:
		pointer := uintptr(binary.LittleEndian.Uint64(union))
		if pointer == 0 {
			value.Value = nil
			break
		}
		// Keep IUnknown as an IUnknown wrapper. Never invoke an IDispatch
		// vtable slot through this interface pointer.
		reference, err := NewNativeAutomationUnknownReference(pointer)
		if err != nil {
			return AutomationValue{}, fmt.Errorf("retain VT_UNKNOWN result: %w", err)
		}
		value.Value = reference
	case AutomationVTArray | AutomationVTVariant:
		array, err := automationValueFromNativeSafeArrayWithScopeLease(uintptr(binary.LittleEndian.Uint64(union)), scope, false)
		if err != nil {
			return AutomationValue{}, err
		}
		value = array
	default:
		return AutomationValue{}, fmt.Errorf("native Invoke result VARTYPE %#x is not yet supported", value.VARTYPE)
	}
	if err := value.Validate(); err != nil {
		return AutomationValue{}, errors.Join(err, cleanupDecodedAutomationValue(value, scope))
	}
	return value, nil
}

// closeAutomationValueReferences releases interface references acquired while
// decoding a VARIANT graph. It is used only when that graph will not be
// transferred to a caller.
func closeAutomationValueReferences(value AutomationValue) error {
	var result error
	if value.VARTYPE&AutomationVTArray != 0 {
		items, ok := value.Value.([]AutomationValue)
		if !ok { return nil }
		for i := len(items)-1; i >= 0; i-- {
			if err := closeAutomationValueReferences(items[i]); err != nil {
				result = errors.Join(result, fmt.Errorf("close decoded array element %d: %w", i, err))
			}
		}
		return result
	}
	switch reference := value.Value.(type) {
	case *NativeAutomationDispatchReference:
		return reference.Close()
	case *NativeAutomationUnknownReference:
		return reference.Close()
	default:
		return nil
	}
}

 
// cleanupDecodedAutomationValue releases decoded COM references. If a Release
// attempt fails, transfer the remaining cleanup obligation to the call scope
// so a later scope.Close can retry instead of losing the wrapper with the
// failed decode/conversion result.
func cleanupDecodedAutomationValue(value AutomationValue, scope *AutomationResourceScope) error {
	cleanupErr := closeAutomationValueReferences(value)
	if cleanupErr == nil || scope == nil {
		return cleanupErr
	}
	_, retryErr := scope.Own(func() error { return closeAutomationValueReferences(value) })
	if retryErr != nil {
		return errors.Join(cleanupErr, fmt.Errorf("retain decoded COM reference cleanup for retry: %w", retryErr))
	}
	return cleanupErr
}

var nativeBSTRLenCall = func(pointer uintptr) uintptr {
	length, _, _ := procSysStringLen.Call(pointer)
	return length
}

func copyNativeBSTR(pointer unsafe.Pointer) (string, error) {
	if pointer == nil {
		return "", nil
	}
	length := nativeBSTRLenCall(uintptr(pointer))
	if uint64(length) > uint64(^uint(0)>>1) {
		return "", fmt.Errorf("native BSTR length %d exceeds platform int limit", length)
	}
	if length == 0 {
		return "", nil
	}
	units := unsafe.Slice((*uint16)(pointer), int(length))
	return string(utf16.Decode(units)), nil
}

func copyNativeEXCEPINFO(value *nativeEXCEPINFOLayout) (*AutomationExceptionInfo, error) {
	if value == nil {
		return nil, nil
	}
	source, sourceErr := copyNativeBSTR(value.bstrSource)
	description, descriptionErr := copyNativeBSTR(value.bstrDescription)
	helpFile, helpErr := copyNativeBSTR(value.bstrHelpFile)
	// Preserve scalar EXCEPINFO fields and every BSTR that could be copied.
	// A single malformed/unreadable BSTR must not erase independent server
	// diagnostics that were already available to the caller.
	info := &AutomationExceptionInfo{
		WCode:       value.wCode,
		Source:      source,
		Description: description,
		HelpFile:    helpFile,
		HelpContext: value.dwHelpContext,
		SCODE:       value.scode,
	}
	return info, errors.Join(
		wrapNativeEXCEPINFOFieldError("Source", sourceErr),
		wrapNativeEXCEPINFOFieldError("Description", descriptionErr),
		wrapNativeEXCEPINFOFieldError("HelpFile", helpErr),
	)
}

func wrapNativeEXCEPINFOFieldError(field string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("copy EXCEPINFO %s BSTR: %w", field, err)
}

func clearNativeEXCEPINFO(value *nativeEXCEPINFOLayout) error {
	if value == nil {
		return nil
	}
	var result error
	for _, field := range []*unsafe.Pointer{&value.bstrHelpFile, &value.bstrDescription, &value.bstrSource} {
		if *field == nil {
			continue
		}
		if err := nativeSysFreeStringCall(uintptr(*field)); err != nil {
			result = errors.Join(result, fmt.Errorf("SysFreeString for EXCEPINFO BSTR: %w", err))
			continue
		}
		// Keep failed pointers in EXCEPINFO so the scope-owned cleanup can
		// retry them. Only a successful release discharges this obligation.
		*field = nil
	}
	return result
}

func oleDateToAutomationTime(value float64) (time.Time, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return time.Time{}, fmt.Errorf("OLE DATE value %v is not finite", value)
	}
	wholeDays := math.Trunc(value)
	if wholeDays < minOLEDateDay || wholeDays > maxOLEDateDay {
		return time.Time{}, fmt.Errorf("OLE DATE value %v is outside the Automation DATE range", value)
	}
	epoch := time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)
	date := epoch.AddDate(0, 0, int(wholeDays))
	// OLE DATE uses the absolute fractional part for the time of day,
	// including when the integral day offset is negative.
	fraction := math.Abs(value - wholeDays)
	return date.Add(time.Duration(math.Round(fraction * float64(24*time.Hour)))), nil
}

// DISP_E_EXCEPTION is the only Invoke result that authorizes the
// EXCEPINFO deferred-fill callback. Other HRESULTs must not execute a
// callback pointer supplied alongside an unrelated failure or success.
const automationDISPExceptionHRESULT uint32 = 0x80020009

func completeNativeEXCEPINFOForHRESULT(hr uint32, value *nativeEXCEPINFOLayout) error {
	if hr != automationDISPExceptionHRESULT {
		return nil
	}
	return completeNativeEXCEPINFO(value)
}

var deferredEXCEPInfoFillCall = func(callback uintptr, value unsafe.Pointer) uintptr {
	hr, _, _ := syscall.SyscallN(callback, uintptr(value))
	return hr
}

func completeNativeEXCEPINFO(value *nativeEXCEPINFOLayout) error {
	if value == nil || value.pfnDeferredFillIn == 0 {
		return nil
	}
	callback := value.pfnDeferredFillIn
	// EXCEPINFO specifies a one-shot deferred fill callback. Clear the
	// function pointer before calling it so even a failing callback cannot
	// be invoked a second time by a later cleanup/retry path.
	value.pfnDeferredFillIn = 0
	hr := deferredEXCEPInfoFillCall(callback, unsafe.Pointer(value))
	runtime.KeepAlive(value)
	if int32(uint32(hr)) < 0 {
		return fmt.Errorf("EXCEPINFO deferred fill-in failed with HRESULT %#x", uint32(hr))
	}
	return nil
}


// automationValueFromNativeSafeArray copies a SAFEARRAY(VARIANT) without
// taking ownership; the containing VARIANT remains responsible for destruction.
// cleanupFailedNativeSafeArrayDecode rolls back a possibly partially decoded
// current element, then all earlier elements in reverse decode order.
func cleanupFailedNativeSafeArrayDecode(current AutomationValue, previous []AutomationValue, scope *AutomationResourceScope) error {
	// Keep rollback as one ordered obligation. Registering each failed element
	// independently would make the scope's LIFO retry reverse this order again,
	// potentially releasing earlier elements before the partially decoded one.
	cleanup := func() error {
		var result error
		result = errors.Join(result, closeAutomationValueReferences(current))
		for i := len(previous) - 1; i >= 0; i-- {
			result = errors.Join(result, closeAutomationValueReferences(previous[i]))
		}
		return result
	}
	cleanupErr := cleanup()
	if cleanupErr == nil || scope == nil {
		return cleanupErr
	}
	if _, retryErr := scope.Own(cleanup); retryErr != nil {
		return errors.Join(cleanupErr, fmt.Errorf("retain partial SAFEARRAY decode rollback for retry: %w", retryErr))
	}
	return cleanupErr
}

func automationValueFromNativeSafeArray(pointer uintptr, scope *AutomationResourceScope) (AutomationValue, error) {
	return automationValueFromNativeSafeArrayWithScopeLease(pointer, scope, true)
}

// automationValueFromNativeSafeArrayWithScopeLease decodes a borrowed SAFEARRAY.
// acquireScopeLease is false only when the caller already holds a lease covering
// this traversal, such as a containing VARIANT decoder or an outer array walk.
func automationValueFromNativeSafeArrayWithScopeLease(pointer uintptr, scope *AutomationResourceScope, acquireScopeLease bool) (AutomationValue, error) {
	if pointer == 0 {
		return AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant, Value: []AutomationValue{}}, nil
	}
	// Decoding can acquire COM references while walking nested VARIANTs. A
	// caller-provided scope is the durable owner for rollback retries; a
	// function-local scope would become unreachable if Release/VariantClear
	// failed while this function was returning an error.
	if scope == nil {
		return AutomationValue{}, fmt.Errorf("native SAFEARRAY decoding requires an Automation resource scope")
	}
	// Acquire before even reading bounds: the source SAFEARRAY is commonly
	// borrowed from a scope-owned VARIANT, which must remain alive throughout
	// descriptor inspection and every element copy.
	if acquireScopeLease {
		releaseScopeUse, err := scope.BeginUse()
		if err != nil {
			return AutomationValue{}, fmt.Errorf("begin native SAFEARRAY decode scope use: %w", err)
		}
		defer releaseScopeUse()
	}

	// Use the same descriptor validation and injectable API seams as direct
	// SAFEARRAY access. This keeps Invoke-result decoding from silently
	// accepting failed bound reads or bypassing the native bounds contract.
	bounds, err := readNativeSafeArrayBounds(pointer)
	if err != nil {
		return AutomationValue{}, fmt.Errorf("read Invoke result SAFEARRAY bounds: %w", err)
	}
	count, err := arrayElementCount(bounds)
	if err != nil {
		return AutomationValue{}, fmt.Errorf("invalid native SAFEARRAY bounds: %w", err)
	}

	array := &NativeAutomationSafeArray{pointer:pointer}
	items := make([]AutomationValue, count)
	for i := range items {
		items[i], err = array.elementWithScope(i, scope, false)
		if err != nil {
			// Element decoding can acquire an independent COM wrapper before
			// temporary VARIANT cleanup or the parent read-pin release fails.
			// The decoder therefore may return both a value and an error; roll
			// that current element back as well as all earlier elements.
			cleanupErr := cleanupFailedNativeSafeArrayDecode(items[i], items[:i], scope)
			return AutomationValue{}, errors.Join(fmt.Errorf("copy native SAFEARRAY element %d: %w", i, err), cleanupErr)
		}
	}
	result := AutomationValue{VARTYPE:AutomationVTArray|AutomationVTVariant, Value:items, Bounds:bounds}
	if err := result.Validate(); err != nil {
		return AutomationValue{}, errors.Join(err, cleanupDecodedAutomationValue(result, scope))
	}
	return result, nil
}
