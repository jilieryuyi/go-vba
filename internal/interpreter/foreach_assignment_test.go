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
