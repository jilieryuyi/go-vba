package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestSelectCasePropagatesExitDoThroughNestedFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectExitDo",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "i", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "j", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "innerTail", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "doTail", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "outerTail", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "after", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"For i = 1 To 2\n"+
					"Do While True\n"+
					"For j = 1 To 4\n"+
					"Select Case j\n"+
					"Case 2\n"+
					"hits = hits + 1\n"+
					"Exit Do\n"+
					"Case Else\n"+
					"innerTail = innerTail + 1\n"+
					"End Select\n"+
					"Next j\n"+
					"doTail = doTail + 1\n"+
					"Loop\n"+
					"outerTail = outerTail + 1\n"+
					"Next i\n"+
					"after = 53"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run: %v", err)
	}

	for name, want := range map[string]int64{
		"hits":      2,
		"innerTail": 2,
		"doTail":    0,
		"outerTail": 2,
		"after":     53,
		"i":         3,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectExitDo." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}

func TestSelectCaseAndIfNestedControlFlow(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectIfNesting",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "elseHits", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"If True Then\n"+
					"Select Case 2\n"+
					"Case 2\n"+
					"If True Then\n"+
					"hits = hits + 1\n"+
					"End If\n"+
					"Case Else\n"+
					"elseHits = elseHits + 1\n"+
					"End Select\n"+
					"End If\n"+
					"Select Case 0\n"+
					"Case 1\n"+
					"hits = hits + 100\n"+
					"Case Else\n"+
					"If True Then\n"+
					"hits = hits + 10\n"+
					"End If\n"+
					"End Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for name, want := range map[string]int64{"hits": 11, "elseHits": 0} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectIfNesting." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}
