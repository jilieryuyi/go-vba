package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestSelectCaseGoSubErrorHandlerResumeRetriesFaultingStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectGoSubResumeRetry",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"Select Case 5\n"+
					"Case 5\n"+
					"GoSub Worker\n"+
					"caseTail = caseTail + 1\n"+
					"Case Else\n"+
					"caseElse = caseElse + 1\n"+
					"End Select\n"+
					"afterSelect = 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"workerBefore = workerBefore + 1\n"+
					"workerValue = 10 / divisor\n"+
					"workerAfter = workerAfter + 1\n"+
					"Return\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"divisor = 2\n"+
					"Resume\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"workerBefore": runtime.Long(0),
		"workerAfter": runtime.Long(0),
		"workerValue": runtime.Long(0),
		"divisor": runtime.Long(0),
		"caseTail": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"afterSelect": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Run with Resume retry from GoSub error handler: %v", err)
	}
	for name, want := range map[string]int64{
		"workerBefore": 1,
		"workerAfter": 1,
		"workerValue": 5,
		"divisor": 2,
		"caseTail": 1,
		"caseElse": 0,
		"afterSelect": 1,
		"handlerCount": 1,
		"completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after Resume retry")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked after Resume retry: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}
