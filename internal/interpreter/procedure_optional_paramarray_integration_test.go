package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Ordinary procedures and Property Get share the same Optional/ParamArray
// binding contract. Keep the source-call path covered independently.
func TestProcedureOptionalOmissionBeforeParamArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "ProcedureOptionalParamArray",
		Declarations: []ast.Declaration{
			procedure("CollectValues", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "offset", Type: longType, Optional: true, Default: parseExpressionForContext("7"), Passing: ast.ByVal},
				{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			}, longType, "CollectValues = offset + values(1) + values(2)"),
			procedure("DefaultWithEmptyValues", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "offset", Type: longType, Optional: true, Default: parseExpressionForContext("11"), Passing: ast.ByVal},
				{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			}, longType, "DefaultWithEmptyValues = offset"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	got, err := ctx.Evaluate(parseExpressionForContext("CollectValues(, 20, 30)"))
	if err != nil {
		t.Fatalf("call with omitted Optional before ParamArray: %v", err)
	}
	if number, valueErr := got.Int64(); valueErr != nil || number != 57 {
		t.Fatalf("CollectValues(, 20, 30) = %v (%v), want 57", got, valueErr)
	}

	empty, err := ctx.Evaluate(parseExpressionForContext("DefaultWithEmptyValues()"))
	if err != nil {
		t.Fatalf("call with empty ParamArray: %v", err)
	}
	if number, valueErr := empty.Int64(); valueErr != nil || number != 11 {
		t.Fatalf("DefaultWithEmptyValues() = %v (%v), want 11", empty, valueErr)
	}
	assertProcedureFrameRestored(t, ctx)
}
