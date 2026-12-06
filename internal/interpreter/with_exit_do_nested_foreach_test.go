package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Exit Do from a nested With scope inside For Each must unwind both With
// receivers and the Do continuation, while leaving the enclosing enumerator
// active for the next item.
func TestExitDoInsideNestedWithForEachRestoresReceiversAndEnumerator(t *testing.T) {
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
		"innerCount": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For Each item In items\n" +
			"  Do\n" +
			"    With outerObject\n" +
			"      .Value = .Value + item\n" +
			"      With innerObject\n" +
			"        .Value = .Value + item\n" +
			"        innerCount = innerCount + 1\n" +
			"        Exit Do\n" +
			"      End With\n" +
			"    End With\n" +
			"  Loop\n" +
			"Next item\n" +
			"after = 23",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Exit Do inside nested With in For Each: %v", err)
	}

	for name, object := range map[string]*withTestObject{"outer": outer, "inner": inner} {
		value, err := object.ReadMember("value")
		if err != nil {
			t.Fatalf("read %s.Value: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != 6 {
			t.Errorf("%s.Value = %v, %v; want 6", name, value, valueErr)
		}
	}
	for name, want := range map[string]int64{"innerCount": 3, "after": 23} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("With stacks leaked after Exit Do: values=%d cells=%d",
			len(ctx.withStack), len(ctx.withCellStack))
	}
}
