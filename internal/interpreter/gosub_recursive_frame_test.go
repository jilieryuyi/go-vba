package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Recursive activations must own independent GoSub return stacks. The
// recursive call is deliberately made from inside the GoSub target so that
// each activation has a live continuation while the next activation runs.
func TestRecursiveProcedureActivationsKeepGoSubReturnFramesIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"depth": true,
		"workerVisits": true,
		"completed": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}

	module := &ast.Module{Name: "RecursiveGoSub", Declarations: []ast.Declaration{
		procedure("RecurseWithGoSub", ast.SubProcedure, nil, nil,
			"depth = depth + 1\n"+
				"GoSub Worker\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"workerVisits = workerVisits + 1\n"+
				"If depth < 3 Then RecurseWithGoSub\n"+
				"Return\n"+
				"Finished:\n"+
				"depth = depth - 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"RecurseWithGoSub\ncompleted = 1",
	)); err != nil {
		t.Fatalf("recursive GoSub execution: %v", err)
	}

	for name, want := range map[string]int64{
		"depth": 0,
		"workerVisits": 3,
		"completed": 1,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}
