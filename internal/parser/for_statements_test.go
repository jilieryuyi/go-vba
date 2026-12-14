package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

func TestParseForNextLoop(t *testing.T) {
	stmts := parseStatements(t, "For i = 1 To 10 Step 2\n    total = total + i\nNext i")
	if len(stmts) != 1 {
		t.Fatalf("got %d statements", len(stmts))
	}
	loop, ok := stmts[0].(*ast.ForStatement)
	if !ok {
		t.Fatalf("statement type = %T", stmts[0])
	}
	if loop.Variable != "i" || loop.Step == nil || len(loop.Body) != 1 {
		t.Fatalf("unexpected For AST: %#v", loop)
	}
	if _, ok := loop.From.(*ast.LiteralExpression); !ok {
		t.Fatalf("From type = %T", loop.From)
	}
}

func TestParseForNextWithoutStepOrVariable(t *testing.T) {
	stmts := parseStatements(t, "For index = 0 To count\n    seen = index\nNext")
	loop, ok := stmts[0].(*ast.ForStatement)
	if !ok || loop.Step != nil || len(loop.Body) != 1 {
		t.Fatalf("unexpected For AST: %#v", stmts[0])
	}
}

func TestParseNestedForLoops(t *testing.T) {
	stmts := parseStatements(t, "For i = 1 To 2\n    For j = 1 To 3\n        total = total + 1\n    Next j\nNext i")
	outer, ok := stmts[0].(*ast.ForStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("unexpected outer loop: %#v", stmts[0])
	}
	inner, ok := outer.Body[0].(*ast.ForStatement)
	if !ok || inner.Variable != "j" || len(inner.Body) != 1 {
		t.Fatalf("unexpected inner loop: %#v", outer.Body[0])
	}
}

func TestParseForEachNextLoop(t *testing.T) {
	stmts := parseStatements(t, "For Each item In items\n    result = item\nNext item")
	loop, ok := stmts[0].(*ast.ForEachStatement)
	if !ok {
		t.Fatalf("statement type = %T", stmts[0])
	}
	if loop.Variable != "item" || len(loop.Body) != 1 {
		t.Fatalf("unexpected For Each AST: %#v", loop)
	}
	if collection, ok := loop.Collection.(*ast.IdentifierExpression); !ok || collection.Name != "items" {
		t.Fatalf("unexpected collection: %#v", loop.Collection)
	}
}

func TestForNextMismatchedVariableReportsDiagnostic(t *testing.T) {
	tokens, lexDiagnostics := lexer.New("For i = 1 To 3\nNext j").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	_, diagnostics := New(tokens).ParseStatements()
	found := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "PAR123" {
			found = true
			if !diagnostic.IsValid() {
				t.Errorf("invalid Next-variable diagnostic: %+v", diagnostic)
			}
		}
	}
	if !found {
		t.Fatalf("diagnostics=%+v, want PAR123", diagnostics)
	}
}

func TestParseForEachNextWithoutVariable(t *testing.T) {
	stmts := parseStatements(t, "For Each item In items\n    result = item\nNext")
	if len(stmts) != 1 {
		t.Fatalf("got %d statements, want 1", len(stmts))
	}
	loop, ok := stmts[0].(*ast.ForEachStatement)
	if !ok || loop.Variable != "item" || len(loop.Body) != 1 {
		t.Fatalf("unexpected For Each AST: %#v", stmts[0])
	}
}

func TestForEachNextMismatchedVariableReportsStableDiagnostic(t *testing.T) {
	tokens, lexDiagnostics := lexer.New("For Each item In items\nNext other").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	_, diagnostics := New(tokens).ParseStatements()
	found := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "PAR116" {
			found = true
			if !diagnostic.IsValid() {
				t.Errorf("invalid Next-variable diagnostic: %+v", diagnostic)
			}
		}
	}
	if !found {
		t.Fatalf("diagnostics=%+v, want PAR116", diagnostics)
	}
}

func TestNestedForEachInsideForLoop(t *testing.T) {
	source := "For i = 1 To 2\n    For Each item In items\n        total = total + i\n    Next item\nNext i"
	stmts := parseStatements(t, source)
	if len(stmts) != 1 {
		t.Fatalf("got %d statements, want 1", len(stmts))
	}
	outer, ok := stmts[0].(*ast.ForStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("unexpected outer For AST: %#v", stmts[0])
	}
	inner, ok := outer.Body[0].(*ast.ForEachStatement)
	if !ok || inner.Variable != "item" || len(inner.Body) != 1 {
		t.Fatalf("unexpected inner For Each AST: %#v", outer.Body[0])
	}
}

func TestParseNestedForLoopsWithCommaSeparatedNextCounters(t *testing.T) {
	source := "For i = 1 To 2\n    For j = 1 To 3\n        total = total + 1\n    Next j, i"
	stmts := parseStatements(t, source)
	if len(stmts) != 1 {
		t.Fatalf("got %d statements, want 1", len(stmts))
	}
	outer, ok := stmts[0].(*ast.ForStatement)
	if !ok || outer.Variable != "i" || len(outer.Body) != 1 {
		t.Fatalf("unexpected outer loop: %#v", stmts[0])
	}
	inner, ok := outer.Body[0].(*ast.ForStatement)
	if !ok || inner.Variable != "j" || len(inner.Body) != 1 {
		t.Fatalf("unexpected inner loop: %#v", outer.Body[0])
	}
	if inner.GetSpan().End.Column != 11 {
		t.Errorf("inner loop ends at column %d, want 11 (after Next j, excluding outer counter)", inner.GetSpan().End.Column)
	}
	if outer.GetSpan().End.Column != 14 {
		t.Errorf("outer loop ends at column %d, want 14 (after Next i)", outer.GetSpan().End.Column)
	}
}

func TestMultiCounterNextClosesAllNestedLoopsBeforeFollowingStatement(t *testing.T) {
	source := "For i = 1 To 2\n    For j = 1 To 3\n        total = total + 1\n    Next j, i\nafter = True"
	stmts := parseStatements(t, source)
	if len(stmts) != 2 {
		t.Fatalf("got %d top-level statements, want loop and following assignment", len(stmts))
	}
	outer, ok := stmts[0].(*ast.ForStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("unexpected outer loop: %#v", stmts[0])
	}
	if _, ok := outer.Body[0].(*ast.ForStatement); !ok {
		t.Fatalf("outer body = %#v, want nested For", outer.Body[0])
	}
	if _, ok := stmts[1].(*ast.AssignmentStatement); !ok {
		t.Fatalf("following statement = %T, want AssignmentStatement", stmts[1])
	}
}

func TestMultiCounterNextRejectsCountersWithoutEnclosingFor(t *testing.T) {
	tokens, lexDiagnostics := lexer.New("For j = 1 To 2\n    value = j\nNext j, i").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	_, diagnostics := New(tokens).ParseStatements()
	found := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "PAR123" {
			found = true
		}
	}
	if !found {
		t.Fatalf("diagnostics=%+v, want PAR123 for unmatched Next counter", diagnostics)
	}
}

func TestParseMixedForEachAndForWithMultiCounterNext(t *testing.T) {
	source := "For Each item In items\n    For index = 1 To 2\n        value = item\n    Next index, item\nafter = True"
	stmts := parseStatements(t, source)
	if len(stmts) != 2 {
		t.Fatalf("got %d top-level statements, want loop and following assignment", len(stmts))
	}
	outer, ok := stmts[0].(*ast.ForEachStatement)
	if !ok || outer.Variable != "item" || len(outer.Body) != 1 {
		t.Fatalf("unexpected outer For Each: %#v", stmts[0])
	}
	inner, ok := outer.Body[0].(*ast.ForStatement)
	if !ok || inner.Variable != "index" {
		t.Fatalf("unexpected inner For: %#v", outer.Body[0])
	}
	if _, ok := stmts[1].(*ast.AssignmentStatement); !ok {
		t.Fatalf("following statement = %T, want AssignmentStatement", stmts[1])
	}
}

func TestParseThreeNestedForLoopsWithSingleNextClause(t *testing.T) {
	source := "For a = 1 To 2\n    For b = 1 To 3\n        For c = 1 To 4\n            value = a + b + c\n        Next c, b, a\nafter = True"
	stmts := parseStatements(t, source)
	if len(stmts) != 2 {
		t.Fatalf("got %d top-level statements, want nested loop and following assignment", len(stmts))
	}
	outer, ok := stmts[0].(*ast.ForStatement)
	if !ok || outer.Variable != "a" || len(outer.Body) != 1 {
		t.Fatalf("unexpected outer loop: %#v", stmts[0])
	}
	middle, ok := outer.Body[0].(*ast.ForStatement)
	if !ok || middle.Variable != "b" || len(middle.Body) != 1 {
		t.Fatalf("unexpected middle loop: %#v", outer.Body[0])
	}
	inner, ok := middle.Body[0].(*ast.ForStatement)
	if !ok || inner.Variable != "c" || len(inner.Body) != 1 {
		t.Fatalf("unexpected inner loop: %#v", middle.Body[0])
	}
	if _, ok := stmts[1].(*ast.AssignmentStatement); !ok {
		t.Fatalf("following statement = %T, want AssignmentStatement", stmts[1])
	}
}

func TestParseNestedForLoopsWithOmittedNextVariableNames(t *testing.T) {
	source := "For a = 1 To 2\n    For b = 1 To 3\n        value = a + b\n    Next\nNext\nafter = True"
	stmts := parseStatements(t, source)
	if len(stmts) != 2 {
		t.Fatalf("got %d top-level statements, want nested loop and following assignment", len(stmts))
	}
	outer, ok := stmts[0].(*ast.ForStatement)
	if !ok || outer.Variable != "a" || len(outer.Body) != 1 {
		t.Fatalf("unexpected outer loop: %#v", stmts[0])
	}
	inner, ok := outer.Body[0].(*ast.ForStatement)
	if !ok || inner.Variable != "b" {
		t.Fatalf("unexpected inner loop: %#v", outer.Body[0])
	}
	if _, ok := stmts[1].(*ast.AssignmentStatement); !ok {
		t.Fatalf("following statement = %T, want AssignmentStatement", stmts[1])
	}
}

func TestMultiCounterNextReportsEveryExcessCounter(t *testing.T) {
	source := "For i = 1 To 2\n    For j = 1 To 3\n        value = i + j\n    Next j, i, k, m"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, diagnostics := New(tokens).ParseStatements()
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want one outer loop", len(statements))
	}
	count := 0
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "PAR123" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("got %d excess-counter diagnostics, want 2: %+v", count, diagnostics)
	}
}

func TestNextTrailingCommaReportsMissingCounter(t *testing.T) {
	tokens, lexDiagnostics := lexer.New("For i = 1 To 2\nNext i,").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	_, diagnostics := New(tokens).ParseStatements()
	found := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "PAR123" {
			found = true
			if !diagnostic.IsValid() {
				t.Errorf("invalid trailing-counter diagnostic: %+v", diagnostic)
			}
		}
	}
	if !found {
		t.Fatalf("diagnostics=%+v, want PAR123 for missing counter after comma", diagnostics)
	}
}


func TestMalformedNextCounterListRecoversLaterEnclosingCounter(t *testing.T) {
	tests := []struct {
		name   string
		clause string
	}{
		{name: "missing middle counter", clause: "Next j,,i"},
		{name: "missing innermost counter", clause: "Next ,i"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := "For i = 1 To 2\n    For j = 1 To 3\n        value = i + j\n    " + tt.clause + "\nafter = True"
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 2 {
				t.Fatalf("got %d top-level statements, want nested loop and following assignment: %#v", len(statements), statements)
			}
			outer, ok := statements[0].(*ast.ForStatement)
			if !ok || outer.Variable != "i" || len(outer.Body) != 1 {
				t.Fatalf("unexpected outer loop: %#v", statements[0])
			}
			if _, ok := outer.Body[0].(*ast.ForStatement); !ok {
				t.Fatalf("outer body = %#v, want nested For", outer.Body[0])
			}
			if _, ok := statements[1].(*ast.AssignmentStatement); !ok {
				t.Fatalf("following statement = %T, want AssignmentStatement", statements[1])
			}
			count := 0
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == "PAR123" {
					count++
					if !diagnostic.IsValid() {
						t.Errorf("invalid Next diagnostic: %+v", diagnostic)
					}
				}
			}
			if count != 1 {
				t.Fatalf("got %d PAR123 diagnostics, want exactly one: %+v", count, diagnostics)
			}
		})
	}
}


func TestMalformedNextRecoveryWithColonAndTrailingComment(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name:   "colon after recovered counters",
			source: "For i = 1 To 2\nFor j = 1 To 3\nNext j,,i: after = True",
		},
		{
			name:   "trailing comment after recovered counters",
			source: "For i = 1 To 2\nFor j = 1 To 3\nNext j,,i ' trailing comment\nafter = True",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The omitted counter between the two commas is malformed VBA, so a
			// PAR123 diagnostic is expected; recovery must still close both loops
			// and leave the following statement reachable.
			tokens, lexDiagnostics := lexer.New(tt.source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			stmts, diagnostics := New(tokens).ParseStatements()
			if len(stmts) != 2 {
				t.Fatalf("got %d top-level statements, want loop and following assignment: %#v", len(stmts), stmts)
			}
			outer, ok := stmts[0].(*ast.ForStatement)
			if !ok || outer.Variable != "i" || len(outer.Body) != 1 {
				t.Fatalf("unexpected outer loop: %#v", stmts[0])
			}
			inner, ok := outer.Body[0].(*ast.ForStatement)
			if !ok || inner.Variable != "j" {
				t.Fatalf("unexpected inner loop: %#v", outer.Body[0])
			}
			if _, ok := stmts[1].(*ast.AssignmentStatement); !ok {
				t.Fatalf("following statement = %T, want AssignmentStatement", stmts[1])
			}
			count := 0
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == "PAR123" {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("got %d PAR123 diagnostics, want exactly one: %+v", count, diagnostics)
			}
		})
	}
}

func TestMalformedNextCounterRecoveryAcrossForEachAndForNesting(t *testing.T) {
	tokens, lexDiagnostics := lexer.New("For Each item In items\nFor index = 1 To 2\nvalue = item\nNext index,,item\nafter = True").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	stmts, diagnostics := New(tokens).ParseStatements()
	if len(stmts) != 2 {
		t.Fatalf("got %d top-level statements, want For Each and following assignment: %#v", len(stmts), stmts)
	}
	outer, ok := stmts[0].(*ast.ForEachStatement)
	if !ok || outer.Variable != "item" || len(outer.Body) != 1 {
		t.Fatalf("unexpected outer For Each: %#v", stmts[0])
	}
	inner, ok := outer.Body[0].(*ast.ForStatement)
	if !ok || inner.Variable != "index" {
		t.Fatalf("unexpected inner For: %#v", outer.Body[0])
	}
	if _, ok := stmts[1].(*ast.AssignmentStatement); !ok {
		t.Fatalf("following statement = %T, want AssignmentStatement", stmts[1])
	}
	count := 0
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "PAR123" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("got %d PAR123 diagnostics, want exactly one: %+v", count, diagnostics)
	}
}

func TestMalformedNextCounterRecoveryReportsDiagnosticInMixedNesting(t *testing.T) {
	source := "For Each item In items\nFor index = 1 To 2\nNext index,,item\nafter = True"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	stmts, diagnostics := New(tokens).ParseStatements()
	if len(stmts) != 2 {
		t.Fatalf("got %d statements, want loop and following assignment: %#v", len(stmts), stmts)
	}
	count := 0
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "PAR123" {
			count++
			if !diagnostic.IsValid() {
				t.Errorf("invalid malformed-counter diagnostic: %+v", diagnostic)
			}
		}
	}
	if count != 1 {
		t.Fatalf("got %d PAR123 diagnostics, want exactly one: %+v", count, diagnostics)
	}
}


func TestMalformedMultiCounterNextRecoversThreeNestedForLoops(t *testing.T) {
	tests := []struct {
		name, clause string
	}{
		{name: "missing middle counter", clause: "Next c,,b,a"},
		{name: "missing innermost counter", clause: "Next ,b,a"},
		{name: "missing middle with trailing comment", clause: "Next c,,b,a ' recovered counters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := "For a = 1 To 2\nFor b = 1 To 3\nFor c = 1 To 4\nvalue = a + b + c\n" + tt.clause
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 1 {
				t.Fatalf("got %d top-level statements, want one recovered outer loop: %#v", len(statements), statements)
			}
			outer, ok := statements[0].(*ast.ForStatement)
			if !ok || outer.Variable != "a" || len(outer.Body) != 1 {
				t.Fatalf("unexpected outer For: %#v", statements[0])
			}
			middle, ok := outer.Body[0].(*ast.ForStatement)
			if !ok || middle.Variable != "b" || len(middle.Body) != 1 {
				t.Fatalf("unexpected middle For: %#v", outer.Body[0])
			}
			inner, ok := middle.Body[0].(*ast.ForStatement)
			if !ok || inner.Variable != "c" || len(inner.Body) != 1 {
				t.Fatalf("unexpected inner For: %#v", middle.Body[0])
			}
			count := 0
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == "PAR123" {
					count++
					if !diagnostic.IsValid() {
						t.Errorf("invalid PAR123 diagnostic: %+v", diagnostic)
					}
				}
			}
			if count != 1 {
				t.Fatalf("got %d PAR123 diagnostics, want exactly one for omitted counter: %+v", count, diagnostics)
			}
		})
	}
}

func TestMalformedMultiCounterNextAtEOFDoesNotLoseEnclosingLoopCounters(t *testing.T) {
	source := "For outer = 1 To 2\nFor middle = 1 To 3\nFor inner = 1 To 4\nNext inner,,middle,outer"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, diagnostics := New(tokens).ParseStatements()
	if len(statements) != 1 {
		t.Fatalf("got %d top-level statements, want one outer loop: %#v", len(statements), statements)
	}
	outer, ok := statements[0].(*ast.ForStatement)
	if !ok || outer.Variable != "outer" || len(outer.Body) != 1 {
		t.Fatalf("unexpected outer loop: %#v", statements[0])
	}
	middle, ok := outer.Body[0].(*ast.ForStatement)
	if !ok || middle.Variable != "middle" || len(middle.Body) != 1 {
		t.Fatalf("unexpected middle loop: %#v", outer.Body[0])
	}
	inner, ok := middle.Body[0].(*ast.ForStatement)
	if !ok || inner.Variable != "inner" {
		t.Fatalf("unexpected inner loop: %#v", middle.Body[0])
	}
	count := 0
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "PAR123" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("got %d PAR123 diagnostics, want exactly one: %+v", count, diagnostics)
	}
}


func TestMalformedMultiCounterNextRecoversThreeLevelMixedForEachNesting(t *testing.T) {
	source := "For Each outer In values\nFor middle = 1 To 3\nFor inner = 1 To 4\nNext inner,,middle,outer\nafter = True"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, diagnostics := New(tokens).ParseStatements()
	if len(statements) != 2 {
		t.Fatalf("got %d top-level statements, want recovered loop and following assignment: %#v", len(statements), statements)
	}
	outer, ok := statements[0].(*ast.ForEachStatement)
	if !ok || outer.Variable != "outer" || len(outer.Body) != 1 {
		t.Fatalf("unexpected outer For Each: %#v", statements[0])
	}
	middle, ok := outer.Body[0].(*ast.ForStatement)
	if !ok || middle.Variable != "middle" || len(middle.Body) != 1 {
		t.Fatalf("unexpected middle For: %#v", outer.Body[0])
	}
	inner, ok := middle.Body[0].(*ast.ForStatement)
	if !ok || inner.Variable != "inner" {
		t.Fatalf("unexpected inner For: %#v", middle.Body[0])
	}
	if _, ok := statements[1].(*ast.AssignmentStatement); !ok {
		t.Fatalf("following statement = %T, want AssignmentStatement", statements[1])
	}
	count := 0
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "PAR123" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("got %d PAR123 diagnostics, want one missing counter diagnostic: %+v", count, diagnostics)
	}
}
