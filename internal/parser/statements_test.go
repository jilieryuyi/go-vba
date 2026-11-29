package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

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
