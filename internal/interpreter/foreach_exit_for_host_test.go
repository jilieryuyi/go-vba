package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type exitForTrackingCollection struct {
	values []runtime.Variant
	providerCalls int
	enumerator *exitForTrackingEnumerator
}

func (c *exitForTrackingCollection) VBAForEach() (runtime.Enumerator, error) {
	c.providerCalls++
	c.enumerator = &exitForTrackingEnumerator{values: c.values}
	return c.enumerator, nil
}

type exitForTrackingEnumerator struct {
	values []runtime.Variant
	index int
	nextCalls int
}

func (e *exitForTrackingEnumerator) Next() (runtime.Variant, bool, error) {
	e.nextCalls++
	if e.index >= len(e.values) {
		return runtime.Empty(), false, nil
	}
	value := e.values[e.index]
	e.index++
	return value, true, nil
}

func TestForEachExitForStopsHostEnumeratorImmediately(t *testing.T) {
	collection := &exitForTrackingCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Empty(),
		"visited": runtime.Long(0),
		"afterLoop": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For Each item In items\n"+
			"  visited = visited + 1\n"+
			"  If item = 1 Then Exit For\n"+
			"Next item\n"+
			"afterLoop = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("For Each with Exit For: %v", err)
	}

	for name, want := range map[string]int64{"visited": 1, "afterLoop": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.providerCalls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1", collection.providerCalls)
	}
	if collection.enumerator == nil {
		t.Fatal("ForEach enumerator was not created")
	}
	if collection.enumerator.nextCalls != 1 || collection.enumerator.index != 1 {
		t.Errorf("enumerator state = %+v; want exactly one Next call and index 1", collection.enumerator)
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("loop/GoSub continuation leaked: %+v", ctx.resumeState)
	}
}

func TestNestedHostForEachExitForStopsOnlyInnerEnumerator(t *testing.T) {
	inner := &exitForTrackingCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	outer := &exitForTrackingCollection{values: []runtime.Variant{
		runtime.Long(10), runtime.Long(20),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"visits": runtime.Long(0),
		"afterInner": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For Each outerItem In outerItems\n"+
			"  For Each innerItem In innerItems\n"+
			"    visits = visits + 1\n"+
			"    If innerItem = 1 Then Exit For\n"+
			"  Next innerItem\n"+
			"  afterInner = afterInner + 1\n"+
			"Next outerItem",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested Host For Each with inner Exit For: %v", err)
	}
	for name, want := range map[string]int64{"visits": 2, "afterInner": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if outer.providerCalls != 1 || outer.enumerator == nil {
		t.Fatalf("outer provider calls/enumerator = %d/%v; want one provider and enumerator", outer.providerCalls, outer.enumerator)
	}
	if outer.enumerator.nextCalls != 3 || outer.enumerator.index != 2 {
		t.Errorf("outer enumerator state = %+v; want two values plus exhaustion", outer.enumerator)
	}
	if inner.providerCalls != 2 || inner.enumerator == nil {
		t.Fatalf("inner provider calls/enumerator = %d/%v; want one fresh enumerator per outer iteration", inner.providerCalls, inner.enumerator)
	}
	if inner.enumerator.nextCalls != 1 || inner.enumerator.index != 1 {
		t.Errorf("last inner enumerator state = %+v; want immediate stop after first value", inner.enumerator)
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("loop/GoSub continuation leaked: %+v", ctx.resumeState)
	}
}
