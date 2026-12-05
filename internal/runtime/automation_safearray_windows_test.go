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
