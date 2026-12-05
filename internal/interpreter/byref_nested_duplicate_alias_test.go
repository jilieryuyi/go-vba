package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Re-forwarding aliased ByRef parameters through another procedure must not
// split the original caller location into independent parameter temporaries.
func TestDuplicateByRefAliasesSurviveNestedProcedureForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedByRefAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("IncrementFirst", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "left = left + 1"),
			procedure("IncrementSecond", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "right = right + 10"),
			procedure("ForwardAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "IncrementFirst first, second\nIncrementSecond first, second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("value", runtime.Long(1)); err != nil {
		t.Fatalf("declare caller variable: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardAliases value, value")); err != nil {
		t.Fatalf("forward aliased ByRef parameters: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("value"))
	if err != nil {
		t.Fatalf("read caller variable: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 12 {
		t.Fatalf("caller value = %v (%v), want 12 after nested alias writes", got, numberErr)
	}
}
