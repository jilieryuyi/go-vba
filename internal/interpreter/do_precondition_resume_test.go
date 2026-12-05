package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestOnErrorResumeRetriesDoPreConditionBeforeExecutingBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(1),
		"counter": runtime.Long(0),
		"result":  runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While 10 / divisor > 5\n" +
			"counter = counter + 1\n" +
			"divisor = 0\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 10\n" +
			"Resume\n" +
			"Done:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("result = %v, %v; want 1 (Resume must retry the precondition before body execution)", value, valueErr)
	}
}

func TestOnErrorResumeNextSkipsDoAfterPreConditionFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(1),
		"counter": runtime.Long(0),
		"result":  runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While 10 / divisor > 5\n" +
			"counter = counter + 1\n" +
			"divisor = 0\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("result = %v, %v; want 1 (Resume Next must not execute another iteration)", value, valueErr)
	}
}
