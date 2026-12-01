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

func TestBinaryGetPutHomogeneousArrayFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["array.bin"] = &memoryVBAStream{}
	values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, runtime.Integer(0))
	if err != nil {
		t.Fatal(err)
	}
	_ = values.SetArrayAt([]int64{0}, runtime.Integer(10))
	_ = values.SetArrayAt([]int64{1}, runtime.Integer(-20))
	_ = values.SetArrayAt([]int64{2}, runtime.Integer(300))
	if err := ctx.Variables.Declare("values", values, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"array.bin\" For Binary Access Read Write As #3\nPut #3,, values\nvalues(0) = 0\nvalues(1) = 0\nvalues(2) = 0\nSeek #3, 1\nGet #3,, values\nClose #3")
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	elements, err := got.Elements()
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{10, -20, 300}
	if len(elements) != len(want) {
		t.Fatalf("array length = %d, want %d", len(elements), len(want))
	}
	for i, element := range elements {
		n, _ := element.Int64()
		if n != want[i] {
			t.Fatalf("element %d = %d, want %d", i, n, want[i])
		}
	}
	if len(fs.files["array.bin"].data) != 6 {
		t.Fatalf("file size = %d, want 6", len(fs.files["array.bin"].data))
	}
}

func TestRandomGetPutHomogeneousArrayAndRejectOversizedRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["array.dat"] = &memoryVBAStream{}
	values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	_ = values.SetArrayAt([]int64{0}, runtime.Long(11))
	_ = values.SetArrayAt([]int64{1}, runtime.Long(22))
	if err := ctx.Variables.Declare("values", values, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"array.dat\" For Random As #4 Len = 8\nPut #4, 1, values\nvalues(0) = 0\nvalues(1) = 0\nGet #4, 1, values\nClose #4")
	if len(fs.files["array.dat"].data) != 8 {
		t.Fatalf("file size = %d, want 8", len(fs.files["array.dat"].data))
	}
	tooLarge, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	_ = tooLarge.SetArrayAt([]int64{0}, runtime.Long(1))
	_ = tooLarge.SetArrayAt([]int64{1}, runtime.Long(2))
	_ = tooLarge.SetArrayAt([]int64{2}, runtime.Long(3))
	if err := ctx.Variables.Declare("tooLarge", tooLarge, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"array.dat\" For Random As #5 Len = 4")
	tokens, lexDiagnostics := lexer.New("Put #5, 1, tooLarge").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("expected oversized Random record to fail")
	}
	_ = ctx.CloseFileNumber(5)
}
