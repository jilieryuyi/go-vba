package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestErrErlPreservesForEachBodyLineAcrossGoSubResume(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ForEachGoSubErrErl",
		Declarations: []ast.Declaration{
			procedure("RunForEachGoSubErrErl", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"GoSub Worker\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"For Each item In items\n"+
					"120 result = 10 / divisor\n"+
					"Next item\n"+
					"Return\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"observedErl = Err.Erl\n"+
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
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"item": runtime.Empty(),
		"divisor": runtime.Long(0),
		"result": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"observedErl": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunForEachGoSubErrErl")); err != nil {
		t.Fatalf("execute For Each / GoSub recovery: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 1,
		"observedErl":  120,
		"completed":    1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	// `10 / divisor` uses the VBA floating-point division operator, so the
	// assignment stores a Double even for integral results.
	if value, err := ctx.Resolve("result"); err != nil {
		t.Fatalf("resolve result: %v", err)
	} else if got, valueErr := value.Float64(); valueErr != nil || got != 5 {
		t.Errorf("result = %v, %v; want 5", value, valueErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive || len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 || len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("recovery state leaked after For Each / GoSub Resume: %+v", ctx.resumeState)
	}
}
