package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// GoSub does not create a procedure boundary: Exit For in its target must
// unwind the active For Each in the same procedure, discard the GoSub return
// address, and continue after the loop.
func TestExitForInsideGoSubUnwindsForEachAndSkipsReturn(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ExitForFromGoSub", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"For Each item In items\n"+
				"  GoSub Worker\n"+
				"  afterGoSub = afterGoSub + 1\n"+
				"Next item\n"+
				"afterLoop = 41\n"+
				"Exit Sub\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  Exit For\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"item": runtime.Long(0),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext(
		"RunWorker\ncallerContinued = 1",
	)); err != nil {
		t.Fatalf("Exit For from GoSub target: %v", err)
	}

	for name, want := range map[string]int64{
		"workerVisits": 1,
		"workerTail": 0,
		"afterGoSub": 0,
		"afterLoop": 41,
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
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
}
