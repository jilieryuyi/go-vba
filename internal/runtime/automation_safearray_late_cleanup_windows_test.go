//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unsafe"
)

func TestBuildNativeAutomationSafeArrayClosedScopeRetriesLateVariantCleanupOnce(t *testing.T) {
	originalPut, originalClear := safeArrayPutElementCall, variantClearCall
	defer func() {
		safeArrayPutElementCall, variantClearCall = originalPut, originalClear
	}()

	var scope AutomationResourceScope
	putCalls, clearCalls := 0, 0
	safeArrayPutElementCall = func(_ uintptr, _ unsafe.Pointer, _ unsafe.Pointer) uintptr {
		putCalls++
		if putCalls == 1 {
			// Close after the first temporary VARIANT has been registered.
			// The second element therefore exercises Own's late-registration
			// cleanup path against an already-closed scope.
			if err := scope.Close(); err != nil {
				t.Fatalf("close scope during first insertion: %v", err)
			}
		}
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		if pointer == nil {
			t.Fatal("VariantClear received a nil VARIANT pointer")
		}
		clearCalls++
		if clearCalls == 2 {
			return uintptr(uint32(0x80004005))
		}
		return originalClear(pointer)
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTI4, Value: int32(10)},
			{VARTYPE: AutomationVTBSTR, Value: "late registration BSTR"},
		},
	}
	_, err := BuildNativeAutomationSafeArray(value, &scope)
	if err == nil || !strings.Contains(err.Error(), "late resource cleanup failed") {
		t.Fatalf("BuildNativeAutomationSafeArray error=%v, want retained late-cleanup failure", err)
	}
	if putCalls != 1 {
		t.Fatalf("SafeArrayPutElement calls=%d, want 1", putCalls)
	}
	if clearCalls != 2 {
		t.Fatalf("VariantClear calls after build=%d, want 2 (one initial, one failed late cleanup)", clearCalls)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if clearCalls != 3 {
		t.Fatalf("VariantClear calls after retry=%d, want 3", clearCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after successful retry: %v", err)
	}
	if clearCalls != 3 {
		t.Fatalf("VariantClear repeated after success: calls=%d, want 3", clearCalls)
	}
}


func TestBuildNativeAutomationSafeArrayClosedScopeDoesNotRetryFailedDestroyImmediately(t *testing.T) {
	originalDestroy := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = originalDestroy }()

	var scope AutomationResourceScope
	if err := scope.Close(); err != nil { t.Fatal(err) }

	destroyCalls := 0
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if pointer == 0 { t.Fatal("SafeArrayDestroy received NULL") }
		destroyCalls++
		if destroyCalls == 1 { return uintptr(uint32(0x80004005)) }
		return originalDestroy(pointer)
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(7)}},
	}
	if _, err := BuildNativeAutomationSafeArray(value, &scope); err == nil || !strings.Contains(err.Error(), "late resource cleanup failed") {
		t.Fatalf("BuildNativeAutomationSafeArray error=%v, want late cleanup failure", err)
	}
	if destroyCalls != 1 {
		t.Fatalf("SafeArrayDestroy calls during build=%d, want exactly 1 attempt", destroyCalls)
	}

	if err := scope.Close(); err != nil { t.Fatalf("scope Close retry: %v", err) }
	if destroyCalls != 2 {
		t.Fatalf("SafeArrayDestroy calls after scope retry=%d, want 2", destroyCalls)
	}
	if err := scope.Close(); err != nil { t.Fatalf("scope Close after successful retry: %v", err) }
	if destroyCalls != 2 {
		t.Fatalf("SafeArrayDestroy repeated after success: calls=%d, want 2", destroyCalls)
	}
}


func TestFailedNestedSafeArrayTransferRetainsChildScopeForCleanupRetry(t *testing.T) {
	transferErr := errors.New("injected nested SAFEARRAY transfer failure")
	cleanupErr := errors.New("injected nested SAFEARRAY destroy failure")
	child := &AutomationResourceScope{}
	parent := &AutomationResourceScope{}
	cleanupCalls := 0
	if _, err := child.Own(func() error {
		cleanupCalls++
		if cleanupCalls == 1 {
			return cleanupErr
		}
		return nil
	}); err != nil {
		t.Fatalf("register nested cleanup: %v", err)
	}

	// Match BuildNativeAutomationSafeArray: the parent owns the child
	// scope before nested construction or transfer can fail.
	if _, err := parent.Own(child.Close); err != nil {
		t.Fatalf("register child scope with parent: %v", err)
	}
	closeErr := child.Close()
	if closeErr == nil || !errors.Is(closeErr, cleanupErr) {
		t.Fatalf("child scope Close error = %v, want nested cleanup failure", closeErr)
	}
	gotErr := errors.Join(transferErr, closeErr)
	if !errors.Is(gotErr, transferErr) || !errors.Is(gotErr, cleanupErr) {
		t.Fatalf("transfer cleanup error = %v, want transfer and cleanup causes", gotErr)
	}
	if cleanupCalls != 1 {
		t.Fatalf("nested cleanup calls before parent retry = %d, want 1", cleanupCalls)
	}
	if status := parent.Status(); status.OwnedResources != 1 || status.PendingResources != 1 {
		t.Fatalf("parent scope status after failed nested cleanup = %+v, want one pending child-scope cleanup", status)
	}

	if err := parent.Close(); err != nil {
		t.Fatalf("parent scope cleanup retry: %v", err)
	}
	if cleanupCalls != 2 {
		t.Fatalf("nested cleanup calls after parent retry = %d, want 2", cleanupCalls)
	}
	if status := parent.Status(); !status.CleanupComplete {
		t.Fatalf("parent scope not fully cleaned after retry: %+v", status)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("idempotent parent Close: %v", err)
	}
	if cleanupCalls != 2 {
		t.Fatalf("idempotent parent Close repeated nested cleanup: %d calls", cleanupCalls)
	}
}

func TestBuildNativeAutomationSafeArrayRetainsNestedVariantClearFailureAfterPut(t *testing.T) {
	originalCreate, originalPut := safeArrayCreateCall, safeArrayPutElementCall
	originalClear, originalDestroy := variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall = originalCreate, originalPut
		variantClearCall, safeArrayDestroyCall = originalClear, originalDestroy
	}()

	const (
		outerPointer  = uintptr(0xA600)
		nestedPointer = uintptr(0xB700)
	)
	createCalls, putCalls, clearCalls := 0, 0, 0
	destroyed := make([]uintptr, 0, 2)
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) {
		createCalls++
		if createCalls == 1 {
			return outerPointer, nil
		}
		if createCalls == 2 {
			return nestedPointer, nil
		}
		return 0, fmt.Errorf("unexpected SafeArrayCreate call %d", createCalls)
	}
	safeArrayPutElementCall = func(pointer uintptr, _ unsafe.Pointer, value unsafe.Pointer) uintptr {
		if value == nil {
			t.Fatal("SafeArrayPutElement received nil VARIANT")
		}
		if pointer == nestedPointer {
			// Recursive construction first inserts the nested scalar. It is
			// not the outer VARIANT insertion this regression is counting.
			return 0
		}
		if pointer != outerPointer {
			t.Fatalf("SafeArrayPutElement descriptor=%#x, want nested or outer descriptor", pointer)
		}
		putCalls++
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		if AutomationVARTYPE(layout.vt) != AutomationVTArray|AutomationVTVariant {
			t.Fatalf("temporary VARTYPE=%#x, want nested VT_ARRAY|VT_VARIANT", layout.vt)
		}
		if got := uintptr(binary.LittleEndian.Uint64(layout.unionBytes())); got != nestedPointer {
			t.Fatalf("temporary nested pointer=%#x, want %#x", got, nestedPointer)
		}
		if clearCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		if hr := safeArrayDestroyCall(nestedPointer); int32(uint32(hr)) < 0 {
			return hr
		}
		*layout = nativeVARIANTARGLayout{}
		return 0
	}
	outerDestroyPanics := true
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyed = append(destroyed, pointer)
		if pointer != outerPointer && pointer != nestedPointer {
			t.Fatalf("SafeArrayDestroy pointer=%#x is unknown", pointer)
		}
		if pointer == outerPointer && outerDestroyPanics {
			outerDestroyPanics = false
			panic("injected outer SafeArrayDestroy panic after nested cleanup")
		}
		return 0
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
			Value:   []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(8)}},
		}},
	}
	scope := &AutomationResourceScope{}
	if _, err := BuildNativeAutomationSafeArray(value, scope); err == nil {
		t.Fatal("BuildNativeAutomationSafeArray succeeded, want temporary VariantClear failure")
	}
	if createCalls != 2 || putCalls != 1 || clearCalls != 1 {
		t.Fatalf("construction calls: create=%d put=%d clear=%d, want 2/1/1", createCalls, putCalls, clearCalls)
	}
	if status := scope.Status(); status.PendingResources == 0 {
		t.Fatalf("scope status after failed temporary clear = %+v, want retained cleanup", status)
	}

	firstCloseErr := scope.Close()
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(firstCloseErr, &panicErr) {
		t.Fatalf("first scope Close error=%v, want outer SafeArrayDestroy panic", firstCloseErr)
	}
	if clearCalls != 2 || len(destroyed) != 2 || destroyed[0] != nestedPointer || destroyed[1] != outerPointer {
		t.Fatalf("first Close cleanup: clear=%d destroyed=%#v, want nested success then outer panic", clearCalls, destroyed)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry of outer descriptor: %v", err)
	}
	if clearCalls != 2 {
		t.Fatalf("VariantClear calls after outer retry=%d, want unchanged 2", clearCalls)
	}
	if len(destroyed) != 3 || destroyed[2] != outerPointer {
		t.Fatalf("SafeArrayDestroy order after retry = %#v, want nested, outer panic, outer retry", destroyed)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope Close: %v", err)
	}
	if clearCalls != 2 || len(destroyed) != 3 {
		t.Fatalf("idempotent Close repeated cleanup: clear=%d destroyed=%#v", clearCalls, destroyed)
	}
}
