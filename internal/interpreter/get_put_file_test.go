package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func executeFileSource(t *testing.T, ctx *EvaluationContext, source string) {
	t.Helper()
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("execute source: %v", err)
	}
}

func TestBinaryGetPutScalarRoundTripFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["scalar.bin"] = &memoryVBAStream{}
	if err := ctx.Variables.Declare("value", runtime.Long(1234567), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"scalar.bin\" For Binary Access Read Write As #1\nPut #1,, value\nSeek #1, 1\nvalue = 0\nGet #1,, value\nClose #1")
	got, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	number, err := got.Int64()
	if err != nil || number != 1234567 {
		t.Fatalf("value = %d, %v; want 1234567", number, err)
	}
	if len(fs.files["scalar.bin"].data) != 4 {
		t.Fatalf("binary file size = %d, want 4", len(fs.files["scalar.bin"].data))
	}
}

func TestRandomGetPutScalarRoundTripFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["scalar.dat"] = &memoryVBAStream{}
	if err := ctx.Variables.Declare("value", runtime.Long(-7654321), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"scalar.dat\" For Random As #2 Len = 4\nPut #2, 2, value\nvalue = 0\nGet #2, 2, value\nClose #2")
	got, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	number, err := got.Int64()
	if err != nil || number != -7654321 {
		t.Fatalf("value = %d, %v; want -7654321", number, err)
	}
	if len(fs.files["scalar.dat"].data) != 8 {
		t.Fatalf("Random file size = %d, want 8", len(fs.files["scalar.dat"].data))
	}
}
