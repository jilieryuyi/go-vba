package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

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
