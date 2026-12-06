package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Exit For must target the nearest For even when that loop is nested in
// For Each and the statement is inside multiple With scopes.
func TestExitForInsideNestedWithAndForEachExitsNearestFor(t *testing.T) {
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	inner := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	for name, value := range map[string]runtime.Variant{
		"outerObject": runtime.ObjectValue(outer),
		"innerObject": runtime.ObjectValue(inner),
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"i": runtime.Long(0),
		"iterations": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For Each item In items\n" +
			"  For i = 1 To 3\n" +
			"    With outerObject\n" +
			"      .Value = .Value + item\n" +
			"      With innerObject\n" +
			"        .Value = .Value + item\n" +
			"        iterations = iterations + 1\n" +
			"        If i = 2 Then Exit For\n" +
			"      End With\n" +
			"    End With\n" +
			"  Next i\n" +
			"Next item\n" +
			"after = 31",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Exit For inside nested With and For Each: %v", err)
	}

	value, err := inner.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 12 {
		t.Errorf("inner.Value = %v, %v; want 12", value, valueErr)
	}
	outerValue, err := outer.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := outerValue.Int64(); valueErr != nil || got != 12 {
		t.Errorf("outer.Value = %v, %v; want 12", outerValue, valueErr)
	}
	for name, want := range map[string]int64{"iterations": 6, "after": 31} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}
