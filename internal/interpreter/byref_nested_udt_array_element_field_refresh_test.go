package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Refresh must compose across both proxy layers: a UDT array element and a
// dynamic-array field nested inside that element. A later argument Erases the
// field after the first argument has already captured its ByRef location.
func TestByRefNestedUDTArrayElementFieldRefreshesAfterLaterArgumentErasesIt(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	containerType := &ast.TypeReference{Name: "ArrayRecord"}
	module := &ast.Module{
		Name: "ByRefNestedUDTArrayElementFieldRefresh",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "ArrayRecord",
				Fields: []*ast.VariableDeclarator{{
					Name: "Items",
					Type: longType,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{}},
				}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records",
				Type: containerType,
				IsArray: true,
				Dimensions: []*ast.ArrayBound{{
					Lower: parseExpressionForContext("0"),
					Upper: parseExpressionForContext("0"),
				}},
			}}},
			procedure("EraseNestedFieldAndReturn", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "values",
				Type: longType,
				Passing: ast.ByRef,
				IsArray: true,
				Dimensions: []*ast.ArrayBound{{}},
			}}, longType, "Erase values\nEraseNestedFieldAndReturn = 7"),
			procedure("RebuildNestedFieldAsTwoDimensional", ast.SubProcedure, []*ast.Parameter{
				{
					Name: "target",
					Type: longType,
					Passing: ast.ByRef,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{}, {}},
				},
				{Name: "trigger", Type: longType, Passing: ast.ByVal},
			}, nil, "ReDim target(0 To 1, 0 To 1)\ntarget(1, 1) = trigger * 6"),
			procedure("RunNestedScenario", ast.FunctionProcedure, nil, longType,
				"ReDim records(0 To 0)\n"+
					"ReDim records(0).Items(0 To 3)\n"+
					"records(0).Items(3) = 99\n"+
					"RebuildNestedFieldAsTwoDimensional records(0).Items, EraseNestedFieldAndReturn(records(0).Items)\n"+
					"RunNestedScenario = records(0).Items(1, 1)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunNestedScenario()"))
	if err != nil {
		t.Fatalf("run nested UDT-array-element field refresh scenario: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("RunNestedScenario() = %v (%v), want 42 after nested field rank-changing ReDim", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
