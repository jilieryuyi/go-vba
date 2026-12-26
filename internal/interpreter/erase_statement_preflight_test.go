package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestMultiTargetEraseValidatesAllTargetsBeforeChangingAnyArray(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	source := `
Dim values()
Dim notArray As Long
ReDim values(0 To 1)
Set values(0) = objectValue
Set values(1) = objectValue
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("initialize array and scalar: %v", err)
	}
	beforeClones, beforeReleases := state.clones, state.releases

	err := ctx.Execute(parseStatementsForContext("Erase values, notArray"))
	if err == nil {
		t.Fatal("expected Erase with a non-array target to fail")
	}
	if state.clones != beforeClones || state.releases != beforeReleases {
		t.Fatalf("invalid multi-target Erase performed object-reference work: AddRef %d->%d, Release %d->%d",
			beforeClones, state.clones, beforeReleases, state.releases)
	}
	array, readErr := ctx.Evaluate(parseExpressionForContext("values"))
	if readErr != nil {
		t.Fatalf("read first array after rejected Erase: %v", readErr)
	}
	bounds, boundsErr := array.ArrayBounds()
	if boundsErr != nil {
		t.Fatalf("read array bounds: %v", boundsErr)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("first array bounds after rejected Erase = %#v, want 0 To 1", bounds)
	}
	if closeErr := runtime.CloseOwnedObjectReferences(array); closeErr != nil {
		t.Fatalf("close array snapshot: %v", closeErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
		t.Fatalf("object references remain live after rejected Erase cleanup: %d (cumulative Release=%d)", state.clones, state.releases)
	}
}
