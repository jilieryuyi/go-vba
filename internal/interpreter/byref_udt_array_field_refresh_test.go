package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A UDT array field is a ByRef proxy cell. Later argument evaluation may
// mutate that field through another ByRef call before the callee frame exists.
// The callee must validate the field's current array state, not its earlier
// argument-evaluation snapshot.
func TestByRefUDTArrayFieldRefreshesAfterLaterArgumentErasesIt(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefUDTArrayFieldRefresh",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "ArrayHolder",
				Fields: []*ast.VariableDeclarator{{
					Name: "Items",
					Type: longType,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{}},
				}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "holder",
				Type: &ast.TypeReference{Name: "ArrayHolder"},
			}}},
			procedure("EraseFieldAndReturn", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "values",
				Type: longType,
				Passing: ast.ByRef,
				IsArray: true,
				Dimensions: []*ast.ArrayBound{{}},
			}}, longType, "Erase values\nEraseFieldAndReturn = 7"),
			procedure("RebuildFieldAsTwoDimensional", ast.SubProcedure, []*ast.Parameter{
				{
					Name: "target",
					Type: longType,
					Passing: ast.ByRef,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{}, {}},
				},
				{Name: "trigger", Type: longType, Passing: ast.ByVal},
			}, nil, "ReDim target(0 To 1, 0 To 1)\ntarget(1, 1) = trigger * 6"),
			procedure("RunScenario", ast.FunctionProcedure, nil, longType,
				"ReDim holder.Items(0 To 3)\n"+
					"holder.Items(3) = 99\n"+
					"RebuildFieldAsTwoDimensional holder.Items, EraseFieldAndReturn(holder.Items)\n"+
					"RunScenario = holder.Items(1, 1)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunScenario()"))
	if err != nil {
		t.Fatalf("run UDT array-field ByRef refresh scenario: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("RunScenario() = %v (%v), want 42 after rank-changing ReDim", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
