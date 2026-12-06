package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Independently resolved array-element l-values for the same index designate
// one storage location. That alias must survive nested ByRef forwarding.
func TestDuplicateArrayElementByRefAliasesSurviveNestedForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "DuplicateArrayElementByRefAliases",
		Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "values", Type: longType, IsArray: true,
			Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
		}}},
		procedure("MutateBoth", ast.SubProcedure, []*ast.Parameter{
			{Name: "first", Type: longType, Passing: ast.ByRef},
			{Name: "second", Type: longType, Passing: ast.ByRef},
		}, nil, "first = first + 1\nsecond = first + second"),
		procedure("ForwardBoth", ast.SubProcedure, []*ast.Parameter{
			{Name: "left", Type: longType, Passing: ast.ByRef},
			{Name: "right", Type: longType, Passing: ast.ByRef},
		}, nil, "MutateBoth left, right"),
		procedure("ForwardOuterBoth", ast.SubProcedure, []*ast.Parameter{
			{Name: "outerLeft", Type: longType, Passing: ast.ByRef},
			{Name: "outerRight", Type: longType, Passing: ast.ByRef},
		}, nil, "ForwardBoth outerLeft, outerRight"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("values(0) = 2")); err != nil {
		t.Fatalf("initialize array element: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ForwardOuterBoth values(0), values(0)")); err != nil {
		t.Fatalf("forward duplicate array-element aliases: %v", err)
	}
	array, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("values")
	if err != nil {
		t.Fatalf("read array variable: %v", err)
	}
	got, err := array.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read array element: %v", err)
	}
	if value, valueErr := got.Int64(); valueErr != nil || value != 6 {
		t.Fatalf("values(0) = %v, %v; want 6 after both aliases observe each other's writes", got, valueErr)
	}
}
