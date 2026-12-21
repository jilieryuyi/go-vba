//go:build windows && amd64

package runtime

import (
	"errors"
	"strings"
	"testing"
)

func TestBuildNativeAutomationSafeArrayClosedScopeRetriesLateVariantCleanupOnce(t *testing.T) {
	originalPut, originalClear := safeArrayPutElementCall, variantClearCall
	defer func() {
		safeArrayPutElementCall, variantClearCall = originalPut, originalClear
	}()

	var scope AutomationResourceScope
	putCalls, clearCalls := 0, 0
	safeArrayPutElementCall = func(_, _, _ uintptr) uintptr {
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
	safeArrayDestroyCall = func(pointer unsafe.Pointer) uintptr {
		if pointer == nil { t.Fatal("SafeArrayDestroy received NULL") }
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

	gotErr := retainFailedNestedSafeArrayScope(parent, child, transferErr)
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
