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
	if got, err := evalFileIOBuiltin(t, ctx, "Loc(1)").Int64(); err != nil || got != 0 {
		t.Fatalf("Loc after line = %d, %v; want sequential byte position / 128", got, err)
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


// TestFreeFileSearchesEachProtocolRangeIndependently verifies that FreeFile
// returns the lowest free number in the selected range and reports exhaustion
// without crossing into the other range.
func TestFreeFileSearchesEachProtocolRangeIndependently(t *testing.T) {
	ctx, _ := newFileIOContext()

	for number := 1; number <= 255; number++ {
		if err := ctx.OpenFileNumber(number, "input.txt", VBAFileInput, VBAFileRead); err != nil {
			t.Fatalf("open low-range file %d: %v", number, err)
		}
	}
	for number := 256; number <= 511; number++ {
		if err := ctx.OpenFileNumber(number, "input.txt", VBAFileInput, VBAFileRead); err != nil {
			t.Fatalf("open high-range file %d: %v", number, err)
		}
	}

	for _, source := range []string{"FreeFile()", "FreeFile(0)", "FreeFile(1)"} {
		if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source)); err == nil {
			t.Errorf("%s with its range exhausted: expected an error", source)
		}
	}

	if err := ctx.CloseFileNumber(17); err != nil {
		t.Fatal(err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile()").Int64(); err != nil || got != 17 {
		t.Errorf("FreeFile() after freeing 17 = %d, %v; want 17", got, err)
	}
	if err := ctx.CloseFileNumber(300); err != nil {
		t.Fatal(err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(1)").Int64(); err != nil || got != 300 {
		t.Errorf("FreeFile(1) after freeing 300 = %d, %v; want 300", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(0)").Int64(); err != nil || got != 17 {
		t.Errorf("FreeFile(0) = %d, %v; want 17", got, err)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatalf("close remaining files: %v", err)
	}
}

// TestFreeFileArgumentCoercionAndValidation covers omitted, valid, and
// out-of-domain range arguments through the public built-in expression path.
func TestFreeFileArgumentCoercionAndValidation(t *testing.T) {
	ctx, _ := newFileIOContext()
	for _, source := range []string{"FreeFile(2)", "FreeFile(-1)", "FreeFile(Null)", "FreeFile(0, 1)"} {
		if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source)); err == nil {
			t.Errorf("%s: expected an error", source)
		}
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(0.4)").Int64(); err != nil || got != 1 {
		t.Errorf("FreeFile(0.4) = %d, %v; want VBA Integer coercion to range 0", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(0.6)").Int64(); err != nil || got != 256 {
		t.Errorf("FreeFile(0.6) = %d, %v; want VBA Integer coercion to range 1", got, err)
	}
}
