package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestGoToHandlerResumeNextRestoresGoSubAfterSelectorFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "GoToHandlerSelectSelectorInGoSub",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"workerBefore = workerBefore + 1\n"+
					"Select Case 1 / 0\n"+
					"Case 1\n"+
					"caseBody = caseBody + 1\n"+
					"Case Else\n"+
					"caseElse = caseElse + 1\n"+
					"End Select\n"+
					"workerAfter = workerAfter + 1\n"+
					"Return\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"Resume Next\n"+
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
		"caseBody": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume Next from handler should recover selector failure: %v", err)
	}
	for name, want := range map[string]int64{
		"workerBefore": 1,
		"workerAfter": 1,
		"caseBody": 0,
		"caseElse": 0,
		"afterGoSub": 1,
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
		t.Fatal("handler state leaked after Resume Next")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked after Resume Next: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}
