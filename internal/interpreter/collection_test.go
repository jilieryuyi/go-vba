package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestBuiltInCollectionSupportsMembersAndForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value, err := ctx.Resolve("__new_class__:Collection")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("items", value); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("total", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	for _, expression := range []string{"items.Add(4, \"a\")", "items.Add(6, \"b\")"} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
	}
	count, err := ctx.Evaluate(parseExpressionForContext("items.Count"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 2 {
		t.Fatalf("Count = %d, want 2", n)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("items.Item(\"b\")"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := item.Int64(); n != 6 {
		t.Fatalf("Item(key) = %d, want 6", n)
	}

	defaultItem, err := ctx.Evaluate(parseExpressionForContext("items(1)"))
	if err != nil {
		t.Fatalf("default Item(index): %v", err)
	}
	if n, _ := defaultItem.Int64(); n != 4 {
		t.Fatalf("default Item(index) = %d, want 4", n)
	}
	defaultKeyItem, err := ctx.Evaluate(parseExpressionForContext("items(\"b\")"))
	if err != nil {
		t.Fatalf("default Item(key): %v", err)
	}
	if n, _ := defaultKeyItem.Int64(); n != 6 {
		t.Fatalf("default Item(key) = %d, want 6", n)
	}
	if err := ctx.Execute(parseStatementsForContext("items(1) = 5")); err != nil {
		t.Fatalf("default Item Let assignment: %v", err)
	}
	updatedItem, err := ctx.Evaluate(parseExpressionForContext("items.Item(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := updatedItem.Int64(); n != 5 {
		t.Fatalf("updated Item(1) = %d, want 5", n)
	}

	if err := ctx.Execute(parseStatementsForContext("For Each item In items\n total = total + item\nNext item")); err != nil {
		t.Fatal(err)
	}
	total, _ := ctx.Variables.Get("total")
	if n, _ := total.Float64(); n != 11 {
		t.Fatalf("For Each total = %v, want 11", n)
	}

	if _, err := ctx.Evaluate(parseExpressionForContext("items.Remove(1)")); err != nil {
		t.Fatal(err)
	}
	count, err = ctx.Evaluate(parseExpressionForContext("items.Count"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 1 {
		t.Fatalf("Count after Remove = %d, want 1", n)
	}
}

func TestBuiltInCollectionForEachUsesStableEnumerationSnapshot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value, err := ctx.Resolve("__new_class__:Collection")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("items", value); err != nil {
		t.Fatal(err)
	}
	for _, nameValue := range []struct {
		name  string
		value runtime.Variant
	}{
		{name: "item", value: runtime.Empty()},
		{name: "visited", value: runtime.Long(0)},
		{name: "total", value: runtime.Long(0)},
	} {
		if err := ctx.DeclareVariable(nameValue.name, nameValue.value); err != nil {
			t.Fatal(err)
		}
	}
	for _, expression := range []string{"items.Add(1)", "items.Add(2)"} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext(
		"For Each item In items\n" +
			" visited = visited + 1\n" +
			" total = total + item\n" +
			" items.Add(9)\n" +
			"Next item",
	)); err != nil {
		t.Fatalf("For Each while mutating Collection: %v", err)
	}

	visited, _ := ctx.Variables.Get("visited")
	if got, _ := visited.Int64(); got != 2 {
		t.Fatalf("visited = %d, want snapshot size 2", got)
	}
	total, _ := ctx.Variables.Get("total")
	if got, _ := total.Int64(); got != 3 {
		t.Fatalf("total = %d, want original snapshot total 3", got)
	}
	count, err := ctx.Evaluate(parseExpressionForContext("items.Count"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := count.Int64(); got != 4 {
		t.Fatalf("Count after enumeration = %d, want 4", got)
	}
}
