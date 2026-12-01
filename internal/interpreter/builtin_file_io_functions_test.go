package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func parseFileIOBuiltinExpr(t *testing.T, source string) ast.Expression {
	t.Helper()
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lex %q: %v", source, lexDiagnostics)
	}
	expression, parseDiagnostics := parser.New(tokens).ParseExpression()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parse %q: %v", source, parseDiagnostics)
	}
	return expression
}

func evalFileIOBuiltin(t *testing.T, ctx *EvaluationContext, source string) runtime.Variant {
	t.Helper()
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source))
	if err != nil {
		t.Fatalf("evaluate %q: %v", source, err)
	}
	return value
}

func TestFileIOBuiltins(t *testing.T) {
	ctx, _ := newFileIOContext()
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile()").Int64(); err != nil || got != 1 {
		t.Fatalf("FreeFile() = %d, %v", got, err)
	}
	if err := ctx.OpenFileNumber(1, "input.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(1)").Int64(); err != nil || got != 256 {
		t.Fatalf("FreeFile(1) = %d, %v", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "EOF(1)").Bool(); err != nil || got {
		t.Fatalf("EOF initial = %v, %v", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "LOF(1)").Int64(); err != nil || got != 18 {
		t.Fatalf("LOF = %d, %v", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "Loc(1)").Int64(); err != nil || got != 0 {
		t.Fatalf("Loc = %d, %v", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "Seek(1)").Int64(); err != nil || got != 1 {
		t.Fatalf("Seek = %d, %v", got, err)
	}
	if _, err := ctx.ReadLineFileNumber(1); err != nil {
		t.Fatal(err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "Loc(1)").Int64(); err != nil || got != 7 {
		t.Fatalf("Loc after line = %d, %v", got, err)
	}
	if err := ctx.CloseFileNumber(1); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"EOF(0)", "LOF(1, 2)", "FreeFile(2)"} {
		if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source)); err == nil {
			t.Fatalf("%s should fail", source)
		}
	}
}

func TestFileIOBuiltinsRequireOpenHandle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	for _, source := range []string{"EOF(1)", "LOF(1)", "Loc(1)", "Seek(1)"} {
		if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source)); err == nil {
			t.Fatalf("%s should fail without an open file", source)
		}
	}
}
