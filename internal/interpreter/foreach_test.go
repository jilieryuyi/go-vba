package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestForEachIteratesVariantArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("items", runtime.Array([]runtime.Variant{
		runtime.Long(2), runtime.Long(3), runtime.Long(5),
	})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("total", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"For Each item In items\n total = total + item\nNext item",
	)); err != nil {
		t.Fatal(err)
	}
	total, err := ctx.Variables.Get("total")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := total.Float64()
	if got != 10 {
		t.Fatalf("total = %v, want 10", got)
	}
	item, err := ctx.Variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	last, _ := item.Int64()
	if last != 5 {
		t.Fatalf("final item = %d, want 5", last)
	}
}

func TestForEachEmptyArraySkipsBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("items", runtime.Array(nil))
	_ = ctx.DeclareVariable("count", runtime.Long(0))
	_ = ctx.DeclareVariable("item", runtime.Empty())

	if err := ctx.Execute(parseStatementsForContext(
		"For Each item In items\n count = count + 1\nNext",
	)); err != nil {
		t.Fatal(err)
	}
	count, _ := ctx.Variables.Get("count")
	got, _ := count.Float64()
	if got != 0 {
		t.Fatalf("count = %v, want 0", got)
	}
}

func TestForEachSupportsExitForAndPropagatesErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("items", runtime.Array([]runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}))
	_ = ctx.DeclareVariable("count", runtime.Long(0))
	_ = ctx.DeclareVariable("item", runtime.Empty())
	if err := ctx.Execute(parseStatementsForContext(
		"For Each item In items\n count = count + 1\n Exit For\nNext",
	)); err != nil {
		t.Fatal(err)
	}
	count, _ := ctx.Variables.Get("count")
	got, _ := count.Float64()
	if got != 1 {
		t.Fatalf("count = %v, want 1", got)
	}

	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext(
		"For Each item In missing\nNext",
	)); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("collection error = %v, want unknown identifier", err)
	}
}

func TestForEachRejectsNonArrayCollection(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("items", runtime.Long(7))
	statement := &ast.ForEachStatement{
		Variable:   "item",
		Collection: identifier("items"),
	}
	if err := ctx.ExecuteStatement(statement); !errors.Is(err, ErrUnsupportedStatement) {
		t.Fatalf("collection type error = %v, want unsupported collection", err)
	}
}
