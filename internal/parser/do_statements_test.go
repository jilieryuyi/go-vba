package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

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
