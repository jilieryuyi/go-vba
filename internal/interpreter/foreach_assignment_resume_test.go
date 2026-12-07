package interpreter

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var errForEachByRefWriteback = errors.New("transient For Each ByRef writeback failure")

func TestForEachResumeRetriesFailedControlVariableWriteback(t *testing.T) {
	testForEachControlVariableWritebackRecovery(t, "Resume", 1)
}

func TestForEachResumeNextSkipsFailedControlVariableWriteback(t *testing.T) {
	testForEachControlVariableWritebackRecovery(t, "Resume Next", 1)
}

func TestForEachResumeRetriesRepeatedControlVariableWritebackFailures(t *testing.T) {
	testForEachControlVariableWritebackRecovery(t, "Resume", 2)
}

func testForEachControlVariableWritebackRecovery(t *testing.T, recovery string, failures int) {
	t.Helper()

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":        runtime.Array([]runtime.Variant{runtime.Long(2), runtime.Long(3)}),
		"item":         runtime.Empty(),
		"count":        runtime.Long(0),
		"total":        runtime.Long(0),
		"handlerCount": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	// Model a ByRef control variable backed by a Host cell. Its first
	// writeback fails before publication; subsequent writes are committed.
	item, err := ctx.Variables.findVariable("item")
	if err != nil {
		t.Fatalf("find item variable: %v", err)
	}
	externalValue := runtime.Empty()
	var attempts []int64
	remainingFailures := failures
	item.readValue = func() (runtime.Variant, error) {
		return externalValue.Clone(), nil
	}
	item.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
		number, numberErr := value.Int64()
		if numberErr != nil {
			return numberErr
		}
		attempts = append(attempts, number)
		if remainingFailures > 0 {
			remainingFailures--
			return errForEachByRefWriteback
		}
		externalValue = value.Clone()
		return nil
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
			"  "+recovery+"\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("%s after For Each control-variable writeback failure: %v", recovery, err)
	}

	wantCount, wantTotal := int64(2), int64(5)
	wantAttempts := []int64{2, 2, 3}
	if failures == 2 {
		wantAttempts = []int64{2, 2, 2, 3}
	}
	if recovery == "Resume Next" {
		wantCount, wantTotal = 1, 3
		wantAttempts = []int64{2, 3}
	}
	for name, want := range map[string]int64{
		"count":        wantCount,
		"total":        wantTotal,
		"handlerCount": int64(failures),
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if !reflect.DeepEqual(attempts, wantAttempts) {
		t.Fatalf("control-variable write attempts = %v, want %v", attempts, wantAttempts)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after For Each assignment recovery")
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("loop continuation remained after For Each assignment recovery")
	}
}

func TestNestedForEachResumeRecoversInnerControlVariableWriteback(t *testing.T) {
	testNestedForEachControlVariableWritebackRecovery(t, "Resume")
}

func TestNestedForEachResumeNextSkipsOnlyFailedInnerElementWriteback(t *testing.T) {
	testNestedForEachControlVariableWritebackRecovery(t, "Resume Next")
}

func testNestedForEachControlVariableWritebackRecovery(t *testing.T, recovery string) {
	t.Helper()

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	outer := &nestedForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	inner := &nestedForEachCollection{values: []runtime.Variant{runtime.Long(3), runtime.Long(4)}}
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

	innerItem, err := ctx.Variables.findVariable("innerItem")
	if err != nil {
		t.Fatalf("find innerItem variable: %v", err)
	}
	externalValue := runtime.Empty()
	firstWrite := true
	var attempts []int64
	innerItem.readValue = func() (runtime.Variant, error) {
		return externalValue.Clone(), nil
	}
	innerItem.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
		number, numberErr := value.Int64()
		if numberErr != nil {
			return numberErr
		}
		attempts = append(attempts, number)
		if firstWrite {
			firstWrite = false
			return errForEachByRefWriteback
		}
		externalValue = value.Clone()
		return nil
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
			"  "+recovery+"\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("%s in nested For Each assignment recovery: %v", recovery, err)
	}

	wantCount, wantTotal := int64(4), int64(21)
	wantAttempts := []int64{3, 3, 4, 3, 4}
	if recovery == "Resume Next" {
		wantCount, wantTotal = 3, 18
		wantAttempts = []int64{3, 4, 3, 4}
	}
	for name, want := range map[string]int64{
		"count":        wantCount,
		"total":        wantTotal,
		"handlerCount": 1,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if !reflect.DeepEqual(attempts, wantAttempts) {
		t.Fatalf("inner control-variable write attempts = %v, want %v", attempts, wantAttempts)
	}
	if outer.providerCalls != 1 || len(outer.createdEnumerators) != 1 {
		t.Fatalf("outer enumerators = %d, want exactly one", len(outer.createdEnumerators))
	}
	if got := outer.createdEnumerators[0]; got.index != 2 || got.calls != 3 {
		t.Fatalf("outer enumerator state = %+v, want index=2 calls=3", got)
	}
	if inner.providerCalls != 2 || len(inner.createdEnumerators) != 2 {
		t.Fatalf("inner enumerators = %d, want one per outer iteration", len(inner.createdEnumerators))
	}
	for i, got := range inner.createdEnumerators {
		if got.index != 2 || got.calls != 3 {
			t.Errorf("inner enumerator %d state = %+v, want index=2 calls=3", i, got)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after nested For Each assignment recovery")
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("loop continuation remained after nested For Each assignment recovery")
	}
}
