package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Resume Next inside a recursive procedure must continue at the statement
// following a fault in that activation's GoSub target, then return through
// the correct activation-local GoSub frame.
func TestRecursiveResumeNextContinuesInsideGoSubAndReturnsPerActivation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveResumeNextGoSub",
		Declarations: []ast.Declaration{
			procedure("ResumeNextGoSubWorker", ast.SubProcedure, []*ast.Parameter{
				{Name: "depth", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "divisor", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
			}, nil,
				"On Error Resume Next\n"+
					"If depth > 1 Then ResumeNextGoSubWorker depth - 1, divisor\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"goSubEntries = goSubEntries + 1\n"+
					"If depth = 1 Then quotient = 10 / divisor\n"+
					"workerTail = workerTail + 1\n"+
					"Return\n"+
					"Finished:\n"+
					"completed = completed + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"goSubEntries": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
		"quotient": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("ResumeNextGoSubWorker 3, 0")); err != nil {
		t.Fatalf("Resume Next should continue inside the failing GoSub target: %v", err)
	}
	for name, want := range map[string]int64{
		"goSubEntries": 3,
		"workerTail": 3,
		"afterGoSub": 3,
		"completed": 3,
		"quotient": 0,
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
	if ctx.errState.number != 11 {
		t.Errorf("Err.Number = %d; want division-by-zero error 11", ctx.errState.number)
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked after recursive GoSub completion")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale continuation state after recursive Resume Next GoSub: %+v", ctx.resumeState)
	}
}
