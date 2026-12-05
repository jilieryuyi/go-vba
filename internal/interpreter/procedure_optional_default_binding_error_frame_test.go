package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Optional defaults are evaluated after explicit arguments have been bound,
// but still before entering the callee frame. A failing default must therefore
// leave explicit ByRef cells untouched and restore the caller's environment.
func TestOptionalDefaultEvaluationErrorDoesNotEnterCalleeOrLeakFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "OptionalDefaultBindingFailure",
		Declarations: []ast.Declaration{
			procedure("FailOptionalDefault", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Long"},
				"Err.Raise 717, \"optional.default\", \"optional default failed\""),
			procedure("MutateWithOptionalDefault", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
				{Name: "delta", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("FailOptionalDefault()"), Type: &ast.TypeReference{Name: "Long"}},
			}, nil, "target = target + delta"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedures: %v", err)
	}
	if err := ctx.DeclareVariable("target", runtime.Long(50)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"MutateWithOptionalDefault target\n" +
			"observed = target",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle Optional default error: %v", err)
	}
	for name, want := range map[string]int64{"target": 50, "observed": 50} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d (callee body must not run)", name, got, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 717, "optional default failed", "optional.default")
	assertProcedureFrameRestored(t, ctx)
}
