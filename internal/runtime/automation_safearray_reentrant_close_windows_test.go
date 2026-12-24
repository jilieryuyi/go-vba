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
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	var reentrantErr error
	getCalls, destroyCalls := 0, 0
	safeArrayGetElementCall = func(_ uintptr, _, _ unsafe.Pointer) uintptr {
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

func TestNativeAutomationSafeArrayDeferredDestroyFailureRemainsRetryableInScope(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldDestroy := safeArrayGetElementCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, safeArrayDestroyCall = oldGet, oldDestroy
	}()

	array := &NativeAutomationSafeArray{pointer: 0x9876}
	scope := &AutomationResourceScope{}
	if _, err := scope.Own(array.Close); err != nil {
		t.Fatalf("register SAFEARRAY cleanup: %v", err)
	}

	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}

	var firstScopeCloseErr error
	getCalls, destroyCalls := 0, 0
	safeArrayGetElementCall = func(_ uintptr, _, _ unsafe.Pointer) uintptr {
		getCalls++
		// Scope teardown re-enters array.Close while the native read is pinned.
		firstScopeCloseErr = scope.Close()
		return uintptr(uint32(0x80004005))
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyCalls++
		if pointer != 0x9876 {
			t.Fatalf("SafeArrayDestroy pointer = %#x, want %#x", pointer, uintptr(0x9876))
		}
		if destroyCalls == 1 {
			panic("injected deferred SafeArrayDestroy panic")
		}
		return 0
	}

	_, readErr := array.ElementWithScope(0, nil)
	if readErr == nil {
		t.Fatal("ElementWithScope succeeded despite injected SafeArrayGetElement failure")
	}
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(readErr, &panicErr) {
		t.Fatalf("ElementWithScope error = %v, want deferred SafeArrayDestroy panic", readErr)
	}
	if !errors.Is(firstScopeCloseErr, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("first scope Close error = %v, want cleanup-in-progress", firstScopeCloseErr)
	}
	if getCalls != 1 || destroyCalls != 1 {
		t.Fatalf("calls before retry: get=%d destroy=%d, want one each", getCalls, destroyCalls)
	}
	if array.pointer != 0x9876 || array.closed || array.closing || array.activeReads != 0 {
		t.Fatalf("failed destroy state: pointer=%#x closed=%v closing=%v activeReads=%d", array.pointer, array.closed, array.closing, array.activeReads)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if destroyCalls != 2 {
		t.Fatalf("SafeArrayDestroy calls after retry = %d, want 2", destroyCalls)
	}
	if array.pointer != 0 || !array.closed || array.closing || array.activeReads != 0 {
		t.Fatalf("final state: pointer=%#x closed=%v closing=%v activeReads=%d", array.pointer, array.closed, array.closing, array.activeReads)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope Close: %v", err)
	}
	if destroyCalls != 2 {
		t.Fatalf("SafeArrayDestroy calls after idempotent Close = %d, want 2", destroyCalls)
	}
}


func TestNativeAutomationSafeArrayLenDefersCloseAcrossReentrantBounds(t *testing.T) {
	oldDim, oldLower, oldUpper, oldDestroy := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall, safeArrayDestroyCall = oldDim, oldLower, oldUpper, oldDestroy
	}()

	array := &NativeAutomationSafeArray{pointer: 0x7654}
	var reentrantErr error
	dimCalls, destroyCalls := 0, 0
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) {
		dimCalls++
		reentrantErr = array.Close()
		return 1, 0
	}
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyCalls++
		if pointer != 0x7654 {
			t.Fatalf("SafeArrayDestroy pointer = %#x, want %#x", pointer, uintptr(0x7654))
		}
		return 0
	}

	if got := array.Len(); got != 1 {
		t.Fatalf("Len = %d, want 1", got)
	}
	if !errors.Is(reentrantErr, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("reentrant Close error = %v, want cleanup-in-progress", reentrantErr)
	}
	if dimCalls != 1 || destroyCalls != 1 {
		t.Fatalf("native calls: dimensions=%d destroy=%d, want one each", dimCalls, destroyCalls)
	}
	if array.pointer != 0 || !array.closed || array.closing || array.activeReads != 0 {
		t.Fatalf("final state: pointer=%#x closed=%v closing=%v activeReads=%d", array.pointer, array.closed, array.closing, array.activeReads)
	}
}

func TestNativeAutomationSafeArrayTransferRejectsReentrantElementTransfer(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldDestroy := safeArrayGetElementCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, safeArrayDestroyCall = oldGet, oldDestroy
	}()

	const pointer = uintptr(0x8765)
	array := &NativeAutomationSafeArray{pointer: pointer}
	var scope AutomationResourceScope
	resource, err := scope.Own(array.Close)
	if err != nil {
		t.Fatalf("register SAFEARRAY cleanup: %v", err)
	}
	array.resource = resource

	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	var transferred uintptr
	var transferErr error
	safeArrayGetElementCall = func(uintptr, unsafe.Pointer, unsafe.Pointer) uintptr {
		transferred, transferErr = array.TransferToVariant()
		return uintptr(uint32(0x80004005))
	}
	destroyCalls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		destroyCalls++
		if got != pointer {
			t.Fatalf("SafeArrayDestroy pointer = %#x, want %#x", got, pointer)
		}
		return 0
	}

	if _, err := array.Element(0); err == nil {
		t.Fatal("Element succeeded despite injected SafeArrayGetElement failure")
	}
	if transferErr == nil {
		t.Fatal("reentrant TransferToVariant unexpectedly succeeded")
	}
	if transferred != 0 {
		t.Fatalf("reentrant transferred pointer = %#x, want zero", transferred)
	}
	if array.Pointer() != pointer || array.closed || array.closing || array.activeReads != 0 {
		t.Fatalf("array state after rejected transfer: pointer=%#x closed=%v closing=%v activeReads=%d", array.Pointer(), array.closed, array.closing, array.activeReads)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close: %v", err)
	}
	if destroyCalls != 1 || array.Pointer() != 0 {
		t.Fatalf("cleanup after rejected transfer: destroys=%d pointer=%#x, want 1/0", destroyCalls, array.Pointer())
	}
}
