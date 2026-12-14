package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

func parseSelectSource(t *testing.T, input string) ([]ast.Statement, int) {
	t.Helper()
	tokens, lexDiagnostics := lexer.New(input).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, diagnostics := New(tokens).ParseStatements()
	return statements, len(diagnostics)
}

func TestParseSelectCaseValuesAndElse(t *testing.T) {
	source := "Select Case score\nCase 1, 2\n    result = \"low\"\nCase Else\n    result = \"other\"\nEnd Select"
	statements, count := parseSelectSource(t, source)
	if count != 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, count)
	}
	selectStmt := statements[0].(*ast.SelectStatement)
	if len(selectStmt.Cases) != 2 || len(selectStmt.Cases[0].Tests) != 2 || !selectStmt.Cases[1].IsElse {
		t.Fatalf("unexpected Select AST: %#v", selectStmt)
	}
	first := selectStmt.Cases[0].Tests[0].(*ast.CaseTestExpression)
	if first.Kind != ast.CaseValue || first.Value == nil {
		t.Fatalf("unexpected value test: %#v", first)
	}
}

func TestParseSelectCaseRange(t *testing.T) {
	statements, count := parseSelectSource(t, "Select Case score\nCase 90 To 100\n    result = \"high\"\nEnd Select")
	if count != 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, count)
	}
	test := statements[0].(*ast.SelectStatement).Cases[0].Tests[0].(*ast.CaseTestExpression)
	if test.Kind != ast.CaseRange || test.Value == nil || test.Upper == nil {
		t.Fatalf("unexpected range test: %#v", test)
	}
}

func TestParseSelectCaseIsComparison(t *testing.T) {
	input := "Select Case score\nCase Is >= 60\n    result = \"pass\"\nEnd Select"
	statements, count := parseSelectSource(t, input)
	if count != 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, count)
	}
	test := statements[0].(*ast.SelectStatement).Cases[0].Tests[0].(*ast.CaseTestExpression)
	if test.Kind != ast.CaseComparison || test.Operator.Lexeme != ">=" || test.Value == nil {
		t.Fatalf("unexpected comparison test: %#v", test)
	}
	if test.GetSpan().Start.Offset != len("Select Case score\nCase ") {
		t.Fatalf("comparison span starts at %d, want Is keyword offset %d", test.GetSpan().Start.Offset, len("Select Case score\nCase "))
	}
}

func TestParseNestedSelectCase(t *testing.T) {
	source := "Select Case outerValue\nCase 1\n    Select Case innerValue\n    Case 2\n        result = 2\n    End Select\nCase Else\n    result = 0\nEnd Select"
	statements, count := parseSelectSource(t, source)
	if count != 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, count)
	}
	outer := statements[0].(*ast.SelectStatement)
	if len(outer.Cases) != 2 || len(outer.Cases[0].Body) != 1 {
		t.Fatalf("unexpected outer Select: %#v", outer)
	}
	if _, ok := outer.Cases[0].Body[0].(*ast.SelectStatement); !ok {
		t.Fatalf("nested statement = %#v, want SelectStatement", outer.Cases[0].Body[0])
	}
}

func TestSelectCaseMissingEndSelectReportsDiagnostic(t *testing.T) {
	statements, count := parseSelectSource(t, "Select Case score\nCase 1\n    result = 1")
	if len(statements) != 1 || count == 0 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, count)
	}
}

func TestMismatchedNestedBlockTerminatorRemainsForParent(t *testing.T) {
	input := "Select Case choice\nCase 1\nIf flag Then\n    result = 1\nEnd Select"
	statements, count := parseSelectSource(t, input)
	if count == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d, want outer Select preserved with missing inner End If diagnostic", statements, count)
	}
	outer, ok := statements[0].(*ast.SelectStatement)
	if !ok || len(outer.Cases) != 1 || len(outer.Cases[0].Body) != 1 {
		t.Fatalf("outer Select = %#v", statements[0])
	}
	if _, ok := outer.Cases[0].Body[0].(*ast.IfStatement); !ok {
		t.Fatalf("nested statement = %#v, want IfStatement", outer.Cases[0].Body[0])
	}
}


func TestSelectCaseElseMustBeUniqueAndFinal(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "duplicate else",
			source: "Select Case score\nCase Else\n result = 0\nCase Else\n result = 1\nEnd Select",
		},
		{
			name: "case after else",
			source: "Select Case score\nCase Else\n result = 0\nCase 1\n result = 1\nEnd Select",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			statements, diagnostics := parseSelectSource(t, test.source)
			if len(statements) != 1 {
				t.Fatalf("statements=%#v, want one recovered Select statement", statements)
			}
			if diagnostics == 0 {
				t.Fatal("expected diagnostic for invalid Case Else placement")
			}
		})
	}
}


func TestSelectCaseTrailingCommaReportsDiagnosticAndPreservesClause(t *testing.T) {
	input := "Select Case score\nCase 1,\n result = 1\nCase Else\n result = 0\nEnd Select"
	statements, diagnostics := parseSelectSource(t, input)
	if len(statements) != 1 || diagnostics == 0 {
		t.Fatalf("statements=%#v diagnostics=%d, want recovered Select and a diagnostic", statements, diagnostics)
	}
	selectStmt, ok := statements[0].(*ast.SelectStatement)
	if !ok || len(selectStmt.Cases) != 2 || len(selectStmt.Cases[0].Tests) != 1 || !selectStmt.Cases[1].IsElse {
		t.Fatalf("unexpected recovered Select AST: %#v", statements[0])
	}
}

func TestSelectCaseEmptyCommaItemReportsDiagnostic(t *testing.T) {
	statements, diagnostics := parseSelectSource(t, "Select Case score\nCase 1,,2\n result = 1\nEnd Select")
	if len(statements) != 1 || diagnostics == 0 {
		t.Fatalf("statements=%#v diagnostics=%d, want diagnostic for empty Case item", statements, diagnostics)
	}
}

func TestSelectCaseElseRejectsTrailingTestList(t *testing.T) {
	input := "Select Case score\nCase Else, 1\n result = 0\nEnd Select"
	tokens, lexDiagnostics := lexer.New(input).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, diagnostics := New(tokens).ParseStatements()
	if len(statements) != 1 || len(diagnostics) == 0 {
		t.Fatalf("statements=%#v diagnostics=%+v, want recovered Select and diagnostic", statements, diagnostics)
	}
	foundCode := false
	commaOffset := len("Select Case score\nCase Else")
	for _, diagnostic := range diagnostics {
		if diagnostic.Code != "PAR147" {
			continue
		}
		foundCode = true
		if !diagnostic.IsValid() || diagnostic.Span.Start.Offset != commaOffset {
			t.Errorf("PAR147 span = %+v, want valid span at comma offset %d", diagnostic.Span, commaOffset)
		}
	}
	if !foundCode {
		t.Fatalf("diagnostics=%+v, want dedicated PAR147 diagnostic", diagnostics)
	}
	selectStmt, ok := statements[0].(*ast.SelectStatement)
	if !ok || len(selectStmt.Cases) != 1 || !selectStmt.Cases[0].IsElse {
		t.Fatalf("unexpected recovered Select AST: %#v", statements[0])
	}
	if len(selectStmt.Cases[0].Body) != 1 {
		t.Fatalf("Case Else body = %#v, want following statement preserved after header recovery", selectStmt.Cases[0].Body)
	}
}

func TestSelectCaseElseAllowsColonBody(t *testing.T) {
	statements, diagnostics := parseSelectSource(t, "Select Case score\nCase Else: result = 0\nEnd Select")
	if len(statements) != 1 || diagnostics != 0 {
		t.Fatalf("statements=%#v diagnostics=%d, want valid inline Case Else body", statements, diagnostics)
	}
}

func TestSelectCaseElseHeaderRecoveryPreservesColonBody(t *testing.T) {
	input := "Select Case score\nCase Else, 1: result = 0\nEnd Select"
	tokens, lexDiagnostics := lexer.New(input).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, diagnostics := New(tokens).ParseStatements()
	if len(statements) != 1 || len(diagnostics) == 0 {
		t.Fatalf("statements=%#v diagnostics=%+v, want recovered Select and header diagnostic", statements, diagnostics)
	}
	selectStmt, ok := statements[0].(*ast.SelectStatement)
	if !ok || len(selectStmt.Cases) != 1 || len(selectStmt.Cases[0].Body) != 1 {
		t.Fatalf("recovered Select = %#v, want inline Case Else body preserved", statements)
	}
}


func TestSelectCaseRecoversValidTestsAfterEmptyCommaItems(t *testing.T) {
	tests := []struct {
		name, header string
	}{
		{name: "missing leading item", header: "Case ,1,2"},
		{name: "missing middle item", header: "Case 1,,2"},
		{name: "multiple empty items", header: "Case 1,,,2"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := "Select Case choice\n" + test.header + ": result = 7\nCase Else: result = 9\nEnd Select"
			tokens, lexDiagnostics := lexer.New(input).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 1 {
				t.Fatalf("statements=%#v, want one recovered Select", statements)
			}
			selectStmt, ok := statements[0].(*ast.SelectStatement)
			if !ok || len(selectStmt.Cases) != 2 {
				t.Fatalf("Select AST = %#v, want two clauses", statements[0])
			}
			first := selectStmt.Cases[0]
			if len(first.Tests) != 2 {
				t.Fatalf("recovered tests=%#v, want both valid values", first.Tests)
			}
			for i, want := range []string{"1", "2"} {
				testExpr, ok := first.Tests[i].(*ast.CaseTestExpression)
				if !ok || testExpr.Value == nil {
					t.Fatalf("test %d = %#v, want CaseTestExpression", i, first.Tests[i])
				}
				identifier, ok := testExpr.Value.(*ast.LiteralExpression)
				if !ok || identifier.Token.Lexeme != want {
					t.Fatalf("test %d value=%#v, want literal %s", i, testExpr.Value, want)
				}
			}
			if len(first.Body) != 1 || len(selectStmt.Cases[1].Body) != 1 {
				t.Fatalf("recovered bodies: first=%#v else=%#v", first.Body, selectStmt.Cases[1].Body)
			}
			found := false
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == "PAR140" {
					found = true
					if !diagnostic.IsValid() {
						t.Errorf("invalid PAR140 diagnostic: %+v", diagnostic)
					}
				}
			}
			if !found {
				t.Fatalf("diagnostics=%+v, want PAR140 for empty list item", diagnostics)
			}
		})
	}
}
