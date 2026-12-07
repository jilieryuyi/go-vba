//go:build windows && amd64

package runtime

import (
	"errors"
	"testing"
	"unsafe"
)

func TestNativeAutomationSafeArrayElementDefersCloseAcrossReentrantGetElement(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldDestroy := safeArrayGetElementCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, safeArrayDestroyCall = oldGet, oldDestroy
	}()

	array := &NativeAutomationSafeArray{pointer: 0x4567}
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output uintptr) uintptr {
		*(*int32)(unsafe.Pointer(output)) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output uintptr) uintptr {
		*(*int32)(unsafe.Pointer(output)) = 0
		return 0
	}
	var reentrantErr error
	getCalls, destroyCalls := 0, 0
	safeArrayGetElementCall = func(_ uintptr, _, _ uintptr) uintptr {
		getCalls++
		reentrantErr = array.Close()
		return uintptr(uint32(0x80004005))
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyCalls++
		if pointer != 0x4567 {
			t.Fatalf("destroy pointer = %#x, want %#x", pointer, uintptr(0x4567))
		}
		return 0
	}

	_, err := array.ElementWithScope(0, nil)
	if err == nil {
		t.Fatal("ElementWithScope succeeded despite injected SafeArrayGetElement failure")
	}
	if !errors.Is(reentrantErr, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("reentrant Close error = %v, want cleanup-in-progress", reentrantErr)
	}
	if getCalls != 1 || destroyCalls != 1 {
		t.Fatalf("native calls: get=%d destroy=%d, want one each", getCalls, destroyCalls)
	}
	if array.pointer != 0 || !array.closed || array.closing || array.activeReads != 0 {
		t.Fatalf("final state: pointer=%#x closed=%v closing=%v activeReads=%d", array.pointer, array.closed, array.closing, array.activeReads)
	}
}

func TestNativeAutomationSafeArrayCloseAllowsReentrantCloseFromDestroy(t *testing.T) {
	original := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = original }()

	array := &NativeAutomationSafeArray{pointer: 0x1234}
	calls := 0
	var reentrantErr error
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		calls++
		if pointer != 0x1234 {
			t.Fatalf("SafeArrayDestroy pointer = %#x, want %#x", pointer, uintptr(0x1234))
		}
		reentrantErr = array.Close()
		return 0
	}

	if err := array.Close(); err != nil {
		t.Fatalf("outer Close: %v", err)
	}
	if !errors.Is(reentrantErr, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("reentrant Close error = %v, want cleanup-in-progress", reentrantErr)
	}
	if calls != 1 {
		t.Fatalf("SafeArrayDestroy calls = %d, want exactly 1", calls)
	}
	if array.pointer != 0 || !array.closed || array.closing {
		t.Fatalf("final state: pointer=%#x closed=%v closing=%v", array.pointer, array.closed, array.closing)
	}
	if err := array.Close(); err != nil {
		t.Fatalf("Close after completion: %v", err)
	}
	if calls != 1 {
		t.Fatalf("SafeArrayDestroy calls after completed Close = %d, want 1", calls)
	}
}
