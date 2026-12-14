package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var errTransientForEachNext = errors.New("transient enumerator Next failure")

type transientForEachCollection struct {
	values []runtime.Variant
	// failFirstNext injects exactly one Next failure. Only the recovery tests
	// that install an error handler opt into it; the Exit For lifecycle tests
	// drive a fault-free enumeration.
	failFirstNext bool
	calls         int
	enum          *transientForEachEnumerator
}

func (c *transientForEachCollection) VBAForEach() (runtime.Enumerator, error) {
	c.calls++
	c.enum = &transientForEachEnumerator{values: c.values, failFirstNext: c.failFirstNext}
	return c.enum, nil
}

type transientForEachEnumerator struct {
	values        []runtime.Variant
	index         int
	calls         int
	failFirstNext bool
	failed        bool
	closed        bool
	closeCalls    int
}

func (e *transientForEachEnumerator) Next() (runtime.Variant, bool, error) {
	e.calls++
	if e.closed {
		return runtime.Variant{}, false, errors.New("Next called after enumerator Close")
	}
	if e.failFirstNext && !e.failed {
		e.failed = true
		return runtime.Variant{}, false, errTransientForEachNext
	}
	if e.index >= len(e.values) {
		return runtime.Empty(), false, nil
	}
	value := e.values[e.index]
	e.index++
	return value, true, nil
}

func (e *transientForEachEnumerator) Close() error {
	e.closeCalls++
	e.closed = true
	return nil
}

func TestForEachResumeRetriesTransientEnumeratorNextWithoutRestart(t *testing.T) {
	testForEachEnumeratorNextRecovery(t, "Resume")
}

func TestForEachResumeNextSkipsTransientEnumeratorNextWithoutRestart(t *testing.T) {
	testForEachEnumeratorNextRecovery(t, "Resume Next")
}

func testForEachEnumeratorNextRecovery(t *testing.T, resumeStatement string) {
	t.Helper()
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &transientForEachCollection{failFirstNext: true, values: []runtime.Variant{
		runtime.Long(2), runtime.Long(3), runtime.Long(5),
	}}
	for name, value := range map[string]runtime.Variant{
		"items":        runtime.ObjectValue(collection),
		"item":         runtime.Empty(),
		"count":        runtime.Long(0),
		"total":        runtime.Long(0),
		"handlerCount": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"  count = count + 1\n" +
			"  total = total + item\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"  handlerCount = handlerCount + 1\n" +
			"  " + resumeStatement + "\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("%s after transient For Each Next error: %v", resumeStatement, err)
	}

	for name, want := range map[string]int64{
		"count":        3,
		"total":        10,
		"handlerCount": 1,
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
	if collection.enum == nil || collection.enum.index != 3 || collection.enum.calls != 5 {
		t.Fatalf("enumerator state = %+v, want index=3 and 5 Next calls", collection.enum)
	}
	if !collection.enum.closed || collection.enum.closeCalls != 1 {
		t.Errorf("enumerator lifecycle = closed:%v closeCalls:%d; want closed exactly once after recovery", collection.enum.closed, collection.enum.closeCalls)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after For Each recovery")
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("loop continuation remained after successful For Each recovery")
	}
}


func TestForEachExitForClosesEnumeratorOnceAndContinuesAfterLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &transientForEachCollection{values: []runtime.Variant{
		runtime.Long(11), runtime.Long(13), runtime.Long(17),
	}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Empty(),
		"bodyCount": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For Each item In items\n"+
			"  bodyCount = bodyCount + 1\n"+
			"  Exit For\n"+
			"Next item\n"+
			"after = 47",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute For Each Exit For: %v", err)
	}

	for name, want := range map[string]int64{"bodyCount": 1, "after": 47} {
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
	if collection.enum == nil || collection.enum.calls != 1 || collection.enum.index != 1 {
		t.Fatalf("enumerator state = %+v, want one yielded item and one Next call", collection.enum)
	}
	if collection.enum.closeCalls != 1 || !collection.enum.closed {
		t.Fatalf("enumerator closed %d times (closed=%v), want exactly once", collection.enum.closeCalls, collection.enum.closed)
	}
}

func TestNestedForEachExitForReleasesInnerEnumeratorAndContinuesOuter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &transientForEachCollection{values: []runtime.Variant{
		runtime.Long(2), runtime.Long(3), runtime.Long(5),
	}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Empty(),
		"innerIndex": runtime.Long(0),
		"bodyCount": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For Each item In items\n"+
			"  For innerIndex = 1 To 4\n"+
			"    bodyCount = bodyCount + 1\n"+
			"    Exit For\n"+
			"  Next innerIndex\n"+
			"  outerTail = outerTail + 1\n"+
			"Next item\n"+
			"after = 53",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute nested For Each / For Exit For: %v", err)
	}

	for name, want := range map[string]int64{"bodyCount": 3, "outerTail": 3, "after": 53} {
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
	if collection.enum == nil || collection.enum.index != 3 || collection.enum.calls != 4 {
		t.Fatalf("enumerator state = %+v, want index=3 and 4 Next calls", collection.enum)
	}
	if collection.enum.closeCalls != 1 || !collection.enum.closed {
		t.Fatalf("enumerator closed %d times (closed=%v), want exactly once", collection.enum.closeCalls, collection.enum.closed)
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("loop continuation remained after nested Exit For")
	}
}


func TestForEachExitForCrossesInnerDoAndClosesEnumerator(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &transientForEachCollection{values: []runtime.Variant{
		runtime.Long(7), runtime.Long(11), runtime.Long(13),
	}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Empty(),
		"bodyCount": runtime.Long(0),
		"doTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For Each item In items\n"+
			"  Do While True\n"+
			"    bodyCount = bodyCount + 1\n"+
			"    Exit For\n"+
			"  Loop\n"+
			"  doTail = doTail + 1\n"+
		"Next item\n"+
		"after = 59",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute For Each Exit For across Do: %v", err)
	}

	for name, want := range map[string]int64{"bodyCount": 1, "doTail": 0, "after": 59} {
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
	if collection.enum == nil || collection.enum.calls != 1 || collection.enum.index != 1 {
		t.Fatalf("enumerator state = %+v, want one fetched element", collection.enum)
	}
	if collection.enum.closeCalls != 1 || !collection.enum.closed {
		t.Fatalf("enumerator closed %d times (closed=%v), want exactly once", collection.enum.closeCalls, collection.enum.closed)
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("loop continuation remained after Exit For crossed inner Do")
	}
}
