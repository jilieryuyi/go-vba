//go:build windows && amd64

package runtime

import (
	"reflect"
	"testing"
	"unsafe"
)

func TestNativeSAFEARRAYBOUNDABISize(t *testing.T) {
	if got := NativeSAFEARRAYBoundSize(); got != 8 {
		t.Fatalf("SAFEARRAYBOUND size = %d, want 8", got)
	}
}

func TestSafeArrayIndicesUseRowMajorBounds(t *testing.T) {
	bounds := []ArrayBound{{Lower: 2, Upper: 3}, {Lower: -1, Upper: 1}}
	cases := [][]int32{
		{2, -1}, {2, 0}, {2, 1},
		{3, -1}, {3, 0}, {3, 1},
	}
	for i, want := range cases {
		if got := safeArrayIndices(i, bounds); !reflect.DeepEqual(got, want) {
			t.Fatalf("flat index %d = %v, want %v", i, got, want)
		}
	}
	if got := unsafe.Sizeof(nativeSAFEARRAYBOUND{}); got != 8 {
		t.Fatalf("native SAFEARRAYBOUND size = %d, want 8", got)
	}
}

func TestBuildNativeAutomationSafeArrayRejectsInvalidValues(t *testing.T) {
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationSafeArray(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)}, &scope); err == nil {
		t.Fatal("SAFEARRAY builder accepted scalar")
	}
	if _, err := BuildNativeAutomationSafeArray(AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant, Value: []AutomationValue{{VARTYPE: AutomationVTBSTR, Value: "x"}}}, &scope); err == nil {
		t.Fatal("SAFEARRAY builder accepted missing bounds")
	}
}

func TestNativeAutomationSafeArrayTransferRequiresOwnedScope(t *testing.T) {
	array := &NativeAutomationSafeArray{pointer: 1}
	if _, err := array.TransferToVariant(); err == nil {
		t.Fatal("SAFEARRAY transfer without registered ownership succeeded")
	}
}


func TestNativeAutomationSafeArrayCloseCanRetryDestroyFailure(t *testing.T) {
	original := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = original }()
	calls := 0
	var received uintptr
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		calls++
		received = pointer
		if calls == 1 {
			return uintptr(uint32(0x80004005)) // E_FAIL
		}
		return 0
	}
	array := &NativeAutomationSafeArray{pointer: 0x1234}
	if err := array.Close(); err == nil {
		t.Fatal("first Close succeeded despite SafeArrayDestroy failure")
	}
	if array.pointer != 0x1234 || array.closed {
		t.Fatalf("failed destroy lost ownership: pointer=%#x closed=%v", array.pointer, array.closed)
	}
	if err := array.Close(); err != nil {
		t.Fatalf("second Close retry: %v", err)
	}
	if received != 0x1234 || calls != 2 {
		t.Fatalf("destroy pointer=%#x calls=%d, want %#x and 2", received, calls, 0x1234)
	}
	if array.pointer != 0 || !array.closed {
		t.Fatalf("successful retry did not clear ownership: pointer=%#x closed=%v", array.pointer, array.closed)
	}
	if err := array.Close(); err != nil || calls != 2 {
		t.Fatalf("Close after success: err=%v calls=%d", err, calls)
	}
}
