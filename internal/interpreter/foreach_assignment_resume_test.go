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
