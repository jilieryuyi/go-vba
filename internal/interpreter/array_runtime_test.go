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
