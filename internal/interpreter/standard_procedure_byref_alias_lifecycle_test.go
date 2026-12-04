package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Erase through one ByRef alias must update the shared caller cell. A later
// ReDim through the other alias must allocate the same logical array again.
func TestStandardProcedureAliasedByRefArrayEraseAndReallocate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardAliasedByRefArrayErase",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "EraseAndGrowAliases",
				Parameters: []*ast.Parameter{
					{
						Name: "first",
						Type: &ast.TypeReference{Name: "Long"},
						Passing: ast.ByRef,
						Dimensions: []*ast.ArrayBound{{}},
					},
					{
						Name: "second",
						Type: &ast.TypeReference{Name: "Long"},
						Passing: ast.ByRef,
						Dimensions: []*ast.ArrayBound{{}},
					},
				},
				Body: parseStatementsForContext(
					"Erase first\n" +
						"ReDim second(3 To 4)\n" +
						"second(3) = 31\n" +
						"second(4) = 47",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\n" +
			"ReDim values(0 To 1)\n" +
			"values(0) = 10\n" +
			"values(1) = 20",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("EraseAndGrowAliases values, values")); err != nil {
		t.Fatalf("invoke procedure with aliased ByRef arrays: %v", err)
	}

	for expression, want := range map[string]int64{
		"LBound(values)": 3,
		"UBound(values)": 4,
		"values(3)":      31,
		"values(4)":      47,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after aliased Erase/ReDim: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after Erase through one alias and ReDim through the other", expression, got, numberErr, want)
		}
	}
}
