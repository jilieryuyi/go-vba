package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestOnErrorResumeRetriesDoPostConditionWithoutRepeatingBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"result":  runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do\n" +
			"counter = counter + 1\n" +
			"Loop Until 10 / divisor > 0\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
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
		t.Fatalf("result = %v, %v; want 1 (body must not repeat during Resume)", value, valueErr)
	}
}

func TestOnErrorResumeNextSkipsDoPostConditionAndLeavesLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"result":  runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do\n" +
			"counter = counter + 1\n" +
			"Loop Until 10 / divisor > 0\n" +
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
		t.Fatalf("result = %v, %v; want 1 (Resume Next must not start another iteration)", value, valueErr)
	}
}
