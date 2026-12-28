//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"
)

type nativeSafeArrayTestCOMObject struct { vtable unsafe.Pointer }

func newNativeSafeArrayTestCOMObject(t *testing.T, vtable *[3]uintptr) uintptr {
	object := &nativeSafeArrayTestCOMObject{vtable: unsafe.Pointer(&vtable[0])}
	t.Cleanup(func() { runtime.KeepAlive(object) })
	return uintptr(unsafe.Pointer(object))
}

func TestNativeSAFEARRAYBOUNDABISize(t *testing.T) {
	if got := NativeSAFEARRAYBoundSize(); got != 8 {
		t.Fatalf("SAFEARRAYBOUND size = %d, want 8", got)
	}
}

func TestSafeArrayIndicesUseRowMajorBounds(t *testing.T) {
	bounds := []ArrayBound{{Lower: 2, Upper: 3}, {Lower: -1, Upper: 1}}
	cases := [][]int32{
		{-1, 2}, {0, 2}, {1, 2},
		{-1, 3}, {0, 3}, {1, 3},
	}
	for i, want := range cases {
		if got := safeArrayIndices(i, bounds); !reflect.DeepEqual(got, want) {
			t.Fatalf("flat index %d = %v, want %v", i, got, want)
		}
	}

	// Three unequal dimensions with distinct lower bounds make accidental
	// dimension-order preservation observable at every coordinate.
	threeDimensional := []ArrayBound{
		{Lower: 4, Upper: 5},
		{Lower: -2, Upper: 0},
		{Lower: 7, Upper: 8},
	}
	threeDimensionalCases := [][]int32{
		{7, -2, 4}, {8, -2, 4}, {7, -1, 4}, {8, -1, 4}, {7, 0, 4}, {8, 0, 4},
		{7, -2, 5}, {8, -2, 5}, {7, -1, 5}, {8, -1, 5}, {7, 0, 5}, {8, 0, 5},
	}
	for i, want := range threeDimensionalCases {
		if got := safeArrayIndices(i, threeDimensional); !reflect.DeepEqual(got, want) {
			t.Fatalf("3D flat index %d = %v, want COM order %v", i, got, want)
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


func TestReadNativeSafeArrayBoundsRestoresPortableDimensionOrder(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
	}()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 2, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, dimension uintptr, output unsafe.Pointer) uintptr {
		bounds := map[uintptr]int32{1: -2, 2: 10}
		*(*int32)(output) = bounds[dimension]
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, dimension uintptr, output unsafe.Pointer) uintptr {
		bounds := map[uintptr]int32{1: 0, 2: 12}
		*(*int32)(output) = bounds[dimension]
		return 0
	}
	got, err := readNativeSafeArrayBounds(0x44)
	if err != nil {
		t.Fatal(err)
	}
	want := []ArrayBound{{Lower: 10, Upper: 12}, {Lower: -2, Upper: 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("bounds=%v want %v", got, want)
	}
	count, err := arrayElementCount(got)
	if err != nil || count != 9 {
		t.Fatalf("element count=%d err=%v, want 9", count, err)
	}
}

func TestReadNativeSafeArrayBoundsReportsDimensionHRESULT(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
	}()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 2, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, dimension uintptr, output unsafe.Pointer) uintptr {
		if dimension == 2 {
			return uintptr(uint32(0x80004005))
		}
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 1
		return 0
	}
	if _, err := readNativeSafeArrayBounds(0x44); err == nil || !strings.Contains(err.Error(), "dimension 2") {
		t.Fatalf("bounds error=%v, want dimension 2 HRESULT", err)
	}
}

func TestReadNativeSafeArrayBoundsRejectsInvertedBounds(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
	}()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 5
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 4
		return 0
	}
	if _, err := readNativeSafeArrayBounds(0x44); err == nil || !strings.Contains(err.Error(), "invalid bounds") {
		t.Fatalf("bounds error=%v, want invalid-bounds error", err)
	}
}

func TestNativeAutomationSafeArrayElementReportsGetElementHRESULT(t *testing.T) {
	oldDim, oldLower, oldUpper, oldGet := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall, safeArrayGetElementCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall, safeArrayGetElementCall = oldDim, oldLower, oldUpper, oldGet
	}()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	calls := 0
safeArrayGetElementCall = func(_ uintptr, _ unsafe.Pointer, _ unsafe.Pointer) uintptr {
		calls++
		return uintptr(uint32(0x80004005))
	}
	array := &NativeAutomationSafeArray{pointer: 0x44}
	if _, err := array.Element(0); err == nil || !strings.Contains(err.Error(), "SafeArrayGetElement") {
		t.Fatalf("Element error=%v, want GetElement HRESULT", err)
	}
	if calls != 1 {
		t.Fatalf("SafeArrayGetElement calls=%d, want 1", calls)
	}
}


func TestNativeAutomationSafeArrayElementUsesCOMDimensionOrder(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
	}()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 3, 0 }
	lowers := []int32{7, -2, 4}
	uppers := []int32{8, 0, 5}
	safeArrayGetLBoundCall = func(_ uintptr, dimension uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = lowers[int(dimension)-1]
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, dimension uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = uppers[int(dimension)-1]
		return 0
	}
	var received [3]int32
	safeArrayGetElementCall = func(_ uintptr, indices, output unsafe.Pointer) uintptr {
		copy(received[:], unsafe.Slice((*int32)(indices), 3))
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		binary.LittleEndian.PutUint32(layout.unionBytes()[:4], 99)
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		*(*nativeVARIANTARGLayout)(pointer) = nativeVARIANTARGLayout{}
		return 0
	}
	array := &NativeAutomationSafeArray{pointer: 0x4455}
	value, err := array.Element(7)
	if err != nil {
		t.Fatalf("Element(7): %v", err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(99) {
		t.Fatalf("decoded element=%#v, want VT_I4 99", value)
	}
	want := [3]int32{8, -2, 5}
	if received != want {
		t.Fatalf("SafeArrayGetElement indices=%v, want COM right-most-first %v", received, want)
	}
}

func TestBuildNativeAutomationSafeArrayPutElementUsesCOMDimensionOrder(t *testing.T) {
	oldCreate, oldPut, oldClear, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall = oldCreate, oldPut
		variantClearCall, safeArrayDestroyCall = oldClear, oldDestroy
	}()
	const arrayPointer = uintptr(0x556677)
	safeArrayCreateCall = func(vartype, dimensions uintptr, bounds unsafe.Pointer) (uintptr, error) {
		if vartype != uintptr(AutomationVTVariant) || dimensions != 3 || bounds == nil {
			t.Fatalf("SafeArrayCreate args: vartype=%#x dimensions=%d bounds=%p", vartype, dimensions, bounds)
		}
		// SAFEARRAYBOUND is stored in reverse portable dimension order.
		nativeBounds := unsafe.Slice((*nativeSAFEARRAYBOUND)(bounds), 3)
		wantBounds := []nativeSAFEARRAYBOUND{{elements: 2, lower: 7}, {elements: 3, lower: -2}, {elements: 2, lower: 4}}
		if !reflect.DeepEqual(nativeBounds, wantBounds) {
			t.Fatalf("native bounds=%v, want %v", nativeBounds, wantBounds)
		}
		return arrayPointer, nil
	}
	var received [][]int32
	safeArrayPutElementCall = func(got uintptr, indices, _ unsafe.Pointer) uintptr {
		if got != arrayPointer { t.Fatalf("SafeArrayPutElement array=%#x, want %#x", got, arrayPointer) }
		received = append(received, append([]int32(nil), unsafe.Slice((*int32)(indices), 3)...))
		return 0
	}
	variantClearCall = func(unsafe.Pointer) uintptr { return 0 }
	safeArrayDestroyCall = func(uintptr) uintptr { return 0 }

	items := make([]AutomationValue, 12)
	for i := range items {
		items[i] = AutomationValue{VARTYPE: AutomationVTI4, Value: int32(i)}
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 4, Upper: 5}, {Lower: -2, Upper: 0}, {Lower: 7, Upper: 8}},
		Value: items,
	}
	var scope AutomationResourceScope
	array, err := BuildNativeAutomationSafeArray(value, &scope)
	if err != nil { t.Fatalf("BuildNativeAutomationSafeArray: %v", err) }
	if err := scope.Close(); err != nil { t.Fatalf("scope.Close: %v", err) }
	if len(received) != 12 { t.Fatalf("SafeArrayPutElement calls=%d, want 12", len(received)) }
	wantFirst := []int32{7, -2, 4}
	wantLast := []int32{8, 0, 5}
	if !reflect.DeepEqual(received[0], wantFirst) || !reflect.DeepEqual(received[11], wantLast) {
		t.Fatalf("first/last COM indices=%v/%v, want %v/%v", received[0], received[11], wantFirst, wantLast)
	}
	if array.Pointer() != 0 { t.Fatal("array pointer remains non-zero after scope cleanup") }
}

func TestNativeAutomationSafeArrayThreeDimensionalPutGetRoundTrip(t *testing.T) {
	oldCreate, oldPut := safeArrayCreateCall, safeArrayPutElementCall
	oldDim, oldLower, oldUpper, oldGet := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall, safeArrayGetElementCall
	oldClear, oldDestroy := variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall = oldCreate, oldPut
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall, safeArrayGetElementCall = oldDim, oldLower, oldUpper, oldGet
		variantClearCall, safeArrayDestroyCall = oldClear, oldDestroy
	}()

	const arrayPointer = uintptr(0x667788)
	lowers := []int32{7, -2, 4}
	uppers := []int32{8, 0, 5}
	stored := make(map[[3]int32]int32, 12)
	safeArrayCreateCall = func(_, dimensions uintptr, _ unsafe.Pointer) (uintptr, error) {
		if dimensions != 3 { t.Fatalf("SafeArrayCreate dimensions=%d, want 3", dimensions) }
		return arrayPointer, nil
	}
	safeArrayPutElementCall = func(got uintptr, indices, element unsafe.Pointer) uintptr {
		if got != arrayPointer { t.Fatalf("PutElement array=%#x", got) }
		var key [3]int32
		copy(key[:], unsafe.Slice((*int32)(indices), 3))
		layout := (*nativeVARIANTARGLayout)(element)
		if AutomationVARTYPE(layout.vt) != AutomationVTI4 { t.Fatalf("PutElement VARTYPE=%#x", layout.vt) }
		stored[key] = int32(binary.LittleEndian.Uint32(layout.unionBytes()[:4]))
		return 0
	}
	safeArrayGetDimCall = func(got uintptr) (uintptr, uintptr) {
		if got != arrayPointer { t.Fatalf("GetDim array=%#x", got) }
		return 3, 0
	}
	safeArrayGetLBoundCall = func(_ uintptr, dimension uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = lowers[int(dimension)-1]
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, dimension uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = uppers[int(dimension)-1]
		return 0
	}
	safeArrayGetElementCall = func(got uintptr, indices, output unsafe.Pointer) uintptr {
		if got != arrayPointer { t.Fatalf("GetElement array=%#x", got) }
		var key [3]int32
		copy(key[:], unsafe.Slice((*int32)(indices), 3))
		value, ok := stored[key]
		if !ok { t.Fatalf("GetElement missing stored coordinate %v", key) }
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		binary.LittleEndian.PutUint32(layout.unionBytes()[:4], uint32(value))
		return 0
	}
	variantClearCall = func(unsafe.Pointer) uintptr { return 0 }
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != arrayPointer { t.Fatalf("SafeArrayDestroy array=%#x", got) }
		return 0
	}

	items := make([]AutomationValue, 12)
	for i := range items { items[i] = AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1000+i*17)} }
	input := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 4, Upper: 5}, {Lower: -2, Upper: 0}, {Lower: 7, Upper: 8}},
		Value: items,
	}
	var scope AutomationResourceScope
	array, err := BuildNativeAutomationSafeArray(input, &scope)
	if err != nil { t.Fatalf("BuildNativeAutomationSafeArray: %v", err) }
	if len(stored) != len(items) { t.Fatalf("stored coordinates=%d, want %d", len(stored), len(items)) }
	// Independently verify every COM coordinate. For this 2x3x2 shape,
	// the right-most portable dimension varies fastest and occupies rgIndices[0].
	for flat, item := range items {
		wantKey := [3]int32{
			7 + int32(flat%2),
			-2 + int32((flat/2)%3),
			4 + int32(flat/6),
		}
		if got, ok := stored[wantKey]; !ok || got != item.Value.(int32) {
			t.Fatalf("stored coordinate %v=%d present=%v, want value %v", wantKey, got, ok, item.Value)
		}
	}

	for flat, want := range items {
		got, err := array.Element(flat)
		if err != nil { t.Fatalf("Element(%d): %v", flat, err) }
		if got.VARTYPE != AutomationVTI4 || got.Value != want.Value {
			t.Fatalf("Element(%d)=%#v, want %#v", flat, got, want)
		}
	}
	if err := scope.Close(); err != nil { t.Fatalf("scope.Close: %v", err) }
	if array.Pointer() != 0 { t.Fatal("SAFEARRAY pointer remains non-zero after cleanup") }
}

func TestNativeSafeArrayBoundsPreservesSignedLONGEndpoints(t *testing.T) {
	bounds := []ArrayBound{
		{Lower: -1 << 31, Upper: -1 << 31},
		{Lower: 1<<31 - 1, Upper: 1<<31 - 1},
	}
	got, err := nativeSafeArrayBounds(bounds)
	if err != nil {
		t.Fatalf("valid signed LONG endpoints rejected: %v", err)
	}
	want := []nativeSAFEARRAYBOUND{
		{elements: 1, lower: 1<<31 - 1},
		{elements: 1, lower: -1 << 31},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("native bounds = %+v, want %+v", got, want)
	}
	if indices := safeArrayIndices(0, bounds); !reflect.DeepEqual(indices, []int32{1<<31 - 1, -1 << 31}) {
		t.Fatalf("COM indices = %v, want [%d %d]", indices, int32(1<<31-1), int32(-1<<31))
	}
}

func TestNativeSafeArrayBoundsReversesDimensionsAndValidatesLONG(t *testing.T) {
	portable := []ArrayBound{{Lower: 2, Upper: 3}, {Lower: -1, Upper: 1}}
	got, err := nativeSafeArrayBounds(portable)
	if err != nil {
		t.Fatal(err)
	}
	want := []nativeSAFEARRAYBOUND{{elements: 3, lower: -1}, {elements: 2, lower: 2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("native bounds=%+v want %+v", got, want)
	}
	for _, bound := range []ArrayBound{
		{Lower: 0, Upper: 1 << 31},
		{Lower: -(1 << 31) - 1, Upper: -(1 << 31)},
	} {
		if _, err := nativeSafeArrayBounds([]ArrayBound{bound}); err == nil {
			t.Fatalf("accepted out-of-range Windows LONG bound %+v", bound)
		}
	}
	if _, err := nativeSafeArrayBounds(make([]ArrayBound, maxArrayDimensions+1)); err == nil {
		t.Fatalf("accepted SAFEARRAY rank above portable limit %d", maxArrayDimensions)
	}
	if _, err := nativeSafeArrayBounds([]ArrayBound{{Lower: 0, Upper: maxArrayElements}}); err == nil {
		t.Fatal("accepted SAFEARRAY exceeding total runtime element limit")
	}
}


func TestReadNativeSafeArrayBoundsReportsUBoundHRESULT(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
	}()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, _ unsafe.Pointer) uintptr {
		return uintptr(uint32(0x80004005))
	}
	if _, err := readNativeSafeArrayBounds(0x44); err == nil || !strings.Contains(err.Error(), "SafeArrayGetUBound") {
		t.Fatalf("bounds error=%v, want UBound HRESULT", err)
	}
}

func TestReadNativeSafeArrayBoundsRejectsZeroDimensionDescriptor(t *testing.T) {
	oldDim := safeArrayGetDimCall
	defer func() { safeArrayGetDimCall = oldDim }()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 0, 0 }
	if _, err := readNativeSafeArrayBounds(0x44); err == nil || !strings.Contains(err.Error(), "returned zero") {
		t.Fatalf("bounds error=%v, want zero-dimension error", err)
	}
}


func TestNativeAutomationSafeArrayElementRetriesFailedTemporaryVariantClear(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear, oldDestroy := safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall = oldGet, oldClear, oldDestroy
	}()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
safeArrayGetElementCall = func(_ uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		*(*int32)(unsafe.Pointer(&layout.alignment)) = 42
		return 0
	}
	var clearCalls, destroyCalls int
	var clearedPointer uintptr
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		clearedPointer = uintptr(pointer)
		if clearCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		return 0
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyCalls++
		if pointer != 0x44 {
			t.Fatalf("SafeArrayDestroy pointer=%#x, want 0x44", pointer)
		}
		return 0
	}

	array := &NativeAutomationSafeArray{pointer: 0x44}
	if _, err := array.Element(0); err == nil || !strings.Contains(err.Error(), "VariantClear SAFEARRAY element") {
		t.Fatalf("Element error=%v, want temporary VariantClear failure", err)
	}
	if len(array.pendingScopes) != 1 {
		t.Fatalf("pending cleanup scopes=%d, want 1", len(array.pendingScopes))
	}
	if clearCalls != 1 {
		t.Fatalf("initial VariantClear calls=%d, want 1", clearCalls)
	}
	if err := array.Close(); err != nil {
		t.Fatalf("Close should retry temporary cleanup: %v", err)
	}
	if clearCalls != 2 || destroyCalls != 1 {
		t.Fatalf("clear calls=%d destroy calls=%d, want 2 and 1", clearCalls, destroyCalls)
	}
	if clearedPointer == 0 {
		t.Fatal("VariantClear received a nil temporary VARIANT address")
	}
	if len(array.pendingScopes) != 0 || array.pointer != 0 || !array.closed {
		t.Fatalf("cleanup state pending=%d pointer=%#x closed=%v", len(array.pendingScopes), array.pointer, array.closed)
	}
}


func TestBuildNativeAutomationSafeArrayRetriesFailedTemporaryVariantClearFromScope(t *testing.T) {
	originalClear, originalDestroy := variantClearCall, safeArrayDestroyCall
	defer func() {
		variantClearCall, safeArrayDestroyCall = originalClear, originalDestroy
	}()
	clearCalls, destroyCalls := 0, 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		if clearCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		return originalClear(pointer)
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyCalls++
		return originalDestroy(pointer)
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value:   []AutomationValue{{VARTYPE: AutomationVTBSTR, Value: "scope-owned"}},
	}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationSafeArray(value, &scope); err == nil || !strings.Contains(err.Error(), "VariantClear temporary SAFEARRAY element") {
		t.Fatalf("BuildNativeAutomationSafeArray error=%v, want injected temporary clear failure", err)
	}
	if clearCalls != 1 {
		t.Fatalf("initial temporary VariantClear calls=%d, want 1", clearCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close should retry temporary clear and destroy array: %v", err)
	}
	if clearCalls != 2 || destroyCalls != 1 {
		t.Fatalf("VariantClear calls=%d SafeArrayDestroy calls=%d, want 2 and 1", clearCalls, destroyCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after successful cleanup: %v", err)
	}
	if clearCalls != 2 || destroyCalls != 1 {
		t.Fatalf("cleanup repeated after success: VariantClear=%d SafeArrayDestroy=%d", clearCalls, destroyCalls)
	}
}


func TestNativeAutomationSafeArrayElementWithClosedScopeDoesNotDoubleClear(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
	}()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
safeArrayGetElementCall = func(_ uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		*(*int32)(unsafe.Pointer(&layout.alignment)) = 7
		return 0
	}
	clearCalls := 0
	variantClearCall = func(unsafe.Pointer) uintptr {
		clearCalls++
		return 0
	}
	var scope AutomationResourceScope
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	array := &NativeAutomationSafeArray{pointer: 0x55}
	if _, err := array.ElementWithScope(0, &scope); err == nil || !strings.Contains(err.Error(), "already closed") {
		t.Fatalf("ElementWithScope error=%v, want closed-scope registration error", err)
	}
	if clearCalls != 1 {
		t.Fatalf("VariantClear calls=%d, want exactly one immediate cleanup", clearCalls)
	}
}


func TestNativeAutomationSafeArrayElementRejectsScopeWithPendingCleanup(t *testing.T) {
	originalDim := safeArrayGetDimCall
	defer func() { safeArrayGetDimCall = originalDim }()

	dimCalls := 0
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) {
		dimCalls++
		return 1, 0
	}
	cleanupErr := errors.New("retained scope cleanup failure")
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error { return cleanupErr }); err != nil {
		t.Fatalf("register scope cleanup: %v", err)
	}
	if err := scope.Close(); !errors.Is(err, cleanupErr) {
		t.Fatalf("scope.Close error=%v, want %v", err, cleanupErr)
	}

	array := &NativeAutomationSafeArray{pointer: 0x56}
	if _, err := array.ElementWithScope(0, &scope); !errors.Is(err, cleanupErr) {
		t.Fatalf("ElementWithScope error=%v, want retained cleanup error %v", err, cleanupErr)
	}
	if dimCalls != 0 {
		t.Fatalf("SafeArrayGetDim calls=%d, want no native access while scope cleanup is pending", dimCalls)
	}
}


func TestNativeAutomationSafeArrayPutFailureDefersDestroyUntilTemporaryVariantRetry(t *testing.T) {
	originalPut, originalClear, originalDestroy := safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall = originalPut, originalClear, originalDestroy
	}()
	putCalls, clearCalls, destroyCalls := 0, 0, 0
	var events []string
safeArrayPutElementCall = func(array uintptr, indices unsafe.Pointer, value unsafe.Pointer) uintptr {
		putCalls++
		if putCalls == 2 {
			events = append(events, "put-failed")
			return uintptr(uint32(0x80004005))
		}
		return originalPut(array, indices, value)
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		if clearCalls == 2 {
			events = append(events, "temporary-clear-failed")
			return uintptr(uint32(0x80004005))
		}
		if clearCalls == 3 {
			events = append(events, "temporary-clear-retried")
		}
		return originalClear(pointer)
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyCalls++
		if clearCalls < 3 {
			t.Fatalf("SafeArrayDestroy ran after only %d temporary VariantClear calls", clearCalls)
		}
		events = append(events, "array-destroyed")
		return originalDestroy(pointer)
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: -1, Upper: 0}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTBSTR, Value: "inserted before failure"},
			{VARTYPE: AutomationVTBSTR, Value: "put fails; temporary clear fails"},
		},
	}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationSafeArray(value, &scope); err == nil ||
		!strings.Contains(err.Error(), "SafeArrayPutElement element 1") ||
		!strings.Contains(err.Error(), "VariantClear temporary SAFEARRAY element 1") {
		t.Fatalf("BuildNativeAutomationSafeArray error=%v, want insertion and temporary cleanup failures", err)
	}
	if putCalls != 2 || clearCalls != 2 || destroyCalls != 0 {
		t.Fatalf("before scope retry: put=%d clear=%d destroy=%d, want 2, 2, 0", putCalls, clearCalls, destroyCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close should retry temporary VARIANT before destroying SAFEARRAY: %v", err)
	}
	if putCalls != 2 || clearCalls != 3 || destroyCalls != 1 {
		t.Fatalf("after scope retry: put=%d clear=%d destroy=%d, want 2, 3, 1", putCalls, clearCalls, destroyCalls)
	}
	if got, want := events, []string{"put-failed", "temporary-clear-failed", "temporary-clear-retried", "array-destroyed"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup event order=%v, want %v", got, want)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after successful cleanup: %v", err)
	}
	if clearCalls != 3 || destroyCalls != 1 {
		t.Fatalf("cleanup repeated after success: clear=%d destroy=%d", clearCalls, destroyCalls)
	}
}


func TestBuildNativeAutomationSafeArrayKeepsUnallocatedArrayAsNullPointer(t *testing.T) {
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Value:   []AutomationValue{},
	}
	var scope AutomationResourceScope
	array, err := BuildNativeAutomationSafeArray(value, &scope)
	if err != nil {
		t.Fatal(err)
	}
	if array == nil {
		t.Fatal("builder returned a nil owner; want an explicit unallocated-array wrapper")
	}
	if pointer := array.Pointer(); pointer != 0 {
		t.Fatalf("unallocated array pointer=%#x, want NULL", pointer)
	}
	pointer, err := array.TransferToVariant()
	if err != nil {
		t.Fatalf("TransferToVariant: %v", err)
	}
	if pointer != 0 {
		t.Fatalf("transferred pointer=%#x, want NULL for unallocated array", pointer)
	}
	if !array.closed {
		t.Fatal("zero-pointer transfer must close the wrapper")
	}
	if err := array.Close(); err != nil {
		t.Fatalf("Close after null transfer: %v", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after null transfer: %v", err)
	}
}

func TestNativeSafeArrayBoundsRejectsReversedExtremeLongEndpoints(t *testing.T) {
	// Unsigned subtraction wraps this reversed pair to a small positive count
	// unless endpoint ordering is validated before computing cElements.
	bound := ArrayBound{Lower: 1<<31 - 1, Upper: -(1 << 31)}
	if _, err := nativeSafeArrayBounds([]ArrayBound{bound}); err == nil {
		t.Fatalf("native SAFEARRAY bounds accepted reversed LONG endpoints %+v", bound)
	}
}

func TestNativeSafeArrayBoundsRejectsZeroElementDimension(t *testing.T) {
	// An inclusive portable bound with upper < lower would encode cElements=0.
	// SAFEARRAYBOUND.cElements is required to be nonzero by [MS-OAUT].
	if _, err := nativeSafeArrayBounds([]ArrayBound{{Lower: 0, Upper: -1}}); err == nil {
		t.Fatal("native SAFEARRAY bounds accepted a zero-element dimension")
	}
}


func TestBuildNativeAutomationSafeArrayCopiesDispatchAndUnknownReferences(t *testing.T) {
	oldCreate, oldPut, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall
	oldClear, oldAddRef, oldRelease := variantClearCall, nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall = oldCreate, oldPut, oldDestroy
		variantClearCall, nativeCOMAddRefCall, nativeCOMReleaseCall = oldClear, oldAddRef, oldRelease
	}()

	dispatchVTable := [3]uintptr{1, 2, 3}
	unknownVTable := [3]uintptr{4, 5, 6}
	dispatchPointer := newNativeSafeArrayTestCOMObject(t, &dispatchVTable)
	unknownPointer := newNativeSafeArrayTestCOMObject(t, &unknownVTable)
	dispatch, err := AdoptNativeAutomationDispatchReference(dispatchPointer)
	if err != nil { t.Fatal(err) }
	unknown, err := AdoptNativeAutomationUnknownReference(unknownPointer)
	if err != nil { t.Fatal(err) }

	addRefs := map[uintptr]int{}
	releases := map[uintptr]int{}
	nativeCOMAddRefCall = func(_ uintptr, pointer uintptr) uintptr {
		addRefs[pointer]++
		return uintptr(addRefs[pointer] + 1)
	}
	nativeCOMReleaseCall = func(_ uintptr, pointer uintptr) { releases[pointer]++ }

	const arrayPointer = uintptr(0x778800)
	safeArrayCreateCall = func(vartype, dimensions uintptr, bounds unsafe.Pointer) (uintptr, error) {
		if vartype != uintptr(AutomationVTVariant) { t.Fatalf("SAFEARRAY element VARTYPE=%#x", vartype) }
		if dimensions != 1 { t.Fatalf("SAFEARRAY dimensions=%d want 1", dimensions) }
		if bounds == nil { t.Fatal("SAFEARRAY bounds pointer is NULL") }
		return arrayPointer, nil
	}
	var copied []uintptr
safeArrayPutElementCall = func(gotArray uintptr, _ unsafe.Pointer, value unsafe.Pointer) uintptr {
		if gotArray != arrayPointer { t.Fatalf("SafeArrayPutElement array=%#x", gotArray) }
		layout := (*nativeVARIANTARGLayout)(value)
		pointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
		switch AutomationVARTYPE(layout.vt) {
		case AutomationVTDispatch, AutomationVTUnknown:
			if pointer == 0 { t.Fatal("object array element has NULL interface pointer") }
			copied = append(copied, pointer)
			// Model SafeArrayPutElement's independent copy of the interface
			// pointer. The temporary VARIANT is cleared immediately afterward.
			nativeCOMAddRefCall(2, pointer)
			return 0
		default:
			t.Fatalf("unexpected SAFEARRAY element VARTYPE %#x", layout.vt)
			return uintptr(uint32(0x80004005))
		}
	}
	variantClearCall = func(value unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(value)
		if layout.vt == uint16(AutomationVTDispatch) || layout.vt == uint16(AutomationVTUnknown) {
			pointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
			nativeCOMReleaseCall(3, pointer)
		}
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != arrayPointer { t.Fatalf("SafeArrayDestroy array=%#x", got) }
		for _, pointer := range copied { nativeCOMReleaseCall(3, pointer) }
		return 0
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: -2, Upper: -1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTDispatch, Value: dispatch},
			{VARTYPE: AutomationVTUnknown, Value: unknown},
		},
	}
	var scope AutomationResourceScope
	array, err := BuildNativeAutomationSafeArray(value, &scope)
	if err != nil { t.Fatal(err) }
	if array.Pointer() != arrayPointer { t.Fatalf("SAFEARRAY pointer=%#x", array.Pointer()) }
	if !reflect.DeepEqual(copied, []uintptr{dispatchPointer, unknownPointer}) { t.Fatalf("copied interface pointers=%#v", copied) }
	for _, pointer := range []uintptr{dispatchPointer, unknownPointer} {
		if addRefs[pointer] != 2 { t.Fatalf("AddRef calls for %#x=%d want 2 (temporary + array copy)", pointer, addRefs[pointer]) }
		if releases[pointer] != 1 { t.Fatalf("temporary VariantClear Release calls for %#x=%d want 1", pointer, releases[pointer]) }
	}
	if err := scope.Close(); err != nil { t.Fatalf("scope Close: %v", err) }
	for _, pointer := range []uintptr{dispatchPointer, unknownPointer} {
		if releases[pointer] != 2 { t.Fatalf("Release calls after array destruction for %#x=%d want 2", pointer, releases[pointer]) }
	}
	if err := dispatch.Close(); err != nil { t.Fatalf("close original IDispatch: %v", err) }
	if err := unknown.Close(); err != nil { t.Fatalf("close original IUnknown: %v", err) }
	for _, pointer := range []uintptr{dispatchPointer, unknownPointer} {
		if releases[pointer] != 3 { t.Fatalf("final Release calls for %#x=%d want 3", pointer, releases[pointer]) }
	}
}


// Close can be invoked concurrently through an explicit owner and its
// AutomationResourceScope. Only one caller may destroy the native pointer.
func TestNativeAutomationSafeArrayTransferRejectedAfterScopeCloseStarts(t *testing.T) {
	oldDestroy := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = oldDestroy }()

	const pointer = uintptr(0x9900aa)
	destroyCalls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		destroyCalls++
		return 0
	}

	var scope AutomationResourceScope
	array := &NativeAutomationSafeArray{pointer: pointer}
	resource, err := scope.Own(array.Close)
	if err != nil {
		t.Fatal(err)
	}
	array.resource = resource

	blockerStarted, releaseBlocker := make(chan struct{}), make(chan struct{})
	if _, err := scope.Own(func() error {
		close(blockerStarted)
		<-releaseBlocker
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	<-blockerStarted

	if transferred, err := array.TransferToVariant(); err == nil {
		t.Fatalf("TransferToVariant succeeded after scope close started: pointer=%#x", transferred)
	}
	if array.Pointer() != pointer {
		t.Fatalf("SAFEARRAY pointer changed after rejected transfer: %#x", array.Pointer())
	}
	if destroyCalls != 0 {
		t.Fatalf("SafeArrayDestroy ran before blocker release: %d", destroyCalls)
	}

	close(releaseBlocker)
	if err := <-closeDone; err != nil {
		t.Fatalf("scope.Close: %v", err)
	}
	if destroyCalls != 1 || array.Pointer() != 0 {
		t.Fatalf("final state: destroyCalls=%d pointer=%#x, want 1 and NULL", destroyCalls, array.Pointer())
	}
}

func TestNativeAutomationSafeArrayConcurrentCloseDestroysOnce(t *testing.T) {
	original := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = original }()

	const pointer = uintptr(0x991100)
	var mu sync.Mutex
	destroyCalls := 0
	firstDestroyStarted := make(chan struct{})
	releaseFirstDestroy := make(chan struct{})
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		mu.Lock()
		destroyCalls++
		call := destroyCalls
		mu.Unlock()
		if call == 1 {
			close(firstDestroyStarted)
			<-releaseFirstDestroy
		}
		return 0
	}

	array := &NativeAutomationSafeArray{pointer: pointer}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := array.Close(); err != nil {
			t.Errorf("first Close: %v", err)
		}
	}()
	<-firstDestroyStarted

	secondStarted := make(chan struct{})
	go func() {
		defer wg.Done()
		close(secondStarted)
		if err := array.Close(); err != nil {
			t.Errorf("second Close: %v", err)
		}
	}()
	<-secondStarted
	// Give the second caller an opportunity to enter Close while the first
	// native destroy is blocked. It must wait for the first cleanup attempt.
	time.Sleep(20 * time.Millisecond)
	close(releaseFirstDestroy)
	wg.Wait()

	mu.Lock()
	got := destroyCalls
	mu.Unlock()
	if got != 1 {
		t.Fatalf("SafeArrayDestroy calls=%d, want exactly 1", got)
	}
	if array.pointer != 0 || !array.closed {
		t.Fatalf("final state pointer=%#x closed=%v", array.pointer, array.closed)
	}
}


func TestNativeAutomationSafeArrayCloseWaitsForTransferToVariant(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
	}()

	const pointer = uintptr(0x992050)
	getDimStarted := make(chan struct{})
	releaseGetDim := make(chan struct{})
	safeArrayGetDimCall = func(got uintptr) (uintptr, uintptr) {
		if got != pointer {
			t.Errorf("SafeArrayGetDim pointer=%#x, want %#x", got, pointer)
		}
		close(getDimStarted)
		<-releaseGetDim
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

	var scope AutomationResourceScope
	resource, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatalf("register SAFEARRAY resource: %v", err)
	}
	array := &NativeAutomationSafeArray{pointer: pointer, resource: resource}

	lenDone := make(chan int, 1)
	go func() { lenDone <- array.Len() }()
	<-getDimStarted

	type transferResult struct {
		pointer uintptr
		err     error
	}
	transferDone := make(chan transferResult, 1)
	go func() {
		got, transferErr := array.TransferToVariant()
		transferDone <- transferResult{pointer: got, err: transferErr}
	}()

	deadline := time.Now().Add(2 * time.Second)
	for array.Pointer() != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := array.Pointer(); got != 0 {
		close(releaseGetDim)
		t.Fatalf("Pointer during transfer=%#x, want reserved zero", got)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- array.Close() }()
	select {
	case closeErr := <-closeDone:
		close(releaseGetDim)
		t.Fatalf("Close returned before transfer completed: %v", closeErr)
	case <-time.After(20 * time.Millisecond):
	}

	close(releaseGetDim)
	if got := <-lenDone; got != 1 {
		t.Fatalf("Len=%d, want 1", got)
	}
	transferred := <-transferDone
	if transferred.err != nil || transferred.pointer != pointer {
		t.Fatalf("TransferToVariant=(%#x, %v), want (%#x, nil)", transferred.pointer, transferred.err, pointer)
	}
	if closeErr := <-closeDone; closeErr != nil {
		t.Fatalf("Close after transfer: %v", closeErr)
	}
	if array.Pointer() != 0 || !array.closed {
		t.Fatalf("final array state pointer=%#x closed=%v, want transferred/closed", array.Pointer(), array.closed)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope.Close after transfer: %v", err)
	}
}

func TestNativeAutomationSafeArrayLenSerializesAgainstClose(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldDestroy := safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayDestroyCall = oldDestroy
	}()

	const pointer = uintptr(0x992100)
	getDimStarted := make(chan struct{})
	releaseGetDim := make(chan struct{})
	safeArrayGetDimCall = func(got uintptr) (uintptr, uintptr) {
		if got != pointer {
			t.Errorf("SafeArrayGetDim pointer=%#x, want %#x", got, pointer)
		}
		close(getDimStarted)
		<-releaseGetDim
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

	var destroyMu sync.Mutex
	destroyCalls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		destroyMu.Lock()
		destroyCalls++
		destroyMu.Unlock()
		return 0
	}

	array := &NativeAutomationSafeArray{pointer: pointer}
	lenDone := make(chan int, 1)
	go func() { lenDone <- array.Len() }()
	<-getDimStarted

	closeDone := make(chan error, 1)
	go func() { closeDone <- array.Close() }()

	// Close must reserve the descriptor before waiting for the active Len.
	deadline := time.Now().Add(2 * time.Second)
	for array.Pointer() != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := array.Pointer(); got != 0 {
		close(releaseGetDim)
		t.Fatalf("Pointer while Close drains Len=%#x, want zero", got)
	}
	destroyMu.Lock()
	beforeRelease := destroyCalls
	destroyMu.Unlock()
	if beforeRelease != 0 {
		close(releaseGetDim)
		t.Fatalf("SafeArrayDestroy ran during active Len: calls=%d", beforeRelease)
	}

	close(releaseGetDim)
	if got := <-lenDone; got != 1 {
		t.Fatalf("Len=%d, want 1", got)
	}
	if err := <-closeDone; err != nil {
		t.Fatalf("Close: %v", err)
	}
	destroyMu.Lock()
	gotDestroyCalls := destroyCalls
	destroyMu.Unlock()
	if gotDestroyCalls != 1 {
		t.Fatalf("SafeArrayDestroy calls=%d, want exactly one", gotDestroyCalls)
	}
	if array.Pointer() != 0 {
		t.Fatalf("Pointer after Close=%#x, want zero", array.Pointer())
	}
}

func TestNativeAutomationSafeArrayElementSerializesAgainstClose(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear, oldDestroy := safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall = oldGet, oldClear, oldDestroy
	}()

	const pointer = uintptr(0x992200)
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	getStarted, releaseGet := make(chan struct{}), make(chan struct{})
safeArrayGetElementCall = func(got uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		if got != pointer { t.Errorf("SafeArrayGetElement pointer=%#x, want %#x", got, pointer) }
		close(getStarted)
		<-releaseGet
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		*(*int32)(unsafe.Pointer(&layout.alignment)) = 19
		return 0
	}
	variantClearCall = func(unsafe.Pointer) uintptr { return 0 }
	var mu sync.Mutex
	destroyCalls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer { t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer) }
		mu.Lock()
		destroyCalls++
		mu.Unlock()
		return 0
	}

	array := &NativeAutomationSafeArray{pointer: pointer}
	elementDone := make(chan error, 1)
	go func() {
		value, err := array.Element(0)
		if err == nil && value.Value != int32(19) { err = fmt.Errorf("element value=%v, want 19", value.Value) }
		elementDone <- err
	}()
	<-getStarted
	closeDone := make(chan error, 1)
	closeStarted := make(chan struct{})
	go func() { close(closeStarted); closeDone <- array.Close() }()
	<-closeStarted
	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	beforeRelease := destroyCalls
	mu.Unlock()
	if beforeRelease != 0 { t.Fatalf("SafeArrayDestroy ran during active Element: calls=%d", beforeRelease) }

	close(releaseGet)
	if err := <-elementDone; err != nil { t.Fatalf("Element: %v", err) }
	if err := <-closeDone; err != nil { t.Fatalf("Close: %v", err) }
	mu.Lock()
	got := destroyCalls
	mu.Unlock()
	if got != 1 { t.Fatalf("SafeArrayDestroy calls=%d, want 1", got) }
	if array.Pointer() != 0 { t.Fatal("Pointer remains non-zero after Close") }
}


func TestNativeAutomationSafeArrayElementSerializesAgainstTransfer(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
	}()

	const pointer = uintptr(0x993300)
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	getStarted := make(chan struct{})
	releaseGet := make(chan struct{})
safeArrayGetElementCall = func(got uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayGetElement pointer=%#x, want %#x", got, pointer)
		}
		close(getStarted)
		<-releaseGet
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		*(*int32)(unsafe.Pointer(&layout.alignment)) = 23
		return 0
	}
	variantClearCall = func(unsafe.Pointer) uintptr { return 0 }

	array := &NativeAutomationSafeArray{pointer: pointer}
	var scope AutomationResourceScope
	resource, err := scope.Own(array.Close)
	if err != nil {
		t.Fatal(err)
	}
	array.resource = resource

	elementDone := make(chan error, 1)
	go func() {
		value, readErr := array.Element(0)
		if readErr == nil && value.Value != int32(23) {
			readErr = fmt.Errorf("element value=%v, want 23", value.Value)
		}
		elementDone <- readErr
	}()
	<-getStarted

	type transferResult struct {
		pointer uintptr
		err     error
	}
	transferDone := make(chan transferResult, 1)
	transferStarted := make(chan struct{})
	go func() {
		close(transferStarted)
		transferred, transferErr := array.TransferToVariant()
		transferDone <- transferResult{pointer: transferred, err: transferErr}
	}()
	<-transferStarted

	select {
	case result := <-transferDone:
		t.Fatalf("ownership transferred during active Element: pointer=%#x err=%v", result.pointer, result.err)
	case <-time.After(20 * time.Millisecond):
	}

	close(releaseGet)
	if err := <-elementDone; err != nil {
		t.Fatalf("Element: %v", err)
	}
	result := <-transferDone
	if result.err != nil {
		t.Fatalf("TransferToVariant: %v", result.err)
	}
	if result.pointer != pointer {
		t.Fatalf("transferred pointer=%#x, want %#x", result.pointer, pointer)
	}
	if array.Pointer() != 0 {
		t.Fatal("array still exposes pointer after transfer")
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after transfer: %v", err)
	}
}

func TestNativeAutomationSafeArrayDecimalElementRoundTrip(t *testing.T) {
	input:=AutomationValue{VARTYPE:AutomationVTArray|AutomationVTVariant,Value:[]AutomationValue{
		{VARTYPE:AutomationVTDecimal,Value:"0.125"},
		{VARTYPE:AutomationVTDecimal,Value:"-79228162514264337593543950335"},
	},Bounds:[]ArrayBound{{Lower:-1,Upper:0}}}
	var scope AutomationResourceScope
	array,err:=BuildNativeAutomationSafeArray(input,&scope); if err!=nil { t.Fatalf("build SAFEARRAY(VARIANT): %v",err) }
	for i,want:=range []string{"1/8","-79228162514264337593543950335"} {
		got,err:=array.ElementWithScope(i,&scope); if err!=nil { t.Fatalf("read Decimal element %d: %v",i,err) }
		if got.VARTYPE!=AutomationVTDecimal || got.Value!=want { t.Fatalf("element %d=%#v, want Decimal %q",i,got,want) }
	}
	if err:=scope.Close(); err!=nil { t.Fatalf("scope Close: %v",err) }
}


func TestBuildNativeAutomationSafeArrayCleansUpWhenNestedPutFails(t *testing.T) {
	oldCreate, oldPut, oldClear, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall = oldCreate, oldPut
		variantClearCall, safeArrayDestroyCall = oldClear, oldDestroy
	}()

	createCalls, putCalls, clearCalls := 0, 0, 0
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) {
		createCalls++
		switch createCalls {
		case 1:
			return 0x5100, nil // outer descriptor
		case 2:
			return 0x5200, nil // nested descriptor
		default:
			t.Fatalf("unexpected SafeArrayCreate call %d", createCalls)
			return 0, nil
		}
	}
	safeArrayPutElementCall = func(array uintptr, _, _ unsafe.Pointer) uintptr {
		putCalls++
		if array != 0x5200 {
			t.Fatalf("SafeArrayPutElement called for array %#x; outer array must not receive an incomplete child", array)
		}
		return uintptr(uint32(0x80004005))
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		if layout.vt != uint16(AutomationVTI4) {
			t.Fatalf("temporary VARTYPE=%#x, want VT_I4", layout.vt)
		}
		return 0
	}
	var destroyed []uintptr
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyed = append(destroyed, pointer)
		return 0
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds: []ArrayBound{{Lower: -1, Upper: -1}},
			Value: []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(42)}},
		}},
	}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationSafeArray(value, &scope); err == nil || !strings.Contains(err.Error(), "SafeArrayPutElement element 0 failed") {
		t.Fatalf("BuildNativeAutomationSafeArray error=%v, want nested PutElement failure", err)
	}
	if createCalls != 2 || putCalls != 1 || clearCalls != 1 {
		t.Fatalf("before scope cleanup: create=%d put=%d clear=%d, want 2, 1, 1", createCalls, putCalls, clearCalls)
	}
	// The nested builder closes its child scope immediately on recursive
	// PutElement failure. The parent still owns the outer descriptor and
	// releases it only when the caller closes the parent scope.
	if !reflect.DeepEqual(destroyed, []uintptr{0x5200}) {
		t.Fatalf("descriptors destroyed before parent scope cleanup: %v, want nested descriptor only", destroyed)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope.Close: %v", err)
	}
	if !reflect.DeepEqual(destroyed, []uintptr{0x5200, 0x5100}) {
		t.Fatalf("descriptor destruction order=%v, want nested then outer", destroyed)
	}
	if clearCalls != 1 {
		t.Fatalf("temporary scalar VariantClear calls=%d, want exactly 1", clearCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope.Close after success: %v", err)
	}
	if !reflect.DeepEqual(destroyed, []uintptr{0x5200, 0x5100}) || clearCalls != 1 {
		t.Fatalf("cleanup repeated: destroyed=%v clearCalls=%d", destroyed, clearCalls)
	}
}

func TestBuildNativeAutomationSafeArrayMarshalsNestedVariantArrays(t *testing.T) {
	oldCreate, oldPut, oldClear, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall = oldCreate, oldPut, oldClear, oldDestroy
	}()

	createCalls := 0
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) {
		createCalls++
		switch createCalls {
		case 1:
			return 0x1000, nil // outer SAFEARRAY
		case 2:
			return 0x2000, nil // nested SAFEARRAY
		default:
			t.Fatalf("unexpected SafeArrayCreate call %d", createCalls)
			return 0, nil
		}
	}

	var inserted []struct { array uintptr; vartype uint16; nested uintptr }
safeArrayPutElementCall = func(array uintptr, _ unsafe.Pointer, element unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(element)
		entry := struct { array uintptr; vartype uint16; nested uintptr }{array: array, vartype: layout.vt}
		if AutomationVARTYPE(layout.vt)&AutomationVTArray != 0 {
			entry.nested = uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
		}
		inserted = append(inserted, entry)
		return 0
	}

	var destroyed []uintptr
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyed = append(destroyed, pointer)
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(pointer)
		if AutomationVARTYPE(layout.vt)&AutomationVTArray != 0 {
			nested := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
			if nested != 0 {
				return safeArrayDestroyCall(nested)
			}
		}
		return 0
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds: []ArrayBound{{Lower: -2, Upper: -2}},
			Value: []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(42)}},
		}},
	}
	var scope AutomationResourceScope
	outer, err := BuildNativeAutomationSafeArray(value, &scope)
	if err != nil { t.Fatalf("BuildNativeAutomationSafeArray: %v", err) }
	if outer.Pointer() != 0x1000 { t.Fatalf("outer pointer=%#x, want 0x1000", outer.Pointer()) }
	if createCalls != 2 { t.Fatalf("SafeArrayCreate calls=%d, want 2", createCalls) }
	if len(inserted) != 2 { t.Fatalf("SafeArrayPutElement calls=%d, want 2", len(inserted)) }
	if inserted[0].array != 0x2000 || inserted[0].vartype != uint16(AutomationVTI4) {
		t.Fatalf("nested scalar insertion=%+v, want VT_I4 into nested array", inserted[0])
	}
	if inserted[1].array != 0x1000 || inserted[1].vartype != uint16(AutomationVTArray|AutomationVTVariant) || inserted[1].nested != 0x2000 {
		t.Fatalf("outer nested-array insertion=%+v, want VT_ARRAY|VT_VARIANT pointer 0x2000", inserted[1])
	}
	if len(destroyed) != 1 || destroyed[0] != 0x2000 {
		t.Fatalf("nested array destruction after temporary VariantClear=%v, want [0x2000]", destroyed)
	}
	if err := scope.Close(); err != nil { t.Fatalf("scope.Close: %v", err) }
	if len(destroyed) != 2 || destroyed[1] != 0x1000 {
		t.Fatalf("array destruction order=%v, want nested 0x2000 then outer 0x1000", destroyed)
	}
}


func TestBuildNativeAutomationSafeArrayRetainsFailedNestedScopeCleanup(t *testing.T) {
	oldCreate, oldPut, oldClear, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall = oldCreate, oldPut
		variantClearCall, safeArrayDestroyCall = oldClear, oldDestroy
	}()

	createCalls := 0
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) {
		createCalls++
		switch createCalls {
		case 1: return 0x6100, nil
		case 2: return 0x6200, nil
		default: t.Fatalf("unexpected SafeArrayCreate call %d", createCalls); return 0, nil
		}
	}
	safeArrayPutElementCall = func(array uintptr, _, _ unsafe.Pointer) uintptr {
		if array != 0x6200 { t.Fatalf("PutElement array=%#x, want nested %#x", array, uintptr(0x6200)) }
		return uintptr(uint32(0x80004005))
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		if got := (*nativeVARIANTARGLayout)(pointer).vt; got != uint16(AutomationVTI4) {
			t.Fatalf("temporary VARTYPE=%#x, want VT_I4", got)
		}
		return 0
	}
	var destroyed []uintptr
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyed = append(destroyed, pointer)
		if pointer == 0x6200 && len(destroyed) == 1 {
			return uintptr(uint32(0x80004005))
		}
		return 0
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
			Value: []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(7)}},
		}},
	}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationSafeArray(value, &scope); err == nil {
		t.Fatal("BuildNativeAutomationSafeArray succeeded despite nested PutElement failure")
	}
	if !reflect.DeepEqual(destroyed, []uintptr{0x6200}) {
		t.Fatalf("initial nested cleanup attempts=%v, want one failed nested destroy", destroyed)
	}
	if err := scope.Close(); err != nil { t.Fatalf("parent scope cleanup retry: %v", err) }
	if !reflect.DeepEqual(destroyed, []uintptr{0x6200, 0x6200, 0x6100}) {
		t.Fatalf("cleanup attempts=%v, want nested failure, nested retry, outer destroy", destroyed)
	}
	if err := scope.Close(); err != nil { t.Fatalf("repeated parent scope Close: %v", err) }
	if !reflect.DeepEqual(destroyed, []uintptr{0x6200, 0x6200, 0x6100}) {
		t.Fatalf("cleanup repeated after success: %v", destroyed)
	}
}

func TestBuildNativeAutomationSafeArrayCleansUpThreeNestedLevelsInOwnershipOrder(t *testing.T) {
	oldCreate, oldPut, oldClear, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall = oldCreate, oldPut, oldClear, oldDestroy
	}()

	created := []uintptr{0xA000, 0xB000, 0xC000}
	createCalls := 0
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) {
		if createCalls >= len(created) {
			t.Fatalf("unexpected SafeArrayCreate call %d", createCalls+1)
		}
		pointer := created[createCalls]
		createCalls++
		return pointer, nil
	}
	var inserted []struct {
		parent uintptr
		vartype uint16
		nested uintptr
	}
	safeArrayPutElementCall = func(parent uintptr, _ unsafe.Pointer, element unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(element)
		entry := struct {
			parent uintptr
			vartype uint16
			nested uintptr
		}{parent: parent, vartype: layout.vt}
		if AutomationVARTYPE(layout.vt)&AutomationVTArray != 0 {
			entry.nested = uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
		}
		inserted = append(inserted, entry)
		return 0
	}
	var events []string
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		events = append(events, fmt.Sprintf("destroy-%x", pointer))
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(pointer)
		if AutomationVARTYPE(layout.vt)&AutomationVTArray != 0 {
			nested := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
			events = append(events, fmt.Sprintf("clear-array-%x", nested))
			return safeArrayDestroyCall(nested)
		}
		events = append(events, "clear-scalar")
		return 0
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds: []ArrayBound{{Lower: 1, Upper: 1}},
			Value: []AutomationValue{{
				VARTYPE: AutomationVTArray | AutomationVTVariant,
				Bounds: []ArrayBound{{Lower: -1, Upper: -1}},
				Value: []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(42)}},
			}},
		}},
	}
	var scope AutomationResourceScope
	root, err := BuildNativeAutomationSafeArray(value, &scope)
	if err != nil {
		t.Fatalf("BuildNativeAutomationSafeArray: %v", err)
	}
	if root.Pointer() != created[0] {
		t.Fatalf("root pointer=%#x, want %#x", root.Pointer(), created[0])
	}
	if createCalls != 3 || len(inserted) != 3 {
		t.Fatalf("create calls=%d put calls=%d, want 3 each", createCalls, len(inserted))
	}
	wantInserted := []struct {
		parent uintptr
		vartype uint16
		nested uintptr
	}{
		{parent: 0xC000, vartype: uint16(AutomationVTI4)},
		{parent: 0xB000, vartype: uint16(AutomationVTArray | AutomationVTVariant), nested: 0xC000},
		{parent: 0xA000, vartype: uint16(AutomationVTArray | AutomationVTVariant), nested: 0xB000},
	}
	if !reflect.DeepEqual(inserted, wantInserted) {
		t.Fatalf("nested insertion chain=%+v, want %+v", inserted, wantInserted)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope.Close: %v", err)
	}
	wantEvents := []string{
		"clear-scalar",
		"clear-array-c000", "destroy-c000",
		"clear-array-b000", "destroy-b000",
		"destroy-a000",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("nested cleanup events=%v, want %v", events, wantEvents)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("repeated scope.Close: %v", err)
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("cleanup repeated after successful Close: %v", events)
	}
}

func TestBuildNativeAutomationSafeArrayRetriesNestedArrayVariantClearBeforeOuterDestroy(t *testing.T) {
	oldCreate, oldPut, oldClear, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall = oldCreate, oldPut, oldClear, oldDestroy
	}()

	createCalls, putCalls, clearCalls := 0, 0, 0
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) {
		createCalls++
		if createCalls == 1 { return 0x3000, nil }
		if createCalls == 2 { return 0x4000, nil }
		t.Fatalf("unexpected SafeArrayCreate call %d", createCalls)
		return 0, nil
	}
safeArrayPutElementCall = func(array uintptr, _ unsafe.Pointer, _ unsafe.Pointer) uintptr {
		putCalls++
		if array == 0x3000 { return uintptr(uint32(0x80004005)) }
		return 0
	}
	var events []string
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		nested := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
		if clearCalls == 1 {
			return 0
		}
		if clearCalls == 2 {
			events = append(events, "nested-variant-clear-failed")
			return uintptr(uint32(0x80004005))
		}
		events = append(events, "nested-variant-clear-retried")
		if layout.vt != uint16(AutomationVTArray|AutomationVTVariant) || nested != 0x4000 {
			t.Fatalf("retried temporary VARIANT vt=%#x nested=%#x", layout.vt, nested)
		}
		return safeArrayDestroyCall(nested)
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if pointer == 0x4000 { events = append(events, "nested-destroyed") }
		if pointer == 0x3000 { events = append(events, "outer-destroyed") }
		return 0
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
			Value: []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(9)}},
		}},
	}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationSafeArray(value, &scope); err == nil {
		t.Fatal("BuildNativeAutomationSafeArray succeeded despite outer SafeArrayPutElement failure")
	}
	if putCalls != 2 || clearCalls != 2 {
		t.Fatalf("before retry: puts=%d clears=%d, want 2 and 2", putCalls, clearCalls)
	}
	if err := scope.Close(); err != nil { t.Fatalf("scope.Close retry: %v", err) }
	if clearCalls != 3 { t.Fatalf("VariantClear calls=%d, want 3", clearCalls) }
	want := []string{"nested-variant-clear-failed", "nested-variant-clear-retried", "nested-destroyed", "outer-destroyed"}
	if !reflect.DeepEqual(events, want) { t.Fatalf("cleanup order=%v, want %v", events, want) }
	if err := scope.Close(); err != nil { t.Fatalf("scope.Close after retry: %v", err) }
	if clearCalls != 3 { t.Fatalf("VariantClear repeated after success: %d", clearCalls) }
}

func TestNativeAutomationSafeArrayDoesNotDestroyBeforeTemporaryCleanupRetry(t *testing.T) {
	oldDestroy := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = oldDestroy }()
	clearCalls := 0
	destroyCalls := 0
	var temporaryScope AutomationResourceScope
	if _, err := temporaryScope.Own(func() error {
		clearCalls++
		if clearCalls == 1 {
			return fmt.Errorf("injected temporary VARIANT clear failure")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if pointer != 0x7788 {
			t.Errorf("SafeArrayDestroy pointer=%#x, want 0x7788", pointer)
		}
		destroyCalls++
		return 0
	}
	array := &NativeAutomationSafeArray{
		pointer:       0x7788,
		pendingScopes: []*AutomationResourceScope{&temporaryScope},
	}

	if err := array.Close(); err == nil {
		t.Fatal("first Close succeeded despite temporary VARIANT cleanup failure")
	}
	if destroyCalls != 0 {
		t.Fatalf("SafeArrayDestroy ran before temporary cleanup succeeded: calls=%d", destroyCalls)
	}
	if array.Pointer() != 0x7788 {
		t.Fatalf("failed cleanup lost SAFEARRAY ownership: pointer=%#x", array.Pointer())
	}

	if err := array.Close(); err != nil {
		t.Fatalf("second Close retry: %v", err)
	}
	if clearCalls != 2 || destroyCalls != 1 {
		t.Fatalf("clear calls=%d destroy calls=%d, want 2 and 1", clearCalls, destroyCalls)
	}
	if array.Pointer() != 0 {
		t.Fatalf("successful close retained pointer %#x", array.Pointer())
	}
}

func TestNativeAutomationSafeArrayElementPanicReleasesReadPin(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear, oldDestroy := safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall = oldGet, oldClear, oldDestroy
	}()

	const pointer = uintptr(0x8899)
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	cause := fmt.Errorf("injected SafeArrayGetElement panic")
safeArrayGetElementCall = func(_ uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		panic(cause)
	}
	clearCalls, destroyCalls := 0, 0
	variantClearCall = func(unsafe.Pointer) uintptr { clearCalls++; return 0 }
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		destroyCalls++
		return 0
	}

	array := &NativeAutomationSafeArray{pointer: pointer}
	_, err := array.Element(0)
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Element error %T %v; want NativeAutomationCallbackPanicError", err, err)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("Element error %v does not unwrap panic cause", err)
	}
	if clearCalls != 1 {
		t.Fatalf("VariantClear calls=%d, want 1 for partial output", clearCalls)
	}
	if err := array.Close(); err != nil {
		t.Fatalf("Close after GetElement panic: %v", err)
	}
	if destroyCalls != 1 || array.Pointer() != 0 {
		t.Fatalf("destroy calls=%d pointer=%#x, want 1 and 0", destroyCalls, array.Pointer())
	}
}


func TestNativeAutomationSafeArrayDoesNotDestroyBeforePanickedVariantCleanupRetry(t *testing.T) {
	oldClear, oldDestroy := variantClearCall, safeArrayDestroyCall
	defer func() {
		variantClearCall, safeArrayDestroyCall = oldClear, oldDestroy
	}()

	const arrayPointer = uintptr(0xDADA)
	var clearCalls, destroyCalls int
	panicCause := errors.New("injected temporary VariantClear panic")
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		if layout.vt != uint16(AutomationVTI4) {
			t.Fatalf("temporary VARTYPE=%#x, want VT_I4", layout.vt)
		}
		if clearCalls == 1 {
			panic(panicCause)
		}
		*layout = nativeVARIANTARGLayout{}
		return 0
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if pointer != arrayPointer {
			t.Fatalf("SafeArrayDestroy pointer=%#x, want %#x", pointer, arrayPointer)
		}
		destroyCalls++
		return 0
	}

	var temporary nativeVARIANTARGLayout
	temporary.vt = uint16(AutomationVTI4)
	cleanupScope := &AutomationResourceScope{}
	if _, err := cleanupScope.Own(func() error {
		return clearTemporaryNativeVariant(&temporary, "nested test element")
	}); err != nil {
		t.Fatalf("register temporary cleanup: %v", err)
	}
	array := &NativeAutomationSafeArray{pointer: arrayPointer}
	array.retainVariantCleanup(cleanupScope)

	firstErr := array.Close()
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(firstErr, &panicErr) || !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error=%v, want retained VariantClear panic", firstErr)
	}
	if clearCalls != 1 || destroyCalls != 0 {
		t.Fatalf("after failed cleanup: VariantClear=%d SafeArrayDestroy=%d, want 1 and 0", clearCalls, destroyCalls)
	}
	if array.pointer != arrayPointer || array.closed || array.closing {
		t.Fatalf("ownership after cleanup panic: pointer=%#x closed=%v closing=%v", array.pointer, array.closed, array.closing)
	}

	if err := array.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if clearCalls != 2 || destroyCalls != 1 {
		t.Fatalf("after retry: VariantClear=%d SafeArrayDestroy=%d, want 2 and 1", clearCalls, destroyCalls)
	}
	if array.pointer != 0 || !array.closed {
		t.Fatalf("final array state: pointer=%#x closed=%v", array.pointer, array.closed)
	}
}

func TestNativeAutomationSafeArrayCloseRetainsOwnershipAfterDestroyPanic(t *testing.T) {
	original := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = original }()
	const pointer = uintptr(0x123456)
	calls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Fatalf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		calls++
		if calls == 1 {
			panic(errors.New("injected SafeArrayDestroy panic"))
		}
		return 0
	}
	array := &NativeAutomationSafeArray{pointer: pointer}
	err := array.Close()
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("first Close error = %v, want NativeAutomationCallbackPanicError", err)
	}
	if array.pointer != pointer || array.closed || array.closing {
		t.Fatalf("ownership after panic: pointer=%#x closed=%v closing=%v", array.pointer, array.closed, array.closing)
	}
	if err := array.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if calls != 2 || array.pointer != 0 || !array.closed {
		t.Fatalf("after retry: calls=%d pointer=%#x closed=%v", calls, array.pointer, array.closed)
	}
	if err := array.Close(); err != nil || calls != 2 {
		t.Fatalf("Close after success: err=%v calls=%d", err, calls)
	}
}

func TestBuildNativeAutomationSafeArrayCreateErrorRetainsReturnedDescriptor(t *testing.T) {
	originalCreate, originalDestroy := safeArrayCreateCall, safeArrayDestroyCall
	defer func() {
		safeArrayCreateCall, safeArrayDestroyCall = originalCreate, originalDestroy
	}()
	createErr := errors.New("injected SafeArrayCreate error with descriptor")
	createCalls, destroyCalls := 0, 0
	safeArrayCreateCall = func(uintptr, uintptr, unsafe.Pointer) (uintptr, error) {
		createCalls++
		return 0xabc123, createErr
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyCalls++
		if pointer != 0xabc123 {
			t.Fatalf("SafeArrayDestroy pointer=%#x, want %#x", pointer, uintptr(0xabc123))
		}
		if destroyCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		return 0
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value:   []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(7)}},
	}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationSafeArray(value, &scope); !errors.Is(err, createErr) {
		t.Fatalf("Build error=%v, want injected SafeArrayCreate error", err)
	}
	if createCalls != 1 || destroyCalls != 0 {
		t.Fatalf("calls before scope cleanup: create=%d destroy=%d, want 1 and 0", createCalls, destroyCalls)
	}
	if err := scope.Close(); err == nil {
		t.Fatal("first scope Close should report injected SafeArrayDestroy failure")
	}
	if destroyCalls != 1 {
		t.Fatalf("SafeArrayDestroy calls after first Close=%d, want 1", destroyCalls)
	}
	status := scope.Status()
	if status.OwnedResources != 1 || status.PendingResources != 1 || status.CleanupComplete {
		t.Fatalf("scope status after failed destroy=%+v, want one pending owned resource", status)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("second scope Close should retry descriptor destruction: %v", err)
	}
	if destroyCalls != 2 {
		t.Fatalf("SafeArrayDestroy calls after retry=%d, want exactly 2", destroyCalls)
	}
	status = scope.Status()
	if status.OwnedResources != 0 || status.PendingResources != 0 || !status.CleanupComplete {
		t.Fatalf("scope status after successful retry=%+v, want complete cleanup", status)
	}
}
func TestBuildNativeAutomationSafeArrayCreatePanicIsRecovered(t *testing.T) {
	originalCreate, originalDestroy := safeArrayCreateCall, safeArrayDestroyCall
	defer func() {
		safeArrayCreateCall, safeArrayDestroyCall = originalCreate, originalDestroy
	}()
	createCalls, destroyCalls := 0, 0
	safeArrayCreateCall = func(uintptr, uintptr, unsafe.Pointer) (uintptr, error) {
		createCalls++
		panic(errors.New("injected SafeArrayCreate panic"))
	}
	safeArrayDestroyCall = func(uintptr) uintptr {
		destroyCalls++
		return 0
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value:   []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(7)}},
	}
	var scope AutomationResourceScope
	_, err := BuildNativeAutomationSafeArray(value, &scope)
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Build error = %v, want NativeAutomationCallbackPanicError", err)
	}
	if createCalls != 1 || destroyCalls != 0 {
		t.Fatalf("native calls after create panic: create=%d destroy=%d, want 1 and 0", createCalls, destroyCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after create panic: %v", err)
	}
	if destroyCalls != 0 {
		t.Fatalf("SafeArrayDestroy calls after failed creation=%d, want 0", destroyCalls)
	}
}

func TestBuildNativeAutomationSafeArrayPutPanicCleansTemporaryAndRetainsArrayForScope(t *testing.T) {
	originalPut, originalClear, originalDestroy := safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayPutElementCall, variantClearCall, safeArrayDestroyCall = originalPut, originalClear, originalDestroy
	}()
	putCalls, clearCalls, destroyCalls := 0, 0, 0
safeArrayPutElementCall = func(uintptr, unsafe.Pointer, unsafe.Pointer) uintptr {
		putCalls++
		panic(errors.New("injected SafeArrayPutElement panic"))
	}
	variantClearCall = func(unsafe.Pointer) uintptr {
		clearCalls++
		return 0
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyCalls++
		return originalDestroy(pointer)
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value:   []AutomationValue{{VARTYPE: AutomationVTBSTR, Value: "temporary element"}},
	}
	var scope AutomationResourceScope
	_, err := BuildNativeAutomationSafeArray(value, &scope)
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Build error = %v, want NativeAutomationCallbackPanicError", err)
	}
	if putCalls != 1 || clearCalls != 1 || destroyCalls != 0 {
		t.Fatalf("after Build panic: put=%d clear=%d destroy=%d; want 1, 1, 0", putCalls, clearCalls, destroyCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close should destroy retained parent SAFEARRAY: %v", err)
	}
	if destroyCalls != 1 {
		t.Fatalf("SafeArrayDestroy calls=%d, want 1 after scope cleanup", destroyCalls)
	}
}


func TestNativeAutomationSafeArraySerializesConcurrentTemporaryVariantRetries(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	firstCalls, secondCalls := 0, 0
	var firstScope, secondScope AutomationResourceScope
	if _, err := firstScope.Own(func() error {
		firstCalls++
		close(started)
		<-release
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := secondScope.Own(func() error {
		secondCalls++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	array := &NativeAutomationSafeArray{}
	array.retainVariantCleanup(&firstScope)
	firstDone := make(chan error, 1)
	go func() { firstDone <- array.retryVariantCleanups() }()
	<-started

	if err := array.retryVariantCleanups(); !errors.Is(err, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("concurrent retry error = %v, want cleanup-in-progress", err)
	}
	// A late failed element cleanup may be retained while the current batch
	// is running. The active retry must drain it before reporting success.
	array.retainVariantCleanup(&secondScope)
	close(release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first retry: %v", err)
	}
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("cleanup calls: first=%d second=%d, want 1 each", firstCalls, secondCalls)
	}
	array.cleanupMu.Lock()
	pending, retrying := len(array.pendingScopes), array.cleanupRetrying
	array.cleanupMu.Unlock()
	if pending != 0 || retrying {
		t.Fatalf("cleanup state after retry: pending=%d retrying=%v", pending, retrying)
	}
	if err := array.retryVariantCleanups(); err != nil {
		t.Fatalf("idempotent retry: %v", err)
	}
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("successful cleanup repeated: first=%d second=%d", firstCalls, secondCalls)
	}
}


func TestNativeAutomationSafeArrayLenRecoversBoundsCallbackPanicAndReleasesPin(t *testing.T) {
	oldDim := safeArrayGetDimCall
	defer func() { safeArrayGetDimCall = oldDim }()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) {
		panic(errors.New("injected SafeArrayGetDim panic"))
	}
	array := &NativeAutomationSafeArray{pointer: 0x4455}
	if got := array.Len(); got != 0 {
		t.Fatalf("Len=%d after bounds callback panic, want 0", got)
	}
	array.closeMu.Lock()
	activeReads, closing := array.activeReads, array.closing
	array.closeMu.Unlock()
	if activeReads != 0 || closing {
		t.Fatalf("read pin leaked after panic: activeReads=%d closing=%v", activeReads, closing)
	}
}

func TestNativeAutomationSafeArrayLenAllowsReentrantCloseDuringBoundsRead(t *testing.T) {
	oldDim, oldLower, oldUpper, oldDestroy := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall, safeArrayDestroyCall = oldDim, oldLower, oldUpper, oldDestroy
	}()
	array := &NativeAutomationSafeArray{pointer: 0x5566}
	destroyCalls := 0
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if pointer != 0x5566 {
			t.Fatalf("destroy pointer=%#x, want 0x5566", pointer)
		}
		destroyCalls++
		return 0
	}
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) {
		if err := array.Close(); !errors.Is(err, ErrAutomationResourceCleanupInProgress) {
			t.Fatalf("reentrant Close error=%v, want cleanup-in-progress", err)
		}
		return 1, 0
	}
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = -1
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	if got := array.Len(); got != 2 {
		t.Fatalf("Len=%d, want 2", got)
	}
	if destroyCalls != 1 || array.pointer != 0 || !array.closed {
		t.Fatalf("after reentrant Close: destroyCalls=%d pointer=%#x closed=%v", destroyCalls, array.pointer, array.closed)
	}
}


func TestReadNativeSafeArrayBoundsRejectsDimensionCountBeyondUSHORT(t *testing.T) {
	oldDim := safeArrayGetDimCall
	defer func() { safeArrayGetDimCall = oldDim }()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return uintptr(^uint16(0)) + 1, 0 }
	if _, err := readNativeSafeArrayBounds(0x77); err == nil || !strings.Contains(err.Error(), "invalid dimension count") {
		t.Fatalf("bounds error=%v, want invalid dimension count", err)
	}
}

func TestReadNativeSafeArrayBoundsRejectsDimensionCountBeyondPortableLimit(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
	}()
	boundCalls := 0
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return uintptr(maxArrayDimensions + 1), 0 }
	safeArrayGetLBoundCall = func(uintptr, uintptr, unsafe.Pointer) uintptr {
		boundCalls++
		return 0
	}
	safeArrayGetUBoundCall = func(uintptr, uintptr, unsafe.Pointer) uintptr {
		boundCalls++
		return 0
	}
	if _, err := readNativeSafeArrayBounds(0x77); err == nil || !strings.Contains(err.Error(), "invalid dimension count") {
		t.Fatalf("bounds error=%v, want portable dimension limit error", err)
	}
	if boundCalls != 0 {
		t.Fatalf("bound API calls=%d, want no calls for rejected descriptor", boundCalls)
	}
}


func TestReadNativeSafeArrayBoundsRecoversDimensionCallbackPanics(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
	}()
	cases := []struct {
		name  string
		setup func()
	}{
		{
			name: "get dimension",
			setup: func() {
				safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { panic("get dim panic") }
			},
		},
		{
			name: "get lower bound",
			setup: func() {
				safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
				safeArrayGetLBoundCall = func(uintptr, uintptr, unsafe.Pointer) uintptr { panic("get lower panic") }
			},
		},
		{
			name: "get upper bound",
			setup: func() {
				safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
				safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
					*(*int32)(output) = 0
					return 0
				}
				safeArrayGetUBoundCall = func(uintptr, uintptr, unsafe.Pointer) uintptr { panic("get upper panic") }
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
			test.setup()
			_, err := readNativeSafeArrayBounds(0x88)
			var panicErr *NativeAutomationCallbackPanicError
			if !errors.As(err, &panicErr) {
				t.Fatalf("bounds error=%v, want NativeAutomationCallbackPanicError", err)
			}
		})
	}
}


func TestNativeAutomationSafeArrayPanickedElementClearsBeforeDeferredDestroy(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear, oldDestroy := safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall = oldGet, oldClear, oldDestroy
	}()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	array := &NativeAutomationSafeArray{pointer: 0x6677}
	var clearCalls, destroyCalls int
safeArrayGetElementCall = func(_ uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		if err := array.Close(); !errors.Is(err, ErrAutomationResourceCleanupInProgress) {
			t.Fatalf("reentrant Close error=%v, want cleanup-in-progress", err)
		}
		panic("injected GetElement panic after partial output")
	}
	variantClearCall = func(unsafe.Pointer) uintptr {
		clearCalls++
		if destroyCalls != 0 {
			t.Fatalf("temporary VARIANT cleared after parent destroy")
		}
		if clearCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		return 0
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if pointer != 0x6677 {
			t.Fatalf("destroy pointer=%#x, want 0x6677", pointer)
		}
		destroyCalls++
		return 0
	}

	_, err := array.Element(0)
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Element error=%v, want callback panic error", err)
	}
	if clearCalls != 2 || destroyCalls != 1 {
		t.Fatalf("cleanup ordering counts: VariantClear=%d SafeArrayDestroy=%d, want 2 and 1", clearCalls, destroyCalls)
	}
	if array.pointer != 0 || !array.closed || array.activeReads != 0 {
		t.Fatalf("final array state: pointer=%#x closed=%v activeReads=%d", array.pointer, array.closed, array.activeReads)
	}
	if len(array.pendingScopes) != 0 {
		t.Fatalf("pending cleanup scopes=%d, want 0", len(array.pendingScopes))
	}
}


func TestNativeAutomationSafeArrayElementClearsTemporaryBeforeDeferredDestroyFailure(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear, oldDestroy := safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall = oldGet, oldClear, oldDestroy
	}()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	array := &NativeAutomationSafeArray{pointer: 0x778899}
	var clearCalls, destroyCalls int
safeArrayGetElementCall = func(_ uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		binary.LittleEndian.PutUint32(layout.unionBytes()[:4], 7)
		if err := array.Close(); !errors.Is(err, ErrAutomationResourceCleanupInProgress) {
			t.Fatalf("reentrant Close error=%v, want cleanup-in-progress", err)
		}
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		if layout.vt != uint16(AutomationVTI4) {
			t.Fatalf("temporary VARTYPE=%#x, want VT_I4", layout.vt)
		}
		*layout = nativeVARIANTARGLayout{}
		return 0
	}
	safeArrayDestroyCall = func(uintptr) uintptr {
		destroyCalls++
		if destroyCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		return 0
	}

	value, err := array.Element(0)
	if err == nil || !strings.Contains(err.Error(), "SafeArrayDestroy failed") {
		t.Fatalf("Element error=%v, want deferred SafeArrayDestroy failure", err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(7) {
		t.Fatalf("decoded value=%#v, want VT_I4(7)", value)
	}
	if clearCalls != 1 || destroyCalls != 1 {
		t.Fatalf("initial cleanup counts: VariantClear=%d SafeArrayDestroy=%d, want 1 and 1", clearCalls, destroyCalls)
	}
	if array.pointer != 0x778899 || array.closed || array.activeReads != 0 {
		t.Fatalf("state after failed destroy: pointer=%#x closed=%v activeReads=%d", array.pointer, array.closed, array.activeReads)
	}
	if err := array.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if clearCalls != 1 || destroyCalls != 2 || array.pointer != 0 || !array.closed {
		t.Fatalf("final cleanup counts/state: clear=%d destroy=%d pointer=%#x closed=%v", clearCalls, destroyCalls, array.pointer, array.closed)
	}
}


func TestBuildNativeAutomationSafeArrayRejectsClosingScopeBeforeAllocation(t *testing.T) {
	oldCreate := safeArrayCreateCall
	defer func() { safeArrayCreateCall = oldCreate }()
	createCalls := 0
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) {
		createCalls++
		return 0xabc100, nil
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(1)}},
	}
	var scope AutomationResourceScope
	blockerStarted, releaseBlocker := make(chan struct{}), make(chan struct{})
	if _, err := scope.Own(func() error {
		close(blockerStarted)
		<-releaseBlocker
		return nil
	}); err != nil { t.Fatal(err) }
	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	<-blockerStarted
	if _, err := BuildNativeAutomationSafeArray(value, &scope); err == nil || !strings.Contains(err.Error(), "begin SAFEARRAY construction scope use") {
		t.Fatalf("BuildNativeAutomationSafeArray error=%v, want closing-scope lease rejection", err)
	}
	if createCalls != 0 {
		t.Fatalf("SafeArrayCreate calls=%d, want 0 after scope close started", createCalls)
	}
	close(releaseBlocker)
	if err := <-closeDone; err != nil { t.Fatalf("scope.Close: %v", err) }
}


func TestBuildNativeAutomationSafeArrayPutFailureReleasesTemporaryCOMReference(t *testing.T) {
	oldCreate, oldPut, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall
	oldClear, oldAddRef, oldRelease := variantClearCall, nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall = oldCreate, oldPut, oldDestroy
		variantClearCall, nativeCOMAddRefCall, nativeCOMReleaseCall = oldClear, oldAddRef, oldRelease
	}()

	vtable := [3]uintptr{1, 2, 3}
	object := newNativeSafeArrayTestCOMObject(t, &vtable)
	reference, err := AdoptNativeAutomationDispatchReference(object)
	if err != nil { t.Fatal(err) }
	addRefs, releases := 0, 0
	nativeCOMAddRefCall = func(_, pointer uintptr) uintptr {
		if pointer != object { t.Fatalf("AddRef pointer=%#x", pointer) }
		addRefs++
		return uintptr(addRefs + 1)
	}
	nativeCOMReleaseCall = func(_, pointer uintptr) {
		if pointer != object { t.Fatalf("Release pointer=%#x", pointer) }
		releases++
	}
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) { return 0xabc200, nil }
	safeArrayPutElementCall = func(array uintptr, _, element unsafe.Pointer) uintptr {
		if array != 0xabc200 { t.Fatalf("PutElement array=%#x", array) }
		layout := (*nativeVARIANTARGLayout)(element)
		if layout.vt != uint16(AutomationVTDispatch) { t.Fatalf("element VARTYPE=%#x", layout.vt) }
		if got := uintptr(binary.LittleEndian.Uint64(layout.unionBytes())); got != object { t.Fatalf("element pointer=%#x", got) }
		return uintptr(uint32(0x80004005))
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(pointer)
		if layout.vt == uint16(AutomationVTDispatch) { nativeCOMReleaseCall(3, uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))) }
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}
	destroyCalls := 0
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if pointer != 0xabc200 { t.Fatalf("Destroy pointer=%#x", pointer) }
		destroyCalls++
		return 0
	}

	value := AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{VARTYPE: AutomationVTDispatch, Value: reference}}}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationSafeArray(value, &scope); err == nil || !strings.Contains(err.Error(), "SafeArrayPutElement element 0 failed") {
		t.Fatalf("BuildNativeAutomationSafeArray error=%v, want PutElement failure", err)
	}
	if addRefs != 1 || releases != 1 {
		t.Fatalf("temporary COM refcounts: AddRef=%d Release=%d, want 1 each", addRefs, releases)
	}
	if destroyCalls != 0 { t.Fatalf("destroy calls before scope cleanup=%d, want 0", destroyCalls) }
	if err := scope.Close(); err != nil { t.Fatalf("scope.Close: %v", err) }
	if destroyCalls != 1 { t.Fatalf("destroy calls=%d, want 1", destroyCalls) }
	if err := reference.Close(); err != nil { t.Fatalf("reference.Close: %v", err) }
	if releases != 2 { t.Fatalf("final COM Release calls=%d, want 2", releases) }
}


func TestBuildNativeAutomationSafeArrayRetriesFailedUnknownVariantClear(t *testing.T) {
	oldCreate, oldPut, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall
	oldClear, oldAddRef, oldRelease := variantClearCall, nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall = oldCreate, oldPut, oldDestroy
		variantClearCall, nativeCOMAddRefCall, nativeCOMReleaseCall = oldClear, oldAddRef, oldRelease
	}()

	vtable := [3]uintptr{1, 2, 3}
	object := newNativeSafeArrayTestCOMObject(t, &vtable)
	reference, err := AdoptNativeAutomationUnknownReference(object)
	if err != nil { t.Fatal(err) }
	addRefs, releases, clearCalls, destroyCalls := 0, 0, 0, 0
	nativeCOMAddRefCall = func(_, pointer uintptr) uintptr {
		if pointer != object { t.Fatalf("AddRef pointer=%#x", pointer) }
		addRefs++
		return uintptr(addRefs + 1)
	}
	nativeCOMReleaseCall = func(_, pointer uintptr) {
		if pointer != object { t.Fatalf("Release pointer=%#x", pointer) }
		releases++
	}
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) { return 0xabc300, nil }
	safeArrayPutElementCall = func(array uintptr, _, element unsafe.Pointer) uintptr {
		if array != 0xabc300 { t.Fatalf("PutElement array=%#x", array) }
		layout := (*nativeVARIANTARGLayout)(element)
		if layout.vt != uint16(AutomationVTUnknown) { t.Fatalf("element VARTYPE=%#x", layout.vt) }
		if got := uintptr(binary.LittleEndian.Uint64(layout.unionBytes())); got != object { t.Fatalf("element pointer=%#x", got) }
		// SafeArrayPutElement owns an independent interface reference.
		nativeCOMAddRefCall(2, object)
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		if layout.vt != uint16(AutomationVTUnknown) { t.Fatalf("clear VARTYPE=%#x", layout.vt) }
		if clearCalls == 1 { return uintptr(uint32(0x80004005)) }
		nativeCOMReleaseCall(3, uintptr(binary.LittleEndian.Uint64(layout.unionBytes())))
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if pointer != 0xabc300 { t.Fatalf("Destroy pointer=%#x", pointer) }
		destroyCalls++
		nativeCOMReleaseCall(3, object)
		return 0
	}

	value := AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{VARTYPE: AutomationVTUnknown, Value: reference}}}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationSafeArray(value, &scope); err == nil || !strings.Contains(err.Error(), "temporary SAFEARRAY element 0") {
		t.Fatalf("BuildNativeAutomationSafeArray error=%v, want temporary VariantClear failure", err)
	}
	if addRefs != 2 || releases != 0 || clearCalls != 1 || destroyCalls != 0 {
		t.Fatalf("before retry: AddRef=%d Release=%d VariantClear=%d Destroy=%d", addRefs, releases, clearCalls, destroyCalls)
	}
	if err := scope.Close(); err != nil { t.Fatalf("scope.Close retry: %v", err) }
	if clearCalls != 2 || destroyCalls != 1 || releases != 2 {
		t.Fatalf("after retry: VariantClear=%d Destroy=%d Release=%d, want 2, 1, 2", clearCalls, destroyCalls, releases)
	}
	if err := reference.Close(); err != nil { t.Fatalf("reference.Close: %v", err) }
	if releases != 3 { t.Fatalf("final Release calls=%d, want 3", releases) }
}


func TestNativeAutomationSafeArrayTransferRetriesPendingVariantCleanup(t *testing.T) {
	const pointer = uintptr(0xabc3f0)
	var ownerScope AutomationResourceScope
	array := &NativeAutomationSafeArray{pointer: pointer}
	resource, err := ownerScope.Own(array.Close)
	if err != nil {
		t.Fatalf("register SAFEARRAY owner: %v", err)
	}
	array.resource = resource

	cleanupFailure := errors.New("pending element VariantClear failed")
	cleanupCalls := 0
	var pendingScope AutomationResourceScope
	if _, err := pendingScope.Own(func() error {
		cleanupCalls++
		if cleanupCalls == 1 {
			return cleanupFailure
		}
		if closeErr := array.Close(); !errors.Is(closeErr, ErrAutomationResourceCleanupInProgress) {
			return fmt.Errorf("reentrant Close error=%v, want cleanup-in-progress", closeErr)
		}
		return nil
	}); err != nil {
		t.Fatalf("register pending temporary cleanup: %v", err)
	}
	array.retainVariantCleanup(&pendingScope)

	if transferred, err := array.TransferToVariant(); !errors.Is(err, cleanupFailure) || transferred != 0 {
		t.Fatalf("first TransferToVariant=(%#x, %v), want cleanup failure and no transfer", transferred, err)
	}
	if got := array.Pointer(); got != pointer {
		t.Fatalf("pointer after failed cleanup=%#x, want %#x", got, pointer)
	}
	if cleanupCalls != 1 {
		t.Fatalf("cleanup calls after failed transfer=%d, want 1", cleanupCalls)
	}

	transferred, err := array.TransferToVariant()
	if err != nil || transferred != pointer {
		t.Fatalf("retry TransferToVariant=(%#x, %v), want (%#x, nil)", transferred, err, pointer)
	}
	if cleanupCalls != 2 {
		t.Fatalf("cleanup calls after successful transfer=%d, want 2", cleanupCalls)
	}
	if got := array.Pointer(); got != 0 {
		t.Fatalf("wrapper pointer after transfer=%#x, want 0", got)
	}
	if err := ownerScope.Close(); err != nil {
		t.Fatalf("owner scope Close after transfer: %v", err)
	}
	if err := array.Close(); err != nil {
		t.Fatalf("wrapper Close after transfer: %v", err)
	}
}

func TestNativeAutomationSafeArrayTransferHandsOffDestructionToVariantClear(t *testing.T) {
	oldCreate, oldDestroy, oldPut, oldClear := safeArrayCreateCall, safeArrayDestroyCall, safeArrayPutElementCall, variantClearCall
	defer func() {
		safeArrayCreateCall, safeArrayDestroyCall, safeArrayPutElementCall, variantClearCall = oldCreate, oldDestroy, oldPut, oldClear
	}()

	const pointer = uintptr(0xabc400)
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) { return pointer, nil }
	destroyCalls, clearCalls, temporaryClears := 0, 0, 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer { t.Fatalf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer) }
		destroyCalls++
		return 0
	}
	// BuildNativeAutomationSafeArray must not pass the synthetic pointer to
	// the real oleaut32 SafeArrayPutElement implementation.
	safeArrayPutElementCall = func(got uintptr, indices unsafe.Pointer, value unsafe.Pointer) uintptr {
		if got != pointer { t.Fatalf("SafeArrayPutElement pointer=%#x, want %#x", got, pointer) }
		if indices == nil || value == nil { t.Fatal("SafeArrayPutElement received nil arguments") }
		return 0
	}
	variantClearCall = func(raw unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(raw)
		if layout.vt == uint16(AutomationVTI4) {
			// SafeArrayPutElement copies the scalar VARIANT; the construction
			// scope then clears its temporary source value independently.
			temporaryClears++
			layout.vt = uint16(AutomationVTEmpty)
			clear(layout.unionBytes())
			return 0
		}
		clearCalls++
		if layout.vt != uint16(AutomationVTArray|AutomationVTVariant) {
			t.Fatalf("transferred VARIANT VARTYPE=%#x", layout.vt)
		}
		got := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
		if got != pointer { t.Fatalf("transferred VARIANT SAFEARRAY=%#x, want %#x", got, pointer) }
		if hr := safeArrayDestroyCall(got); int32(uint32(hr)) < 0 { return hr }
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}

	value := AutomationValue{VARTYPE: AutomationVTArray|AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}}, Value: []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(7)}}}
	var scope AutomationResourceScope
	array, err := BuildNativeAutomationSafeArray(value, &scope)
	if err != nil { t.Fatalf("BuildNativeAutomationSafeArray: %v", err) }
	transferred, err := array.TransferToVariant()
	if err != nil { t.Fatalf("TransferToVariant: %v", err) }
	if transferred != pointer || array.Pointer() != 0 { t.Fatalf("transfer pointer=%#x wrapper pointer=%#x", transferred, array.Pointer()) }

	var variant nativeVARIANTARGLayout
	variant.vt = uint16(AutomationVTArray|AutomationVTVariant)
	binary.LittleEndian.PutUint64(variant.unionBytes(), uint64(transferred))
	if hr := variantClearCall(unsafe.Pointer(&variant)); int32(uint32(hr)) < 0 { t.Fatalf("VariantClear HRESULT=%#x", uint32(hr)) }
	if destroyCalls != 1 || clearCalls != 1 || temporaryClears != 1 { t.Fatalf("after VariantClear: destroy=%d transferred clear=%d temporary clears=%d", destroyCalls, clearCalls, temporaryClears) }
	if err := scope.Close(); err != nil { t.Fatalf("scope.Close after ownership transfer: %v", err) }
	if err := array.Close(); err != nil { t.Fatalf("wrapper Close after ownership transfer: %v", err) }
	if destroyCalls != 1 { t.Fatalf("SAFEARRAY destroyed %d times, want exactly once", destroyCalls) }
}


func TestNativeAutomationSafeArrayTransferRejectsDependencyLinkedResource(t *testing.T) {
	oldCreate, oldDestroy, oldPut := safeArrayCreateCall, safeArrayDestroyCall, safeArrayPutElementCall
	defer func() {
		safeArrayCreateCall, safeArrayDestroyCall, safeArrayPutElementCall = oldCreate, oldDestroy, oldPut
	}()

	const pointer = uintptr(0xabc500)
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) { return pointer, nil }
	// The synthetic descriptor must never reach the real oleaut32 API.
	safeArrayPutElementCall = func(got uintptr, indices unsafe.Pointer, value unsafe.Pointer) uintptr {
		if got != pointer {
			t.Fatalf("SafeArrayPutElement pointer=%#x, want %#x", got, pointer)
		}
		if indices == nil || value == nil {
			t.Fatal("SafeArrayPutElement received nil arguments")
		}
		return 0
	}
	destroyCalls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Fatalf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		destroyCalls++
		return 0
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value:   []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(9)}},
	}
	var scope AutomationResourceScope
	array, err := BuildNativeAutomationSafeArray(value, &scope)
	if err != nil {
		t.Fatalf("BuildNativeAutomationSafeArray: %v", err)
	}
	var dependentCleanupCalls int
	if _, err := scope.OwnAfter(func() error {
		dependentCleanupCalls++
		return nil
	}, array.resource); err != nil {
		t.Fatalf("register dependent resource: %v", err)
	}

	if transferred, err := array.TransferToVariant(); err == nil {
		t.Fatalf("TransferToVariant unexpectedly detached dependency-linked SAFEARRAY %#x", transferred)
	}
	if got := array.Pointer(); got != pointer {
		t.Fatalf("rejected transfer changed SAFEARRAY pointer to %#x, want %#x", got, pointer)
	}
	if destroyCalls != 0 {
		t.Fatalf("SafeArrayDestroy ran during rejected transfer: %d calls", destroyCalls)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("scope.Close: %v", err)
	}
	if destroyCalls != 1 || dependentCleanupCalls != 1 {
		t.Fatalf("cleanup counts: destroy=%d dependent=%d, want 1 each", destroyCalls, dependentCleanupCalls)
	}
	if array.Pointer() != 0 {
		t.Fatalf("SAFEARRAY pointer remains %#x after scope cleanup", array.Pointer())
	}
}


func TestNativeAutomationSafeArrayTransferRejectsActiveScopeUse(t *testing.T) {
	oldDestroy := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = oldDestroy }()

	const pointer = uintptr(0x994400)
	destroyCalls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		destroyCalls++
		return 0
	}

	var scope AutomationResourceScope
	array := &NativeAutomationSafeArray{pointer: pointer}
	resource, err := scope.Own(array.Close)
	if err != nil {
		t.Fatalf("register SAFEARRAY: %v", err)
	}
	array.resource = resource

	releaseUse, err := scope.BeginUse()
	if err != nil {
		t.Fatalf("BeginUse: %v", err)
	}
	if transferred, err := array.TransferToVariant(); err == nil {
		t.Fatalf("TransferToVariant succeeded during active scope use: %#x", transferred)
	}
	if got := array.Pointer(); got != pointer {
		t.Fatalf("rejected transfer changed pointer to %#x, want %#x", got, pointer)
	}
	if destroyCalls != 0 {
		t.Fatalf("SafeArrayDestroy ran during active scope use: %d calls", destroyCalls)
	}
	if status := scope.Status(); status.ActiveUses != 1 || status.OwnedResources != 1 {
		t.Fatalf("scope status after rejected transfer: %+v", status)
	}

	releaseUse()
	transferred, err := array.TransferToVariant()
	if err != nil {
		t.Fatalf("TransferToVariant after lease release: %v", err)
	}
	if transferred != pointer || array.Pointer() != 0 {
		t.Fatalf("transfer result=%#x remaining pointer=%#x, want %#x and NULL", transferred, array.Pointer(), pointer)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope.Close after transfer: %v", err)
	}
	if destroyCalls != 0 {
		t.Fatalf("scope destroyed transferred SAFEARRAY: %d calls", destroyCalls)
	}
}

func TestNativeAutomationSafeArrayTransferRejectedWhileScopeLeaseActive(t *testing.T) {
	oldDestroy := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = oldDestroy }()

	const pointer = uintptr(0x993300)
	destroyCalls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		destroyCalls++
		return 0
	}

	var scope AutomationResourceScope
	array := &NativeAutomationSafeArray{pointer: pointer}
	resource, err := scope.Own(array.Close)
	if err != nil {
		t.Fatal(err)
	}
	array.resource = resource

	releaseUse, err := scope.BeginUse()
	if err != nil {
		t.Fatalf("BeginUse: %v", err)
	}
	if transferred, err := array.TransferToVariant(); err == nil {
		t.Fatalf("TransferToVariant succeeded during active scope lease: %#x", transferred)
	}
	if got := array.Pointer(); got != pointer {
		t.Fatalf("pointer after rejected transfer=%#x, want %#x", got, pointer)
	}
	if destroyCalls != 0 {
		t.Fatalf("SafeArrayDestroy ran during active lease: %d", destroyCalls)
	}

	releaseUse()
	transferred, err := array.TransferToVariant()
	if err != nil {
		t.Fatalf("TransferToVariant after lease release: %v", err)
	}
	if transferred != pointer {
		t.Fatalf("transferred pointer=%#x, want %#x", transferred, pointer)
	}
	if got := array.Pointer(); got != 0 {
		t.Fatalf("array retained pointer after transfer: %#x", got)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope.Close after transfer: %v", err)
	}
	if destroyCalls != 0 {
		t.Fatalf("scope destroyed transferred SAFEARRAY: %d", destroyCalls)
	}
	if err := array.Close(); err != nil {
		t.Fatalf("Close after ownership transfer: %v", err)
	}
	if destroyCalls != 0 {
		t.Fatalf("Close destroyed transferred SAFEARRAY: %d", destroyCalls)
	}
}



func TestNativeAutomationSafeArrayCloseWaitsForEveryConcurrentElementReader(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear, oldDestroy := safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall = oldGet, oldClear, oldDestroy
	}()

	const pointer = uintptr(0x994400)
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 1
		return 0
	}

	entered := []chan struct{}{make(chan struct{}), make(chan struct{})}
	release := []chan struct{}{make(chan struct{}), make(chan struct{})}
	var getMu sync.Mutex
	getCalls := 0
	safeArrayGetElementCall = func(got uintptr, indices, output unsafe.Pointer) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayGetElement pointer=%#x, want %#x", got, pointer)
		}
		getMu.Lock()
		index := getCalls
		getCalls++
		getMu.Unlock()
		if index >= len(entered) {
			t.Errorf("unexpected SafeArrayGetElement call %d", index+1)
			return uintptr(uint32(0x80004005))
		}
		close(entered[index])
		<-release[index]
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		*(*int32)(unsafe.Pointer(&layout.alignment)) = int32(index + 31)
		return 0
	}
	variantClearCall = func(unsafe.Pointer) uintptr { return 0 }

	var destroyMu sync.Mutex
	destroyCalls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		destroyMu.Lock()
		destroyCalls++
		destroyMu.Unlock()
		return 0
	}

	array := &NativeAutomationSafeArray{pointer: pointer}
	elementDone := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			_, err := array.Element(0)
			elementDone <- err
		}()
	}
	<-entered[0]
	<-entered[1]

	closeDone := make(chan error, 1)
	go func() { closeDone <- array.Close() }()
	time.Sleep(20 * time.Millisecond)
	if got := array.Pointer(); got != 0 {
		t.Fatalf("Pointer while Close drains readers=%#x, want zero", got)
	}

	close(release[0])
	if err := <-elementDone; err != nil {
		t.Fatalf("first Element: %v", err)
	}
	destroyMu.Lock()
	beforeLastReader := destroyCalls
	destroyMu.Unlock()
	if beforeLastReader != 0 {
		t.Fatalf("SafeArrayDestroy ran with one active reader remaining: %d", beforeLastReader)
	}

	close(release[1])
	if err := <-elementDone; err != nil {
		t.Fatalf("second Element: %v", err)
	}
	if err := <-closeDone; err != nil {
		t.Fatalf("Close: %v", err)
	}
	destroyMu.Lock()
	gotDestroyCalls := destroyCalls
	destroyMu.Unlock()
	if gotDestroyCalls != 1 {
		t.Fatalf("SafeArrayDestroy calls=%d, want exactly one", gotDestroyCalls)
	}
	if array.pointer != 0 || !array.closed || array.activeReads != 0 {
		t.Fatalf("final state: pointer=%#x closed=%v activeReads=%d", array.pointer, array.closed, array.activeReads)
	}
}


func TestNativeAutomationSafeArrayCloseReservationRejectsConcurrentTransfer(t *testing.T) {
	oldDestroy := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = oldDestroy }()

	const pointer = uintptr(0x995500)
	enteredDestroy := make(chan struct{})
	releaseDestroy := make(chan struct{})
	var destroyMu sync.Mutex
	destroyCalls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		destroyMu.Lock()
		destroyCalls++
		destroyMu.Unlock()
		close(enteredDestroy)
		<-releaseDestroy
		return 0
	}

	var scope AutomationResourceScope
	array := &NativeAutomationSafeArray{pointer: pointer}
	resource, err := scope.Own(array.Close)
	if err != nil {
		t.Fatalf("register SAFEARRAY cleanup: %v", err)
	}
	array.resource = resource

	closeDone := make(chan error, 1)
	go func() { closeDone <- array.Close() }()
	<-enteredDestroy

	if got := array.Pointer(); got != 0 {
		t.Fatalf("Pointer while Close owns reservation=%#x, want zero", got)
	}
	transferred, transferErr := array.TransferToVariant()
	if transferErr == nil {
		t.Fatalf("TransferToVariant succeeded during reserved Close: %#x", transferred)
	}
	if transferred != 0 {
		t.Fatalf("rejected transfer returned pointer %#x, want zero", transferred)
	}
	destroyMu.Lock()
	callsDuringReservation := destroyCalls
	destroyMu.Unlock()
	if callsDuringReservation != 1 {
		t.Fatalf("SafeArrayDestroy calls during reservation=%d, want one", callsDuringReservation)
	}

	close(releaseDestroy)
	if err := <-closeDone; err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close: %v", err)
	}
	destroyMu.Lock()
	finalDestroyCalls := destroyCalls
	destroyMu.Unlock()
	if finalDestroyCalls != 1 {
		t.Fatalf("SafeArrayDestroy calls=%d, want exactly one", finalDestroyCalls)
	}
	if array.pointer != 0 || !array.closed || array.closing {
		t.Fatalf("final state: pointer=%#x closed=%v closing=%v", array.pointer, array.closed, array.closing)
	}
}


func TestNativeAutomationSafeArrayTransferReservationWinsConcurrentClose(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear, oldDestroy := safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall = oldGet, oldClear, oldDestroy
	}()

	const pointer = uintptr(0x995600)
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	getStarted, releaseGet := make(chan struct{}), make(chan struct{})
	safeArrayGetElementCall = func(got uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayGetElement pointer=%#x, want %#x", got, pointer)
		}
		close(getStarted)
		<-releaseGet
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		*(*int32)(unsafe.Pointer(&layout.alignment)) = 29
		return 0
	}
	variantClearCall = func(unsafe.Pointer) uintptr { return 0 }
	destroyCalls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		destroyCalls++
		return 0
	}

	array := &NativeAutomationSafeArray{pointer: pointer}
	var scope AutomationResourceScope
	resource, err := scope.Own(array.Close)
	if err != nil {
		t.Fatalf("register SAFEARRAY cleanup: %v", err)
	}
	array.resource = resource

	elementDone := make(chan error, 1)
	go func() {
		value, readErr := array.Element(0)
		if readErr == nil && value.Value != int32(29) {
			readErr = fmt.Errorf("element value=%v, want 29", value.Value)
		}
		elementDone <- readErr
	}()
	<-getStarted

	type transferResult struct {
		pointer uintptr
		err error
	}
	transferDone := make(chan transferResult, 1)
	go func() {
		got, transferErr := array.TransferToVariant()
		transferDone <- transferResult{pointer: got, err: transferErr}
	}()

	// Wait for TransferToVariant to reserve the descriptor while the Element
	// read is still pinned. This makes the transfer-wins ordering deterministic.
	deadline := time.Now().Add(2 * time.Second)
	for {
		array.closeMu.Lock()
		reserved := array.closing && array.closeWait
		array.closeMu.Unlock()
		if reserved {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("TransferToVariant did not reserve the descriptor")
		}
		runtime.Gosched()
	}

	// An independent Close caller waits for the transfer reservation to
	// finish. Run it asynchronously: blocking here would prevent this test
	// from releasing the Element read that TransferToVariant is draining.
	closeStarted := make(chan struct{})
	closeDone := make(chan error, 1)
	go func() {
		close(closeStarted)
		closeDone <- array.Close()
	}()
	<-closeStarted
	select {
	case err := <-closeDone:
		t.Fatalf("concurrent Close returned before the transfer reservation drained: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	if got := array.Pointer(); got != 0 {
		t.Fatalf("Pointer during transfer reservation=%#x, want zero", got)
	}

	close(releaseGet)
	if err := <-elementDone; err != nil {
		t.Fatalf("Element: %v", err)
	}
	result := <-transferDone
	if result.err != nil {
		t.Fatalf("TransferToVariant: %v", result.err)
	}
	if result.pointer != pointer {
		t.Fatalf("transferred pointer=%#x, want %#x", result.pointer, pointer)
	}
	if got := array.Pointer(); got != 0 {
		t.Fatalf("Pointer after transfer=%#x, want zero", got)
	}
	if err := array.Close(); err != nil {
		t.Fatalf("wrapper Close after transfer: %v", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after transfer: %v", err)
	}
	if destroyCalls != 0 {
		t.Fatalf("wrapper/scope destroyed transferred SAFEARRAY %d times, want zero", destroyCalls)
	}
}


func TestNativeAutomationSafeArrayTransferReleasesReservationWhenDisownFailsAfterRead(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear, oldDestroy := safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall = oldGet, oldClear, oldDestroy
	}()

	const pointer = uintptr(0x995700)
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	getStarted, releaseGet := make(chan struct{}), make(chan struct{})
	safeArrayGetElementCall = func(got uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayGetElement pointer=%#x, want %#x", got, pointer)
		}
		close(getStarted)
		<-releaseGet
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTI4)
		*(*int32)(unsafe.Pointer(&layout.alignment)) = 31
		return 0
	}
	variantClearCall = func(unsafe.Pointer) uintptr { return 0 }
	destroyCalls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer)
		}
		destroyCalls++
		return 0
	}

	var scope AutomationResourceScope
	array := &NativeAutomationSafeArray{pointer: pointer}
	resource, err := scope.Own(array.Close)
	if err != nil {
		t.Fatalf("register SAFEARRAY cleanup: %v", err)
	}
	array.resource = resource
	releaseUse, err := scope.BeginUse()
	if err != nil {
		t.Fatalf("BeginUse: %v", err)
	}
	defer releaseUse()

	elementDone := make(chan error, 1)
	go func() {
		value, readErr := array.Element(0)
		if readErr == nil && value.Value != int32(31) {
			readErr = fmt.Errorf("element value=%v, want 31", value.Value)
		}
		elementDone <- readErr
	}()
	<-getStarted

	type transferResult struct {
		pointer uintptr
		err error
	}
	transferDone := make(chan transferResult, 1)
	go func() {
		got, transferErr := array.TransferToVariant()
		transferDone <- transferResult{pointer: got, err: transferErr}
	}()

	deadline := time.Now().Add(2 * time.Second)
	for {
		array.closeMu.Lock()
		reserved := array.closing && array.closeWait
		array.closeMu.Unlock()
		if reserved {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("TransferToVariant did not reserve the descriptor")
		}
		runtime.Gosched()
	}

	close(releaseGet)
	if err := <-elementDone; err != nil {
		t.Fatalf("Element: %v", err)
	}
	result := <-transferDone
	if result.err == nil {
		t.Fatalf("TransferToVariant succeeded despite active scope lease: %#x", result.pointer)
	}
	if result.pointer != 0 {
		t.Fatalf("failed transfer returned pointer %#x, want zero", result.pointer)
	}
	array.closeMu.Lock()
	closing, closeWait, activeReads := array.closing, array.closeWait, array.activeReads
	array.closeMu.Unlock()
	if closing || closeWait || activeReads != 0 {
		t.Fatalf("reservation after failed Disown: closing=%v closeWait=%v activeReads=%d", closing, closeWait, activeReads)
	}
	if got := array.Pointer(); got != pointer {
		t.Fatalf("pointer after failed transfer=%#x, want %#x", got, pointer)
	}
	if destroyCalls != 0 {
		t.Fatalf("SafeArrayDestroy ran before scope cleanup: %d", destroyCalls)
	}

	releaseUse()
	if err := scope.Close(); err != nil {
		t.Fatalf("scope.Close: %v", err)
	}
	if destroyCalls != 1 || array.Pointer() != 0 {
		t.Fatalf("final state: destroyCalls=%d pointer=%#x, want 1 and NULL", destroyCalls, array.Pointer())
	}
}
