package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// TestSelectCaseRelationalOperatorBoundaries completes the relational Case Is
// boundary matrix. The selector is deliberately placed on both sides of each
// threshold so strict and inclusive operators cannot accidentally collapse
// into one another.
func TestSelectCaseRelationalOperatorBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectRelationalBoundaries",
		Declarations: []ast.Declaration{
			procedure("GreaterTrue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 11\nCase Is > 10\nGreaterTrue = 1\nCase Else\nGreaterTrue = 2\nEnd Select"),
			procedure("GreaterFalseAtBoundary", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase Is > 10\nGreaterFalseAtBoundary = 1\nCase Else\nGreaterFalseAtBoundary = 2\nEnd Select"),
			procedure("LessEqualTrueAtBoundary", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase Is <= 10\nLessEqualTrueAtBoundary = 1\nCase Else\nLessEqualTrueAtBoundary = 2\nEnd Select"),
			procedure("NotEqualTrue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 9\nCase Is <> 10\nNotEqualTrue = 1\nCase Else\nNotEqualTrue = 2\nEnd Select"),
			procedure("NotEqualFalse", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase Is <> 10\nNotEqualFalse = 1\nCase Else\nNotEqualFalse = 2\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		want int64
	}{
		{"GreaterTrue", 1},
		{"GreaterFalseAtBoundary", 2},
		{"LessEqualTrueAtBoundary", 1},
		{"NotEqualTrue", 1},
		{"NotEqualFalse", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext("SelectRelationalBoundaries." + tc.name + "()"))
			if err != nil {
				t.Fatalf("evaluate %s: %v", tc.name, err)
			}
			got, err := value.Int64()
			if err != nil || got != tc.want {
				t.Fatalf("%s = %d (%v), want %d", tc.name, got, err, tc.want)
			}
		})
	}
}
