package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Explicit expressions run in source order before omitted defaults are
// evaluated. Defaults then run once each in declaration order, even when the
// only explicit argument is named and targets a later parameter.
func TestOptionalDefaultsEvaluateAfterExplicitArgumentsInDeclarationOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalDefaultEvaluationOrder",
		Declarations: []ast.Declaration{
			procedure("NextDefaultValue", ast.FunctionProcedure, nil, longType,
				"sequence = sequence + 1\nNextDefaultValue = sequence"),
			procedure("CombineDefaults", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("NextDefaultValue()")},
				{Name: "second", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("NextDefaultValue()")},
				{Name: "explicitValue", Type: longType, Passing: ast.ByVal},
			}, longType, "CombineDefaults = first * 100 + second * 10 + explicitValue"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("CombineDefaults(explicitValue:=NextDefaultValue())"))
	if err != nil {
		t.Fatalf("evaluate call: %v", err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 231 {
		t.Fatalf("result = %v (%v), want 231 (explicit=1, first default=2, second default=3)", value, convErr)
	}
	sequence, err := ctx.Evaluate(parseExpressionForContext("sequence"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := sequence.Int64(); convErr != nil || got != 3 {
		t.Fatalf("sequence = %v (%v), want 3; each expression must execute exactly once", sequence, convErr)
	}
	assertProcedureFrameRestored(t, ctx)
}
