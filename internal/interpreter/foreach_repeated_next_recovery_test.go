package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var errRepeatedForEachNext = errors.New("repeated transient enumerator Next failure")

type repeatedTransientForEachCollection struct {
	values []runtime.Variant
	calls  int
	enum   *repeatedTransientForEachEnumerator
}

func (c *repeatedTransientForEachCollection) VBAForEach() (runtime.Enumerator, error) {
	c.calls++
	c.enum = &repeatedTransientForEachEnumerator{
		values: c.values,
		failuresRemaining: 2,
	}
	return c.enum, nil
}

type repeatedTransientForEachEnumerator struct {
	values            []runtime.Variant
	index             int
	calls             int
	failuresRemaining int
}

func (e *repeatedTransientForEachEnumerator) Next() (runtime.Variant, bool, error) {
	e.calls++
	if e.failuresRemaining > 0 {
		e.failuresRemaining--
		return runtime.Variant{}, false, errRepeatedForEachNext
	}
	if e.index >= len(e.values) {
		return runtime.Empty(), false, nil
	}
	value := e.values[e.index]
	e.index++
	return value, true, nil
}

func TestForEachResumeRetriesRepeatedEnumeratorNextFailuresWithoutRestart(t *testing.T) {
	testForEachRepeatedEnumeratorNextRecovery(t, "Resume")
}

func TestForEachResumeNextRecoversRepeatedEnumeratorNextFailuresWithoutRestart(t *testing.T) {
	testForEachRepeatedEnumeratorNextRecovery(t, "Resume Next")
}

func testForEachRepeatedEnumeratorNextRecovery(t *testing.T, resumeStatement string) {
	t.Helper()

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &repeatedTransientForEachCollection{values: []runtime.Variant{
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
		"On Error GoTo Handler\n"+
			"For Each item In items\n"+
			"  count = count + 1\n"+
			"  total = total + item\n"+
			"Next item\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"  handlerCount = handlerCount + 1\n"+
			"  "+resumeStatement+"\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("%s after repeated For Each Next errors: %v", resumeStatement, err)
	}

	for name, want := range map[string]int64{
		"count":        3,
		"total":        10,
		"handlerCount": 2,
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
	if collection.enum == nil || collection.enum.index != 3 ||
		collection.enum.calls != 6 || collection.enum.failuresRemaining != 0 {
		t.Fatalf("enumerator state = %+v, want index=3, calls=6, failuresRemaining=0", collection.enum)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after repeated For Each recovery")
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("loop continuation remained after repeated For Each recovery")
	}
}
