//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"math"
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestNativeEXCEPINFOABISizeAndOffsets(t *testing.T) {
	if got := unsafe.Sizeof(nativeEXCEPINFOLayout{}); got != 64 {
		t.Fatalf("EXCEPINFO size = %d, want 64", got)
	}
	if got := unsafe.Offsetof(nativeEXCEPINFOLayout{}.bstrSource); got != 8 {
		t.Fatalf("bstrSource offset = %d, want 8", got)
	}
	if got := unsafe.Offsetof(nativeEXCEPINFOLayout{}.dwHelpContext); got != 32 {
		t.Fatalf("dwHelpContext offset = %d, want 32", got)
	}
	if got := unsafe.Offsetof(nativeEXCEPINFOLayout{}.scode); got != 56 {
		t.Fatalf("scode offset = %d, want 56", got)
	}
}

func TestAutomationValueFromNativeVariantScalars(t *testing.T) {
	cases := []struct {
		name    string
		vt      AutomationVARTYPE
		payload func([]byte)
		check   func(AutomationValue) bool
	}{
		{"i4", AutomationVTI4, func(b []byte) { binary.LittleEndian.PutUint32(b, uint32(0xffffffdb)) }, func(v AutomationValue) bool { return v.Value.(int32) == -37 }},
		{"bool", AutomationVTBool, func(b []byte) { binary.LittleEndian.PutUint16(b, 0xffff) }, func(v AutomationValue) bool { return v.Value.(bool) }},
		{"r8", AutomationVTR8, func(b []byte) { binary.LittleEndian.PutUint64(b, math.Float64bits(2.5)) }, func(v AutomationValue) bool { return v.Value.(float64) == 2.5 }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var layout nativeVARIANTARGLayout
			layout.vt = uint16(test.vt)
			test.payload(layout.unionBytes())
			got, err := automationValueFromNativeVariant(&layout)
			if err != nil {
				t.Fatal(err)
			}
			if !test.check(got) {
				t.Fatalf("decoded value = %#v", got)
			}
		})
	}
}

func TestAutomationValueFromNativeVariantCopiesCountedBSTR(t *testing.T) {
	native, err := AllocNativeAutomationBSTR(NewAutomationBSTR("left\x00中🙂right"))
	if err != nil {
		t.Fatal(err)
	}
	pointer, err := native.TransferToVariant()
	if err != nil {
		t.Fatal(err)
	}
	var layout nativeVARIANTARGLayout
	layout.vt = uint16(AutomationVTBSTR)
	binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(pointer))
	got, err := automationValueFromNativeVariant(&layout)
	if err != nil {
		t.Fatal(err)
	}
	if got.Value.(string) != "left\x00中🙂right" {
		t.Fatalf("BSTR = %q", got.Value)
	}
	if err := (&NativeAutomationVariantArg{layout: layout, initialized: true}).Clear(); err != nil {
		t.Fatal(err)
	}
}

func TestCopyAndClearNativeEXCEPINFO(t *testing.T) {
	allocate := func(value string) uintptr {
		native, err := AllocNativeAutomationBSTR(NewAutomationBSTR(value))
		if err != nil {
			t.Fatal(err)
		}
		pointer, err := native.TransferToVariant()
		if err != nil {
			t.Fatal(err)
		}
		return pointer
	}
	native := nativeEXCEPINFOLayout{
		wCode:           91,
		bstrSource:      unsafe.Pointer(allocate("Excel.Application")),
		bstrDescription: unsafe.Pointer(allocate("failed\x00operation")),
		bstrHelpFile:    unsafe.Pointer(allocate("excel.chm")),
		dwHelpContext:   77,
		scode:           -2146828279,
	}
	copied, err := copyNativeEXCEPINFO(&native)
	if err != nil {
		t.Fatal(err)
	}
	if copied.WCode != 91 || copied.Source != "Excel.Application" || copied.Description != "failed\x00operation" || copied.HelpFile != "excel.chm" || copied.HelpContext != 77 || copied.SCODE != -2146828279 {
		t.Fatalf("EXCEPINFO copy = %#v", copied)
	}
	if err := clearNativeEXCEPINFO(&native); err != nil {
		t.Fatal(err)
	}
	if native.bstrSource != nil || native.bstrDescription != nil || native.bstrHelpFile != nil {
		t.Fatal("EXCEPINFO BSTR pointers were not cleared")
	}
}

func TestOLEDateRoundTripAfterEpoch(t *testing.T) {
	original := time.Date(2026, time.December, 5, 13, 14, 15, 123000000, time.UTC)
	encoded, err := automationTimeToOLEDate(original)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := oleDateToAutomationTime(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if delta := decoded.Sub(original); delta < -time.Microsecond || delta > time.Microsecond {
		t.Fatalf("OLE DATE round trip delta = %s", delta)
	}
}

func TestOLEDateRoundTripBeforeEpoch(t *testing.T) {
	cases := []struct {
		name string
		date time.Time
		want float64
	}{
		{
			name: "day before epoch morning",
			date: time.Date(1899, time.December, 29, 6, 0, 0, 0, time.UTC),
			want: -1.25,
		},
		{
			name: "day before epoch evening",
			date: time.Date(1899, time.December, 29, 18, 0, 0, 0, time.UTC),
			want: -1.75,
		},
		{
			name: "epoch morning",
			date: time.Date(1899, time.December, 30, 6, 0, 0, 0, time.UTC),
			want: 0.25,
		},
		{
			name: "minimum supported date",
			date: time.Date(100, time.January, 1, 0, 0, 0, 0, time.UTC),
			want: -657434,
		},
		{
			name: "maximum supported date",
			date: time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC),
			want: 2958465,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := automationTimeToOLEDate(test.date)
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(encoded-test.want) > 1e-10 {
				t.Fatalf("encoded OLE DATE = %.12f, want %.12f", encoded, test.want)
			}
			decoded, err := oleDateToAutomationTime(encoded)
			if err != nil {
				t.Fatal(err)
			}
			if delta := decoded.Sub(test.date); delta < -time.Microsecond || delta > time.Microsecond {
				t.Fatalf("OLE DATE round trip delta = %s", delta)
			}
		})
	}
}

func TestOLEDateRejectsValuesOutsideAutomationRange(t *testing.T) {
	for _, value := range []float64{-657435, 2958466, math.NaN(), math.Inf(1)} {
		if _, err := oleDateToAutomationTime(value); err == nil {
			t.Errorf("oleDateToAutomationTime(%v) succeeded; want range error", value)
		}
	}
	for _, date := range []time.Time{
		time.Date(99, time.December, 31, 0, 0, 0, 0, time.UTC),
		time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC),
	} {
		if _, err := automationTimeToOLEDate(date); err == nil {
			t.Errorf("automationTimeToOLEDate(%s) succeeded; want range error", date)
		}
	}
}


func TestCompleteNativeEXCEPINFOFailedDeferredFillRemainsCleanupOwned(t *testing.T) {
	originalFill := deferredEXCEPInfoFillCall
	defer func() { deferredEXCEPInfoFillCall = originalFill }()
	allocate := func(value string) uintptr {
		native, err := AllocNativeAutomationBSTR(NewAutomationBSTR(value))
		if err != nil {
			t.Fatal(err)
		}
		pointer, err := native.TransferToVariant()
		if err != nil {
			t.Fatal(err)
		}
		return pointer
	}
	calls := 0
	deferredEXCEPInfoFillCall = func(callback uintptr, pointer unsafe.Pointer) uintptr {
		calls++
		if callback != 0x1234 {
			t.Fatalf("deferred callback=%#x, want 0x1234", callback)
		}
		info := (*nativeEXCEPINFOLayout)(pointer)
		info.bstrSource = unsafe.Pointer(allocate("fixture.source"))
		info.bstrDescription = unsafe.Pointer(allocate("deferred failure"))
		info.bstrHelpFile = unsafe.Pointer(allocate("fixture.chm"))
		info.wCode = 17
		info.scode = -2147352567
		return uintptr(uint32(0x80004005))
	}
	var info nativeEXCEPINFOLayout
	info.pfnDeferredFillIn = 0x1234
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error { return clearNativeEXCEPINFO(&info) }); err != nil {
		t.Fatal(err)
	}
	if err := completeNativeEXCEPINFO(&info); err == nil {
		t.Fatal("deferred fill unexpectedly succeeded")
	}
	if info.pfnDeferredFillIn != 0 {
		t.Fatalf("deferred callback pointer=%#x, want cleared one-shot pointer", info.pfnDeferredFillIn)
	}
	if calls != 1 {
		t.Fatalf("deferred callback calls=%d, want 1", calls)
	}
	if err := completeNativeEXCEPINFO(&info); err != nil {
		t.Fatalf("second completion should be a no-op: %v", err)
	}
	if calls != 1 {
		t.Fatalf("deferred callback invoked again: calls=%d", calls)
	}
	copied, err := copyNativeEXCEPINFO(&info)
	if err != nil {
		t.Fatal(err)
	}
	if copied.Source != "fixture.source" || copied.Description != "deferred failure" || copied.HelpFile != "fixture.chm" || copied.WCode != 17 || copied.SCODE != -2147352567 {
		t.Fatalf("copied deferred EXCEPINFO = %#v", copied)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope cleanup of partially filled EXCEPINFO: %v", err)
	}
	if info.bstrSource != nil || info.bstrDescription != nil || info.bstrHelpFile != nil {
		t.Fatal("scope did not release BSTRs populated by failed deferred fill")
	}
}


func TestCompleteNativeEXCEPINFOOnlyRunsDeferredFillForDISPException(t *testing.T) {
	originalFill := deferredEXCEPInfoFillCall
	defer func() { deferredEXCEPInfoFillCall = originalFill }()
	calls := 0
	deferredEXCEPInfoFillCall = func(callback uintptr, pointer unsafe.Pointer) uintptr {
		calls++
		return 0
	}
	for _, hr := range []uint32{0, 0x80004005, 0x80020005, 0x80020009} {
		info := nativeEXCEPINFOLayout{pfnDeferredFillIn: 0x1234}
		err := completeNativeEXCEPINFOForHRESULT(hr, &info)
		if hr == automationDISPExceptionHRESULT {
			if err != nil {
				t.Fatalf("DISP_E_EXCEPTION deferred fill: %v", err)
			}
			if info.pfnDeferredFillIn != 0 {
				t.Fatalf("DISP_E_EXCEPTION callback pointer=%#x, want cleared", info.pfnDeferredFillIn)
			}
		} else {
			if err != nil {
				t.Fatalf("HRESULT %#x should not invoke deferred fill: %v", hr, err)
			}
			if info.pfnDeferredFillIn != 0x1234 {
				t.Fatalf("HRESULT %#x changed callback pointer to %#x", hr, info.pfnDeferredFillIn)
			}
		}
	}
	if calls != 1 {
		t.Fatalf("deferred callback calls=%d, want exactly 1 for DISP_E_EXCEPTION", calls)
	}
}


func TestNativeInvokeScalarResultVariantClearFailureCanRetry(t *testing.T) {
	originalClear := variantClearCall
	defer func() { variantClearCall = originalClear }()
	native, err := AllocNativeAutomationBSTR(NewAutomationBSTR("invoke-result"))
	if err != nil { t.Fatal(err) }
	pointer, err := native.TransferToVariant()
	if err != nil { t.Fatal(err) }
	result := &NativeAutomationVariantArg{initialized: true}
	result.layout.vt = uint16(AutomationVTBSTR)
	binary.LittleEndian.PutUint64(result.layout.unionBytes(), uint64(pointer))
	calls := 0
	variantClearCall = func(address unsafe.Pointer) uintptr {
		calls++
		if calls == 1 {
			if uintptr(address) != result.Pointer() { t.Fatalf("VariantClear address=%#x, want %#x", address, result.Pointer()) }
			return uintptr(uint32(0x80004005))
		}
		return originalClear(address)
	}
	var scope AutomationResourceScope
	if _, err := scope.Own(result.Clear); err != nil { t.Fatal(err) }
	if err := scope.Close(); err == nil { t.Fatal("first Close succeeded despite injected VariantClear failure") }
	if !result.initialized { t.Fatal("failed VariantClear discarded cleanup obligation") }
	if err := scope.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if result.initialized { t.Fatal("successful retry left result initialized") }
	if calls != 2 { t.Fatalf("VariantClear calls=%d, want 2", calls) }
	if err := scope.Close(); err != nil || calls != 2 { t.Fatalf("Close after retry: err=%v calls=%d", err, calls) }
}

func TestNativeInvokeResultBSTRCopyFailureStillClearsResultVariant(t *testing.T) {
	originalLength := nativeBSTRLenCall
	defer func() { nativeBSTRLenCall = originalLength }()
	native, err := AllocNativeAutomationBSTR(NewAutomationBSTR("owned-result"))
	if err != nil { t.Fatal(err) }
	pointer, err := native.TransferToVariant()
	if err != nil { t.Fatal(err) }
	result := &NativeAutomationVariantArg{initialized: true}
	result.layout.vt = uint16(AutomationVTBSTR)
	binary.LittleEndian.PutUint64(result.layout.unionBytes(), uint64(pointer))
	var scope AutomationResourceScope
	if _, err := scope.Own(result.Clear); err != nil { t.Fatal(err) }
	nativeBSTRLenCall = func(uintptr) uintptr { return ^uintptr(0) }
	if _, err := automationValueFromNativeVariantWithScope(&result.layout, &scope); err == nil {
		t.Fatal("BSTR copy unexpectedly succeeded with overflowing length")
	}
	if err := scope.Close(); err != nil { t.Fatalf("clear result after BSTR copy failure: %v", err) }
	if result.initialized { t.Fatal("result VARIANT remained initialized after decode failure") }
}


func TestCloseAutomationValueReferencesReleasesNestedDispatchAndUnknown(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()

	vtable := [3]uintptr{1, 2, 3}
	dispatchObject := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	unknownObject := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	dispatchPointer := uintptr(unsafe.Pointer(&dispatchObject[0]))
	unknownPointer := uintptr(unsafe.Pointer(&unknownObject[0]))
	dispatch := &NativeAutomationDispatchReference{pointer: dispatchPointer}
	unknown := &NativeAutomationUnknownReference{pointer: unknownPointer}
	defer func() { runtime.KeepAlive(vtable); runtime.KeepAlive(dispatchObject); runtime.KeepAlive(unknownObject) }()

	var released []uintptr
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 3 { t.Fatalf("Release function=%#x, want synthetic slot 3", function) }
		released = append(released, pointer)
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTDispatch, Value: dispatch},
			{VARTYPE: AutomationVTArray | AutomationVTVariant, Value: []AutomationValue{
				{VARTYPE: AutomationVTUnknown, Value: unknown},
			}, Bounds: []ArrayBound{{Lower: -1, Upper: -1}}},
		},
	}
	if err := closeAutomationValueReferences(value); err != nil {
		t.Fatalf("close decoded object graph: %v", err)
	}
	if dispatch.Pointer() != 0 || unknown.Pointer() != 0 {
		t.Fatalf("references remain open: dispatch=%#x unknown=%#x", dispatch.Pointer(), unknown.Pointer())
	}
	if len(released) != 2 || released[0] != unknownPointer || released[1] != dispatchPointer {
		t.Fatalf("Release order/pointers=%#v, want nested reverse order [%#x %#x]", released, unknownPointer, dispatchPointer)
	}
	if err := closeAutomationValueReferences(value); err != nil {
		t.Fatalf("idempotent graph cleanup: %v", err)
	}
	if len(released) != 2 {
		t.Fatalf("references released more than once: %#v", released)
	}
}



func TestCleanupDecodedAutomationValueRetainsFailedReleaseInScope(t *testing.T) {
	vtable := [3]uintptr{1, 2, 0}
	object := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	pointer := uintptr(unsafe.Pointer(&object[0]))
	reference := &NativeAutomationDispatchReference{pointer: pointer}
	defer func() { runtime.KeepAlive(vtable); runtime.KeepAlive(object) }()
	value := AutomationValue{VARTYPE: AutomationVTDispatch, Value: reference}
	var scope AutomationResourceScope

	if err := cleanupDecodedAutomationValue(value, &scope); err == nil {
		t.Fatal("cleanup succeeded with missing IUnknown::Release entry")
	}
	if reference.Pointer() != pointer {
		t.Fatalf("failed Release discarded pointer: got %#x want %#x", reference.Pointer(), pointer)
	}

	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	releases := 0
	nativeCOMReleaseCall = func(function, got uintptr) {
		if function != 3 || got != pointer {
			t.Fatalf("Release(function=%#x, pointer=%#x), want (3, %#x)", function, got, pointer)
		}
		releases++
	}
	vtable[2] = 3
	if err := scope.Close(); err != nil {
		t.Fatalf("scope retry failed: %v", err)
	}
	if reference.Pointer() != 0 || releases != 1 {
		t.Fatalf("after retry pointer=%#x releases=%d, want NULL and 1 release", reference.Pointer(), releases)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope close: %v", err)
	}
	if releases != 1 {
		t.Fatalf("Release repeated after success: %d", releases)
	}
}


func TestOwnNativeInvokeResultClosedScopeDoesNotRetryFailedClearInline(t *testing.T) {
	originalClear := variantClearCall
	defer func() { variantClearCall = originalClear }()
	native, err := AllocNativeAutomationBSTR(NewAutomationBSTR("late-invoke-result"))
	if err != nil { t.Fatal(err) }
	pointer, err := native.TransferToVariant()
	if err != nil { t.Fatal(err) }
	result := &NativeAutomationVariantArg{initialized: true}
	result.layout.vt = uint16(AutomationVTBSTR)
	binary.LittleEndian.PutUint64(result.layout.unionBytes(), uint64(pointer))

	var scope AutomationResourceScope
	if err := scope.Close(); err != nil { t.Fatalf("close empty scope: %v", err) }
	calls := 0
	variantClearCall = func(address unsafe.Pointer) uintptr {
		calls++
		if uintptr(address) != result.Pointer() {
			t.Fatalf("VariantClear address=%#x, want %#x", address, result.Pointer())
		}
		if calls == 1 {
			return uintptr(uint32(0x80004005))
		}
		return originalClear(address)
	}
	if err := ownNativeInvokeResult(&scope, result); err == nil {
		t.Fatal("late registration unexpectedly succeeded")
	}
	if calls != 1 {
		t.Fatalf("late registration made %d VariantClear calls, want exactly 1", calls)
	}
	if !result.initialized {
		t.Fatal("failed late cleanup discarded result ownership")
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope retry: %v", err)
	}
	if calls != 2 || result.initialized {
		t.Fatalf("after retry calls=%d initialized=%v, want 2 and false", calls, result.initialized)
	}
	if err := scope.Close(); err != nil { t.Fatalf("idempotent close: %v", err) }
	if calls != 2 { t.Fatalf("VariantClear repeated after success: %d", calls) }
}


func TestCleanupDecodedNestedGraphRetriesOnlyFailedCOMRelease(t *testing.T) {
	// The nested IUnknown Release entry is initially unavailable. The outer
	// IDispatch can be released immediately and must not be released twice
	// when the retained object graph is retried by the scope.
	dispatchVTable := [3]uintptr{1, 2, 0x333}
	unknownVTable := [3]uintptr{1, 2, 0}
	dispatchObject := [1]uintptr{uintptr(unsafe.Pointer(&dispatchVTable[0]))}
	unknownObject := [1]uintptr{uintptr(unsafe.Pointer(&unknownVTable[0]))}
	dispatchPointer := uintptr(unsafe.Pointer(&dispatchObject[0]))
	unknownPointer := uintptr(unsafe.Pointer(&unknownObject[0]))
	dispatch := &NativeAutomationDispatchReference{pointer: dispatchPointer}
	unknown := &NativeAutomationUnknownReference{pointer: unknownPointer}
	defer func() { runtime.KeepAlive(dispatchVTable); runtime.KeepAlive(unknownVTable); runtime.KeepAlive(dispatchObject); runtime.KeepAlive(unknownObject) }()

	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	var released []uintptr
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 0x333 && function != 0x444 {
			t.Fatalf("Release function=%#x, want one of the synthetic slots", function)
		}
		released = append(released, pointer)
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds: []ArrayBound{{Lower: -2, Upper: -1}},
			Value: []AutomationValue{
				{VARTYPE: AutomationVTDispatch, Value: dispatch},
				{VARTYPE: AutomationVTUnknown, Value: unknown},
			},
		}},
	}
	var scope AutomationResourceScope
	if err := cleanupDecodedAutomationValue(value, &scope); err == nil {
		t.Fatal("nested cleanup succeeded despite unavailable IUnknown::Release")
	}
	if dispatch.Pointer() != 0 || unknown.Pointer() != unknownPointer {
		t.Fatalf("after first pass dispatch=%#x unknown=%#x", dispatch.Pointer(), unknown.Pointer())
	}
	if len(released) != 1 || released[0] != dispatchPointer {
		t.Fatalf("first pass releases=%#v, want only dispatch %#x", released, dispatchPointer)
	}

	unknownVTable[2] = 0x444
	if err := scope.Close(); err != nil {
		t.Fatalf("scope retry: %v", err)
	}
	if dispatch.Pointer() != 0 || unknown.Pointer() != 0 {
		t.Fatalf("after retry dispatch=%#x unknown=%#x, want both closed", dispatch.Pointer(), unknown.Pointer())
	}
	if len(released) != 2 || released[1] != unknownPointer {
		t.Fatalf("release sequence=%#v, want dispatch once then unknown once", released)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope close: %v", err)
	}
	if len(released) != 2 {
		t.Fatalf("successful references released again: %#v", released)
	}
}



func TestInvokeNativeAutomationDispatchMapsEXCEPINFOAndRawArgumentIndex(t *testing.T) {
	originalInvoke := nativeAutomationInvokeSyscallN
	defer func() { nativeAutomationInvokeSyscallN = originalInvoke }()
	allocate := func(value string) uintptr {
		native, err := AllocNativeAutomationBSTR(NewAutomationBSTR(value))
		if err != nil { t.Fatal(err) }
		pointer, err := native.TransferToVariant()
		if err != nil { t.Fatal(err) }
		return pointer
	}
	nativeAutomationInvokeSyscallN = func(_ uintptr, args ...uintptr) (uintptr, uintptr, syscall.Errno) {
		if len(args) != 9 { t.Fatalf("Invoke argument count=%d want=9", len(args)) }
		exception := (*nativeEXCEPINFOLayout)(unsafe.Pointer(args[7]))
		exception.wCode = 0
		exception.scode = -2147352571 // DISP_E_TYPEMISMATCH
		exception.bstrSource = unsafe.Pointer(allocate("Example.Dispatch"))
		exception.bstrDescription = unsafe.Pointer(allocate("Argument conversion failed"))
		exception.bstrHelpFile = unsafe.Pointer(allocate("example.chm"))
		exception.dwHelpContext = 73
		*(*uint32)(unsafe.Pointer(args[8])) = 4
		return uintptr(uint32(0x80020005)), 0, 0
	}
	var vtable [7]uintptr
	vtable[6] = 0x1234
	dispatchObject := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	dispatch := uintptr(unsafe.Pointer(&dispatchObject[0]))
	var scope AutomationResourceScope
	detailed, invokeErr := InvokeNativeAutomationDispatchDetailed(dispatch, AutomationInvokeCall{
		DISPID: 19, Flags: AutomationDispatchMethod, HasLCID: true, LCID: automationLocaleUserDefault,
	}, &scope)
	if invokeErr == nil { t.Fatal("Invoke unexpectedly succeeded") }
	if !detailed.Invoke.Attempted || detailed.Invoke.Succeeded || uint32(detailed.Invoke.HRESULT) != 0x80020005 {
		t.Fatalf("detailed Invoke status = %+v", detailed.Invoke)
	}
	if detailed.ByRef.Outcome != NativeAutomationByRefSyncComplete || !detailed.ByRef.Complete {
		t.Fatalf("detailed ByRef status = %+v", detailed.ByRef)
	}
	if detailed.Resources.CloseRequested || detailed.Resources.OwnedResources == 0 || detailed.Resources.CleanupComplete {
		t.Fatalf("detailed resource ownership snapshot = %+v", detailed.Resources)
	}
	var automationError *AutomationExceptionError
	if !errors.As(invokeErr, &automationError) { t.Fatalf("error chain does not expose AutomationExceptionError: %v", invokeErr) }
	if automationError.Info.InvokeHRESULT != int32(-2147352571) { t.Fatalf("Invoke HRESULT=%#x", uint32(automationError.Info.InvokeHRESULT)) }
	if automationError.Info.SCODE != -2147352571 { t.Fatalf("EXCEPINFO scode=%#x", uint32(automationError.Info.SCODE)) }
	if automationError.Info.ArgumentIndex != 4 || !automationError.Info.HasArgumentIndex {
		t.Fatalf("puArgErr metadata=%#v", automationError.Info)
	}
	if automationError.Info.Description != "Argument conversion failed" ||
		automationError.Info.Source != "Example.Dispatch" ||
		automationError.Info.HelpFile != "example.chm" ||
		automationError.Info.HelpContext != 73 {
		t.Fatalf("EXCEPINFO metadata=%#v", automationError.Info)
	}
	mapped := MapError(invokeErr)
	if mapped == nil || mapped.Number != 13 { t.Fatalf("mapped VBA error=%#v, want type mismatch (13)", mapped) }
	if err := scope.Close(); err != nil { t.Fatalf("close Invoke scope: %v", err) }
}

func TestInvokeNativeAutomationDispatchHoldsScopeLeaseUntilSyscallReturns(t *testing.T) {
	originalInvoke := nativeAutomationInvokeSyscallN
	defer func() { nativeAutomationInvokeSyscallN = originalInvoke }()

	invokeEntered := make(chan struct{})
	releaseInvoke := make(chan struct{})
	reference := &nativeDispatchByRefTestReference{value: Long(1)}
	nativeAutomationInvokeSyscallN = func(_ uintptr, args ...uintptr) (uintptr, uintptr, syscall.Errno) {
		if len(args) != 9 {
			t.Errorf("native Invoke argument count=%d, want 9", len(args))
		}
		close(invokeEntered)
		<-releaseInvoke
		if len(args) == 9 {
			dispatchParameters := (*nativeDISPPARAMSLayout)(unsafe.Pointer(args[5]))
			if dispatchParameters.cArgs != 1 {
				t.Errorf("native Invoke argument count=%d, want one ByRef argument", dispatchParameters.cArgs)
			} else {
				argument := (*nativeVARIANTARGLayout)(unsafe.Pointer(dispatchParameters.rgvarg))
				if argument.vt != uint16(AutomationVTVariant|AutomationVTByRef) {
					t.Errorf("native ByRef argument VARTYPE=%#x", argument.vt)
				} else {
					cell := (*nativeVARIANTARGLayout)(unsafe.Pointer(uintptr(binary.LittleEndian.Uint64(argument.unionBytes()))))
					if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}, cell); err != nil {
						t.Errorf("write native ByRef result: %v", err)
					}
				}
			}
		}
		return 0, 0, 0
	}

	var vtable [7]uintptr
	vtable[6] = 0x1234
	dispatchObject := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	dispatch := uintptr(unsafe.Pointer(&dispatchObject[0]))
	var scope AutomationResourceScope

	invokeDone := make(chan error, 1)
	go func() {
		_, err := InvokeNativeAutomationDispatch(dispatch, AutomationInvokeCall{
			DISPID:  1,
			Flags:   AutomationDispatchMethod,
			HasLCID: true,
			LCID:    automationLocaleUserDefault,
			Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{{
				Name: "value", Value: Long(1), ByReference: true,
				Reference: reference, AutomationType: AutomationVTVariant,
			}}},
		}, &scope)
		invokeDone <- err
	}()
	<-invokeEntered

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)

	select {
	case err := <-closeDone:
		t.Fatalf("scope.Close returned before native Invoke completed: %v", err)
	default:
	}

	close(releaseInvoke)
	if err := <-invokeDone; err != nil {
		t.Fatalf("InvokeNativeAutomationDispatch: %v", err)
	}
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("scope.Close after Invoke: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("scope.Close did not resume after native Invoke released its lease")
	}
	if len(scope.resources) != 0 {
		t.Fatalf("scope retained %d resources after close", len(scope.resources))
	}
	if got, err := reference.value.Int64(); err != nil || got != 42 {
		t.Fatalf("ByRef caller writeback = %d, err=%v; want 42", got, err)
	}
}


func TestInvokeNativeAutomationDispatchReleasesScopeLeaseOnFailure(t *testing.T) {
	tests := []struct {
		name string
		invoke func() (uintptr, uintptr, syscall.Errno)
		vtableEntry uintptr
		wantInvoke bool
	}{
		{
			name: "missing Invoke vtable entry",
			vtableEntry: 0,
			wantInvoke: false,
		},
		{
			name: "failed HRESULT",
			vtableEntry: 0x1234,
			invoke: func() (uintptr, uintptr, syscall.Errno) {
				return uintptr(uint32(0x80004005)), 0, 0
			},
			wantInvoke: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			originalInvoke := nativeAutomationInvokeSyscallN
			defer func() { nativeAutomationInvokeSyscallN = originalInvoke }()
			calls := 0
			nativeAutomationInvokeSyscallN = func(_ uintptr, _ ...uintptr) (uintptr, uintptr, syscall.Errno) {
				calls++
				if test.invoke == nil {
					t.Fatal("unexpected native Invoke call")
					return 0, 0, 0
				}
				return test.invoke()
			}

			var vtable [7]uintptr
			vtable[6] = test.vtableEntry
			dispatchObject := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
			dispatch := uintptr(unsafe.Pointer(&dispatchObject[0]))
			var scope AutomationResourceScope
			_, invokeErr := InvokeNativeAutomationDispatch(dispatch, AutomationInvokeCall{
				DISPID: 1,
				Flags: AutomationDispatchMethod,
				HasLCID: true,
				LCID: automationLocaleUserDefault,
			}, &scope)
			if invokeErr == nil {
				t.Fatal("Invoke unexpectedly succeeded")
			}
			if test.wantInvoke && calls != 1 {
				t.Fatalf("native Invoke calls=%d, want 1", calls)
			}
			if !test.wantInvoke && calls != 0 {
				t.Fatalf("native Invoke calls=%d, want 0", calls)
			}
			closeDone := make(chan error, 1)
			go func() { closeDone <- scope.Close() }()
			select {
			case err := <-closeDone:
				if err != nil {
					t.Fatalf("scope.Close after failed Invoke: %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("scope.Close blocked; failed Invoke leaked its scope lease")
			}
			if len(scope.resources) != 0 {
				t.Fatalf("scope retained %d resources after failed Invoke", len(scope.resources))
			}
		})
	}
}


func TestAutomationValueFromNativeVariantDecodesNestedSafeArrays(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
	}()

	safeArrayGetDimCall = func(pointer uintptr) (uintptr, uintptr) {
		if pointer != 0x1000 && pointer != 0x2000 { t.Fatalf("unexpected SAFEARRAY pointer %#x", pointer) }
		return 1, 0
	}
	safeArrayGetLBoundCall = func(pointer, dimension uintptr, output unsafe.Pointer) uintptr {
		if dimension != 1 { t.Fatalf("LBound dimension=%d", dimension) }
		if pointer == 0x1000 { *(*int32)(output) = 4
		} else { *(*int32)(output) = -3 }
		return 0
	}
	safeArrayGetUBoundCall = func(pointer, dimension uintptr, output unsafe.Pointer) uintptr {
		if dimension != 1 { t.Fatalf("UBound dimension=%d", dimension) }
		if pointer == 0x1000 { *(*int32)(output) = 4
		} else { *(*int32)(output) = -3 }
		return 0
	}
	getCalls := 0
	safeArrayGetElementCall = func(pointer uintptr, indices, output unsafe.Pointer) uintptr {
		getCalls++
		if indices == nil { t.Fatal("SafeArrayGetElement received NULL indices") }
		layout := (*nativeVARIANTARGLayout)(output)
		switch pointer {
		case 0x1000:
			if *(*int32)(indices) != 4 { t.Fatalf("outer index=%d, want 4", *(*int32)(indices)) }
			layout.vt = uint16(AutomationVTArray | AutomationVTVariant)
			binary.LittleEndian.PutUint64(layout.unionBytes(), 0x2000)
		case 0x2000:
			if *(*int32)(indices) != -3 { t.Fatalf("nested index=%d, want -3", *(*int32)(indices)) }
			layout.vt = uint16(AutomationVTI4)
			binary.LittleEndian.PutUint32(layout.unionBytes(), 1234)
		default:
			t.Fatalf("SafeArrayGetElement pointer=%#x", pointer)
		}
		return 0
	}
	clearCalls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}

	var native nativeVARIANTARGLayout
	native.vt = uint16(AutomationVTArray | AutomationVTVariant)
	binary.LittleEndian.PutUint64(native.unionBytes(), 0x1000)
	var scope AutomationResourceScope
	decoded, err := automationValueFromNativeVariantWithScope(&native, &scope)
	if err != nil { t.Fatalf("decode nested SAFEARRAY: %v", err) }
	if getCalls != 2 { t.Fatalf("SafeArrayGetElement calls=%d, want 2", getCalls) }
	outer, ok := decoded.Value.([]AutomationValue)
	if !ok || len(outer) != 1 { t.Fatalf("outer payload=%T (%v)", decoded.Value, decoded.Value) }
	if !reflect.DeepEqual(decoded.Bounds, []ArrayBound{{Lower: 4, Upper: 4}}) { t.Fatalf("outer bounds=%v", decoded.Bounds) }
	nested := outer[0]
	if nested.VARTYPE != AutomationVTArray|AutomationVTVariant { t.Fatalf("nested VARTYPE=%#x", nested.VARTYPE) }
	if !reflect.DeepEqual(nested.Bounds, []ArrayBound{{Lower: -3, Upper: -3}}) { t.Fatalf("nested bounds=%v", nested.Bounds) }
	inner, ok := nested.Value.([]AutomationValue)
	if !ok || len(inner) != 1 || inner[0].VARTYPE != AutomationVTI4 || inner[0].Value != int32(1234) {
		t.Fatalf("nested payload=%#v", nested.Value)
	}
	if err := scope.Close(); err != nil { t.Fatalf("scope.Close: %v", err) }
	if clearCalls != 2 { t.Fatalf("temporary VARIANT clears=%d, want 2", clearCalls) }
	if err := scope.Close(); err != nil { t.Fatalf("scope.Close idempotence: %v", err) }
	if clearCalls != 2 { t.Fatalf("VariantClear repeated after close: %d", clearCalls) }
}


func TestAutomationValueFromNativeSafeArrayReleasesEarlierDispatchWhenLaterElementDecodeFails(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	var vtable [3]uintptr
	vtable[1], vtable[2] = 0xA1, 0xA2
	object := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	dispatchPointer := uintptr(unsafe.Pointer(&object[0]))
	addRefs, releases, clearCalls := 0, 0, 0
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 0xA1 || pointer != dispatchPointer { t.Fatalf("AddRef function=%#x pointer=%#x", function, pointer) }
		addRefs++
		return 2
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 0xA2 || pointer != dispatchPointer { t.Fatalf("Release function=%#x pointer=%#x", function, pointer) }
		releases++
		if releases == 1 { panic("injected first Release failure") }
	}
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_, _ uintptr, output unsafe.Pointer) uintptr { *(*int32)(output) = 0; return 0 }
	safeArrayGetUBoundCall = func(_, _ uintptr, output unsafe.Pointer) uintptr { *(*int32)(output) = 1; return 0 }
	safeArrayGetElementCall = func(pointer uintptr, indices, output unsafe.Pointer) uintptr {
		if pointer != 0x5000 { t.Fatalf("SAFEARRAY pointer=%#x", pointer) }
		index := *(*int32)(indices)
		layout := (*nativeVARIANTARGLayout)(output)
		switch index {
		case 0:
			layout.vt = uint16(AutomationVTDispatch)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(dispatchPointer))
		case 1:
			layout.vt = uint16(AutomationVTArray | AutomationVTI4) // deliberately unsupported
		default:
			t.Fatalf("unexpected element index %d", index)
		}
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}

	var scope AutomationResourceScope
	_, err := automationValueFromNativeSafeArray(0x5000, &scope)
	if err == nil { t.Fatal("decode succeeded despite unsupported second element") }
	if addRefs != 1 { t.Fatalf("AddRef calls=%d, want 1", addRefs) }
	if releases != 1 { t.Fatalf("initial rollback Release calls=%d, want 1", releases) }
	if clearCalls != 0 { t.Fatalf("temporary VARIANTs cleared before scope close: %d", clearCalls) }

	if err := scope.Close(); err != nil { t.Fatalf("scope.Close retry: %v", err) }
	if releases != 2 { t.Fatalf("Release retry calls=%d, want 2", releases) }
	if clearCalls != 2 { t.Fatalf("temporary VARIANT clear calls=%d, want 2", clearCalls) }
	if err := scope.Close(); err != nil { t.Fatalf("idempotent scope.Close: %v", err) }
	if releases != 2 || clearCalls != 2 { t.Fatalf("cleanup repeated: Release=%d VariantClear=%d", releases, clearCalls) }
}


func TestAutomationValueFromNativeSafeArrayRollsBackNestedMixedCOMReferences(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	var dispatchVTable, unknownVTable [3]uintptr
	dispatchVTable[1], dispatchVTable[2] = 0xB1, 0xB2
	unknownVTable[1], unknownVTable[2] = 0xC1, 0xC2
	dispatchObject := [1]uintptr{uintptr(unsafe.Pointer(&dispatchVTable[0]))}
	unknownObject := [1]uintptr{uintptr(unsafe.Pointer(&unknownVTable[0]))}
	dispatchPointer := uintptr(unsafe.Pointer(&dispatchObject[0]))
	unknownPointer := uintptr(unsafe.Pointer(&unknownObject[0]))

	addRefs := map[uintptr]int{}
	releases := map[uintptr]int{}
	clearCalls := 0
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if pointer == dispatchPointer && function != 0xB1 { t.Fatalf("dispatch AddRef slot=%#x", function) }
		if pointer == unknownPointer && function != 0xC1 { t.Fatalf("unknown AddRef slot=%#x", function) }
		if pointer != dispatchPointer && pointer != unknownPointer { t.Fatalf("unexpected AddRef pointer=%#x", pointer) }
		addRefs[pointer]++
		return uintptr(addRefs[pointer] + 1)
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		wantSlot := uintptr(0xB2)
		if pointer == unknownPointer { wantSlot = 0xC2 }
		if function != wantSlot { t.Fatalf("Release slot=%#x for pointer=%#x, want %#x", function, pointer, wantSlot) }
		releases[pointer]++
		// Each distinct COM object independently fails its first compensating
		// Release. Both obligations must survive and be retried by scope.Close.
		if releases[pointer] == 1 { panic("injected per-object Release failure") }
	}

	safeArrayGetDimCall = func(pointer uintptr) (uintptr, uintptr) {
		if pointer != 0x7000 && pointer != 0x8000 { t.Fatalf("unexpected SAFEARRAY %#x", pointer) }
		return 1, 0
	}
	safeArrayGetLBoundCall = func(pointer, _ uintptr, output unsafe.Pointer) uintptr {
		bound := int32(0)
		if pointer == 0x8000 { bound = -1 }
		*(*int32)(output) = bound
		return 0
	}
	safeArrayGetUBoundCall = func(pointer, _ uintptr, output unsafe.Pointer) uintptr {
		bound := int32(2)
		if pointer == 0x8000 { bound = -1 }
		*(*int32)(output) = bound
		return 0
	}
	safeArrayGetElementCall = func(pointer uintptr, indices, output unsafe.Pointer) uintptr {
		index := *(*int32)(indices)
		layout := (*nativeVARIANTARGLayout)(output)
		switch {
		case pointer == 0x7000 && index == 0:
			layout.vt = uint16(AutomationVTDispatch)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(dispatchPointer))
		case pointer == 0x7000 && index == 1:
			layout.vt = uint16(AutomationVTArray | AutomationVTVariant)
			binary.LittleEndian.PutUint64(layout.unionBytes(), 0x8000)
		case pointer == 0x8000 && index == -1:
			layout.vt = uint16(AutomationVTUnknown)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(unknownPointer))
		case pointer == 0x7000 && index == 2:
			layout.vt = uint16(AutomationVTArray | AutomationVTI4) // unsupported
		default:
			t.Fatalf("unexpected SAFEARRAY element pointer=%#x index=%d", pointer, index)
		}
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}

	var scope AutomationResourceScope
	_, err := automationValueFromNativeSafeArray(0x7000, &scope)
	if err == nil { t.Fatal("decode succeeded despite unsupported final element") }
	if addRefs[dispatchPointer] != 1 || addRefs[unknownPointer] != 1 {
		t.Fatalf("AddRef counts: dispatch=%d unknown=%d", addRefs[dispatchPointer], addRefs[unknownPointer])
	}
	if releases[dispatchPointer] != 1 || releases[unknownPointer] != 1 {
		t.Fatalf("initial rollback Release counts: dispatch=%d unknown=%d", releases[dispatchPointer], releases[unknownPointer])
	}
	if clearCalls != 0 { t.Fatalf("temporary VARIANTs cleared before scope close: %d", clearCalls) }

	if err := scope.Close(); err != nil { t.Fatalf("scope.Close retry: %v", err) }
	if releases[dispatchPointer] != 2 || releases[unknownPointer] != 2 {
		t.Fatalf("retried Release counts: dispatch=%d unknown=%d", releases[dispatchPointer], releases[unknownPointer])
	}
	// Three outer SAFEARRAY elements plus the nested SAFEARRAY element each
	// produce an independent temporary VARIANT that must be cleared once.
	if clearCalls != 4 { t.Fatalf("temporary VARIANT clear calls=%d, want 4", clearCalls) }
	if err := scope.Close(); err != nil { t.Fatalf("idempotent scope.Close: %v", err) }
	if releases[dispatchPointer] != 2 || releases[unknownPointer] != 2 || clearCalls != 4 {
		t.Fatalf("cleanup repeated: dispatch=%d unknown=%d clears=%d", releases[dispatchPointer], releases[unknownPointer], clearCalls)
	}
}


func TestNativeAutomationInvokeStatusSeparatesHRESULTFromByRefSync(t *testing.T) {
	parameters := &NativeAutomationDispatchParameters{}
	if status := parameters.InvokeStatus(); status.Attempted || status.Succeeded || status.HRESULT != 0 {
		t.Fatalf("unattempted Invoke status = %+v", status)
	}

	parameters.invokeAttempted = true
	parameters.invokeHRESULT = int32(-2147352567)
	status := parameters.InvokeStatus()
	if !status.Attempted || status.Succeeded || uint32(status.HRESULT) != 0x80020009 {
		t.Fatalf("failed HRESULT status = %+v", status)
	}

	// The invocation outcome is independent of ByRef publication progress.
	parameters.byReferences = []*NativeAutomationByRefArgument{{}}
	parameters.byRefSyncAttempted = true
	parameters.lastByRefSyncError = errors.New("caller ByRef writeback failed")
	byRef := parameters.ByRefStatus()
	if status.Succeeded || byRef.Outcome != NativeAutomationByRefSyncRetryPending || !byRef.Retryable {
		t.Fatalf("Invoke and ByRef statuses were conflated: invoke=%+v byref=%+v", status, byRef)
	}

	parameters.invokeHRESULT = 0
	status = parameters.InvokeStatus()
	if !status.Attempted || !status.Succeeded || status.HRESULT != 0 {
		t.Fatalf("successful HRESULT status = %+v", status)
	}
}

func TestInvokeNativeAutomationDispatchReleasesScopeLeaseWhenInvokePanics(t *testing.T) {
	originalInvoke := nativeAutomationInvokeSyscallN
	originalVariantClear := variantClearCall
	defer func() {
		nativeAutomationInvokeSyscallN = originalInvoke
		variantClearCall = originalVariantClear
	}()

	clearCalls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}
	panicCause := errors.New("synthetic native Invoke panic")
	nativeAutomationInvokeSyscallN = func(_ uintptr, _ ...uintptr) (uintptr, uintptr, syscall.Errno) {
		panic(panicCause)
	}

	var vtable [7]uintptr
	vtable[6] = 0x1234
	dispatchObject := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	dispatch := uintptr(unsafe.Pointer(&dispatchObject[0]))

	var scope AutomationResourceScope
	func() {
		defer func() {
			recovered := recover()
			got, ok := recovered.(error)
			if !ok || !errors.Is(got, panicCause) {
				t.Fatalf("Invoke panic = %#v, want panic cause %v", recovered, panicCause)
			}
		}()
		_, _ = InvokeNativeAutomationDispatch(dispatch, AutomationInvokeCall{
			DISPID: 7,
			Flags:  AutomationDispatchMethod,
		}, &scope)
	}()

	status := scope.Status()
	if status.ActiveUses != 0 {
		t.Fatalf("scope ActiveUses after panic = %d, want 0", status.ActiveUses)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope cleanup after Invoke panic: %v", err)
	}
	status = scope.Status()
	if !status.CleanupComplete {
		t.Fatalf("scope cleanup incomplete after panic: %+v", status)
	}
	if clearCalls != 1 {
		t.Fatalf("native result VARIANT clear calls = %d, want 1", clearCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope cleanup after Invoke panic: %v", err)
	}
	if clearCalls != 1 {
		t.Fatalf("native result VARIANT cleared again: %d calls", clearCalls)
	}
}


func TestCopyNativeEXCEPINFOPreservesReadableFieldsWhenOneBSTRFails(t *testing.T) {
	originalLength := nativeBSTRLenCall
	defer func() { nativeBSTRLenCall = originalLength }()
	allocate := func(value string) uintptr {
		native, err := AllocNativeAutomationBSTR(NewAutomationBSTR(value))
		if err != nil {
			t.Fatal(err)
		}
		pointer, err := native.TransferToVariant()
		if err != nil {
			t.Fatal(err)
		}
		return pointer
	}
	source := allocate("Example.Server")
	description := allocate("unreadable description")
	helpFile := allocate("server-help.chm")
	var info nativeEXCEPINFOLayout
	info.wCode = 91
	info.bstrSource = unsafe.Pointer(source)
	info.bstrDescription = unsafe.Pointer(description)
	info.bstrHelpFile = unsafe.Pointer(helpFile)
	info.dwHelpContext = 42
	info.scode = int32(-2147352571)

	nativeBSTRLenCall = func(pointer uintptr) uintptr {
		if pointer == uintptr(description) {
			return ^uintptr(0)
		}
		return originalLength(pointer)
	}
	copied, err := copyNativeEXCEPINFO(&info)
	if err == nil || !strings.Contains(err.Error(), "Description") {
		t.Fatalf("copy error=%v, want Description field error", err)
	}
	if copied == nil {
		t.Fatal("partial EXCEPINFO was discarded")
	}
	if copied.Source != "Example.Server" || copied.HelpFile != "server-help.chm" ||
		copied.WCode != 91 || copied.HelpContext != 42 || uint32(copied.SCODE) != 0x80020005 {
		t.Fatalf("readable EXCEPINFO fields were not preserved: %#v", copied)
	}
	if copied.Description != "" {
		t.Fatalf("failed Description copy produced %q", copied.Description)
	}
	if cleanupErr := clearNativeEXCEPINFO(&info); cleanupErr != nil {
		t.Fatalf("clear native EXCEPINFO after partial copy: %v", cleanupErr)
	}
}



func TestInvokeNativeAutomationDispatchResolvesPUArgErrAgainstPreparedDISPPARAMS(t *testing.T) {
	originalInvoke := nativeAutomationInvokeSyscallN
	defer func() { nativeAutomationInvokeSyscallN = originalInvoke }()

	allocate := func(value string) uintptr {
		native, err := AllocNativeAutomationBSTR(NewAutomationBSTR(value))
		if err != nil { t.Fatal(err) }
		pointer, err := native.TransferToVariant()
		if err != nil { t.Fatal(err) }
		return pointer
	}

	request := DispatchRequest{
		MemberName: "Update",
		InvokeKind: DispatchInvokeMethod,
		Arguments: []DispatchArgument{
			{Name: "first", Value: Long(10)},
			{Name: "namedValue", Value: Long(30), Named: true, Optional: true, Direction: "in"},
			{Name: "second", Value: Long(20)},
		},
	}
	parameters, err := BuildAutomationDispatchParameters(request, map[string]int32{"namedValue": 42})
	if err != nil { t.Fatal(err) }
	wantOrder := []string{"namedValue", "second", "first"}
	if len(parameters.Arguments) != len(wantOrder) {
		t.Fatalf("prepared argument count=%d want=%d", len(parameters.Arguments), len(wantOrder))
	}
	for i, want := range wantOrder {
		if parameters.Arguments[i].Name != want {
			t.Fatalf("prepared rgvarg[%d]=%q want=%q", i, parameters.Arguments[i].Name, want)
		}
	}

	const rawIndex = uint32(1)
	nativeAutomationInvokeSyscallN = func(_ uintptr, args ...uintptr) (uintptr, uintptr, syscall.Errno) {
		if len(args) != 9 { t.Fatalf("Invoke argument count=%d want=9", len(args)) }
		// The actual native DISPPARAMS pointer is args[5]. Verify the argument
		// and named-DISPID counts at the ABI boundary before reporting puArgErr.
		dispparams := (*nativeDISPPARAMSLayout)(unsafe.Pointer(args[5]))
		if dispparams.cArgs != 3 || dispparams.cNamedArgs != 1 {
			t.Fatalf("native DISPPARAMS counts args=%d named=%d", dispparams.cArgs, dispparams.cNamedArgs)
		}
		if got := *(*int32)(unsafe.Pointer(dispparams.rgdispidNamedArgs)); got != 42 {
			t.Fatalf("native named DISPID=%d want=42", got)
		}
		wantValues := []int32{30, 20, 10}
		for i, want := range wantValues {
			argument := (*nativeVARIANTARGLayout)(unsafe.Pointer(dispparams.rgvarg + uintptr(i)*unsafe.Sizeof(nativeVARIANTARGLayout{})))
			if AutomationVARTYPE(argument.vt) != AutomationVTI4 {
				t.Fatalf("native rgvarg[%d] VARTYPE=%#x want VT_I4", i, argument.vt)
			}
			if got := int32(binary.LittleEndian.Uint32(argument.unionBytes()[:4])); got != want {
				t.Fatalf("native rgvarg[%d]=%d want=%d", i, got, want)
			}
		}
		exception := (*nativeEXCEPINFOLayout)(unsafe.Pointer(args[7]))
		exception.scode = int32(-2147352571)
		exception.bstrSource = unsafe.Pointer(allocate("Fixture.Dispatch"))
		exception.bstrDescription = unsafe.Pointer(allocate("second argument rejected"))
		*(*uint32)(unsafe.Pointer(args[8])) = rawIndex
		return uintptr(uint32(0x80020005)), 0, 0
	}

	var vtable [7]uintptr
	vtable[6] = 0x1234
	dispatchObject := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	dispatch := uintptr(unsafe.Pointer(&dispatchObject[0]))
	var scope AutomationResourceScope
	_, invokeErr := InvokeNativeAutomationDispatch(dispatch, AutomationInvokeCall{
		DISPID: 19, Flags: AutomationDispatchMethod,
		Parameters: parameters,
	}, &scope)
	if invokeErr == nil { t.Fatal("Invoke unexpectedly succeeded") }

	var automationError *AutomationExceptionError
	if !errors.As(invokeErr, &automationError) {
		t.Fatalf("error chain does not expose AutomationExceptionError: %v", invokeErr)
	}
	detail := automationError.Info.ArgumentDetail
	if detail == nil {
		t.Fatalf("native Invoke did not enrich puArgErr metadata: %#v", automationError.Info)
	}
	if detail.RawIndex != rawIndex || detail.Name != "second" || detail.Named ||
		detail.PropertyValue || detail.Direction != "" {
		t.Fatalf("native puArgErr detail=%#v; want raw index %d mapped to positional second argument", detail, rawIndex)
	}
	if got, want := FormatAutomationArgumentError(invokeErr), `raw rgvarg index 1 (parameter "second")`; got != want {
		t.Fatalf("native argument diagnostic=%q want=%q", got, want)
	}
	if err := scope.Close(); err != nil { t.Fatalf("close native Invoke scope: %v", err) }
}


func TestInvokeNativeAutomationDispatchResolvesPropertyPutValuePUArgErr(t *testing.T) {
	originalInvoke := nativeAutomationInvokeSyscallN
	defer func() { nativeAutomationInvokeSyscallN = originalInvoke }()

	allocate := func(value string) uintptr {
		native, err := AllocNativeAutomationBSTR(NewAutomationBSTR(value))
		if err != nil { t.Fatal(err) }
		pointer, err := native.TransferToVariant()
		if err != nil { t.Fatal(err) }
		return pointer
	}
	parameters, err := BuildAutomationDispatchParameters(DispatchRequest{
		MemberName: "Cells",
		InvokeKind: DispatchInvokePropertyPut,
		Arguments: []DispatchArgument{
			{Name: "Row", Value: Long(4)},
			{Name: "Column", Value: Long(2), Named: true, Direction: "in"},
			{Name: "Value", Value: String("replacement"), IsPropertyValue: true},
		},
	}, map[string]int32{"Column": 9})
	if err != nil { t.Fatal(err) }

	nativeAutomationInvokeSyscallN = func(_ uintptr, args ...uintptr) (uintptr, uintptr, syscall.Errno) {
		if len(args) != 9 { t.Fatalf("Invoke argument count=%d want=9", len(args)) }
		dispparams := (*nativeDISPPARAMSLayout)(unsafe.Pointer(args[5]))
		if dispparams.cArgs != 3 || dispparams.cNamedArgs != 2 {
			t.Fatalf("native property-put DISPPARAMS counts args=%d named=%d", dispparams.cArgs, dispparams.cNamedArgs)
		}
		named := unsafe.Slice((*int32)(unsafe.Pointer(dispparams.rgdispidNamedArgs)), int(dispparams.cNamedArgs))
		if named[0] != DispatchPropertyPutDISPID || named[1] != 9 {
			t.Fatalf("native property-put named DISPIDs=%v want=[%d 9]", named, DispatchPropertyPutDISPID)
		}
		valueArg := (*nativeVARIANTARGLayout)(unsafe.Pointer(dispparams.rgvarg))
		if AutomationVARTYPE(valueArg.vt) != AutomationVTBSTR {
			t.Fatalf("native property value VARTYPE=%#x want VT_BSTR", valueArg.vt)
		}
		value, err := copyNativeBSTR(unsafe.Pointer(uintptr(binary.LittleEndian.Uint64(valueArg.unionBytes()))))
		if err != nil { t.Fatalf("copy native property value: %v", err) }
		if value != "replacement" { t.Fatalf("native property value=%q want replacement", value) }
		exception := (*nativeEXCEPINFOLayout)(unsafe.Pointer(args[7]))
		exception.scode = int32(-2147352571)
		exception.bstrDescription = unsafe.Pointer(allocate("property value rejected"))
		*(*uint32)(unsafe.Pointer(args[8])) = 0
		return uintptr(uint32(0x80020005)), 0, 0
	}

	var vtable [7]uintptr
	vtable[6] = 0x1234
	dispatchObject := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	dispatch := uintptr(unsafe.Pointer(&dispatchObject[0]))
	var scope AutomationResourceScope
	_, invokeErr := InvokeNativeAutomationDispatch(dispatch, AutomationInvokeCall{
		DISPID: 0, Flags: AutomationDispatchPropertyPut, Parameters: parameters,
	}, &scope)
	if invokeErr == nil { t.Fatal("Invoke unexpectedly succeeded") }
	var automationError *AutomationExceptionError
	if !errors.As(invokeErr, &automationError) {
		t.Fatalf("error chain does not expose AutomationExceptionError: %v", invokeErr)
	}
	detail := automationError.Info.ArgumentDetail
	if detail == nil || detail.RawIndex != 0 || detail.Name != "Value" ||
		!detail.PropertyValue || detail.Named {
		t.Fatalf("native property-put puArgErr detail=%#v", detail)
	}
	if got, want := FormatAutomationArgumentError(invokeErr), "raw rgvarg index 0 (property value)"; got != want {
		t.Fatalf("native property-put diagnostic=%q want=%q", got, want)
	}
	if err := scope.Close(); err != nil { t.Fatalf("close native property-put scope: %v", err) }
}


func TestInvokeNativeAutomationDispatchCompletesDeferredEXCEPINFOOnDISPException(t *testing.T) {
	originalInvoke := nativeAutomationInvokeSyscallN
	originalFill := deferredEXCEPInfoFillCall
	defer func() {
		nativeAutomationInvokeSyscallN = originalInvoke
		deferredEXCEPInfoFillCall = originalFill
	}()
	allocate := func(value string) uintptr {
		native, err := AllocNativeAutomationBSTR(NewAutomationBSTR(value))
		if err != nil { t.Fatal(err) }
		pointer, err := native.TransferToVariant()
		if err != nil { t.Fatal(err) }
		return pointer
	}
	fillCalls := 0
	deferredEXCEPInfoFillCall = func(callback uintptr, pointer unsafe.Pointer) uintptr {
		fillCalls++
		if callback != 0x4567 { t.Fatalf("deferred callback=%#x want=0x4567", callback) }
		info := (*nativeEXCEPINFOLayout)(pointer)
		info.wCode = 23
		info.scode = int32(-2147352567)
		info.bstrSource = unsafe.Pointer(allocate("Deferred.Server"))
		info.bstrDescription = unsafe.Pointer(allocate("deferred automation exception"))
		info.bstrHelpFile = unsafe.Pointer(allocate("deferred-help.chm"))
		info.dwHelpContext = 91
		return 0
	}
	nativeAutomationInvokeSyscallN = func(_ uintptr, args ...uintptr) (uintptr, uintptr, syscall.Errno) {
		if len(args) != 9 { t.Fatalf("Invoke argument count=%d want=9", len(args)) }
		info := (*nativeEXCEPINFOLayout)(unsafe.Pointer(args[7]))
		info.pfnDeferredFillIn = 0x4567
		return uintptr(uint32(0x80020009)), 0, 0
	}
	var vtable [7]uintptr
	vtable[6] = 0x1234
	dispatchObject := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	dispatch := uintptr(unsafe.Pointer(&dispatchObject[0]))
	var scope AutomationResourceScope
	_, invokeErr := InvokeNativeAutomationDispatch(dispatch, AutomationInvokeCall{
		DISPID: 7, Flags: AutomationDispatchMethod,
	}, &scope)
	if invokeErr == nil { t.Fatal("DISP_E_EXCEPTION unexpectedly succeeded") }
	if fillCalls != 1 { t.Fatalf("deferred fill calls=%d want=1", fillCalls) }
	var automationError *AutomationExceptionError
	if !errors.As(invokeErr, &automationError) {
		t.Fatalf("error chain does not expose AutomationExceptionError: %v", invokeErr)
	}
	info := automationError.Info
	if info.InvokeHRESULT != int32(-2147352567) || info.WCode != 23 ||
		info.SCODE != int32(-2147352567) || info.Source != "Deferred.Server" ||
		info.Description != "deferred automation exception" ||
		info.HelpFile != "deferred-help.chm" || info.HelpContext != 91 {
		t.Fatalf("deferred EXCEPINFO was not preserved: %#v", info)
	}
	if err := scope.Close(); err != nil { t.Fatalf("close deferred EXCEPINFO scope: %v", err) }
}


func TestInvokeNativeAutomationDispatchPreservesDISPExceptionWhenDeferredFillFails(t *testing.T) {
	originalInvoke := nativeAutomationInvokeSyscallN
	originalFill := deferredEXCEPInfoFillCall
	defer func() {
		nativeAutomationInvokeSyscallN = originalInvoke
		deferredEXCEPInfoFillCall = originalFill
	}()
	allocate := func(value string) uintptr {
		native, err := AllocNativeAutomationBSTR(NewAutomationBSTR(value))
		if err != nil { t.Fatal(err) }
		pointer, err := native.TransferToVariant()
		if err != nil { t.Fatal(err) }
		return pointer
	}
	fillCalls := 0
	deferredEXCEPInfoFillCall = func(callback uintptr, pointer unsafe.Pointer) uintptr {
		fillCalls++
		if callback != 0x5678 { t.Fatalf("deferred callback=%#x want=0x5678", callback) }
		info := (*nativeEXCEPINFOLayout)(pointer)
		info.wCode = 37
		info.scode = int32(-2147352567)
		info.bstrSource = unsafe.Pointer(allocate("Partial.Deferred.Server"))
		info.bstrDescription = unsafe.Pointer(allocate("partial diagnostic retained"))
		return uintptr(uint32(0x80004005))
	}
	nativeAutomationInvokeSyscallN = func(_ uintptr, args ...uintptr) (uintptr, uintptr, syscall.Errno) {
		if len(args) != 9 { t.Fatalf("Invoke argument count=%d want=9", len(args)) }
		info := (*nativeEXCEPINFOLayout)(unsafe.Pointer(args[7]))
		info.pfnDeferredFillIn = 0x5678
		return uintptr(uint32(0x80020009)), 0, 0
	}
	var vtable [7]uintptr
	vtable[6] = 0x1234
	dispatchObject := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	dispatch := uintptr(unsafe.Pointer(&dispatchObject[0]))
	var scope AutomationResourceScope
	_, invokeErr := InvokeNativeAutomationDispatch(dispatch, AutomationInvokeCall{
		DISPID: 8, Flags: AutomationDispatchMethod,
	}, &scope)
	if invokeErr == nil { t.Fatal("DISP_E_EXCEPTION unexpectedly succeeded") }
	if fillCalls != 1 { t.Fatalf("deferred fill calls=%d want=1", fillCalls) }
	var automationError *AutomationExceptionError
	if !errors.As(invokeErr, &automationError) {
		t.Fatalf("primary Automation exception was lost: %v", invokeErr)
	}
	info := automationError.Info
	if uint32(info.InvokeHRESULT) != 0x80020009 || info.WCode != 37 ||
		uint32(info.SCODE) != 0x80020009 || info.Source != "Partial.Deferred.Server" ||
		info.Description != "partial diagnostic retained" {
		t.Fatalf("partial deferred EXCEPINFO metadata=%#v", info)
	}
	if !strings.Contains(invokeErr.Error(), "deferred fill-in failed") {
		t.Fatalf("deferred callback failure is not discoverable: %v", invokeErr)
	}
	if err := scope.Close(); err != nil { t.Fatalf("close failed deferred-fill scope: %v", err) }
}


func TestNativeEXCEPINFOCleanupRetainsOnlyFailedBSTRForScopeRetry(t *testing.T) {
	original := nativeSysFreeStringCall
	defer func() { nativeSysFreeStringCall = original }()
	var fakeBSTRStorage [3]byte
	failedPointer := unsafe.Pointer(&fakeBSTRStorage[1])
	failedOnce := false
	freed := make([]uintptr, 0, 3)
	nativeSysFreeStringCall = func(pointer uintptr) error {
		if pointer == uintptr(failedPointer) && !failedOnce {
			failedOnce = true
			return errors.New("simulated SysFreeString failure")
		}
		freed = append(freed, pointer)
		return nil
	}
	info := nativeEXCEPINFOLayout{
		bstrHelpFile: unsafe.Pointer(&fakeBSTRStorage[0]),
		bstrDescription: failedPointer,
		bstrSource: unsafe.Pointer(&fakeBSTRStorage[2]),
	}
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error { return clearNativeEXCEPINFO(&info) }); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); err == nil {
		t.Fatal("first scope Close succeeded despite one failed BSTR release")
	}
	if info.bstrHelpFile != nil || info.bstrDescription != failedPointer || info.bstrSource != nil {
		t.Fatalf("first cleanup pointers help=%p description=%p source=%p", info.bstrHelpFile, info.bstrDescription, info.bstrSource)
	}
	if len(freed) != 2 || freed[0] != uintptr(unsafe.Pointer(&fakeBSTRStorage[0])) || freed[1] != uintptr(unsafe.Pointer(&fakeBSTRStorage[2])) {
		t.Fatalf("successful frees=%#v want help and source", freed)
	}
	if err := scope.Close(); err != nil { t.Fatalf("scope cleanup retry: %v", err) }
	if info.bstrHelpFile != nil || info.bstrDescription != nil || info.bstrSource != nil {
		t.Fatalf("retry left EXCEPINFO pointers: %#v", info)
	}
	if len(freed) != 3 || freed[2] != uintptr(failedPointer) {
		t.Fatalf("free sequence=%#v want failed description retried once", freed)
	}
	if status := scope.Status(); !status.CleanupComplete {
		t.Fatalf("scope cleanup not complete after retry: %#v", status)
	}
}
