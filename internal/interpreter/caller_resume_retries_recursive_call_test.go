package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Bare Resume in the caller retries the entire recursive procedure call,
// not merely the deepest failed statement. Every recursive activation must
// get fresh locals on the second traversal while completed global side effects
// from the first traversal remain visible.
func TestCallerResumeRetriesWholeRecursiveCallWithFreshActivationLocals(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "CallerResumeRecursiveCall",
		Declarations: []ast.Declaration{
			procedure("RecursiveWorker", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"Dim localAttempt As Long\n"+
					"localAttempt = localAttempt + 1\n"+
					"activationCount = activationCount + 1\n"+
					"If localAttempt <> 1 Then badLocalCount = badLocalCount + 1\n"+
					"If depth > 1 Then RecursiveWorker depth - 1\n"+
					"If depth = 1 Then\n"+
					"  deepestAttempts = deepestAttempts + 1\n"+
					"  If deepestAttempts = 1 Then Err.Raise 761, \"recursive.callee\", \"first recursive traversal fails\"\n"+
					"End If\n"+
					"workerTail = workerTail + 1"),
			procedure("RunWithCallerRetry", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"RecursiveWorker 3\n"+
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
		"activationCount": runtime.Long(0),
		"badLocalCount": runtime.Long(0),
		"deepestAttempts": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"callerTail": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunWithCallerRetry")); err != nil {
		t.Fatalf("caller Resume should retry the entire recursive call: %v", err)
	}
	for name, want := range map[string]int64{
		"activationCount": 6,
		"badLocalCount": 0,
		"deepestAttempts": 2,
		"workerTail": 3,
		"callerTail": 1,
		"handlerCount": 1,
		"capturedNumber": 761,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 761, "first recursive traversal fails", "recursive.callee")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("caller or recursive handler state leaked after whole-call Resume")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale continuation state after whole-call retry: %+v", ctx.resumeState)
	}
}
