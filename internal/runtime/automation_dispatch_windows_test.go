//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestNativeDISPPARAMSABISizeAndOffsets(t *testing.T) {
	if got := NativeAutomationDISPPARAMSSize(); got != 24 {
		t.Fatalf("DISPPARAMS size = %d, want 24", got)
	}
	if got := unsafe.Offsetof(nativeDISPPARAMSLayout{}.rgdispidNamedArgs); got != 8 {
		t.Fatalf("named DISPID pointer offset = %d, want 8", got)
	}
	if got := unsafe.Offsetof(nativeDISPPARAMSLayout{}.cArgs); got != 16 {
		t.Fatalf("cArgs offset = %d, want 16", got)
	}
	if got := unsafe.Offsetof(nativeDISPPARAMSLayout{}.cNamedArgs); got != 20 {
		t.Fatalf("cNamedArgs offset = %d, want 20", got)
	}
}

func TestBuildNativeDISPPARAMSUsesCOMArgumentOrderAndNamedIDs(t *testing.T) {
	call := AutomationInvokeCall{
		Parameters: AutomationDispatchParameters{
			Arguments: []DispatchArgument{
				{Name: "value", Value: Long(9)},
				{Name: "named", Value: String("named-value")},
				{Name: "optional", Missing: true},
			},
			NamedDISPIDs: []int32{-3, 17},
		},
	}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil {
		t.Fatal(err)
	}
	if native.layout.cArgs != 3 || native.layout.cNamedArgs != 2 {
		t.Fatalf("counts = (%d, %d)", native.layout.cArgs, native.layout.cNamedArgs)
	}
	if native.layout.rgvarg != native.arguments.Pointer() {
		t.Fatal("rgvarg pointer does not reference contiguous argument buffer")
	}
	if native.layout.rgdispidNamedArgs == 0 {
		t.Fatal("named DISPID pointer is NULL")
	}
	if native.namedDISPIDs[0] != -3 || native.namedDISPIDs[1] != 17 {
		t.Fatalf("named DISPIDs = %v", native.namedDISPIDs)
	}
	if native.arguments.layouts[0].vt != uint16(AutomationVTI4) || native.arguments.layouts[1].vt != uint16(AutomationVTBSTR) || native.arguments.layouts[2].vt != uint16(AutomationVTError) {
		t.Fatalf("unexpected rgvarg VARTYPE order: %#v", native.arguments.layouts)
	}
	if native.arguments.layouts[2].unionBytes()[0] == 0 {
		t.Fatal("Missing argument was not encoded as VT_ERROR")
	}
	if native.Pointer() == 0 {
		t.Fatal("DISPPARAMS pointer is NULL")
	}
	native.KeepAlive()
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestBuildNativeDISPPARAMSRejectsByRefUntilNativeCellSupport(t *testing.T) {
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{Name: "ref", ByReference: true, Value: Long(1)}},
	}}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationDispatchParameters(call, &scope); err == nil {
		t.Fatal("native DISPPARAMS unexpectedly accepted unimplemented ByRef argument")
	}
}

func TestBuildNativeDISPPARAMSRejectsNamedCountMismatch(t *testing.T) {
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments:    []DispatchArgument{{Value: Long(1)}},
		NamedDISPIDs: []int32{1, 2},
	}}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationDispatchParameters(call, &scope); err == nil {
		t.Fatal("named DISPID count mismatch unexpectedly accepted")
	}
}


type nativeDispatchByRefTestReference struct { value Variant; writes int; failWrites int }
func (reference *nativeDispatchByRefTestReference) Read() (Variant, error) { return reference.value.Clone(), nil }
func (reference *nativeDispatchByRefTestReference) Write(value Variant) error {
	reference.writes++
	if reference.failWrites > 0 { reference.failWrites--; return fmt.Errorf("transient caller writeback failure") }
	reference.value = value.Clone()
	return nil
}
func (reference *nativeDispatchByRefTestReference) DispatchReferenceIdentity() any { return "native-dispatch-byref-test" }

func TestBuildNativeDISPPARAMSVariantByRefAndWriteback(t *testing.T) {
	reference := &nativeDispatchByRefTestReference{value: Long(1)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "value", Value: Long(1), ByReference: true,
			Reference: reference, AutomationType: AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	layout := &native.arguments.layouts[0]
	if layout.vt != uint16(AutomationVTVariant|AutomationVTByRef) {
		t.Fatalf("argument VARTYPE = %#x, want VT_VARIANT|VT_BYREF", layout.vt)
	}
	pointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
	if pointer == 0 { t.Fatal("ByRef VARIANT pointer is NULL") }
	cell := (*nativeVARIANTARGLayout)(unsafe.Pointer(pointer))
	if cell.vt != uint16(AutomationVTI4) { t.Fatalf("initial pointed VARIANT VARTYPE = %#x, want VT_I4", cell.vt) }
	if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "COM updated"}, cell); err != nil { t.Fatal(err) }
	if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
	if got, err := reference.value.Text(); err != nil || got != "COM updated" {
		t.Fatalf("caller reference = %q, err=%v", got, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestBuildNativeDISPPARAMSBSTRByRefAndWriteback(t *testing.T) {
	reference := &nativeDispatchByRefTestReference{value: String("before")}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "text", Value: String("before"), ByReference: true,
			Reference: reference, AutomationType: AutomationVTBSTR,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	layout := &native.arguments.layouts[0]
	if layout.vt != uint16(AutomationVTBSTR|AutomationVTByRef) {
		t.Fatalf("argument VARTYPE = %#x, want VT_BSTR|VT_BYREF", layout.vt)
	}
	cellPointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
	if cellPointer == 0 { t.Fatal("BSTR* cell pointer is NULL") }
	storage := unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)), 8)
	oldPointer := uintptr(binary.LittleEndian.Uint64(storage))
	procSysFreeString.Call(oldPointer)
	replacement, err := AllocNativeAutomationBSTR(NewAutomationBSTR("after\x00"))
	if err != nil { t.Fatal(err) }
	newPointer, err := replacement.TransferToVariant()
	if err != nil { t.Fatal(err) }
	binary.LittleEndian.PutUint64(storage, uint64(newPointer))
	if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
	got, err := reference.value.Text()
	if err != nil || got != "after\x00" {
		t.Fatalf("caller reference = %q, err=%v", got, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestBuildNativeDISPPARAMSNullDispatchByRefAndWriteback(t *testing.T) {
	reference := &nativeDispatchByRefTestReference{value: Nothing()}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "object", Value: Nothing(), ByReference: true,
			Reference: reference, AutomationType: AutomationVTDispatch,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	layout := &native.arguments.layouts[0]
	if layout.vt != uint16(AutomationVTDispatch|AutomationVTByRef) {
		t.Fatalf("argument VARTYPE = %#x, want VT_DISPATCH|VT_BYREF", layout.vt)
	}
	cellPointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
	if cellPointer == 0 { t.Fatal("IDispatch* cell pointer is NULL") }
	if got := binary.LittleEndian.Uint64(unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)), 8)); got != 0 {
		t.Fatalf("initial IDispatch pointer = %#x, want NULL", got)
	}
	if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
	if reference.value.Kind() != NothingKind {
		t.Fatalf("caller object reference kind = %v, want Nothing", reference.value.Kind())
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestBuildNativeDISPPARAMSSafeArrayByRefAndWriteback(t *testing.T) {
	initial, err := ArrayWithBounds([]ArrayBound{{Lower:1, Upper:2}}, Empty())
	if err != nil { t.Fatal(err) }
	if err := initial.SetArrayAt([]int64{1}, Long(10)); err != nil { t.Fatal(err) }
	reference := &nativeDispatchByRefTestReference{value:initial}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name:"items", Value:initial, ByReference:true,
			Reference:reference, AutomationType:AutomationVTArray|AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	layout := &native.arguments.layouts[0]
	wantType := uint16(AutomationVTArray|AutomationVTVariant|AutomationVTByRef)
	if layout.vt != wantType { t.Fatalf("argument VARTYPE = %#x, want %#x", layout.vt, wantType) }
	cellPointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
	if cellPointer == 0 { t.Fatal("SAFEARRAY** cell pointer is NULL") }
	arrayPointer := uintptr(binary.LittleEndian.Uint64(unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)),8)))
	if arrayPointer == 0 { t.Fatal("initial SAFEARRAY pointer is NULL") }
	hr, _, _ := procSafeArrayDestroy.Call(arrayPointer)
	if int32(uint32(hr)) < 0 { t.Fatalf("destroy initial SAFEARRAY: HRESULT %#x", uint32(hr)) }
	var replacementScope AutomationResourceScope
	replacementValue := AutomationValue{
		VARTYPE:AutomationVTArray|AutomationVTVariant,
		Value:[]AutomationValue{{VARTYPE:AutomationVTI4,Value:int32(77)}},
		Bounds:[]ArrayBound{{Lower:-4,Upper:-4}},
	}
	replacement, err := BuildNativeAutomationSafeArray(replacementValue,&replacementScope)
	if err != nil { t.Fatal(err) }
	newPointer, err := replacement.TransferToVariant()
	if err != nil { t.Fatal(err) }
	binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)),8),uint64(newPointer))
	if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
	if reference.value.Kind()!=ArrayKind { t.Fatalf("caller value kind = %v, want Array",reference.value.Kind()) }
	if bounds,err:=reference.value.ArrayBounds();err!=nil||len(bounds)!=1||bounds[0]!=(ArrayBound{Lower:-4,Upper:-4}) { t.Fatalf("caller array bounds = %#v, err=%v",bounds,err) }
	if item,err:=reference.value.ArrayAt([]int64{-4});err!=nil { t.Fatal(err) } else if got,_:=item.Int64();got!=77 { t.Fatalf("caller array element = %d, want 77",got) }
	if err := native.SyncByReferences(); err != nil { t.Fatalf("second Sync: %v",err) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestBuildNativeDISPPARAMSOutByRefDoesNotReadCallerValue(t *testing.T) {
    reference := &nativeDispatchByRefTestReference{value:Long(9876)}
    call := AutomationInvokeCall{Parameters:AutomationDispatchParameters{
        Arguments:[]DispatchArgument{{
            Name:"result",
            Value:Empty(),
            ByReference:true,
            Reference:reference,
            Direction:"out",
            AutomationType:AutomationVTI4,
        }},
    }}
    var scope AutomationResourceScope
    native, err := BuildNativeAutomationDispatchParameters(call, &scope)
    if err != nil { t.Fatal(err) }
    layout := &native.arguments.layouts[0]
    if layout.vt != uint16(AutomationVTI4|AutomationVTByRef) {
        t.Fatalf("argument VARTYPE = %#x", layout.vt)
    }
    cellPointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
    if cellPointer == 0 { t.Fatal("out ByRef cell pointer is NULL") }
    cell := unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)), 8)
    if got := int32(binary.LittleEndian.Uint32(cell)); got != 0 {
        t.Fatalf("[out] cell was initialized from stale caller value: %d", got)
    }
    binary.LittleEndian.PutUint32(cell, 42)
    if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
    if got, err := reference.value.Int64(); err != nil || got != 42 {
        t.Fatalf("caller value after [out] writeback = %d, err=%v", got, err)
    }
    if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestBuildNativeDISPPARAMSSharedByRefUsesInputValueWhenOutComesFirst(t *testing.T) {
    reference := &nativeDispatchByRefTestReference{value:Long(1234)}
    call := AutomationInvokeCall{Parameters:AutomationDispatchParameters{
        Arguments:[]DispatchArgument{
            {Name:"output", Value:Empty(), ByReference:true, Reference:reference, Direction:"out", AutomationType:AutomationVTI4},
            {Name:"inputOutput", Value:Long(1234), ByReference:true, Reference:reference, Direction:"inout", AutomationType:AutomationVTI4},
        },
    }}
    var scope AutomationResourceScope
    native, err := BuildNativeAutomationDispatchParameters(call, &scope)
    if err != nil { t.Fatal(err) }
    first := &native.arguments.layouts[0]
    second := &native.arguments.layouts[1]
    firstCell := uintptr(binary.LittleEndian.Uint64(first.unionBytes()))
    secondCell := uintptr(binary.LittleEndian.Uint64(second.unionBytes()))
    if firstCell == 0 || firstCell != secondCell {
        t.Fatalf("aliased ByRef cells = %#x and %#x, want same non-NULL cell", firstCell, secondCell)
    }
    if got := int32(binary.LittleEndian.Uint32(unsafe.Slice((*byte)(unsafe.Pointer(firstCell)), 8))); got != 1234 {
        t.Fatalf("shared cell initial value = %d, want input value 1234", got)
    }
    if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestBuildNativeDISPPARAMSOutBSTRStartsWithNullPointer(t *testing.T) {
    reference := &nativeDispatchByRefTestReference{value:String("stale caller text")}
    call := AutomationInvokeCall{Parameters:AutomationDispatchParameters{
        Arguments:[]DispatchArgument{{
            Name:"text",
            Value:Empty(),
            ByReference:true,
            Reference:reference,
            Direction:"out",
            AutomationType:AutomationVTBSTR,
        }},
    }}
    var scope AutomationResourceScope
    native, err := BuildNativeAutomationDispatchParameters(call, &scope)
    if err != nil { t.Fatal(err) }
    layout := &native.arguments.layouts[0]
    cellPointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
    if cellPointer == 0 { t.Fatal("BSTR* cell pointer is NULL") }
    cell := unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)), 8)
    if got := binary.LittleEndian.Uint64(cell); got != 0 {
        t.Fatalf("pure [out] BSTR cell starts at %#x, want NULL", got)
    }
    replacement, err := AllocNativeAutomationBSTR(NewAutomationBSTR("COM output"))
    if err != nil { t.Fatal(err) }
    replacementPointer, err := replacement.TransferToVariant()
    if err != nil { t.Fatal(err) }
    binary.LittleEndian.PutUint64(cell, uint64(replacementPointer))
    if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
    if got, err := reference.value.Text(); err != nil || got != "COM output" {
        t.Fatalf("caller BSTR = %q, err=%v", got, err)
    }
    if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestBuildNativeDISPPARAMSPureOutSafeArrayStartsNullWithoutReadingCaller(t *testing.T) {
    // Deliberately give the caller a different type: a pure [out] slot must
    // not inspect or attempt to marshal this stale value.
    reference := &nativeDispatchByRefTestReference{value:String("stale caller value")}
    call := AutomationInvokeCall{Parameters:AutomationDispatchParameters{
        Arguments:[]DispatchArgument{{
            Name:"items",
            Value:Empty(),
            ByReference:true,
            Reference:reference,
            Direction:"out",
            AutomationType:AutomationVTArray|AutomationVTVariant,
        }},
    }}
    var scope AutomationResourceScope
    native, err := BuildNativeAutomationDispatchParameters(call, &scope)
    if err != nil { t.Fatal(err) }
    layout := &native.arguments.layouts[0]
    if layout.vt != uint16(AutomationVTArray|AutomationVTVariant|AutomationVTByRef) {
        t.Fatalf("argument VARTYPE = %#x", layout.vt)
    }
    cellPointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
    if cellPointer == 0 { t.Fatal("SAFEARRAY** cell pointer is NULL") }
    if got := binary.LittleEndian.Uint64(unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)),8)); got != 0 {
        t.Fatalf("pure [out] SAFEARRAY pointer = %#x, want NULL", got)
    }
    if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestBuildNativeDISPPARAMSPureOutSafeArrayNullWritesUnallocatedArray(t *testing.T) {
	reference := &nativeDispatchByRefTestReference{value: String("stale caller value")}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "items", Value: Empty(), ByReference: true, Reference: reference,
			Direction: "out", AutomationType: AutomationVTArray | AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
	if reference.value.Kind() != ArrayKind {
		t.Fatalf("caller value kind = %v, want Array", reference.value.Kind())
	}
	bounds, err := reference.value.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 0 {
		t.Fatalf("null SAFEARRAY output bounds = %#v, want unallocated array with no bounds", bounds)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


type nativeFailingDispatchByRefTestReference struct {
	value Variant
	fail bool
	writes int
}

func (reference *nativeFailingDispatchByRefTestReference) Read() (Variant, error) {
	return reference.value.Clone(), nil
}
func (reference *nativeFailingDispatchByRefTestReference) Write(value Variant) error {
	reference.writes++
	if reference.fail {
		return fmt.Errorf("fixture caller write rejected")
	}
	reference.value = value.Clone()
	return nil
}
func (reference *nativeFailingDispatchByRefTestReference) DispatchReferenceIdentity() any {
	return reference
}

func TestNativeDISPPARAMSByRefSyncContinuesAfterCallerWriteFailure(t *testing.T) {
	first := &nativeFailingDispatchByRefTestReference{value: Long(1), fail: true}
	second := &nativeFailingDispatchByRefTestReference{value: Long(2)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{
			{Name: "first", Value: Long(1), ByReference: true, Reference: first, AutomationType: AutomationVTVariant},
			{Name: "second", Value: Long(2), ByReference: true, Reference: second, AutomationType: AutomationVTVariant},
		},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil {
		t.Fatal(err)
	}
	for index, replacement := range []AutomationValue{
		{VARTYPE: AutomationVTI4, Value: int32(11)},
		{VARTYPE: AutomationVTI4, Value: int32(22)},
	} {
		layout := &native.arguments.layouts[index]
		pointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
		if pointer == 0 {
			t.Fatalf("ByRef VARIANT pointer %d is NULL", index)
		}
		if err := populateNativeAutomationVariantArg(replacement, (*nativeVARIANTARGLayout)(unsafe.Pointer(pointer))); err != nil {
			t.Fatalf("populate native ByRef argument %d: %v", index, err)
		}
	}
	if err := native.SyncByReferences(); err == nil {
		t.Fatal("SyncByReferences unexpectedly succeeded despite first caller write failure")
	}
	if got, _ := first.value.Int64(); got != 1 {
		t.Fatalf("first caller value = %d, want unchanged 1 after rejected write", got)
	}
	if got, _ := second.value.Int64(); got != 22 {
		t.Fatalf("second caller value = %d, want synchronized 22 despite earlier write failure", got)
	}
	if first.writes != 1 || second.writes != 1 {
		t.Fatalf("caller write attempts = (%d, %d), want (1, 1)", first.writes, second.writes)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestBuildNativeDISPPARAMSRejectsAliasedByRefTypeMismatch(t *testing.T) {
	reference := &nativeDispatchByRefTestReference{value: Long(123)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{
			{
				Name: "number", Value: Long(123), ByReference: true,
				Reference: reference, AutomationType: AutomationVTI4,
			},
			{
				Name: "text", Value: String("123"), ByReference: true,
				Reference: reference, AutomationType: AutomationVTBSTR,
			},
		},
	}}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationDispatchParameters(call, &scope); err == nil {
		t.Fatal("aliased ByRef arguments with incompatible native VARTYPEs were accepted")
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("close partially built parameter scope: %v", err)
	}
}


type nativeDispatchPartialSyncReference struct {
	value Variant
	identity string
	writes int
	failuresRemaining int
}

func (reference *nativeDispatchPartialSyncReference) Read() (Variant, error) {
	return reference.value.Clone(), nil
}

func (reference *nativeDispatchPartialSyncReference) Write(value Variant) error {
	reference.writes++
	if reference.failuresRemaining > 0 {
		reference.failuresRemaining--
		return fmt.Errorf("injected caller writeback failure")
	}
	reference.value = value.Clone()
	return nil
}

func (reference *nativeDispatchPartialSyncReference) DispatchReferenceIdentity() any {
	return reference.identity
}

func TestNativeDISPPARAMSSyncRetriesOnlyFailedByRefReference(t *testing.T) {
	first := &nativeDispatchPartialSyncReference{
		value: Long(1), identity: "first",
	}
	second := &nativeDispatchPartialSyncReference{
		value: Long(2), identity: "second", failuresRemaining: 1,
	}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{
			{Name: "first", Value: Long(1), ByReference: true, Reference: first, AutomationType: AutomationVTVariant},
			{Name: "second", Value: Long(2), ByReference: true, Reference: second, AutomationType: AutomationVTVariant},
		},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []int32{11, 22} {
		pointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[i].unionBytes()))
		if pointer == 0 {
			t.Fatalf("ByRef VARIANT pointer %d is NULL", i)
		}
		if err := populateNativeAutomationVariantArg(
			AutomationValue{VARTYPE: AutomationVTI4, Value: value},
			(*nativeVARIANTARGLayout)(unsafe.Pointer(pointer)),
		); err != nil {
			t.Fatalf("populate ByRef argument %d: %v", i, err)
		}
	}
	if err := native.SyncByReferences(); err == nil {
		t.Fatal("first synchronization unexpectedly succeeded despite injected second writeback failure")
	}
	if first.writes != 1 || second.writes != 1 {
		t.Fatalf("first pass write attempts = (%d, %d), want (1, 1)", first.writes, second.writes)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first caller value = %d, want 11", got)
	}
	if got, _ := second.value.Int64(); got != 2 {
		t.Fatalf("second caller value after failed writeback = %d, want original 2", got)
	}
	if err := native.SyncByReferences(); err != nil {
		t.Fatalf("retry synchronization: %v", err)
	}
	if first.writes != 1 {
		t.Fatalf("already committed first reference was written %d times, want 1", first.writes)
	}
	if second.writes != 2 {
		t.Fatalf("failed second reference write attempts = %d, want 2", second.writes)
	}
	if got, _ := second.value.Int64(); got != 22 {
		t.Fatalf("second caller value after retry = %d, want 22", got)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("close ByRef scope: %v", err)
	}
}


type nativeDispatchComparableByRefReference struct {
	value Variant
	reads int
	writes int
}

func (reference *nativeDispatchComparableByRefReference) Read() (Variant, error) {
	reference.reads++
	return reference.value.Clone(), nil
}

func (reference *nativeDispatchComparableByRefReference) Write(value Variant) error {
	reference.writes++
	reference.value = value.Clone()
	return nil
}

func TestBuildNativeDISPPARAMSUsesComparableReferenceAsAliasIdentity(t *testing.T) {
	reference := &nativeDispatchComparableByRefReference{value: Long(1234)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{
			{Name: "output", Value: Empty(), ByReference: true, Reference: reference, Direction: "out", AutomationType: AutomationVTVariant},
			{Name: "inputOutput", Value: Long(1234), ByReference: true, Reference: reference, Direction: "inout", AutomationType: AutomationVTVariant},
		},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil {
		t.Fatal(err)
	}
	firstPointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[0].unionBytes()))
	secondPointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[1].unionBytes()))
	if firstPointer == 0 || firstPointer != secondPointer {
		t.Fatalf("aliased native ByRef pointers = %#x and %#x, want same non-NULL pointer", firstPointer, secondPointer)
	}
	if reference.reads != 1 {
		t.Fatalf("caller reference read count = %d, want exactly 1 snapshot", reference.reads)
	}
	cell := (*nativeVARIANTARGLayout)(unsafe.Pointer(firstPointer))
	if cell.vt != uint16(AutomationVTI4) || int32(binary.LittleEndian.Uint32(cell.unionBytes())) != 1234 {
		t.Fatalf("shared cell initial state = (VARTYPE %#x, value %d), want (VT_I4, 1234)", cell.vt, int32(binary.LittleEndian.Uint32(cell.unionBytes())))
	}
	if err := populateNativeAutomationVariantArg(
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(4321)},
		cell,
	); err != nil {
		t.Fatal(err)
	}
	if err := native.SyncByReferences(); err != nil {
		t.Fatal(err)
	}
	if reference.writes != 1 {
		t.Fatalf("aliased caller write count = %d, want exactly 1", reference.writes)
	}
	if got, err := reference.value.Int64(); err != nil || got != 4321 {
		t.Fatalf("aliased caller value = %d, err=%v; want 4321", got, err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("close native ByRef scope: %v", err)
	}
}


func TestBuildNativeDISPPARAMSPureInByRefDoesNotWriteBack(t *testing.T) {
	reference := &nativeDispatchComparableByRefReference{value: Long(10)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "input", Value: Long(10), ByReference: true,
			Reference: reference, Direction: "in", AutomationType: AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	pointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[0].unionBytes()))
	cell := (*nativeVARIANTARGLayout)(unsafe.Pointer(pointer))
	if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}, cell); err != nil {
		t.Fatal(err)
	}
	if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
	if reference.writes != 0 {
		t.Fatalf("pure [in] caller write count = %d, want 0", reference.writes)
	}
	if got, err := reference.value.Int64(); err != nil || got != 10 {
		t.Fatalf("pure [in] caller value = %d, err=%v; want unchanged 10", got, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}

func TestBuildNativeDISPPARAMSAliasedInAndOutWritesBackOnceRegardlessOfOrder(t *testing.T) {
	reference := &nativeDispatchComparableByRefReference{value: Long(10)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{
			{Name: "input", Value: Long(10), ByReference: true, Reference: reference, Direction: "in", AutomationType: AutomationVTVariant},
			{Name: "output", Value: Empty(), ByReference: true, Reference: reference, Direction: "out", AutomationType: AutomationVTVariant},
		},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	firstPointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[0].unionBytes()))
	secondPointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[1].unionBytes()))
	if firstPointer == 0 || firstPointer != secondPointer {
		t.Fatalf("aliased [in]/[out] cells = %#x and %#x, want same non-NULL cell", firstPointer, secondPointer)
	}
	cell := (*nativeVARIANTARGLayout)(unsafe.Pointer(firstPointer))
	if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(77)}, cell); err != nil {
		t.Fatal(err)
	}
	if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
	if reference.writes != 1 {
		t.Fatalf("aliased [in]/[out] caller write count = %d, want 1", reference.writes)
	}
	if got, err := reference.value.Int64(); err != nil || got != 77 {
		t.Fatalf("aliased [in]/[out] caller value = %d, err=%v; want 77", got, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}

func TestBuildNativeDISPPARAMSUnknownByRefUsesOwnedReferenceCell(t *testing.T) {
	reference := &nativeDispatchByRefTestReference{value: Nothing()}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "unknown", Value: Nothing(), ByReference: true,
			Reference: reference, AutomationType: AutomationVTUnknown,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	layout := &native.arguments.layouts[0]
	if layout.vt != uint16(AutomationVTUnknown|AutomationVTByRef) {
		t.Fatalf("argument VARTYPE = %#x, want VT_UNKNOWN|VT_BYREF", layout.vt)
	}
	cellPointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
	if cellPointer == 0 { t.Fatal("IUnknown* cell pointer is NULL") }
	if got := binary.LittleEndian.Uint64(unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)), 8)); got != 0 {
		t.Fatalf("initial IUnknown pointer = %#x, want NULL", got)
	}
	if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
	if reference.value.Kind() != NothingKind { t.Fatalf("caller reference kind = %v, want Nothing", reference.value.Kind()) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}



func TestNativeDISPPARAMSByRefDecodeFailurePublishesNoOwnedCells(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("dispatch/batch/left", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	right, err := NewAutomationOwnedReferenceCell("dispatch/batch/right", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }

	var first [8]byte
	binary.LittleEndian.PutUint32(first[:4], 101)
	invalidVariant := nativeVARIANTARGLayout{vt: 0x7fff}
	arguments := &NativeAutomationDispatchParameters{byReferences: []*NativeAutomationByRefArgument{
		{cell: left, ownedCell: left, base: AutomationVTI4, pointer: uintptr(unsafe.Pointer(&first[0]))},
		{cell: right, ownedCell: right, base: AutomationVTVariant, pointer: uintptr(unsafe.Pointer(&invalidVariant))},
	}}
	if err := arguments.SyncByReferences(); err == nil {
		t.Fatal("SyncByReferences accepted an unsupported later VARIANT")
	}

	for _, item := range []struct{ cell *AutomationOwnedReferenceCell; want int32 }{{left, 1}, {right, 2}} {
		got, _, readErr := item.cell.Read()
		if readErr != nil { t.Fatal(readErr) }
		if got.Value != item.want {
			t.Fatalf("cell %q was partially published: got %#v, want %d", item.cell.Identity(), got.Value, item.want)
		}
		if closeErr := CloseOwnedAutomationValue(got); closeErr != nil { t.Fatal(closeErr) }
	}
	if err := left.Close(); err != nil { t.Fatal(err) }
	if err := right.Close(); err != nil { t.Fatal(err) }
}


func TestNativeDISPPARAMSOrdinaryByRefDetectsMutationSinceBuild(t *testing.T) {
	caller := &nativeDispatchComparableByRefReference{value: Long(10)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "value", Value: Long(10), ByReference: true,
			Reference: caller, Direction: "inout", AutomationType: AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	argument := native.byReferences[0]
	cell, ok := argument.cell.(*AutomationReferenceCell)
	if !ok { t.Fatalf("runtime cell type = %T, want *AutomationReferenceCell", argument.cell) }

	// Simulate a concurrent runtime write after DISPPARAMS construction but
	// before native Invoke returns. The transaction must retain the build-time
	// version instead of silently taking a fresh snapshot during Sync.
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(55)}); err != nil { t.Fatal(err) }
	pointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[0].unionBytes()))
	layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(pointer))
	if err := populateNativeAutomationVariantArg(
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(77)}, layout,
	); err != nil { t.Fatal(err) }

	if err := native.SyncByReferences(); err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("SyncByReferences error = %v, want pre-Invoke snapshot conflict", err)
	}
	// A conflict is terminal for this Invoke. A second sync must report the
	// same conflict rather than retrying against a fresh snapshot and
	// overwriting the concurrent runtime value with stale native storage.
	if err := native.SyncByReferences(); err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("second SyncByReferences error = %v, want the original terminal conflict", err)
	}
	value, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	decoded, err := AutomationValueToVariant(value)
	if err != nil { t.Fatal(err) }
	if got, _ := decoded.Int64(); got != 55 {
		t.Fatalf("concurrent runtime value = %d, want 55; native result must not overwrite it", got)
	}
	if caller.writes != 0 { t.Fatalf("caller write count = %d, want 0 after transaction conflict", caller.writes) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeDISPPARAMSCloseTransactionsReleasesAbandonedSnapshots(t *testing.T) {
	caller := &nativeDispatchComparableByRefReference{value: Long(10)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "value", Value: Long(10), ByReference: true,
			Reference: caller, Direction: "inout", AutomationType: AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	tx := native.ordinaryByRefTransaction
	if tx == nil { t.Fatal("Build did not capture ordinary ByRef snapshot") }
	if err := native.CloseTransactions(); err != nil { t.Fatal(err) }
	if !tx.closed {
		t.Fatal("abandoned ordinary ByRef transaction remained open")
	}
	if native.ordinaryByRefTransaction != nil {
		t.Fatal("ordinary ByRef transaction was not detached after cleanup")
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeDISPPARAMSCloseTransactionsRetainsFailedOwnedRollback(t *testing.T) {
	source := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("dispatch/rollback/retry", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: source,
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	snapshot := source.lastClone
	if snapshot == nil { t.Fatal("transaction did not clone the owned reference snapshot") }
	snapshot.failClose = true

	native := &NativeAutomationDispatchParameters{ownedByRefTransaction: tx}
	if err := native.CloseTransactions(); err == nil {
		t.Fatal("CloseTransactions succeeded despite snapshot Release failure")
	}
	if native.ownedByRefTransaction != nil {
		t.Fatal("owned transaction remained in active slot after rollback attempt")
	}
	if native.pendingByRefTransaction != tx {
		t.Fatal("failed rollback transaction was not retained for retry")
	}
	if snapshot.closed != 1 {
		t.Fatalf("snapshot Release attempts = %d, want 1", snapshot.closed)
	}

	snapshot.failClose = false
	if err := native.CloseTransactions(); err != nil {
		t.Fatalf("retry abandoned transaction cleanup: %v", err)
	}
	if native.pendingByRefTransaction != nil {
		t.Fatal("pending transaction remained after successful cleanup retry")
	}
	if snapshot.closed != 2 {
		t.Fatalf("snapshot Release attempts after retry = %d, want 2", snapshot.closed)
	}
	if err := cell.Close(); err != nil { t.Fatalf("close source cell: %v", err) }
	if source.closed != 1 { t.Fatalf("source Release attempts = %d, want 1", source.closed) }
}

func TestNativeDISPPARAMSMixedByRefTransactionsPublishTogether(t *testing.T) {
	ownedCell, err := NewAutomationOwnedReferenceCell("dispatch/mixed/owned", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	ordinaryCell, err := NewAutomationReferenceCell("dispatch/mixed/ordinary", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	ownedTx, err := BeginAutomationOwnedReferenceTransaction(ownedCell)
	if err != nil { t.Fatal(err) }
	ordinaryTx, err := BeginAutomationReferenceTransaction(ordinaryCell)
	if err != nil { t.Fatal(err) }
	ownedResult := AutomationValue{VARTYPE: AutomationVTI4, Value: int32(11)}
	ordinaryResult := AutomationValue{VARTYPE: AutomationVTI4, Value: int32(22)}
	native := &NativeAutomationDispatchParameters{
		ownedByRefTransaction: ownedTx,
		ordinaryByRefTransaction: ordinaryTx,
		byReferences: []*NativeAutomationByRefArgument{
			{cell: ownedCell, ownedCell: ownedCell, base: AutomationVTI4, pendingValue: &ownedResult},
			{cell: ordinaryCell, base: AutomationVTI4, pendingValue: &ordinaryResult},
		},
	}
	var scope AutomationResourceScope
	native.scope = &scope
	if err := native.SyncByReferences(); err != nil { t.Fatalf("SyncByReferences: %v", err) }
	gotOwned, _, err := ownedCell.Read()
	if err != nil { t.Fatal(err) }
	if gotOwned.Value != int32(11) { t.Fatalf("owned value = %#v, want 11", gotOwned.Value) }
	if err := CloseOwnedAutomationValue(gotOwned); err != nil { t.Fatal(err) }
	gotOrdinary, _, err := ordinaryCell.Read()
	if err != nil { t.Fatal(err) }
	if gotOrdinary.Value != int32(22) { t.Fatalf("ordinary value = %#v, want 22", gotOrdinary.Value) }
	if err := ownedCell.Close(); err != nil { t.Fatal(err) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}

func TestNativeDISPPARAMSMixedByRefConflictPublishesNeitherFamily(t *testing.T) {
	ownedCell, err := NewAutomationOwnedReferenceCell("dispatch/mixed-conflict/owned", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	ordinaryCell, err := NewAutomationReferenceCell("dispatch/mixed-conflict/ordinary", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	ownedTx, err := BeginAutomationOwnedReferenceTransaction(ownedCell)
	if err != nil { t.Fatal(err) }
	ordinaryTx, err := BeginAutomationReferenceTransaction(ordinaryCell)
	if err != nil { t.Fatal(err) }
	// Invalidate only the ordinary snapshot after both transaction snapshots
	// exist. The coordinator must validate both families before publishing
	// even the otherwise-valid owned result.
	if err := ordinaryCell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil { t.Fatal(err) }
	ownedResult := AutomationValue{VARTYPE: AutomationVTI4, Value: int32(11)}
	ordinaryResult := AutomationValue{VARTYPE: AutomationVTI4, Value: int32(22)}
	var scope AutomationResourceScope
	native := &NativeAutomationDispatchParameters{
		scope: &scope,
		ownedByRefTransaction: ownedTx,
		ordinaryByRefTransaction: ordinaryTx,
		byReferences: []*NativeAutomationByRefArgument{
			{cell: ownedCell, ownedCell: ownedCell, base: AutomationVTI4, pendingValue: &ownedResult},
			{cell: ordinaryCell, base: AutomationVTI4, pendingValue: &ordinaryResult},
		},
	}
	if err := native.SyncByReferences(); err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("SyncByReferences error = %v, want mixed transaction conflict", err)
	}
	gotOwned, _, err := ownedCell.Read()
	if err != nil { t.Fatal(err) }
	if gotOwned.Value != int32(1) { t.Fatalf("owned family partially published: %#v, want 1", gotOwned.Value) }
	if err := CloseOwnedAutomationValue(gotOwned); err != nil { t.Fatal(err) }
	gotOrdinary, _, err := ordinaryCell.Read()
	if err != nil { t.Fatal(err) }
	if gotOrdinary.Value != int32(99) { t.Fatalf("ordinary concurrent value = %#v, want 99", gotOrdinary.Value) }
	if err := ownedCell.Close(); err != nil { t.Fatal(err) }
	if err := native.pendingByRefTransaction.RetryCleanup(); err != nil { t.Fatal(err) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}

func TestNativeDISPPARAMSMixedByRefOwnedConflictPublishesNeitherFamily(t *testing.T) {
	ownedCell, err := NewAutomationOwnedReferenceCell("dispatch/mixed-owned-conflict/owned", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	ordinaryCell, err := NewAutomationReferenceCell("dispatch/mixed-owned-conflict/ordinary", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	ownedTx, err := BeginAutomationOwnedReferenceTransaction(ownedCell)
	if err != nil { t.Fatal(err) }
	ordinaryTx, err := BeginAutomationReferenceTransaction(ordinaryCell)
	if err != nil { t.Fatal(err) }
	if err := ownedCell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(88)}); err != nil { t.Fatal(err) }
	ownedResult := AutomationValue{VARTYPE: AutomationVTI4, Value: int32(11)}
	ordinaryResult := AutomationValue{VARTYPE: AutomationVTI4, Value: int32(22)}
	var scope AutomationResourceScope
	native := &NativeAutomationDispatchParameters{
		scope: &scope,
		ownedByRefTransaction: ownedTx,
		ordinaryByRefTransaction: ordinaryTx,
		byReferences: []*NativeAutomationByRefArgument{
			{cell: ownedCell, ownedCell: ownedCell, base: AutomationVTI4, pendingValue: &ownedResult},
			{cell: ordinaryCell, base: AutomationVTI4, pendingValue: &ordinaryResult},
		},
	}
	if err := native.SyncByReferences(); err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("SyncByReferences error = %v, want owned-family conflict", err)
	}
	gotOwned, _, err := ownedCell.Read()
	if err != nil { t.Fatal(err) }
	if gotOwned.Value != int32(88) { t.Fatalf("owned concurrent value = %#v, want 88", gotOwned.Value) }
	if err := CloseOwnedAutomationValue(gotOwned); err != nil { t.Fatal(err) }
	gotOrdinary, _, err := ordinaryCell.Read()
	if err != nil { t.Fatal(err) }
	if gotOrdinary.Value != int32(2) { t.Fatalf("ordinary family partially published: %#v, want 2", gotOrdinary.Value) }
	if err := ownedCell.Close(); err != nil { t.Fatal(err) }
	if err := native.pendingByRefTransaction.RetryCleanup(); err != nil { t.Fatal(err) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestBuildNativeDISPPARAMSRejectsAliasedUnknownAndDispatchByRef(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		name := "unknown-then-dispatch"
		firstType, secondType := AutomationVTUnknown, AutomationVTDispatch
		if reverse {
			name = "dispatch-then-unknown"
			firstType, secondType = AutomationVTDispatch, AutomationVTUnknown
		}
		t.Run(name, func(t *testing.T) {
			reference := &nativeDispatchByRefTestReference{value: Nothing()}
			call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
				Arguments: []DispatchArgument{
					{Name: "first", Value: Nothing(), ByReference: true, Reference: reference, AutomationType: firstType},
					{Name: "second", Value: Nothing(), ByReference: true, Reference: reference, AutomationType: secondType},
				},
			}}
			var scope AutomationResourceScope
			if _, err := BuildNativeAutomationDispatchParameters(call, &scope); err == nil {
				t.Fatal("aliased ByRef arguments with VT_UNKNOWN and VT_DISPATCH were accepted")
			}
			if err := scope.Close(); err != nil {
				t.Fatalf("close partially built parameter scope: %v", err)
			}
		})
	}
}


func TestBuildNativeDISPPARAMSSameInterfaceByRefAliasSharesCellAndWritesOnce(t *testing.T) {
	for _, baseType := range []AutomationVARTYPE{AutomationVTUnknown, AutomationVTDispatch} {
		t.Run(fmt.Sprintf("VARTYPE_%#x", baseType), func(t *testing.T) {
			reference := &nativeDispatchPartialSyncReference{
				value: Nothing(), identity: fmt.Sprintf("same-interface-alias-%#x", baseType),
			}
			call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
				Arguments: []DispatchArgument{
					{Name: "first", Value: Nothing(), ByReference: true, Reference: reference, AutomationType: baseType, Direction: "inout"},
					{Name: "second", Value: Nothing(), ByReference: true, Reference: reference, AutomationType: baseType, Direction: "inout"},
				},
			}}
			var scope AutomationResourceScope
			native, err := BuildNativeAutomationDispatchParameters(call, &scope)
			if err != nil { t.Fatal(err) }
			first := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[0].unionBytes()))
			second := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[1].unionBytes()))
			if first == 0 || first != second {
				t.Fatalf("aliased interface ByRef cells = %#x and %#x, want one shared non-NULL cell", first, second)
			}
			if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
			if reference.writes != 1 {
				t.Fatalf("aliased interface caller write count = %d, want exactly 1", reference.writes)
			}
			if err := scope.Close(); err != nil { t.Fatal(err) }
		})
	}
}


func TestBuildNativeDISPPARAMSInterfaceAliasBalancesNonNullObjectReferences(t *testing.T) {
	for _, baseType := range []AutomationVARTYPE{AutomationVTUnknown, AutomationVTDispatch} {
		t.Run(fmt.Sprintf("VARTYPE_%#x", baseType), func(t *testing.T) {
			reference := &nativeDispatchPartialSyncReference{
				value: Nothing(), identity: fmt.Sprintf("non-null-interface-alias-%#x", baseType),
			}
			call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
				Arguments: []DispatchArgument{
					{Name: "first", Value: Nothing(), ByReference: true, Reference: reference, AutomationType: baseType, Direction: "inout"},
					{Name: "second", Value: Nothing(), ByReference: true, Reference: reference, AutomationType: baseType, Direction: "inout"},
				},
			}}
			var scope AutomationResourceScope
			native, err := BuildNativeAutomationDispatchParameters(call, &scope)
			if err != nil { t.Fatal(err) }

			vtable := [3]uintptr{1, 2, 3}
			object := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
			pointer := uintptr(unsafe.Pointer(&object[0]))
			cellPointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[0].unionBytes()))
			if cellPointer == 0 { t.Fatal("shared interface cell pointer is NULL") }
			binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)), 8), uint64(pointer))

			originalAddRef, originalRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
			addRefs, releases := 0, 0
			nativeCOMAddRefCall = func(uintptr, uintptr) uintptr { addRefs++; return 2 }
			nativeCOMReleaseCall = func(uintptr, uintptr) { releases++ }
			defer func() { nativeCOMAddRefCall, nativeCOMReleaseCall = originalAddRef, originalRelease }()

			if err := native.SyncByReferences(); err != nil { t.Fatal(err) }
			if addRefs != 1 {
				t.Fatalf("shared interface clone AddRef calls = %d, want 1", addRefs)
			}
			if reference.writes != 1 {
				t.Fatalf("caller writeback calls = %d, want 1", reference.writes)
			}
			if err := scope.Close(); err != nil { t.Fatalf("close native scope: %v", err) }
			if releases != 1 {
				t.Fatalf("staging cell Release calls = %d, want 1", releases)
			}

			callerObject, err := reference.value.Object()
			if err != nil { t.Fatalf("caller object value: %v", err) }
			callerReference, ok := callerObject.(interface{ Close() error })
			if !ok { t.Fatalf("caller object %T does not expose owned Close", callerObject) }
			if err := callerReference.Close(); err != nil { t.Fatalf("close caller-owned interface: %v", err) }
			if releases != 2 {
				t.Fatalf("total interface Release calls = %d, want 2 (staging cell and caller)", releases)
			}
		})
	}
}


func TestBuildNativeDISPPARAMSNonNullInterfaceAliasRetriesWritebackWithoutExtraAddRef(t *testing.T) {
	for _, baseType := range []AutomationVARTYPE{AutomationVTUnknown, AutomationVTDispatch} {
		t.Run(fmt.Sprintf("VARTYPE_%#x", baseType), func(t *testing.T) {
			reference := &nativeDispatchPartialSyncReference{
				value: Nothing(), identity: fmt.Sprintf("writeback-retry-interface-alias-%#x", baseType),
				failuresRemaining: 1,
			}
			call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
				Arguments: []DispatchArgument{
					{Name: "first", Value: Nothing(), ByReference: true, Reference: reference, AutomationType: baseType, Direction: "inout"},
					{Name: "second", Value: Nothing(), ByReference: true, Reference: reference, AutomationType: baseType, Direction: "inout"},
				},
			}}
			var scope AutomationResourceScope
			native, err := BuildNativeAutomationDispatchParameters(call, &scope)
			if err != nil { t.Fatal(err) }

			vtable := [3]uintptr{1, 2, 3}
			object := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
			pointer := uintptr(unsafe.Pointer(&object[0]))
			cellPointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[0].unionBytes()))
			if cellPointer == 0 { t.Fatal("shared interface cell pointer is NULL") }
			binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)), 8), uint64(pointer))

			originalAddRef, originalRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
			addRefs, releases := 0, 0
			nativeCOMAddRefCall = func(uintptr, uintptr) uintptr { addRefs++; return 2 }
			nativeCOMReleaseCall = func(uintptr, uintptr) { releases++ }
			defer func() { nativeCOMAddRefCall, nativeCOMReleaseCall = originalAddRef, originalRelease }()

			if err := native.SyncByReferences(); err == nil {
				t.Fatal("first caller writeback unexpectedly succeeded")
			}
			if addRefs != 1 || reference.writes != 1 {
				t.Fatalf("after failed writeback: AddRef=%d writes=%d, want 1 and 1", addRefs, reference.writes)
			}
			if err := native.SyncByReferences(); err != nil {
				t.Fatalf("retry caller writeback: %v", err)
			}
			if addRefs != 1 || reference.writes != 2 {
				t.Fatalf("after writeback retry: AddRef=%d writes=%d, want 1 and 2", addRefs, reference.writes)
			}

			if err := scope.Close(); err != nil { t.Fatalf("close native scope: %v", err) }
			if releases != 1 {
				t.Fatalf("staging cell Release calls = %d, want 1", releases)
			}
			callerObject, err := reference.value.Object()
			if err != nil { t.Fatalf("caller object value: %v", err) }
			callerReference, ok := callerObject.(interface{ Close() error })
			if !ok { t.Fatalf("caller object %T does not expose owned Close", callerObject) }
			if err := callerReference.Close(); err != nil { t.Fatalf("close caller-owned interface: %v", err) }
			if releases != 2 {
				t.Fatalf("total interface Release calls = %d, want 2", releases)
			}
		})
	}
}


func TestNativeAutomationByRefSyncStatusTracksRetryableCallerWriteback(t *testing.T) {
	reference := &nativeDispatchByRefTestReference{value: Long(5), failWrites: 1}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "value", Value: Long(5), ByReference: true,
			Reference: reference, AutomationType: AutomationVTI4,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	status := native.ByRefStatus()
	if status.Outcome != NativeAutomationByRefSyncPending || status.PendingArguments != 1 || status.Complete {
		t.Fatalf("initial ByRef status = %+v", status)
	}
	layout := &native.arguments.layouts[0]
	cellPointer := uintptr(binary.LittleEndian.Uint64(layout.unionBytes()))
	if cellPointer == 0 { t.Fatal("ByRef cell pointer is NULL") }
	binary.LittleEndian.PutUint32(unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)), 8), 77)
	if err := native.SyncByReferences(); err == nil {
		t.Fatal("first caller-storage writeback unexpectedly succeeded")
	}
	status = native.ByRefStatus()
	if status.Outcome != NativeAutomationByRefSyncRetryPending || !status.Retryable || status.Complete || status.PendingArguments != 1 || status.LastError == nil {
		t.Fatalf("retry-pending status = %+v", status)
	}
	if err := native.SyncByReferences(); err != nil { t.Fatalf("retry SyncByReferences: %v", err) }
	status = native.ByRefStatus()
	if status.Outcome != NativeAutomationByRefSyncComplete || !status.Complete || status.Retryable || status.PendingArguments != 0 || status.LastError != nil {
		t.Fatalf("complete status = %+v", status)
	}
	if got, err := reference.value.Int64(); err != nil || got != 77 {
		t.Fatalf("caller value = %d, err=%v; want 77", got, err)
	}
	if reference.writes != 2 { t.Fatalf("caller write attempts = %d, want 2", reference.writes) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestBuildNativeDISPPARAMSUnknownAliasRetriesPendingReleaseAfterWritebackFailure(t *testing.T) {
	reference := &nativeDispatchPartialSyncReference{
		value: Nothing(), identity: "unknown-alias-pending-release-retry", failuresRemaining: 1,
	}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{
			{Name: "first", Value: Nothing(), ByReference: true, Reference: reference, AutomationType: AutomationVTUnknown, Direction: "inout"},
			{Name: "second", Value: Nothing(), ByReference: true, Reference: reference, AutomationType: AutomationVTUnknown, Direction: "inout"},
		},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil { t.Fatal(err) }
	cellPointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[0].unionBytes()))
	if cellPointer == 0 { t.Fatal("shared IUnknown ByRef cell pointer is NULL") }

	vtable := [3]uintptr{1, 2, 3}
	object := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	pointer := uintptr(unsafe.Pointer(&object[0]))
	binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(unsafe.Pointer(cellPointer)), 8), uint64(pointer))

	originalAddRef, originalRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() { nativeCOMAddRefCall, nativeCOMReleaseCall = originalAddRef, originalRelease }()
	addRefs, releases := 0, 0
	nativeCOMAddRefCall = func(uintptr, uintptr) uintptr { addRefs++; return 2 }
	nativeCOMReleaseCall = func(uintptr, uintptr) {
		releases++
		if releases == 2 { panic("injected aliased pending IUnknown Release failure") }
	}

	if err := native.SyncByReferences(); err == nil {
		t.Fatal("first caller writeback unexpectedly succeeded")
	}
	if addRefs != 1 || reference.writes != 1 {
		t.Fatalf("after failed writeback: AddRef=%d writes=%d, want 1 and 1", addRefs, reference.writes)
	}
	if err := scope.Close(); err == nil {
		t.Fatal("scope Close succeeded despite pending aliased IUnknown Release panic")
	}
	if releases != 2 {
		t.Fatalf("Release calls after failed Close=%d, want 2", releases)
	}
	if err := scope.Close(); err != nil { t.Fatalf("scope Close retry: %v", err) }
	if releases != 3 {
		t.Fatalf("Release calls after retry=%d, want 3 (cell clone, failed pending wrapper, retry)", releases)
	}
	if addRefs != 1 { t.Fatalf("AddRef calls=%d, want 1", addRefs) }
}


type panickingNativeDispatchByRefTestReference struct {
	*nativeDispatchByRefTestReference
	panicRead  bool
	panicWrite bool
}

func (reference *panickingNativeDispatchByRefTestReference) Read() (Variant, error) {
	if reference.panicRead {
		panic(errors.New("native ByRef read callback exploded"))
	}
	return reference.nativeDispatchByRefTestReference.Read()
}

func (reference *panickingNativeDispatchByRefTestReference) Write(value Variant) error {
	if reference.panicWrite {
		panic(errors.New("native ByRef writeback callback exploded"))
	}
	return reference.nativeDispatchByRefTestReference.Write(value)
}

func TestBuildNativeDISPPARAMSContainsCallerReadPanic(t *testing.T) {
	reference := &panickingNativeDispatchByRefTestReference{
		nativeDispatchByRefTestReference: &nativeDispatchByRefTestReference{value: Long(1)},
		panicRead: true,
	}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "value", Value: Long(1), ByReference: true,
			Reference: reference, AutomationType: AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	_, err := BuildNativeAutomationDispatchParameters(call, &scope)
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "DispatchReference.Read" {
		t.Fatalf("BuildNativeAutomationDispatchParameters error = %T %v, want contained caller Read panic", err, err)
	}
}

func TestNativeDISPPARAMSContainsCallerWritebackPanic(t *testing.T) {
	reference := &panickingNativeDispatchByRefTestReference{
		nativeDispatchByRefTestReference: &nativeDispatchByRefTestReference{value: Long(1)},
		panicWrite: true,
	}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "value", Value: Long(1), ByReference: true,
			Reference: reference, AutomationType: AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil {
		t.Fatal(err)
	}
	pointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[0].unionBytes()))
	cell := (*nativeVARIANTARGLayout)(unsafe.Pointer(pointer))
	if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "updated"}, cell); err != nil {
		t.Fatal(err)
	}
	err = native.SyncByReferences()
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "DispatchReference.Write" {
		t.Fatalf("SyncByReferences error = %T %v, want contained caller Write panic", err, err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}


type panickingNativeExternalByRefCell struct {
	value AutomationValue
}

func (cell *panickingNativeExternalByRefCell) Identity() string { return "panicking-native-external-cell" }
func (cell *panickingNativeExternalByRefCell) Read() (AutomationValue, uint64, error) {
	return cloneAutomationValue(cell.value), 0, nil
}
func (cell *panickingNativeExternalByRefCell) Write(AutomationValue) error {
	panic(errors.New("external ByRef cell write exploded"))
}

func TestNativeDISPPARAMSContainsExternalCellWritePanic(t *testing.T) {
	cell := &panickingNativeExternalByRefCell{value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)}}
	descriptor := AutomationValue{
		VARTYPE: AutomationVTI4 | AutomationVTByRef,
		Reference: cell,
	}
	var scope AutomationResourceScope
	argument, err := BuildNativeAutomationByRefArgument(descriptor, &scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := argument.writeNative(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		t.Fatal(err)
	}
	parameters := &NativeAutomationDispatchParameters{
		scope:        &scope,
		byReferences: []*NativeAutomationByRefArgument{argument},
	}
	err = parameters.SyncByReferences()
	var panicErr *AutomationReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "AutomationReference.Write" {
		t.Fatalf("SyncByReferences error = %T %v, want contained external cell Write panic", err, err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestBuildNativeDISPPARAMSRejectsMissingByRefBeforeNativeAllocation(t *testing.T) {
	reference := &nativeDispatchByRefTestReference{value: Long(73)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "optional", Value: Missing(), Missing: true, Optional: true,
			ByReference: true, Reference: reference, AutomationType: AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	if _, err := BuildNativeAutomationDispatchParameters(call, &scope); err == nil {
		t.Fatal("native DISPPARAMS accepted Missing Optional ByRef storage")
	}
	if reference.writes != 0 {
		t.Fatalf("invalid Missing argument caused %d caller write(s)", reference.writes)
	}
	if got, err := reference.value.Int64(); err != nil || got != 73 {
		t.Fatalf("caller storage changed: value=%d err=%v", got, err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("empty scope cleanup: %v", err)
	}
}



type nativeDispatchLeaseByRefReference struct {
	*nativeDispatchByRefTestReference
	beginCalls int
	writeCalls int
	closeCalls int
}

type nativeDispatchLeaseByRefLease struct {
	owner *nativeDispatchLeaseByRefReference
}

func (reference *nativeDispatchLeaseByRefReference) BeginDispatchReferenceWrite() (DispatchReferenceWriteLease, error) {
	reference.beginCalls++
	return &nativeDispatchLeaseByRefLease{owner: reference}, nil
}

func (lease *nativeDispatchLeaseByRefLease) WriteDispatchReference(value Variant) error {
	lease.owner.writeCalls++
	return lease.owner.nativeDispatchByRefTestReference.Write(value)
}

func (lease *nativeDispatchLeaseByRefLease) Close() error {
	lease.owner.closeCalls++
	return nil
}

func TestBuildNativeDISPPARAMSByRefWritebackUsesScopedLease(t *testing.T) {
	reference := &nativeDispatchLeaseByRefReference{
		nativeDispatchByRefTestReference: &nativeDispatchByRefTestReference{value: Long(7)},
	}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "value", Value: Long(7), ByReference: true,
			Reference: reference, AutomationType: AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil {
		t.Fatal(err)
	}
	pointer := uintptr(binary.LittleEndian.Uint64(native.arguments.layouts[0].unionBytes()))
	if pointer == 0 {
		t.Fatal("ByRef VARIANT pointer is NULL")
	}
	if err := populateNativeAutomationVariantArg(
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(73)},
		(*nativeVARIANTARGLayout)(unsafe.Pointer(pointer)),
	); err != nil {
		t.Fatal(err)
	}
	if err := native.SyncByReferences(); err != nil {
		t.Fatal(err)
	}
	if got, err := reference.value.Int64(); err != nil || got != 73 {
		t.Fatalf("caller value = %d, err=%v; want 73", got, err)
	}
	if reference.beginCalls != 1 || reference.writeCalls != 1 || reference.closeCalls != 1 {
		t.Fatalf("lease lifecycle = begin %d, write %d, close %d; want 1 each",
			reference.beginCalls, reference.writeCalls, reference.closeCalls)
	}
	if reference.writes != 1 {
		t.Fatalf("underlying writes = %d, want 1", reference.writes)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestBuildNativeDISPPARAMSRejectsClosingScope(t *testing.T) {
	var scope AutomationResourceScope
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
	if parameters, err := BuildNativeAutomationDispatchParameters(AutomationInvokeCall{}, &scope); err == nil {
		if parameters != nil { t.Fatal("builder returned parameters for a closing scope") }
		releaseUse()
		t.Fatal("DISPPARAMS builder accepted a scope after Close was requested")
	}
	releaseUse()
	if err := <-closed; err != nil { t.Fatalf("scope Close: %v", err) }
	if status := scope.Status(); !status.CleanupComplete {
		t.Fatalf("scope not clean after rejected build: %#v", status)
	}
}


func TestNativeDISPPARAMSByRefSyncRejectsClosingScope(t *testing.T) {
	reference := &nativeDispatchByRefTestReference{value: Long(7)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{{
			Name: "value", Value: Long(7), ByReference: true,
			Reference: reference, AutomationType: AutomationVTVariant,
		}},
	}}
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(call, &scope)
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
	if err := native.SyncByReferences(); err == nil {
		releaseUse()
		t.Fatal("SyncByReferences succeeded after scope Close was requested")
	}
	releaseUse()
	if err := <-closed; err != nil { t.Fatalf("scope Close: %v", err) }
	if status := scope.Status(); !status.CleanupComplete {
		t.Fatalf("scope not clean after rejected sync: %#v", status)
	}
}


func TestNativeDISPPARAMSTransactionOperationsSerialize(t *testing.T) {
	var scope AutomationResourceScope
	native, err := BuildNativeAutomationDispatchParameters(AutomationInvokeCall{}, &scope)
	if err != nil { t.Fatal(err) }
	native.transactionMu.Lock()
	closeStarted := make(chan struct{})
	closeDone := make(chan error, 1)
	go func() {
		close(closeStarted)
		closeDone <- native.CloseTransactions()
	}()
	statusStarted := make(chan struct{})
	statusDone := make(chan NativeAutomationByRefSyncStatus, 1)
	go func() {
		close(statusStarted)
		statusDone <- native.ByRefStatus()
	}()
	<-closeStarted
	<-statusStarted
	select {
	case err := <-closeDone:
		native.transactionMu.Unlock()
		t.Fatalf("CloseTransactions bypassed transaction serialization: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	select {
	case <-statusDone:
		native.transactionMu.Unlock()
		t.Fatal("ByRefStatus bypassed transaction serialization")
	case <-time.After(25 * time.Millisecond):
	}
	native.transactionMu.Unlock()
	if err := <-closeDone; err != nil { t.Fatalf("CloseTransactions: %v", err) }
	<-statusDone
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestNativeDISPPARAMSRetainsEarlierDecodedDispatchWhenLaterByRefDecodeFails(t *testing.T) {
	firstReference := &byRefTestIdentity{
		byRefTestReference: &byRefTestReference{value: Nothing()},
		id: "first-dispatch-result",
	}
	secondReference := &byRefTestIdentity{
		byRefTestReference: &byRefTestReference{value: Nothing()},
		id: "second-dispatch-result",
	}
	thirdReference := &byRefTestIdentity{
		byRefTestReference: &byRefTestReference{value: Long(3)},
		id: "third-scalar-result",
	}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{
			{Name: "firstObject", Value: Nothing(), ByReference: true, Reference: firstReference, AutomationType: AutomationVTDispatch},
			{Name: "secondObject", Value: Nothing(), ByReference: true, Reference: secondReference, AutomationType: AutomationVTDispatch},
			{Name: "number", Value: Long(3), ByReference: true, Reference: thirdReference, AutomationType: AutomationVTI4},
		},
	}}
	var scope AutomationResourceScope
	parameters, err := BuildNativeAutomationDispatchParameters(call, &scope)
	if err != nil {
		t.Fatal(err)
	}

	var firstVTable, secondVTable [3]uintptr
	firstVTable[2], secondVTable[2] = 1, 1 // Validate Release slots before injected calls.
	firstObject, firstPointer := newByRefTestNativeCOMObject(&firstVTable)
	secondObject, secondPointer := newByRefTestNativeCOMObject(&secondVTable)
	firstStorage := unsafe.Slice((*byte)(parameters.byReferences[0].storage), 8)
	secondStorage := unsafe.Slice((*byte)(parameters.byReferences[1].storage), 8)
	binary.LittleEndian.PutUint64(firstStorage, uint64(firstPointer))
	binary.LittleEndian.PutUint64(secondStorage, uint64(secondPointer))

	// Force the third argument to fail after both earlier IDispatch results
	// have been adopted. Neither earlier ownership obligation may be lost.
	parameters.byReferences[2].base = AutomationVARTYPE(0x7fff)
	if err := parameters.SyncByReferences(); err == nil {
		t.Fatal("SyncByReferences succeeded despite unsupported third ByRef VARTYPE")
	}
	for index := 0; index < 2; index++ {
		if parameters.byReferences[index].pendingDispatchValue == nil {
			t.Fatalf("decoded IDispatch result %d was not retained after later decode failure", index)
		}
	}
	status := parameters.ByRefStatus()
	if status.PendingArguments < 2 || status.Complete {
		t.Fatalf("ByRef status after later decode failure = %#v; want both earlier arguments pending", status)
	}

	originalRelease := nativeCOMReleaseCall
	defer func() {
		nativeCOMReleaseCall = originalRelease
		runtime.KeepAlive(firstObject)
		runtime.KeepAlive(secondObject)
	}()
	releaseAttempts := 0
	successfulReleases := make(map[uintptr]int)
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer != firstPointer && pointer != secondPointer {
			panic(fmt.Sprintf("IUnknown::Release unexpected pointer %#x", pointer))
		}
		releaseAttempts++
		if releaseAttempts == 2 {
			panic("injected second IUnknown::Release failure after one successful release")
		}
		successfulReleases[pointer]++
	}

	if err := scope.Close(); err == nil {
		t.Fatal("scope Close succeeded despite injected partial Release failure")
	}
	if len(successfulReleases) != 1 {
		t.Fatalf("successful releases before retry = %#v, want exactly one", successfulReleases)
	}
	for index, reference := range parameters.byReferences[:2] {
		_, alreadyReleased := successfulReleases[[]uintptr{firstPointer, secondPointer}[index]]
		if alreadyReleased && reference.pendingDispatchValue != nil {
			t.Fatalf("successfully released dispatch value %d remains pending", index)
		}
		if !alreadyReleased && reference.pendingDispatchValue == nil {
			t.Fatalf("failed Release discarded still-owned dispatch value %d", index)
		}
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if releaseAttempts != 3 {
		t.Fatalf("IUnknown::Release attempts = %d, want 3 (two successful and one failed)", releaseAttempts)
	}
	if successfulReleases[firstPointer] != 1 || successfulReleases[secondPointer] != 1 {
		t.Fatalf("successful Release counts = %#v, want one release for each decoded dispatch", successfulReleases)
	}
	for index := 0; index < 2; index++ {
		if parameters.byReferences[index].pendingDispatchValue != nil {
			t.Fatalf("decoded dispatch value %d remains after successful cleanup retry", index)
		}
	}
}
