package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Passing one caller variable to two ByRef parameters must preserve aliasing:
// the second parameter observes the write made through the first parameter.
func TestSameCallerVariablePassedToTwoByRefParametersRemainsAliased(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefAliasIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = second + 10"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("value", runtime.Long(1)); err != nil {
		t.Fatalf("declare caller variable: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("MutateBoth value, value")); err != nil {
		t.Fatalf("invoke aliased ByRef parameters: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("value"))
	if err != nil {
		t.Fatalf("read caller variable: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 12 {
		t.Fatalf("caller value = %v (%v), want 12; both parameters must alias the same storage", got, numberErr)
	}
}
