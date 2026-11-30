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

func TestParseUnparenthesizedProcedureCalls(t *testing.T) {
	for _, source := range []string{
		"Foo value",
		"Foo first, second",
		"Call Foo(value)",
		"Call Foo first, second",
		"Call Foo",
		"object.Run value",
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

func TestParseUnparenthesizedCallRejectsTrailingComma(t *testing.T) {
	tokens, _ := lexer.New("Foo first,").Scan()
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
