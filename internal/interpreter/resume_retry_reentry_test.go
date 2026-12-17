package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestResumeRetryThatFailsAgainReentersHandlerAndRetriesSameStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"result": runtime.Long(0),
		"beforeFaultCount": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"quotient = 10 / divisor\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"If handlerCount = 1 Then\n" +
			"  Resume\n" +
			"End If\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:\n" +
			"result = quotient",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("second handler should repair the divisor and retry the original statement: %v", err)
	}

	for name, want := range map[string]int64{
		"handlerCount": 2,
		// Bare Resume retries only the failed statement, not completed predecessors.
		"beforeFaultCount": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	// VBA "/" always yields Double, so quotient/result are DoubleKind.
	for name, want := range map[string]float64{
		"quotient": 5,
		"result":   5,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %v", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after the successful second retry")
	}
	if len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("successful retry retained stale Resume state: %+v", ctx.resumeState)
	}
}
