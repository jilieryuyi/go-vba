//go:build windows && amd64

package runtime

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	procSafeArrayCreate     = oleaut32Variant.NewProc("SafeArrayCreate")
	procSafeArrayDestroy    = oleaut32Variant.NewProc("SafeArrayDestroy")
	procSafeArrayPutElement = oleaut32Variant.NewProc("SafeArrayPutElement")
	procSafeArrayGetElement = oleaut32Variant.NewProc("SafeArrayGetElement")
	procSafeArrayGetDim     = oleaut32Variant.NewProc("SafeArrayGetDim")
	procSafeArrayGetLBound  = oleaut32Variant.NewProc("SafeArrayGetLBound")
	procSafeArrayGetUBound  = oleaut32Variant.NewProc("SafeArrayGetUBound")
	safeArrayDestroyCall    = func(pointer uintptr) uintptr {
		hr, _, _ := procSafeArrayDestroy.Call(pointer)
		return hr
	}
)

type nativeSAFEARRAYBOUND struct {
	elements uint32
	lower    int32
}

// NativeAutomationSafeArray owns a SAFEARRAY(VARIANT). The portable value
// model uses row-major element order; COM bounds are translated at the edge.
type NativeAutomationSafeArray struct {
	pointer  uintptr
	closed   bool
	resource *AutomationResource
}

// BuildNativeAutomationSafeArray creates and populates a native SAFEARRAY.
// Element values are copied by SafeArrayPutElement; the array owns its copies.
func BuildNativeAutomationSafeArray(value AutomationValue, scope *AutomationResourceScope) (*NativeAutomationSafeArray, error) {
	if scope == nil {
		return nil, fmt.Errorf("nil Automation resource scope")
	}
	if err := value.Validate(); err != nil {
		return nil, err
	}
	if value.VARTYPE != AutomationVTArray|AutomationVTVariant {
		return nil, fmt.Errorf("SAFEARRAY builder requires VT_ARRAY|VT_VARIANT, got %#x", value.VARTYPE)
	}
	items := value.Value.([]AutomationValue)
	if len(value.Bounds) == 0 {
		return &NativeAutomationSafeArray{}, nil
	}
	if len(value.Bounds) > int(^uint16(0)) {
		return nil, fmt.Errorf("SAFEARRAY rank %d exceeds USHORT limit", len(value.Bounds))
	}
	bounds := make([]nativeSAFEARRAYBOUND, len(value.Bounds))
	for i := range value.Bounds {
		bound := value.Bounds[len(value.Bounds)-1-i]
		count := bound.Upper - bound.Lower + 1
		if bound.Lower < -2147483648 || bound.Lower > 2147483647 || count < 0 || count > 4294967295 {
			return nil, fmt.Errorf("SAFEARRAY bound %d cannot be represented by Windows LONG/ULONG", i)
		}
		bounds[i] = nativeSAFEARRAYBOUND{elements: uint32(count), lower: int32(bound.Lower)}
	}
	if err := procSafeArrayCreate.Find(); err != nil {
		return nil, err
	}
	pointer, _, callErr := procSafeArrayCreate.Call(uintptr(AutomationVTVariant), uintptr(uint16(len(bounds))), uintptr(unsafe.Pointer(&bounds[0])))
	runtime.KeepAlive(bounds)
	if pointer == 0 {
		if callErr != syscall.Errno(0) {
			return nil, fmt.Errorf("SafeArrayCreate: %w", callErr)
		}
		return nil, fmt.Errorf("SafeArrayCreate returned NULL")
	}
	result := &NativeAutomationSafeArray{pointer: pointer}
	resource, err := scope.Own(result.Close)
	if err != nil {
		_ = result.Close()
		return nil, err
	}
	result.resource = resource
	for flatIndex, item := range items {
		indices := safeArrayIndices(flatIndex, value.Bounds)
		var native nativeVARIANTARGLayout
		if err := populateNativeAutomationVariantArg(item, &native); err != nil {
			return nil, fmt.Errorf("marshal SAFEARRAY element %d: %w", flatIndex, err)
		}
		hr, _, _ := procSafeArrayPutElement.Call(pointer, uintptr(unsafe.Pointer(&indices[0])), uintptr(unsafe.Pointer(&native)))
		clearHR, _, _ := procVariantClear.Call(uintptr(unsafe.Pointer(&native)))
		runtime.KeepAlive(indices)
		runtime.KeepAlive(&native)
		var putErr, clearErr error
		if int32(uint32(hr)) < 0 {
			putErr = fmt.Errorf("SafeArrayPutElement element %d failed with HRESULT %#x", flatIndex, uint32(hr))
		}
		if int32(uint32(clearHR)) < 0 {
			clearErr = fmt.Errorf("VariantClear temporary SAFEARRAY element %d failed with HRESULT %#x", flatIndex, uint32(clearHR))
		}
		if putErr != nil || clearErr != nil {
			return nil, errors.Join(putErr, clearErr)
		}
	}
	return result, nil
}

func safeArrayIndices(flat int, bounds []ArrayBound) []int32 {
	indices := make([]int32, len(bounds))
	remaining := flat
	for dimension := len(bounds)-1; dimension >= 0; dimension-- {
		width := int(bounds[dimension].Upper-bounds[dimension].Lower+1)
		offset := 0
		if width > 0 {
			offset = remaining % width
			remaining /= width
		}
		indices[dimension] = int32(bounds[dimension].Lower + int64(offset))
	}
	return indices
}

// TransferToVariant transfers destruction responsibility to VariantClear.
func (array *NativeAutomationSafeArray) TransferToVariant() (uintptr, error) {
	if array == nil || array.closed {
		return 0, fmt.Errorf("SAFEARRAY is nil or closed")
	}
	if array.pointer == 0 {
		array.closed = true
		return 0, nil
	}
	if array.resource == nil {
		return 0, fmt.Errorf("SAFEARRAY is not registered with an Automation resource scope")
	}
	if err := array.resource.Disown(); err != nil {
		return 0, err
	}
	pointer := array.pointer
	array.pointer = 0
	array.closed = true
	return pointer, nil
}

// Pointer returns the SAFEARRAY pointer for a synchronous Automation call.
func (array *NativeAutomationSafeArray) Pointer() uintptr {
	if array == nil || array.closed {
		return 0
	}
	return array.pointer
}

// Len returns the total number of elements represented by the SAFEARRAY.
func (array *NativeAutomationSafeArray) Len() int {
	if array == nil || array.pointer == 0 || array.closed {
		return 0
	}
	dims, _, _ := procSafeArrayGetDim.Call(array.pointer)
	if dims == 0 {
		return 0
	}
	total := uint64(1)
	for dimension := uint32(1); dimension <= uint32(dims); dimension++ {
		var lower, upper int32
		hr1, _, _ := procSafeArrayGetLBound.Call(array.pointer, uintptr(dimension), uintptr(unsafe.Pointer(&lower)))
		hr2, _, _ := procSafeArrayGetUBound.Call(array.pointer, uintptr(dimension), uintptr(unsafe.Pointer(&upper)))
		if int32(uint32(hr1)) < 0 || int32(uint32(hr2)) < 0 || upper < lower {
			return 0
		}
		total *= uint64(int64(upper)-int64(lower)+1)
		if total > uint64(^uint(0)>>1) {
			return 0
		}
	}
	return int(total)
}

// Element copies one VARIANT element using row-major coordinates.
func (array *NativeAutomationSafeArray) Element(flatIndex int) (AutomationValue, error) {
	if array == nil || array.closed || array.pointer == 0 {
		return AutomationValue{}, fmt.Errorf("SAFEARRAY is nil or closed")
	}
	if flatIndex < 0 || flatIndex >= array.Len() {
		return AutomationValue{}, fmt.Errorf("SAFEARRAY element index %d is out of range", flatIndex)
	}
	// Recover COM index order from the SAFEARRAY's lower/upper bounds.
	dims, _, _ := procSafeArrayGetDim.Call(array.pointer)
	bounds := make([]ArrayBound, int(dims))
	for dimension := uint32(1); dimension <= uint32(dims); dimension++ {
		var lower, upper int32
		hr1, _, _ := procSafeArrayGetLBound.Call(array.pointer, uintptr(dimension), uintptr(unsafe.Pointer(&lower)))
		hr2, _, _ := procSafeArrayGetUBound.Call(array.pointer, uintptr(dimension), uintptr(unsafe.Pointer(&upper)))
		if int32(uint32(hr1)) < 0 || int32(uint32(hr2)) < 0 {
			return AutomationValue{}, fmt.Errorf("read SAFEARRAY bounds failed")
		}
		bounds[len(bounds)-int(dimension)] = ArrayBound{Lower:int64(lower),Upper:int64(upper)}
	}
	indices := safeArrayIndices(flatIndex, bounds)
	var native nativeVARIANTARGLayout
	hr, _, _ := procSafeArrayGetElement.Call(array.pointer, uintptr(unsafe.Pointer(&indices[0])), uintptr(unsafe.Pointer(&native)))
	runtime.KeepAlive(indices)
	if int32(uint32(hr)) < 0 {
		return AutomationValue{}, fmt.Errorf("SafeArrayGetElement failed with HRESULT %#x", uint32(hr))
	}
	value, decodeErr := automationValueFromNativeVariant(&native)
	clearHR, _, _ := procVariantClear.Call(uintptr(unsafe.Pointer(&native)))
	var clearErr error
	if int32(uint32(clearHR)) < 0 {
		clearErr = fmt.Errorf("VariantClear SAFEARRAY element failed with HRESULT %#x", uint32(clearHR))
	}
	// Decoding and releasing the temporary VARIANT are independent obligations.
	// Preserve both failures so callers can diagnose malformed elements without
	// losing evidence that native cleanup also failed.
	if decodeErr != nil || clearErr != nil {
		return AutomationValue{}, errors.Join(decodeErr, clearErr)
	}
	return value, nil
}

// Close destroys the owned SAFEARRAY exactly once.
func (array *NativeAutomationSafeArray) Close() error {
	if array == nil || array.closed || array.pointer == 0 {
		return nil
	}
	hr := safeArrayDestroyCall(array.pointer)
	if int32(uint32(hr)) < 0 {
		return fmt.Errorf("SafeArrayDestroy failed with HRESULT %#x", uint32(hr))
	}
	array.pointer = 0
	array.closed = true
	return nil
}

// NativeSAFEARRAYBoundSize reports the Windows SAFEARRAYBOUND ABI size.
func NativeSAFEARRAYBoundSize() uintptr { return unsafe.Sizeof(nativeSAFEARRAYBOUND{}) }

