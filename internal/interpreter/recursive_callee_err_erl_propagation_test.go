package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestErrErlPreservesDeepestCalleeLineAcrossRecursiveFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveCalleeErrErl",
		Declarations: []ast.Declaration{
			procedure("RaiseOnNumberedLeafLine", ast.SubProcedure, nil, nil,
				"100 Err.Raise 751, \"recursive.leaf\", \"deepest activation failure\""),
			procedure("WalkRecursiveErrErl", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then WalkRecursiveErrErl depth - 1\n"+
					"If depth = 1 Then On Error GoTo 0\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"200 RaiseOnNumberedLeafLine\n"+
					"workerTail = workerTail + 1\n"+
					"Return\n"+
					"Failed:\n"+
					"observedDepth = depth\n"+
					"observedErl = Err.Erl\n"+
					"observedNumber = Err.Number\n"+
					"Resume Next\n"+
					"Finished:\n"+
					"completed = completed + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"observedDepth": runtime.Long(0),
		"observedErl": runtime.Long(0),
		"observedNumber": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("WalkRecursiveErrErl 3")); err != nil {
		t.Fatalf("execute recursive Err.Erl propagation: %v", err)
	}
	for name, want := range map[string]int64{
		"observedDepth":  3,
		"observedErl":    100,
		"observedNumber": 751,
		"afterGoSub":     2,
		"workerTail":     2,
		"completed":      2,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("recursive error recovery state leaked: %+v", ctx.resumeState)
	}
}
