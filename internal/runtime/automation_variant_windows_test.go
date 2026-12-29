//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"math"
	"math/big"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"
)

func TestNativeAutomationVariantArgABIShape(t *testing.T) {
	if got := NativeAutomationVariantArgSize(); got != 24 {
		t.Fatalf("VARIANTARG size = %d, want 24", got)
	}
	if got := unsafe.Offsetof(nativeVARIANTARGLayout{}.alignment); got != 8 {
		t.Fatalf("union payload offset = %d, want 8-byte union start", got)
	}
}

func TestBuildNativeAutomationVariantArgScalarPayloads(t *testing.T) {
	cases := []struct {
		name     string
		value    AutomationValue
		wantType uint16
		check    func([]byte) bool
	}{
		{"i4", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(-123)}, uint16(AutomationVTI4), func(b []byte) bool { return int32(binary.LittleEndian.Uint32(b[:4])) == -123 }},
		{"bool", AutomationValue{VARTYPE: AutomationVTBool, Value: true}, uint16(AutomationVTBool), func(b []byte) bool { return binary.LittleEndian.Uint16(b[:2]) == 0xffff }},
		{"r8", AutomationValue{VARTYPE: AutomationVTR8, Value: float64(3.25)}, uint16(AutomationVTR8), func(b []byte) bool { return math.Float64frombits(binary.LittleEndian.Uint64(b[:])) == 3.25 }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var scope AutomationResourceScope
			value, err := BuildNativeAutomationVariantArg(test.value, &scope)
			if err != nil {
				t.Fatal(err)
			}
			if value.VARTYPE() != test.wantType {
				t.Fatalf("VARTYPE = %#x, want %#x", value.VARTYPE(), test.wantType)
			}
			if !test.check(value.layout.unionBytes()[:]) {
				t.Fatalf("unexpected native payload: %x", value.layout.unionBytes())
			}
			if err := scope.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBuildNativeAutomationVariantArgTransfersBSTRToVariantClear(t *testing.T) {
	var scope AutomationResourceScope
	value, err := BuildNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "A\x00中🙂Z"}, &scope)
	if err != nil {
		t.Fatal(err)
	}
	pointer := uintptr(binary.LittleEndian.Uint64(value.layout.unionBytes()[:]))
	if pointer == 0 {
		t.Fatal("BSTR pointer is NULL")
	}
	length, _, _ := procSysStringLen.Call(pointer)
	if length != uintptr(NewAutomationBSTR("A\x00中🙂Z").Len()) {
		t.Fatalf("BSTR length = %d", length)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if value.VARTYPE() != uint16(AutomationVTEmpty) {
		t.Fatalf("VariantClear left VARTYPE %#x", value.VARTYPE())
	}
}

func TestBuildNativeAutomationVariantArgRejectsUnsupportedPayloadKinds(t *testing.T) {
	cases := []AutomationValue{
		{VARTYPE: AutomationVTArray | AutomationVTVariant, Value: []AutomationValue{}},
		{VARTYPE: AutomationVTUI4, Value: uint32(42)}, // valid Automation value, not yet supported by native VARIANTARG marshalling
	}
	for _, value := range cases {
		var scope AutomationResourceScope
		if _, err := BuildNativeAutomationVariantArg(value, &scope); err == nil {
			t.Fatalf("unsupported VARTYPE %#x accepted", value.VARTYPE)
		}
	}
}

func TestNativeAutomationVariantArgBufferBuildLeaseBlocksConcurrentScopeClose(t *testing.T) {
	originalAddRef, originalRelease, originalClear := nativeCOMAddRefCall, nativeCOMReleaseCall, variantClearCall
	defer func() {
		nativeCOMAddRefCall, nativeCOMReleaseCall, variantClearCall = originalAddRef, originalRelease, originalClear
	}()

	vtable := [3]uintptr{1, 2, 3}
	object := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	pointer := uintptr(unsafe.Pointer(&object[0]))
	addRefEntered := make(chan struct{})
	continueAddRef := make(chan struct{})
	closeDone := make(chan error, 1)
	var clears, releases int
	nativeCOMAddRefCall = func(_ uintptr, got uintptr) uintptr {
		if got != pointer { t.Fatalf("AddRef pointer=%#x want %#x", got, pointer) }
		close(addRefEntered)
		<-continueAddRef
		return 2
	}
	nativeCOMReleaseCall = func(_ uintptr, got uintptr) {
		if got != pointer { t.Fatalf("Release pointer=%#x want %#x", got, pointer) }
		releases++
	}
	variantClearCall = func(address unsafe.Pointer) uintptr {
		clears++
		layout := (*nativeVARIANTARGLayout)(address)
		if AutomationVARTYPE(layout.vt) != AutomationVTDispatch {
			t.Fatalf("VariantClear VARTYPE=%#x want VT_DISPATCH", layout.vt)
		}
		nativeCOMReleaseCall(3, uintptr(binary.LittleEndian.Uint64(layout.unionBytes())))
		layout.vt = uint16(AutomationVTEmpty)
		return 0
	}

	reference := &NativeAutomationDispatchReference{pointer: pointer}
	var scope AutomationResourceScope
	buildDone := make(chan error, 1)
	go func() {
		_, err := BuildNativeAutomationVariantArgBuffer([]AutomationValue{
			{VARTYPE: AutomationVTDispatch, Value: reference},
		}, &scope)
		buildDone <- err
	}()
	<-addRefEntered
	go func() { closeDone <- scope.Close() }()

	select {
	case err := <-closeDone:
		t.Fatalf("scope Close completed during active buffer build lease: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(continueAddRef)
	if err := <-buildDone; err != nil {
		t.Fatalf("build buffer while Close waits: %v", err)
	}
	if err := <-closeDone; err != nil {
		t.Fatalf("scope Close after buffer build: %v", err)
	}
	if clears != 1 || releases != 1 {
		t.Fatalf("VariantClear=%d Release=%d, want one each", clears, releases)
	}
	if reference.Pointer() != pointer {
		t.Fatal("buffer cleanup released caller-owned source reference")
	}
	if err := reference.Close(); err != nil {
		t.Fatal(err)
	}
	if releases != 2 {
		t.Fatalf("total Release calls=%d want 2", releases)
	}
}

func TestNativeAutomationVariantArgBufferUsesContiguousABIStride(t *testing.T) {
	values := []AutomationValue{
		{VARTYPE: AutomationVTI4, Value: int32(11)},
		{VARTYPE: AutomationVTBool, Value: true},
		{VARTYPE: AutomationVTBSTR, Value: "buffer"},
	}
	var scope AutomationResourceScope
	buffer, err := BuildNativeAutomationVariantArgBuffer(values, &scope)
	if err != nil {
		t.Fatal(err)
	}
	if buffer.Len() != len(values) {
		t.Fatalf("buffer length = %d, want %d", buffer.Len(), len(values))
	}
	if buffer.Pointer() == 0 {
		t.Fatal("non-empty rgvarg buffer has NULL pointer")
	}
	base := uintptr(unsafe.Pointer(&buffer.layouts[0]))
	for i := range buffer.layouts {
		got := uintptr(unsafe.Pointer(&buffer.layouts[i])) - base
		want := uintptr(i) * NativeAutomationVariantArgSize()
		if got != want {
			t.Fatalf("argument %d offset = %d, want contiguous offset %d", i, got, want)
		}
	}
	if buffer.layouts[0].vt != uint16(AutomationVTI4) || buffer.layouts[1].vt != uint16(AutomationVTBool) || buffer.layouts[2].vt != uint16(AutomationVTBSTR) {
		t.Fatalf("unexpected rgvarg VARTYPE sequence: %#v", buffer.layouts)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAutomationVariantArgBufferCleansPartialBuild(t *testing.T) {
	values := []AutomationValue{
		{VARTYPE: AutomationVTBSTR, Value: "allocated before failure"},
		{VARTYPE: AutomationVTDispatch, Value: struct{}{}},
	}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationVariantArgBuffer(values, &scope); err == nil {
		t.Fatal("unsupported dispatch value unexpectedly marshalled")
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationTimeToOLEDateAcceptsPreEpoch(t *testing.T) {
	value := time.Date(1899, time.December, 29, 12, 0, 0, 0, time.UTC)
	encoded, err := automationTimeToOLEDate(value)
	if err != nil {
		t.Fatalf("pre-epoch OLE DATE rejected: %v", err)
	}
	if math.Abs(encoded-(-1.5)) > 1e-10 {
		t.Fatalf("pre-epoch OLE DATE = %.12f, want -1.5", encoded)
	}
	decoded, err := oleDateToAutomationTime(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !decoded.Equal(value) {
		t.Fatalf("round-trip date = %s, want %s", decoded, value)
	}
}


func TestNativeAutomationVariantArgBufferRetriesOnlyFailedClear(t *testing.T) {
	original := variantClearCall
	defer func() { variantClearCall = original }()
	buffer := &NativeAutomationVariantArgBuffer{
		layouts:            make([]nativeVARIANTARGLayout, 3),
		elementInitialized: []bool{true, true, true},
		initialized:        true,
	}
	var calls []uintptr
	failedOnce := false
	base := uintptr(unsafe.Pointer(&buffer.layouts[0]))
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		calls = append(calls, uintptr(pointer)-base)
		if uintptr(pointer)-base == NativeAutomationVariantArgSize() && !failedOnce {
			failedOnce = true
			return uintptr(uint32(0x80004005))
		}
		return 0
	}
	if err := buffer.Clear(); err == nil {
		t.Fatal("first Clear succeeded despite injected middle-element failure")
	}
	if buffer.initialized != true {
		t.Fatal("buffer marked fully cleared after partial failure")
	}
	if want := []bool{false, true, false}; !reflect.DeepEqual(buffer.elementInitialized, want) {
		t.Fatalf("initialized elements after first pass = %v, want %v", buffer.elementInitialized, want)
	}
	if err := buffer.Clear(); err != nil {
		t.Fatalf("retry Clear: %v", err)
	}
	if buffer.initialized {
		t.Fatal("buffer remains initialized after successful retry")
	}
	wantCalls := []uintptr{2 * NativeAutomationVariantArgSize(), NativeAutomationVariantArgSize(), 0, NativeAutomationVariantArgSize()}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("VariantClear offsets = %v, want %v", calls, wantCalls)
	}
	if err := buffer.Clear(); err != nil || !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("Clear after success: err=%v calls=%v", err, calls)
	}
}


func TestNativeAutomationVariantArgClearCanRetryFailure(t *testing.T) {
	original := variantClearCall
	defer func() { variantClearCall = original }()
	calls := 0
	variant := &NativeAutomationVariantArg{initialized: true}
	variant.layout.vt = uint16(AutomationVTI4)
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		if pointer != unsafe.Pointer(&variant.layout) {
			t.Fatalf("VariantClear pointer=%#x, want %#x", pointer, unsafe.Pointer(&variant.layout))
		}
		calls++
		if got := variant.VARTYPE(); got != 0 {
			t.Fatalf("VARTYPE during VariantClear=%#x, want unavailable (0)", got)
		}
		if calls == 1 {
			return uintptr(uint32(0x80004005))
		}
		variant.layout.vt = uint16(AutomationVTEmpty)
		return 0
	}
	if err := variant.Clear(); err == nil {
		t.Fatal("first Clear succeeded despite injected failure")
	}
	if !variant.initialized {
		t.Fatal("variant lost cleanup obligation after failed VariantClear")
	}
	if got := variant.VARTYPE(); got != uint16(AutomationVTI4) {
		t.Fatalf("VARTYPE after failed Clear=%#x, want original VT_I4", got)
	}
	if err := variant.Clear(); err != nil {
		t.Fatalf("retry Clear: %v", err)
	}
	if variant.initialized || calls != 2 {
		t.Fatalf("initialized=%v calls=%d, want false and 2", variant.initialized, calls)
	}
	if got := variant.VARTYPE(); got != uint16(AutomationVTEmpty) {
		t.Fatalf("VARTYPE after successful Clear=%#x, want VT_EMPTY", got)
	}
	if err := variant.Clear(); err != nil || calls != 2 {
		t.Fatalf("Clear after success: err=%v calls=%d", err, calls)
	}
}


func TestNativeAutomationVariantArgBufferPartialBuildRetriesTransferredSafeArray(t *testing.T) {
	originalClear := variantClearCall
	defer func() { variantClearCall = originalClear }()
	arrayValue := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Value: []AutomationValue{
			{VARTYPE: AutomationVTI4, Value: int32(41)},
			{VARTYPE: AutomationVTBSTR, Value: "array-owned BSTR"},
		},
		Bounds: []ArrayBound{{Lower: -2, Upper: -1}},
	}
	values := []AutomationValue{
		arrayValue,
		{VARTYPE: AutomationVTBSTR, Value: "scalar BSTR"},
		{VARTYPE: AutomationVTDispatch, Value: struct{}{}}, // deliberately unsupported after both earlier slots were built
	}
	var scope AutomationResourceScope
	var arraySlot uintptr
	var bufferBase uintptr
	var offsets []uintptr
	failedArrayClear := false
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		if bufferBase == 0 && AutomationVARTYPE((*nativeVARIANTARGLayout)(pointer).vt) != AutomationVTEmpty {
			// SAFEARRAY construction clears temporary element VARIANTs before
			// the argument buffer is rolled back. Ignore those stack-local
			// temporaries until Buffer.Clear reaches its final empty slot.
			return originalClear(pointer)
		}
		if bufferBase == 0 {
			// Buffer.Clear traverses from the last slot, which is still VT_EMPTY
			// because the later argument failed before it could be marshalled.
			bufferBase = uintptr(pointer) - 2*NativeAutomationVariantArgSize()
		}
		offset := uintptr(pointer) - bufferBase
		offsets = append(offsets, offset)
		if offset == 0 {
			arraySlot = uintptr(pointer)
			if !failedArrayClear {
				failedArrayClear = true
				return uintptr(uint32(0x80004005))
			}
		}
		return originalClear(pointer)
	}
	if _, err := BuildNativeAutomationVariantArgBuffer(values, &scope); err == nil {
		t.Fatal("unsupported trailing dispatch argument unexpectedly marshalled")
	}
	if !failedArrayClear || arraySlot == 0 {
		t.Fatal("partial build did not attempt cleanup of the transferred SAFEARRAY slot")
	}
	// The failed immediate cleanup must remain registered with the caller's
	// scope; closing it retries the same array-bearing VARIANTARG.
	if err := scope.Close(); err != nil {
		t.Fatalf("resource-scope retry after partial argument build: %v", err)
	}
	if len(offsets) != 4 {
		t.Fatalf("VariantClear calls=%d offsets=%v, want 4 calls (empty, scalar BSTR, array failure, array retry)", len(offsets), offsets)
	}
	if offsets[0] != 2*NativeAutomationVariantArgSize() ||
		offsets[1] != NativeAutomationVariantArgSize() ||
		offsets[2] != 0 || offsets[3] != 0 {
		t.Fatalf("VariantClear offsets=%v, want reverse-order [2*stride, stride, 0, 0]", offsets)
	}
	if err := scope.Close(); err != nil || len(offsets) != 4 {
		t.Fatalf("scope Close after successful retry: err=%v offsets=%v", err, offsets)
	}
}


func TestNativeAutomationVariantArgBufferRetriesMultipleFailedSlotsOnly(t *testing.T) {
	original := variantClearCall
	defer func() { variantClearCall = original }()
	buffer := &NativeAutomationVariantArgBuffer{
		layouts: make([]nativeVARIANTARGLayout, 4),
		elementInitialized: []bool{true, true, true, true},
		initialized: true,
	}
	base := uintptr(unsafe.Pointer(&buffer.layouts[0]))
	failed := map[uintptr]bool{
		0: false,
		2 * NativeAutomationVariantArgSize(): false,
	}
	var offsets []uintptr
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		offset := uintptr(pointer) - base
		offsets = append(offsets, offset)
		if wasInjected, ok := failed[offset]; ok && !wasInjected {
			failed[offset] = true
			return uintptr(uint32(0x80004005))
		}
		return 0
	}
	if err := buffer.Clear(); err == nil {
		t.Fatal("first Clear succeeded despite two injected slot failures")
	}
	if want := []bool{true, false, true, false}; !reflect.DeepEqual(buffer.elementInitialized, want) {
		t.Fatalf("initialized slots after first pass=%v, want %v", buffer.elementInitialized, want)
	}
	if !buffer.initialized {
		t.Fatal("buffer marked fully cleared while two slots still own cleanup obligations")
	}
	if err := buffer.Clear(); err != nil {
		t.Fatalf("retry Clear for failed slots: %v", err)
	}
	if buffer.initialized {
		t.Fatal("buffer remains initialized after all failed slots were retried")
	}
	wantOffsets := []uintptr{
		3 * NativeAutomationVariantArgSize(),
		2 * NativeAutomationVariantArgSize(),
		NativeAutomationVariantArgSize(),
		0,
		2 * NativeAutomationVariantArgSize(),
		0,
	}
	if !reflect.DeepEqual(offsets, wantOffsets) {
		t.Fatalf("VariantClear offsets=%v, want %v", offsets, wantOffsets)
	}
	if err := buffer.Clear(); err != nil || !reflect.DeepEqual(offsets, wantOffsets) {
		t.Fatalf("Clear after successful retries: err=%v offsets=%v", err, offsets)
	}
}


func TestBuildNativeAutomationVariantArgClosedScopeRetriesLateBSTRCleanupOnce(t *testing.T) {
	original := variantClearCall
	defer func() { variantClearCall = original }()

	var scope AutomationResourceScope
	if err := scope.Close(); err != nil {
		t.Fatalf("close scope before registration: %v", err)
	}
	calls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		calls++
		if pointer == nil {
			t.Fatal("VariantClear received a nil VARIANT pointer")
		}
		if calls == 1 {
			// Simulate a transient failure. Do not clear the real BSTR so
			// the retained cleanup callback can safely retry it.
			return uintptr(uint32(0x80004005))
		}
		return original(pointer)
	}

	_, err := BuildNativeAutomationVariantArg(
		AutomationValue{VARTYPE: AutomationVTBSTR, Value: "late registration BSTR"},
		&scope,
	)
	if err == nil {
		t.Fatal("BuildNativeAutomationVariantArg succeeded with a closed scope")
	}
	if calls != 1 {
		t.Fatalf("VariantClear calls after late registration=%d, want exactly 1", calls)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if calls != 2 {
		t.Fatalf("VariantClear calls after retry=%d, want exactly 2", calls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after successful retry: %v", err)
	}
	if calls != 2 {
		t.Fatalf("VariantClear repeated after successful retry: calls=%d, want 2", calls)
	}
}


func TestBuildNativeAutomationVariantArgRetainsDispatchAndUnknownReferences(t *testing.T) {
	originalAddRef, originalRelease, originalClear := nativeCOMAddRefCall, nativeCOMReleaseCall, variantClearCall
	defer func() {
		nativeCOMAddRefCall, nativeCOMReleaseCall, variantClearCall = originalAddRef, originalRelease, originalClear
	}()

	for _, kind := range []AutomationVARTYPE{AutomationVTDispatch, AutomationVTUnknown} {
		t.Run(map[AutomationVARTYPE]string{AutomationVTDispatch: "dispatch", AutomationVTUnknown: "unknown"}[kind], func(t *testing.T) {
			vtable := [3]uintptr{1, 2, 3}
			object := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
			pointer := uintptr(unsafe.Pointer(&object[0]))
			addRefs, releases := 0, 0
			nativeCOMAddRefCall = func(_ uintptr, got uintptr) uintptr {
				if got != pointer { t.Fatalf("AddRef pointer=%#x want %#x", got, pointer) }
				addRefs++
				return uintptr(addRefs + 1)
			}
			nativeCOMReleaseCall = func(_ uintptr, got uintptr) {
				if got != pointer { t.Fatalf("Release pointer=%#x want %#x", got, pointer) }
				releases++
			}
			var payload any
			var closeOriginal func() error
			if kind == AutomationVTDispatch {
				reference := &NativeAutomationDispatchReference{pointer: pointer}
				payload = reference
				closeOriginal = reference.Close
			} else {
				reference := &NativeAutomationUnknownReference{pointer: pointer}
				payload = reference
				closeOriginal = reference.Close
			}
			var value *NativeAutomationVariantArg
			variantClearCall = func(address unsafe.Pointer) uintptr {
				if value == nil {
					t.Fatal("VariantClear called before the native VARIANTARG was returned")
				}
				layout := &value.layout
				if AutomationVARTYPE(layout.vt) != kind { t.Fatalf("VariantClear VARTYPE=%#x want %#x", layout.vt, kind) }
				got := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
				if got != pointer { t.Fatalf("VariantClear interface pointer=%#x want %#x", got, pointer) }
				nativeCOMReleaseCall(3, got)
				layout.vt = uint16(AutomationVTEmpty)
				clear(layout.unionBytes())
				return 0
			}
			var scope AutomationResourceScope
			var err error
			value, err = BuildNativeAutomationVariantArg(AutomationValue{VARTYPE: kind, Value: payload}, &scope)
			if err != nil { t.Fatal(err) }
			if value.VARTYPE() != uint16(kind) { t.Fatalf("VARTYPE=%#x want %#x", value.VARTYPE(), kind) }
			if got := uintptr(binary.LittleEndian.Uint64(value.layout.unionBytes())); got != pointer { t.Fatalf("marshalled pointer=%#x want %#x", got, pointer) }
			if addRefs != 1 { t.Fatalf("AddRef calls=%d want 1", addRefs) }
			if err := scope.Close(); err != nil { t.Fatalf("temporary VARIANT cleanup: %v", err) }
			if releases != 1 { t.Fatalf("temporary VARIANT Release calls=%d want 1", releases) }
			if value.VARTYPE() != uint16(AutomationVTEmpty) { t.Fatalf("VariantClear left VARTYPE %#x", value.VARTYPE()) }
			if err := closeOriginal(); err != nil { t.Fatalf("close original reference: %v", err) }
			if releases != 2 { t.Fatalf("total Release calls=%d want 2", releases) }
		})
	}
}

func TestBuildNativeAutomationVariantArgMarshalsNothingAsNullDispatch(t *testing.T) {
	var scope AutomationResourceScope
	value, err := BuildNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTDispatch}, &scope)
	if err != nil { t.Fatal(err) }
	if value.VARTYPE() != uint16(AutomationVTDispatch) { t.Fatalf("VARTYPE=%#x want VT_DISPATCH", value.VARTYPE()) }
	if got := binary.LittleEndian.Uint64(value.layout.unionBytes()); got != 0 { t.Fatalf("Nothing pointer=%#x want NULL", got) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}
func TestBuildNativeAutomationVariantArgBufferClosedScopeClearsAfterMarshalling(t *testing.T) {
	original := variantClearCall
	defer func() { variantClearCall = original }()
	var scope AutomationResourceScope
	if err := scope.Close(); err != nil {
		t.Fatalf("close scope before build: %v", err)
	}
	var calls int
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		calls++
		return original(pointer)
	}
	_, err := BuildNativeAutomationVariantArgBuffer([]AutomationValue{
		{VARTYPE: AutomationVTBSTR, Value: "closed-scope buffer"},
	}, &scope)
	if err == nil {
		t.Fatal("BuildNativeAutomationVariantArgBuffer succeeded with a closed scope")
	}
	if calls != 1 {
		t.Fatalf("VariantClear calls=%d, want exactly one immediate cleanup", calls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after immediate cleanup: %v", err)
	}
	if calls != 1 {
		t.Fatalf("VariantClear repeated after successful immediate cleanup: calls=%d", calls)
	}
}
func TestBuildNativeAutomationVariantArgBufferClosedScopeReleasesMarshalledCOMReference(t *testing.T) {
	originalAddRef, originalRelease, originalClear := nativeCOMAddRefCall, nativeCOMReleaseCall, variantClearCall
	defer func() {
		nativeCOMAddRefCall, nativeCOMReleaseCall, variantClearCall = originalAddRef, originalRelease, originalClear
	}()
	vtable := [3]uintptr{1, 2, 3}
	object := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	pointer := uintptr(unsafe.Pointer(&object[0]))
	addRefs, releases, clears := 0, 0, 0
	nativeCOMAddRefCall = func(_ uintptr, got uintptr) uintptr {
		if got != pointer { t.Fatalf("AddRef pointer=%#x want %#x", got, pointer) }
		addRefs++
		return uintptr(addRefs + 1)
	}
	nativeCOMReleaseCall = func(_ uintptr, got uintptr) {
		if got != pointer { t.Fatalf("Release pointer=%#x want %#x", got, pointer) }
		releases++
	}
	variantClearCall = func(address unsafe.Pointer) uintptr {
		clears++
		nativeCOMReleaseCall(3, pointer)
		return 0
	}
	reference := &NativeAutomationDispatchReference{pointer:pointer}
	var scope AutomationResourceScope
	if err := scope.Close(); err != nil { t.Fatalf("close scope: %v", err) }
	_, err := BuildNativeAutomationVariantArgBuffer([]AutomationValue{
		{VARTYPE: AutomationVTDispatch, Value: reference},
	}, &scope)
	if err == nil { t.Fatal("buffer build succeeded with an already-closed scope") }
	if addRefs != 1 || releases != 1 || clears != 1 {
		t.Fatalf("AddRef=%d Release=%d VariantClear=%d, want 1 each", addRefs, releases, clears)
	}
	if reference.Pointer() != pointer { t.Fatal("buffer cleanup released the caller-owned source reference") }
	if err := scope.Close(); err != nil { t.Fatalf("scope Close after immediate cleanup: %v", err) }
	if addRefs != 1 || releases != 1 || clears != 1 {
		t.Fatalf("cleanup repeated: AddRef=%d Release=%d VariantClear=%d", addRefs, releases, clears)
	}
	if err := reference.Close(); err != nil { t.Fatalf("close source reference: %v", err) }
	if releases != 2 { t.Fatalf("total Release=%d want 2", releases) }
}

func TestNativeAutomationVariantDecimalUsesOverlayLayout(t *testing.T) {
	input:=AutomationValue{VARTYPE:AutomationVTDecimal,Value:"-123456789012345678901234.5678"}
	var layout nativeVARIANTARGLayout
	if err:=populateNativeAutomationVariantArg(input,&layout); err!=nil { t.Fatalf("populate VT_DECIMAL: %v",err) }
	if layout.vt!=uint16(AutomationVTDecimal) { t.Fatalf("VARIANT vt=%#x",layout.vt) }
	bytes:=unsafe.Slice((*byte)(unsafe.Pointer(&layout)),16)
	if binary.LittleEndian.Uint16(bytes[:2])!=uint16(AutomationVTDecimal) || bytes[2]!=4 || bytes[3]!=0x80 { t.Fatalf("DECIMAL overlay header=%x",bytes[:4]) }
	got,err:=automationValueFromNativeVariantWithScope(&layout,nil); if err!=nil { t.Fatalf("decode VT_DECIMAL: %v",err) }
	want:=new(big.Rat); want.SetString(input.Value.(string))
	actual:=new(big.Rat); actual.SetString(got.Value.(string))
	if got.VARTYPE!=AutomationVTDecimal || actual.Cmp(want)!=0 { t.Fatalf("decoded=%#v want %s",got,want.RatString()) }
}

func TestNativeAutomationVariantArgBufferDecimalSafeArrayRoundTrip(t *testing.T) {
	input := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Value: []AutomationValue{
			{VARTYPE: AutomationVTDecimal, Value: "0.125"},
			{VARTYPE: AutomationVTDecimal, Value: "-79228162514264337593543950335"},
		},
		Bounds: []ArrayBound{{Lower: -1, Upper: 0}, {Lower: 3, Upper: 3}},
	}
	var scope AutomationResourceScope
	buffer, err := BuildNativeAutomationVariantArgBuffer([]AutomationValue{input}, &scope)
	if err != nil {
		t.Fatalf("build VARIANTARG buffer containing SAFEARRAY(VARIANT): %v", err)
	}
	if buffer.Len() != 1 {
		t.Fatalf("buffer length=%d, want 1", buffer.Len())
	}
	layout := &buffer.layouts[0]
	if layout.vt != uint16(AutomationVTArray|AutomationVTVariant) {
		t.Fatalf("argument VARTYPE=%#x, want VT_ARRAY|VT_VARIANT", layout.vt)
	}
	if pointer := binary.LittleEndian.Uint64(layout.unionBytes()); pointer == 0 {
		t.Fatal("SAFEARRAY pointer is NULL")
	}

	decoded, err := automationValueFromNativeVariantWithScope(layout, &scope)
	if err != nil {
		t.Fatalf("decode VARIANTARG SAFEARRAY: %v", err)
	}
	if decoded.VARTYPE != AutomationVTArray|AutomationVTVariant {
		t.Fatalf("decoded VARTYPE=%#x", decoded.VARTYPE)
	}
	if !reflect.DeepEqual(decoded.Bounds, input.Bounds) {
		t.Fatalf("decoded bounds=%v, want %v", decoded.Bounds, input.Bounds)
	}
	items, ok := decoded.Value.([]AutomationValue)
	if !ok || len(items) != 2 {
		t.Fatalf("decoded array payload=%T (%v), want two AutomationValue elements", decoded.Value, decoded.Value)
	}
	for i, want := range []string{"1/8", "-79228162514264337593543950335"} {
		if items[i].VARTYPE != AutomationVTDecimal {
			t.Fatalf("element %d VARTYPE=%#x, want VT_DECIMAL", i, items[i].VARTYPE)
		}
		gotRat, ok := new(big.Rat).SetString(items[i].Value.(string))
		if !ok {
			t.Fatalf("element %d has invalid decoded Decimal %q", i, items[i].Value)
		}
		wantRat, ok := new(big.Rat).SetString(want)
		if !ok || gotRat.Cmp(wantRat) != 0 {
			t.Fatalf("element %d Decimal=%s, want %s", i, gotRat, want)
		}
	}
	// The decoded elements are borrowed copies. Closing the shared scope must
	// clear their temporary VARIANTs before clearing the owning argument
	// VARIANT, which in turn destroys the transferred SAFEARRAY exactly once.
	if err := scope.Close(); err != nil {
		t.Fatalf("close VARIANTARG/SAFEARRAY resource scope: %v", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent resource-scope Close: %v", err)
	}
}

func TestBuildNativeAutomationVariantArgBufferRetainsFailedNestedArrayBuildCleanup(t *testing.T) {
	oldCreate, oldPut, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall
	oldClear, oldAddRef, oldRelease := variantClearCall, nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall = oldCreate, oldPut, oldDestroy
		variantClearCall, nativeCOMAddRefCall, nativeCOMReleaseCall = oldClear, oldAddRef, oldRelease
	}()

	vtable := [3]uintptr{1, 2, 3}
	object := newNativeSafeArrayTestCOMObject(t, &vtable)
	reference, err := AdoptNativeAutomationDispatchReference(object)
	if err != nil {
		t.Fatal(err)
	}
	addRefs, releases := 0, 0
	nativeCOMAddRefCall = func(_, pointer uintptr) uintptr {
		if pointer != object {
			t.Fatalf("AddRef pointer=%#x, want %#x", pointer, object)
		}
		addRefs++
		return uintptr(addRefs + 1)
	}
	nativeCOMReleaseCall = func(_, pointer uintptr) {
		if pointer != object {
			t.Fatalf("Release pointer=%#x, want %#x", pointer, object)
		}
		releases++
	}

	const arrayPointer = uintptr(0x771100)
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) {
		return arrayPointer, nil
	}
	safeArrayPutElementCall = func(pointer uintptr, _, element unsafe.Pointer) uintptr {
		if pointer != arrayPointer {
			t.Fatalf("SafeArrayPutElement pointer=%#x, want %#x", pointer, arrayPointer)
		}
		layout := (*nativeVARIANTARGLayout)(element)
		if layout.vt != uint16(AutomationVTDispatch) {
			t.Fatalf("element VARTYPE=%#x, want VT_DISPATCH", layout.vt)
		}
		return uintptr(uint32(0x80004005))
	}
	destroyCalls := 0
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if pointer != arrayPointer {
			t.Fatalf("SafeArrayDestroy pointer=%#x, want %#x", pointer, arrayPointer)
		}
		destroyCalls++
		return 0
	}
	dispatchClearCalls, emptyClearCalls := 0, 0
	variantClearCall = func(address unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(address)
		switch AutomationVARTYPE(layout.vt) {
		case AutomationVTDispatch:
			dispatchClearCalls++
			if dispatchClearCalls <= 2 {
				// Fail both the immediate temporary close and the child-scope
				// retry. Only the outer scope's retained retry may release it.
				return uintptr(uint32(0x80004005))
			}
			nativeCOMReleaseCall(3, uintptr(binary.LittleEndian.Uint64(layout.unionBytes())))
			*layout = nativeVARIANTARGLayout{}
		case AutomationVTEmpty:
			emptyClearCalls++
		default:
			t.Fatalf("unexpected cleanup VARTYPE %#x", layout.vt)
		}
		return 0
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value:   []AutomationValue{{VARTYPE: AutomationVTDispatch, Value: reference}},
	}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationVariantArgBuffer([]AutomationValue{value}, &scope); err == nil ||
		!strings.Contains(err.Error(), "SafeArrayPutElement element 0 failed") {
		t.Fatalf("buffer build error=%v, want nested SAFEARRAY PutElement failure", err)
	}
	if addRefs != 1 || releases != 0 {
		t.Fatalf("COM refs after failed child cleanup: AddRef=%d Release=%d, want 1 and 0", addRefs, releases)
	}
	if dispatchClearCalls != 2 || destroyCalls != 1 || emptyClearCalls != 1 {
		t.Fatalf("initial cleanup: dispatch VariantClear=%d SafeArrayDestroy=%d empty VariantClear=%d, want 2, 1, 1", dispatchClearCalls, destroyCalls, emptyClearCalls)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("outer scope Close should retry retained child cleanup: %v", err)
	}
	if releases != 1 || dispatchClearCalls != 3 || destroyCalls != 1 {
		t.Fatalf("after child cleanup retry: Release=%d dispatch VariantClear=%d SafeArrayDestroy=%d, want 1, 3, 1", releases, dispatchClearCalls, destroyCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent outer scope Close: %v", err)
	}
	if releases != 1 || dispatchClearCalls != 3 || destroyCalls != 1 {
		t.Fatalf("cleanup repeated after retry: Release=%d dispatch VariantClear=%d SafeArrayDestroy=%d", releases, dispatchClearCalls, destroyCalls)
	}
	if err := reference.Close(); err != nil {
		t.Fatalf("close source COM reference: %v", err)
	}
	if releases != 2 {
		t.Fatalf("total COM Release calls=%d, want temporary plus source reference", releases)
	}
}

func TestBuildNativeAutomationVariantArgBufferReclaimsTransferredSafeArrayAfterLaterMarshalFailure(t *testing.T) {
	oldCreate, oldPut, oldDestroy, oldClear := safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall, variantClearCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall, variantClearCall = oldCreate, oldPut, oldDestroy, oldClear
	}()
	const arrayPointer = uintptr(0x771100)
	createCalls, putCalls, destroyCalls := 0, 0, 0
	safeArrayCreateCall = func(vt, dimensions uintptr, bounds unsafe.Pointer) (uintptr, error) {
		createCalls++
		if vt != uintptr(AutomationVTVariant) || dimensions != 1 || bounds == nil {
			t.Errorf("SafeArrayCreate args vt=%#x dimensions=%d bounds=%#x", vt, dimensions, bounds)
		}
		return arrayPointer, nil
	}
	safeArrayPutElementCall = func(pointer uintptr, indices, value unsafe.Pointer) uintptr {
		putCalls++
		if pointer != arrayPointer || indices == nil || value == nil {
			t.Errorf("SafeArrayPutElement args pointer=%#x indices=%#x value=%#x", pointer, indices, value)
		}
		return 0
	}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyCalls++
		if pointer != arrayPointer {
			t.Errorf("SafeArrayDestroy pointer=%#x, want %#x", pointer, arrayPointer)
		}
		return 0
	}
	arrayClearCalls := 0
	variantClearCall = func(address unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(address)
		if AutomationVARTYPE(layout.vt) != AutomationVTArray|AutomationVTVariant {
			// Building the SAFEARRAY also clears its temporary scalar element.
			// That cleanup is unrelated to the transferred array slot and must
			// not consume the injected one-shot array-clear failure.
			return 0
		}
		arrayClearCalls++
		if arrayClearCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		return safeArrayDestroyCall(arrayPointer)
	}
	values := []AutomationValue{
		{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Value:   []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(9)}},
			Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		},
		{VARTYPE: AutomationVTUI4, Value: uint32(42)}, // valid Automation value, unsupported by native VARIANTARG marshalling
	}
	var scope AutomationResourceScope
	_, err := BuildNativeAutomationVariantArgBuffer(values, &scope)
	if err == nil || !strings.Contains(err.Error(), "marshal native VARIANTARG 1") {
		t.Fatalf("buffer build error=%v, want second-slot marshal failure", err)
	}
	if createCalls != 1 || putCalls != 1 {
		t.Fatalf("SafeArrayCreate=%d SafeArrayPutElement=%d, want 1 each", createCalls, putCalls)
	}
	if arrayClearCalls != 1 || destroyCalls != 0 {
		t.Fatalf("initial cleanup VariantClear=%d SafeArrayDestroy=%d, want 1 and 0 (failed VariantClear retains ownership)", arrayClearCalls, destroyCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope.Close should retry the buffer's failed VariantClear: %v", err)
	}
	if arrayClearCalls != 2 || destroyCalls != 1 {
		t.Fatalf("after retry VariantClear=%d SafeArrayDestroy=%d, want 2 and 1", arrayClearCalls, destroyCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope.Close: %v", err)
	}
	if arrayClearCalls != 2 || destroyCalls != 1 {
		t.Fatalf("cleanup repeated after success: VariantClear=%d SafeArrayDestroy=%d", arrayClearCalls, destroyCalls)
	}
}

func TestBuildNativeAutomationVariantArgBufferClearsTransferredSafeArraysInReverseOrderAndRetriesOnlyFailure(t *testing.T) {
	oldCreate, oldPut, oldDestroy, oldClear := safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall, variantClearCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall, variantClearCall = oldCreate, oldPut, oldDestroy, oldClear
	}()
	pointers := []uintptr{0x771100, 0x772200}
	createCalls, putCalls := 0, 0
	safeArrayCreateCall = func(_ uintptr, dimensions uintptr, bounds unsafe.Pointer) (uintptr, error) {
		if dimensions != 1 || bounds == nil { t.Errorf("SafeArrayCreate dimensions=%d bounds=%#x", dimensions, bounds) }
		if createCalls >= len(pointers) { t.Fatalf("unexpected SafeArrayCreate call %d", createCalls+1) }
		pointer := pointers[createCalls]
		createCalls++
		return pointer, nil
	}
	safeArrayPutElementCall = func(pointer uintptr, indices, value unsafe.Pointer) uintptr {
		putCalls++
		if pointer != pointers[0] && pointer != pointers[1] { t.Errorf("SafeArrayPutElement pointer=%#x is unknown", pointer) }
		if indices == nil || value == nil { t.Errorf("SafeArrayPutElement indices=%#x value=%#x", indices, value) }
		return 0
	}
	var destroyOrder []uintptr
	safeArrayDestroyCall = func(pointer uintptr) uintptr { destroyOrder = append(destroyOrder, pointer); return 0 }
	var clearOrder []uintptr
	failedSecondArrayClear := false
	variantClearCall = func(address unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(address)
		if AutomationVARTYPE(layout.vt) != AutomationVTArray|AutomationVTVariant {
			// Recursive SAFEARRAY construction clears its scalar temporaries
			// before the completed arrays are transferred into the argument buffer.
			return 0
		}
		pointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
		if pointer != pointers[0] && pointer != pointers[1] {
			t.Errorf("VariantClear array pointer=%#x is unknown", pointer)
			return uintptr(uint32(0x80004005))
		}
		clearOrder = append(clearOrder, pointer)
		if pointer == pointers[1] && !failedSecondArrayClear {
			failedSecondArrayClear = true
			return uintptr(uint32(0x80004005))
		}
		return safeArrayDestroyCall(pointer)
	}
	arrayValue := func(number int32) AutomationValue {
		return AutomationValue{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Value: []AutomationValue{{VARTYPE: AutomationVTI4, Value: number}},
			Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		}
	}
	values := []AutomationValue{
		arrayValue(10),
		arrayValue(20),
		{VARTYPE: AutomationVTUI4, Value: uint32(42)},
	}
	var scope AutomationResourceScope
	_, err := BuildNativeAutomationVariantArgBuffer(values, &scope)
	if err == nil || !strings.Contains(err.Error(), "marshal native VARIANTARG 2") {
		t.Fatalf("buffer build error=%v, want third-slot marshal failure", err)
	}
	if createCalls != 2 || putCalls != 2 { t.Fatalf("SafeArrayCreate=%d SafeArrayPutElement=%d, want 2 each", createCalls, putCalls) }
	if got, want := clearOrder, []uintptr{pointers[1], pointers[0]}; !reflect.DeepEqual(got, want) {
		t.Fatalf("initial VariantClear order=%#v, want %#v", got, want)
	}
	if got, want := destroyOrder, []uintptr{pointers[0]}; !reflect.DeepEqual(got, want) {
		t.Fatalf("initial SafeArrayDestroy order=%#v, want %#v", got, want)
	}
	if err := scope.Close(); err != nil { t.Fatalf("scope.Close retry: %v", err) }
	if got, want := clearOrder, []uintptr{pointers[1], pointers[0], pointers[1]}; !reflect.DeepEqual(got, want) {
		t.Fatalf("VariantClear attempts=%#v, want %#v", got, want)
	}
	if got, want := destroyOrder, []uintptr{pointers[0], pointers[1]}; !reflect.DeepEqual(got, want) {
		t.Fatalf("SafeArrayDestroy order=%#v, want %#v", got, want)
	}
	if err := scope.Close(); err != nil { t.Fatalf("idempotent scope.Close: %v", err) }
	if len(clearOrder) != 3 || len(destroyOrder) != 2 { t.Fatalf("cleanup repeated: VariantClear=%d SafeArrayDestroy=%d", len(clearOrder), len(destroyOrder)) }
}

func TestNativeAutomationVariantArgBufferClearSerializesWithScopeClose(t *testing.T) {
	oldClear := variantClearCall
	defer func() { variantClearCall = oldClear }()
	entered := make(chan struct{})
	release := make(chan struct{})
	var clearCalls int
	var clearCallsMu sync.Mutex
	var buffer *NativeAutomationVariantArgBuffer
	variantClearCall = func(address unsafe.Pointer) uintptr {
		clearCallsMu.Lock()
		clearCalls++
		clearCallsMu.Unlock()
		close(entered)
		<-release
		if buffer == nil {
			t.Fatal("VariantClear called before buffer construction completed")
		}
		layout := &buffer.layouts[0]
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}
	var scope AutomationResourceScope
	var err error
	buffer, err = BuildNativeAutomationVariantArgBuffer([]AutomationValue{
		{VARTYPE: AutomationVTI4, Value: int32(42)},
	}, &scope)
	if err != nil {
		t.Fatalf("build buffer: %v", err)
	}
	clearDone := make(chan error, 1)
	go func() { clearDone <- buffer.Clear() }()
	<-entered
	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	var concurrentCloseErr error
	select {
	case concurrentCloseErr = <-closeDone:
		if !errors.Is(concurrentCloseErr, ErrAutomationResourceCleanupInProgress) {
			t.Fatalf("concurrent scope.Close error = %v, want cleanup-in-progress", concurrentCloseErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("concurrent scope.Close blocked behind reentrant native cleanup")
	}
	close(release)
	if err := <-clearDone; err != nil {
		t.Fatalf("direct buffer.Clear: %v", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope.Close retry after active Clear: %v", err)
	}
	clearCallsMu.Lock()
	gotCalls := clearCalls
	clearCallsMu.Unlock()
	if gotCalls != 1 {
		t.Fatalf("VariantClear calls=%d, want exactly 1 across concurrent Clear and scope.Close", gotCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("repeated scope.Close: %v", err)
	}
	clearCallsMu.Lock()
	gotCalls = clearCalls
	clearCallsMu.Unlock()
	if gotCalls != 1 {
		t.Fatalf("VariantClear repeated after completion: calls=%d", gotCalls)
	}
}


func TestNativeAutomationVariantArgBufferContinuesAfterVariantClearPanicAndRetries(t *testing.T) {
	original := variantClearCall
	defer func() { variantClearCall = original }()
	buffer := &NativeAutomationVariantArgBuffer{
		layouts:            make([]nativeVARIANTARGLayout, 3),
		elementInitialized: []bool{true, true, true},
		initialized:        true,
	}
	base := uintptr(unsafe.Pointer(&buffer.layouts[0]))
	var offsets []uintptr
	panicked := false
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		offset := uintptr(pointer) - base
		offsets = append(offsets, offset)
		if offset == NativeAutomationVariantArgSize() && !panicked {
			panicked = true
			panic(errors.New("injected VariantClear panic"))
		}
		return 0
	}

	err := buffer.Clear()
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Clear error = %v, want NativeAutomationCallbackPanicError", err)
	}
	if want := []bool{false, true, false}; !reflect.DeepEqual(buffer.elementInitialized, want) {
		t.Fatalf("initialized elements after panic = %v, want %v", buffer.elementInitialized, want)
	}
	if !buffer.initialized {
		t.Fatal("buffer marked cleared despite one panicking element")
	}
	if err := buffer.Clear(); err != nil {
		t.Fatalf("retry Clear: %v", err)
	}
	if buffer.initialized {
		t.Fatal("buffer remains initialized after successful retry")
	}
	wantOffsets := []uintptr{2 * NativeAutomationVariantArgSize(), NativeAutomationVariantArgSize(), 0, NativeAutomationVariantArgSize()}
	if !reflect.DeepEqual(offsets, wantOffsets) {
		t.Fatalf("VariantClear offsets = %v, want %v", offsets, wantOffsets)
	}
	if err := buffer.Clear(); err != nil {
		t.Fatalf("Clear after completed retry: %v", err)
	}
	if !reflect.DeepEqual(offsets, wantOffsets) {
		t.Fatalf("Clear after completion repeated VariantClear: offsets=%v, want unchanged %v", offsets, wantOffsets)
	}
}

func TestNativeAutomationVariantArgClearRetainsPanicForRetry(t *testing.T) {
	original := variantClearCall
	defer func() { variantClearCall = original }()
	variant := &NativeAutomationVariantArg{initialized: true}
	calls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		if pointer != unsafe.Pointer(&variant.layout) {
			t.Fatalf("VariantClear pointer = %#x, want %#x", pointer, unsafe.Pointer(&variant.layout))
		}
		calls++
		if calls == 1 {
			panic("injected single VariantClear panic")
		}
		return 0
	}
	if err := variant.Clear(); err == nil {
		t.Fatal("first Clear succeeded despite injected panic")
	}
	if !variant.initialized {
		t.Fatal("variant lost cleanup obligation after panic")
	}
	if err := variant.Clear(); err != nil {
		t.Fatalf("retry Clear: %v", err)
	}
	if variant.initialized || calls != 2 {
		t.Fatalf("initialized = %v, calls = %d; want false and 2", variant.initialized, calls)
	}
}


func TestNativeAutomationVariantArgClearAllowsReentrantCleanupWithoutDeadlock(t *testing.T) {
	original := variantClearCall
	defer func() { variantClearCall = original }()
	variant := &NativeAutomationVariantArg{initialized: true}
	var reentrantErr error
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		reentrantErr = variant.Clear()
		return 0
	}
	if err := variant.Clear(); err != nil {
		t.Fatalf("outer Clear: %v", err)
	}
	if !errors.Is(reentrantErr, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("reentrant Clear error = %v, want cleanup-in-progress", reentrantErr)
	}
	if variant.initialized {
		t.Fatal("outer Clear did not complete after reentrant call returned")
	}
}

func TestNativeAutomationVariantArgBufferAllowsReentrantCleanupWithoutDeadlock(t *testing.T) {
	original := variantClearCall
	defer func() { variantClearCall = original }()
	buffer := &NativeAutomationVariantArgBuffer{
		layouts:            make([]nativeVARIANTARGLayout, 1),
		elementInitialized: []bool{true},
		initialized:        true,
	}
	var reentrantErr error
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		reentrantErr = buffer.Clear()
		return 0
	}
	if err := buffer.Clear(); err != nil {
		t.Fatalf("outer Clear: %v", err)
	}
	if !errors.Is(reentrantErr, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("reentrant Clear error = %v, want cleanup-in-progress", reentrantErr)
	}
	if buffer.initialized {
		t.Fatal("outer Clear did not complete after reentrant call returned")
	}
}

func TestNativeAutomationVariantArgMarshalsMissingAsDISP_E_PARAMNOTFOUND(t *testing.T) {
	missing, err := VariantToAutomationValue(Missing())
	if err != nil {
		t.Fatal(err)
	}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationVariantArg(missing, &scope)
	if err != nil {
		t.Fatal(err)
	}
	if native.VARTYPE() != uint16(AutomationVTError) {
		t.Fatalf("native VARTYPE=%#x want VT_ERROR", native.VARTYPE())
	}
	got := int32(binary.LittleEndian.Uint32(native.layout.unionBytes()[:4]))
	if got != AutomationDISP_E_PARAMNOTFOUND {
		t.Fatalf("VT_ERROR payload=%d (%#x), want DISP_E_PARAMNOTFOUND %d", got, uint32(got), AutomationDISP_E_PARAMNOTFOUND)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAutomationVariantArgVARTYPEDoesNotReadDuringClear(t *testing.T) {
	original := variantClearCall
	defer func() { variantClearCall = original }()
	variant := &NativeAutomationVariantArg{
		initialized: true,
	}
	variant.layout.vt = uint16(AutomationVTI4)
	entered := make(chan struct{})
	release := make(chan struct{})
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		if pointer != unsafe.Pointer(&variant.layout) {
			t.Fatalf("VariantClear pointer=%p, want %p", pointer, &variant.layout)
		}
		// Simulate VariantClear mutating the native VARTYPE while the callback
		// is active. VARTYPE must not observe this in-progress layout.
		variant.layout.vt = uint16(AutomationVTEmpty)
		close(entered)
		<-release
		return 0
	}
	clearDone := make(chan error, 1)
	go func() { clearDone <- variant.Clear() }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("VariantClear callback did not start")
	}
	if got := variant.VARTYPE(); got != 0 {
		t.Fatalf("VARTYPE during Clear=%#x, want unavailable (0)", got)
	}
	close(release)
	select {
	case err := <-clearDone:
		if err != nil {
			t.Fatalf("Clear: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Clear did not finish after releasing callback")
	}
	if got := variant.VARTYPE(); got != uint16(AutomationVTEmpty) {
		t.Fatalf("VARTYPE after Clear=%#x, want VT_EMPTY", got)
	}
}
