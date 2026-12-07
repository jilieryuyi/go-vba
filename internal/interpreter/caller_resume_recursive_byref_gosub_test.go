package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A failure inside the deepest recursive activation's GoSub target propagates
// to the caller. Bare Resume must replay the whole recursive call, preserve
// completed ByRef writes, and rebuild every activation's GoSub return frame.
func TestCallerResumeRebuildsRecursiveGoSubFramesAndPreservesByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "CallerResumeRecursiveByRefGoSub",
		Declarations: []ast.Declaration{
			procedure("RecursiveByRefGoSubWorker", ast.SubProcedure, []*ast.Parameter{
				{Name: "shared", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"Dim localAttempt As Long\n"+
					"localAttempt = localAttempt + 1\n"+
					"If localAttempt <> 1 Then badLocalCount = badLocalCount + 1\n"+
					"shared = shared + 1\n"+
					"activationCount = activationCount + 1\n"+
					"If depth > 1 Then RecursiveByRefGoSubWorker shared, depth - 1\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"goSubEntries = goSubEntries + 1\n"+
					"If depth = 1 And deepestAttempts = 0 Then\n"+
					"  deepestAttempts = deepestAttempts + 1\n"+
					"  Err.Raise 763, \"recursive.gosub\", \"deepest GoSub traversal fails\"\n"+
					"End If\n"+
					"If depth = 1 Then deepestAttempts = deepestAttempts + 1\n"+
					"workerTail = workerTail + 1\n"+
					"Return\n"+
					"Finished:\n"+
					"completed = completed + 1"),
			procedure("RunRecursiveByRefGoSubRetry", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"RecursiveByRefGoSubWorker sharedValue, 3\n"+
					"callerTail = callerTail + 1\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"capturedNumber = Err.Number\n"+
					"Resume"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"sharedValue": runtime.Long(0),
		"activationCount": runtime.Long(0),
		"badLocalCount": runtime.Long(0),
		"deepestAttempts": runtime.Long(0),
		"goSubEntries": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
		"callerTail": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunRecursiveByRefGoSubRetry")); err != nil {
		t.Fatalf("caller Resume should replay recursive GoSub call: %v", err)
	}
	for name, want := range map[string]int64{
		"sharedValue": 6,
		"activationCount": 6,
		"badLocalCount": 0,
		"deepestAttempts": 2,
		"goSubEntries": 4,
		"workerTail": 3,
		"afterGoSub": 3,
		"completed": 3,
		"callerTail": 1,
		"handlerCount": 1,
		"capturedNumber": 763,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 763, "deepest GoSub traversal fails", "recursive.gosub")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after recursive GoSub whole-call retry")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale continuation state after recursive GoSub retry: %+v", ctx.resumeState)
	}
}
