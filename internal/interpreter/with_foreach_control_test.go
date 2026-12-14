package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestExitForInsideWithForEachStopsEnumerationAndRestoresReceiver(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"For Each item In items\n" +
			"  With target\n" +
			"    .Value = .Value + item\n" +
			"    If item = 2 Then Exit For\n" +
			"  End With\n" +
			"Next item\n" +
			"after = 9",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Exit For inside With nested in For Each: %v", err)
	}

	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 3 {
		t.Fatalf("target.Value = %v, %v; want 3", value, valueErr)
	}
	if collection.calls != 1 {
		t.Fatalf("VBAForEach calls = %d, want 1", collection.calls)
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 9 {
		t.Fatalf("after = %v, %v; want 9", after, valueErr)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries after Exit For", len(ctx.withStack))
	}
}

func TestNestedWithInsideForEachResumeNextPreservesBothReceivers(t *testing.T) {
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	inner := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(10)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"outerObject": runtime.ObjectValue(outer),
		"innerObject": runtime.ObjectValue(inner),
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"errorsSeen": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"  With outerObject\n" +
			"    With innerObject\n" +
			"      missingNestedWithVariable = item\n" +
			"      .Value = .Value + item\n" +
			"    End With\n" +
			"    .Value = .Value + item\n" +
			"  End With\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"errorsSeen = errorsSeen + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested With inside For Each with Resume Next: %v", err)
	}

	outerValue, err := outer.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := outerValue.Int64(); valueErr != nil || got != 3 {
		t.Fatalf("outer.Value = %v, %v; want 3", outerValue, valueErr)
	}
	innerValue, err := inner.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := innerValue.Int64(); valueErr != nil || got != 13 {
		t.Fatalf("inner.Value = %v, %v; want 13", innerValue, valueErr)
	}
	errorsSeen, err := ctx.Resolve("errorsSeen")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := errorsSeen.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("errorsSeen = %v, %v; want 2", errorsSeen, valueErr)
	}
	if collection.calls != 1 {
		t.Fatalf("VBAForEach calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries", len(ctx.withStack))
	}
}


func TestExitForInsideNestedWithForEachRestoresAllReceivers(t *testing.T) {
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	inner := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	for name, value := range map[string]runtime.Variant{
		"outerObject": runtime.ObjectValue(outer),
		"innerObject": runtime.ObjectValue(inner),
		"items":       runtime.ObjectValue(collection),
		"item":        runtime.Long(0),
		"after":       runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"For Each item In items\n" +
			"  With outerObject\n" +
			"    .Value = .Value + item\n" +
			"    With innerObject\n" +
			"      .Value = .Value + item\n" +
			"      If item = 2 Then Exit For\n" +
			"    End With\n" +
			"  End With\n" +
			"Next item\n" +
			"after = 17",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Exit For inside nested With in For Each: %v", err)
	}

	for name, object := range map[string]*withTestObject{"outer": outer, "inner": inner} {
		value, err := object.ReadMember("value")
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != 3 {
			t.Fatalf("%s.Value = %v, %v; want 3", name, value, valueErr)
		}
	}
	if collection.calls != 1 {
		t.Fatalf("VBAForEach calls = %d, want 1", collection.calls)
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 17 {
		t.Fatalf("after = %v, %v; want 17", after, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("nested With stacks leaked after Exit For: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


func TestNestedWithForEachResumeRetriesFaultWithoutRecreatingEnumerator(t *testing.T) {
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	inner := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2),
	}}
	for name, value := range map[string]runtime.Variant{
		"outerObject":  runtime.ObjectValue(outer),
		"innerObject":  runtime.ObjectValue(inner),
		"items":        runtime.ObjectValue(collection),
		"item":         runtime.Long(0),
		"divisor":      runtime.Long(0),
		"bodyCount":    runtime.Long(0),
		"tailCount":    runtime.Long(0),
		"handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"  bodyCount = bodyCount + 1\n" +
			"  With outerObject\n" +
			"    With innerObject\n" +
			"      .Value = .Value + item / divisor\n" +
			"    End With\n" +
			"    .Value = .Value + item\n" +
			"  End With\n" +
			"  tailCount = tailCount + 1\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested With For Each Resume retry: %v", err)
	}

	for name, want := range map[string]int64{"outer": 3, "inner": 3} {
		object := map[string]*withTestObject{"outer": outer, "inner": inner}[name]
		value, err := object.ReadMember("value")
		if err != nil {
			t.Fatal(err)
		}
		// inner accumulates through VBA "/", which always yields Double.
		if got, valueErr := value.Float64(); valueErr != nil || int64(got) != want {
			t.Errorf("%s.Value = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]int64{
		"bodyCount": 2, "tailCount": 2, "handlerCalls": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("nested With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("successful Resume retained a stale loop continuation")
	}
}


func TestNestedWithForEachResumeRetryReentersHandlerWithoutLosingEnumerator(t *testing.T) {
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	inner := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"outerObject":  runtime.ObjectValue(outer),
		"innerObject":  runtime.ObjectValue(inner),
		"items":        runtime.ObjectValue(collection),
		"item":         runtime.Long(0),
		"divisor":      runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"bodyCount":    runtime.Long(0),
		"tailCount":    runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"  bodyCount = bodyCount + 1\n" +
			"  With outerObject\n" +
			"    With innerObject\n" +
			"      .Value = .Value + item / divisor\n" +
			"    End With\n" +
			"    .Value = .Value + item\n" +
			"  End With\n" +
			"  tailCount = tailCount + 1\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"If handlerCount = 1 Then\n" +
			"  Resume\n" +
			"End If\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested With For Each Resume handler reentry: %v", err)
	}

	for name, want := range map[string]int64{"outer": 3, "inner": 3} {
		object := map[string]*withTestObject{"outer": outer, "inner": inner}[name]
		value, err := object.ReadMember("value")
		if err != nil {
			t.Fatal(err)
		}
		// inner accumulates through VBA "/", which always yields Double.
		if got, valueErr := value.Float64(); valueErr != nil || int64(got) != want {
			t.Errorf("%s.Value = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]int64{
		"handlerCount": 2, "bodyCount": 2, "tailCount": 2,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("nested With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 || ctx.resumeState.loopContinuation != nil {
		t.Errorf("successful retry retained stale Resume state: %+v", ctx.resumeState)
	}
}


func TestExitDoInsideForEachAndNestedWithUnwindsBothLoopsAndReceivers(t *testing.T) {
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
		"bodyCount": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"Do While True\n" +
			"  For Each item In items\n" +
			"    bodyCount = bodyCount + 1\n" +
			"    With outerObject\n" +
			"      .Value = .Value + item\n" +
			"      With innerObject\n" +
			"        .Value = .Value + item\n" +
			"        If item = 2 Then Exit Do\n" +
			"      End With\n" +
			"    End With\n" +
			"  Next item\n" +
			"Loop\n" +
			"after = 23",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Exit Do inside For Each and nested With: %v", err)
	}

	for name, object := range map[string]*withTestObject{"outer": outer, "inner": inner} {
		value, err := object.ReadMember("value")
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != 3 {
			t.Errorf("%s.Value = %v, %v; want 3", name, value, valueErr)
		}
	}
	bodyCount, err := ctx.Resolve("bodyCount")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := bodyCount.Int64(); valueErr != nil || got != 2 {
		t.Errorf("bodyCount = %v, %v; want 2", bodyCount, valueErr)
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 23 {
		t.Errorf("after = %v, %v; want 23", after, valueErr)
	}
	if collection.calls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("With stacks leaked after Exit Do: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("Exit Do retained a stale loop continuation")
	}
}
