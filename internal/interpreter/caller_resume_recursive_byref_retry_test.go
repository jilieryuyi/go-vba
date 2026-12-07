package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Whole-call Resume must preserve completed ByRef writes from the failed
// traversal, then forward the same caller cell through every fresh recursive
// activation during the successful retry.
func TestCallerResumeRecursiveRetryPreservesByRefWritesAcrossTraversals(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "CallerResumeRecursiveByRefRetry",
		Declarations: []ast.Declaration{
			procedure("MutateRecursiveByRef", ast.SubProcedure, []*ast.Parameter{
				{Name: "shared", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"Dim localAttempt As Long\n"+
					"localAttempt = localAttempt + 1\n"+
					"If localAttempt <> 1 Then badLocalCount = badLocalCount + 1\n"+
					"shared = shared + 1\n"+
					"activationCount = activationCount + 1\n"+
					"If depth > 1 Then MutateRecursiveByRef shared, depth - 1\n"+
					"If depth = 1 Then\n"+
					"  deepestAttempts = deepestAttempts + 1\n"+
					"  If deepestAttempts = 1 Then Err.Raise 762, \"recursive.byref\", \"first traversal after ByRef writes\"\n"+
					"End If\n"+
					"workerTail = workerTail + 1"),
			procedure("RunRecursiveByRefRetry", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"MutateRecursiveByRef sharedValue, 3\n"+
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
		"workerTail": runtime.Long(0),
		"callerTail": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunRecursiveByRefRetry")); err != nil {
		t.Fatalf("caller Resume should retry recursive ByRef call: %v", err)
	}
	for name, want := range map[string]int64{
		"sharedValue": 6,
		"activationCount": 6,
		"badLocalCount": 0,
		"deepestAttempts": 2,
		"workerTail": 3,
		"callerTail": 1,
		"handlerCount": 1,
		"capturedNumber": 762,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 762, "first traversal after ByRef writes", "recursive.byref")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after recursive ByRef whole-call retry")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale continuation state after recursive ByRef retry: %+v", ctx.resumeState)
	}
}
