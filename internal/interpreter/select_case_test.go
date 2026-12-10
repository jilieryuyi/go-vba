package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestSelectCaseUsesDeclaringModuleOptionCompare(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	booleanType := &ast.TypeReference{Name: "Boolean"}

	textModule := optionCompareModule("TextSelect", "Text",
		procedure("ValueMatch", ast.FunctionProcedure, nil, booleanType,
			"Select Case \"Alpha\"\nCase \"alpha\"\nValueMatch = True\nCase Else\nValueMatch = False\nEnd Select"),
		procedure("IsMatch", ast.FunctionProcedure, nil, booleanType,
			"Select Case \"Alpha\"\nCase Is = \"alpha\"\nIsMatch = True\nCase Else\nIsMatch = False\nEnd Select"),
	)
	binaryModule := optionCompareModule("BinarySelect", "Binary",
		procedure("ValueMatch", ast.FunctionProcedure, nil, booleanType,
			"Select Case \"Alpha\"\nCase \"alpha\"\nValueMatch = True\nCase Else\nValueMatch = False\nEnd Select"),
		procedure("IsMatch", ast.FunctionProcedure, nil, booleanType,
			"Select Case \"Alpha\"\nCase Is = \"alpha\"\nIsMatch = True\nCase Else\nIsMatch = False\nEnd Select"),
	)
	for _, module := range []*ast.Module{textModule, binaryModule} {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register %s: %v", module.Name, err)
		}
	}

	for _, tc := range []struct {
		expression string
		want       bool
	}{
		{"TextSelect.ValueMatch()", true},
		{"TextSelect.IsMatch()", true},
		{"BinarySelect.ValueMatch()", false},
		{"BinarySelect.IsMatch()", false},
		{"TextSelect.ValueMatch()", true},
		{"BinarySelect.ValueMatch()", false},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", tc.expression, err)
		}
		got, err := value.Bool()
		if err != nil || got != tc.want {
			t.Errorf("%s = %v (%v), want %v", tc.expression, got, err, tc.want)
		}
	}

	if ctx.Options.Compare != semantic.CompareBinary {
		t.Fatalf("context default Compare = %v, want Binary", ctx.Options.Compare)
	}
}

func TestSelectCaseRangeAndComparisonBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectBoundaries",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "result", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("RangeLow", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase 11 To 20\nRangeLow = 1\nCase Else\nRangeLow = 2\nEnd Select"),
			procedure("RangeLowerInclusive", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase 10 To 20\nRangeLowerInclusive = 1\nCase Else\nRangeLowerInclusive = 2\nEnd Select"),
			procedure("RangeUpperInclusive", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 20\nCase 10 To 20\nRangeUpperInclusive = 1\nCase Else\nRangeUpperInclusive = 2\nEnd Select"),
			procedure("IsGreaterEqual", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase Is >= 10\nIsGreaterEqual = 1\nCase Else\nIsGreaterEqual = 2\nEnd Select"),
			procedure("IsLess", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase Is < 10\nIsLess = 1\nCase Else\nIsLess = 2\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"SelectBoundaries.RangeLow()", 2},
		{"SelectBoundaries.RangeLowerInclusive()", 1},
		{"SelectBoundaries.RangeUpperInclusive()", 1},
		{"SelectBoundaries.IsGreaterEqual()", 1},
		{"SelectBoundaries.IsLess()", 2},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", tc.expression, err)
		}
		got, err := value.Int64()
		if err != nil || got != tc.want {
			t.Errorf("%s = %d (%v), want %d", tc.expression, got, err, tc.want)
		}
	}
}

func TestSelectCaseExecutesOnlyFirstMatchingClause(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectFirstMatch",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"Select Case 2\nCase 1, 2\nhits = hits + 1\nCase Is >= 2\nhits = hits + 10\nCase Else\nhits = hits + 100\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("SelectFirstMatch.hits"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 1 {
		t.Fatalf("hits = %v (%v), want 1 (only first matching Case body)", value, err)
	}
}
