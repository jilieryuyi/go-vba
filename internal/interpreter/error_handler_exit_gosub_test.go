package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Exit Sub from a procedure-level error handler must unwind every suspended
// GoSub and loop continuation owned by that procedure. It must not execute
// Return, advance the enumerator, or leak the callee's error mode to its caller.
func TestExitSubFromErrorHandlerUnwindsGoSubInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ExitHandlerGoSubUnwind", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"For Each item In items\n"+
				"  GoSub Worker\n"+
				"  afterGoSub = afterGoSub + 1\n"+
				"Next item\n"+
				"afterLoop = 1\n"+
				"Exit Sub\n"+
				"Worker:\n"+
				"  Err.Raise 742, \"gosub.exit\", \"leave from handler\"\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  Exit Sub"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items":           runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"item":            runtime.Long(0),
		"handlerCount":    runtime.Long(0),
		"afterGoSub":      runtime.Long(0),
		"workerTail":      runtime.Long(0),
		"afterLoop":       runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\nRunWorker\ncallerContinued = 1",
	)); err != nil {
		t.Fatalf("caller should continue after callee exits from its handler: %v", err)
	}

	for name, want := range map[string]int64{
		"handlerCount": 1,
		"afterGoSub": 0,
		"workerTail": 0,
		"afterLoop": 0,
		"callerContinued": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("callee error-handler state leaked after Exit Sub")
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
