package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestSelectCaseUsesVariantNumericComparisonRules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectVariantNumeric",
		Declarations: []ast.Declaration{
			procedure("LongMatchesDouble", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 4\nCase 4#\nLongMatchesDouble = 1\nCase Else\nLongMatchesDouble = 0\nEnd Select"),
			procedure("BooleanMatchesNumeric", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case True\nCase -1\nBooleanMatchesNumeric = 1\nCase Else\nBooleanMatchesNumeric = 0\nEnd Select"),
			procedure("EmptyMatchesZero", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case Empty\nCase 0\nEmptyMatchesZero = 1\nCase Else\nEmptyMatchesZero = 0\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int64{
		"LongMatchesDouble":   1,
		"BooleanMatchesNumeric": 1,
		"EmptyMatchesZero":    1,
	} {
		t.Run(name, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext("SelectVariantNumeric." + name + "()"))
			if err != nil {
				t.Fatalf("evaluate %s: %v", name, err)
			}
			got, err := value.Int64()
			if err != nil || got != want {
				t.Fatalf("%s = %d (%v), want %d", name, got, err, want)
			}
		})
	}
}
