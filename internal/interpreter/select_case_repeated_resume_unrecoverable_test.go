package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestRepeatedResumeSecondSelectorFailurePreservesErrBeforeHandlerRaises(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RepeatedResumeUnrecoverableSelector",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"Select Case 10 / divisor\n"+
					"Case 5\n"+
					"  caseHits = caseHits + 1\n"+
					"Case Else\n"+
					"  caseElse = caseElse + 1\n"+
					"End Select\n"+
					"GoTo Finished\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"If handlerCount = 1 Then\n"+
					"  divisor = 0\n"+
					"  Resume\n"+
					"End If\n"+
					"secondNumber = Err.Number\n"+
					"secondDescription = Err.Description\n"+
					"secondSource = Err.Source\n"+
					"Err.Raise 777, \"second.handler\", \"handler aborted after repeated selector failure\"\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"caseHits": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"secondNumber": runtime.Long(0),
		"secondDescription": runtime.String(""),
		"secondSource": runtime.String(""),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := ctx.Execute(parseStatementsForContext("Run"))
	if err == nil {
		t.Fatal("expected the second handler's Err.Raise to escape")
	}
	var raised *runtime.RuntimeError
	if !errors.As(err, &raised) {
		t.Fatalf("execution error = %T %v, want RuntimeError", err, err)
	}
	if raised.Number != 777 {
		t.Errorf("escaped error number = %d, want 777", raised.Number)
	}

	for name, want := range map[string]int64{
		"handlerCount": 2,
		"secondNumber": runtime.ErrNumberDivisionByZero,
		"caseHits": 0,
		"caseElse": 0,
		"completed": 0,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"secondDescription": "Division by zero",
		"secondSource": "GoVBA",
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}

	if ctx.errState == nil {
		t.Fatal("Err state was lost after the escaping handler error")
	}
	if ctx.errState.number != 777 ||
		ctx.errState.description != "handler aborted after repeated selector failure" ||
		ctx.errState.source != "second.handler" {
		t.Errorf("final Err state = %+v; want the escaping second.handler error", ctx.errState)
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler-active state leaked after the error escaped")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("recovery state leaked after the error escaped: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}
