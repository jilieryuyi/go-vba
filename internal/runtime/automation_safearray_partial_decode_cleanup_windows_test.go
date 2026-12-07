//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"testing"
	"unsafe"
)

func TestNativeAutomationSafeArrayPartialDecodeRetainsFailedCOMReleaseForScopeRetry(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	// Minimal fake IDispatch object with IUnknown-compatible vtable slots.
	var vtable [3]uintptr
	var object [2]uintptr
	object[0] = uintptr(unsafe.Pointer(&vtable[0]))
	interfacePointer := uintptr(unsafe.Pointer(&object[0]))
	vtable[1], vtable[2] = 1, 2
	refCount := 1 // source SAFEARRAY element reference
	addRefCalls, releaseCalls := 0, 0
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 1 || pointer != interfacePointer {
			t.Fatalf("unexpected AddRef function=%#x pointer=%#x", function, pointer)
		}
		addRefCalls++
		refCount++
		return uintptr(refCount)
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 2 || pointer != interfacePointer {
			t.Fatalf("unexpected Release function=%#x pointer=%#x", function, pointer)
		}
		releaseCalls++
		if releaseCalls == 1 {
			panic(errors.New("injected first Release failure"))
		}
		refCount--
		if refCount < 0 {
			t.Fatalf("COM reference count underflow: %d", refCount)
		}
	}

	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output uintptr) uintptr {
		*(*int32)(unsafe.Pointer(output)) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output uintptr) uintptr {
		*(*int32)(unsafe.Pointer(output)) = 1
		return 0
	}
	getCalls := 0
	safeArrayGetElementCall = func(_ uintptr, indices, output uintptr) uintptr {
		index := *(*int32)(unsafe.Pointer(indices))
		layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(output))
		getCalls++
		if index == 0 {
			// First element decodes successfully and acquires a Go wrapper.
			refCount++ // SafeArrayGetElement's independent VARIANT reference
			layout.vt = uint16(AutomationVTDispatch)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(interfacePointer))
			return 0
		}
		// Second element is intentionally unsupported, forcing partial rollback.
		layout.vt = 0x7fff
		return 0
	}
	variantClearCall = func(pointer uintptr) uintptr {
		layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(pointer))
		if AutomationVARTYPE(layout.vt) == AutomationVTDispatch {
			refCount-- // release the temporary SafeArrayGetElement VARIANT copy
		}
		*layout = nativeVARIANTARGLayout{}
		return 0
	}

	scope := &AutomationResourceScope{}
	_, decodeErr := automationValueFromNativeSafeArray(0xCAFE, scope)
	if decodeErr == nil {
		t.Fatal("expected second-element unsupported VARTYPE to fail decoding")
	}
	if addRefCalls != 1 {
		t.Fatalf("AddRef calls=%d, want one decoded wrapper reference", addRefCalls)
	}
	if releaseCalls != 1 {
		t.Fatalf("Release calls before scope retry=%d, want one failed rollback attempt", releaseCalls)
	}
	if refCount != 3 {
		t.Fatalf("reference count before scope retry=%d, want source + copied VARIANT + decoded wrapper", refCount)
	}

	// The failed rollback must have transferred its outstanding Release
	// obligation into the caller's scope. Closing the scope retries it, then
	// clears both temporary VARIANTs in reverse registration order.
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if releaseCalls != 2 {
		t.Fatalf("Release calls after scope retry=%d, want failed attempt plus successful retry", releaseCalls)
	}
	if refCount != 1 {
		t.Fatalf("reference count after scope retry=%d, want only source SAFEARRAY reference", refCount)
	}
	if getCalls != 2 {
		t.Fatalf("SafeArrayGetElement calls=%d, want both elements copied", getCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope Close: %v", err)
	}
	if releaseCalls != 2 || refCount != 1 {
		t.Fatalf("idempotent Close changed ownership: releases=%d refs=%d", releaseCalls, refCount)
	}
}
