package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A defaulted Optional ByRef argument owns callee-local storage. Mutations
// forwarded through another ByRef frame survive an error, but must not escape
// into caller storage. When the same parameter is explicitly supplied, the
// nested mutation must reach the caller's original variable.
func TestOptionalByRefNestedMutationBeforeErrorRespectsStorageBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "OptionalByRefNestedError",
		Declarations: []ast.Declaration{
			procedure("MutateForwardedThenRaise", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			}, nil, "target = target + 1\nErr.Raise 721, \"nested.optional.byref\", \"nested mutation then failure\""),
			procedure("ForwardOptionalByRef", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("10"), Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			}, nil, "MutateForwardedThenRaise value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"ForwardOptionalByRef\n" +
			"observed = callerValue\n" +
			"ForwardOptionalByRef callerValue\n" +
			"observed = callerValue",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle both nested errors: %v", err)
	}

	for name, want := range map[string]int64{"callerValue": 31, "observed": 31} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, convErr := value.Int64(); convErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
		}
	}
	assertErrMetadata(t, ctx, 721, "nested mutation then failure", "nested.optional.byref")
	assertProcedureFrameRestored(t, ctx)
}
