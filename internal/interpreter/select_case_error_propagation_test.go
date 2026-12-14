package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestSelectCaseEvaluationErrorsDoNotExecuteBodies(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectEvaluationErrors",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("SelectorFailure", ast.SubProcedure, nil, nil,
				"Select Case 1 / 0\nCase Else\nhits = hits + 100\nEnd Select"),
			procedure("CaseTestFailure", ast.SubProcedure, nil, nil,
				"Select Case 2\nCase 1 / 0\nhits = hits + 10\nCase Else\nhits = hits + 100\nEnd Select"),
			procedure("RangeUpperFailure", ast.SubProcedure, nil, nil,
				"Select Case 2\nCase 1 To 1 / 0\nhits = hits + 10\nCase Else\nhits = hits + 100\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"SelectorFailure", "CaseTestFailure", "RangeUpperFailure"} {
		t.Run(name, func(t *testing.T) {
			if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(name + "()")); err == nil {
				t.Fatalf("%s: expected evaluation error", name)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("SelectEvaluationErrors.hits"))
			if err != nil {
				t.Fatalf("read hits after %s: %v", name, err)
			}
			got, err := value.Int64()
			if err != nil || got != 0 {
				t.Fatalf("hits after %s = %d (%v), want 0", name, got, err)
			}
		})
	}
}
