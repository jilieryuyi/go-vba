//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

type byRefTestReference struct { value Variant }
func (r *byRefTestReference) Read() (Variant, error) { return r.value.Clone(), nil }
func (r *byRefTestReference) Write(value Variant) error { r.value = value.Clone(); return nil }
type byRefTestIdentity struct { *byRefTestReference; id string }
func (r *byRefTestIdentity) DispatchReferenceIdentity() any { return r.id }

type byRefTestNativeCOMObject struct { vtable unsafe.Pointer }

func newByRefTestNativeCOMObject(vtable *[3]uintptr) (*byRefTestNativeCOMObject, uintptr) {
	object := &byRefTestNativeCOMObject{vtable: unsafe.Pointer(&vtable[0])}
	return object, uintptr(unsafe.Pointer(object))
}

func TestNativeAutomationByRefArgumentRoundTrip(t *testing.T) {
	initial := AutomationValue{VARTYPE:AutomationVTI4, Value:int32(12)}
	cell, err := NewAutomationReferenceCell("byref-test", initial)
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTI4)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	var written Variant
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	argument.SetWriteback(func(value Variant) error { written = value; return nil })
	if argument.Pointer() == 0 || argument.VARTYPE() != AutomationVTI4|AutomationVTByRef {
		t.Fatal("native ByRef argument has invalid pointer or VARTYPE")
	}
	binary.LittleEndian.PutUint32(unsafe.Slice((*byte)(argument.storage), 8), 42)
	if err := argument.Sync(); err != nil { t.Fatal(err) }
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if got := value.Value.(int32); got != 42 { t.Fatalf("cell value = %d, want 42", got) }
	if got, _ := written.Int64(); got != 42 { t.Fatalf("caller writeback = %d, want 42", got) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if argument.Pointer() != 0 { t.Fatal("native ByRef pointer remains after scope close") }
}

func TestNativeAutomationByRefSyncRejectsReentrantClose(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-reentrant-close", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTI4)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	binary.LittleEndian.PutUint32(unsafe.Slice((*byte)(argument.storage), 8), 9)

	var reentrantCloseErr error
	argument.SetWriteback(func(Variant) error {
		reentrantCloseErr = argument.Close()
		return nil
	})
	if err := argument.Sync(); err != nil { t.Fatalf("Sync: %v", err) }
	if !errors.Is(reentrantCloseErr, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("reentrant Close error = %v, want cleanup-in-progress", reentrantCloseErr)
	}
	if argument.Pointer() == 0 { t.Fatal("reentrant Close freed storage during Sync") }
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if got := value.Value.(int32); got != 9 { t.Fatalf("published value = %d, want 9", got) }
	if err := scope.Close(); err != nil { t.Fatalf("scope Close: %v", err) }
	if argument.Pointer() != 0 { t.Fatal("scope Close did not release ByRef storage") }
}

func TestNativeAutomationByRefRejectsUnsupportedTypes(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-unsupported-record", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	// VT_RECORD (0x24) is not supported by the native scalar ByRef builder.
	descriptor := AutomationValue{VARTYPE: AutomationVARTYPE(0x24) | AutomationVTByRef, Reference: cell}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationByRefArgument(descriptor, &scope); err == nil {
		t.Fatal("native ByRef builder accepted unsupported VT_RECORD semantics")
	}
	if _, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope); err == nil {
		t.Fatal("uninitialized native ByRef builder accepted unsupported VT_RECORD semantics")
	}
	if err := scope.Close(); err != nil { t.Fatalf("close rejected VT_RECORD ByRef scope: %v", err) }
}

func TestNativeAutomationByRefNilGuards(t *testing.T) {
	var argument *NativeAutomationByRefArgument
	if argument.Pointer() != 0 || argument.VARTYPE() != 0 { t.Fatal("nil argument returned non-zero metadata") }
	if err := argument.Sync(); err == nil { t.Fatal("nil argument Sync succeeded") }
	if err := argument.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationVariantByRefReplacesWholeVariant(t *testing.T) {
	initial := AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)}
	cell, err := NewAutomationReferenceCell("variant-byref-test", initial)
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	var written Variant
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	argument.SetWriteback(func(value Variant) error { written = value.Clone(); return nil })
	if argument.VARTYPE() != AutomationVTVariant|AutomationVTByRef {
		t.Fatalf("VARTYPE = %#x, want VT_VARIANT|VT_BYREF", argument.VARTYPE())
	}
	if got := unsafe.Sizeof(nativeVARIANTARGLayout{}); got != 24 {
		t.Fatalf("native VARIANT cell size = %d, want 24", got)
	}

	// Simulate COM replacing the complete VARIANT with a newly allocated BSTR.
	layout := (*nativeVARIANTARGLayout)(argument.storage)
	if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "replacement"}, layout); err != nil {
		t.Fatal(err)
	}
	if err := argument.Sync(); err != nil { t.Fatal(err) }
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTBSTR || value.Value.(string) != "replacement" {
		t.Fatalf("cell after COM replacement = %#v", value)
	}
	text, err := written.Text()
	if err != nil || text != "replacement" {
		t.Fatalf("caller writeback = %q, err=%v", text, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if argument.Pointer() != 0 { t.Fatal("native VARIANT cell remains allocated after scope close") }
}


func TestNativeAutomationBSTRByRefReplacesPointerAndWritesBack(t *testing.T) {
	initial := AutomationValue{VARTYPE: AutomationVTBSTR, Value: "old"}
	cell, err := NewAutomationReferenceCell("bstr-byref-test", initial)
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTBSTR)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	var written Variant
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	argument.SetWriteback(func(value Variant) error { written = value.Clone(); return nil })
	if argument.VARTYPE() != AutomationVTBSTR|AutomationVTByRef {
		t.Fatalf("VARTYPE = %#x, want VT_BSTR|VT_BYREF", argument.VARTYPE())
	}
	if argument.Pointer() == 0 { t.Fatal("BSTR* cell pointer is NULL") }
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	oldPointer := uintptr(binary.LittleEndian.Uint64(storage))
	if oldPointer == 0 { t.Fatal("initial BSTR pointer is NULL") }

	// A conforming [in,out] BSTR* callee releases the old string and stores
	// a replacement allocation in the caller-provided pointer cell.
	procSysFreeString.Call(oldPointer)
	replacement, err := AllocNativeAutomationBSTR(NewAutomationBSTR("new\x00中🙂"))
	if err != nil { t.Fatal(err) }
	newPointer, err := replacement.TransferToVariant()
	if err != nil { t.Fatal(err) }
	binary.LittleEndian.PutUint64(storage, uint64(newPointer))

	if err := argument.Sync(); err != nil { t.Fatal(err) }
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTBSTR || value.Value.(string) != "new\x00中🙂" {
		t.Fatalf("reference cell after replacement = %#v", value)
	}
	got, err := written.Text()
	if err != nil || got != "new\x00中🙂" {
		t.Fatalf("caller writeback = %q, err=%v", got, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if argument.Pointer() != 0 { t.Fatal("BSTR* cell remains allocated after scope close") }
}


func TestNativeAutomationDispatchByRefNullRoundTrip(t *testing.T) {
	cell, err := NewAutomationReferenceCell("dispatch-byref-null", AutomationValue{VARTYPE:AutomationVTDispatch})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTDispatch)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	if argument.VARTYPE() != AutomationVTDispatch|AutomationVTByRef {
		t.Fatalf("VARTYPE = %#x, want VT_DISPATCH|VT_BYREF", argument.VARTYPE())
	}
	if got := binary.LittleEndian.Uint64(unsafe.Slice((*byte)(argument.storage), 8)); got != 0 {
		t.Fatalf("initial IDispatch pointer = %#x, want NULL", got)
	}
	if err := argument.Sync(); err != nil { t.Fatal(err) }
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTDispatch || value.Value != nil {
		t.Fatalf("null dispatch result = %#v", value)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}

func TestNativeAutomationDispatchByRefRejectsNonNativeObject(t *testing.T) {
	type foreignObject struct{}
	cell, err := NewAutomationReferenceCell("dispatch-byref-foreign", AutomationValue{VARTYPE:AutomationVTDispatch, Value:&foreignObject{}})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTDispatch)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationByRefArgument(descriptor, &scope); err == nil {
		t.Fatal("native DISPATCH ByRef accepted an object without an owned IDispatch reference")
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationSafeArrayByRefReplacesPointerAndWritesBack(t *testing.T) {
	initial := AutomationValue{
		VARTYPE: AutomationVTArray|AutomationVTVariant,
		Value: []AutomationValue{{VARTYPE:AutomationVTI4, Value:int32(1)}, {VARTYPE:AutomationVTBSTR, Value:"old"}},
		Bounds: []ArrayBound{{Lower:-2, Upper:-1}},
	}
	cell, err := NewAutomationReferenceCell("safearray-byref-test", initial)
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTArray|AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	var written Variant
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	argument.SetWriteback(func(value Variant) error { written = value.Clone(); return nil })
	if argument.VARTYPE() != (AutomationVTArray|AutomationVTVariant)|AutomationVTByRef {
		t.Fatalf("VARTYPE = %#x, want VT_ARRAY|VT_VARIANT|VT_BYREF", argument.VARTYPE())
	}
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	oldPointer := uintptr(binary.LittleEndian.Uint64(storage))
	if oldPointer == 0 { t.Fatal("initial SAFEARRAY pointer is NULL") }

	// A conforming [in,out] SAFEARRAY** callee destroys the previous array
	// when replacing it, then stores a newly owned SAFEARRAY pointer.
	hr, _, _ := procSafeArrayDestroy.Call(oldPointer)
	if int32(uint32(hr)) < 0 { t.Fatalf("destroy initial SAFEARRAY: HRESULT %#x", uint32(hr)) }
	var replacementScope AutomationResourceScope
	replacementValue := AutomationValue{
		VARTYPE: AutomationVTArray|AutomationVTVariant,
		Value: []AutomationValue{{VARTYPE:AutomationVTI4, Value:int32(42)}, {VARTYPE:AutomationVTBSTR, Value:"replacement"}},
		Bounds: []ArrayBound{{Lower:5, Upper:6}},
	}
	replacement, err := BuildNativeAutomationSafeArray(replacementValue, &replacementScope)
	if err != nil { t.Fatal(err) }
	newPointer, err := replacement.TransferToVariant()
	if err != nil { t.Fatal(err) }
	binary.LittleEndian.PutUint64(storage, uint64(newPointer))

	if err := argument.Sync(); err != nil { t.Fatal(err) }
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTArray|AutomationVTVariant || len(value.Value.([]AutomationValue)) != 2 {
		t.Fatalf("reference cell after replacement = %#v", value)
	}
	if got := value.Bounds[0]; got != (ArrayBound{Lower:5, Upper:6}) {
		t.Fatalf("replacement bounds = %#v, want {5,6}", got)
	}
	if got := value.Value.([]AutomationValue)[0].Value.(int32); got != 42 {
		t.Fatalf("replacement first element = %d, want 42", got)
	}
	got, err := written.Elements()
	if err != nil { t.Fatalf("caller writeback array: %v", err) }
	if len(got) != 2 { t.Fatalf("caller writeback length = %d, want 2", len(got)) }
	if err := argument.Sync(); err != nil { t.Fatalf("second Sync should be safe: %v", err) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if argument.Pointer() != 0 { t.Fatal("SAFEARRAY** cell remains allocated after scope close") }
}

func TestNativeAutomationSafeArrayByRefNullRoundTrip(t *testing.T) {
	initial := AutomationValue{VARTYPE:AutomationVTArray|AutomationVTVariant, Value:[]AutomationValue{}}
	cell, err := NewAutomationReferenceCell("safearray-byref-null", initial)
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTArray|AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	if got := binary.LittleEndian.Uint64(unsafe.Slice((*byte)(argument.storage), 8)); got != 0 {
		t.Fatalf("empty SAFEARRAY pointer = %#x, want NULL", got)
	}
	if err := argument.Sync(); err != nil { t.Fatal(err) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationByRefInitializeOutputRetainsBSTRWhenFreeFails(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-out-bstr", AutomationValue{VARTYPE: AutomationVTBSTR, Value: ""})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTBSTR)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	native, err := AllocNativeAutomationBSTR(NewAutomationBSTR("owned output"))
	if err != nil { t.Fatal(err) }
	pointer, err := native.TransferToVariant()
	if err != nil { t.Fatal(err) }
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(pointer))

	original := freeNativeAutomationBSTRCall
	defer func() { freeNativeAutomationBSTRCall = original }()
	freeNativeAutomationBSTRCall = func(uintptr) error { return fmt.Errorf("injected SysFreeString failure") }
	if err := argument.InitializeOutput(); err == nil {
		t.Fatal("InitializeOutput succeeded despite injected BSTR cleanup failure")
	}
	if got := uintptr(binary.LittleEndian.Uint64(storage)); got != pointer {
		t.Fatalf("BSTR pointer after failed cleanup = %#x, want retained %#x", got, pointer)
	}

	freeNativeAutomationBSTRCall = original
	if err := argument.InitializeOutput(); err != nil { t.Fatalf("InitializeOutput retry: %v", err) }
	if got := binary.LittleEndian.Uint64(storage); got != 0 {
		t.Fatalf("BSTR pointer after successful cleanup = %#x, want NULL", got)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}

func TestNativeAutomationByRefInitializeOutputRetainsDispatchWhenReleaseFails(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-out-dispatch", AutomationValue{VARTYPE: AutomationVTDispatch})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTDispatch)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	const ownedPointer = uintptr(0x123450)
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(ownedPointer))

	original := releaseNativeAutomationByRefDispatchCall
	defer func() { releaseNativeAutomationByRefDispatchCall = original }()
	releases := 0
	releaseNativeAutomationByRefDispatchCall = func(pointer uintptr) error {
		if pointer != ownedPointer { t.Fatalf("released pointer = %#x, want %#x", pointer, ownedPointer) }
		releases++
		if releases == 1 { return fmt.Errorf("injected IUnknown::Release failure") }
		return nil
	}
	if err := argument.InitializeOutput(); err == nil {
		t.Fatal("InitializeOutput succeeded despite injected Release failure")
	}
	if got := uintptr(binary.LittleEndian.Uint64(storage)); got != ownedPointer {
		t.Fatalf("dispatch pointer after failed release = %#x, want retained %#x", got, ownedPointer)
	}
	if err := argument.InitializeOutput(); err != nil { t.Fatalf("InitializeOutput retry: %v", err) }
	if got := binary.LittleEndian.Uint64(storage); got != 0 {
		t.Fatalf("dispatch pointer after successful release = %#x, want NULL", got)
	}
	if releases != 2 { t.Fatalf("Release calls = %d, want 2", releases) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}

func TestNativeAutomationByRefInitializeOutputRetainsSafeArrayWhenDestroyFails(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-out-array", AutomationValue{VARTYPE: AutomationVTArray|AutomationVTVariant, Value: []AutomationValue{}})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTArray|AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	var arrayScope AutomationResourceScope
	array, err := BuildNativeAutomationSafeArray(AutomationValue{
		VARTYPE: AutomationVTArray|AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(5)}},
	}, &arrayScope)
	if err != nil { t.Fatal(err) }
	pointer, err := array.TransferToVariant()
	if err != nil { t.Fatal(err) }
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(pointer))

	original := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = original }()
	calls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer { t.Fatalf("SafeArrayDestroy pointer = %#x, want %#x", got, pointer) }
		calls++
		if calls == 1 { return uintptr(uint32(0x80004005)) }
		return original(got)
	}
	if err := argument.InitializeOutput(); err == nil {
		t.Fatal("InitializeOutput succeeded despite injected SafeArrayDestroy failure")
	}
	if got := uintptr(binary.LittleEndian.Uint64(storage)); got != pointer {
		t.Fatalf("SAFEARRAY pointer after failed destroy = %#x, want retained %#x", got, pointer)
	}
	if err := argument.InitializeOutput(); err != nil { t.Fatalf("InitializeOutput retry: %v", err) }
	if got := binary.LittleEndian.Uint64(storage); got != 0 {
		t.Fatalf("SAFEARRAY pointer after successful destroy = %#x, want NULL", got)
	}
	if calls != 2 { t.Fatalf("SafeArrayDestroy calls = %d, want 2", calls) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationByRefSyncRetainsRejectedDispatchUntilReleaseSucceeds(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-rejected-dispatch", AutomationValue{VARTYPE: AutomationVTDispatch})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTDispatch)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	// A non-NULL object pointer with a NULL vtable is safely rejected by the
	// adapter before any COM method call. The release seam models the
	// compensating Release failing once and succeeding on retry.
	var invalidObject [2]uintptr
	invalidObjectPointer := unsafe.Pointer(&invalidObject[0])
	pointer := uintptr(invalidObjectPointer)
	defer func() { runtime.KeepAlive(invalidObjectPointer) }()
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(pointer))

	original := releaseNativeAutomationByRefDispatchCall
	defer func() { releaseNativeAutomationByRefDispatchCall = original }()
	releases := 0
	releaseNativeAutomationByRefDispatchCall = func(got uintptr) error {
		if got != pointer { t.Fatalf("Release pointer = %#x, want %#x", got, pointer) }
		releases++
		if releases == 1 { return fmt.Errorf("injected Release failure") }
		return nil
	}

	if err := argument.Sync(); err == nil {
		t.Fatal("Sync accepted an IDispatch pointer with a NULL vtable")
	}
	if got := uintptr(binary.LittleEndian.Uint64(storage)); got != pointer {
		t.Fatalf("dispatch pointer after failed compensating Release = %#x, want retained %#x", got, pointer)
	}
	if err := argument.Sync(); err == nil {
		t.Fatal("Sync accepted an IDispatch pointer with a NULL vtable on retry")
	}
	if got := binary.LittleEndian.Uint64(storage); got != 0 {
		t.Fatalf("dispatch pointer after successful compensating Release = %#x, want NULL", got)
	}
	if releases != 2 { t.Fatalf("compensating Release calls = %d, want 2", releases) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationByRefCloseRetainsBSTRWhenFreeFails(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-close-bstr", AutomationValue{VARTYPE: AutomationVTBSTR, Value: ""})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTBSTR)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	native, err := AllocNativeAutomationBSTR(NewAutomationBSTR("close retry"))
	if err != nil { t.Fatal(err) }
	pointer, err := native.TransferToVariant()
	if err != nil { t.Fatal(err) }
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(pointer))

	original := freeNativeAutomationBSTRCall
	defer func() { freeNativeAutomationBSTRCall = original }()
	calls := 0
	freeNativeAutomationBSTRCall = func(got uintptr) error {
		if got != pointer { t.Fatalf("SysFreeString pointer = %#x, want %#x", got, pointer) }
		calls++
		if calls == 1 { return fmt.Errorf("injected SysFreeString failure") }
		return original(got)
	}

	if err := argument.Close(); err == nil {
		t.Fatal("Close succeeded despite injected SysFreeString failure")
	}
	if got := uintptr(binary.LittleEndian.Uint64(storage)); got != pointer {
		t.Fatalf("BSTR pointer after failed Close = %#x, want retained %#x", got, pointer)
	}
	if err := argument.Close(); err != nil { t.Fatalf("Close retry: %v", err) }
	if got := argument.Pointer(); got != 0 { t.Fatalf("argument pointer after successful Close = %#x, want NULL", got) }
	if calls != 2 { t.Fatalf("SysFreeString calls = %d, want 2", calls) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationByRefDispatchSyncRetriesWritebackWithoutLosingReference(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-dispatch-writeback", AutomationValue{VARTYPE: AutomationVTDispatch})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTDispatch)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	// The adapter only validates a non-NULL vtable during adoption. Override
	// COM calls so this synthetic interface is never invoked as machine code.
	vtable := [3]uintptr{1, 2, 3}
	object, pointer := newByRefTestNativeCOMObject(&vtable)
	defer func() { runtime.KeepAlive(object) }()
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(pointer))

	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	nativeCOMReleaseCall = func(uintptr, uintptr) {}

	writebacks := 0
	argument.SetWriteback(func(Variant) error {
		writebacks++
		if writebacks == 1 { return fmt.Errorf("injected caller writeback failure") }
		return nil
	})
	if err := argument.Sync(); err == nil {
		t.Fatal("Sync succeeded despite injected caller writeback failure")
	}
	if got := binary.LittleEndian.Uint64(storage); got != 0 {
		t.Fatalf("native dispatch cell after adoption = %#x, want NULL", got)
	}
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	reference, ok := value.Value.(*NativeAutomationDispatchReference)
	if !ok { t.Fatalf("cell dispatch value has type %T", value.Value) }
	if reference.Pointer() != pointer { t.Fatalf("cell dispatch pointer = %#x, want %#x", reference.Pointer(), pointer) }

	if err := argument.Sync(); err != nil { t.Fatalf("Sync retry: %v", err) }
	if writebacks != 2 { t.Fatalf("writeback calls = %d, want 2", writebacks) }
	value, _, err = cell.Read()
	if err != nil { t.Fatal(err) }
	reference, ok = value.Value.(*NativeAutomationDispatchReference)
	if !ok || reference.Pointer() != pointer {
		t.Fatalf("dispatch reference was lost on retry: %#v", value.Value)
	}
	if err := reference.Close(); err != nil { t.Fatal(err) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationByRefCloseDisposesPendingDispatchAfterWritebackFailure(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-dispatch-pending-close", AutomationValue{VARTYPE: AutomationVTDispatch})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTDispatch)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	vtable := [3]uintptr{1, 2, 3}
	object, pointer := newByRefTestNativeCOMObject(&vtable)
	defer func() { runtime.KeepAlive(object) }()
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(pointer))

	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	releases := 0
	nativeCOMReleaseCall = func(uintptr, uintptr) { releases++ }
	argument.SetWriteback(func(Variant) error { return fmt.Errorf("injected caller writeback failure") })
	if err := argument.Sync(); err == nil {
		t.Fatal("Sync succeeded despite injected caller writeback failure")
	}
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	reference, ok := value.Value.(*NativeAutomationDispatchReference)
	if !ok { t.Fatalf("cell dispatch value has type %T", value.Value) }
	if reference.Pointer() != pointer { t.Fatalf("pending dispatch pointer = %#x, want %#x", reference.Pointer(), pointer) }

	if err := argument.Close(); err != nil { t.Fatalf("Close with pending dispatch: %v", err) }
	if reference.Pointer() != 0 { t.Fatalf("pending dispatch pointer after Close = %#x, want NULL", reference.Pointer()) }
	value, _, err = cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTDispatch || value.Value != nil {
		t.Fatalf("cell after pending dispatch cleanup = %#v, want NULL VT_DISPATCH", value)
	}
	if releases != 1 { t.Fatalf("IUnknown::Release calls = %d, want 1", releases) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationByRefCloseRetainsSafeArrayWhenDestroyFails(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-close-array", AutomationValue{
		VARTYPE: AutomationVTArray|AutomationVTVariant,
		Value: []AutomationValue{},
	})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTArray|AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	var arrayScope AutomationResourceScope
	array, err := BuildNativeAutomationSafeArray(AutomationValue{
		VARTYPE: AutomationVTArray|AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(9)}},
	}, &arrayScope)
	if err != nil { t.Fatal(err) }
	pointer, err := array.TransferToVariant()
	if err != nil { t.Fatal(err) }
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(pointer))

	original := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = original }()
	calls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer { t.Fatalf("SafeArrayDestroy pointer = %#x, want %#x", got, pointer) }
		calls++
		if calls == 1 { return uintptr(uint32(0x80004005)) }
		return original(got)
	}
	if err := argument.Close(); err == nil {
		t.Fatal("Close succeeded despite injected SafeArrayDestroy failure")
	}
	if got := argument.Pointer(); got == 0 {
		t.Fatal("ByRef storage was freed after failed SAFEARRAY destruction")
	}
	if got := uintptr(binary.LittleEndian.Uint64(storage)); got != pointer {
		t.Fatalf("SAFEARRAY pointer after failed Close = %#x, want retained %#x", got, pointer)
	}
	if err := argument.Close(); err != nil { t.Fatalf("Close retry: %v", err) }
	if argument.Pointer() != 0 { t.Fatalf("argument pointer after successful Close = %#x, want NULL", argument.Pointer()) }
	if calls != 2 { t.Fatalf("SafeArrayDestroy calls = %d, want 2", calls) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationSafeArrayByRefSyncRegistersElementCleanupInCallScope(t *testing.T) {
	initial := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 3, Upper: 3}},
		Value:   []AutomationValue{{VARTYPE: AutomationVTI4, Value: int32(17)}},
	}
	cell, err := NewAutomationReferenceCell("byref-array-scope", initial)
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTArray|AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	before := len(scope.resources)
	if err := argument.Sync(); err != nil { t.Fatalf("Sync: %v", err) }
	if got := len(scope.resources); got != before+1 {
		t.Fatalf("scope resources after SAFEARRAY element decode = %d, want %d (one temporary VARIANT cleanup)", got, before+1)
	}
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	items, ok := value.Value.([]AutomationValue)
	if !ok || len(items) != 1 || items[0].Value.(int32) != 17 {
		t.Fatalf("ByRef array cell after Sync = %#v", value)
	}
	if err := scope.Close(); err != nil { t.Fatalf("scope Close: %v", err) }
}


func TestNativeAutomationVariantByRefSyncRetainsNestedDispatchAcrossWritebackRetry(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-variant-dispatch-retry", AutomationValue{VARTYPE: AutomationVTEmpty})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	vtable := [3]uintptr{1, 2, 3}
	object, pointer := newByRefTestNativeCOMObject(&vtable)
	defer func() { runtime.KeepAlive(object) }()
	layout := (*nativeVARIANTARGLayout)(argument.storage)
	layout.vt = uint16(AutomationVTDispatch)
	binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(pointer))

	originalAddRef, originalRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() { nativeCOMAddRefCall, nativeCOMReleaseCall = originalAddRef, originalRelease }()
	addRefs, releases := 0, 0
	nativeCOMAddRefCall = func(uintptr, uintptr) uintptr { addRefs++; return 2 }
	nativeCOMReleaseCall = func(uintptr, uintptr) { releases++ }

	writebacks := 0
	argument.SetWriteback(func(Variant) error {
		writebacks++
		if writebacks == 1 { return fmt.Errorf("injected VARIANT caller writeback failure") }
		return nil
	})
	if err := argument.Sync(); err == nil { t.Fatal("Sync succeeded despite injected writeback failure") }
	if addRefs != 1 { t.Fatalf("AddRef calls after first Sync = %d, want 1", addRefs) }
	if argument.pendingValue == nil || !argument.pendingCellWritten {
		t.Fatal("decoded VARIANT was not retained as pending after writeback failure")
	}
	if err := argument.Sync(); err != nil { t.Fatalf("Sync retry: %v", err) }
	if addRefs != 1 { t.Fatalf("retry reacquired interface reference: AddRef calls = %d", addRefs) }
	if writebacks != 2 { t.Fatalf("writeback calls = %d, want 2", writebacks) }
	if argument.pendingValue != nil || argument.pendingCellWritten {
		t.Fatal("successful retry did not transfer pending ownership")
	}
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	reference, ok := value.Value.(*NativeAutomationDispatchReference)
	if !ok || reference.Pointer() != pointer { t.Fatalf("published VARIANT object = %#v", value.Value) }

	// The synthetic interface pointer is not a real COM object; clear the
	// native VARIANT without invoking oleaut32 on the fixture pointer.
	clear(layout.unionBytes())
	layout.vt = uint16(AutomationVTEmpty)
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := reference.Close(); err != nil { t.Fatal(err) }
	if releases != 1 { t.Fatalf("Release calls = %d, want 1", releases) }
}

func TestNativeAutomationVariantByRefCloseReleasesPendingNestedDispatch(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-variant-dispatch-abandon", AutomationValue{VARTYPE: AutomationVTEmpty})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	vtable := [3]uintptr{1, 2, 3}
	object, pointer := newByRefTestNativeCOMObject(&vtable)
	defer func() { runtime.KeepAlive(object) }()
	layout := (*nativeVARIANTARGLayout)(argument.storage)
	layout.vt = uint16(AutomationVTDispatch)
	binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(pointer))

	originalAddRef, originalRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() { nativeCOMAddRefCall, nativeCOMReleaseCall = originalAddRef, originalRelease }()
	addRefs, releases := 0, 0
	nativeCOMAddRefCall = func(uintptr, uintptr) uintptr { addRefs++; return 2 }
	nativeCOMReleaseCall = func(uintptr, uintptr) { releases++ }
	argument.SetWriteback(func(Variant) error { return fmt.Errorf("injected writeback failure") })
	if err := argument.Sync(); err == nil { t.Fatal("Sync succeeded despite injected writeback failure") }
	// The synthetic pointer is not a real COM object. The VARIANT itself
	// owns the original pointer, separately from the decoded AddRef wrapper.
	clear(layout.unionBytes())
	layout.vt = uint16(AutomationVTEmpty)
	if err := argument.Close(); err != nil { t.Fatalf("Close pending VARIANT: %v", err) }
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTEmpty { t.Fatalf("cell after abandoning pending VARIANT = %#v, want Empty", value) }
	if addRefs != 1 || releases != 1 { t.Fatalf("AddRef/Release = %d/%d, want 1/1", addRefs, releases) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationSafeArrayByRefSyncRetainsNestedDispatchAcrossWritebackRetry(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-array-dispatch-retry", AutomationValue{VARTYPE: AutomationVTArray|AutomationVTVariant, Value: []AutomationValue{}})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTArray|AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	const arrayPointer = uintptr(0x123400)
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(arrayPointer))

	vtable := [3]uintptr{1, 2, 3}
	object, objectPointer := newByRefTestNativeCOMObject(&vtable)
	defer func() { runtime.KeepAlive(object) }()
	originalDim, originalLower, originalUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	originalGet, originalClear, originalDestroy := safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall
	originalAddRef, originalRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = originalDim, originalLower, originalUpper
		safeArrayGetElementCall, variantClearCall, safeArrayDestroyCall = originalGet, originalClear, originalDestroy
		nativeCOMAddRefCall, nativeCOMReleaseCall = originalAddRef, originalRelease
	}()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, out unsafe.Pointer) uintptr { *(*int32)(out) = 4; return 0 }
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, out unsafe.Pointer) uintptr { *(*int32)(out) = 4; return 0 }
	safeArrayGetElementCall = func(_ uintptr, _ unsafe.Pointer, out unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(out)
		layout.vt = uint16(AutomationVTDispatch)
		binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(objectPointer))
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr { clear((*nativeVARIANTARGLayout)(pointer).unionBytes()); (*nativeVARIANTARGLayout)(pointer).vt = uint16(AutomationVTEmpty); return 0 }
	safeArrayDestroyCall = func(got uintptr) uintptr { if got != arrayPointer { t.Fatalf("SafeArrayDestroy pointer = %#x, want %#x", got, arrayPointer) }; return 0 }
	addRefs, releases := 0, 0
	nativeCOMAddRefCall = func(uintptr, uintptr) uintptr { addRefs++; return 2 }
	nativeCOMReleaseCall = func(uintptr, uintptr) { releases++ }

	writebacks := 0
	argument.SetWriteback(func(Variant) error { writebacks++; if writebacks == 1 { return fmt.Errorf("injected array caller writeback failure") }; return nil })
	if err := argument.Sync(); err == nil { t.Fatal("Sync succeeded despite injected writeback failure") }
	if addRefs != 1 { t.Fatalf("AddRef calls after first Sync = %d, want 1", addRefs) }
	if argument.pendingValue == nil || !argument.pendingCellWritten { t.Fatal("decoded SAFEARRAY graph was not retained after writeback failure") }
	items, ok := argument.pendingValue.Value.([]AutomationValue)
	if !ok || len(items) != 1 { t.Fatalf("pending SAFEARRAY payload = %#v", argument.pendingValue.Value) }
	if _, ok := items[0].Value.(*NativeAutomationDispatchReference); !ok { t.Fatalf("array element reference = %T", items[0].Value) }
	if err := argument.Sync(); err != nil { t.Fatalf("Sync retry: %v", err) }
	if addRefs != 1 { t.Fatalf("retry reacquired nested interface: AddRef calls = %d", addRefs) }
	if writebacks != 2 { t.Fatalf("writeback calls = %d, want 2", writebacks) }
	if argument.pendingValue != nil || argument.pendingCellWritten { t.Fatal("successful retry did not transfer array graph ownership") }
	published, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	publishedItems := published.Value.([]AutomationValue)
	reference, ok := publishedItems[0].Value.(*NativeAutomationDispatchReference)
	if !ok || reference.Pointer() != objectPointer { t.Fatalf("published array element = %#v", publishedItems[0].Value) }
	if err := scope.Close(); err != nil { t.Fatalf("scope Close: %v", err) }
	if err := reference.Close(); err != nil { t.Fatalf("close published array element reference: %v", err) }
	if releases != 1 { t.Fatalf("nested interface Release calls = %d, want 1", releases) }
}

func TestNativeAutomationByRefCloseRetriesMixedArrayInterfaceCleanup(t *testing.T) {
    cell, err := NewAutomationReferenceCell("byref-mixed-array-cleanup", AutomationValue{VARTYPE: AutomationVTArray|AutomationVTVariant, Value: []AutomationValue{}})
    if err != nil { t.Fatal(err) }
    descriptor, err := AutomationByRefValue(cell, AutomationVTArray|AutomationVTVariant)
    if err != nil { t.Fatal(err) }
    var scope AutomationResourceScope
    argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
    if err != nil { t.Fatal(err) }

    dispatchVTable := [3]uintptr{1, 2, 3}
    unknownVTable := [3]uintptr{4, 5, 6}
    dispatchObject, dispatchPointer := newByRefTestNativeCOMObject(&dispatchVTable)
    unknownObject, unknownPointer := newByRefTestNativeCOMObject(&unknownVTable)
    defer func() { runtime.KeepAlive(dispatchObject); runtime.KeepAlive(unknownObject) }()
    dispatchFirst, err := AdoptNativeAutomationDispatchReference(dispatchPointer)
    if err != nil { t.Fatal(err) }
    dispatchSecond, err := AdoptNativeAutomationDispatchReference(dispatchPointer)
    if err != nil { t.Fatal(err) }
    unknown, err := AdoptNativeAutomationUnknownReference(unknownPointer)
    if err != nil { t.Fatal(err) }

    originalRelease := nativeCOMReleaseCall
    defer func() { nativeCOMReleaseCall = originalRelease }()
    releaseCalls := map[uintptr]int{}
    nativeCOMReleaseCall = func(_ uintptr, pointer uintptr) { releaseCalls[pointer]++ }
    // Make only IUnknown::Release unavailable. Close must retain that wrapper
    // while still releasing the other array elements in reverse order.
    unknownVTable[2] = 0
    argument.pendingValue = &AutomationValue{
        VARTYPE: AutomationVTArray|AutomationVTVariant,
        Value: []AutomationValue{
            {VARTYPE: AutomationVTDispatch, Value: dispatchFirst},
            {VARTYPE: AutomationVTUnknown, Value: unknown},
            {VARTYPE: AutomationVTDispatch, Value: dispatchSecond},
        },
        Bounds: []ArrayBound{{Lower: -1, Upper: 1}},
    }
    argument.pendingCellWritten = true

    if err := argument.Close(); err == nil { t.Fatal("Close succeeded while one nested Release entry was unavailable") }
    if argument.pendingValue == nil { t.Fatal("pending mixed-interface graph was discarded after partial cleanup") }
    if argument.pendingCellWritten { t.Fatal("reference cell was not reset after abandoning the pending graph") }
    if value, _, err := cell.Read(); err != nil { t.Fatal(err) } else if value.VARTYPE != AutomationVTArray|AutomationVTVariant || len(value.Bounds) != 0 { t.Fatalf("cell after failed cleanup = %#v, want unallocated array", value) }
    if dispatchFirst.Pointer() != 0 || dispatchSecond.Pointer() != 0 { t.Fatal("successfully released IDispatch references remain open") }
    if unknown.Pointer() != unknownPointer { t.Fatal("failed IUnknown Release discarded its pointer") }
    if releaseCalls[dispatchPointer] != 2 { t.Fatalf("independent IDispatch Release calls = %d, want 2", releaseCalls[dispatchPointer]) }

    unknownVTable[2] = 6
    if err := scope.Close(); err != nil { t.Fatalf("scope Close retry: %v", err) }
    if argument.pendingValue != nil { t.Fatal("successful cleanup retry retained pending graph") }
    if unknown.Pointer() != 0 { t.Fatal("IUnknown reference remains open after retry") }
    if releaseCalls[dispatchPointer] != 2 { t.Fatalf("IDispatch was released again during retry: %d", releaseCalls[dispatchPointer]) }
    if releaseCalls[unknownPointer] != 1 { t.Fatalf("IUnknown Release calls = %d, want 1", releaseCalls[unknownPointer]) }
    if argument.Pointer() != 0 { t.Fatal("native ByRef storage remains allocated after retry") }
}


func TestNativeAutomationByRefVariantMarshalsInitialSafeArray(t *testing.T) {
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: -3, Upper: -2}}, Empty())
	if err != nil { t.Fatal(err) }
	if err := initial.SetArrayAt([]int64{-3}, Long(17)); err != nil { t.Fatal(err) }
	if err := initial.SetArrayAt([]int64{-2}, String("second")); err != nil { t.Fatal(err) }
	encoded, err := VariantToAutomationValue(initial)
	if err != nil { t.Fatal(err) }
	cell, err := NewAutomationReferenceCell("byref-variant-array", encoded)
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTVariant)
	if err != nil { t.Fatal(err) }

	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatalf("marshal initial SAFEARRAY into VT_VARIANT|VT_BYREF: %v", err) }
	layout := (*nativeVARIANTARGLayout)(argument.storage)
	if layout.vt != uint16(AutomationVTArray|AutomationVTVariant) {
		t.Fatalf("ByRef VARIANT VARTYPE=%#x want VT_ARRAY|VT_VARIANT", layout.vt)
	}
	arrayPointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
	if arrayPointer == 0 { t.Fatal("ByRef VARIANT array pointer is NULL") }
	bounds, err := readNativeSafeArrayBounds(arrayPointer)
	if err != nil { t.Fatalf("read marshalled SAFEARRAY bounds: %v", err) }
	if len(bounds) != 1 || bounds[0] != (ArrayBound{Lower: -3, Upper: -2}) {
		t.Fatalf("marshalled SAFEARRAY bounds=%#v", bounds)
	}
	array := &NativeAutomationSafeArray{pointer: arrayPointer}
	for i, want := range []AutomationVARTYPE{AutomationVTI4, AutomationVTBSTR} {
		got, err := array.Element(i)
		if err != nil { t.Fatalf("read marshalled element %d: %v", i, err) }
		if got.VARTYPE != want { t.Fatalf("element %d VARTYPE=%#x want %#x", i, got.VARTYPE, want) }
	}
	if err := scope.Close(); err != nil { t.Fatalf("close ByRef VARIANT array: %v", err) }
	if argument.Pointer() != 0 { t.Fatal("ByRef storage remains allocated after scope close") }
}


func TestNativeAutomationByRefVariantMarshalsMixedCOMArray(t *testing.T) {
	oldCreate, oldPut, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall
	oldClear, oldAddRef, oldRelease := variantClearCall, nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall = oldCreate, oldPut, oldDestroy
		variantClearCall, nativeCOMAddRefCall, nativeCOMReleaseCall = oldClear, oldAddRef, oldRelease
	}()

	dispatchVTable := [3]uintptr{1, 2, 3}
	unknownVTable := [3]uintptr{4, 5, 6}
	dispatchObject, dispatchPointer := newByRefTestNativeCOMObject(&dispatchVTable)
	unknownObject, unknownPointer := newByRefTestNativeCOMObject(&unknownVTable)
	defer func() { runtime.KeepAlive(dispatchObject); runtime.KeepAlive(unknownObject) }()
	dispatch, err := AdoptNativeAutomationDispatchReference(dispatchPointer)
	if err != nil { t.Fatal(err) }
	unknown, err := AdoptNativeAutomationUnknownReference(unknownPointer)
	if err != nil { t.Fatal(err) }

	addRefs, releases := map[uintptr]int{}, map[uintptr]int{}
	nativeCOMAddRefCall = func(_ uintptr, pointer uintptr) uintptr {
		addRefs[pointer]++
		return uintptr(addRefs[pointer] + 1)
	}
	nativeCOMReleaseCall = func(_ uintptr, pointer uintptr) { releases[pointer]++ }

	const arrayPointer = uintptr(0x779900)
	safeArrayCreateCall = func(vartype, dimensions uintptr, bounds unsafe.Pointer) (uintptr, error) {
		if vartype != uintptr(AutomationVTVariant) || dimensions != 1 || bounds == nil {
			t.Fatalf("SafeArrayCreate arguments: vartype=%#x dimensions=%d bounds=%p", vartype, dimensions, bounds)
		}
		return arrayPointer, nil
	}
	var copied []uintptr
	safeArrayPutElementCall = func(gotArray uintptr, _ unsafe.Pointer, value unsafe.Pointer) uintptr {
		if gotArray != arrayPointer { t.Fatalf("SafeArrayPutElement array=%#x", gotArray) }
		layout := (*nativeVARIANTARGLayout)(value)
		pointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
		if layout.vt != uint16(AutomationVTDispatch) && layout.vt != uint16(AutomationVTUnknown) {
			t.Fatalf("unexpected element VARTYPE %#x", layout.vt)
		}
		copied = append(copied, pointer)
		nativeCOMAddRefCall(2, pointer) // SAFEARRAY takes its own element reference.
		return 0
	}
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != arrayPointer { t.Fatalf("SafeArrayDestroy pointer=%#x", got) }
		for _, pointer := range copied { nativeCOMReleaseCall(3, pointer) }
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(pointer)
		if layout.vt == uint16(AutomationVTArray|AutomationVTVariant) {
			array := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
			if array != arrayPointer { t.Fatalf("VariantClear array pointer=%#x", array) }
			if hr := safeArrayDestroyCall(array); int32(uint32(hr)) < 0 { return hr }
		} else if layout.vt == uint16(AutomationVTDispatch) || layout.vt == uint16(AutomationVTUnknown) {
			// VariantClear releases the temporary VARIANT's interface
			// reference after SafeArrayPutElement has copied its own reference.
			pointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
			if pointer != 0 { nativeCOMReleaseCall(3, pointer) }
		}
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}

	initial := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: -4, Upper: -3}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTDispatch, Value: dispatch},
			{VARTYPE: AutomationVTUnknown, Value: unknown},
		},
	}
	cell, err := NewAutomationReferenceCell("byref-variant-mixed-com-array", initial)
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatalf("build ByRef VARIANT with mixed COM array: %v", err) }

	layout := (*nativeVARIANTARGLayout)(argument.storage)
	if layout.vt != uint16(AutomationVTArray|AutomationVTVariant) {
		t.Fatalf("ByRef VARIANT VARTYPE=%#x", layout.vt)
	}
	if got := uintptr(binary.LittleEndian.Uint64(layout.unionBytes())); got != arrayPointer {
		t.Fatalf("ByRef VARIANT SAFEARRAY pointer=%#x want %#x", got, arrayPointer)
	}
	if len(copied) != 2 || copied[0] != dispatchPointer || copied[1] != unknownPointer {
		t.Fatalf("copied interface pointers=%#v", copied)
	}
	for _, pointer := range []uintptr{dispatchPointer, unknownPointer} {
		if addRefs[pointer] != 2 { t.Fatalf("AddRef calls for %#x=%d want 2", pointer, addRefs[pointer]) }
		if releases[pointer] != 1 { t.Fatalf("temporary VARIANT Release calls for %#x=%d want 1", pointer, releases[pointer]) }
	}
	if err := scope.Close(); err != nil { t.Fatalf("close ByRef VARIANT scope: %v", err) }
	if argument.Pointer() != 0 { t.Fatal("ByRef VARIANT storage remains allocated") }
	for _, pointer := range []uintptr{dispatchPointer, unknownPointer} {
		if releases[pointer] != 2 { t.Fatalf("Release calls after VariantClear for %#x=%d want 2", pointer, releases[pointer]) }
	}
	if err := dispatch.Close(); err != nil { t.Fatalf("close original IDispatch: %v", err) }
	if err := unknown.Close(); err != nil { t.Fatalf("close original IUnknown: %v", err) }
	for _, pointer := range []uintptr{dispatchPointer, unknownPointer} {
		if releases[pointer] != 3 { t.Fatalf("final Release calls for %#x=%d want 3", pointer, releases[pointer]) }
	}
}


func TestNativeAutomationByRefVariantArrayReplacementIsTransactional(t *testing.T) {
	oldCreate, oldPut, oldDestroy := safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall
	oldClear := variantClearCall
	defer func() {
		safeArrayCreateCall, safeArrayPutElementCall, safeArrayDestroyCall = oldCreate, oldPut, oldDestroy
		variantClearCall = oldClear
	}()

	const oldArray = uintptr(0x781000)
	const replacementArray = uintptr(0x782000)
	createCalls := 0
	failCreate := false
	safeArrayCreateCall = func(_, _ uintptr, _ unsafe.Pointer) (uintptr, error) {
		createCalls++
		if failCreate { return 0, fmt.Errorf("injected SafeArrayCreate failure") }
		if createCalls == 1 { return oldArray, nil }
		return replacementArray, nil
	}
	safeArrayPutElementCall = func(_ uintptr, _ unsafe.Pointer, _ unsafe.Pointer) uintptr { return 0 }
	destroyed := map[uintptr]int{}
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		destroyed[pointer]++
		return 0
	}
	clearCalls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(pointer)
		if layout.vt == uint16(AutomationVTEmpty) { return 0 }
		if layout.vt != uint16(AutomationVTArray|AutomationVTVariant) {
			t.Fatalf("VariantClear VARTYPE=%#x", layout.vt)
		}
		arrayPointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
		clearCalls++
		if clearCalls == 1 {
			// Simulate VariantClear failing without changing the old VARIANT.
			return uintptr(uint32(0x80004005))
		}
		if hr := safeArrayDestroyCall(arrayPointer); int32(uint32(hr)) < 0 { return hr }
		layout.vt = uint16(AutomationVTEmpty)
		clear(layout.unionBytes())
		return 0
	}

	initial := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{VARTYPE: AutomationVTEmpty}},
	}
	cell, err := NewAutomationReferenceCell("byref-variant-array-transaction", initial)
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatalf("build initial ByRef VARIANT: %v", err) }
	layout := (*nativeVARIANTARGLayout)(argument.storage)
	if got := uintptr(binary.LittleEndian.Uint64(layout.unionBytes())); got != oldArray {
		t.Fatalf("initial array pointer=%#x want %#x", got, oldArray)
	}

	failCreate = true
	if err := argument.writeNative(initial); err == nil { t.Fatal("replacement construction unexpectedly succeeded") }
	if got := uintptr(binary.LittleEndian.Uint64(layout.unionBytes())); got != oldArray || layout.vt != uint16(AutomationVTArray|AutomationVTVariant) {
		t.Fatalf("failed construction changed old VARIANT: vt=%#x pointer=%#x", layout.vt, got)
	}

	failCreate = false
	if err := argument.writeNative(initial); err == nil { t.Fatal("replacement unexpectedly succeeded while old VariantClear fails") }
	if got := uintptr(binary.LittleEndian.Uint64(layout.unionBytes())); got != oldArray || layout.vt != uint16(AutomationVTArray|AutomationVTVariant) {
		t.Fatalf("failed clear changed old VARIANT: vt=%#x pointer=%#x", layout.vt, got)
	}
	if destroyed[replacementArray] != 0 { t.Fatal("replacement was destroyed eagerly instead of remaining scope-owned") }

	if err := scope.Close(); err != nil { t.Fatalf("scope Close retry: %v", err) }
	if argument.Pointer() != 0 { t.Fatal("ByRef VARIANT storage remains allocated") }
	if destroyed[replacementArray] != 1 { t.Fatalf("orphan replacement destroy count=%d want 1", destroyed[replacementArray]) }
	if destroyed[oldArray] != 1 { t.Fatalf("original array destroy count=%d want 1", destroyed[oldArray]) }
	if clearCalls != 2 { t.Fatalf("VariantClear calls=%d want 2", clearCalls) }
}


func TestNativeAutomationByRefSyncIsIdempotentAfterSuccessfulWriteback(t *testing.T) {
	reference := &nativeFailingDispatchByRefTestReference{value: Long(5)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "value", Value: Long(5), ByReference: true,
			Reference: reference, AutomationType: AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil {
		t.Fatal(err)
	}
	layout := &native.arguments.layouts[0]
	pointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
	if pointer == 0 {
		t.Fatal("ByRef VARIANT pointer is NULL")
	}
	if err := populateNativeAutomationVariantArg(
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(55)},
		(*nativeVARIANTARGLayout)(unsafe.Pointer(pointer)),
	); err != nil {
		t.Fatal(err)
	}
	if err := native.SyncByReferences(); err != nil {
		t.Fatalf("first SyncByReferences: %v", err)
	}
	if err := native.SyncByReferences(); err != nil {
		t.Fatalf("second SyncByReferences: %v", err)
	}
	if got, err := reference.value.Int64(); err != nil || got != 55 {
		t.Fatalf("caller value = %d, err=%v; want 55", got, err)
	}
	if reference.writes != 1 {
		t.Fatalf("caller write attempts = %d, want exactly 1", reference.writes)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("close ByRef scope: %v", err)
	}
}

func TestNativeAutomationUnknownByRefNullRoundTrip(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("unknown-byref-null", AutomationValue{VARTYPE: AutomationVTUnknown})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationOwnedByRefValue(cell, AutomationVTUnknown)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	if argument.VARTYPE() != AutomationVTUnknown|AutomationVTByRef {
		t.Fatalf("VARTYPE = %#x, want VT_UNKNOWN|VT_BYREF", argument.VARTYPE())
	}
	if got := binary.LittleEndian.Uint64(unsafe.Slice((*byte)(argument.storage), 8)); got != 0 {
		t.Fatalf("initial IUnknown pointer = %#x, want NULL", got)
	}
	if err := argument.Sync(); err != nil { t.Fatal(err) }
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTUnknown || value.Value != nil {
		t.Fatalf("null IUnknown result = %#v", value)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestNativeAutomationByRefUnsignedAndI1ScalarRoundTrips(t *testing.T) {
	tests := []struct { name string; vt AutomationVARTYPE; initial any; replacement any; write func(unsafe.Pointer, any) }{
		{"I1", AutomationVTI1, int8(-7), int8(-101), func(p unsafe.Pointer, v any) { *(*int8)(p) = v.(int8) }},
		{"UI2", AutomationVTUI2, uint16(17), uint16(65001), func(p unsafe.Pointer, v any) { *(*uint16)(p) = v.(uint16) }},
		{"UI4", AutomationVTUI4, uint32(19), uint32(4000000001), func(p unsafe.Pointer, v any) { *(*uint32)(p) = v.(uint32) }},
		{"UI8", AutomationVTUI8, uint64(23), uint64(0xfedcba9876543210), func(p unsafe.Pointer, v any) { *(*uint64)(p) = v.(uint64) }},
	}
	for _, test := range tests { t.Run(test.name, func(t *testing.T) {
		cell, err := NewAutomationReferenceCell("byref-"+test.name, AutomationValue{VARTYPE:test.vt, Value:test.initial}); if err != nil { t.Fatal(err) }
		descriptor, err := AutomationByRefValue(cell, test.vt); if err != nil { t.Fatal(err) }
		var scope AutomationResourceScope
		argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope); if err != nil { t.Fatalf("build native ByRef: %v", err) }
		test.write(argument.storage, test.replacement)
		if err := argument.Sync(); err != nil { t.Fatalf("Sync: %v", err) }
		got, _, err := cell.Read(); if err != nil { t.Fatal(err) }
		if got.VARTYPE != test.vt || got.Value != test.replacement { t.Fatalf("cell value = %#v, want VARTYPE %#x payload %#v", got, test.vt, test.replacement) }
		if err := scope.Close(); err != nil { t.Fatalf("scope Close: %v", err) }
	}) }
}

func TestNativeAutomationByRefErrorCodeRoundTrip(t *testing.T) {
	code := int32(-2147352571) // DISP_E_TYPEMISMATCH
	unsignedCode := uint32(code)
	cell, err := NewAutomationReferenceCell("byref-error", AutomationValue{VARTYPE:AutomationVTError,Value:code}); if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTError); if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor,&scope); if err != nil { t.Fatalf("build native ByRef: %v",err) }
	binary.LittleEndian.PutUint32(unsafe.Slice((*byte)(argument.storage),4),unsignedCode)
	if err:=argument.Sync(); err!=nil { t.Fatalf("Sync: %v",err) }
	got,_,err:=cell.Read(); if err!=nil { t.Fatal(err) }
	if got.VARTYPE!=AutomationVTError || got.Value!=code { t.Fatalf("error result=%#v want SCODE %#x",got,unsignedCode) }
	if err:=scope.Close(); err!=nil { t.Fatalf("scope Close: %v",err) }
}

func TestNativeAutomationByRefDecimalRoundTripAndLayout(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-decimal", AutomationValue{VARTYPE:AutomationVTDecimal, Value:"-79228162514264337593543950335"})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTDecimal); if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor,&scope); if err != nil { t.Fatalf("build native Decimal ByRef: %v",err) }
	bytes:=unsafe.Slice((*byte)(argument.storage),16)
	if bytes[2]!=0 || bytes[3]!=0x80 { t.Fatalf("DECIMAL scale/sign = %d/%#x",bytes[2],bytes[3]) }
	if binary.LittleEndian.Uint32(bytes[4:8])!=0xffffffff || binary.LittleEndian.Uint64(bytes[8:16])!=0xffffffffffffffff { t.Fatalf("unexpected 96-bit DECIMAL magnitude: %x",bytes) }
	got,err:=argument.readNative(); if err!=nil { t.Fatal(err) }
	if got.VARTYPE!=AutomationVTDecimal || got.Value!="-79228162514264337593543950335" { t.Fatalf("round trip = %#v",got) }
	if err:=scope.Close(); err!=nil { t.Fatalf("scope Close: %v",err) }
}

func TestNativeAutomationByRefDecimalRejectsUnrepresentableScale(t *testing.T) {
	var storage [16]byte
	err:=writeNativeAutomationDecimal(unsafe.Pointer(&storage[0]),"0.00000000000000000000000000001")
	if err==nil { t.Fatal("expected scale overflow error") }
}

func TestNativeAutomationVariantByRefDecimalRoundTrip(t *testing.T) {
	initial:=AutomationValue{VARTYPE:AutomationVTDecimal,Value:"123456789.00001234"}
	cell,err:=NewAutomationReferenceCell("variant-decimal",initial); if err!=nil { t.Fatal(err) }
	descriptor,err:=AutomationByRefValue(cell,AutomationVTVariant); if err!=nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument,err:=BuildNativeAutomationByRefArgument(descriptor,&scope); if err!=nil { t.Fatalf("build VT_VARIANT ByRef: %v",err) }
	layout:=(*nativeVARIANTARGLayout)(argument.storage)
	if layout.vt!=uint16(AutomationVTDecimal) { t.Fatalf("initial nested VARTYPE=%#x",layout.vt) }
	replacement:=AutomationValue{VARTYPE:AutomationVTDecimal,Value:"-79228162514264337593543950335"}
	if err:=argument.writeNative(replacement); err!=nil { t.Fatalf("replace nested DECIMAL: %v",err) }
	got,err:=argument.readNative(); if err!=nil { t.Fatalf("read nested DECIMAL: %v",err) }
	if got.VARTYPE!=AutomationVTDecimal || got.Value!="-79228162514264337593543950335" { t.Fatalf("nested Decimal round trip=%#v",got) }
	if err:=scope.Close(); err!=nil { t.Fatalf("scope Close: %v",err) }
}


func TestNativeAutomationByRefCloseRetriesDispatchRelease(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-close-dispatch", AutomationValue{VARTYPE: AutomationVTDispatch})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTDispatch)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	var invalidObject [2]uintptr
	invalidObjectPointer := unsafe.Pointer(&invalidObject[0])
	pointer := uintptr(invalidObjectPointer)
	defer func() { runtime.KeepAlive(invalidObjectPointer) }()
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(pointer))

	original := releaseNativeAutomationByRefDispatchCall
	defer func() { releaseNativeAutomationByRefDispatchCall = original }()
	releases := 0
	releaseNativeAutomationByRefDispatchCall = func(got uintptr) error {
		if got != pointer { t.Fatalf("Release pointer = %#x, want %#x", got, pointer) }
		releases++
		if releases == 1 { return fmt.Errorf("injected dispatch Release failure") }
		return nil
	}

	if err := scope.Close(); err == nil {
		t.Fatal("scope Close succeeded despite injected IDispatch Release failure")
	}
	if argument.Pointer() == 0 {
		t.Fatal("native ByRef cell was freed after failed IDispatch Release")
	}
	if got := uintptr(binary.LittleEndian.Uint64(storage)); got != pointer {
		t.Fatalf("dispatch pointer after failed Release = %#x, want retained %#x", got, pointer)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if argument.Pointer() != 0 {
		t.Fatal("native ByRef cell remains allocated after successful Release retry")
	}
	if releases != 2 {
		t.Fatalf("IDispatch Release calls = %d, want 2", releases)
	}
}


func TestNativeAutomationByRefBuilderRetainsFailedOwnedSnapshotCleanup(t *testing.T) {
	source := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell(
		"byref-builder-cleanup-retry",
		AutomationValue{VARTYPE: AutomationVTDispatch, Value: source},
	)
	if err != nil {
		t.Fatal(err)
	}
	descriptor, err := AutomationOwnedByRefValue(cell, AutomationVTVariant)
	if err != nil {
		t.Fatal(err)
	}

	// Force native VARIANT construction to reject this non-native dispatch
	// wrapper, then fail the temporary snapshot's Release as a second fault.
	source.failClose = true
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationByRefArgument(descriptor, &scope); err == nil {
		t.Fatal("builder accepted a non-native dispatch wrapper")
	}
	snapshot := source.lastClone
	if snapshot == nil || snapshot.closed != 1 {
		t.Fatalf("snapshot Release attempts = %v, want one failed attempt", snapshot)
	}
	if len(cell.pending) != 1 {
		t.Fatalf("cell retained owners = %d, want one retryable snapshot owner", len(cell.pending))
	}

	snapshot.failClose = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("retry retained snapshot cleanup: %v", err)
	}
	if snapshot.closed != 2 {
		t.Fatalf("snapshot Release attempts after retry = %d, want 2", snapshot.closed)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending owners after retry = %d, want 0", len(cell.pending))
	}
	// The source was configured to make its first snapshot fail too. Only
	// the snapshot cleanup is under test now; allow the adopted source owner
	// to close normally when the cell itself is released.
	source.failClose = false
	if err := cell.Close(); err != nil {
		t.Fatalf("close source cell: %v", err)
	}
	if source.closed != 1 {
		t.Fatalf("source wrapper Release attempts = %d, want 1", source.closed)
	}
}

func TestNativeAutomationByRefBuilderRetainsFailedInitialVariantClear(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-builder-initial-clear-retry", AutomationValue{
		VARTYPE: AutomationVTUI8,
		Value: uint64(42),
	})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTVariant)
	if err != nil { t.Fatal(err) }

	original := variantClearCall
	defer func() { variantClearCall = original }()
	calls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		calls++
		if calls == 1 { return uintptr(uint32(0x80004005)) }
		return original(pointer)
	}

	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationByRefArgument(descriptor, &scope); err == nil {
		t.Fatal("builder accepted unsupported initial VT_UI8 payload")
	}
	if calls != 1 {
		t.Fatalf("initial VariantClear attempts = %d, want 1", calls)
	}
	// The first cleanup failed. The owner must remain in the scope so Close
	// can retry VariantClear before freeing the CoTaskMem allocation.
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if calls != 2 {
		t.Fatalf("VariantClear attempts after scope retry = %d, want 2", calls)
	}
}

func TestNativeAutomationByRefCloseRetainsVARIANTAfterClearPanic(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-close-variant-panic", AutomationValue{VARTYPE: AutomationVTVariant})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	original := variantClearCall
	defer func() { variantClearCall = original }()
	calls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		calls++
		if calls == 1 { panic("injected VariantClear panic") }
		return original(pointer)
	}
	err = argument.Close()
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) { t.Fatalf("Close error %T %v; want callback panic error", err, err) }
	if argument.Pointer() == 0 { t.Fatal("native ByRef storage was freed after VariantClear panic") }
	if err := argument.Close(); err != nil { t.Fatalf("Close retry: %v", err) }
	if argument.Pointer() != 0 { t.Fatal("native ByRef storage remains after successful retry") }
	if calls != 2 { t.Fatalf("VariantClear calls=%d, want 2", calls) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}

func TestNativeAutomationByRefInitializeOutputRetainsSafeArrayAfterDestroyPanic(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-out-array-panic", AutomationValue{VARTYPE: AutomationVTArray|AutomationVTVariant, Value: []AutomationValue{}})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTArray|AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	const pointer = uintptr(0x7a77)
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(pointer))

	original := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = original }()
	calls := 0
	safeArrayDestroyCall = func(got uintptr) uintptr {
		if got != pointer { t.Fatalf("SafeArrayDestroy pointer=%#x, want %#x", got, pointer) }
		calls++
		if calls == 1 { panic("injected SafeArrayDestroy panic") }
		return 0
	}
	err = argument.InitializeOutput()
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) { t.Fatalf("InitializeOutput error %T %v; want callback panic error", err, err) }
	if got := uintptr(binary.LittleEndian.Uint64(storage)); got != pointer {
		t.Fatalf("SAFEARRAY pointer after panic=%#x, want retained %#x", got, pointer)
	}
	if err := argument.InitializeOutput(); err != nil { t.Fatalf("InitializeOutput retry: %v", err) }
	if got := binary.LittleEndian.Uint64(storage); got != 0 { t.Fatalf("SAFEARRAY pointer after retry=%#x, want NULL", got) }
	if calls != 2 { t.Fatalf("SafeArrayDestroy calls=%d, want 2", calls) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationUnknownByRefCloseDisposesPendingAfterWritebackFailure(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-unknown-pending-close", AutomationValue{VARTYPE: AutomationVTUnknown})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTUnknown)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	vtable := [3]uintptr{1, 2, 3}
	object, pointer := newByRefTestNativeCOMObject(&vtable)
	defer func() { runtime.KeepAlive(object) }()
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(pointer))

	originalAddRef, originalRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() { nativeCOMAddRefCall, nativeCOMReleaseCall = originalAddRef, originalRelease }()
	addRefs, releases := 0, 0
	nativeCOMAddRefCall = func(uintptr, uintptr) uintptr { addRefs++; return 2 }
	nativeCOMReleaseCall = func(uintptr, uintptr) { releases++ }

	writebacks := 0
	argument.SetWriteback(func(Variant) error {
		writebacks++
		return fmt.Errorf("injected caller writeback failure")
	})
	if err := argument.Sync(); err == nil {
		t.Fatal("Sync succeeded despite injected caller writeback failure")
	}
	if got := binary.LittleEndian.Uint64(storage); got != 0 {
		t.Fatalf("native IUnknown cell after adoption = %#x, want NULL", got)
	}
	if argument.pendingValue == nil || !argument.pendingCellWritten {
		t.Fatal("decoded IUnknown was not retained after failed writeback")
	}
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	reference, ok := value.Value.(*NativeAutomationUnknownReference)
	if !ok || reference.Pointer() != pointer {
		t.Fatalf("published IUnknown value = %#v", value.Value)
	}
	if addRefs != 1 { t.Fatalf("AddRef calls after failed writeback = %d, want 1", addRefs) }

	if err := argument.Close(); err != nil { t.Fatalf("Close pending IUnknown: %v", err) }
	if reference.Pointer() != 0 {
		t.Fatalf("pending IUnknown pointer after Close = %#x, want NULL", reference.Pointer())
	}
	value, _, err = cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTUnknown || value.Value != nil {
		t.Fatalf("cell after abandoning pending IUnknown = %#v, want NULL VT_UNKNOWN", value)
	}
	if addRefs != 1 || releases != 2 {
		t.Fatalf("AddRef/Release calls = %d/%d, want 1/2", addRefs, releases)
	}
	if writebacks != 1 { t.Fatalf("writeback calls = %d, want 1", writebacks) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationUnknownByRefCloseRetriesPendingReleaseFailure(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-unknown-pending-release-retry", AutomationValue{VARTYPE: AutomationVTUnknown})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTUnknown)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	vtable := [3]uintptr{1, 2, 3}
	object, pointer := newByRefTestNativeCOMObject(&vtable)
	defer func() { runtime.KeepAlive(object) }()
	storage := unsafe.Slice((*byte)(argument.storage), 8)
	binary.LittleEndian.PutUint64(storage, uint64(pointer))

	originalAddRef, originalRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() { nativeCOMAddRefCall, nativeCOMReleaseCall = originalAddRef, originalRelease }()
	addRefs, releases := 0, 0
	nativeCOMAddRefCall = func(uintptr, uintptr) uintptr { addRefs++; return 2 }
	nativeCOMReleaseCall = func(uintptr, uintptr) {
		releases++
		if releases == 2 { panic("injected pending IUnknown Release failure") }
	}

	argument.SetWriteback(func(Variant) error { return fmt.Errorf("injected caller writeback failure") })
	if err := argument.Sync(); err == nil { t.Fatal("Sync succeeded despite injected writeback failure") }
	if argument.pendingValue == nil || !argument.pendingCellWritten { t.Fatal("pending IUnknown was not retained") }

	if err := argument.Close(); err == nil { t.Fatal("Close succeeded despite injected pending Release panic") }
	if argument.pendingValue == nil { t.Fatal("pending IUnknown was discarded after failed Release") }
	pending, ok := argument.pendingValue.Value.(*NativeAutomationUnknownReference)
	if !ok || pending.Pointer() != pointer { t.Fatalf("pending IUnknown after failed Release = %#v", argument.pendingValue.Value) }
	if argument.Pointer() == 0 { t.Fatal("native ByRef storage was freed while pending Release failed") }
	if argument.pendingCellWritten { t.Fatal("shared cell was not reset before pending Release retry") }
	if releases != 2 { t.Fatalf("Release calls after failed pending cleanup = %d, want 2 (cell clone plus failed pending wrapper)", releases) }

	if err := scope.Close(); err != nil { t.Fatalf("scope Close retry: %v", err) }
	if argument.pendingValue != nil { t.Fatal("pending IUnknown retained after successful Release retry") }
	if pending.Pointer() != 0 { t.Fatalf("pending IUnknown pointer after retry = %#x, want NULL", pending.Pointer()) }
	if argument.Pointer() != 0 { t.Fatal("native ByRef storage remains allocated after successful retry") }
	if addRefs != 1 { t.Fatalf("AddRef calls = %d, want 1", addRefs) }
	if releases != 3 { t.Fatalf("Release calls = %d, want 3 (cell clone, failed pending, retry)", releases) }
}


type countingByRefTestReference struct {
	value  Variant
	reads  int
	writes int
}

func (r *countingByRefTestReference) Identity() string { return "counting-byref-test-reference" }

func (r *countingByRefTestReference) Read() (AutomationValue, uint64, error) {
	r.reads++
	return AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)}, 0, nil
}

func (r *countingByRefTestReference) Write(AutomationValue) error {
	r.writes++
	return nil
}

func TestNativeAutomationByRefPreflightsDescriptorBeforeReadingCaller(t *testing.T) {
	tests := []struct {
		name string
		descriptor func(AutomationReference) AutomationValue
	}{
		{
			name: "missing VT_BYREF",
			descriptor: func(reference AutomationReference) AutomationValue {
				return AutomationValue{VARTYPE: AutomationVTI4, Reference: reference}
			},
		},
		{
			name: "unsupported typed array",
			descriptor: func(reference AutomationReference) AutomationValue {
				return AutomationValue{VARTYPE: AutomationVTArray | AutomationVTI4 | AutomationVTByRef, Reference: reference}
			},
		},
		{
			name: "payload stored outside reference cell",
			descriptor: func(reference AutomationReference) AutomationValue {
				return AutomationValue{VARTYPE: AutomationVTI4 | AutomationVTByRef, Value: int32(7), Reference: reference}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reference := &countingByRefTestReference{value: Long(7)}
			var scope AutomationResourceScope
			_, err := BuildNativeAutomationByRefArgument(test.descriptor(reference), &scope)
			if err == nil {
				t.Fatal("invalid descriptor was accepted")
			}
			if reference.reads != 0 {
				t.Fatalf("caller reference read %d times before descriptor rejection, want 0", reference.reads)
			}
			if err := scope.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}


func TestNativeAutomationDecimalByRefInitializeOutputClearsFullStructure(t *testing.T) {
	cell, err := NewAutomationReferenceCell(
		"byref-decimal-output",
		AutomationValue{VARTYPE: AutomationVTDecimal, Value: "17.25"},
	)
	if err != nil {
		t.Fatal(err)
	}
	descriptor, err := AutomationByRefValue(cell, AutomationVTDecimal)
	if err != nil {
		t.Fatal(err)
	}
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgumentUninitialized(descriptor, &scope)
	if err != nil {
		t.Fatal(err)
	}
	storage := unsafe.Slice((*byte)(argument.storage), 16)
	for i := range storage {
		storage[i] = 0xa5
	}
	if err := argument.InitializeOutput(); err != nil {
		t.Fatalf("InitializeOutput: %v", err)
	}
	for i, value := range storage {
		if value != 0 {
			t.Fatalf("DECIMAL byte %d = %#x after InitializeOutput, want zero", i, value)
		}
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close: %v", err)
	}
}


func TestNativeAutomationByRefSyncContainsDirectWritebackPanic(t *testing.T) {
	cell, err := NewAutomationReferenceCell("direct-native-writeback-panic", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTI4)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	if err := argument.writeNative(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)}); err != nil { t.Fatal(err) }
	argument.SetWriteback(func(Variant) error { panic("direct writeback exploded") })
	err = argument.Sync()
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "NativeAutomationByRef.Writeback" {
		t.Fatalf("Sync error = %T %v, want contained direct writeback panic", err, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}

func TestNativeAutomationByRefCoordinatorContainsDirectWritebackPanic(t *testing.T) {
	cell, err := NewAutomationReferenceCell("coordinator-native-writeback-panic", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTI4)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	if err := argument.writeNative(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)}); err != nil { t.Fatal(err) }
	argument.SetWriteback(func(Variant) error { panic("coordinator writeback exploded") })
	parameters := &NativeAutomationDispatchParameters{scope: &scope, byReferences: []*NativeAutomationByRefArgument{argument}}
	err = parameters.SyncByReferences()
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "NativeAutomationByRef.Writeback" {
		t.Fatalf("SyncByReferences error = %T %v, want contained direct writeback panic", err, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeAutomationVariantByRefReplacementPreservesOriginalOnMarshalFailure(t *testing.T) {
	cell, err := NewAutomationReferenceCell("variant-byref-transactional-marshal", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(41),
	})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }
	defer func() {
		if err := scope.Close(); err != nil { t.Errorf("scope Close: %v", err) }
	}()

	layout := (*nativeVARIANTARGLayout)(argument.storage)
	before := *layout
	if err := argument.writeNative(AutomationValue{VARTYPE: AutomationVTDate, Value: time.Time{}}); err == nil {
		t.Fatal("writeNative accepted an out-of-range zero time")
	}
	if *layout != before {
		t.Fatalf("original VARIANT changed after replacement marshal failure: got %#v, want %#v", *layout, before)
	}
}

func TestNativeAutomationVariantByRefReplacementRetainsTemporaryWhenOriginalClearFails(t *testing.T) {
	cell, err := NewAutomationReferenceCell("variant-byref-transactional-clear", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(41),
	})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	originalClear := variantClearCall
	defer func() { variantClearCall = originalClear }()
	target := argument.storage
	calls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		calls++
		if pointer == target && calls == 1 {
			return uintptr(uint32(0x8002000d)) // DISP_E_TYPEMISMATCH
		}
		layout := (*nativeVARIANTARGLayout)(pointer)
		*layout = nativeVARIANTARGLayout{}
		return 0
	}

	original := *(*nativeVARIANTARGLayout)(argument.storage)
	err = argument.writeNative(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)})
	if err == nil {
		t.Fatal("writeNative succeeded despite failed VariantClear of original cell")
	}
	if got := *(*nativeVARIANTARGLayout)(argument.storage); got != original {
		t.Fatalf("original VARIANT changed after clear failure: got %#v, want %#v", got, original)
	}
	if scope.Status().OwnedResources != 2 {
		t.Fatalf("scope owns %d resources after failed replacement, want original cell and staged replacement", scope.Status().OwnedResources)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after retained replacement: %v", err)
	}
	if argument.Pointer() != 0 {
		t.Fatal("ByRef storage remains allocated after successful cleanup")
	}
	if calls != 3 {
		t.Fatalf("VariantClear calls=%d, want 3 (failed original, staged replacement, original cleanup)", calls)
	}
}


func TestNativeAutomationByRefBuilderRejectsScopeClosingBeforeAllocation(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-builder-closing-scope", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(7),
	})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTI4)
	if err != nil { t.Fatal(err) }

	var scope AutomationResourceScope
	releaseUse, err := scope.BeginUse()
	if err != nil { t.Fatal(err) }
	closed := make(chan error, 1)
	go func() { closed <- scope.Close() }()

	deadline := time.Now().Add(2 * time.Second)
	for !scope.Status().CloseRequested {
		if time.Now().After(deadline) { releaseUse(); t.Fatal("scope Close did not request closure") }
		runtime.Gosched()
	}
	if argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope); err == nil {
		if argument != nil { _ = argument.Close() }
		releaseUse()
		t.Fatal("ByRef builder accepted a scope after Close had started")
	}
	releaseUse()
	if err := <-closed; err != nil { t.Fatalf("scope Close: %v", err) }
	if status := scope.Status(); !status.CleanupComplete {
		t.Fatalf("scope not clean after rejected construction: %#v", status)
	}
}


func TestNativeAutomationByRefSyncReleasesOperationBeforeScopeLease(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-sync-close-order", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTI4)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	entered := make(chan struct{})
	resume := make(chan struct{})
	argument.SetWriteback(func(Variant) error {
		close(entered)
		<-resume
		return nil
	})
	syncDone := make(chan error, 1)
	go func() { syncDone <- argument.Sync() }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Sync did not enter writeback callback")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	deadline := time.Now().Add(2 * time.Second)
	for !scope.Status().CloseRequested {
		if time.Now().After(deadline) {
			close(resume)
			t.Fatal("scope Close did not request closure")
		}
		runtime.Gosched()
	}
	close(resume)
	if err := <-syncDone; err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if err := <-closeDone; err != nil {
		t.Fatalf("scope Close after Sync released its lease: %v", err)
	}
	if argument.Pointer() != 0 {
		t.Fatal("native ByRef storage remains after scope Close")
	}
	if status := scope.Status(); !status.CleanupComplete {
		t.Fatalf("scope cleanup incomplete: %#v", status)
	}
}


func TestNativeAutomationByRefOperationsRejectClosingScope(t *testing.T) {
	cell, err := NewAutomationReferenceCell("byref-operations-closing-scope", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(9),
	})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTI4)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil { t.Fatal(err) }

	releaseUse, err := scope.BeginUse()
	if err != nil { t.Fatal(err) }
	closed := make(chan error, 1)
	go func() { closed <- scope.Close() }()
	deadline := time.Now().Add(2 * time.Second)
	for !scope.Status().CloseRequested {
		if time.Now().After(deadline) {
			releaseUse()
			t.Fatal("scope Close did not request closure")
		}
		runtime.Gosched()
	}
	if err := argument.Sync(); err == nil {
		releaseUse()
		t.Fatal("Sync succeeded after scope Close was requested")
	}
	if err := argument.InitializeOutput(); err == nil {
		releaseUse()
		t.Fatal("InitializeOutput succeeded after scope Close was requested")
	}
	releaseUse()
	if err := <-closed; err != nil { t.Fatalf("scope Close: %v", err) }
	if argument.Pointer() != 0 { t.Fatal("native ByRef pointer remains after scope close") }
}

type sequencedOwnedByRefSnapshotReference struct {
	reads      int
	closeCalls int
	partial    AutomationValue
	readErr    error
}

func (*sequencedOwnedByRefSnapshotReference) Identity() string { return "sequenced-owned-byref-snapshot" }
func (reference *sequencedOwnedByRefSnapshotReference) Read() (AutomationValue, uint64, error) {
	reference.reads++
	if reference.reads == 1 {
		return AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)}, 1, nil
	}
	return reference.partial, uint64(reference.reads), reference.readErr
}
func (*sequencedOwnedByRefSnapshotReference) Write(AutomationValue) error { return nil }
func (*sequencedOwnedByRefSnapshotReference) ownsAutomationReferenceSnapshots() {}
func (reference *sequencedOwnedByRefSnapshotReference) closeSnapshot(value AutomationValue) error {
	reference.closeCalls++
	return CloseOwnedAutomationValue(value)
}

func TestBuildNativeAutomationByRefArgumentReleasesSnapshotReturnedWithReadError(t *testing.T) {
	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	partial := &partialAutomationCloneRetryObject{name: "NativePartialSnapshot", state: state}
	readErr := errors.New("native ByRef snapshot read failed after acquiring a reference")
	reference := &sequencedOwnedByRefSnapshotReference{
		partial: AutomationValue{VARTYPE: AutomationVTUnknown, Value: partial},
		readErr: readErr,
	}
	descriptor := AutomationValue{VARTYPE: AutomationVTVariant | AutomationVTByRef, Reference: reference}
	var scope AutomationResourceScope
	_, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if !errors.Is(err, readErr) {
		t.Fatalf("BuildNativeAutomationByRefArgument error = %v, want read error", err)
	}
	if reference.reads != 2 {
		t.Fatalf("reference Read calls = %d, want validation plus native snapshot", reference.reads)
	}
	if reference.closeCalls != 2 {
		t.Fatalf("snapshot cleanup calls = %d, want 2 (validation and failed native read)", reference.closeCalls)
	}
	if state.calls["NativePartialSnapshot"] != 1 {
		t.Fatalf("partial native snapshot Close calls = %d, want 1", state.calls["NativePartialSnapshot"])
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close: %v", err)
	}
}
