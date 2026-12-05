package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Argument expressions are evaluated while the call is being bound, before
// the callee frame is entered. If a later argument raises, an earlier ByRef
// binding must remain inert and the caller's execution/error state is restored.
func TestLaterArgumentEvaluationErrorDoesNotEnterCalleeOrLeakFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ArgumentBindingFailure",
		Declarations: []ast.Declaration{
			procedure("FailSecondArgument", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Long"},
				"Err.Raise 716, \"argument.binding\", \"second argument failed\""),
			procedure("MutateBothArguments", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
				{Name: "delta", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			}, nil, "target = target + delta"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedures: %v", err)
	}
	if err := ctx.DeclareVariable("target", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"MutateBothArguments target, FailSecondArgument()\n" +
			"observed = target",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle argument evaluation error: %v", err)
	}
	for name, want := range map[string]int64{"target": 40, "observed": 40} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d (callee body must not run)", name, got, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 716, "second argument failed", "argument.binding")
	assertProcedureFrameRestored(t, ctx)
}
