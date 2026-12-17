package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A retry that faults twice inside a GoSub target must re-enter the same
// procedure handler without losing the suspended GoSub Return address.
func TestResumeRetryReentersHandlerInsideGoSubAndReturnsOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeRetryInsideGoSub", Declarations: []ast.Declaration{
		procedure("RunRetryWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"GoSub Worker\n"+
				"afterCall = afterCall + 1\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"  quotient = 10 / divisor\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  If handlerCount = 1 Then Resume\n"+
				"  divisor = 2\n"+
				"  Resume\n"+
				"Finished:\n"+
				"  completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterCall": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunRetryWorker")); err != nil {
		t.Fatalf("retry twice inside GoSub: %v", err)
	}
	for name, want := range map[string]int64{
		"divisor":      2,
		"handlerCount": 2,
		"workerTail":   1,
		"afterCall":    1,
		"completed":    1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	// VBA "/" always produces a Double, even for integral results.
	quotient, err := ctx.Resolve("quotient")
	if err != nil {
		t.Fatalf("resolve quotient: %v", err)
	}
	if got, valueErr := quotient.Float64(); valueErr != nil || got != 5 {
		t.Errorf("quotient = %v, %v; want 5", quotient, valueErr)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after successful retry")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale Resume/GoSub state after successful return: %+v", ctx.resumeState)
	}
}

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
			"beforeFaultCount = beforeFaultCount + 1\n" +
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

func TestGoSubRepeatedResumeReentryPreservesErrErlAndReturnsOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "GoSubRepeatedResumeErrErl", Declarations: []ast.Declaration{
		procedure("RunRepeatedResumeErrErl", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"GoSub Worker\n"+
				"afterGoSub = afterGoSub + 1\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"100 quotient = 10 / divisor\n"+
				"workerTail = workerTail + 1\n"+
				"Return\n"+
				"Failed:\n"+
				"handlerCount = handlerCount + 1\n"+
				"observedErl = Err.Erl\n"+
				"observedNumber = Err.Number\n"+
				"If handlerCount = 1 Then Resume\n"+
				"divisor = 2\n"+
				"Resume\n"+
				"Finished:\n"+
				"completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"observedErl": runtime.Long(0),
		"observedNumber": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunRepeatedResumeErrErl")); err != nil {
		t.Fatalf("retry numbered GoSub statement after handler re-entry: %v", err)
	}
	for name, want := range map[string]int64{
		"divisor":       2,
		"handlerCount":  2,
		"observedErl":   100,
		"observedNumber": 11,
		"workerTail":    1,
		"afterGoSub":    1,
		"completed":     1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	// VBA "/" always yields Double, so the quotient needs its own assertion.
	quotient, err := ctx.Resolve("quotient")
	if err != nil {
		t.Fatalf("resolve quotient: %v", err)
	}
	if got, valueErr := quotient.Float64(); valueErr != nil || got != 5 {
		t.Errorf("quotient = %v, %v; want 5", quotient, valueErr)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after successful second retry")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale recovery state after GoSub retry: %+v", ctx.resumeState)
	}
}
