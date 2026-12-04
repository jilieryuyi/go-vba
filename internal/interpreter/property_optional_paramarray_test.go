package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassPropertyGetOptionalParameterBeforeParamArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "OptionalBeforeParamArray",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "offset", Type: variantType, Optional: true, Default: parseExpressionForContext("7"), Passing: ast.ByVal},
					{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
				},
				ReturnType: longType,
				Body: parseStatementsForContext("Value = values(1) + offset"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional + ParamArray Property Get: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalBeforeParamArray"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Value(, 20, 30)"))
	if err != nil {
		t.Fatalf("invoke Property Get with omitted Optional before ParamArray: %v", err)
	}
	number, err := got.Int64()
	if err != nil || number != 37 {
		t.Fatalf("item.Value(, 20, 30) = %v, %v; want 37", got, err)
	}
}

func TestClassPropertyGetOptionalAndEmptyParamArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "OptionalEmptyParamArray",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "offset", Type: longType, Optional: true, Default: parseExpressionForContext("11"), Passing: ast.ByVal},
					{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
				},
				ReturnType: longType,
				Body: parseStatementsForContext("Value = offset"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional + empty ParamArray Property Get: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalEmptyParamArray"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Value()"))
	if err != nil {
		t.Fatalf("invoke Property Get with no supplied arguments: %v", err)
	}
	number, err := got.Int64()
	if err != nil || number != 11 {
		t.Fatalf("item.Value() = %v, %v; want 11", got, err)
	}
}
