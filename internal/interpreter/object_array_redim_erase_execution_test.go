package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestObjectArrayReDimPreserveAndEraseStatementsBalanceReferences(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	setup := `
Dim values()
ReDim values(0 To 1)
Set values(0) = objectValue
Set values(1) = objectValue
ReDim Preserve values(0 To 0)
Erase values
ReDim values(0 To 0)
`
	if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
		t.Fatalf("execute object-array ReDim/Erase sequence: %v", err)
	}
	array, err := ctx.Evaluate(parseExpressionForContext("values"))
	if err != nil {
		t.Fatalf("read reallocated dynamic array: %v", err)
	}
	if !array.IsArrayAllocated() {
		t.Fatal("ReDim after Erase should allocate the dynamic array")
	}
	if err := runtime.CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("release array snapshot: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("object reference imbalance after interpreter teardown: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

func TestObjectArrayReDimPreserveRetriesFailedOldGraphRelease(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	setup := `
Dim values()
ReDim values(0 To 1)
Set values(0) = objectValue
Set values(1) = objectValue
`
	if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
		t.Fatalf("initialize object array: %v", err)
	}

	// The next Release occurs while the variable cell replaces its old array
	// with the ReDim Preserve result. The cell must retain that failed graph
	// for retry rather than losing the reference.
	state.failNext = 1
	if err := ctx.Execute(parseStatementsForContext("ReDim Preserve values(0 To 0)")); err == nil {
		t.Fatal("expected ReDim Preserve to report the injected old-array Release failure")
	}
	cell, err := ctx.Variables.findVariable("values")
	if err != nil {
		t.Fatalf("find resized array variable: %v", err)
	}
	if len(cell.pendingObjectCleanup) != 1 {
		t.Fatalf("pending old object graphs = %d, want 1", len(cell.pendingObjectCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry failed old graph cleanup: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("object references remain unbalanced after retry: AddRef=%d Release=%d", state.clones, state.releases)
	}
}
