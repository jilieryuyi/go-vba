package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestSelectCaseFailureWithResumeNextSkipsWholeStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectResumeNext",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "selectorCalls", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "afterSelect", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "capturedError", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("NextSelector", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"selectorCalls = selectorCalls + 1\nNextSelector = 2"),
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"Select Case NextSelector()\n"+
					"Case 1 / 0\n"+
					"hits = hits + 1\n"+
					"Case Else\n"+
					"hits = hits + 100\n"+
					"End Select\n"+
					"capturedError = Err.Number\n"+
					"afterSelect = 42"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run with On Error Resume Next: %v", err)
	}

	for name, want := range map[string]int64{
		"selectorCalls": 1,
		"hits":          0,
		"afterSelect":   42,
		"capturedError": 11,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectResumeNext." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}
