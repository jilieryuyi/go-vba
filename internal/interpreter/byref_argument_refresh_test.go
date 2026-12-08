package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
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
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "EraseAndReturn",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Parameters: []*ast.Parameter{{
					Name:       "values",
					Type:       &ast.TypeReference{Name: "Long"},
					Passing:    ast.ByRef,
					IsArray:    true,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("Erase values\nEraseAndReturn = 7"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RebuildAsTwoDimensional",
				Parameters: []*ast.Parameter{
					{
						Name:       "target",
						Type:       &ast.TypeReference{Name: "Long"},
						Passing:    ast.ByRef,
						IsArray:    true,
						Dimensions: []*ast.ArrayBound{{}, {}},
					},
					{Name: "trigger", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(
					"ReDim target(0 To 1, 0 To 1)\n" +
						"target(1, 1) = trigger * 6",
				),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "RunScenario",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext(
					"Dim values() As Long\n" +
						"ReDim values(0 To 3)\n" +
						"values(3) = 99\n" +
						"RebuildAsTwoDimensional values, EraseAndReturn(values)\n" +
						"RunScenario = values(1, 1)",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunScenario()"))
	if err != nil {
		t.Fatalf("run scenario with later argument erasing earlier ByRef array: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("RunScenario() = %v (%v), want 42 after rank-changing ReDim", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// The first argument captures a one-dimensional dynamic-array cell. Evaluating
// the later argument reallocates that same cell as a two-dimensional array.
// The callee's ByRef rank validation must use the live storage at frame entry.
func TestByRefDynamicArrayRefreshesAfterLaterArgumentChangesRank(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefArgumentRankRefresh",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "ReDimAndReturn",
				ReturnType: longType,
				Parameters: []*ast.Parameter{{
					Name: "values", Type: longType, Passing: ast.ByRef,
					IsArray: true, Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext(
					"Erase values\n" +
						"ReDim values(0 To 1, 0 To 1)\n" +
						"values(1, 1) = 84\n" +
						"ReDimAndReturn = 7",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "ConsumeTwoDimensional",
				ReturnType: longType,
				Parameters: []*ast.Parameter{
					{
						Name: "values", Type: longType, Passing: ast.ByRef,
						IsArray: true, Dimensions: []*ast.ArrayBound{{}, {}},
					},
					{Name: "trigger", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("ConsumeTwoDimensional = values(1, 1) + trigger"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "RunScenario",
				ReturnType: longType,
				Body: parseStatementsForContext(
					"Dim values() As Long\n" +
						"ReDim values(0 To 3)\n" +
						"values(3) = 99\n" +
						"RunScenario = ConsumeTwoDimensional(values, ReDimAndReturn(values))",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunScenario()"))
	if err != nil {
		t.Fatalf("run scenario after later argument changes array rank: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 91 {
		t.Fatalf("RunScenario() = %v (%v), want 91 after live ByRef rank refresh", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
