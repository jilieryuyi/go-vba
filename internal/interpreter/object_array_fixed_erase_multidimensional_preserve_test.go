package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestFixedObjectArrayEraseReleasesElementsAndPreservesAllocation(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	source := `
Dim values(0 To 1) As Object
Set values(0) = objectValue
Set values(1) = objectValue
Erase values
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute fixed object array Erase: %v", err)
	}
	array, err := ctx.Evaluate(parseExpressionForContext("values"))
	if err != nil {
		t.Fatalf("read fixed array after Erase: %v", err)
	}
	if !array.IsArrayAllocated() {
		t.Fatal("Erase of a fixed-size array must preserve its allocation and bounds")
	}
	for _, index := range []int64{0, 1} {
		value, elementErr := array.ArrayAt([]int64{index})
		if elementErr != nil {
			t.Fatalf("read reset element %d: %v", index, elementErr)
		}
		if value.Kind() != runtime.NothingKind {
			t.Errorf("element %d after Erase has kind %v, want Nothing", index, value.Kind())
		}
		if closeErr := runtime.CloseOwnedObjectReferences(value); closeErr != nil {
			t.Fatalf("close element snapshot %d: %v", index, closeErr)
		}
	}
	if err := runtime.CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("close array snapshot: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("object references unbalanced after fixed Erase: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

func TestMultidimensionalObjectArrayReDimPreserveReleasesOnlyTruncatedElements(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	source := `
Dim values()
ReDim values(0 To 1, 0 To 1)
Set values(0, 0) = objectValue
Set values(0, 1) = objectValue
Set values(1, 0) = objectValue
Set values(1, 1) = objectValue
ReDim Preserve values(0 To 1, 0 To 0)
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute multidimensional ReDim Preserve: %v", err)
	}
	for _, indices := range [][]int64{{0, 0}, {1, 0}} {
		value, err := ctx.Evaluate(parseExpressionForContext(indexExpressionForTest("values", indices...)))
		if err != nil {
			t.Fatalf("read preserved element %v: %v", indices, err)
		}
		if _, err := value.Object(); err != nil {
			t.Fatalf("preserved element %v lost its object: %v", indices, err)
		}
		if err := runtime.CloseOwnedObjectReferences(value); err != nil {
			t.Fatalf("close preserved element snapshot %v: %v", indices, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Erase values")); err != nil {
		t.Fatalf("Erase resized multidimensional array: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("object references unbalanced after multidimensional Preserve: AddRef=%d Release=%d", state.clones, state.releases)
	}
}
