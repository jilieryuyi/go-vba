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

type testForEachCollection struct {
	values []runtime.Variant
	err    error
	calls  int
}

func (c *testForEachCollection) VBAForEach() (runtime.Enumerator, error) {
	c.calls++
	return &testForEachEnumerator{values: c.values, err: c.err}, nil
}

type testForEachEnumerator struct {
	values []runtime.Variant
	index  int
	err    error
}

func (e *testForEachEnumerator) Next() (runtime.Variant, bool, error) {
	if e.err != nil {
		return runtime.Variant{}, false, e.err
	}
	if e.index >= len(e.values) {
		return runtime.Empty(), false, nil
	}
	value := e.values[e.index]
	e.index++
	return value, true, nil
}

func TestForEachIteratesHostObject(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(4), runtime.Long(6), runtime.Long(8),
	}}
	_ = ctx.DeclareVariable("items", runtime.ObjectValue(collection))
	_ = ctx.DeclareVariable("total", runtime.Long(0))
	_ = ctx.DeclareVariable("item", runtime.Empty())

	if err := ctx.Execute(parseStatementsForContext(
		"For Each item In items\n total = total + item\nNext item",
	)); err != nil {
		t.Fatal(err)
	}
	total, _ := ctx.Variables.Get("total")
	got, _ := total.Float64()
	if got != 18 {
		t.Fatalf("total = %v, want 18", got)
	}
	item, _ := ctx.Variables.Get("item")
	last, _ := item.Int64()
	if last != 8 {
		t.Fatalf("final item = %d, want 8", last)
	}
}

func TestForEachHostObjectHonorsExitFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("items", runtime.ObjectValue(&testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}))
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
}

func TestForEachHostObjectPropagatesEnumeratorError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	expected := errors.New("enumeration failed")
	_ = ctx.DeclareVariable("items", runtime.ObjectValue(&testForEachCollection{err: expected}))
	_ = ctx.DeclareVariable("item", runtime.Empty())
	if err := ctx.Execute(parseStatementsForContext("For Each item In items\nNext")); !errors.Is(err, expected) {
		t.Fatalf("enumeration error = %v, want %v", err, expected)
	}
}


func TestForEachResumeRetriesCurrentItemWithoutRestartingEnumerator(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"divisor": runtime.Long(0),
		"count": runtime.Long(0),
		"total": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"count = count + 1\n" +
			"total = total + item / divisor\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should continue the active For Each enumerator: %v", err)
	}
	for name, want := range map[string]int64{"count": 3, "total": 6} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Fatalf("VBAForEach called %d times, want exactly once", collection.calls)
	}
}

func TestForEachResumeNextSkipsFaultAndPreservesEnumeratorPosition(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"divisor": runtime.Long(0),
		"count": runtime.Long(0),
		"total": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"count = count + 1\n" +
			"total = total + item / divisor\n" +
			"total = total + item\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should continue the active For Each enumerator: %v", err)
	}
	for name, want := range map[string]int64{"count": 3, "total": 6} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Fatalf("VBAForEach called %d times, want exactly once", collection.calls)
	}
}


func TestNestedForEachResumeComposesEnumerators(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	outer := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2),
	}}
	inner := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	for name, value := range map[string]runtime.Variant{
		"outers":   runtime.ObjectValue(outer),
		"inners":   runtime.ObjectValue(inner),
		"divisor":  runtime.Long(0),
		"count":    runtime.Long(0),
		"total":    runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"outerItem", "innerItem"} {
		if err := ctx.DeclareVariable(name, runtime.Empty()); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each outerItem In outers\n" +
			"  For Each innerItem In inners\n" +
			"    count = count + 1\n" +
			"    total = total + outerItem * innerItem / divisor\n" +
			"  Next innerItem\n" +
			"Next outerItem\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested For Each Resume: %v", err)
	}
	for name, want := range map[string]int64{"count": 6, "total": 18} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if outer.calls != 1 {
		t.Errorf("outer VBAForEach calls = %d, want 1", outer.calls)
	}
	if inner.calls != 2 {
		t.Errorf("inner VBAForEach calls = %d, want 2 (once per outer iteration)", inner.calls)
	}
}


func TestForEachContainingDoResumeRestoresBothLoopLevels(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":       runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"divisor":     runtime.Long(0),
		"innerCount":  runtime.Long(0),
		"bodyCount":   runtime.Long(0),
		"total":       runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("outerItem", runtime.Empty()); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each outerItem In items\n" +
			"  innerCount = 0\n" +
			"  Do While innerCount < 2\n" +
			"    innerCount = innerCount + 1\n" +
			"    bodyCount = bodyCount + 1\n" +
			"    total = total + outerItem / divisor\n" +
			"  Loop\n" +
			"Next outerItem\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("For Each containing Do Resume: %v", err)
	}
	for name, want := range map[string]int64{"bodyCount": 4, "total": 6} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

func TestDoContainingForEachResumeRestoresBothLoopLevels(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":      runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"divisor":    runtime.Long(0),
		"round":      runtime.Long(0),
		"bodyCount":  runtime.Long(0),
		"total":      runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("innerItem", runtime.Empty()); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While round < 2\n" +
			"  round = round + 1\n" +
			"  For Each innerItem In items\n" +
			"    bodyCount = bodyCount + 1\n" +
			"    total = total + round * innerItem / divisor\n" +
			"  Next innerItem\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Do containing For Each Resume: %v", err)
	}
	for name, want := range map[string]int64{"bodyCount": 6, "total": 18} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestNestedForEachResumeHonorsInnerExitFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outers":  runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"inners":  runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"divisor": runtime.Long(0),
		"count":   runtime.Long(0),
		"total":   runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"outerItem", "innerItem"} {
		if err := ctx.DeclareVariable(name, runtime.Empty()); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each outerItem In outers\n" +
			"  For Each innerItem In inners\n" +
			"    count = count + 1\n" +
			"    total = total + outerItem * innerItem / divisor\n" +
			"    If innerItem = 2 Then Exit For\n" +
			"  Next innerItem\n" +
			"Next outerItem\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested For Each Resume with Exit For: %v", err)
	}
	for name, want := range map[string]int64{"count": 4, "total": 9} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestForContainingForEachResumeRestoresBothLoopLevels(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":      runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"divisor":    runtime.Long(0),
		"outerIndex": runtime.Long(0),
		"count":      runtime.Long(0),
		"total":      runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("innerItem", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For outerIndex = 1 To 2\n" +
			"  For Each innerItem In items\n" +
			"    count = count + 1\n" +
			"    total = total + outerIndex * innerItem / divisor\n" +
			"  Next innerItem\n" +
			"Next outerIndex\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("For containing For Each Resume: %v", err)
	}
	for name, want := range map[string]int64{"count": 4, "total": 9} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

func TestDoContainingForEachResumeHonorsExitDo(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":      runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"divisor":    runtime.Long(0),
		"bodyCount":  runtime.Long(0),
		"total":      runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While True\n" +
			"  For Each item In items\n" +
			"    bodyCount = bodyCount + 1\n" +
			"    total = total + item / divisor\n" +
			"    If item = 2 Then Exit Do\n" +
			"  Next item\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Do containing For Each Resume with Exit Do: %v", err)
	}
	for name, want := range map[string]int64{"bodyCount": 2, "total": 3} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestForEachContainingForResumeRestoresBothLoopLevels(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":      runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"divisor":    runtime.Long(0),
		"innerIndex": runtime.Long(0),
		"count":      runtime.Long(0),
		"total":      runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("outerItem", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each outerItem In items\n" +
			"  For innerIndex = 1 To 2\n" +
			"    count = count + 1\n" +
			"    total = total + outerItem * innerIndex / divisor\n" +
			"  Next innerIndex\n" +
			"Next outerItem\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("For Each containing For Resume: %v", err)
	}
	for name, want := range map[string]int64{"count": 4, "total": 9} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestForResumeContinuationFaultReentersErrorHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"count":   runtime.Long(0),
		"hits":    runtime.Long(0),
		"firstErrNumber": runtime.Long(0),
		"secondErrNumber": runtime.Long(0),
		"afterErrNumber": runtime.Long(int32(-1)),
		"total":   runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("i", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For i = 1 To 2\n" +
			"  count = count + 1\n" +
			"  divisor = 0\n" +
			"  total = total + i / divisor\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"If hits = 0 Then\n" +
			"  firstErrNumber = Err.Number\n" +
			"Else\n" +
			"  secondErrNumber = Err.Number\n" +
			"End If\n" +
			"hits = hits + 1\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:\n" +
			"afterErrNumber = Err.Number",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute after continuation fault: %v", err)
	}
	for name, want := range map[string]int64{"count": 2, "hits": 2, "total": 3, "firstErrNumber": runtime.ErrNumberDivisionByZero, "secondErrNumber": runtime.ErrNumberDivisionByZero, "afterErrNumber": 0} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

func TestForEachResumeNextContinuesOuterEnumeratorAfterInnerFault(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":     runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"divisor":   runtime.Long(0),
		"count":     runtime.Long(0),
		"total":     runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"  count = count + 1\n" +
			"  total = total + item / divisor\n" +
			"  total = total + 10\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute with Resume Next: %v", err)
	}
	for name, want := range map[string]int64{"count": 3, "total": 35} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestDoContainingForEachResumeNextPreservesBothLoopLevels(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"round": runtime.Long(0),
		"divisor": runtime.Long(0),
		"count": runtime.Long(0),
		"hits": runtime.Long(0),
		"total": runtime.Long(0),
		"lastErrNumber": runtime.Long(0),
		"afterErrNumber": runtime.Long(int32(-1)),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil { t.Fatal(err) }
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil { t.Fatal(err) }
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While round < 2\n" +
			"  round = round + 1\n" +
			"  For Each item In items\n" +
			"    count = count + 1\n" +
			"    divisor = 0\n" +
			"    total = total + item / divisor\n" +
			"    total = total + 10\n" +
			"  Next item\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"hits = hits + 1\n" +
			"lastErrNumber = Err.Number\n" +
			"Resume Next\n" +
			"Done:\n" +
			"afterErrNumber = Err.Number",
	)
	if err := ctx.Execute(program); err != nil { t.Fatalf("Do/For Each Resume Next: %v", err) }
	for name, want := range map[string]int64{"round": 2, "count": 6, "hits": 6, "total": 60, "lastErrNumber": runtime.ErrNumberDivisionByZero, "afterErrNumber": 0} {
		value, err := ctx.Resolve(name)
		if err != nil { t.Fatal(err) }
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) { t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want) }
	}
}


func TestForEachContainingDoResumeNextPreservesBothLoopLevels(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":         runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"innerCount":    runtime.Long(0),
		"divisor":       runtime.Long(0),
		"count":         runtime.Long(0),
		"hits":          runtime.Long(0),
		"total":         runtime.Long(0),
		"lastErrNumber": runtime.Long(0),
		"afterErrNumber": runtime.Long(int32(-1)),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"  innerCount = 0\n" +
			"  Do While innerCount < 2\n" +
			"    innerCount = innerCount + 1\n" +
			"    count = count + 1\n" +
			"    total = total + item / divisor\n" +
			"    total = total + 10\n" +
			"  Loop\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"hits = hits + 1\n" +
			"lastErrNumber = Err.Number\n" +
			"Resume Next\n" +
			"Done:\n" +
			"afterErrNumber = Err.Number",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("For Each/Do Resume Next: %v", err)
	}

	for name, want := range map[string]int64{
		"innerCount":     2,
		"count":          4,
		"hits":           4,
		"total":          40,
		"lastErrNumber":  runtime.ErrNumberDivisionByZero,
		"afterErrNumber": 0,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestNestedForEachRepeatedResumeFaultHonorsInnerExitFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outers": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"inners": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"divisor": runtime.Long(0),
		"count": runtime.Long(0),
		"total": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"outerItem", "innerItem"} {
		if err := ctx.DeclareVariable(name, runtime.Empty()); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each outerItem In outers\n" +
			"  For Each innerItem In inners\n" +
			"    count = count + 1\n" +
			"    total = total + outerItem * innerItem / divisor\n" +
			"    If innerItem = 2 Then Exit For\n" +
			"  Next innerItem\n" +
			"Next outerItem\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"If handlerCalls = 2 Then\n" +
			"  divisor = 1\n" +
			"Else\n" +
			"  divisor = 0\n" +
			"End If\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested repeated Resume fault with inner Exit For: %v", err)
	}
	for name, want := range map[string]int64{"count": 4, "total": 9, "handlerCalls": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("nested repeated Resume with Exit For left a stale continuation")
	}
}


func TestDoContainingForEachRepeatedResumeFaultHonorsExitDo(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"divisor": runtime.Long(0),
		"bodyCount": runtime.Long(0),
		"total": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While True\n" +
			"  For Each item In items\n" +
			"    bodyCount = bodyCount + 1\n" +
			"    total = total + item / divisor\n" +
			"    If item = 2 Then Exit Do\n" +
			"  Next item\n" +
		"Loop\n" +
		"GoTo Done\n" +
		"Handler:\n" +
		"handlerCalls = handlerCalls + 1\n" +
		"If handlerCalls = 2 Then\n" +
		"  divisor = 1\n" +
		"Else\n" +
		"  divisor = 0\n" +
		"End If\n" +
		"Resume\n" +
		"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Do containing For Each repeated Resume fault with Exit Do: %v", err)
	}
	for name, want := range map[string]int64{"bodyCount": 2, "total": 3, "handlerCalls": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("Do Exit Do after repeated nested Resume left a stale continuation")
	}
}

func TestNestedForEachResumeNextHonorsInnerExitFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outers":      runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"inners":      runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"divisor":     runtime.Long(0),
		"count":       runtime.Long(0),
		"total":       runtime.Long(0),
		"handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"outerItem", "innerItem"} {
		if err := ctx.DeclareVariable(name, runtime.Empty()); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each outerItem In outers\n" +
			"  For Each innerItem In inners\n" +
			"    count = count + 1\n" +
			"    total = total + outerItem * innerItem / divisor\n" +
			"    If innerItem = 2 Then Exit For\n" +
			"  Next innerItem\n" +
			"Next outerItem\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested For Each Resume Next with inner Exit For: %v", err)
	}
	for name, want := range map[string]int64{"count": 4, "total": 0, "handlerCalls": 4} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("nested Resume Next with inner Exit For left a stale continuation")
	}
}

func TestDoContainingForEachResumeNextHonorsExitDo(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":       runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"divisor":     runtime.Long(0),
		"bodyCount":   runtime.Long(0),
		"total":       runtime.Long(0),
		"handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While True\n" +
			"  For Each item In items\n" +
			"    bodyCount = bodyCount + 1\n" +
			"    total = total + item / divisor\n" +
			"    If item = 2 Then Exit Do\n" +
			"  Next item\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Do containing For Each Resume Next with Exit Do: %v", err)
	}
	for name, want := range map[string]int64{"bodyCount": 2, "total": 0, "handlerCalls": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("Do Resume Next with nested Exit Do left a stale continuation")
	}
}


func TestForContainingForEachResumeNextPreservesBothLoopLevels(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2),
	}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"outerIndex": runtime.Long(0),
		"item": runtime.Long(0),
		"count": runtime.Long(0),
		"tailCount": runtime.Long(0),
		"outerCount": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For outerIndex = 1 To 2\n" +
			"  For Each item In items\n" +
			"    count = count + 1\n" +
			"    If outerIndex = 1 Then\n" +
			"      If item = 1 Then\n" +
			"        missingInsideMixedLoops = 1\n" +
			"      End If\n" +
			"    End If\n" +
			"    tailCount = tailCount + 1\n" +
			"  Next item\n" +
			"  outerCount = outerCount + 1\n" +
			"Next outerIndex\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should restore mixed For/For Each continuations: %v", err)
	}

	for name, want := range map[string]int64{
		"count": 4,
		"tailCount": 4,
		"outerCount": 2,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 2 {
		t.Fatalf("VBAForEach called %d times, want once per outer iteration (2)", collection.calls)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after mixed-loop Resume Next")
	}
}


func TestForEachGoSubResumeRetriesTwiceWithoutRestartingEnumerator(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	for name, value := range map[string]runtime.Variant{
		"items":        runtime.ObjectValue(collection),
		"divisor":      runtime.Long(0),
		"visits":       runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"quotient":     runtime.Long(0),
		"workerTail":   runtime.Long(0),
		"afterCall":    runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"  visits = visits + 1\n" +
			"  GoSub Worker\n" +
			"  afterCall = afterCall + item\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Worker:\n" +
			"  quotient = quotient + item / divisor\n" +
			"  workerTail = workerTail + 1\n" +
			"  Return\n" +
			"Handler:\n" +
			"  handlerCount = handlerCount + 1\n" +
			"  If handlerCount = 1 Then Resume\n" +
			"  divisor = 1\n" +
			"  Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("repeated Resume inside For Each GoSub: %v", err)
	}

	for name, want := range map[string]int64{
		"visits": 3, "handlerCount": 2, "quotient": 6,
		"workerTail": 3, "afterCall": 6,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Fatalf("VBAForEach called %d times, want exactly once", collection.calls)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after repeated Resume")
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


var errForEachProviderPartialFailure = errors.New("For Each provider failed after allocating enumerator")

type partialForEachProvider struct {
	enumerator runtime.Enumerator
	err        error
}

func (p *partialForEachProvider) VBAForEach() (runtime.Enumerator, error) {
	return p.enumerator, p.err
}

type partialForEachEnumerator struct {
	closeCalls int
	failFirst  bool
}

func (*partialForEachEnumerator) Next() (runtime.Variant, bool, error) {
	return runtime.Empty(), false, nil
}

func (e *partialForEachEnumerator) Close() error {
	e.closeCalls++
	if e.failFirst && e.closeCalls == 1 {
		return errors.New("transient partial enumerator rollback failure")
	}
	return nil
}

func TestForEachProviderPartialEnumeratorIsClosedOnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	enumerator := &partialForEachEnumerator{}
	provider := &partialForEachProvider{enumerator: enumerator, err: errForEachProviderPartialFailure}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(provider)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("For Each item In items\nNext item")); !errors.Is(err, errForEachProviderPartialFailure) {
		t.Fatalf("For Each error = %v, want provider error", err)
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("partial enumerator Close calls = %d, want 1 immediate rollback", enumerator.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close: %v", err)
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("partial enumerator Close calls after Context.Close = %d, want no redundant retry", enumerator.closeCalls)
	}
}

func TestForEachProviderRetainsFailedPartialEnumeratorRollback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	enumerator := &partialForEachEnumerator{failFirst: true}
	provider := &partialForEachProvider{enumerator: enumerator, err: errForEachProviderPartialFailure}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(provider)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("For Each item In items\nNext item")); !errors.Is(err, errForEachProviderPartialFailure) {
		t.Fatalf("For Each error = %v, want provider error", err)
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("partial enumerator Close calls = %d, want 1 failed rollback", enumerator.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry: %v", err)
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("partial enumerator Close calls after Context.Close = %d, want 2", enumerator.closeCalls)
	}
}


var errForEachNextFailure = errors.New("enumerator Next failed")

type reentrantCloseForEachEnumerator struct {
	ctx             *EvaluationContext
	closeCalls      int
	nestedCloseErr  error
	lateCleanupRuns int
}

func (*reentrantCloseForEachEnumerator) Next() (runtime.Variant, bool, error) {
	return runtime.Empty(), false, errForEachNextFailure
}

func (e *reentrantCloseForEachEnumerator) Close() error {
	e.closeCalls++
	if e.closeCalls == 1 {
		e.nestedCloseErr = e.ctx.Close()
		e.ctx.retainPendingEnumeratorCleanup(func() error {
			e.lateCleanupRuns++
			return nil
		})
	}
	return nil
}

func TestForEachEnumeratorCloseReentrantContextClosePreservesLateCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	enumerator := &reentrantCloseForEachEnumerator{ctx: ctx}
	provider := &partialForEachProvider{enumerator: enumerator}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(provider)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("For Each item In items\nNext item")); !errors.Is(err, errForEachNextFailure) {
		t.Fatalf("For Each error = %v, want Next failure", err)
	}
	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ErrHostCleanupPending for late cleanup", err)
	}
	if !errors.Is(enumerator.nestedCloseErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("nested Context.Close error = %v, want ErrEvaluationContextCloseReentrant", enumerator.nestedCloseErr)
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("Enumerator.Close calls after first Context.Close = %d, want 1", enumerator.closeCalls)
	}
	if enumerator.lateCleanupRuns != 0 {
		t.Fatalf("late cleanup ran during detached batch = %d, want 0", enumerator.lateCleanupRuns)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close: %v", err)
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("Enumerator.Close calls after retry = %d, want 1", enumerator.closeCalls)
	}
	if enumerator.lateCleanupRuns != 1 {
		t.Fatalf("late cleanup runs after retry = %d, want 1", enumerator.lateCleanupRuns)
	}
}


type panicRetryForEachEnumerator struct {
	closeCalls int
}

func (*panicRetryForEachEnumerator) Next() (runtime.Variant, bool, error) {
	return runtime.Empty(), false, errForEachNextFailure
}

func (e *panicRetryForEachEnumerator) Close() error {
	e.closeCalls++
	if e.closeCalls == 1 {
		panic("transient Enumerator.Close panic")
	}
	return nil
}

func TestForEachEnumeratorClosePanicIsRetriedByContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	enumerator := &panicRetryForEachEnumerator{}
	provider := &partialForEachProvider{enumerator: enumerator}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(provider)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("For Each item In items\nNext item")); !errors.Is(err, errForEachNextFailure) {
		t.Fatalf("For Each error = %v, want Next failure", err)
	}
	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ErrHostCleanupPending", err)
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("Enumerator.Close calls after first Context.Close = %d, want 1", enumerator.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close: %v", err)
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("Enumerator.Close calls after retry = %d, want 2", enumerator.closeCalls)
	}
}

type lifecycleForEachCollection struct {
	enumerator *lifecycleForEachEnumerator
	err        error
}

func (c *lifecycleForEachCollection) VBAForEach() (runtime.Enumerator, error) {
	return c.enumerator, c.err
}

type lifecycleForEachEnumerator struct {
	values       []runtime.Variant
	index        int
	closeCalls   int
	closeFailures int
	closePanics  int
	closeErr     error
}

func (e *lifecycleForEachEnumerator) Next() (runtime.Variant, bool, error) {
	if e.index >= len(e.values) {
		return runtime.Empty(), false, nil
	}
	value := e.values[e.index]
	e.index++
	return value, true, nil
}

func (e *lifecycleForEachEnumerator) Close() error {
	e.closeCalls++
	if e.closePanics > 0 {
		e.closePanics--
		panic("transient enumerator close panic")
	}
	if e.closeFailures > 0 {
		e.closeFailures--
		return e.closeErr
	}
	return nil
}

func newLifecycleForEachContext(t *testing.T, collection *lifecycleForEachCollection) *EvaluationContext {
	t.Helper()
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(collection)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	return ctx
}

func TestForEachClosesHostEnumeratorAfterNormalExhaustionAndExitFor(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "exhaustion", body: "For Each item In items\nNext item"},
		{name: "Exit For", body: "For Each item In items\nExit For\nNext item"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enumerator := &lifecycleForEachEnumerator{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
			ctx := newLifecycleForEachContext(t, &lifecycleForEachCollection{enumerator: enumerator})
			if err := ctx.Execute(parseStatementsForContext(tc.body)); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if enumerator.closeCalls != 1 {
				t.Fatalf("Close calls = %d, want 1", enumerator.closeCalls)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("Context.Close: %v", err)
			}
			if enumerator.closeCalls != 1 {
				t.Fatalf("Context.Close repeated successful enumerator release: calls=%d", enumerator.closeCalls)
			}
		})
	}
}

func TestForEachCloseFailureTransfersEnumeratorCleanupToContextRetry(t *testing.T) {
	closeErr := errors.New("transient enumerator close failure")
	enumerator := &lifecycleForEachEnumerator{
		values:        []runtime.Variant{runtime.Long(1)},
		closeFailures: 1,
		closeErr:      closeErr,
	}
	ctx := newLifecycleForEachContext(t, &lifecycleForEachCollection{enumerator: enumerator})

	if err := ctx.Execute(parseStatementsForContext("For Each item In items\nNext item")); !errors.Is(err, closeErr) {
		t.Fatalf("Execute error = %v, want close failure %v", err, closeErr)
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("initial Close calls = %d, want 1", enumerator.closeCalls)
	}
	if got := len(ctx.HostEnumeratorCleanupErrors()); got != 0 {
		t.Fatalf("context cleanup error history before retry = %d, want 0", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry transferred enumerator cleanup: %v", err)
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("total Close calls = %d, want 2", enumerator.closeCalls)
	}
	if got := len(ctx.HostEnumeratorCleanupErrors()); got != 0 {
		t.Fatalf("context cleanup error history after successful retry = %d, want 0", got)
	}
}


func TestForEachResumeRetriesOnlyFailedTerminalEnumeratorClose(t *testing.T) {
	closeErr := errors.New("transient terminal enumerator close failure")
	enumerator := &lifecycleForEachEnumerator{
		values:        []runtime.Variant{runtime.Long(7)},
		closeFailures: 1,
		closeErr:      closeErr,
	}
	collection := &lifecycleForEachCollection{enumerator: enumerator}
	ctx := newLifecycleForEachContext(t, collection)
	for name, value := range map[string]runtime.Variant{
		"bodyCount":   runtime.Long(0),
		"handlerCount": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n"+
			"For Each item In items\n"+
			"  bodyCount = bodyCount + 1\n"+
			"Next item\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"  handlerCount = handlerCount + 1\n"+
			"  Resume\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume after terminal enumerator Close failure: %v", err)
	}
	for name, want := range map[string]int64{"bodyCount": 1, "handlerCount": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, err, want)
		}
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("Close calls = %d, want initial failure plus one Resume retry", enumerator.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close: %v", err)
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("Context.Close repeated successful Resume release: calls=%d", enumerator.closeCalls)
	}
}

func TestForEachResumeNextRetainsFailedTerminalCloseForContextTeardown(t *testing.T) {
	closeErr := errors.New("transient terminal enumerator close failure")
	enumerator := &lifecycleForEachEnumerator{
		values:        []runtime.Variant{runtime.Long(11)},
		closeFailures: 1,
		closeErr:      closeErr,
	}
	ctx := newLifecycleForEachContext(t, &lifecycleForEachCollection{enumerator: enumerator})
	for name, value := range map[string]runtime.Variant{
		"bodyCount": runtime.Long(0),
		"after":     runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n"+
			"For Each item In items\n"+
			"  bodyCount = bodyCount + 1\n"+
			"Next item\n"+
			"after = 19\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"  Resume Next\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next after terminal enumerator Close failure: %v", err)
	}
	for name, want := range map[string]int64{"bodyCount": 1, "after": 19} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, err, want)
		}
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("Close calls before teardown = %d, want 1 (Resume Next must not retry)", enumerator.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry retained enumerator cleanup: %v", err)
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("total Close calls = %d, want 2", enumerator.closeCalls)
	}
}


func TestForEachProviderPartialAcquisitionClosePanicTransfersCleanupToContext(t *testing.T) {
	providerErr := errors.New("provider failed after allocating enumerator")
	enumerator := &lifecycleForEachEnumerator{
		values:      []runtime.Variant{runtime.Long(23)},
		closePanics: 1,
	}
	collection := &lifecycleForEachCollection{enumerator: enumerator, err: providerErr}
	ctx := newLifecycleForEachContext(t, collection)

	err := ctx.Execute(parseStatementsForContext("For Each item In items\nNext item"))
	if !errors.Is(err, providerErr) {
		t.Fatalf("Execute error = %v, want provider error %v", err, providerErr)
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("initial rollback Close calls = %d, want 1", enumerator.closeCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry panic-interrupted partial acquisition cleanup: %v", err)
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("total Close calls = %d, want 2", enumerator.closeCalls)
	}
	if got := len(ctx.HostEnumeratorCleanupErrors()); got != 0 {
		t.Fatalf("cleanup error history after successful retry = %d, want 0", got)
	}
}

func TestGoToIntoForEachBodyRunsTailThenRaisesErrorNinetyTwo(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("items", runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)})); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"item": runtime.Long(0), "visited": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"GoTo Inside\n" +
			"For Each item In items\n" +
			"Inside:\n" +
			"visited = visited + 1\n" +
			"Next item\n",
	)
	err := ctx.Execute(program)
	if !errors.Is(err, ErrForLoopNotInitialized) {
		t.Fatalf("Execute error = %v, want ErrForLoopNotInitialized", err)
	}
	value, readErr := ctx.Variables.Get("visited")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, _ := value.Int64(); got != 1 {
		t.Fatalf("visited = %v, want 1 statement executed before the implicit Next", value)
	}
}


func TestGoToOutOfForEachClosesEnumeratorAndSkipsRemainingElements(t *testing.T) {
	for _, tc := range []struct {
		name string
		jump string
	}{
		{name: "direct", jump: "GoTo Finished"},
		{name: "computed On GoTo", jump: "On 1 GoTo Finished"},
		{name: "nested If", jump: "If True Then\nGoTo Finished\nEnd If"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enumerator := &lifecycleForEachEnumerator{
				values: []runtime.Variant{runtime.Long(11), runtime.Long(22), runtime.Long(33)},
			}
			ctx := newLifecycleForEachContext(t, &lifecycleForEachCollection{enumerator: enumerator})
			for name, value := range map[string]runtime.Variant{
				"bodyCount": runtime.Long(0),
				"afterLoop": runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatal(err)
				}
			}

			program := parseStatementsForContext(
				"For Each item In items\n" +
					"bodyCount = bodyCount + 1\n" +
					tc.jump + "\n" +
					"bodyCount = bodyCount + 100\n" +
					"Next item\n" +
					"Finished:\n" +
					"afterLoop = 77",
			)
			if err := ctx.Execute(program); err != nil {
				t.Fatalf("GoTo out of For Each: %v", err)
			}

			for name, want := range map[string]int64{"bodyCount": 1, "afterLoop": 77} {
				value, err := ctx.Variables.Get(name)
				if err != nil {
					t.Fatal(err)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
			if enumerator.index != 1 {
				t.Errorf("enumerator advanced to index %d, want 1", enumerator.index)
			}
			if enumerator.closeCalls != 1 {
				t.Errorf("enumerator Close calls = %d, want 1", enumerator.closeCalls)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("Context.Close: %v", err)
			}
			if enumerator.closeCalls != 1 {
				t.Errorf("Context.Close repeated enumerator release: calls=%d", enumerator.closeCalls)
			}
		})
	}
}
