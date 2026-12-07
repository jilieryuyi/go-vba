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
	calls  int
	enum   *transientForEachEnumerator
}

func (c *transientForEachCollection) VBAForEach() (runtime.Enumerator, error) {
	c.calls++
	c.enum = &transientForEachEnumerator{values: c.values}
	return c.enum, nil
}

type transientForEachEnumerator struct {
	values     []runtime.Variant
	index      int
	calls      int
	failed     bool
	closed     bool
	closeCalls int
}

func (e *transientForEachEnumerator) Next() (runtime.Variant, bool, error) {
	e.calls++
	if e.closed {
		return runtime.Variant{}, false, errors.New("Next called after enumerator Close")
	}
	if !e.failed {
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
	collection := &transientForEachCollection{values: []runtime.Variant{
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
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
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
