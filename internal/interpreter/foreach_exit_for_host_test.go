package interpreter

import (
	"errors"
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
	if e.closed && e.failNextAfterClose {
		return runtime.Empty(), false, errors.New("Next called after enumerator Close")
	}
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

type closeTrackingForEachCollection struct {
	values []runtime.Variant
	providerCalls int
	enumerator *closeTrackingEnumerator
	enumerators []*closeTrackingEnumerator
	closeErr error
	closeLabel string
	closeOrder *[]string
	failNextAfterClose bool
}

func (c *closeTrackingForEachCollection) VBAForEach() (runtime.Enumerator, error) {
	c.providerCalls++
	c.enumerator = &closeTrackingEnumerator{values: c.values, closeErr: c.closeErr, closeLabel: c.closeLabel, closeOrder: c.closeOrder, failNextAfterClose: c.failNextAfterClose}
	c.enumerators = append(c.enumerators, c.enumerator)
	return c.enumerator, nil
}

type closeTrackingEnumerator struct {
	values []runtime.Variant
	index int
	nextCalls int
	closeCalls int
	closeErr error
	closeLabel string
	closeOrder *[]string
	failNextAfterClose bool
	closed bool
}

func (e *closeTrackingEnumerator) Next() (runtime.Variant, bool, error) {
	e.nextCalls++
	if e.index >= len(e.values) {
		return runtime.Empty(), false, nil
	}
	value := e.values[e.index]
	e.index++
	return value, true, nil
}

func (e *closeTrackingEnumerator) Close() error {
	e.closeCalls++
	e.closed = true
	if e.closeOrder != nil {
		*e.closeOrder = append(*e.closeOrder, e.closeLabel)
	}
	if e.closeErr != nil {
		err := e.closeErr
		e.closeErr = nil
		return err
	}
	return nil
}

func TestHostForEachClosesEnumeratorOnNormalExhaustionAndExitFor(t *testing.T) {
	tests := []struct {
		name string
		body string
		wantNextCalls int
	}{
		{
			name: "normal exhaustion",
			body: "For Each item In items\n  visited = visited + 1\nNext item",
			wantNextCalls: 4,
		},
		{
			name: "Exit For",
			body: "For Each item In items\n  visited = visited + 1\n  Exit For\nNext item",
			wantNextCalls: 1,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			collection := &closeTrackingForEachCollection{values: []runtime.Variant{
				runtime.Long(1), runtime.Long(2), runtime.Long(3),
			}}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for name, value := range map[string]runtime.Variant{
				"items": runtime.ObjectValue(collection),
				"item": runtime.Empty(),
				"visited": runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatalf("declare %s: %v", name, err)
				}
			}
			if err := ctx.Execute(parseStatementsForContext(test.body)); err != nil {
				t.Fatalf("execute For Each: %v", err)
			}
			if collection.enumerator == nil {
				t.Fatal("enumerator was not created")
			}
			if collection.enumerator.nextCalls != test.wantNextCalls {
				t.Errorf("Next calls = %d, want %d", collection.enumerator.nextCalls, test.wantNextCalls)
			}
			if collection.enumerator.closeCalls != 1 {
				t.Errorf("Close calls = %d, want exactly 1", collection.enumerator.closeCalls)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close evaluation context: %v", err)
			}
			if collection.enumerator.closeCalls != 1 {
				t.Errorf("Close calls after context teardown = %d, want idempotent no-op after loop close", collection.enumerator.closeCalls)
			}
		})
	}
}

func TestHostForEachRetainsFailedEnumeratorCloseForContextTeardown(t *testing.T) {
	closeFailure := errors.New("transient enumerator close failure")
	collection := &closeTrackingForEachCollection{values: []runtime.Variant{runtime.Long(1)}, closeErr: closeFailure}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(collection)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext("For Each item In items\nNext item")
	// The enumerator fails its first Close and succeeds on the context retry.
	if err := ctx.Execute(program); err == nil {
		t.Fatal("expected enumerator close failure")
	} else if !errors.Is(err, closeFailure) {
		t.Fatalf("close error = %v, want %v", err, closeFailure)
	}
	if collection.enumerator == nil || collection.enumerator.closeCalls != 1 {
		t.Fatalf("enumerator close calls = %+v, want one failed attempt", collection.enumerator)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context teardown should retry failed enumerator close: %v", err)
	}
	if collection.enumerator.closeCalls != 2 {
		t.Errorf("enumerator close calls after retry = %d, want 2", collection.enumerator.closeCalls)
	}
}

func TestHostForEachCloseFailureResumeRetriesCloseWithoutReplayingLoop(t *testing.T) {
	closeFailure := errors.New("transient enumerator close failure")
	collection := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(7), runtime.Long(8)},
		closeErr: closeFailure,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Empty(),
		"visited": runtime.Long(0),
		"handlerCount": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n"+
			"For Each item In items\n"+
			"  visited = visited + 1\n"+
			"Next item\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"  handlerCount = handlerCount + 1\n"+
			"  Resume\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry only enumerator Close: %v", err)
	}
	for name, want := range map[string]int64{"visited": 2, "handlerCount": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.providerCalls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1 (Resume must not restart loop)", collection.providerCalls)
	}
	if collection.enumerator == nil || collection.enumerator.nextCalls != 3 {
		t.Fatalf("enumerator state = %+v, want two values and one exhaustion read", collection.enumerator)
	}
	if collection.enumerator.closeCalls != 2 {
		t.Errorf("Close calls = %d, want one failed attempt and one Resume retry", collection.enumerator.closeCalls)
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("loop cleanup continuation leaked after successful Resume")
	}
}

func TestHostForEachCloseFailureResumeNextSkipsCleanupErrorWithoutReplayingLoop(t *testing.T) {
	closeFailure := errors.New("transient enumerator close failure")
	collection := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(7), runtime.Long(8)},
		closeErr: closeFailure,
	}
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
		"On Error GoTo Handler\n"+
			"For Each item In items\n"+
			"  visited = visited + 1\n"+
			"Next item\n"+
			"afterLoop = 1\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"  Resume Next\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip only the cleanup error: %v", err)
	}
	for name, want := range map[string]int64{"visited": 2, "afterLoop": 1} {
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
	if collection.enumerator == nil || collection.enumerator.nextCalls != 3 {
		t.Fatalf("enumerator state = %+v, want terminal position", collection.enumerator)
	}
	if collection.enumerator.closeCalls != 1 {
		t.Errorf("Close calls = %d, want failed attempt retained for context teardown", collection.enumerator.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context teardown should retry skipped cleanup: %v", err)
	}
	if collection.enumerator.closeCalls != 2 {
		t.Errorf("Close calls after context teardown = %d, want retry", collection.enumerator.closeCalls)
	}
}

func TestNestedHostForEachClosesInnerEnumeratorsBeforeOuter(t *testing.T) {
	inner := &closeTrackingForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	outer := &closeTrackingForEachCollection{values: []runtime.Variant{runtime.Long(10), runtime.Long(20)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"visits": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"For Each outerItem In outerItems\n"+
			"  For Each innerItem In innerItems\n"+
			"    visits = visits + 1\n"+
			"  Next innerItem\n"+
			"Next outerItem",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute nested Host For Each: %v", err)
	}
	if outer.providerCalls != 1 || len(outer.enumerators) != 1 {
		t.Fatalf("outer provider/enumerator count = %d/%d, want 1/1", outer.providerCalls, len(outer.enumerators))
	}
	if inner.providerCalls != 2 || len(inner.enumerators) != 2 {
		t.Fatalf("inner provider/enumerator count = %d/%d, want 2/2", inner.providerCalls, len(inner.enumerators))
	}
	for i, enumerator := range inner.enumerators {
		if enumerator.closeCalls != 1 {
			t.Errorf("inner enumerator %d Close calls = %d, want 1", i, enumerator.closeCalls)
		}
		if enumerator.nextCalls != 3 {
			t.Errorf("inner enumerator %d Next calls = %d, want 3", i, enumerator.nextCalls)
		}
	}
	if outer.enumerator.closeCalls != 1 || outer.enumerator.nextCalls != 3 {
		t.Errorf("outer enumerator = %+v, want one Close and three Next calls", outer.enumerator)
	}
	value, err := ctx.Resolve("visits")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 4 {
		t.Errorf("visits = %v, %v; want 4", value, valueErr)
	}
}

func TestNestedHostForEachExitForClosesOnlyInnerThenContinuesOuter(t *testing.T) {
	inner := &closeTrackingForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}}
	outer := &closeTrackingForEachCollection{values: []runtime.Variant{runtime.Long(10), runtime.Long(20)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"visits": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"For Each outerItem In outerItems\n"+
			"  For Each innerItem In innerItems\n"+
			"    visits = visits + 1\n"+
			"    Exit For\n"+
			"  Next innerItem\n"+
			"Next outerItem",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute nested Host For Each with inner Exit For: %v", err)
	}
	if inner.providerCalls != 2 || len(inner.enumerators) != 2 {
		t.Fatalf("inner provider/enumerator count = %d/%d, want 2/2", inner.providerCalls, len(inner.enumerators))
	}
	for i, enumerator := range inner.enumerators {
		if enumerator.closeCalls != 1 || enumerator.nextCalls != 1 {
			t.Errorf("inner enumerator %d = %+v, want one Next and one Close", i, enumerator)
		}
	}
	if outer.providerCalls != 1 || outer.enumerator == nil {
		t.Fatalf("outer provider/enumerator = %d/%v, want one", outer.providerCalls, outer.enumerator)
	}
	if outer.enumerator.closeCalls != 1 || outer.enumerator.nextCalls != 3 {
		t.Errorf("outer enumerator = %+v, want three Next and one Close", outer.enumerator)
	}
	value, err := ctx.Resolve("visits")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 2 {
		t.Errorf("visits = %v, %v; want 2", value, valueErr)
	}
}

func TestNestedHostForEachFailedCleanupRetriesInnerBeforeOuter(t *testing.T) {
	order := []string{}
	closeFailure := errors.New("first Close fails")
	inner := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(1)},
		closeErr: closeFailure,
		closeLabel: "inner",
		closeOrder: &order,
	}
	outer := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(10)},
		closeErr: closeFailure,
		closeLabel: "outer",
		closeOrder: &order,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"For Each outerItem In outerItems\n"+
			"  For Each innerItem In innerItems\n"+
			"  Next innerItem\n"+
			"Next outerItem",
	)
	if err := ctx.Execute(program); err == nil || !errors.Is(err, closeFailure) {
		t.Fatalf("execute error = %v, want nested Close failure", err)
	}
	if len(order) != 1 || order[0] != "inner" {
		t.Fatalf("initial Close order = %v, want [inner]", order)
	}
	if len(ctx.pendingEnumeratorCleanup) != 2 {
		t.Fatalf("pending enumerator cleanups = %d, want inner and outer", len(ctx.pendingEnumeratorCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context cleanup retry: %v", err)
	}
	want := []string{"inner", "inner", "outer"}
	if len(order) != len(want) {
		t.Fatalf("Close order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Errorf("Close order = %v, want %v", order, want)
			break
		}
	}
	if len(ctx.pendingEnumeratorCleanup) != 0 {
		t.Errorf("pending enumerator cleanup leaked: %d", len(ctx.pendingEnumeratorCleanup))
	}
}


func TestHostForEachExitForCloseFailureResumeNextRetainsCleanup(t *testing.T) {
	closeFailure := errors.New("Exit For enumerator close failure")
	collection := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(7), runtime.Long(8), runtime.Long(9)},
		closeErr: closeFailure,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Empty(),
		"visited": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"handlerCount": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n"+
			"For Each item In items\n"+
			"  visited = visited + 1\n"+
			"  Exit For\n"+
			"Next item\n"+
			"afterLoop = 1\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"  handlerCount = handlerCount + 1\n"+
			"  Resume Next\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next after Exit For cleanup failure: %v", err)
	}

	for name, want := range map[string]int64{
		"visited": 1,
		"afterLoop": 1,
		"handlerCount": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.providerCalls != 1 {
		t.Fatalf("VBAForEach calls = %d, want 1", collection.providerCalls)
	}
	if collection.enumerator == nil || collection.enumerator.nextCalls != 1 || collection.enumerator.index != 1 {
		t.Fatalf("enumerator state = %+v, want one fetched item and no further Next", collection.enumerator)
	}
	if collection.enumerator.closeCalls != 1 {
		t.Fatalf("Close calls before context teardown = %d, want one failed attempt", collection.enumerator.closeCalls)
	}
	if len(ctx.pendingEnumeratorCleanup) != 1 {
		t.Fatalf("pending enumerator cleanup = %d, want one retained obligation", len(ctx.pendingEnumeratorCleanup))
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("loop cleanup continuation leaked after Resume Next")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context teardown retry: %v", err)
	}
	if collection.enumerator.closeCalls != 2 {
		t.Errorf("Close calls after context teardown = %d, want exactly one retry", collection.enumerator.closeCalls)
	}
	if len(ctx.pendingEnumeratorCleanup) != 0 {
		t.Errorf("pending enumerator cleanup leaked after successful retry: %d", len(ctx.pendingEnumeratorCleanup))
	}
}


func TestHostForEachGoToOutClosesEnumeratorBeforeTarget(t *testing.T) {
	collection := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(1), runtime.Long(2)},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Empty(),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"For Each item In items\n" +
			"  GoTo Done\n" +
			"Next item\n" +
			"Done:\n" +
			"after = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoTo out of Host For Each: %v", err)
	}
	if collection.enumerator == nil {
		t.Fatal("For Each enumerator was not created")
	}
	if collection.enumerator.nextCalls != 1 {
		t.Errorf("Next calls = %d, want 1", collection.enumerator.nextCalls)
	}
	if collection.enumerator.closeCalls != 1 {
		t.Errorf("Close calls = %d, want immediate close before branch target", collection.enumerator.closeCalls)
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 1 {
		t.Errorf("after = %v, %v; want 1", after, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if collection.enumerator.closeCalls != 1 {
		t.Errorf("Close calls after context teardown = %d, want idempotent close", collection.enumerator.closeCalls)
	}
}

func TestHostForEachGoToOutCloseFailureResumePreservesBranch(t *testing.T) {
	closeFailure := errors.New("branch enumerator close failure")
	collection := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(1), runtime.Long(2)},
		closeErr: closeFailure,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Empty(),
		"handlerCount": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"  GoTo Done\n" +
			"Next item\n" +
			"Done:\n" +
			"after = 1\n" +
			"GoTo EndProgram\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"Resume\n" +
			"EndProgram:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry close then preserve GoTo: %v", err)
	}
	for name, want := range map[string]int64{"handlerCount": 1, "after": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.providerCalls != 1 || collection.enumerator == nil {
		t.Fatalf("provider/enumerator = %d/%v, want one acquisition", collection.providerCalls, collection.enumerator)
	}
	if collection.enumerator.closeCalls != 2 {
		t.Errorf("Close calls = %d, want failed close plus Resume retry", collection.enumerator.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestNestedHostForEachGoToOutClosesInnerBeforeOuter(t *testing.T) {
	order := []string{}
	inner := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(1), runtime.Long(2)},
		closeLabel: "inner",
		closeOrder: &order,
	}
	outer := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(10), runtime.Long(20)},
		closeLabel: "outer",
		closeOrder: &order,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"visits": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"For Each outerItem In outerItems\n" +
			"  For Each innerItem In innerItems\n" +
			"    visits = visits + 1\n" +
			"    GoTo Done\n" +
			"  Next innerItem\n" +
			"Next outerItem\n" +
			"Done:\n" +
			"after = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoTo out of nested Host For Each: %v", err)
	}
	if got, want := len(order), 2; got != want || order[0] != "inner" || order[1] != "outer" {
		t.Errorf("enumerator Close order = %v, want [inner outer]", order)
	}
	if inner.providerCalls != 1 || len(inner.enumerators) != 1 || inner.enumerators[0].nextCalls != 1 || inner.enumerators[0].closeCalls != 1 {
		t.Errorf("inner acquisition/state = calls:%d enumerators:%+v; want one yielded item and one Close", inner.providerCalls, inner.enumerators)
	}
	if outer.providerCalls != 1 || len(outer.enumerators) != 1 || outer.enumerators[0].nextCalls != 1 || outer.enumerators[0].closeCalls != 1 {
		t.Errorf("outer acquisition/state = calls:%d enumerators:%+v; want one yielded item and one Close", outer.providerCalls, outer.enumerators)
	}
	for name, want := range map[string]int64{"visits": 1, "after": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.pendingEnumeratorCleanup) != 0 {
		t.Errorf("pending enumerator cleanup = %d, want none", len(ctx.pendingEnumeratorCleanup))
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("loop/GoSub continuation leaked: %+v", ctx.resumeState)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if inner.enumerators[0].closeCalls != 1 || outer.enumerators[0].closeCalls != 1 {
		t.Error("context teardown retried already successful enumerator closes")
	}
}


func TestNestedHostForEachGoToCloseFailureResumeClosesInnerBeforeOuter(t *testing.T) {
	order := []string{}
	closeFailure := errors.New("inner enumerator close failed during GoTo")
	inner := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(1), runtime.Long(2)},
		closeErr: closeFailure,
		closeLabel: "inner",
		closeOrder: &order,
	}
	outer := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(10), runtime.Long(20)},
		closeLabel: "outer",
		closeOrder: &order,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"handlerCount": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each outerItem In outerItems\n" +
			"  For Each innerItem In innerItems\n" +
			"    GoTo Done\n" +
			"  Next innerItem\n" +
			"Next outerItem\n" +
			"Done:\n" +
			"after = 1\n" +
			"GoTo EndProgram\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"Resume\n" +
			"EndProgram:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should finish inner cleanup and preserve GoTo: %v", err)
	}
	if len(order) != 3 || order[0] != "inner" || order[1] != "inner" || order[2] != "outer" {
		t.Errorf("enumerator Close order = %v, want [inner inner outer]", order)
	}
	if inner.providerCalls != 1 || len(inner.enumerators) != 1 || inner.enumerators[0].closeCalls != 2 {
		t.Errorf("inner enumerator acquisitions/state = %d/%+v; want one acquisition and failed+successful Close", inner.providerCalls, inner.enumerators)
	}
	if outer.providerCalls != 1 || len(outer.enumerators) != 1 || outer.enumerators[0].closeCalls != 1 {
		t.Errorf("outer enumerator acquisitions/state = %d/%+v; want one acquisition and one Close", outer.providerCalls, outer.enumerators)
	}
	for name, want := range map[string]int64{"handlerCount": 1, "after": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.pendingEnumeratorCleanup) != 0 {
		t.Errorf("pending enumerator cleanup = %d, want none after successful retry", len(ctx.pendingEnumeratorCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestHostForEachGoSubOutsideLoopReturnsToLiveEnumerator(t *testing.T) {
	collection := &closeTrackingForEachCollection{
		values: []runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)},
		failNextAfterClose: true,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Empty(),
		"visits": runtime.Long(0),
		"subCalls": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"For Each item In items\n" +
			"  GoSub SubRoutine\n" +
			"  visits = visits + 1\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"SubRoutine:\n" +
			"  subCalls = subCalls + 1\n" +
			"  Return\n" +
			"Done:\n" +
			"after = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub/Return inside Host For Each: %v", err)
	}
	for name, want := range map[string]int64{"visits": 3, "subCalls": 3, "after": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.providerCalls != 1 || len(collection.enumerators) != 1 {
		t.Fatalf("provider/enumerator count = %d/%d, want 1/1", collection.providerCalls, len(collection.enumerators))
	}
	enumerator := collection.enumerators[0]
	if enumerator.nextCalls != 4 || enumerator.closeCalls != 1 {
		t.Errorf("enumerator state = %+v, want four Next calls and one Close", enumerator)
	}
	if len(ctx.pendingEnumeratorCleanup) != 0 {
		t.Errorf("pending cleanup = %d, want none after normal loop completion", len(ctx.pendingEnumeratorCleanup))
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("loop/GoSub continuation leaked: %+v", ctx.resumeState)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if enumerator.closeCalls != 1 {
		t.Errorf("Close calls after context teardown = %d, want 1", enumerator.closeCalls)
	}
}
