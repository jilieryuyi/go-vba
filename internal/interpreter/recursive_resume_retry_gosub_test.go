package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A recursive activation retries a failing statement inside its GoSub target.
// The deepest activation faults twice; after it returns, each parent must
// retain its own handler and suspended GoSub continuation.
func TestRecursiveResumeRetryInsideGoSubRestoresEachActivation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveResumeRetryGoSub",
		Declarations: []ast.Declaration{
			procedure("RecurseResumeWorker", ast.SubProcedure, []*ast.Parameter{
				{Name: "depth", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "divisor", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
			}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then RecurseResumeWorker depth - 1, divisor\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"quotient = 10 / divisor\n"+
					"workerTail = workerTail + 1\n"+
					"Return\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"If handlerCount = 1 Then Resume\n"+
					"divisor = 2\n"+
					"Resume\n"+
					"Finished:\n"+
					"completed = completed + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"handlerCount": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
		"quotient": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RecurseResumeWorker 3, 0")); err != nil {
		t.Fatalf("recursive Resume retry inside GoSub: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 4,
		"workerTail": 3,
		"afterGoSub": 3,
		"completed": 3,
		"quotient": 5,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("recursive retry retained Resume state: %+v", ctx.resumeState)
	}
}
