package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassPropertyGetParamArrayCollectsTrailingArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	classModule := &ast.Module{
		Name: "ParamArrayProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
				},
				ReturnType: &ast.TypeReference{Name: "Variant", IsVariant: true},
				Body: parseStatementsForContext("Value = values(1)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register Property Get with ParamArray: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ParamArrayProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Value(10, 20, 30)"))
	if err != nil {
		t.Fatalf("invoke Property Get with ParamArray arguments: %v", err)
	}
	number, err := got.Int64()
	if err != nil || number != 20 {
		t.Fatalf("item.Value(10, 20, 30) = %v, %v; want 20", got, err)
	}
}

func TestClassPropertyGetRejectsNonFinalParamArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	classModule := &ast.Module{
		Name: "InvalidParamArrayProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
					{Name: "other", Type: variantType, Passing: ast.ByVal},
				},
				ReturnType: variantType,
				Body: parseStatementsForContext("Value = 0"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err == nil {
		t.Fatal("RegisterClassModule succeeded with a non-final Property Get ParamArray")
	}
}
