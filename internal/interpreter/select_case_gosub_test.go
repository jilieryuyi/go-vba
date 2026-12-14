package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestGoSubReturnInsideSelectCaseResumesSelectedBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectGoSub",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "elseHits", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "after", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"Select Case 2\n"+
					"Case 2\n"+
					"GoSub Worker\n"+
					"hits = hits + 10\n"+
					"Case Else\n"+
					"elseHits = elseHits + 1\n"+
					"End Select\n"+
					"GoTo Done\n"+
					"Worker:\n"+
					"hits = hits + 1\n"+
					"Return\n"+
					"Done:\n"+
					"after = 42"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for name, want := range map[string]int64{"hits": 11, "elseHits": 0, "after": 42} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectGoSub." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}
