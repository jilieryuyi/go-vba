//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"testing"
	"unsafe"
)

// A pure [out] alias may appear before an input-bearing alias in DISPPARAMS.
// The complete alias set must be inspected before allocating the shared cell,
// otherwise the first [out] slot could incorrectly discard the caller snapshot.
func TestBuildNativeDISPPARAMSAliasedOutThenInPreservesInputAndWritesBackOnce(t *testing.T) {
	reference := &nativeDispatchComparableByRefReference{value: Long(10)}
	call := AutomationInvokeCall{Parameters: AutomationDispatchParameters{
		Arguments: []DispatchArgument{
			{Name: "output", Value: Empty(), ByReference: true, Reference: reference, Direction: "out", AutomationType: AutomationVTVariant},
			{Name: "input", Value: Long(10), ByReference: true, Reference: reference, Direction: "in", AutomationType: AutomationVTVariant},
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
		t.Fatalf("aliased [out]/[in] cells = %#x and %#x, want same non-NULL cell", firstPointer, secondPointer)
	}
	if reference.reads != 1 {
		t.Fatalf("caller reference read count = %d, want one input snapshot", reference.reads)
	}

	cell := (*nativeVARIANTARGLayout)(unsafe.Pointer(firstPointer))
	if cell.vt != uint16(AutomationVTI4) || int32(binary.LittleEndian.Uint32(cell.unionBytes())) != 10 {
		t.Fatalf("shared native input snapshot = (vt=%#x, value=%d), want (VT_I4, 10)",
			cell.vt, int32(binary.LittleEndian.Uint32(cell.unionBytes())))
	}
	if err := populateNativeAutomationVariantArg(
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(77)},
		cell,
	); err != nil {
		t.Fatal(err)
	}
	if err := native.SyncByReferences(); err != nil {
		t.Fatal(err)
	}
	if reference.writes != 1 {
		t.Fatalf("caller reference write count = %d, want exactly one", reference.writes)
	}
	if got, err := reference.value.Int64(); err != nil || got != 77 {
		t.Fatalf("caller value = %d, err=%v; want 77", got, err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}
