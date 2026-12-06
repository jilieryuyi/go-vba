package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Exit Function from the procedure-level error handler must discard a
// suspended GoSub continuation just like Exit Sub, while returning the
// function's current result and restoring the caller's error policy.
func TestExitFunctionFromErrorHandlerUnwindsGoSubInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ExitFunctionGoSubUnwind", Declarations: []ast.Declaration{
		procedure("Compute", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"On Error GoTo Failed\n"+
				"Compute = 99\n"+
				"For Each item In items\n"+
				"  GoSub Worker\n"+
				"  afterGoSub = afterGoSub + 1\n"+
				"Next item\n"+
				"afterLoop = 1\n"+
				"Exit Function\n"+
				"Worker:\n"+
				"  Err.Raise 743, \"gosub.exit.function\", \"leave function from handler\"\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  Exit Function"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"item": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	value, err := ctx.Evaluate(parseExpressionForContext("Compute()"))
	if err != nil {
		t.Fatalf("function should exit cleanly from its handler: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 99 {
		t.Fatalf("Compute() = %v, %v; want retained function result 99", value, valueErr)
	}
	if err := ctx.Execute(parseStatementsForContext("callerContinued = 1")); err != nil {
		t.Fatalf("caller should remain executable after function exit: %v", err)
	}

	for name, want := range map[string]int64{
		"handlerCount": 1,
		"afterGoSub": 0,
		"workerTail": 0,
		"afterLoop": 0,
		"callerContinued": 1,
	} {
		gotValue, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := gotValue.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, gotValue, valueErr, want)
		}
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("callee error-handler state leaked after Exit Function")
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
