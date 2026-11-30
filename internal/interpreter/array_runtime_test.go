package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestReDimMultidimensionalArrayPreserveAndErase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	source := `
Dim values()
ReDim values(1 To 2, -1 To 0)
values(1, -1) = 10
values(1, 0) = 20
ReDim Preserve values(1 To 2, -1 To 2)
values(2, 2) = 30
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("values(1, -1)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := first.Int64(); number != 10 {
		t.Fatalf("first array value = %v, want 10", first)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("values(2, 2)"))
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(last, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := converted.Int64(); number != 30 {
		t.Fatalf("new preserved dimension value = %v, want 30", last)
	}
	if err := ctx.Execute(parseStatementsForContext("Erase values")); err != nil {
		t.Fatal(err)
	}
	array, err := ctx.Resolve("values")
	if err != nil {
		t.Fatal(err)
	}
	if array.IsArrayAllocated() {
		t.Fatal("dynamic array should be unallocated after Erase")
	}
}

func TestFixedArrayEraseResetsElementsAndKeepsBounds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	source := `
Dim values(1 To 2) As Long
values(1) = 8
Erase values
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("values(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 0 {
		t.Fatalf("fixed array value after Erase = %v, want 0", value)
	}
}

func TestArrayElementAssignmentUsesDeclaredTypeAndLetSetRules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	source := `
Dim numbers(0 To 1) As Long
numbers(0) = "7"
Dim values()
ReDim values(0 To 0)
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	number, err := ctx.Evaluate(parseExpressionForContext("numbers(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := number.Int64(); value != 7 {
		t.Fatalf("typed array element = %v, want Long 7", number)
	}

	objectValue := runtime.ObjectValue(&struct{ ID int }{ID: 1})
	if err := ctx.DeclareVariable("objectValue", objectValue); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Let values(0) = objectValue")); err == nil {
		t.Fatal("Let assignment must reject an object reference in an array element")
	}
	if err := ctx.Execute(parseStatementsForContext("Set values(0) = objectValue")); err != nil {
		t.Fatal(err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if stored.Kind() != runtime.ObjectKind {
		t.Fatalf("array element kind = %s, want Object", stored.Kind())
	}
}
