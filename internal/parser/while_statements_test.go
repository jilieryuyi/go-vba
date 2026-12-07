package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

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
