package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Err.Erl must survive the return from a failing GoSub target while the
// caller resumes its own For Each continuation in each recursive activation.
func TestRecursiveResumeNextGoSubForEachPreservesErrErl(t *testing.T) {
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveResumeNextGoSubForEachErrErl",
		Declarations: []ast.Declaration{
			procedure("RunRecursive", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal,
			}}, nil,
				"On Error Resume Next\n"+
					"If depth > 1 Then RunRecursive depth - 1\n"+
					"For Each item In items\n"+
					"  GoSub Worker\n"+
					"  afterReturn = afterReturn + 1\n"+
					"  lastErl = Err.Erl\n"+
					"Next item\n"+
					"completed = completed + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"  200 quotient = item / divisor\n"+
					"  workerTail = workerTail + 1\n"+
					"  Return\n"+
					"Finished:"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"lastErl": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunRecursive 3")); err != nil {
		t.Fatalf("recursive Resume Next in GoSub/For Each: %v", err)
	}
	for name, want := range map[string]int64{
		"afterReturn": 6,
		"workerTail": 6,
		"lastErl": 200,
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
	if collection.calls != 3 {
		t.Errorf("For Each enumerator calls = %d; want one per recursive activation (3)", collection.calls)
	}
	if ctx.errState.number != 11 {
		t.Errorf("Err.Number = %d; want division-by-zero error 11", ctx.errState.number)
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale continuation state: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}
