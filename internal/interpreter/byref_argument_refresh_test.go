package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// The first argument captures the caller's dynamic-array cell. Evaluating the
// later argument erases that same array before the callee frame is created.
// ByRef validation must inspect the current (unallocated) array, not the stale
// bounds captured when the first argument was initially evaluated.
func TestByRefDynamicArrayRefreshesAfterLaterArgumentSideEffect(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefArgumentRefresh",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Dimensions: []*ast.ArrayBound{{}},
				}},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "EraseAndReturn",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("Erase values\nEraseAndReturn = 7"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RebuildAsTwoDimensional",
				Parameters: []*ast.Parameter{
					{
						Name: "target",
						Type: &ast.TypeReference{Name: "Long"},
						Passing: ast.ByRef,
						IsArray: true,
						Dimensions: []*ast.ArrayBound{{}, {}},
					},
					{Name: "trigger", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(
					"ReDim target(0 To 1, 0 To 1)\n" +
						"target(1, 1) = trigger * 6",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"ReDim values(0 To 3)\n" +
			"values(3) = 99",
	)); err != nil {
		t.Fatalf("initialize one-dimensional dynamic array: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"RebuildAsTwoDimensional values, EraseAndReturn()",
	)); err != nil {
		t.Fatalf("call with later argument erasing earlier ByRef array: %v", err)
	}

	for expression, want := range map[string]int64{
		"UBound(values, 1)": 1,
		"UBound(values, 2)": 1,
		"values(1, 1)":      42,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", expression, err)
		}
		if number, numberErr := got.Int64(); numberErr != nil || number != want {
			t.Fatalf("%s = %v (%v), want %d", expression, got, numberErr, want)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	_ = runtime.Empty()
}
