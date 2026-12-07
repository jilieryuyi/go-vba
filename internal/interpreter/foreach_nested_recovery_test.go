package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var errNestedForEachNext = errors.New("nested For Each enumerator transient failure")

type nestedForEachCollection struct {
	values            []runtime.Variant
	failuresPerEnum   int
	providerCalls     int
	createdEnumerators []*nestedForEachEnumerator
}

func (c *nestedForEachCollection) VBAForEach() (runtime.Enumerator, error) {
	c.providerCalls++
	enum := &nestedForEachEnumerator{
		values:            c.values,
		failuresRemaining: c.failuresPerEnum,
	}
	c.createdEnumerators = append(c.createdEnumerators, enum)
	return enum, nil
}

type nestedForEachEnumerator struct {
	values            []runtime.Variant
	index             int
	calls             int
	failuresRemaining int
}

func (e *nestedForEachEnumerator) Next() (runtime.Variant, bool, error) {
	e.calls++
	if e.failuresRemaining > 0 {
		e.failuresRemaining--
		return runtime.Variant{}, false, errNestedForEachNext
	}
	if e.index >= len(e.values) {
		return runtime.Empty(), false, nil
	}
	value := e.values[e.index]
	e.index++
	return value, true, nil
}

func TestNestedForEachResumePreservesInnerAndOuterEnumerators(t *testing.T) {
	testNestedForEachRecovery(t, "Resume")
}

func TestNestedForEachResumeNextPreservesInnerAndOuterEnumerators(t *testing.T) {
	testNestedForEachRecovery(t, "Resume Next")
}

func testNestedForEachRecovery(t *testing.T, resumeStatement string) {
	t.Helper()

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	outer := &nestedForEachCollection{
		values: []runtime.Variant{runtime.Long(1), runtime.Long(2)},
	}
	inner := &nestedForEachCollection{
		values:          []runtime.Variant{runtime.Long(3), runtime.Long(4)},
		failuresPerEnum: 2,
	}
	for name, value := range map[string]runtime.Variant{
		"outerItems":   runtime.ObjectValue(outer),
		"innerItems":   runtime.ObjectValue(inner),
		"outerItem":    runtime.Empty(),
		"innerItem":    runtime.Empty(),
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
			"For Each outerItem In outerItems\n"+
			"  For Each innerItem In innerItems\n"+
			"    count = count + 1\n"+
			"    total = total + outerItem * innerItem\n"+
			"  Next innerItem\n"+
			"Next outerItem\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"  handlerCount = handlerCount + 1\n"+
			"  "+resumeStatement+"\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("%s in nested For Each: %v", resumeStatement, err)
	}

	for name, want := range map[string]int64{
		"count":        4,
		"total":        21,
		"handlerCount": 4,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}

	if outer.providerCalls != 1 || len(outer.createdEnumerators) != 1 {
		t.Fatalf("outer provider calls=%d enumerators=%d; want exactly one", outer.providerCalls, len(outer.createdEnumerators))
	}
	if got := outer.createdEnumerators[0]; got.index != 2 || got.calls != 3 {
		t.Fatalf("outer enumerator state=%+v; want index=2, calls=3", got)
	}
	if inner.providerCalls != 2 || len(inner.createdEnumerators) != 2 {
		t.Fatalf("inner provider calls=%d enumerators=%d; want one per outer iteration", inner.providerCalls, len(inner.createdEnumerators))
	}
	for i, got := range inner.createdEnumerators {
		if got.index != 2 || got.calls != 5 || got.failuresRemaining != 0 {
			t.Errorf("inner enumerator %d state=%+v; want index=2, calls=5, failuresRemaining=0", i, got)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after nested For Each recovery")
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("loop continuation remained after nested For Each recovery")
	}
}
