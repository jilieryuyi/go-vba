package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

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
