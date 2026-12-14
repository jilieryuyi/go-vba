package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Err is shared across recursive activations, but each activation's enabled
// handler remains local. A child may clear Err and resume without disabling
// the parent's handler.
func TestRecursiveErrClearDoesNotDisableParentErrorHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveErrClear",
		Declarations: []ast.Declaration{
			procedure("RecurseClearAndRaise", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then RecurseClearAndRaise depth - 1\n"+
					"Err.Raise 730 + depth, \"recursive.clear\", \"activation failure\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handledCount = handledCount + 1\n"+
					"lastNumber = Err.Number\n"+
					"Err.Clear\n"+
					"Resume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"handledCount": runtime.Long(0),
		"lastNumber": runtime.Long(0),
		"observedErr": runtime.Long(int32(-1)),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RecurseClearAndRaise 3\nobservedErr = Err.Number")); err != nil {
		t.Fatalf("recursive Err.Clear and handler restoration: %v", err)
	}
	for name, want := range map[string]int64{
		"handledCount": 3,
		"lastNumber": 731,
		"observedErr": 0,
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
