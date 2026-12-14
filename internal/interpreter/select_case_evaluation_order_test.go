package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestSelectCaseEvaluatesSelectorExactlyOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectSelectorOnce",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "selectorCalls", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "caseCalls", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("NextSelector", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"selectorCalls = selectorCalls + 1\nNextSelector = 2"),
			procedure("NextCaseValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"caseCalls = caseCalls + 1\nNextCaseValue = 2"),
			procedure("Run", ast.SubProcedure, nil, nil,
				"Select Case NextSelector()\nCase 1, NextCaseValue()\nhits = hits + 1\nCase Else\nhits = hits + 100\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]int64{
		"selectorCalls": 1,
		"caseCalls":     1,
		"hits":          1,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectSelectorOnce." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}

func TestSelectCaseStopsEvaluatingTestsAfterMatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectTestShortCircuit",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "caseCalls", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("NextCaseValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"caseCalls = caseCalls + 1\nNextCaseValue = 2"),
			procedure("Run", ast.SubProcedure, nil, nil,
				"Select Case 2\nCase 2, NextCaseValue()\nhits = hits + 1\nCase Else\nhits = hits + 100\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int64{"caseCalls": 0, "hits": 1} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectTestShortCircuit." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}
