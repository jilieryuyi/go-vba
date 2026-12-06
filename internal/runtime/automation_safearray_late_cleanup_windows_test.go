//go:build windows && amd64

package runtime

import (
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
	variantClearCall = func(pointer uintptr) uintptr {
		if pointer == 0 {
			t.Fatal("VariantClear received a nil VARIANT pointer")
		}
		clearCalls++
		if clearCalls == 2 {
			return uintptr(uint32(0x80004005))
		}
		return 0
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTI4, Value: int32(10)},
			{VARTYPE: AutomationVTI4, Value: int32(20)},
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
	_ = unsafe.Sizeof(nativeVARIANTARGLayout{})
}
