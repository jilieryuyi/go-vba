//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

func TestAutomationValueFromNativeSafeArrayUsesValidatedBoundsReader(t *testing.T) {
	oldDim, oldLower, oldUpper, oldGet := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall, safeArrayGetElementCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall = oldDim, oldLower
		safeArrayGetUBoundCall, safeArrayGetElementCall = oldUpper, oldGet
	}()

	tests := []struct {
		name string
		lower func(uintptr, uintptr, unsafe.Pointer) uintptr
		upper func(uintptr, uintptr, unsafe.Pointer) uintptr
		want  string
	}{
		{
			name: "lower bound HRESULT",
			lower: func(_, _ uintptr, _ unsafe.Pointer) uintptr { return uintptr(uint32(0x80004005)) },
			upper: func(_, _ uintptr, _ unsafe.Pointer) uintptr { return 0 },
			want: "SafeArrayGetLBound",
		},
		{
			name: "upper bound HRESULT",
			lower: func(_, _ uintptr, output unsafe.Pointer) uintptr {
				*(*int32)(output) = 0
				return 0
			},
			upper: func(_, _ uintptr, _ unsafe.Pointer) uintptr { return uintptr(uint32(0x80004005)) },
			want: "SafeArrayGetUBound",
		},
		{
			name: "inverted bounds",
			lower: func(_, _ uintptr, output unsafe.Pointer) uintptr {
				*(*int32)(output) = 5
				return 0
			},
			upper: func(_, _ uintptr, output unsafe.Pointer) uintptr {
				*(*int32)(output) = 4
				return 0
			},
			want: "invalid bounds",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			safeArrayGetDimCall = func(pointer uintptr) (uintptr, uintptr) {
				if pointer != 0x44 {
					t.Fatalf("SafeArrayGetDim pointer=%#x, want 0x44", pointer)
				}
				return 1, 0
			}
			safeArrayGetLBoundCall = test.lower
			safeArrayGetUBoundCall = test.upper
			elementCalls := 0
			safeArrayGetElementCall = func(_ uintptr, _ unsafe.Pointer, _ unsafe.Pointer) uintptr {
				elementCalls++
				return 0
			}

			// Native SAFEARRAY decoding requires a durable scope even when
			// descriptor validation fails before any element is copied.
			var scope AutomationResourceScope
			_, err := automationValueFromNativeSafeArray(0x44, &scope)
			if closeErr := scope.Close(); closeErr != nil {
				t.Fatalf("close empty decode scope: %v", closeErr)
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("decode error=%v, want %q", err, test.want)
			}
			if elementCalls != 0 {
				t.Fatalf("SafeArrayGetElement calls=%d, want 0 after invalid descriptor", elementCalls)
			}
		})
	}
}


func TestAutomationValueFromNativeSafeArrayNullPointerRemainsUnallocated(t *testing.T) {
	value, err := automationValueFromNativeSafeArray(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := value.Validate(); err != nil {
		t.Fatalf("NULL SAFEARRAY Automation value is invalid: %v", err)
	}
	if value.VARTYPE != AutomationVTArray|AutomationVTVariant {
		t.Fatalf("VARTYPE=%#x, want VT_ARRAY|VT_VARIANT", value.VARTYPE)
	}
	if len(value.Bounds) != 0 {
		t.Fatalf("NULL SAFEARRAY bounds=%v, want no dimensions", value.Bounds)
	}
	items, ok := value.Value.([]AutomationValue)
	if !ok || len(items) != 0 {
		t.Fatalf("NULL SAFEARRAY payload=%#v, want empty []AutomationValue", value.Value)
	}
	decoded, err := AutomationValueToVariant(value)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Kind() != ArrayKind || decoded.IsArrayAllocated() {
		t.Fatalf("decoded NULL SAFEARRAY kind=%v allocated=%v, want unallocated Array", decoded.Kind(), decoded.IsArrayAllocated())
	}
}


func TestAutomationValueFromNativeSafeArrayPartialDecodeFailureKeepsSourceOwnedByVariant(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear, oldDestroy := safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall = oldGet, oldClear, oldDestroy
	}()

	const sourcePointer = uintptr(0x994400)
	safeArrayGetDimCall = func(got uintptr) (uintptr, uintptr) {
		if got != sourcePointer {
			t.Errorf("SafeArrayGetDim pointer=%#x, want %#x", got, sourcePointer)
		}
		return 1, 0
	}
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 1
		return 0
	}
	getCalls, clearCalls, destroyCalls := 0, 0, 0
	safeArrayGetElementCall = func(got uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		if got != sourcePointer {
			t.Errorf("SafeArrayGetElement pointer=%#x, want %#x", got, sourcePointer)
		}
		getCalls++
		layout := (*nativeVARIANTARGLayout)(output)
		if getCalls == 1 {
			layout.vt = uint16(AutomationVTI4)
			*(*int32)(unsafe.Pointer(&layout.alignment)) = 31
		} else {
			layout.vt = 0x7fff // unsupported VARTYPE forces a decode failure
		}
		return 0
	}
	variantClearCall = func(unsafe.Pointer) uintptr {
		clearCalls++
		return 0
	}
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != sourcePointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, sourcePointer)
		}
		destroyCalls++
		return 0
	}

	var scope AutomationResourceScope
	if _, err := automationValueFromNativeSafeArray(sourcePointer, &scope); err == nil || !strings.Contains(err.Error(), "not yet supported") {
		t.Fatalf("decode error=%v, want unsupported element VARTYPE", err)
	}
	if getCalls != 2 {
		t.Fatalf("SafeArrayGetElement calls=%d, want 2", getCalls)
	}
	if clearCalls != 0 {
		t.Fatalf("temporary VariantClear calls before scope Close=%d, want 0", clearCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("close temporary element VARIANTs: %v", err)
	}
	if clearCalls != 2 {
		t.Fatalf("temporary VariantClear calls after scope Close=%d, want 2", clearCalls)
	}
	if destroyCalls != 0 {
		t.Fatalf("source SAFEARRAY destroyed %d times during partial decode; outer result VARIANT remains owner", destroyCalls)
	}
}


func TestAutomationValueFromNativeSafeArrayPartialDecodeRetriesCOMReleaseFailure(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	const sourcePointer = uintptr(0x995500)
	vtable := [3]uintptr{1, 2, 3}
	object := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	objectPointer := uintptr(unsafe.Pointer(&object[0]))
	safeArrayGetDimCall = func(got uintptr) (uintptr, uintptr) {
		if got != sourcePointer { t.Errorf("SafeArrayGetDim pointer=%#x, want %#x", got, sourcePointer) }
		return 1, 0
	}
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 1
		return 0
	}
	getCalls := 0
	safeArrayGetElementCall = func(got uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		if got != sourcePointer { t.Errorf("SafeArrayGetElement pointer=%#x, want %#x", got, sourcePointer) }
		getCalls++
		layout := (*nativeVARIANTARGLayout)(output)
		if getCalls == 1 {
			layout.vt = uint16(AutomationVTDispatch)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(objectPointer))
		} else {
			layout.vt = 0x7fff
		}
		return 0
	}
	addRefs, releaseAttempts, clearCalls := 0, 0, 0
	nativeCOMAddRefCall = func(function, got uintptr) uintptr {
		if function != 2 || got != objectPointer { t.Errorf("AddRef(function=%#x, pointer=%#x), want (2, %#x)", function, got, objectPointer) }
		addRefs++
		return 2
	}
	nativeCOMReleaseCall = func(function, got uintptr) {
		if function != 3 || got != objectPointer { t.Errorf("Release(function=%#x, pointer=%#x), want (3, %#x)", function, got, objectPointer) }
		releaseAttempts++
		if releaseAttempts == 1 { panic("injected transient COM Release failure") }
	}
	variantClearCall = func(address unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(address))
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}

	var scope AutomationResourceScope
	_, err := automationValueFromNativeSafeArray(sourcePointer, &scope)
	if err == nil || !strings.Contains(err.Error(), "not yet supported") {
		t.Fatalf("decode error=%v, want unsupported second element VARTYPE", err)
	}
	if getCalls != 2 { t.Fatalf("SafeArrayGetElement calls=%d, want 2", getCalls) }
	if addRefs != 1 { t.Fatalf("COM AddRef calls=%d, want 1", addRefs) }
	if releaseAttempts != 1 { t.Fatalf("Release attempts before scope Close=%d, want 1", releaseAttempts) }
	if clearCalls != 0 { t.Fatalf("temporary VARIANT cleared before scope Close %d times, want 0", clearCalls) }
	if err := scope.Close(); err != nil { t.Fatalf("scope Close should retry COM Release and clear both temporary VARIANTs: %v", err) }
	if releaseAttempts != 2 { t.Fatalf("total COM Release attempts=%d, want 2", releaseAttempts) }
	if clearCalls != 2 { t.Fatalf("temporary VariantClear calls=%d, want both fetched element VARIANTs cleared", clearCalls) }
	if err := scope.Close(); err != nil { t.Fatalf("idempotent scope Close: %v", err) }
	if releaseAttempts != 2 || clearCalls != 2 { t.Fatalf("cleanup repeated: Release=%d VariantClear=%d", releaseAttempts, clearCalls) }
	runtime.KeepAlive(object)
	runtime.KeepAlive(vtable)
}

func TestAutomationValueFromNativeSafeArrayNestedPartialDecodeRetriesCOMReleaseAndVariantClearFailures(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	const (
		outerArray = uintptr(0x991100)
		innerArray = uintptr(0x992200)
	)
	vtable := [3]uintptr{1, 2, 3}
	object := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	objectPointer := uintptr(unsafe.Pointer(&object[0]))

	safeArrayGetDimCall = func(pointer uintptr) (uintptr, uintptr) {
		if pointer != outerArray && pointer != innerArray {
			t.Errorf("SafeArrayGetDim pointer=%#x is not a fixture array", pointer)
		}
		return 1, 0
	}
	safeArrayGetLBoundCall = func(pointer, _ uintptr, output unsafe.Pointer) uintptr {
		if pointer != outerArray && pointer != innerArray { t.Errorf("LBound pointer=%#x", pointer) }
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(pointer, _ uintptr, output unsafe.Pointer) uintptr {
		upper := int32(0)
		if pointer == outerArray { upper = 1 }
		if pointer != outerArray && pointer != innerArray { t.Errorf("UBound pointer=%#x", pointer) }
		*(*int32)(output) = upper
		return 0
	}

	getCalls := map[uintptr]int{}
	safeArrayGetElementCall = func(pointer uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		getCalls[pointer]++
		layout := (*nativeVARIANTARGLayout)(output)
		switch {
		case pointer == outerArray && getCalls[pointer] == 1:
			layout.vt = uint16(AutomationVTArray | AutomationVTVariant)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(innerArray))
		case pointer == outerArray && getCalls[pointer] == 2:
			layout.vt = 0x7fff // fail after nested array has been decoded
		case pointer == innerArray && getCalls[pointer] == 1:
			layout.vt = uint16(AutomationVTDispatch)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(objectPointer))
		default:
			t.Errorf("unexpected SafeArrayGetElement call: pointer=%#x index=%d", pointer, getCalls[pointer])
			return 0x80004005
		}
		return 0
	}

	var addRefs, releases, clears int
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 2 || pointer != objectPointer { t.Errorf("unexpected AddRef(%#x, %#x)", function, pointer) }
		addRefs++
		return 2
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 3 || pointer != objectPointer { t.Errorf("unexpected Release(%#x, %#x)", function, pointer) }
		releases++
		if releases == 1 { panic("injected nested COM Release failure") }
	}
	variantClearCall = func(address unsafe.Pointer) uintptr {
		clears++
		layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(address))
		if clears == 1 {
			return uintptr(uint32(0x80004005))
		}
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}

	var scope AutomationResourceScope
	_, err := automationValueFromNativeSafeArray(outerArray, &scope)
	if err == nil || !strings.Contains(err.Error(), "not yet supported") {
		t.Fatalf("nested decode error=%v, want unsupported outer element VARTYPE", err)
	}
	if getCalls[outerArray] != 2 || getCalls[innerArray] != 1 {
		t.Fatalf("element reads: outer=%d inner=%d, want outer=2 inner=1", getCalls[outerArray], getCalls[innerArray])
	}
	if addRefs != 1 || releases != 1 {
		t.Fatalf("nested COM reference lifecycle: AddRef=%d Release=%d, want 1 each", addRefs, releases)
	}
	if clears != 0 {
		t.Fatalf("temporary VARIANTs cleared before scope Close=%d, want 0", clears)
	}
	if err := scope.Close(); err == nil || !strings.Contains(err.Error(), "VariantClear") {
		t.Fatalf("first scope Close error=%v, want retained VariantClear failure after COM Release retry", err)
	}
	if releases != 2 { t.Fatalf("nested COM Release attempts=%d, want 2", releases) }
	if clears != 3 {
		t.Fatalf("first cleanup pass VariantClear attempts=%d, want 3 including one failed attempt", clears)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("second scope Close should retry only the failed VariantClear: %v", err)
	}
	if releases != 2 || clears != 4 {
		t.Fatalf("retry pass repeated completed cleanup: Release=%d VariantClear=%d, want 2 and 4", releases, clears)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope Close: %v", err)
	}
	if addRefs != 1 || releases != 2 || clears != 4 {
		t.Fatalf("cleanup repeated: AddRef=%d Release=%d VariantClear=%d", addRefs, releases, clears)
	}
	runtime.KeepAlive(object)
	runtime.KeepAlive(vtable)
}

func TestAutomationValueFromNativeSafeArrayRequiresScopeBeforeReadingElements(t *testing.T) {
	oldDim, oldLower, oldUpper, oldGet := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall, safeArrayGetElementCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall = oldDim, oldLower
		safeArrayGetUBoundCall, safeArrayGetElementCall = oldUpper, oldGet
	}()
	const pointer = uintptr(0x997700)
	safeArrayGetDimCall = func(got uintptr) (uintptr, uintptr) {
		if got != pointer { t.Errorf("SafeArrayGetDim pointer=%#x, want %#x", got, pointer) }
		return 1, 0
	}
	safeArrayGetLBoundCall = func(_, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	getCalls := 0
	safeArrayGetElementCall = func(_ uintptr, _ unsafe.Pointer, _ unsafe.Pointer) uintptr {
		getCalls++
		return 0
	}
	_, err := automationValueFromNativeSafeArray(pointer, nil)
	if err == nil || !strings.Contains(err.Error(), "requires an Automation resource scope") {
		t.Fatalf("nil-scope decode error=%v, want explicit scope requirement", err)
	}
	if getCalls != 0 {
		t.Fatalf("SafeArrayGetElement calls=%d, want 0 when no durable cleanup owner exists", getCalls)
	}
}

func TestAutomationValueFromNativeSafeArrayRetriesTemporaryVariantClearFailure(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
	}()
	const pointer = uintptr(0x998800)
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetElementCall = func(got uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		if got != pointer { t.Errorf("SafeArrayGetElement pointer=%#x, want %#x", got, pointer) }
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		*(*int32)(unsafe.Pointer(&layout.alignment)) = 73
		return 0
	}
	clearCalls := 0
	variantClearCall = func(address unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(address))
		if clearCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}
	var scope AutomationResourceScope
	value, err := automationValueFromNativeSafeArray(pointer, &scope)
	if err != nil { t.Fatalf("decode SAFEARRAY: %v", err) }
	items, ok := value.Value.([]AutomationValue)
	if !ok || len(items) != 1 || items[0].Value != int32(73) {
		t.Fatalf("decoded SAFEARRAY value=%#v, want one I4 value 73", value)
	}
	if clearCalls != 0 { t.Fatalf("VariantClear before scope Close=%d, want 0", clearCalls) }
	if err := scope.Close(); err == nil || !strings.Contains(err.Error(), "VariantClear") {
		t.Fatalf("first scope Close error=%v, want VariantClear HRESULT failure", err)
	}
	if clearCalls != 1 { t.Fatalf("first VariantClear attempts=%d, want 1", clearCalls) }
	if err := scope.Close(); err != nil {
		t.Fatalf("second scope Close should retry VariantClear: %v", err)
	}
	if clearCalls != 2 { t.Fatalf("total VariantClear attempts=%d, want 2", clearCalls) }
	if err := scope.Close(); err != nil { t.Fatalf("third idempotent scope Close: %v", err) }
	if clearCalls != 2 { t.Fatalf("VariantClear repeated after success: %d calls", clearCalls) }
}
