package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestObjectArrayReDimPreserveShrinkAndEraseBalanceOwnedReferences(t *testing.T) {
	state := &environmentOwnedObjectState{}
	object := runtime.ObjectValue(&environmentOwnedObject{state: state})
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, runtime.Nothing())
	if err != nil {
		t.Fatalf("create object array: %v", err)
	}
	if err := array.SetArrayAt([]int64{0}, object); err != nil {
		t.Fatalf("set first object element: %v", err)
	}
	if err := array.SetArrayAt([]int64{1}, object); err != nil {
		t.Fatalf("set second object element: %v", err)
	}
	if state.clones != 2 {
		t.Fatalf("array element AddRef count = %d, want 2", state.clones)
	}

	shrunk, err := array.ReDim([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, true)
	if err != nil {
		t.Fatalf("ReDim Preserve shrink: %v", err)
	}
	if state.clones != 3 {
		t.Fatalf("preserved element AddRef count = %d, want 3", state.clones)
	}
	preserved, err := shrunk.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read preserved element: %v", err)
	}
	if _, err := preserved.Object(); err != nil {
		t.Fatalf("preserved element lost object identity: %v", err)
	}
	// ArrayAt returns a borrowed snapshot to this test; close that independently
	// cloned reference before releasing either owning array.
	if err := runtime.CloseOwnedObjectReferences(preserved); err != nil {
		t.Fatalf("release element snapshot: %v", err)
	}

	if err := runtime.CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("release pre-ReDim array: %v", err)
	}
	if state.releases != 3 {
		t.Fatalf("releases after old array cleanup and snapshot = %d, want 3", state.releases)
	}

	erased, err := shrunk.EraseArray(false)
	if err != nil {
		t.Fatalf("Erase dynamic object array: %v", err)
	}
	if erased.IsArrayAllocated() {
		t.Fatal("Erase of a dynamic array must deallocate its dimensions")
	}
	if err := runtime.CloseOwnedObjectReferences(shrunk); err != nil {
		t.Fatalf("release pre-Erase array: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("releases after Erase = %d, want 4", state.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(erased); err != nil {
		t.Fatalf("close erased array value: %v", err)
	}
	if state.releases != state.clones {
		t.Fatalf("unbalanced object references: AddRef=%d Release=%d", state.clones, state.releases)
	}
}
