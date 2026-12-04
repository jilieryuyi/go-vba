package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassPropertyOptionalIndexDefaultIsAppliedToLetAndGet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	defaultIndex := parseExpressionForContext("5")
	module := &ast.Module{
		Name: "OptionalDefaultIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: defaultIndex, Passing: ast.ByVal},
				},
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored + index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = newValue + index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Get/Let with Optional default index: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalDefaultIndexedProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = 40")); err != nil {
		t.Fatalf("assign while omitting Optional index: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("read while omitting Optional index: %v", err)
	}
	number, err := got.Int64()
	if err != nil || number != 50 {
		t.Fatalf("item.Value = %v, %v; want 50 (setter and getter defaults both applied)", got, err)
	}
}
