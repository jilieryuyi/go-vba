//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"runtime"
	"testing"
	"unsafe"
)

func TestNativeAutomationSafeArrayPartialDecodeRetainsFailedCOMReleaseForScopeRetry(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	// Minimal fake IDispatch object with IUnknown-compatible vtable slots.
	var vtable [3]uintptr
	interfacePointer := newNativeSafeArrayTestCOMObject(t, &vtable)
	vtable[1], vtable[2] = 1, 2
	refCount := 1 // source SAFEARRAY element reference
	addRefCalls, releaseCalls := 0, 0
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 1 || pointer != interfacePointer {
			t.Fatalf("unexpected AddRef function=%#x pointer=%#x", function, pointer)
		}
		addRefCalls++
		refCount++
		return uintptr(refCount)
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 2 || pointer != interfacePointer {
			t.Fatalf("unexpected Release function=%#x pointer=%#x", function, pointer)
		}
		releaseCalls++
		if releaseCalls == 1 {
			panic(errors.New("injected first Release failure"))
		}
		refCount--
		if refCount < 0 {
			t.Fatalf("COM reference count underflow: %d", refCount)
		}
	}

	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 1
		return 0
	}
	getCalls := 0
	safeArrayGetElementCall = func(_ uintptr, indices, output unsafe.Pointer) uintptr {
		index := *(*int32)(indices)
		layout := (*nativeVARIANTARGLayout)(output)
		getCalls++
		if index == 0 {
			// First element decodes successfully and acquires a Go wrapper.
			refCount++ // SafeArrayGetElement's independent VARIANT reference
			layout.vt = uint16(AutomationVTDispatch)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(interfacePointer))
			return 0
		}
		// Second element is intentionally unsupported, forcing partial rollback.
		layout.vt = 0x7fff
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(pointer)
		if AutomationVARTYPE(layout.vt) == AutomationVTDispatch {
			refCount-- // release the temporary SafeArrayGetElement VARIANT copy
		}
		*layout = nativeVARIANTARGLayout{}
		return 0
	}

	scope := &AutomationResourceScope{}
	_, decodeErr := automationValueFromNativeSafeArray(0xCAFE, scope)
	if decodeErr == nil {
		t.Fatal("expected second-element unsupported VARTYPE to fail decoding")
	}
	if addRefCalls != 1 {
		t.Fatalf("AddRef calls=%d, want one decoded wrapper reference", addRefCalls)
	}
	if releaseCalls != 1 {
		t.Fatalf("Release calls before scope retry=%d, want one failed rollback attempt", releaseCalls)
	}
	if refCount != 3 {
		t.Fatalf("reference count before scope retry=%d, want source + copied VARIANT + decoded wrapper", refCount)
	}

	// The failed rollback must have transferred its outstanding Release
	// obligation into the caller's scope. Closing the scope retries it, then
	// clears both temporary VARIANTs in reverse registration order.
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if releaseCalls != 2 {
		t.Fatalf("Release calls after scope retry=%d, want failed attempt plus successful retry", releaseCalls)
	}
	if refCount != 1 {
		t.Fatalf("reference count after scope retry=%d, want only source SAFEARRAY reference", refCount)
	}
	if getCalls != 2 {
		t.Fatalf("SafeArrayGetElement calls=%d, want both elements copied", getCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope Close: %v", err)
	}
	if releaseCalls != 2 || refCount != 1 {
		t.Fatalf("idempotent Close changed ownership: releases=%d refs=%d", releaseCalls, refCount)
	}
}


func TestNativeAutomationSafeArrayDecodeRetainsPanickedElementCleanupInCallerScope(t *testing.T) {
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
		binary.LittleEndian.PutUint32(layout.unionBytes()[:4], 99)
		panic("injected element copy panic")
	}
	clearCalls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		if layout.vt != uint16(AutomationVTI4) {
			t.Fatalf("temporary VARTYPE=%#x, want VT_I4", layout.vt)
		}
		if clearCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		*layout = nativeVARIANTARGLayout{}
		return 0
	}

	scope := &AutomationResourceScope{}
	_, err := automationValueFromNativeSafeArray(0xCAFE, scope)
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("decode error=%v, want native callback panic", err)
	}
	if clearCalls != 1 {
		t.Fatalf("VariantClear calls before caller scope close=%d, want 1", clearCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("caller scope Close should retry failed temporary cleanup: %v", err)
	}
	if clearCalls != 2 {
		t.Fatalf("VariantClear calls after caller scope close=%d, want 2", clearCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent caller scope Close: %v", err)
	}
	if clearCalls != 2 {
		t.Fatalf("idempotent Close repeated VariantClear: %d calls", clearCalls)
	}
}


func TestNativeAutomationSafeArrayDecodeCleansCurrentElementWhenTemporaryClearFails(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	oldDestroy := safeArrayDestroyCall
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
		safeArrayDestroyCall = oldDestroy
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	var vtable [3]uintptr
	interfacePointer := newNativeSafeArrayTestCOMObject(t, &vtable)
	vtable[1], vtable[2] = 1, 2
	refCount := 1 // source SAFEARRAY element reference
	addRefCalls, releaseCalls := 0, 0
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 1 || pointer != interfacePointer {
			t.Fatalf("unexpected AddRef function=%#x pointer=%#x", function, pointer)
		}
		addRefCalls++
		refCount++
		return uintptr(refCount)
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 2 || pointer != interfacePointer {
			t.Fatalf("unexpected Release function=%#x pointer=%#x", function, pointer)
		}
		releaseCalls++
		refCount--
		if refCount < 0 {
			t.Fatalf("COM reference count underflow: %d", refCount)
		}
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
	safeArrayGetElementCall = func(_ uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		refCount++ // SafeArrayGetElement's independent temporary VARIANT reference
		layout := (*nativeVARIANTARGLayout)(output)
		layout.vt = uint16(AutomationVTDispatch)
		binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(interfacePointer))
		return 0
	}
	destroyCalls := 0
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if pointer != 0xCAFE {
			t.Fatalf("SafeArrayDestroy pointer=%#x, want %#x", pointer, uintptr(0xCAFE))
		}
		destroyCalls++
		return 0
	}
	clearCalls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		if AutomationVARTYPE(layout.vt) != AutomationVTDispatch {
			t.Fatalf("temporary VARTYPE=%#x, want VT_DISPATCH", layout.vt)
		}
		if clearCalls == 1 {
			// Leave the temporary copy intact; the array retains its local
			// cleanup scope and retries this obligation during Close.
			return uintptr(uint32(0x80004005))
		}
		refCount--
		*layout = nativeVARIANTARGLayout{}
		return 0
	}

	array := &NativeAutomationSafeArray{pointer: 0xCAFE}
	current, decodeErr := array.elementWithScope(0, nil, false)
	if decodeErr == nil {
		t.Fatal("expected local temporary element VariantClear failure")
	}
	if current.VARTYPE != AutomationVTDispatch {
		t.Fatalf("partially decoded current VARTYPE=%#x, want VT_DISPATCH", current.VARTYPE)
	}
	if addRefCalls != 1 {
		t.Fatalf("decoded wrapper AddRef calls=%d, want 1", addRefCalls)
	}
	if clearCalls != 1 {
		t.Fatalf("temporary VariantClear calls before rollback=%d, want 1", clearCalls)
	}

	if err := cleanupFailedNativeSafeArrayDecode(current, nil, nil); err != nil {
		t.Fatalf("rollback partially decoded current element: %v", err)
	}
	if releaseCalls != 1 {
		t.Fatalf("current decoded element Release calls=%d, want 1 during rollback", releaseCalls)
	}
	if refCount != 2 {
		t.Fatalf("reference count before array Close=%d, want source plus temporary VARIANT copy", refCount)
	}

	if err := array.Close(); err != nil {
		t.Fatalf("array Close retry: %v", err)
	}
	if clearCalls != 2 {
		t.Fatalf("temporary VariantClear calls after retry=%d, want 2", clearCalls)
	}
	if releaseCalls != 1 || refCount != 1 {
		t.Fatalf("ownership after retry: Releases=%d refs=%d, want one wrapper Release and only source reference", releaseCalls, refCount)
	}
	if destroyCalls != 1 {
		t.Fatalf("SafeArrayDestroy calls=%d, want 1", destroyCalls)
	}
	if err := array.Close(); err != nil {
		t.Fatalf("idempotent array Close: %v", err)
	}
	if releaseCalls != 1 || refCount != 1 || clearCalls != 2 || destroyCalls != 1 {
		t.Fatalf("idempotent Close changed ownership: Releases=%d refs=%d clears=%d destroys=%d", releaseCalls, refCount, clearCalls, destroyCalls)
	}
}

func TestCleanupFailedNativeSafeArrayDecodePreservesReverseOrderOnScopeRetry(t *testing.T) {
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	var firstVTable, secondVTable, currentVTable [3]uintptr
	firstPointer := newNativeSafeArrayTestCOMObject(t, &firstVTable)
	secondPointer := newNativeSafeArrayTestCOMObject(t, &secondVTable)
	currentPointer := newNativeSafeArrayTestCOMObject(t, &currentVTable)
	firstVTable[1], secondVTable[1], currentVTable[1] = 1, 1, 1
	firstVTable[2], secondVTable[2], currentVTable[2] = 2, 2, 2

	var attempts []uintptr
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 1 {
			t.Fatalf("unexpected AddRef function=%#x", function)
		}
		return 2
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 2 {
			t.Fatalf("unexpected Release function=%#x", function)
		}
		attempts = append(attempts, pointer)
		// Simulate a transient panic for every element on its first attempt.
		if len(attempts) <= 3 {
			panic("injected first-pass Release panic")
		}
	}

	first, err := NewNativeAutomationDispatchReference(firstPointer)
	if err != nil {
		t.Fatalf("create first decoded reference: %v", err)
	}
	second, err := NewNativeAutomationDispatchReference(secondPointer)
	if err != nil {
		t.Fatalf("create second decoded reference: %v", err)
	}
	current, err := NewNativeAutomationDispatchReference(currentPointer)
	if err != nil {
		t.Fatalf("create partially decoded current reference: %v", err)
	}

	previous := []AutomationValue{
		{VARTYPE: AutomationVTDispatch, Value: first},
		{VARTYPE: AutomationVTDispatch, Value: second},
	}
	currentValue := AutomationValue{VARTYPE: AutomationVTDispatch, Value: current}
	var scope AutomationResourceScope
	if err := cleanupFailedNativeSafeArrayDecode(currentValue, previous, &scope); err == nil {
		t.Fatal("rollback succeeded, want transient Release panics")
	}
	want := []uintptr{currentPointer, secondPointer, firstPointer}
	if len(attempts) != len(want) {
		t.Fatalf("first rollback attempts=%#v, want %#v", attempts, want)
	}
	for i, pointer := range want {
		if attempts[i] != pointer {
			t.Fatalf("first rollback order=%#v, want %#v", attempts, want)
		}
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("scope retry: %v", err)
	}
	want = append(want, currentPointer, secondPointer, firstPointer)
	if len(attempts) != len(want) {
		t.Fatalf("all Release attempts=%#v, want %#v", attempts, want)
	}
	for i, pointer := range want {
		if attempts[i] != pointer {
			t.Fatalf("Release retry order=%#v, want %#v", attempts, want)
		}
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope Close: %v", err)
	}
	if len(attempts) != len(want) {
		t.Fatalf("idempotent Close repeated Release: %#v", attempts)
	}
}

func TestCleanupFailedNativeSafeArrayDecodeReleasesElementsInReverseOrder(t *testing.T) {
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	var firstVTable, secondVTable, currentVTable [3]uintptr
	firstPointer := newNativeSafeArrayTestCOMObject(t, &firstVTable)
	secondPointer := newNativeSafeArrayTestCOMObject(t, &secondVTable)
	currentPointer := newNativeSafeArrayTestCOMObject(t, &currentVTable)
	firstVTable[1], secondVTable[1], currentVTable[1] = 1, 1, 1
	firstVTable[2], secondVTable[2], currentVTable[2] = 2, 2, 2

	var released []uintptr
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 1 {
			t.Fatalf("unexpected AddRef function=%#x", function)
		}
		return 2
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 2 {
			t.Fatalf("unexpected Release function=%#x", function)
		}
		released = append(released, pointer)
	}

	first, err := NewNativeAutomationDispatchReference(firstPointer)
	if err != nil {
		t.Fatalf("create first decoded reference: %v", err)
	}
	second, err := NewNativeAutomationDispatchReference(secondPointer)
	if err != nil {
		t.Fatalf("create second decoded reference: %v", err)
	}
	current, err := NewNativeAutomationDispatchReference(currentPointer)
	if err != nil {
		t.Fatalf("create partially decoded current reference: %v", err)
	}

	previous := []AutomationValue{
		{VARTYPE: AutomationVTDispatch, Value: first},
		{VARTYPE: AutomationVTDispatch, Value: second},
	}
	currentValue := AutomationValue{VARTYPE: AutomationVTDispatch, Value: current}
	if err := cleanupFailedNativeSafeArrayDecode(currentValue, previous, nil); err != nil {
		t.Fatalf("rollback partial SAFEARRAY decode: %v", err)
	}
	want := []uintptr{currentPointer, secondPointer, firstPointer}
	if len(released) != len(want) {
		t.Fatalf("Release order=%#v, want %#v", released, want)
	}
	for i := range want {
		if released[i] != want[i] {
			t.Fatalf("Release order=%#v, want %#v", released, want)
		}
	}
}

func TestCleanupDecodedNestedSafeArrayRetriesFailedCOMRelease(t *testing.T) {
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	var firstVTable, secondVTable, thirdVTable [3]uintptr
	firstPointer := newNativeSafeArrayTestCOMObject(t, &firstVTable)
	secondPointer := newNativeSafeArrayTestCOMObject(t, &secondVTable)
	thirdPointer := newNativeSafeArrayTestCOMObject(t, &thirdVTable)
	firstVTable[1], secondVTable[1], thirdVTable[1] = 1, 1, 1
	firstVTable[2], secondVTable[2], thirdVTable[2] = 2, 2, 2

	var released []uintptr
	failedSecondRelease := false
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 1 {
			t.Fatalf("unexpected AddRef function=%#x", function)
		}
		return 2
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 2 {
			t.Fatalf("unexpected Release function=%#x", function)
		}
		released = append(released, pointer)
		if pointer == secondPointer && !failedSecondRelease {
			failedSecondRelease = true
			panic("injected nested Release panic")
		}
	}

	first, err := NewNativeAutomationDispatchReference(firstPointer)
	if err != nil {
		t.Fatalf("create first nested reference: %v", err)
	}
	second, err := NewNativeAutomationDispatchReference(secondPointer)
	if err != nil {
		t.Fatalf("create second nested reference: %v", err)
	}
	third, err := NewNativeAutomationDispatchReference(thirdPointer)
	if err != nil {
		t.Fatalf("create deepest nested reference: %v", err)
	}

	deepest := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Value:   []AutomationValue{{VARTYPE: AutomationVTDispatch, Value: third}},
	}
	nested := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Value: []AutomationValue{
			{VARTYPE: AutomationVTDispatch, Value: second},
			deepest,
		},
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Value: []AutomationValue{
			{VARTYPE: AutomationVTDispatch, Value: first},
			nested,
		},
	}

	var scope AutomationResourceScope
	err = cleanupDecodedAutomationValue(value, &scope)
	if err == nil {
		t.Fatal("nested cleanup succeeded, want the injected COM Release panic")
	}
	wantFirstPass := []uintptr{thirdPointer, secondPointer, firstPointer}
	if len(released) != len(wantFirstPass) {
		t.Fatalf("first cleanup Release order=%#v, want %#v", released, wantFirstPass)
	}
	for i, pointer := range wantFirstPass {
		if released[i] != pointer {
			t.Fatalf("first cleanup Release order=%#v, want %#v", released, wantFirstPass)
		}
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("scope retry for nested COM Release: %v", err)
	}
	wantAll := []uintptr{thirdPointer, secondPointer, firstPointer, secondPointer}
	if len(released) != len(wantAll) {
		t.Fatalf("Release attempts after retry=%#v, want %#v", released, wantAll)
	}
	for i, pointer := range wantAll {
		if released[i] != pointer {
			t.Fatalf("Release attempts after retry=%#v, want %#v", released, wantAll)
		}
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope Close: %v", err)
	}
	if len(released) != len(wantAll) {
		t.Fatalf("idempotent scope Close repeated Release: %#v", released)
	}
}

func TestCleanupDecodedNestedSafeArrayRetriesMultipleFailedCOMReleases(t *testing.T) {
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	var firstVTable, secondVTable, thirdVTable [3]uintptr
	firstPointer := newNativeSafeArrayTestCOMObject(t, &firstVTable)
	secondPointer := newNativeSafeArrayTestCOMObject(t, &secondVTable)
	thirdPointer := newNativeSafeArrayTestCOMObject(t, &thirdVTable)
	firstVTable[1], secondVTable[1], thirdVTable[1] = 1, 1, 1
	firstVTable[2], secondVTable[2], thirdVTable[2] = 2, 2, 2

	failed := make(map[uintptr]bool)
	var released []uintptr
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 1 {
			t.Fatalf("unexpected AddRef function=%#x", function)
		}
		return 2
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 2 {
			t.Fatalf("unexpected Release function=%#x", function)
		}
		released = append(released, pointer)
		if !failed[pointer] {
			failed[pointer] = true
			panic("injected first-attempt Release panic")
		}
	}

	first, err := NewNativeAutomationDispatchReference(firstPointer)
	if err != nil {
		t.Fatalf("create first nested reference: %v", err)
	}
	second, err := NewNativeAutomationDispatchReference(secondPointer)
	if err != nil {
		t.Fatalf("create second nested reference: %v", err)
	}
	third, err := NewNativeAutomationDispatchReference(thirdPointer)
	if err != nil {
		t.Fatalf("create deepest nested reference: %v", err)
	}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Value: []AutomationValue{
			{VARTYPE: AutomationVTDispatch, Value: first},
			{
				VARTYPE: AutomationVTArray | AutomationVTVariant,
				Value: []AutomationValue{
					{VARTYPE: AutomationVTDispatch, Value: second},
					{
						VARTYPE: AutomationVTArray | AutomationVTVariant,
						Value: []AutomationValue{{VARTYPE: AutomationVTDispatch, Value: third}},
					},
				},
			},
		},
	}

	var scope AutomationResourceScope
	if err := cleanupDecodedAutomationValue(value, &scope); err == nil {
		t.Fatal("nested cleanup succeeded, want multiple injected Release panics")
	}
	wantOrder := []uintptr{thirdPointer, secondPointer, firstPointer}
	if len(released) != len(wantOrder) {
		t.Fatalf("first-pass Release order=%#v, want %#v", released, wantOrder)
	}
	for i, pointer := range wantOrder {
		if released[i] != pointer {
			t.Fatalf("first-pass Release order=%#v, want %#v", released, wantOrder)
		}
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("scope retry for multiple nested COM releases: %v", err)
	}
	wantAll := []uintptr{
		thirdPointer, secondPointer, firstPointer,
		thirdPointer, secondPointer, firstPointer,
	}
	if len(released) != len(wantAll) {
		t.Fatalf("Release attempts after retry=%#v, want %#v", released, wantAll)
	}
	for i, pointer := range wantAll {
		if released[i] != pointer {
			t.Fatalf("Release attempts after retry=%#v, want %#v", released, wantAll)
		}
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope Close: %v", err)
	}
	if len(released) != len(wantAll) {
		t.Fatalf("idempotent scope Close repeated Release: %#v", released)
	}
}

func TestNativeAutomationNestedSafeArrayDecodeReusesOuterScopeLease(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
	}()

	const outerPointer, nestedPointer = uintptr(0xCAFE), uintptr(0xBEEF)
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}

	scope := &AutomationResourceScope{}
	closeStarted := make(chan error, 1)
	closeRequested := false
	getCalls := 0
	safeArrayGetElementCall = func(pointer uintptr, _ unsafe.Pointer, output unsafe.Pointer) uintptr {
		getCalls++
		layout := (*nativeVARIANTARGLayout)(output)
		switch pointer {
		case outerPointer:
			layout.vt = uint16(AutomationVTArray | AutomationVTVariant)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(nestedPointer))
			if !closeRequested {
				closeRequested = true
				go func() { closeStarted <- scope.Close() }()
				for !scope.Status().CloseRequested {
					runtime.Gosched()
				}
			}
		case nestedPointer:
			layout.vt = uint16(AutomationVTI4)
			binary.LittleEndian.PutUint32(layout.unionBytes()[:4], 42)
		default:
			t.Fatalf("unexpected SAFEARRAY pointer %#x", pointer)
		}
		return 0
	}
	clearCalls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		*(*nativeVARIANTARGLayout)(pointer) = nativeVARIANTARGLayout{}
		return 0
	}

	decoded, err := automationValueFromNativeSafeArray(outerPointer, scope)
	if err != nil {
		t.Fatalf("decode nested SAFEARRAY while outer scope lease is active: %v", err)
	}
	items, ok := decoded.Value.([]AutomationValue)
	if !ok || len(items) != 1 {
		t.Fatalf("outer decoded value=%#v, want one nested element", decoded)
	}
	nestedItems, ok := items[0].Value.([]AutomationValue)
	if !ok || len(nestedItems) != 1 {
		t.Fatalf("nested decoded value=%#v, want one scalar element", items[0])
	}
	if nestedItems[0].VARTYPE != AutomationVTI4 || nestedItems[0].Value != int32(42) {
		t.Fatalf("nested scalar=%#v, want VT_I4(42)", nestedItems[0])
	}
	if getCalls != 2 {
		t.Fatalf("SafeArrayGetElement calls=%d, want outer and nested reads", getCalls)
	}

	if err := <-closeStarted; err != nil {
		t.Fatalf("scope Close after decode lease release: %v", err)
	}
	if clearCalls != 2 {
		t.Fatalf("temporary VARIANT clear calls=%d, want nested and outer temporaries", clearCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope Close: %v", err)
	}
	if clearCalls != 2 {
		t.Fatalf("idempotent Close repeated temporary cleanup: %d", clearCalls)
	}
}

func TestNativeAutomationNestedDecodeRetainsCOMAndVariantClearRetries(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	const outerPointer, nestedPointer = uintptr(0xCAFE), uintptr(0xBEEF)
	var vtable [3]uintptr
	interfacePointer := newNativeSafeArrayTestCOMObject(t, &vtable)
	vtable[1], vtable[2] = 1, 2
	refCount := 1 // source nested SAFEARRAY element reference
	addRefCalls, releaseCalls := 0, 0
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 1 || pointer != interfacePointer {
			t.Fatalf("unexpected AddRef function=%#x pointer=%#x", function, pointer)
		}
		addRefCalls++
		refCount++
		return uintptr(refCount)
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 2 || pointer != interfacePointer {
			t.Fatalf("unexpected Release function=%#x pointer=%#x", function, pointer)
		}
		releaseCalls++
		if releaseCalls == 1 {
			panic(errors.New("injected nested COM Release failure"))
		}
		refCount--
		if refCount < 0 {
			t.Fatalf("COM reference count underflow: %d", refCount)
		}
	}

	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(pointer uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		upper := int32(0)
		if pointer == nestedPointer {
			upper = 1
		}
		*(*int32)(output) = upper
		return 0
	}
	safeArrayGetElementCall = func(pointer uintptr, indices, output unsafe.Pointer) uintptr {
		index := *(*int32)(indices)
		layout := (*nativeVARIANTARGLayout)(output)
		switch pointer {
		case outerPointer:
			layout.vt = uint16(AutomationVTArray | AutomationVTVariant)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(nestedPointer))
		case nestedPointer:
			if index == 0 {
				refCount++ // independent VARIANT copy returned by SafeArrayGetElement
				layout.vt = uint16(AutomationVTDispatch)
				binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(interfacePointer))
			} else {
				layout.vt = 0x7fff // force nested partial-decode rollback
			}
		default:
			t.Fatalf("unexpected SAFEARRAY pointer %#x", pointer)
		}
		return 0
	}

	clearCalls := 0
	nestedDispatchClearFailures := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		layout := (*nativeVARIANTARGLayout)(pointer)
		if AutomationVARTYPE(layout.vt) == AutomationVTDispatch {
			if nestedDispatchClearFailures == 0 {
				nestedDispatchClearFailures++
				return uintptr(uint32(0x80004005))
			}
			refCount-- // release the temporary nested element VARIANT reference
		}
		*layout = nativeVARIANTARGLayout{}
		return 0
	}

	scope := &AutomationResourceScope{}
	_, decodeErr := automationValueFromNativeSafeArray(outerPointer, scope)
	if decodeErr == nil {
		t.Fatal("expected nested unsupported VARTYPE to fail decoding")
	}
	if addRefCalls != 1 {
		t.Fatalf("decoded COM AddRef calls=%d, want one", addRefCalls)
	}
	if releaseCalls != 1 {
		t.Fatalf("COM Release attempts before scope close=%d, want one failed rollback attempt", releaseCalls)
	}
	if clearCalls != 0 {
		t.Fatalf("temporary VariantClear calls before scope close=%d, want cleanup deferred to caller scope", clearCalls)
	}
	if refCount != 3 {
		t.Fatalf("reference count before scope close=%d, want source + copied VARIANT + decoded wrapper", refCount)
	}

	if err := scope.Close(); err == nil {
		t.Fatal("first scope Close should report the injected nested VariantClear failure")
	}
	if releaseCalls != 2 {
		t.Fatalf("COM Release attempts after first Close=%d, want failed attempt plus successful retry", releaseCalls)
	}
	if refCount != 2 {
		t.Fatalf("reference count after first Close=%d, want source plus uncleared temporary VARIANT", refCount)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("second scope Close should retry only failed VariantClear: %v", err)
	}
	if clearCalls != 4 {
		t.Fatalf("VariantClear attempts after retry=%d, want nested failed clear plus all three cleanup records", clearCalls)
	}
	if releaseCalls != 2 || refCount != 1 {
		t.Fatalf("final ownership: Release attempts=%d refs=%d, want one wrapper release and only source reference", releaseCalls, refCount)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent scope Close: %v", err)
	}
	if clearCalls != 4 || releaseCalls != 2 || refCount != 1 {
		t.Fatalf("idempotent Close changed ownership: clears=%d releases=%d refs=%d", clearCalls, releaseCalls, refCount)
	}
}

