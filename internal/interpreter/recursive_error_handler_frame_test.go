package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Every recursive activation installs its own error handler. After a child
// handles its error and returns, the parent must still have its original
// handler enabled for the parent's independent failure.
func TestRecursiveProcedureActivationsKeepErrorHandlersIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveErrorHandlerFrames",
		Declarations: []ast.Declaration{
			procedure("RecurseAndRaise", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then RecurseAndRaise depth - 1\n"+
					"Err.Raise 720 + depth, \"recursive.source\", \"failure at this activation\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handledCount = handledCount + 1\n"+
					"lastNumber = Err.Number\n"+
					"Resume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"handledCount": runtime.Long(0),
		"lastNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RecurseAndRaise 3")); err != nil {
		t.Fatalf("recursive procedure should handle each activation's error: %v", err)
	}
	for name, want := range map[string]int64{
		"handledCount": 3,
		"lastNumber": 723,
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
}
