package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"\n\t"github.com/jilieryuyi/go-vba/internal/runtime"
)

// ParamArray expressions are ordinary call arguments: each must be evaluated
// exactly once and in lexical source order before the values are packed.
func TestProcedureParamArrayEvaluatesExpressionsOnceInSourceOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	if err := ctx.DeclareVariable("counter", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ParamArrayEvaluationOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("NextValue", ast.FunctionProcedure, nil, longType,
				"counter = counter + 1\nNextValue = counter"),
			procedure("Collect", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			}, longType, "Collect = values(0) * 100 + values(1) * 10 + values(2)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("Collect(NextValue(), NextValue(), NextValue())"))
	if err != nil {
		t.Fatalf("evaluate ParamArray call: %v", err)
	}
	if number, valueErr := got.Int64(); valueErr != nil || number != 123 {
		t.Fatalf("Collect(...) = %v (%v), want 123 (source order 1,2,3)", got, valueErr)
	}
	counter, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, valueErr := counter.Int64(); valueErr != nil || number != 3 {
		t.Fatalf("counter = %v (%v), want 3 (each expression exactly once)", counter, valueErr)
	}
	assertProcedureFrameRestored(t, ctx)
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
