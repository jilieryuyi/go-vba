//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"testing"
	"unsafe"
)

func TestNativeAutomationSafeArrayNestedVariantIsCopiedBeforeSourceClear(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldDestroy, oldClear := safeArrayGetElementCall, safeArrayDestroyCall, variantClearCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, safeArrayDestroyCall, variantClearCall = oldGet, oldDestroy, oldClear
	}()

	const (
		outerPointer  = uintptr(0xA100)
		nestedPointer = uintptr(0xB200)
	)
	destroyed := make(map[uintptr]int)
	safeArrayGetDimCall = func(pointer uintptr) (uintptr, uintptr) {
		if pointer != outerPointer && pointer != nestedPointer {
			t.Fatalf("SafeArrayGetDim pointer=%#x is unknown", pointer)
		}
		return 1, 0
	}
	safeArrayGetLBoundCall = func(pointer uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		if pointer != outerPointer && pointer != nestedPointer {
			t.Fatalf("SafeArrayGetLBound pointer=%#x is unknown", pointer)
		}
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(pointer uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		if pointer != outerPointer && pointer != nestedPointer {
			t.Fatalf("SafeArrayGetUBound pointer=%#x is unknown", pointer)
		}
		*(*int32)(output) = 0
		return 0
	}
safeArrayGetElementCall = func(pointer uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(output)
		switch pointer {
		case outerPointer:
			// The outer array contains a nested SAFEARRAY(VARIANT).
			layout.vt = uint16(AutomationVTArray | AutomationVTVariant)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(nestedPointer))
		case nestedPointer:
			// The nested array contains a scalar copied into Go memory.
			layout.vt = uint16(AutomationVTI4)
			binary.LittleEndian.PutUint32(layout.unionBytes()[:4], 42)
		default:
			t.Fatalf("SafeArrayGetElement pointer=%#x is unknown", pointer)
		}
		return 0
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyed[pointer]++
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(pointer)
		if AutomationVARTYPE(layout.vt) == AutomationVTArray|AutomationVTVariant {
			nested := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
			if nested != 0 {
				if hr := safeArrayDestroyCall(nested); int32(uint32(hr)) < 0 {
					return hr
				}
				binary.LittleEndian.PutUint64(layout.unionBytes(), 0)
			}
		}
		*layout = nativeVARIANTARGLayout{}
		return 0
	}

	scope := &AutomationResourceScope{}
	value, err := automationValueFromNativeSafeArray(outerPointer, scope)
	if err != nil {
		t.Fatalf("decode outer SAFEARRAY: %v", err)
	}
	if value.VARTYPE != AutomationVTArray|AutomationVTVariant || len(value.Bounds) != 1 || len(value.Value.([]AutomationValue)) != 1 {
		t.Fatalf("unexpected outer value shape: %#v", value)
	}
	nested := value.Value.([]AutomationValue)[0]
	if nested.VARTYPE != AutomationVTArray|AutomationVTVariant {
		t.Fatalf("nested VARTYPE=%#x, want VT_ARRAY|VT_VARIANT", nested.VARTYPE)
	}
	items := nested.Value.([]AutomationValue)
	if len(items) != 1 || items[0].VARTYPE != AutomationVTI4 || items[0].Value != int32(42) {
		t.Fatalf("nested copied value=%#v, want one VT_I4(42)", items)
	}

	// Closing the decode scope clears the temporary outer VARIANT, which
	// destroys the original nested SAFEARRAY. The decoded Go value must remain.
	if err := scope.Close(); err != nil {
		t.Fatalf("close decode scope: %v", err)
	}
	if destroyed[nestedPointer] != 1 {
		t.Fatalf("nested SAFEARRAY destroy count=%d, want exactly 1", destroyed[nestedPointer])
	}
	items = nested.Value.([]AutomationValue)
	if len(items) != 1 || items[0].Value != int32(42) {
		t.Fatalf("decoded nested value changed after source destruction: %#v", items)
	}
	if destroyed[outerPointer] != 0 {
		t.Fatalf("outer source unexpectedly destroyed during nested temporary cleanup")
	}
}

func TestNativeAutomationSafeArrayNestedVariantClearFailureRetriesChildDestroy(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldDestroy, oldClear := safeArrayGetElementCall, safeArrayDestroyCall, variantClearCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, safeArrayDestroyCall, variantClearCall = oldGet, oldDestroy, oldClear
	}()

	const (
		outerPointer  = uintptr(0xA300)
		nestedPointer = uintptr(0xB400)
	)
	destroyCalls, clearCalls := 0, 0
	safeArrayGetDimCall = func(pointer uintptr) (uintptr, uintptr) {
		if pointer != outerPointer && pointer != nestedPointer {
			t.Fatalf("SafeArrayGetDim pointer=%#x is unknown", pointer)
		}
		return 1, 0
	}
	safeArrayGetLBoundCall = func(uintptr, uintptr, unsafe.Pointer) uintptr { return 0 }
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetElementCall = func(pointer uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(output)
		if pointer == outerPointer {
			layout.vt = uint16(AutomationVTArray | AutomationVTVariant)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(nestedPointer))
			return 0
		}
		if pointer != nestedPointer {
			t.Fatalf("SafeArrayGetElement pointer=%#x is unknown", pointer)
		}
		layout.vt = uint16(AutomationVTI4)
		binary.LittleEndian.PutUint32(layout.unionBytes()[:4], 123)
		return 0
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if pointer != nestedPointer {
			t.Fatalf("SafeArrayDestroy pointer=%#x, want nested descriptor", pointer)
		}
		destroyCalls++
		if destroyCalls == 1 {
			panic("injected nested SafeArrayDestroy panic")
		}
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		if AutomationVARTYPE(layout.vt) == AutomationVTArray|AutomationVTVariant {
			nested := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
			if nested != 0 {
				if hr := safeArrayDestroyCall(nested); int32(uint32(hr)) < 0 {
					return hr
				}
				binary.LittleEndian.PutUint64(layout.unionBytes(), 0)
			}
		}
		*layout = nativeVARIANTARGLayout{}
		return 0
	}

	scope := &AutomationResourceScope{}
	value, err := automationValueFromNativeSafeArray(outerPointer, scope)
	if err != nil {
		t.Fatalf("decode outer SAFEARRAY: %v", err)
	}
	items := value.Value.([]AutomationValue)
	nestedItems := items[0].Value.([]AutomationValue)
	if len(nestedItems) != 1 || nestedItems[0].Value != int32(123) {
		t.Fatalf("decoded nested items = %#v, want VT_I4(123)", nestedItems)
	}

	firstCloseErr := scope.Close()
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(firstCloseErr, &panicErr) {
		t.Fatalf("first scope Close error=%v, want NativeAutomationCallbackPanicError from nested SafeArrayDestroy", firstCloseErr)
	}
	if destroyCalls != 1 || clearCalls != 2 {
		t.Fatalf("first cleanup calls: destroy=%d VariantClear=%d, want one nested destroy attempt and two temporary VARIANT clears", destroyCalls, clearCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if destroyCalls != 2 || clearCalls != 3 {
		t.Fatalf("retry calls: destroy=%d VariantClear=%d, want nested destroy retry and one additional VariantClear retry", destroyCalls, clearCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope Close: %v", err)
	}
	if destroyCalls != 2 || clearCalls != 3 {
		t.Fatalf("idempotent Close repeated cleanup: destroy=%d VariantClear=%d", destroyCalls, clearCalls)
	}
	if got := items[0].Value.([]AutomationValue)[0].Value; got != int32(123) {
		t.Fatalf("decoded child changed after source cleanup retry: %v", got)
	}
}
