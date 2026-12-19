package parser

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/token"
	"testing"
)

// Source: internal/parser/do_statements_test.go
func TestParseDoLoopPreconditionWhile(t *testing.T) {
	stmts := parseStatements(t, "Do While ready\n    count = count + 1\nLoop")
	loop, ok := stmts[0].(*ast.DoStatement)
	if !ok || loop.PreCondition == nil || loop.PreUntil || loop.PostCondition != nil || len(loop.Body) != 1 {
		t.Fatalf("unexpected Do While AST: %#v", stmts[0])
	}
}

func TestParseDoLoopPreconditionUntil(t *testing.T) {
	stmts := parseStatements(t, "Do Until finished\n    finished = True\nLoop")
	loop := stmts[0].(*ast.DoStatement)
	if loop.PreCondition == nil || !loop.PreUntil || loop.PostCondition != nil {
		t.Fatalf("unexpected Do Until AST: %#v", loop)
	}
}

func TestParseDoLoopPostconditionWhile(t *testing.T) {
	stmts := parseStatements(t, "Do\n    count = count + 1\nLoop While count < 10")
	loop := stmts[0].(*ast.DoStatement)
	if loop.PreCondition != nil || loop.PostCondition == nil || loop.PostUntil || len(loop.Body) != 1 {
		t.Fatalf("unexpected Loop While AST: %#v", loop)
	}
}

func TestParseDoLoopPostconditionUntil(t *testing.T) {
	stmts := parseStatements(t, "Do\n    ready = True\nLoop Until ready")
	loop := stmts[0].(*ast.DoStatement)
	if loop.PreCondition != nil || loop.PostCondition == nil || !loop.PostUntil {
		t.Fatalf("unexpected Loop Until AST: %#v", loop)
	}
}

func TestParseDoLoopWithoutCondition(t *testing.T) {
	stmts := parseStatements(t, "Do\n    work = work + 1\nLoop")
	loop := stmts[0].(*ast.DoStatement)
	if loop.PreCondition != nil || loop.PostCondition != nil || len(loop.Body) != 1 {
		t.Fatalf("unexpected unconditional Do AST: %#v", loop)
	}
}

func TestParseNestedDoLoops(t *testing.T) {
	src := "Do While outerReady\n    Do Until innerDone\n        innerDone = True\n    Loop\n    outerReady = False\nLoop"
	stmts := parseStatements(t, src)
	outer := stmts[0].(*ast.DoStatement)
	if len(outer.Body) != 2 {
		t.Fatalf("outer body has %d statements", len(outer.Body))
	}
	inner, ok := outer.Body[0].(*ast.DoStatement)
	if !ok || !inner.PreUntil || len(inner.Body) != 1 {
		t.Fatalf("unexpected nested Do AST: %#v", outer.Body[0])
	}
}

func TestDoLoopMissingLoopReportsDiagnostic(t *testing.T) {
	tokens, _ := lexer.New("Do While ready\n    count = count + 1").Scan()
	_, diagnostics := New(tokens).ParseStatements()
	if len(diagnostics) == 0 {
		t.Fatal("expected missing Loop diagnostic")
	}
}

// Source: internal/parser/for_statements_test.go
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

// Source: internal/parser/raise_event_test.go
func TestParseRaiseEventWithArguments(t *testing.T) {
	tokens, lexDiags := lexer.New("RaiseEvent Completed(42, message)\n").Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	statements, diagnostics := New(tokens).ParseStatements()
	if len(diagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", diagnostics)
	}
	if len(statements) != 1 {
		t.Fatalf("got %d statements", len(statements))
	}
	stmt, ok := statements[0].(*ast.RaiseEventStatement)
	if !ok {
		t.Fatalf("statement type = %T", statements[0])
	}
	if stmt.Name != "Completed" || len(stmt.Arguments) != 2 {
		t.Fatalf("unexpected RaiseEvent statement: %#v", stmt)
	}
	if _, ok := stmt.Arguments[0].Value.(*ast.LiteralExpression); !ok {
		t.Fatalf("first argument type = %T, want literal", stmt.Arguments[0].Value)
	}
}

func TestParseRaiseEventWithoutArguments(t *testing.T) {
	tokens, _ := lexer.New("RaiseEvent Reset\n").Scan()
	statements, diagnostics := New(tokens).ParseStatements()
	if len(diagnostics) != 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%+v", statements, diagnostics)
	}
	stmt, ok := statements[0].(*ast.RaiseEventStatement)
	if !ok || stmt.Name != "Reset" || len(stmt.Arguments) != 0 {
		t.Fatalf("unexpected RaiseEvent statement: %#v", statements[0])
	}
}

func TestRaiseEventRequiresEventName(t *testing.T) {
	tokens, _ := lexer.New("RaiseEvent 1 + 2\n").Scan()
	_, diagnostics := New(tokens).ParseStatements()
	if len(diagnostics) == 0 {
		t.Fatal("expected invalid RaiseEvent target diagnostic")
	}
}

// Source: internal/parser/select_statements_test.go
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

// Source: internal/parser/statements_test.go
func parseStatements(t *testing.T, src string) []ast.Statement {
	t.Helper()
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	stmts, diags := New(tokens).ParseStatements()
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	return stmts
}

func TestParseAssignmentAndExpressionStatements(t *testing.T) {
	stmts := parseStatements(t, "x = 1\nx")
	if len(stmts) != 2 {
		t.Fatalf("got %d statements", len(stmts))
	}
	if _, ok := stmts[0].(*ast.AssignmentStatement); !ok {
		t.Fatalf("first = %#v", stmts[0])
	}
	if _, ok := stmts[1].(*ast.ExpressionStatement); !ok {
		t.Fatalf("second = %#v", stmts[1])
	}
}

func TestParseBlockIfElse(t *testing.T) {
	src := "If ready Then\n    result = 1\nElse\n    result = 0\nEnd If"
	stmts := parseStatements(t, src)
	if len(stmts) != 1 {
		t.Fatalf("got %d statements", len(stmts))
	}
	stmt, ok := stmts[0].(*ast.IfStatement)
	if !ok {
		t.Fatalf("statement = %#v", stmts[0])
	}
	if len(stmt.Branches) != 1 || len(stmt.Branches[0].Body) != 1 || len(stmt.ElseBody) != 1 {
		t.Fatalf("unexpected If structure: %#v", stmt)
	}
	if !stmt.Branches[0].GetSpan().IsValid() {
		t.Fatalf("If branch has invalid source span: %#v", stmt.Branches[0])
	}
}

func TestParseSingleLineIf(t *testing.T) {
	stmts := parseStatements(t, "If ready Then result = 1 Else result = 0")
	if len(stmts) != 1 {
		t.Fatalf("got %d statements", len(stmts))
	}
	stmt := stmts[0].(*ast.IfStatement)
	if len(stmt.Branches[0].Body) != 1 || len(stmt.ElseBody) != 1 {
		t.Fatalf("unexpected single-line If: %#v", stmt)
	}
}

func TestParseSingleLineIfMultipleColonSeparatedStatements(t *testing.T) {
	stmts := parseStatements(t, "If ready Then first = 1: second = 2 Else third = 3: fourth = 4")
	if len(stmts) != 1 {
		t.Fatalf("got %d top-level statements, want one If statement", len(stmts))
	}
	stmt, ok := stmts[0].(*ast.IfStatement)
	if !ok || len(stmt.Branches) != 1 {
		t.Fatalf("statement = %#v, want one-branch If", stmts[0])
	}
	if got := len(stmt.Branches[0].Body); got != 2 {
		t.Fatalf("Then body has %d statements, want 2: %#v", got, stmt.Branches[0].Body)
	}
	if got := len(stmt.ElseBody); got != 2 {
		t.Fatalf("Else body has %d statements, want 2: %#v", got, stmt.ElseBody)
	}
}

func TestParseSingleLineIfMultipleStatementsWithoutElse(t *testing.T) {
	stmts := parseStatements(t, "If ready Then first = 1: second = 2")
	if len(stmts) != 1 {
		t.Fatalf("got %d top-level statements, want one If statement", len(stmts))
	}
	stmt, ok := stmts[0].(*ast.IfStatement)
	if !ok || len(stmt.Branches) != 1 || len(stmt.Branches[0].Body) != 2 || len(stmt.ElseBody) != 0 {
		t.Fatalf("unexpected single-line If: %#v", stmts[0])
	}
}

func TestParseNestedSingleLineIfBindsElseToNearestIf(t *testing.T) {
	stmts := parseStatements(t, "If outer Then If inner Then first = 1 Else second = 2 Else third = 3")
	if len(stmts) != 1 {
		t.Fatalf("got %d top-level statements, want one If statement", len(stmts))
	}
	outer, ok := stmts[0].(*ast.IfStatement)
	if !ok || len(outer.Branches) != 1 || len(outer.Branches[0].Body) != 1 || len(outer.ElseBody) != 1 {
		t.Fatalf("unexpected outer If: %#v", stmts[0])
	}
	inner, ok := outer.Branches[0].Body[0].(*ast.IfStatement)
	if !ok || len(inner.ElseBody) != 1 || len(inner.Branches[0].Body) != 1 {
		t.Fatalf("unexpected nested If: %#v", outer.Branches[0].Body[0])
	}
}

func TestParseNestedIfInsideSingleLineElseBranch(t *testing.T) {
	stmts := parseStatements(t, "If outer Then first = 1 Else If inner Then second = 2 Else third = 3")
	if len(stmts) != 1 {
		t.Fatalf("got %d top-level statements, want one If statement", len(stmts))
	}
	outer, ok := stmts[0].(*ast.IfStatement)
	if !ok || len(outer.ElseBody) != 1 {
		t.Fatalf("unexpected outer If: %#v", stmts[0])
	}
	inner, ok := outer.ElseBody[0].(*ast.IfStatement)
	if !ok || len(inner.Branches[0].Body) != 1 || len(inner.ElseBody) != 1 {
		t.Fatalf("unexpected nested If in Else branch: %#v", outer.ElseBody[0])
	}
}

func TestParseLabelAndGoTo(t *testing.T) {
	stmts := parseStatements(t, "retry:\nGoTo retry")
	if len(stmts) != 2 {
		t.Fatalf("got %d statements", len(stmts))
	}
	if _, ok := stmts[0].(*ast.LabelStatement); !ok {
		t.Fatalf("first = %#v", stmts[0])
	}
	if jump, ok := stmts[1].(*ast.GoToStatement); !ok || jump.Label != "retry" {
		t.Fatalf("second = %#v", stmts[1])
	}
}

func TestParseUnparenthesizedProcedureCalls(t *testing.T) {
	for _, source := range []string{
		"Foo value",
		"Foo first, second",
		"Call Foo(value)",
		"Call Foo first, second",
		"Call Foo",
		"obj.Run value",
	} {
		statements := parseStatements(t, source)
		if len(statements) != 1 {
			t.Fatalf("%s: got %d statements, want 1", source, len(statements))
		}
		expression, ok := statements[0].(*ast.ExpressionStatement)
		if !ok {
			t.Fatalf("%s: statement = %T, want ExpressionStatement", source, statements[0])
		}
		call, ok := expression.Expression.(*ast.CallExpression)
		if !ok {
			t.Fatalf("%s: expression = %T, want CallExpression", source, expression.Expression)
		}
		if source == "Foo first, second" || source == "Call Foo first, second" {
			if len(call.Arguments) != 2 {
				t.Fatalf("%s: got %d arguments, want 2", source, len(call.Arguments))
			}
		}
	}
}

// An unparenthesized call may omit positional arguments, exactly like the
// parenthesized form. The omission must occupy its own slot so the binding
// plan keeps later arguments aligned with their declared parameters.
func TestParseUnparenthesizedCallPreservesOmittedArgumentPlaceholders(t *testing.T) {
	statements := parseStatements(t, "obj.Run counter, , 3, 4")
	expression, ok := statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement = %T, want ExpressionStatement", statements[0])
	}
	call, ok := expression.Expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("expression = %T, want CallExpression", expression.Expression)
	}
	if len(call.Arguments) != 4 {
		t.Fatalf("got %d arguments, want 4", len(call.Arguments))
	}
	if _, ok := call.Arguments[1].Value.(*ast.MissingExpression); !ok {
		t.Fatalf("argument 1 = %T, want MissingExpression placeholder", call.Arguments[1].Value)
	}
	for _, index := range []int{0, 2, 3} {
		if _, ok := call.Arguments[index].Value.(*ast.MissingExpression); ok {
			t.Fatalf("argument %d was unexpectedly treated as omitted", index)
		}
	}
}

func TestParseUnparenthesizedCallRejectsTrailingComma(t *testing.T) {	tokens, _ := lexer.New("Foo first,").Scan()
	statements, diagnostics := New(tokens).ParseStatements()
	if len(statements) != 0 || len(diagnostics) == 0 {
		t.Fatalf("statements=%#v diagnostics=%+v; expected syntax diagnostic", statements, diagnostics)
	}
}

func TestParseIdentifierExpressionIsNotMistakenForCall(t *testing.T) {
	statements := parseStatements(t, "value")
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(statements))
	}
	expression := statements[0].(*ast.ExpressionStatement).Expression
	if _, ok := expression.(*ast.IdentifierExpression); !ok {
		t.Fatalf("expression = %T, want IdentifierExpression", expression)
	}
}

func TestParseReDimAndEraseStatements(t *testing.T) {
	statements := parseStatements(t, "ReDim values(1 To 3, -2 To 2)\nReDim Preserve values(1 To 3, -2 To 4)\nErase values, cache")
	if len(statements) != 3 {
		t.Fatalf("got %d statements, want 3", len(statements))
	}
	first, ok := statements[0].(*ast.ReDimStatement)
	if !ok || first.Preserve || len(first.Targets) != 1 {
		t.Fatalf("first statement = %#v, want non-Preserve ReDim", statements[0])
	}
	if first.Targets[0].Name != "values" || len(first.Targets[0].Dimensions) != 2 {
		t.Fatalf("first ReDim target = %#v, want two dimensions", first.Targets[0])
	}
	if first.Targets[0].Dimensions[0].Lower == nil || first.Targets[0].Dimensions[1].Lower == nil {
		t.Fatalf("explicit lower bounds were not preserved: %#v", first.Targets[0].Dimensions)
	}
	second, ok := statements[1].(*ast.ReDimStatement)
	if !ok || !second.Preserve || len(second.Targets) != 1 {
		t.Fatalf("second statement = %#v, want ReDim Preserve", statements[1])
	}
	erase, ok := statements[2].(*ast.EraseStatement)
	if !ok || len(erase.Names) != 2 || erase.Names[0] != "values" || erase.Names[1] != "cache" {
		t.Fatalf("third statement = %#v, want Erase values, cache", statements[2])
	}
}

func TestReDimAndEraseParserRejectInvalidTargets(t *testing.T) {
	cases := []string{
		"ReDim",
		"ReDim values",
		"Erase",
		"Erase values,",
	}
	for _, source := range cases {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("statements=%#v diagnostics=%+v, want a syntax diagnostic", statements, diagnostics)
			}
		})
	}
}

func TestParseResumeModes(t *testing.T) {
	for _, tc := range []struct {
		source string
		mode   ast.ResumeMode
		label  string
	}{
		{source: "Resume", mode: ast.ResumeCurrent},
		{source: "Resume Next", mode: ast.ResumeNextStatement},
		{source: "Resume Retry", mode: ast.ResumeLabel, label: "Retry"},
	} {
		statements := parseStatements(t, tc.source)
		if len(statements) != 1 {
			t.Fatalf("%q: got %d statements", tc.source, len(statements))
		}
		got, ok := statements[0].(*ast.ResumeStatement)
		if !ok || got.Mode != tc.mode || got.Label != tc.label {
			t.Fatalf("%q: got %#v, want mode=%d label=%q", tc.source, statements[0], tc.mode, tc.label)
		}
	}
}

func TestParseWidthFileStatement(t *testing.T) {
	statements := parseStatements(t, "Width #1, 120")
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(statements))
	}
	statement, ok := statements[0].(*ast.WidthFileStatement)
	if !ok {
		t.Fatalf("statement = %T, want WidthFileStatement", statements[0])
	}
	if statement.FileNumber == nil || statement.LineWidth == nil {
		t.Fatalf("Width statement operands missing: %#v", statement)
	}
	if !statement.GetSpan().IsValid() {
		t.Fatalf("Width statement has invalid span: %#v", statement.GetSpan())
	}
}

func TestWidthFileStatementRequiresMarkedFileNumberAndWidth(t *testing.T) {
	for _, source := range []string{"Width 1, 80", "Width #1", "Width #, 80", "Width #1,"} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("accepted invalid Width statement: statements=%#v diagnostics=%+v", statements, diagnostics)
			}
		})
	}
}

func TestParseResetFileStatement(t *testing.T) {
	statements := parseStatements(t, "Reset")
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(statements))
	}
	statement, ok := statements[0].(*ast.ResetFileStatement)
	if !ok {
		t.Fatalf("statement = %T, want ResetFileStatement", statements[0])
	}
	if !statement.GetSpan().IsValid() {
		t.Fatalf("Reset statement has invalid span: %#v", statement.GetSpan())
	}
}

func TestResetFileStatementRejectsOperands(t *testing.T) {
	for _, source := range []string{"Reset 1", "Reset #1", "Reset, 2"} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("accepted invalid Reset: statements=%#v diagnostics=%+v", statements, diagnostics)
			}
		})
	}
}

func TestParseOpenCloseFileStatements(t *testing.T) {
	statements := parseStatements(t, "Open \"input.txt\" For Input As #1\nOpen path For Binary Access Read Write As #FreeFile(0)\nClose #1, #2\nClose")
	if len(statements) != 4 {
		t.Fatalf("got %d statements, want 4", len(statements))
	}
	openInput, ok := statements[0].(*ast.OpenFileStatement)
	if !ok || openInput.Mode != ast.VBAFileInput || openInput.Access != ast.VBAFileRead {
		t.Fatalf("first statement = %#v", statements[0])
	}
	openBinary, ok := statements[1].(*ast.OpenFileStatement)
	if !ok || openBinary.Mode != ast.VBAFileBinary || openBinary.Access != ast.VBAFileReadWrite {
		t.Fatalf("second statement = %#v", statements[1])
	}
	closeSome, ok := statements[2].(*ast.CloseFileStatement)
	if !ok || closeSome.All || len(closeSome.FileNumbers) != 2 {
		t.Fatalf("third statement = %#v", statements[2])
	}
	closeAll, ok := statements[3].(*ast.CloseFileStatement)
	if !ok || !closeAll.All {
		t.Fatalf("fourth statement = %#v", statements[3])
	}
}

// MS-VBAL §5.4.5.1.1 defines file-number as either a marked (#expr)
// or unmarked expression. Keep both spellings covered in this single
// parser statement test file.
func TestParseUnmarkedFileNumbers(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   any
	}{
		{name: "Open", source: `Open "unmarked.txt" For Input As 1`, want: (*ast.OpenFileStatement)(nil)},
		{name: "Close", source: `Close 1, 2`, want: (*ast.CloseFileStatement)(nil)},
		{name: "Get", source: `Get 1, value`, want: (*ast.GetFileStatement)(nil)},
		{name: "Put", source: `Put 1, value`, want: (*ast.PutFileStatement)(nil)},
		{name: "Seek", source: `Seek 1, 2`, want: (*ast.SeekFileStatement)(nil)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			statements := parseStatements(t, test.source)
			if len(statements) != 1 {
				t.Fatalf("got %d statements, want 1", len(statements))
			}
			switch test.want.(type) {
			case *ast.OpenFileStatement:
				if _, ok := statements[0].(*ast.OpenFileStatement); !ok {
					t.Fatalf("statement = %T, want OpenFileStatement", statements[0])
				}
			case *ast.CloseFileStatement:
				if _, ok := statements[0].(*ast.CloseFileStatement); !ok {
					t.Fatalf("statement = %T, want CloseFileStatement", statements[0])
				}
			case *ast.GetFileStatement:
				if _, ok := statements[0].(*ast.GetFileStatement); !ok {
					t.Fatalf("statement = %T, want GetFileStatement", statements[0])
				}
			case *ast.PutFileStatement:
				if _, ok := statements[0].(*ast.PutFileStatement); !ok {
					t.Fatalf("statement = %T, want PutFileStatement", statements[0])
				}
			case *ast.SeekFileStatement:
				if _, ok := statements[0].(*ast.SeekFileStatement); !ok {
					t.Fatalf("statement = %T, want SeekFileStatement", statements[0])
				}
			}
		})
	}
}

func TestParseOpenFileLockModes(t *testing.T) {
	tests := []struct {
		source string
		want   ast.VBAFileLock
	}{
		{`Open "shared.txt" For Output Shared As #1`, ast.VBAFileShared},
		{`Open "read.txt" For Binary Access Read Lock Read As #2`, ast.VBAFileLockRead},
		{`Open "write.txt" For Binary Access Write Lock Write As #3`, ast.VBAFileLockWrite},
		{`Open "both.txt" For Random Lock Read Write As #4`, ast.VBAFileLockReadWrite},
	}
	for _, test := range tests {
		stmt, ok := parseStatements(t, test.source)[0].(*ast.OpenFileStatement)
		if !ok || !stmt.LockSpecified || stmt.Lock != test.want {
			t.Errorf("%s: statement = %#v, want lock %d", test.source, stmt, test.want)
		}
	}
	stmt, ok := parseStatements(t, `Open "default.txt" For Input As #5`)[0].(*ast.OpenFileStatement)
	if !ok || stmt.LockSpecified || stmt.Lock != ast.VBAFileShared {
		t.Fatalf("omitted lock should preserve implicit Shared: %#v", stmt)
	}
}

func TestParseOpenAppendDefaultsToReadWriteAccess(t *testing.T) {
	stmt, ok := parseStatements(t, `Open "append.txt" For Append As #6`)[0].(*ast.OpenFileStatement)
	if !ok || stmt.Access != ast.VBAFileReadWrite {
		t.Fatalf("Append default access = %#v, want Read Write", stmt)
	}
}

func TestParseOpenRandomFileRecordLength(t *testing.T) {
	statements := parseStatements(t, "Open \"records.dat\" For Random As #3 Len = 16")
	stmt, ok := statements[0].(*ast.OpenFileStatement)
	if !ok || stmt.Mode != ast.VBAFileRandom || stmt.RecordLength == nil {
		t.Fatalf("Random Open statement = %#v", statements[0])
	}
}

func TestOpenFileParserRejectsIncompleteClauses(t *testing.T) {
	for _, source := range []string{
		"Open \"x\" Input As #1",
		"Open \"x\" For Unknown As #1",
		"Open \"x\" For Random As #1 Len",
		"Open \"x\" For Random As #1 Len =",
		"Open \"x\" For Input As #",
		"Open \"x\" For Input As",
		"Open \"x\" For Binary Lock As #1",
		"Open \"x\" For Binary Lock Execute As #1",
		"Close #1,",
		"Close ,",
	} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("statements=%#v diagnostics=%+v; expected parse error", statements, diagnostics)
			}
		})
	}
}

func TestParsePrintFileStatement(t *testing.T) {
	statements := parseStatements(t, "Print #1, \"hello\"; value, 42;")
	if len(statements) != 1 {
		t.Fatalf("got %d statements", len(statements))
	}
	stmt, ok := statements[0].(*ast.PrintFileStatement)
	if !ok || len(stmt.Items) != 3 || stmt.TrailingSeparator != token.Semicolon {
		t.Fatalf("Print statement = %#v", statements[0])
	}
}

func TestParseLineInputFileStatement(t *testing.T) {
	statements := parseStatements(t, "Line Input #1, lineText")
	stmt, ok := statements[0].(*ast.LineInputFileStatement)
	if !ok || stmt.Target == nil || stmt.FileNumber == nil {
		t.Fatalf("Line Input statement = %#v", statements[0])
	}
}

func TestParseWriteAndInputFileStatements(t *testing.T) {
	statements := parseStatements(t, "Write #1, name, age, active\nInput #1, name, age, active")
	if len(statements) != 2 {
		t.Fatalf("got %d statements", len(statements))
	}
	write, ok := statements[0].(*ast.WriteFileStatement)
	if !ok || len(write.Values) != 3 {
		t.Fatalf("Write # = %#v", statements[0])
	}
	input, ok := statements[1].(*ast.InputFileStatement)
	if !ok || len(input.Targets) != 3 {
		t.Fatalf("Input # = %#v", statements[1])
	}
}

func TestWriteInputParserRejectsMissingFields(t *testing.T) {
	for _, source := range []string{"Write #1,", "Input #1,", "Write #, 1"} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("accepted invalid source: %#v", statements)
			}
		})
	}
}

func TestParseGetPutSeekFileStatements(t *testing.T) {
	statements := parseStatements(t, "Get #1, buffer\nGet #1, 2, buffer\nGet #1,, buffer\nPut #1, value\nPut #1, 2, value\nPut #1,, value\nSeek #1, 12")
	if len(statements) != 7 {
		t.Fatalf("got %d statements, want 7", len(statements))
	}
	get := statements[0].(*ast.GetFileStatement)
	if get.RecordNumber != nil || get.Target == nil {
		t.Fatalf("unexpected Get without record number: %#v", get)
	}
	get = statements[1].(*ast.GetFileStatement)
	if get.RecordNumber == nil || get.Target == nil {
		t.Fatalf("unexpected Get with record number: %#v", get)
	}
	get = statements[2].(*ast.GetFileStatement)
	if get.RecordNumber != nil || get.Target == nil {
		t.Fatalf("unexpected Get with omitted record number: %#v", get)
	}
	put := statements[3].(*ast.PutFileStatement)
	if put.RecordNumber != nil || put.Value == nil {
		t.Fatalf("unexpected Put without record number: %#v", put)
	}
	put = statements[4].(*ast.PutFileStatement)
	if put.RecordNumber == nil || put.Value == nil {
		t.Fatalf("unexpected Put with record number: %#v", put)
	}
	put = statements[5].(*ast.PutFileStatement)
	if put.RecordNumber != nil || put.Value == nil {
		t.Fatalf("unexpected Put with omitted record number: %#v", put)
	}
	if _, ok := statements[6].(*ast.SeekFileStatement); !ok {
		t.Fatalf("last statement = %T, want SeekFileStatement", statements[6])
	}
}

func TestGetPutSeekParserRejectsMissingOperands(t *testing.T) {
	for _, source := range []string{"Get #1,", "Get #1,,", "Put #1,", "Put #1,,", "Seek #1,"} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("statements=%#v diagnostics=%+v, want syntax diagnostic", statements, diagnostics)
			}
		})
	}
}

func TestParseReDimAndEraseUDTArrayFieldTargets(t *testing.T) {
	statements := parseStatements(t, "ReDim record.Items(0 To 2)\nReDim Preserve record.Items(0 To 4)\nErase record.Items")
	if len(statements) != 3 {
		t.Fatalf("got %d statements, want 3", len(statements))
	}
	redim, ok := statements[0].(*ast.ReDimStatement)
	if !ok || len(redim.Targets) != 1 || redim.Targets[0].Target == nil {
		t.Fatalf("ReDim target = %#v", statements[0])
	}
	member, ok := redim.Targets[0].Target.(*ast.MemberExpression)
	if !ok || member.Name != "Items" {
		t.Fatalf("ReDim member target = %#v", redim.Targets[0].Target)
	}
	preserve, ok := statements[1].(*ast.ReDimStatement)
	if !ok || !preserve.Preserve || preserve.Targets[0].Target == nil {
		t.Fatalf("ReDim Preserve target = %#v", statements[1])
	}
	erase, ok := statements[2].(*ast.EraseStatement)
	if !ok || len(erase.Targets) != 1 {
		t.Fatalf("Erase target = %#v", statements[2])
	}
	if _, ok := erase.Targets[0].(*ast.MemberExpression); !ok {
		t.Fatalf("Erase member target = %#v", erase.Targets[0])
	}
}


func TestParseRandomizeStatementWithAndWithoutSeed(t *testing.T) {
	statements := parseStatements(t, "Randomize 42\nRandomize")
	if len(statements) != 2 {
		t.Fatalf("got %d statements, want 2", len(statements))
	}
	withSeed, ok := statements[0].(*ast.RandomizeStatement)
	if !ok || withSeed.Seed == nil {
		t.Fatalf("first statement = %#v, want Randomize with seed", statements[0])
	}
	withoutSeed, ok := statements[1].(*ast.RandomizeStatement)
	if !ok || withoutSeed.Seed != nil {
		t.Fatalf("second statement = %#v, want Randomize without seed", statements[1])
	}
}


func TestParseOpenWithoutModeDefaultsToRandom(t *testing.T) {
	for _, source := range []string{
		`Open "records.dat" As #1`,
		`Open "records.dat" Shared As #2`,
		`Open "records.dat" Access Read Write As #3`,
	} {
		statements := parseStatements(t, source)
		if len(statements) != 1 {
			t.Fatalf("%q: got %d statements, want 1", source, len(statements))
		}
		open, ok := statements[0].(*ast.OpenFileStatement)
		if !ok {
			t.Fatalf("%q: statement = %T, want OpenFileStatement", source, statements[0])
		}
		if open.Mode != ast.VBAFileRandom {
			t.Errorf("%q: mode = %d, want Random", source, open.Mode)
		}
		if open.Access != ast.VBAFileReadWrite {
			t.Errorf("%q: access = %d, want ReadWrite", source, open.Access)
		}
	}
}


func TestParseLockUnlockFileStatements(t *testing.T) {
	cases := []struct {
		source string
		lock bool
		rangePresent bool
		startPresent bool
		endPresent bool
	}{
		{source: "Lock #1", lock: true},
		{source: "Lock #1, 7", lock: true, rangePresent: true, startPresent: true, endPresent: true},
		{source: "Lock 1, 3 To 9", lock: true, rangePresent: true, startPresent: true, endPresent: true},
		{source: "Lock #1, To 9", lock: true, rangePresent: true, endPresent: true},
		{source: "Unlock #2", lock: false},
		{source: "Unlock #2, 4 To 6", lock: false, rangePresent: true, startPresent: true, endPresent: true},
	}
	for _, tc := range cases {
		statements := parseStatements(t, tc.source)
		if len(statements) != 1 {
			t.Fatalf("%q: got %d statements", tc.source, len(statements))
		}
		var fileNumber ast.Expression
		var recordRange *ast.FileRecordRange
		if tc.lock {
			stmt, ok := statements[0].(*ast.LockFileStatement)
			if !ok { t.Fatalf("%q: got %T, want LockFileStatement", tc.source, statements[0]) }
			fileNumber, recordRange = stmt.FileNumber, stmt.Range
		} else {
			stmt, ok := statements[0].(*ast.UnlockFileStatement)
			if !ok { t.Fatalf("%q: got %T, want UnlockFileStatement", tc.source, statements[0]) }
			fileNumber, recordRange = stmt.FileNumber, stmt.Range
		}
		if fileNumber == nil || (recordRange != nil) != tc.rangePresent {
			t.Fatalf("%q: malformed file number/range: %#v", tc.source, statements[0])
		}
		if recordRange != nil && ((recordRange.Start != nil) != tc.startPresent || (recordRange.End != nil) != tc.endPresent) {
			t.Fatalf("%q: range = %#v", tc.source, recordRange)
		}
	}
}

func TestLockUnlockParserRejectsIncompleteRanges(t *testing.T) {
	for _, source := range []string{"Lock", "Unlock #", "Lock #1,", "Unlock #1, To", "Lock #1, 2 To", } {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("accepted invalid source: statements=%#v diagnostics=%+v", statements, diagnostics)
			}
		})
	}
}


func TestParseNameFileStatement(t *testing.T) {
	statements := parseStatements(t, `Name "old.txt" As "new.txt"`)
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(statements))
	}
	statement, ok := statements[0].(*ast.RenameFileStatement)
	if !ok {
		t.Fatalf("statement = %T, want RenameFileStatement", statements[0])
	}
	if statement.OldPath == nil || statement.NewPath == nil {
		t.Fatalf("Name statement paths missing: %#v", statement)
	}
}

func TestParseNameFileStatementRejectsMissingAsOrDestination(t *testing.T) {
	for _, source := range []string{`Name "old.txt"`, `Name "old.txt" "new.txt"`, `Name As "new.txt"`, `Name "old.txt" As`} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("accepted malformed Name statement: statements=%#v diagnostics=%+v", statements, diagnostics)
			}
		})
	}
}


func TestParseErrorStatement(t *testing.T) {
	statements := parseStatements(t, "Error 91")
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(statements))
	}
	statement, ok := statements[0].(*ast.ErrorStatement)
	if !ok {
		t.Fatalf("statement = %T, want *ast.ErrorStatement", statements[0])
	}
	literal, ok := statement.Number.(*ast.LiteralExpression)
	if !ok || literal.Token.Lexeme != "91" {
		t.Fatalf("Error number = %#v, want literal 91", statement.Number)
	}
	if !statement.GetSpan().IsValid() {
		t.Fatalf("Error statement has invalid source span: %#v", statement)
	}
}

func TestParseErrorStatementRequiresNumber(t *testing.T) {
	tokens, lexDiagnostics := lexer.New("Error").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, diagnostics := New(tokens).ParseStatements()
	if len(statements) != 0 {
		t.Fatalf("got %d statements, want none", len(statements))
	}
	if len(diagnostics) == 0 {
		t.Fatal("expected diagnostic for missing Error number")
	}
}

func TestParseOnErrorGoToMinusOneAsResetMode(t *testing.T) {
	statements := parseStatements(t, "On Error GoTo -1\nOn Error GoTo 0")
	if len(statements) != 2 {
		t.Fatalf("got %d statements, want 2", len(statements))
	}
	reset, ok := statements[0].(*ast.OnErrorStatement)
	if !ok || reset.Mode != ast.OnErrorReset {
		t.Fatalf("first statement = %#v, want OnErrorReset", statements[0])
	}
	disable, ok := statements[1].(*ast.OnErrorStatement)
	if !ok || disable.Mode != ast.OnErrorDisable {
		t.Fatalf("second statement = %#v, want OnErrorDisable", statements[1])
	}
}


func TestParseLSetStatement(t *testing.T) {
	statements := parseStatements(t, "LSet destination = source")
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	stmt, ok := statements[0].(*ast.LSetStatement)
	if !ok { t.Fatalf("statement = %T, want *ast.LSetStatement", statements[0]) }
	target, ok := stmt.Target.(*ast.IdentifierExpression)
	if !ok || target.Name != "destination" { t.Fatalf("LSet target = %#v", stmt.Target) }
	value, ok := stmt.Value.(*ast.IdentifierExpression)
	if !ok || value.Name != "source" { t.Fatalf("LSet value = %#v", stmt.Value) }
	if !stmt.GetSpan().IsValid() { t.Fatalf("invalid span: %#v", stmt.GetSpan()) }
}

func TestParseLSetMemberTarget(t *testing.T) {
	statements := parseStatements(t, "LSet record.Point = source.Point")
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	stmt, ok := statements[0].(*ast.LSetStatement)
	if !ok { t.Fatalf("statement = %T, want *ast.LSetStatement", statements[0]) }
	if _, ok := stmt.Target.(*ast.MemberExpression); !ok { t.Fatalf("target = %T", stmt.Target) }
	if _, ok := stmt.Value.(*ast.MemberExpression); !ok { t.Fatalf("value = %T", stmt.Value) }
}


func TestParseRSetStatement(t *testing.T) {
	statements := parseStatements(t, "RSet destination = source")
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	stmt, ok := statements[0].(*ast.RSetStatement)
	if !ok { t.Fatalf("statement = %T, want *ast.RSetStatement", statements[0]) }
	if _, ok := stmt.Target.(*ast.IdentifierExpression); !ok { t.Fatalf("target = %T", stmt.Target) }
	if _, ok := stmt.Value.(*ast.IdentifierExpression); !ok { t.Fatalf("value = %T", stmt.Value) }
	if !stmt.GetSpan().IsValid() { t.Fatalf("invalid RSet span: %#v", stmt.GetSpan()) }
}

func TestParseRSetMemberTarget(t *testing.T) {
	statements := parseStatements(t, "RSet record.Name = source.Name")
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	stmt, ok := statements[0].(*ast.RSetStatement)
	if !ok { t.Fatalf("statement = %T, want *ast.RSetStatement", statements[0]) }
	if _, ok := stmt.Target.(*ast.MemberExpression); !ok { t.Fatalf("target = %T", stmt.Target) }
	if _, ok := stmt.Value.(*ast.MemberExpression); !ok { t.Fatalf("value = %T", stmt.Value) }
}


func TestParseNumericLineLabels(t *testing.T) {
	for _, tc := range []struct {
		source string
		number string
	}{
		{source: "10 Print \"hello\"", number: "10"},
		{source: "200: x = 1", number: "200"},
		{source: "400\nPrint \"standalone label\"", number: "400"},
	} {
		statements := parseStatements(t, tc.source)
		if len(statements) != 2 {
			t.Fatalf("%q: got %d statements, want numeric label and statement", tc.source, len(statements))
		}
		label, ok := statements[0].(*ast.LabelStatement)
		if !ok || !label.NumericLine || label.Name != tc.number {
			t.Fatalf("%q: first statement = %#v, want numeric line label %s", tc.source, statements[0], tc.number)
		}
		if got := statements[1].(ast.ErlLineNode).GetErlLine(); got == 0 {
			t.Fatalf("%q: following statement ErlLine = 0, want numeric label", tc.source)
		}
	}
}

func TestParseNumericLineLabelRange(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
		want int32
	}{
		{name: "zero", line: "0", want: 0},
		{name: "maximum", line: "2147483647", want: 2147483647},
		{name: "maximum with leading zeroes", line: "0002147483647", want: 2147483647},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tokens, lexDiags := lexer.New(tc.line + ": Print 1").Scan()
			if len(lexDiags) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiags)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(diagnostics) != 0 {
				t.Fatalf("parser diagnostics: %+v", diagnostics)
			}
			if len(statements) != 2 {
				t.Fatalf("got %d statements, want label and statement", len(statements))
			}
			if got := statements[1].(ast.ErlLineNode).GetErlLine(); got != tc.want {
				t.Fatalf("ErlLine = %d, want %d", got, tc.want)
			}
		})
	}
	for _, line := range []string{"2147483648", "4294967296", "999999999999999999999999999999"} {
		t.Run("out of range "+line, func(t *testing.T) {
			tokens, lexDiags := lexer.New(line + ": Print 1").Scan()
			if len(lexDiags) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiags)
			}
			_, diagnostics := New(tokens).ParseStatements()
			found := false
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == diagPAR286 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("parser diagnostics = %+v, want %s", diagnostics, diagPAR286)
			}
		})
	}
}

func TestParseIdentifierLabelIsNotNumericLine(t *testing.T) {
	statements := parseStatements(t, "retry:\nPrint \"again\"")
	if len(statements) != 2 {
		t.Fatalf("got %d statements, want 2", len(statements))
	}
	label, ok := statements[0].(*ast.LabelStatement)
	if !ok || label.NumericLine || label.Name != "retry" {
		t.Fatalf("label = %#v, want non-numeric retry label", statements[0])
	}
}


func TestParseNestedStatementsInheritOuterNumericLine(t *testing.T) {
	statements := parseStatements(t, "100 If True Then\nErr.Raise 5\nEnd If")
	if len(statements) != 2 {
		t.Fatalf("got %d statements, want label and If", len(statements))
	}
	ifStatement, ok := statements[1].(*ast.IfStatement)
	if !ok || len(ifStatement.Branches) != 1 || len(ifStatement.Branches[0].Body) != 1 {
		t.Fatalf("If statement = %#v", statements[1])
	}
	if got := ifStatement.Branches[0].Body[0].(ast.ErlLineNode).GetErlLine(); got != 100 {
		t.Fatalf("nested statement ErlLine = %d, want inherited line 100", got)
	}
}


func TestParseGoToNumericLineLabel(t *testing.T) {
	statements := parseStatements(t, "GoTo 100\n100 Print \"target\"")
	if len(statements) != 3 {
		t.Fatalf("got %d statements, want GoTo, numeric label, and target statement", len(statements))
	}
	jump, ok := statements[0].(*ast.GoToStatement)
	if !ok || jump.Label != "100" {
		t.Fatalf("first statement = %#v, want GoTo 100", statements[0])
	}
	label, ok := statements[1].(*ast.LabelStatement)
	if !ok || !label.NumericLine || label.Name != "100" {
		t.Fatalf("second statement = %#v, want numeric label 100", statements[1])
	}
}


func TestParseGoSubAndReturn(t *testing.T) {
	statements := parseStatements(t, "GoSub 100\nGoTo Done\n100 Print \"subroutine\"\nReturn\nDone:")
	if len(statements) != 6 {
		t.Fatalf("got %d statements, want GoSub, GoTo, label, Print, Return, label", len(statements))
	}
	goSub, ok := statements[0].(*ast.GoSubStatement)
	if !ok || goSub.Label != "100" {
		t.Fatalf("first statement = %#v, want GoSub 100", statements[0])
	}
	if _, ok := statements[4].(*ast.ReturnStatement); !ok {
		t.Fatalf("fifth statement = %#v, want Return", statements[4])
	}
}






func TestParseResumeZeroLineLabelMeansResumeCurrent(t *testing.T) {
	for _, source := range []string{"Resume 0", "Resume 00"} {
		t.Run(source, func(t *testing.T) {
			statements := parseStatements(t, source)
			if len(statements) != 1 {
				t.Fatalf("got %d statements, want 1", len(statements))
			}
			resume, ok := statements[0].(*ast.ResumeStatement)
			if !ok {
				t.Fatalf("statement = %T, want ResumeStatement", statements[0])
			}
			if resume.Mode != ast.ResumeCurrent || resume.Label != "" {
				t.Fatalf("Resume AST = mode %d label %q, want ResumeCurrent without label", resume.Mode, resume.Label)
			}
		})
	}
}

func TestParseOnErrorGoToZeroLineNumberDisablesHandler(t *testing.T) {
	for _, source := range []string{"On Error GoTo 0", "On Error GoTo 00"} {
		t.Run(source, func(t *testing.T) {
			statements := parseStatements(t, source)
			if len(statements) != 1 {
				t.Fatalf("got %d statements, want 1", len(statements))
			}
			onError, ok := statements[0].(*ast.OnErrorStatement)
			if !ok {
				t.Fatalf("statement = %T, want OnErrorStatement", statements[0])
			}
			if onError.Mode != ast.OnErrorDisable {
				t.Fatalf("On Error AST mode = %d, want OnErrorDisable", onError.Mode)
			}
		})
	}
}


func TestParseComputedOnGoToAndOnGoSub(t *testing.T) {
	for _, test := range []struct {
		source string
		goSub  bool
	}{
		{source: "On choice GoTo First, Second"},
		{source: "On choice GoSub First, 010", goSub: true},
	} {
		statements := parseStatements(t, test.source)
		if len(statements) != 1 {
			t.Fatalf("%q: got %d statements, want 1", test.source, len(statements))
		}
		branch, ok := statements[0].(*ast.OnBranchStatement)
		if !ok {
			t.Fatalf("%q: got %T, want OnBranchStatement", test.source, statements[0])
		}
		if branch.GoSub != test.goSub || len(branch.Labels) != 2 {
			t.Fatalf("%q: branch = %#v", test.source, branch)
		}
	}
}


// TestParseOutOfRangeNumericLineLabelRecoversAtNextPhysicalLine verifies
// that rejecting an invalid numeric line label discards only its physical
// statement and does not lose the next valid statement or leak the bad line
// number into subsequent ErlLine metadata.
func TestParseOutOfRangeNumericLineLabelRecoversAtNextPhysicalLine(t *testing.T) {
	source := "2147483648: Print 1\nPrint 2"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}

	statements, diagnostics := New(tokens).ParseStatements()
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want only the valid statement after the rejected label", len(statements))
	}
	foundRangeDiagnostic := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == diagPAR286 {
			foundRangeDiagnostic = true
			break
		}
	}
	if !foundRangeDiagnostic {
		t.Fatalf("parser diagnostics = %+v, want %s", diagnostics, diagPAR286)
	}
	line, ok := statements[0].(ast.ErlLineNode)
	if !ok {
		t.Fatalf("recovered statement %T does not expose ErlLine metadata", statements[0])
	}
	if got := line.GetErlLine(); got != 0 {
		t.Fatalf("recovered statement ErlLine = %d, want 0 after rejected label", got)
	}
}


// On Error GoTo -1 is a numeric reset operand; equivalent decimal spellings
// with leading zeroes must select the same reset mode.
func TestParseOnErrorGoToMinusOneAcceptsZeroPaddedOperand(t *testing.T) {
	for _, source := range []string{"On Error GoTo -1", "On Error GoTo -01", "On Error GoTo -0001"} {
		t.Run(source, func(t *testing.T) {
			statements := parseStatements(t, source)
			if len(statements) != 1 {
				t.Fatalf("got %d statements, want 1", len(statements))
			}
			statement, ok := statements[0].(*ast.OnErrorStatement)
			if !ok {
				t.Fatalf("statement = %T, want *ast.OnErrorStatement", statements[0])
			}
			if statement.Mode != ast.OnErrorReset {
				t.Fatalf("mode = %v, want OnErrorReset", statement.Mode)
			}
		})
	}
}

// Source: internal/parser/while_statements_test.go
func parseWhileSource(t *testing.T, input string) ([]ast.Statement, int) {
	t.Helper()
	tokens, lexDiagnostics := lexer.New(input).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, diagnostics := New(tokens).ParseStatements()
	return statements, len(diagnostics)
}

func TestParseWhileWendBlock(t *testing.T) {
	statements, diagnosticCount := parseWhileSource(t, "While count < 10\n    count = count + 1\nWend")
	if diagnosticCount != 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, diagnosticCount)
	}
	loop, ok := statements[0].(*ast.WhileStatement)
	if !ok || loop.Condition == nil || len(loop.Body) != 1 {
		t.Fatalf("unexpected While AST: %#v", statements[0])
	}
}

func TestParseNestedWhileWendBlocks(t *testing.T) {
	source := "While outerReady\n    While innerReady\n        innerReady = False\n    Wend\n    outerReady = False\nWend"
	statements, diagnosticCount := parseWhileSource(t, source)
	if diagnosticCount != 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, diagnosticCount)
	}
	outer := statements[0].(*ast.WhileStatement)
	if len(outer.Body) != 2 {
		t.Fatalf("outer body has %d statements", len(outer.Body))
	}
	inner, ok := outer.Body[0].(*ast.WhileStatement)
	if !ok || len(inner.Body) != 1 {
		t.Fatalf("unexpected nested While AST: %#v", outer.Body[0])
	}
}

func TestWhileWendMissingTerminatorReportsDiagnostic(t *testing.T) {
	statements, diagnosticCount := parseWhileSource(t, "While ready\n    ready = False")
	if len(statements) != 1 || diagnosticCount == 0 {
		t.Fatalf("statements=%#v diagnostics=%d, want AST and missing Wend diagnostic", statements, diagnosticCount)
	}
}

func TestNestedDoMissingLoopPreservesOuterWend(t *testing.T) {
	source := "While outerReady\n    Do While innerReady\n        innerReady = False\nWend"
	statements, diagnosticCount := parseWhileSource(t, source)
	if diagnosticCount == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d, want outer While and missing Loop diagnostic", statements, diagnosticCount)
	}
	outer, ok := statements[0].(*ast.WhileStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("outer statement = %#v", statements[0])
	}
	if _, ok := outer.Body[0].(*ast.DoStatement); !ok {
		t.Fatalf("nested statement = %#v, want DoStatement", outer.Body[0])
	}
}

func TestNestedForMissingNextPreservesOuterWend(t *testing.T) {
	source := "While outerReady\n    For i = 1 To 3\n        value = i\nWend"
	statements, diagnosticCount := parseWhileSource(t, source)
	if diagnosticCount == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d, want outer While and missing Next diagnostic", statements, diagnosticCount)
	}
	outer, ok := statements[0].(*ast.WhileStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("outer statement = %#v", statements[0])
	}
	if _, ok := outer.Body[0].(*ast.ForStatement); !ok {
		t.Fatalf("nested statement = %#v, want ForStatement", outer.Body[0])
	}
}

func TestMixedNestedLoopKinds(t *testing.T) {
	source := "While outerReady\n    For i = 1 To 2\n        Do Until finished\n            finished = True\n        Loop\n    Next i\nWend"
	statements, diagnosticCount := parseWhileSource(t, source)
	if diagnosticCount != 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d, want valid mixed nested loops", statements, diagnosticCount)
	}
	outer, ok := statements[0].(*ast.WhileStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("outer = %#v", statements[0])
	}
	forLoop, ok := outer.Body[0].(*ast.ForStatement)
	if !ok || len(forLoop.Body) != 1 {
		t.Fatalf("For body = %#v", outer.Body[0])
	}
	if _, ok := forLoop.Body[0].(*ast.DoStatement); !ok {
		t.Fatalf("Do body = %#v", forLoop.Body[0])
	}
}

func TestLoopRecoveryDiagnosticsHaveStableCodesAndSpans(t *testing.T) {
	cases := []struct {
		name   string
		source string
		code   string
	}{
		{name: "missing Loop", source: "Do While ready\n    ready = False\nWend", code: "PAR125"},
		{name: "missing Next", source: "For i = 1 To 2\n    value = i\nWend", code: "PAR122"},
		{name: "missing Wend", source: "While ready\n    ready = False", code: "PAR128"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(tc.source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			_, diagnostics := New(tokens).ParseStatements()
			found := false
			for _, diagnostic := range diagnostics {
				if diagnostic.Code != tc.code {
					continue
				}
				found = true
				if !diagnostic.IsValid() {
					t.Errorf("invalid diagnostic: %+v", diagnostic)
				}
			}
			if !found {
				t.Fatalf("diagnostics=%+v, want code %s", diagnostics, tc.code)
			}
		})
	}
}

func TestMissingInnerTerminatorKeepsASTSpanBeforeOuterTerminator(t *testing.T) {
	source := "While outerReady\n    Do While innerReady\n        innerReady = False\nWend"
	statements, diagnosticCount := parseWhileSource(t, source)
	if diagnosticCount == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, diagnosticCount)
	}
	outer := statements[0].(*ast.WhileStatement)
	inner := outer.Body[0].(*ast.DoStatement)
	if inner.GetSpan().End.Line != 3 {
		t.Errorf("inner Do ends at line %d, want line 3 (last body statement)", inner.GetSpan().End.Line)
	}
	if outer.GetSpan().End.Line != 4 {
		t.Errorf("outer While ends at line %d, want line 4 (Wend)", outer.GetSpan().End.Line)
	}
}

func TestMissingNextPreservesOuterLoop(t *testing.T) {
	source := "Do While ready\n    For i = 1 To 2\n        value = i\nLoop"
	statements, diagnosticCount := parseWhileSource(t, source)
	if diagnosticCount == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, diagnosticCount)
	}
	outer, ok := statements[0].(*ast.DoStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("outer statement = %#v", statements[0])
	}
	inner, ok := outer.Body[0].(*ast.ForStatement)
	if !ok {
		t.Fatalf("nested statement = %#v, want ForStatement", outer.Body[0])
	}
	if inner.GetSpan().End.Line != 3 || outer.GetSpan().End.Line != 4 {
		t.Fatalf("recovered spans: For=%+v Do=%+v", inner.GetSpan(), outer.GetSpan())
	}
}

func TestMissingLoopPreservesOuterNext(t *testing.T) {
	source := "For i = 1 To 2\n    Do While ready\n        value = i\nNext i"
	statements, diagnosticCount := parseWhileSource(t, source)
	if diagnosticCount == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, diagnosticCount)
	}
	outer, ok := statements[0].(*ast.ForStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("outer statement = %#v", statements[0])
	}
	if _, ok := outer.Body[0].(*ast.DoStatement); !ok {
		t.Fatalf("nested statement = %#v, want DoStatement", outer.Body[0])
	}
}

func TestSameKindNestedWhileBindsWendToNearestBlock(t *testing.T) {
	source := "While outerReady\n    While innerReady\n        innerReady = False\nWend"
	statements, diagnosticCount := parseWhileSource(t, source)
	if diagnosticCount == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d, want outer missing Wend diagnostic", statements, diagnosticCount)
	}
	outer, ok := statements[0].(*ast.WhileStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("outer = %#v", statements[0])
	}
	inner, ok := outer.Body[0].(*ast.WhileStatement)
	if !ok || len(inner.Body) != 1 {
		t.Fatalf("inner = %#v, want nearest matching Wend to close inner block", outer.Body[0])
	}
}

func TestNestedForEachMissingNextPreservesOuterWend(t *testing.T) {
	source := "While outerReady\n    For Each item In items\n        value = item\nWend"
	statements, diagnosticCount := parseWhileSource(t, source)
	if diagnosticCount == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d, want outer While and missing Next diagnostic", statements, diagnosticCount)
	}
	outer, ok := statements[0].(*ast.WhileStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("outer statement = %#v", statements[0])
	}
	inner, ok := outer.Body[0].(*ast.ForEachStatement)
	if !ok || inner.Variable != "item" || len(inner.Body) != 1 {
		t.Fatalf("nested statement = %#v, want recovered For Each statement", outer.Body[0])
	}
	if inner.GetSpan().End.Line != 3 || outer.GetSpan().End.Line != 4 {
		t.Fatalf("recovered spans: inner=%+v outer=%+v", inner.GetSpan(), outer.GetSpan())
	}
}

func TestMissingEndIfPreservesEnclosingWend(t *testing.T) {
	source := "While outerReady\n    If innerReady Then\n        value = 1\nWend"
	statements, diagnosticCount := parseWhileSource(t, source)
	if diagnosticCount == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d, want recovered outer While and missing End If diagnostic", statements, diagnosticCount)
	}
	outer, ok := statements[0].(*ast.WhileStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("outer statement = %#v", statements[0])
	}
	inner, ok := outer.Body[0].(*ast.IfStatement)
	if !ok || len(inner.Branches) != 1 || len(inner.Branches[0].Body) != 1 {
		t.Fatalf("nested statement = %#v, want recovered If AST", outer.Body[0])
	}
	if inner.GetSpan().End.Line != 3 || outer.GetSpan().End.Line != 4 {
		t.Fatalf("recovered spans: If=%+v While=%+v", inner.GetSpan(), outer.GetSpan())
	}
}

// Source: internal/parser/with_statements_test.go
func parseWithSource(t *testing.T, input string) ([]ast.Statement, int) {
	t.Helper()
	tokens, lexDiagnostics := lexer.New(input).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, diagnostics := New(tokens).ParseStatements()
	return statements, len(diagnostics)
}

func TestParseWithBlockAndImplicitMembers(t *testing.T) {
	input := "With ws\n    .Name = \"Sheet1\"\n    .Range(\"A1\").Value = 42\nEnd With"
	statements, count := parseWithSource(t, input)
	if count != 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, count)
	}
	withStmt, ok := statements[0].(*ast.WithStatement)
	if !ok || withStmt.Receiver == nil || len(withStmt.Body) != 2 {
		t.Fatalf("unexpected With AST: %#v", statements[0])
	}
	first, ok := withStmt.Body[0].(*ast.AssignmentStatement)
	if !ok {
		t.Fatalf("first body statement = %#v", withStmt.Body[0])
	}
	member, ok := first.Target.(*ast.MemberExpression)
	if !ok || member.Receiver != nil || member.Name != "Name" {
		t.Fatalf("implicit member = %#v", first.Target)
	}
	second := withStmt.Body[1].(*ast.AssignmentStatement)
	valueMember, ok := second.Target.(*ast.MemberExpression)
	if !ok || valueMember.Name != "Value" {
		t.Fatalf("chained member = %#v", second.Target)
	}
}

func TestParseNestedWithBlocks(t *testing.T) {
	input := "With app\n    .Visible = True\n    With .ActiveSheet\n        .Name = \"Data\"\n    End With\nEnd With"
	statements, count := parseWithSource(t, input)
	if count != 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d", statements, count)
	}
	outer := statements[0].(*ast.WithStatement)
	if len(outer.Body) != 2 {
		t.Fatalf("outer body = %#v", outer.Body)
	}
	inner, ok := outer.Body[1].(*ast.WithStatement)
	if !ok || len(inner.Body) != 1 {
		t.Fatalf("nested With = %#v", outer.Body[1])
	}
	receiver, ok := inner.Receiver.(*ast.MemberExpression)
	if !ok || receiver.Receiver != nil || receiver.Name != "ActiveSheet" {
		t.Fatalf("nested receiver = %#v", inner.Receiver)
	}
}

func TestWithMissingEndWithReportsDiagnostic(t *testing.T) {
	statements, count := parseWithSource(t, "With ws\n    .Name = \"Sheet1\"")
	if len(statements) != 1 || count == 0 {
		t.Fatalf("statements=%#v diagnostics=%d, want AST and missing End With diagnostic", statements, count)
	}
}

func TestLeadingDotOutsideWithReportsDiagnostic(t *testing.T) {
	statements, count := parseWithSource(t, ".Name = \"Sheet1\"")
	if len(statements) != 0 || count == 0 {
		t.Fatalf("statements=%#v diagnostics=%d, want leading dot rejected outside With", statements, count)
	}
}

func TestLeadingDotRecoveryPreservesFollowingStatement(t *testing.T) {
	statements, count := parseWithSource(t, ".Name = \"Sheet1\"\nvalue = 42")
	if count == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d, want one valid statement after malformed leading dot", statements, count)
	}
	assignment, ok := statements[0].(*ast.AssignmentStatement)
	if !ok {
		t.Fatalf("following statement = %#v, want assignment", statements[0])
	}
	identifier, ok := assignment.Target.(*ast.IdentifierExpression)
	if !ok || identifier.Name != "value" {
		t.Fatalf("following assignment target = %#v, want value", assignment.Target)
	}
}

func TestMalformedStatementRecoveryPreservesFollowingStatement(t *testing.T) {
	statements, count := parseWithSource(t, "If flag junk = 1\nvalue = 42")
	if count == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d, want one valid statement after malformed If", statements, count)
	}
	assignment, ok := statements[0].(*ast.AssignmentStatement)
	if !ok {
		t.Fatalf("following statement = %#v, want assignment", statements[0])
	}
	identifier, ok := assignment.Target.(*ast.IdentifierExpression)
	if !ok || identifier.Name != "value" {
		t.Fatalf("following assignment target = %#v, want value", assignment.Target)
	}
}

func TestMissingEndIfPreservesOuterEndWith(t *testing.T) {
	input := "With target\n    If ready Then\n        .Value = 1\nEnd With"
	statements, count := parseWithSource(t, input)
	if count == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d, want outer With and missing End If diagnostic", statements, count)
	}
	outer, ok := statements[0].(*ast.WithStatement)
	if !ok || len(outer.Body) != 1 {
		t.Fatalf("outer statement = %#v", statements[0])
	}
	if _, ok := outer.Body[0].(*ast.IfStatement); !ok {
		t.Fatalf("nested statement = %#v, want IfStatement", outer.Body[0])
	}
}

func TestLeadingDotRecoveryPreservesColonSeparatedStatement(t *testing.T) {
	statements, count := parseWithSource(t, ".Name = 1: value = 42")
	if count == 0 || len(statements) != 1 {
		t.Fatalf("statements=%#v diagnostics=%d, want one statement after malformed colon segment", statements, count)
	}
	assignment, ok := statements[0].(*ast.AssignmentStatement)
	if !ok {
		t.Fatalf("statement = %#v, want assignment", statements[0])
	}
	identifier, ok := assignment.Target.(*ast.IdentifierExpression)
	if !ok || identifier.Name != "value" {
		t.Fatalf("assignment target = %#v, want value", assignment.Target)
	}
}
