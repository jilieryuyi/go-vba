package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/object_array_element_argument_passing_test.go
// Object array elements are assignable storage locations. ByRef must alias
// that element through nested calls, while ByVal must only replace its local
// parameter slot.
func TestObjectArrayElementByRefForwardingAndByValIsolation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ObjectArrayElementPassing",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearByRef",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardClearByRef",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("ClearByRef target"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearByVal",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("Set target = Nothing"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedures: %v", err)
	}
	if err := ctx.DeclareVariable("firstObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("secondObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim items() As Object\n" +
			"ReDim items(0 To 1)\n" +
			"Set items(0) = firstObject\n" +
			"Set items(1) = secondObject",
	)); err != nil {
		t.Fatalf("initialize object array: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("ForwardClearByRef items(0)")); err != nil {
		t.Fatalf("forward ByRef object array element: %v", err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("items(0)"))
	if err != nil {
		t.Fatalf("read first array element after ByRef forwarding: %v", err)
	}
	if first.Kind() != runtime.NothingKind {
		t.Fatalf("items(0) kind = %s; want Nothing after nested ByRef replacement", first.Kind())
	}

	if err := ctx.Execute(parseStatementsForContext("ClearByVal items(1)")); err != nil {
		t.Fatalf("pass object array element ByVal: %v", err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("items(1)"))
	if err != nil {
		t.Fatalf("read second array element after ByVal call: %v", err)
	}
	if second.Kind() != runtime.ObjectKind {
		t.Fatalf("items(1) kind = %s; want Object because ByVal replacement must remain local", second.Kind())
	}
}

// Source: internal/interpreter/object_array_fixed_erase_multidimensional_preserve_test.go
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
	for _, expression := range []string{"values(0, 0)", "values(1, 0)"} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("read preserved element %s: %v", expression, err)
		}
		if _, err := value.Object(); err != nil {
			t.Fatalf("preserved element %s lost its object: %v", expression, err)
		}
		if err := runtime.CloseOwnedObjectReferences(value); err != nil {
			t.Fatalf("close preserved element snapshot %s: %v", expression, err)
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

// Source: internal/interpreter/object_array_redim_erase_execution_test.go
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

// Source: internal/interpreter/object_array_redim_erase_ownership_test.go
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
