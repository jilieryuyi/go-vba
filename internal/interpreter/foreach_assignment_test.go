package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestAssignForEachValueAcceptsNothingAsObjectReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("item", runtime.Nothing()); err != nil {
		t.Fatalf("declare item: %v", err)
	}

	if err := ctx.assignForEachValue("item", runtime.Nothing()); err != nil {
		t.Fatalf("assign Nothing to For Each control variable: %v", err)
	}
	got, err := ctx.Resolve("item")
	if err != nil {
		t.Fatalf("resolve item: %v", err)
	}
	if got.Kind() != runtime.NothingKind {
		t.Fatalf("item kind = %s, want Nothing", got.Kind())
	}
}

func TestAssignForEachValueUsesObjectAssignmentForObjectElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("item", runtime.Nothing()); err != nil {
		t.Fatalf("declare item: %v", err)
	}
	object := runtime.ObjectValue(struct{ marker int }{marker: 7})

	if err := ctx.assignForEachValue("item", object); err != nil {
		t.Fatalf("assign object to For Each control variable: %v", err)
	}
	got, err := ctx.Resolve("item")
	if err != nil {
		t.Fatalf("resolve item: %v", err)
	}
	if got.Kind() != runtime.ObjectKind {
		t.Fatalf("item kind = %s, want Object", got.Kind())
	}
}

func TestForEachArrayCanYieldNothingThenObject(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	object := &struct{ marker int }{marker: 11}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{
			runtime.Nothing(),
			runtime.ObjectValue(object),
		}),
		"item":  runtime.Nothing(),
		"count": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext(
		"For Each item In items\n" +
			"count = count + 1\n" +
			"Next item",
	)); err != nil {
		t.Fatalf("For Each over Nothing and object elements: %v", err)
	}
	count, err := ctx.Resolve("count")
	if err != nil {
		t.Fatalf("resolve count: %v", err)
	}
	if got, valueErr := count.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("count = %v, %v; want 2", count, valueErr)
	}
	item, err := ctx.Resolve("item")
	if err != nil {
		t.Fatalf("resolve item: %v", err)
	}
	if item.Kind() != runtime.ObjectKind {
		t.Fatalf("final item kind = %s, want Object", item.Kind())
	}
	gotObject, err := item.Object()
	if err != nil {
		t.Fatalf("read final object: %v", err)
	}
	if gotObject != object {
		t.Fatalf("final item = %T %v, want original object %p", gotObject, gotObject, object)
	}
}
