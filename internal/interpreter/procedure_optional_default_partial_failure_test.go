package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Argument/default evaluation is not transactional: side effects completed
// before a later default raises an error remain observable, while the callee
// itself is never entered and its ByRef target remains unchanged.
func TestLaterOptionalDefaultFailurePreservesEarlierEvaluationSideEffects(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "OptionalDefaultPartialFailure",
		Declarations: []ast.Declaration{
			procedure("NextEvaluation", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"sequence = sequence + 1\nNextEvaluation = sequence"),
			procedure("FailLaterDefault", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Err.Raise 719, \"optional.default.later\", \"later default failed\""),
			procedure("MutateAfterDefaults", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "explicitValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("NextEvaluation()")},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("FailLaterDefault()")},
			}, nil, "target = explicitValue + first + second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("target", runtime.Long(50)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"MutateAfterDefaults target, NextEvaluation()\n",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle later default failure: %v", err)
	}

	for name, want := range map[string]int64{"target": 50, "sequence": 2} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, convErr := value.Int64(); convErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
		}
	}
	assertErrMetadata(t, ctx, 719, "later default failed", "optional.default.later")
	assertProcedureFrameRestored(t, ctx)
}
