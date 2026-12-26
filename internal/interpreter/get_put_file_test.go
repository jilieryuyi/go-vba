package interpreter

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"testing"
	"time"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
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

func executeFileSourceResult(t *testing.T, ctx *EvaluationContext, source string) error {
	t.Helper()
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	return ctx.Execute(statements)
}

func TestResetClosesAllOpenFilesFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["first.bin"] = &memoryVBAStream{}
	fs.files["second.bin"] = &memoryVBAStream{}

	executeFileSource(t, ctx, "Open \"first.bin\" For Binary As #1\nOpen \"second.bin\" For Binary As #2\nReset")
	if len(ctx.openFiles) != 0 {
		t.Fatalf("Reset left %d open file associations, want none", len(ctx.openFiles))
	}
}

func TestWidthStatementWrapsSequentialPrintOutput(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["width.txt"] = &memoryVBAStream{}

	executeFileSource(t, ctx, "Open \"width.txt\" For Output As #1\nWidth #1, 4\nPrint #1, \"abcdef\"\nClose #1")
	got := string(fs.files["width.txt"].data)
	if got != "abcd\r\nef\r\n" {
		t.Fatalf("Width # output = %q, want %q", got, "abcd\r\nef\r\n")
	}
}

func TestSetFileWidthNumberRejectsOutOfRangeWidth(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["width-range.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"width-range.txt\" For Output As #1")
	for _, width := range []int{-1, 256} {
		if err := ctx.SetFileWidthNumber(1, width); !errors.Is(err, runtime.ErrInvalidProcedureCall) {
			t.Errorf("Width %d error = %v, want Invalid procedure call", width, err)
		}
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}

func TestPrintFileCommaAdvancesFourteenCharacterZone(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["zones.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"zones.txt\" For Output As #1\nPrint #1, \"A\", \"B\"\nClose #1")
	got := string(fs.files["zones.txt"].data)
	want := "A" + strings.Repeat(" ", 13) + "B\r\n"
	if got != want {
		t.Fatalf("Print # comma output = %q, want %q", got, want)
	}
}

func TestPrintFileCommaAdvancesEvenAtZoneBoundary(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["zone-boundary.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"zone-boundary.txt\" For Output As #1\nPrint #1, \"12345678901234\", \"X\"\nClose #1")
	got := string(fs.files["zone-boundary.txt"].data)
	want := "12345678901234" + strings.Repeat(" ", 14) + "X\r\n"
	if got != want {
		t.Fatalf("Print # at zone boundary = %q, want %q", got, want)
	}
}

func TestWidthPrintSemicolonStillWrapsAtExactWidth(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["width-semicolon.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"width-semicolon.txt\" For Output As #1\nWidth #1, 4\nPrint #1, \"abcd\"; \"e\"\nClose #1")
	got := string(fs.files["width-semicolon.txt"].data)
	want := "abcd\r\ne\r\n"
	if got != want {
		t.Fatalf("Width # exact-boundary output = %q, want %q", got, want)
	}
}

func TestPrintTabPositionsAtAbsoluteColumn(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["tab-column.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"tab-column.txt\" For Output As #1\nPrint #1, \"Hello\"; Tab(10); \"World\"\nClose #1")
	want := "Hello" + strings.Repeat(" ", 4) + "World\r\n"
	if got := string(fs.files["tab-column.txt"].data); got != want {
		t.Fatalf("Tab(10) output = %q, want %q", got, want)
	}
}

func TestPrintTabWithoutArgumentAdvancesPrintZone(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["tab-zone.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"tab-zone.txt\" For Output As #1\nPrint #1, \"Zone 1\"; Tab; \"Zone 2\"\nClose #1")
	want := "Zone 1" + strings.Repeat(" ", 8) + "Zone 2\r\n"
	if got := string(fs.files["tab-zone.txt"].data); got != want {
		t.Fatalf("Tab without argument output = %q, want %q", got, want)
	}
}

func TestPrintTabBehindCurrentPositionStartsNewLine(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["tab-backward.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"tab-backward.txt\" For Output As #1\nPrint #1, \"Hello\"; Tab(3); \"World\"\nClose #1")
	want := "Hello\r\n  World\r\n"
	if got := string(fs.files["tab-backward.txt"].data); got != want {
		t.Fatalf("backward Tab output = %q, want %q", got, want)
	}
}

func TestPrintTabColumnUsesWidthModulo(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["tab-width.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"tab-width.txt\" For Output As #1\nWidth #1, 80\nPrint #1, Tab(90); \"X\"\nClose #1")
	want := strings.Repeat(" ", 9) + "X\r\n"
	if got := string(fs.files["tab-width.txt"].data); got != want {
		t.Fatalf("Tab(90) with Width 80 output = %q, want %q", got, want)
	}
}

func TestPrintSpcInsertsRequestedSpaces(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["spc.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"spc.txt\" For Output As #1\nPrint #1, Spc(5); \"X\"\nClose #1")
	want := strings.Repeat(" ", 5) + "X\r\n"
	if got := string(fs.files["spc.txt"].data); got != want {
		t.Fatalf("Spc(5) output = %q, want %q", got, want)
	}
}

func TestPrintTabAndSpcStillApplyFollowingCommaSeparator(t *testing.T) {
	for _, item := range []struct {
		name string
		clause string
	}{
		{name: "Tab", clause: "Tab(2)"},
		{name: "Spc", clause: "Spc(1)"},
	} {
		t.Run(item.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "print-control-comma-" + strings.ToLower(item.name) + ".txt"
			fs.files[path] = &memoryVBAStream{}
			source := fmt.Sprintf("Open %q For Output As #1\nPrint #1, %s, \"X\"\nClose #1", path, item.clause)
			executeFileSource(t, ctx, source)
			want := strings.Repeat(" ", 14) + "X\r\n"
			if got := string(fs.files[path].data); got != want {
				t.Fatalf("%s followed by comma = %q, want %q", item.name, got, want)
			}
		})
	}
}

func TestPrintSpcSpacesWrapAtWidthBoundary(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["spc-width.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"spc-width.txt\" For Output As #1\nWidth #1, 5\nPrint #1, Spc(7); \"X\"\nClose #1")
	want := strings.Repeat(" ", 5) + "\r\n" + strings.Repeat(" ", 2) + "X\r\n"
	if got := string(fs.files["spc-width.txt"].data); got != want {
		t.Fatalf("Spc with Width output = %q, want %q", got, want)
	}
}

func TestWriteFileFieldFormatting(t *testing.T) {
	dateOnly := runtime.Date(time.Date(2024, 3, 5, 0, 0, 0, 0, time.UTC))
	timeOnly := runtime.Date(time.Date(1899, 12, 30, 9, 8, 7, 0, time.UTC))
	dateTime := runtime.Date(time.Date(2024, 3, 5, 9, 8, 7, 0, time.UTC))
	tests := []struct {
		name string
		value runtime.Variant
		want string
	}{
		{name: "Error marker", value: runtime.ErrorValue(13), want: "#ERROR 13#"},
		{name: "date only", value: dateOnly, want: "#2024-03-05#"},
		{name: "time only", value: timeOnly, want: "#09:08:07#"},
		{name: "date and time", value: dateTime, want: "#2024-03-05 09:08:07#"},
		{name: "zero date and time", value: runtime.Date(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)), want: "#1899-12-30#"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := encodeWriteField(tt.value)
			if err != nil {
				t.Fatalf("encodeWriteField() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("encodeWriteField() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInputFileCoercesFieldsToDeclaredVariableTypes(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["input-typed.txt"] = &memoryVBAStream{data: []byte("42,#2024-03-05#,#TRUE#,3.5,#TRUE#\r\n")}
	executeFileSource(t, ctx, "Dim count As Integer\nDim day As Date\nDim enabled As Boolean\nDim label As String\nDim marker As String\nOpen \"input-typed.txt\" For Input As #1\nInput #1, count, day, enabled, label, marker\nClose #1")

	count, err := ctx.Variables.Get("count")
	if err != nil || count.Kind() != runtime.IntegerKind {
		t.Fatalf("count = %v (%v), want Integer", count, err)
	}
	if got, _ := count.Int64(); got != 42 {
		t.Fatalf("count = %d, want 42", got)
	}
	day, err := ctx.Variables.Get("day")
	if err != nil || day.Kind() != runtime.DateKind {
		t.Fatalf("day = %v (%v), want Date", day, err)
	}
	if got, _ := day.Time(); got.Format("2006-01-02") != "2024-03-05" {
		t.Fatalf("day = %v, want 2024-03-05", got)
	}
	enabled, err := ctx.Variables.Get("enabled")
	if err != nil || enabled.Kind() != runtime.BooleanKind {
		t.Fatalf("enabled = %v (%v), want Boolean", enabled, err)
	}
	if got, _ := enabled.Bool(); !got {
		t.Fatal("enabled = False, want True")
	}
	label, err := ctx.Variables.Get("label")
	if err != nil || label.Kind() != runtime.StringKind {
		t.Fatalf("label = %v (%v), want String", label, err)
	}
	if got, _ := label.Text(); got != "3.5" {
		t.Fatalf("label = %q, want %q", got, "3.5")
	}
	marker, err := ctx.Variables.Get("marker")
	if err != nil || marker.Kind() != runtime.StringKind {
		t.Fatalf("marker = %v (%v), want String", marker, err)
	}
	if got, _ := marker.Text(); got != "#TRUE#" {
		t.Fatalf("String target marker = %q, want %q", got, "#TRUE#")
	}
}

func TestInputFileBooleanAndDateDeclaredTypeRules(t *testing.T) {
	t.Run("non-true text assigns false", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["input-bool-text.txt"] = &memoryVBAStream{data: []byte("not-true\r\n")}
		executeFileSource(t, ctx, "Dim flag As Boolean\nOpen \"input-bool-text.txt\" For Input As #1\nInput #1, flag\nClose #1")
		value, err := ctx.Variables.Get("flag")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Bool(); got {
			t.Fatal("Boolean input = True, want False")
		}
	})
	t.Run("numeric prefix in Boolean field overflows", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["input-bool-prefix.txt"] = &memoryVBAStream{data: []byte("1suffix,7\r\n")}
		source := "Dim flag As Boolean\nOpen \"input-bool-prefix.txt\" For Input As #1\nInput #1, flag"
		tokens, diagnostics := lexer.New(source).Scan()
		if len(diagnostics) != 0 {
			t.Fatalf("lexer diagnostics: %+v", diagnostics)
		}
		statements, diagnostics := parser.New(tokens).ParseStatements()
		if len(diagnostics) != 0 {
			t.Fatalf("parser diagnostics: %+v", diagnostics)
		}
		if err := ctx.Execute(statements); !errors.Is(err, runtime.ErrOverflow) {
			t.Fatalf("numeric-prefix Boolean Input # error = %v, want Overflow", err)
		}
	})
	t.Run("numeric Boolean input overflows", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["input-bool-number.txt"] = &memoryVBAStream{data: []byte("1\r\n")}
		source := "Dim flag As Boolean\nOpen \"input-bool-number.txt\" For Input As #1\nInput #1, flag"
		tokens, diagnostics := lexer.New(source).Scan()
		if len(diagnostics) != 0 {
			t.Fatalf("lexer diagnostics: %+v", diagnostics)
		}
		statements, diagnostics := parser.New(tokens).ParseStatements()
		if len(diagnostics) != 0 {
			t.Fatalf("parser diagnostics: %+v", diagnostics)
		}
		if err := ctx.Execute(statements); !errors.Is(err, runtime.ErrOverflow) {
			t.Fatalf("numeric Boolean Input # error = %v, want Overflow", err)
		}
	})
	t.Run("Date input requires delimiters", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["input-date-plain.txt"] = &memoryVBAStream{data: []byte("20240305\r\n")}
		source := "Dim day As Date\nOpen \"input-date-plain.txt\" For Input As #1\nInput #1, day"
		tokens, diagnostics := lexer.New(source).Scan()
		if len(diagnostics) != 0 {
			t.Fatalf("lexer diagnostics: %+v", diagnostics)
		}
		statements, diagnostics := parser.New(tokens).ParseStatements()
		if len(diagnostics) != 0 {
			t.Fatalf("parser diagnostics: %+v", diagnostics)
		}
		if err := ctx.Execute(statements); !errors.Is(err, runtime.ErrOverflow) {
			t.Fatalf("undelimited Date Input # error = %v, want Overflow", err)
		}
	})
}


func TestInputFileDateFieldBoundaries(t *testing.T) {
	t.Run("Date field preserves following field", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["input-date-following.txt"] = &memoryVBAStream{data: []byte("#2024-03-05#,17\r\n")}
		executeFileSource(t, ctx, "Open \"input-date-following.txt\" For Input As #1")

		day, err := ctx.readInputFieldFileNumber(1, runtime.DateKind)
		if err != nil {
			t.Fatalf("read Date field: %v", err)
		}
		if day.Kind() != runtime.DateKind {
			t.Fatalf("Date field kind = %s, want Date", day.Kind())
		}
		if got, _ := day.Time(); got.Format("2006-01-02") != "2024-03-05" {
			t.Fatalf("Date field = %v, want 2024-03-05", got)
		}

		next, err := ctx.readInputFieldFileNumber(1, runtime.LongKind)
		if err != nil {
			t.Fatalf("read following numeric field: %v", err)
		}
		if got, _ := next.Int64(); got != 17 {
			t.Fatalf("following field = %d, want 17", got)
		}
	})

	t.Run("unterminated Date field reports past end", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["input-date-eof.txt"] = &memoryVBAStream{data: []byte("#2024-03-05")}
		executeFileSource(t, ctx, "Open \"input-date-eof.txt\" For Input As #1")

		_, err := ctx.readInputFieldFileNumber(1, runtime.DateKind)
		if !errors.Is(err, ErrInputPastEnd) {
			t.Fatalf("unterminated Date field error = %v, want ErrInputPastEnd", err)
		}
	})
}

func TestInputFileUsesDeclaredTypeFieldBoundaries(t *testing.T) {
	t.Run("numeric scanner stops before nonnumeric character", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["input-number-boundary.txt"] = &memoryVBAStream{data: []byte("123tail,456\r\n")}
		executeFileSource(t, ctx, "Dim amount As Long\nDim suffix As String\nOpen \"input-number-boundary.txt\" For Input As #1\nInput #1, amount, suffix\nClose #1")
		amount, err := ctx.Variables.Get("amount")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := amount.Int64(); got != 123 {
			t.Fatalf("amount = %d, want 123", got)
		}
		suffix, err := ctx.Variables.Get("suffix")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := suffix.Text(); got != "tail" {
			t.Fatalf("suffix = %q, want tail", got)
		}
	})
	t.Run("quoted field with doubled quotes is fully consumed", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["input-quoted-escaped.txt"] = &memoryVBAStream{data: []byte("\"ignore \"\"quoted\"\" text\",7\r\n")}
		executeFileSource(t, ctx, "Dim first As Integer\nDim second As Integer\nOpen \"input-quoted-escaped.txt\" For Input As #1\nInput #1, first, second\nClose #1")
		first, err := ctx.Variables.Get("first")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := first.Int64(); got != 0 {
			t.Fatalf("quoted field default = %d, want 0", got)
		}
		second, err := ctx.Variables.Get("second")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := second.Int64(); got != 7 {
			t.Fatalf("second field after escaped quote = %d, want 7", got)
		}
	})
	t.Run("quoted field assigns declared default", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["input-quoted-default.txt"] = &memoryVBAStream{data: []byte("\"ignored\",7\r\n")}
		executeFileSource(t, ctx, "Dim first As Integer\nDim second As Integer\nOpen \"input-quoted-default.txt\" For Input As #1\nInput #1, first, second\nClose #1")
		first, err := ctx.Variables.Get("first")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := first.Int64(); got != 0 {
			t.Fatalf("quoted field default = %d, want 0", got)
		}
		second, err := ctx.Variables.Get("second")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := second.Int64(); got != 7 {
			t.Fatalf("second field = %d, want 7", got)
		}
	})
}

func TestInputFileReadsFieldsAcrossPhysicalRecords(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["input-fields.txt"] = &memoryVBAStream{data: []byte("\"alpha,beta\", 42,\r\n#TRUE#,,\"tail\"\r\n")}
	executeFileSource(t, ctx, "Open \"input-fields.txt\" For Input As #1")
	want := []struct {
		kind runtime.Kind
		text string
	}{
		{kind: runtime.StringKind, text: "alpha,beta"},
		{kind: runtime.LongKind, text: "42"},
		{kind: runtime.BooleanKind, text: "True"},
		{kind: runtime.EmptyKind, text: ""},
		{kind: runtime.StringKind, text: "tail"},
	}
	for i, expected := range want {
		value, err := ctx.readInputFieldFileNumber(1)
		if err != nil {
			t.Fatalf("read field %d: %v", i+1, err)
		}
		if value.Kind() != expected.kind {
			t.Fatalf("field %d kind = %s, want %s", i+1, value.Kind(), expected.kind)
		}
		if expected.kind == runtime.StringKind {
			got, _ := value.Text()
			if got != expected.text {
				t.Fatalf("field %d = %q, want %q", i+1, got, expected.text)
			}
		}
	}
}

func TestInputFileReadsUnquotedStringField(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["input-unquoted.txt"] = &memoryVBAStream{data: []byte("plain text,17\r\n")}
	executeFileSource(t, ctx, "Open \"input-unquoted.txt\" For Input As #1")
	value, err := ctx.readInputFieldFileNumber(1)
	if err != nil {
		t.Fatalf("read unquoted field: %v", err)
	}
	if value.Kind() != runtime.StringKind {
		t.Fatalf("unquoted field kind = %s, want String", value.Kind())
	}
	if got, _ := value.Text(); got != "plain text" {
		t.Fatalf("unquoted field = %q, want %q", got, "plain text")
	}
	numeric, err := ctx.readInputFieldFileNumber(1)
	if err != nil {
		t.Fatalf("read numeric field: %v", err)
	}
	if got, _ := numeric.Int64(); got != 17 {
		t.Fatalf("numeric field = %d, want 17", got)
	}
}

func TestInputFilePreservesTrailingEmptyField(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["input-trailing-empty.txt"] = &memoryVBAStream{data: []byte("\"value\",\r\n")}
	executeFileSource(t, ctx, "Open \"input-trailing-empty.txt\" For Input As #1")
	first, err := ctx.readInputFieldFileNumber(1)
	if err != nil {
		t.Fatalf("read first field: %v", err)
	}
	if got, _ := first.Text(); got != "value" {
		t.Fatalf("first field = %q, want value", got)
	}
	second, err := ctx.readInputFieldFileNumber(1)
	if err != nil {
		t.Fatalf("read trailing empty field: %v", err)
	}
	if second.Kind() != runtime.EmptyKind {
		t.Fatalf("trailing field kind = %s, want Empty", second.Kind())
	}
}

func TestInputFileDecodesErrorMarkerAndCVErrExpression(t *testing.T) {
	fields, err := decodeWriteRecord("#ERROR 13#")
	if err != nil {
		t.Fatalf("decodeWriteRecord() error = %v", err)
	}
	if len(fields) != 1 || fields[0].Kind() != runtime.ErrorKind {
		t.Fatalf("decoded Error field = %#v, want one Variant/Error", fields)
	}
	if code, err := fields[0].ErrorCode(); err != nil || code != 13 {
		t.Fatalf("decoded Error code = %d, %v; want 13", code, err)
	}

	ctx, _ := newFileIOContext()
	tokens, diagnostics := lexer.New("CVErr(13)").Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", diagnostics)
	}
	expression, err := variantLiteralExpression(fields[0], tokens[0].Span)
	if err != nil {
		t.Fatalf("variantLiteralExpression() error = %v", err)
	}
	value, err := ctx.Evaluate(expression)
	if err != nil {
		t.Fatalf("Evaluate(CVErr(...)) error = %v", err)
	}
	if value.Kind() != runtime.ErrorKind {
		t.Fatalf("Evaluate(CVErr(...)) kind = %s, want Error", value.Kind())
	}
	if code, err := value.ErrorCode(); err != nil || code != 13 {
		t.Fatalf("Evaluate(CVErr(...)) code = %d, %v; want 13", code, err)
	}
}

func TestWriteFileWithoutOutputListWritesEmptyRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["write-empty.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"write-empty.txt\" For Output As #1\nWrite #1,\nClose #1")
	if got, want := string(fs.files["write-empty.txt"].data), "\r\n"; got != want {
		t.Fatalf("Write # with no output list = %q, want %q", got, want)
	}
}

func TestPrintFileValueFormattingByVariantKind(t *testing.T) {
	tests := []struct {
		name string
		value runtime.Variant
		want string
		emit bool
	}{
		{name: "empty is omitted", value: runtime.Empty(), want: "", emit: false},
		{name: "null is literal", value: runtime.Null(), want: "Null", emit: true},
		{name: "boolean uses VBA spelling", value: runtime.Boolean(true), want: "True", emit: true},
		{name: "integer has surrounding spaces", value: runtime.Long(42), want: " 42 ", emit: true},
		{name: "error includes its code", value: runtime.ErrorValue(5), want: "Error 5", emit: true},
		{name: "date uses runtime string coercion", value: runtime.Date(time.Date(2024, 3, 5, 0, 0, 0, 0, time.UTC)), want: "2024-03-05 00:00:00", emit: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, emit, err := formatPrintFileValue(tt.value)
			if err != nil {
				t.Fatalf("formatPrintFileValue() error = %v", err)
			}
			if got != tt.want || emit != tt.emit {
				t.Fatalf("formatPrintFileValue() = (%q, %t), want (%q, %t)", got, emit, tt.want, tt.emit)
			}
		})
	}
}

func TestPrintFileSourceFormatsNumericBooleanNullAndEmpty(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["print-values.txt"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"print-values.txt\" For Output As #1\nPrint #1, 42; True; Null; Empty\nClose #1")
	want := " 42 TrueNull\r\n"
	if got := string(fs.files["print-values.txt"].data); got != want {
		t.Fatalf("Print # value formatting = %q, want %q", got, want)
	}
}

func TestWidthStatementBinaryModeIsNoOp(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["width.bin"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Open \"width.bin\" For Binary As #1\nWidth #1, 80\nClose #1")
	if len(ctx.openFiles) != 0 {
		t.Fatalf("Close left %d open file associations", len(ctx.openFiles))
	}
}

func TestSetFileWidthNumberValidatesOpenFileAndRange(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.SetFileWidthNumber(1, 80); !errors.Is(err, ErrBadFileNumber) {
		t.Fatalf("Width on unopened file error = %v, want ErrBadFileNumber", err)
	}
	if err := ctx.SetFileWidthNumber(0, 80); !errors.Is(err, ErrBadFileNumber) {
		t.Fatalf("Width on invalid file number error = %v, want ErrBadFileNumber", err)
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
	if err := ctx.Variables.Declare("value", runtime.Long(int32(-7654321)), false); err != nil {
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
	executeFileSource(t, ctx, "Dim values(0 To 2) As Integer\nvalues(0) = 10\nvalues(1) = -20\nvalues(2) = 300\nOpen \"array.bin\" For Binary Access Read Write As #3\nPut #3,, values\nvalues(0) = 0\nvalues(1) = 0\nvalues(2) = 0\nSeek #3, 1\nGet #3,, values\nClose #3")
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

func TestBinaryGetPutVariableLengthStringArrayFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["strings.bin"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Dim values(-1 To 0) As String\nDim tail As Long\nvalues(-1) = \"abc\"\nvalues(0) = \"xy\"\ntail = 123456\nOpen \"strings.bin\" For Binary Access Read Write As #3\nPut #3,, values\nPut #3,, tail\nvalues(-1) = \"   \"\nvalues(0) = \"  \"\ntail = 0\nSeek #3, 1\nGet #3,, values\nGet #3,, tail\nClose #3")
	gotTail, err := ctx.Variables.Get("tail")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := gotTail.Int64(); value != 123456 {
		t.Fatalf("following Long = %d, want 123456; array Get did not preserve the next-value boundary", value)
	}
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	elements, err := got.Elements()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"abc", "xy"} {
		value, textErr := elements[i].Text()
		if textErr != nil || value != want {
			t.Errorf("element %d = %q, err=%v; want %q", i, value, textErr, want)
		}
	}
	if gotBytes := fs.files["strings.bin"].data; len(gotBytes) != 9 || string(gotBytes[:5]) != "abcxy" || binary.LittleEndian.Uint32(gotBytes[5:]) != 123456 {
		t.Fatalf("Binary String array plus following Long bytes = %x, want 616263787940e20100", gotBytes)
	}
}

func TestRandomGetPutHomogeneousArrayAndRejectOversizedRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["array.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, `Dim values(0 To 1) As Long
Dim tooLarge(0 To 2) As Long
values(0) = 11
values(1) = 22
tooLarge(0) = 1
tooLarge(1) = 2
tooLarge(2) = 3
Open "array.dat" For Random As #4 Len = 8
Put #4, 1, values
values(0) = 0
values(1) = 0
Get #4, 1, values
Close #4`)
	if len(fs.files["array.dat"].data) != 8 {
		t.Fatalf("file size = %d, want 8", len(fs.files["array.dat"].data))
	}
	originalBytes := append([]byte(nil), fs.files["array.dat"].data...)
	executeFileSource(t, ctx, `Open "array.dat" For Random As #5 Len = 4`)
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
	} else if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 59 || mapped.Description != "Bad record length" {
		t.Fatalf("oversized Random Put error = %#v, want VBA error 59 (Bad record length)", mapped)
	}
	if !bytes.Equal(fs.files["array.dat"].data, originalBytes) {
		t.Fatalf("oversized Random Put modified file bytes: got %x, want unchanged %x", fs.files["array.dat"].data, originalBytes)
	}
	position, seekErr := ctx.openFiles[5].stream.Seek(0, io.SeekCurrent)
	if seekErr != nil {
		t.Fatal(seekErr)
	}
	if position != 0 {
		t.Fatalf("oversized Random Put moved stream cursor to %d, want unchanged position 0", position)
	}
	_ = ctx.CloseFileNumber(5)
}

func TestBinaryGetPutHomogeneousMultidimensionalArrayFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["matrix.bin"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Dim matrix(1 To 2, -1 To 0) As Integer\nmatrix(1, -1) = 11\nmatrix(1, 0) = -12\nmatrix(2, -1) = 23\nmatrix(2, 0) = 34\nOpen \"matrix.bin\" For Binary Access Read Write As #6\nPut #6,, matrix\nmatrix(1, -1) = 0\nmatrix(1, 0) = 0\nmatrix(2, -1) = 0\nmatrix(2, 0) = 0\nSeek #6, 1\nGet #6,, matrix\nClose #6")
	got, err := ctx.Variables.Get("matrix")
	if err != nil {
		t.Fatal(err)
	}
	gotBounds, err := got.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBounds) != 2 || gotBounds[0] != (runtime.ArrayBound{Lower: 1, Upper: 2}) || gotBounds[1] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
		t.Fatalf("array bounds = %#v, want [[1,2],[-1,0]]", gotBounds)
	}
	values := []struct {
		indices []int64
		value   int16
	}{
		{[]int64{1, -1}, 11},
		{[]int64{1, 0}, -12},
		{[]int64{2, -1}, 23},
		{[]int64{2, 0}, 34},
	}
	for _, item := range values {
		value, err := got.ArrayAt(item.indices)
		if err != nil {
			t.Fatal(err)
		}
		n, err := value.Int64()
		if err != nil || n != int64(item.value) {
			t.Fatalf("matrix%v = %d, %v; want %d", item.indices, n, err, item.value)
		}
	}
	if size := len(fs.files["matrix.bin"].data); size != 8 {
		t.Fatalf("file size = %d, want 8", size)
	}
}

func TestRandomGetPutHomogeneousMultidimensionalArrayFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["matrix.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, `Dim matrix(0 To 1, 3 To 4) As Long
matrix(0, 3) = 101
matrix(0, 4) = 102
matrix(1, 3) = 201
matrix(1, 4) = 202
Open "matrix.dat" For Random As #7 Len = 16
Put #7, 2, matrix
matrix(0, 3) = 0
matrix(0, 4) = 0
matrix(1, 3) = 0
matrix(1, 4) = 0
Get #7, 2, matrix
Close #7`)
	got, err := ctx.Variables.Get("matrix")
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		indices []int64
		value   int64
	}{
		{[]int64{0, 3}, 101}, {[]int64{0, 4}, 102},
		{[]int64{1, 3}, 201}, {[]int64{1, 4}, 202},
	}
	for _, item := range want {
		value, err := got.ArrayAt(item.indices)
		if err != nil {
			t.Fatal(err)
		}
		n, err := value.Int64()
		if err != nil || n != item.value {
			t.Fatalf("matrix%v = %d, %v; want %d", item.indices, n, err, item.value)
		}
	}
	if size := len(fs.files["matrix.dat"].data); size != 32 {
		t.Fatalf("Random file size = %d, want 32", size)
	}
}

func TestBinaryGetPutStringRoundTripFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["string.bin"] = &memoryVBAStream{}
	if err := ctx.Variables.Declare("payload", runtime.String("hello"), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"string.bin\" For Binary Access Read Write As #8\nPut #8,, payload\npayload = \"xxxxx\"\nSeek #8, 1\nGet #8,, payload\nClose #8")
	got, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	text, err := got.Text()
	if err != nil || text != "hello" {
		t.Fatalf("payload = %q, %v; want hello", text, err)
	}
	if string(fs.files["string.bin"].data) != "hello" {
		t.Fatalf("Binary bytes = %v, want %q", fs.files["string.bin"].data, "hello")
	}
}

func TestRandomGetPutStringRoundTripFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["string.dat"] = &memoryVBAStream{}
	if err := ctx.Variables.Declare("payload", runtime.String("hello"), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"string.dat\" For Random As #9 Len = 8\nPut #9, 1, payload\npayload = \"\"\nGet #9, 1, payload\nClose #9")
	got, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	text, err := got.Text()
	if err != nil || text != "hello" {
		t.Fatalf("payload = %q, %v; want hello", text, err)
	}
	want := []byte{5, 0, 'h', 'e', 'l', 'l', 'o', 0}
	if len(fs.files["string.dat"].data) != len(want) {
		t.Fatalf("Random bytes = %v, want %v", fs.files["string.dat"].data, want)
	}
	for i := range want {
		if fs.files["string.dat"].data[i] != want[i] {
			t.Fatalf("Random bytes = %v, want %v", fs.files["string.dat"].data, want)
		}
	}
}

func TestVBAFileStringCodecRejectsNonASCIIAndOversize(t *testing.T) {
	if _, err := encodeVBAFileString(runtime.String("你好"), false); err == nil {
		t.Fatal("expected non-ASCII code-page error")
	}
	tooLong := make([]byte, maxVBAFileStringLength+1)
	for i := range tooLong {
		tooLong[i] = 'x'
	}
	if _, err := encodeVBAFileString(runtime.String(string(tooLong)), true); err == nil {
		t.Fatal("expected overlength error")
	}
	if _, err := decodeVBAFileString(runtime.String(""), []byte{0xff, 0xff}, true); err == nil {
		t.Fatal("expected the extended-length sentinel to be rejected until its payload format is implemented")
	}
}

func TestRandomGetPutDeclaredVariantNumericFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["variant.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Dim value As Variant\nvalue = 123456")
	executeFileSource(t, ctx, "Open \"variant.dat\" For Random As #8 Len = 6\nPut #8, 1, value\nvalue = 0\nGet #8, 1, value\nClose #8")
	if got := fs.files["variant.dat"].data[:2]; string(got) != string([]byte{0x03, 0x00}) {
		t.Fatalf("Variant descriptor = %v, want Long descriptor [3 0]", got)
	}
	value, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	number, err := value.Int64()
	if err != nil || number != 123456 {
		t.Fatalf("Variant value = %d, %v; want 123456", number, err)
	}
}

func TestRandomGetPutDeclaredVariantStringFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["variant-string.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Dim value As Variant\nvalue = \"hello\"")
	executeFileSource(t, ctx, "Open \"variant-string.dat\" For Random As #9 Len = 9\nPut #9, 1, value\nvalue = Empty\nGet #9, 1, value\nClose #9")
	want := []byte{0x08, 0x00, 0x05, 0x00, 'h', 'e', 'l', 'l', 'o'}
	if got := fs.files["variant-string.dat"].data[:len(want)]; string(got) != string(want) {
		t.Fatalf("Variant String bytes = %v, want %v", got, want)
	}
	value, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	text, err := value.Text()
	if err != nil || text != "hello" {
		t.Fatalf("Variant String = %q, %v; want hello", text, err)
	}
}

func TestBinaryGetPutDeclaredVariantStringFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["variant-string.bin"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Dim value As Variant\nvalue = \"hello\"")
	executeFileSource(t, ctx, "Open \"variant-string.bin\" For Binary Access Read Write As #10\nPut #10,, value\nvalue = \"xxxxx\"\nSeek #10, 1\nGet #10,, value\nClose #10")
	want := []byte{0x08, 0x00, 'h', 'e', 'l', 'l', 'o'}
	if got := fs.files["variant-string.bin"].data; string(got) != string(want) {
		t.Fatalf("Binary Variant String bytes = %v, want %v", got, want)
	}
	value, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	text, err := value.Text()
	if err != nil || text != "hello" {
		t.Fatalf("Binary Variant String = %q, %v; want hello", text, err)
	}
}

func TestBinaryGetPutDeclaredVariantNumericFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["variant.bin"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Dim value As Variant\nvalue = 987654")
	executeFileSource(t, ctx, "Open \"variant.bin\" For Binary Access Read Write As #10\nPut #10,, value\nvalue = 0\nSeek #10, 1\nGet #10,, value\nClose #10")
	want := []byte{0x03, 0x00, 0x06, 0x12, 0x0f, 0x00}
	if got := fs.files["variant.bin"].data; string(got) != string(want) {
		t.Fatalf("Binary Variant bytes = %v, want %v", got, want)
	}
	value, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	number, err := value.Int64()
	if err != nil || number != 987654 {
		t.Fatalf("Variant value = %d, %v; want 987654", number, err)
	}
}

func TestBinaryGetPutDeclaredVariantStringWithPreSizedDestinationFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["variant-string.bin"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Dim value As Variant\nvalue = \"hello\"")
	executeFileSource(t, ctx, "Open \"variant-string.bin\" For Binary Access Read Write As #11\nPut #11,, value\nvalue = \"xxxxx\"\nSeek #11, 1\nGet #11,, value\nClose #11")
	want := []byte{0x08, 0x00, 'h', 'e', 'l', 'l', 'o'}
	if got := fs.files["variant-string.bin"].data; string(got) != string(want) {
		t.Fatalf("Binary Variant String bytes = %v, want %v", got, want)
	}
	value, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	text, err := value.Text()
	if err != nil || text != "hello" {
		t.Fatalf("Variant String = %q, %v; want hello", text, err)
	}
}

func TestRandomGetPutDeclaredVariantDecimalAndErrorFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["variant-decimal.dat"] = &memoryVBAStream{}
	fs.files["variant-error.dat"] = &memoryVBAStream{}
	decimal, err := runtime.Decimal(big.NewRat(12345, 1000))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.DeclareVariant("decimalValue", decimal, false); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.DeclareVariant("errorValue", runtime.ErrorValue(-2146828283), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"variant-decimal.dat\" For Random As #12 Len = 18\nPut #12, 1, decimalValue\ndecimalValue = Empty\nGet #12, 1, decimalValue\nClose #12")
	executeFileSource(t, ctx, "Open \"variant-error.dat\" For Random As #13 Len = 6\nPut #13, 1, errorValue\nerrorValue = Empty\nGet #13, 1, errorValue\nClose #13")
	decimalResult, err := ctx.Variables.Get("decimalValue")
	if err != nil {
		t.Fatal(err)
	}
	gotDecimal, err := decimalResult.DecimalValue()
	if err != nil || gotDecimal.Cmp(big.NewRat(12345, 1000)) != 0 {
		t.Fatalf("Decimal result = %v, %v; want 12.345", gotDecimal, err)
	}
	errorResult, err := ctx.Variables.Get("errorValue")
	if err != nil {
		t.Fatal(err)
	}
	code, err := errorResult.ErrorCode()
	if err != nil || uint32(code) != 0x800A0005 {
		t.Fatalf("Error result = 0x%08x, %v; want 0x800A0005", uint32(code), err)
	}
	if len(fs.files["variant-decimal.dat"].data) != 18 || len(fs.files["variant-error.dat"].data) != 6 {
		t.Fatalf("Random record lengths: Decimal=%d Error=%d", len(fs.files["variant-decimal.dat"].data), len(fs.files["variant-error.dat"].data))
	}
}

func TestRandomGetPutDynamicArrayDescriptorRoundTripFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["dynamic-array.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Dim matrix() As Integer\nReDim matrix(1 To 2, -1 To 0)\nmatrix(1, -1) = 11\nmatrix(1, 0) = 12\nmatrix(2, -1) = 21\nmatrix(2, 0) = 22")
	executeFileSource(t, ctx, "Open \"dynamic-array.dat\" For Random As #21 Len = 26\nPut #21, 1, matrix\nErase matrix\nGet #21, 1, matrix\nClose #21")

	wantDescriptor := []byte{
		2, 0, // rank
		2, 0, 0, 0, 1, 0, 0, 0, // dimension 1: count 2, lower bound 1
		2, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, // dimension 2: count 2, lower bound -1
	}
	if got := fs.files["dynamic-array.dat"].data[:len(wantDescriptor)]; string(got) != string(wantDescriptor) {
		t.Fatalf("dynamic array descriptor = %v, want %v", got, wantDescriptor)
	}

	matrix, err := ctx.Variables.Get("matrix")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := matrix.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 1, Upper: 2}, {Lower: -1, Upper: 0}}
	if len(bounds) != len(wantBounds) || bounds[0] != wantBounds[0] || bounds[1] != wantBounds[1] {
		t.Fatalf("dynamic array bounds = %#v, want %#v", bounds, wantBounds)
	}
	for _, item := range []struct {
		indices []int64
		want    int64
	}{
		{[]int64{1, -1}, 11},
		{[]int64{1, 0}, 12},
		{[]int64{2, -1}, 21},
		{[]int64{2, 0}, 22},
	} {
		value, err := matrix.ArrayAt(item.indices)
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil || got != item.want {
			t.Fatalf("matrix%v = %d, %v; want %d", item.indices, got, err, item.want)
		}
	}
}

func TestDynamicArrayDescriptorRejectsInvalidRankAndBounds(t *testing.T) {
	if _, err := decodeVBAFileDynamicArray(runtime.Integer(0), []byte{0, 0}); err == nil {
		t.Fatal("expected zero-rank descriptor to fail")
	}
	if _, err := decodeVBAFileDynamicArray(runtime.Integer(0), []byte{1, 0, 0, 0}); err == nil {
		t.Fatal("expected truncated descriptor to fail")
	}
	overflowUpper := []byte{
		1, 0,
		2, 0, 0, 0,
		0xff, 0xff, 0xff, 0x7f,
	}
	if _, err := decodeVBAFileDynamicArray(runtime.Integer(0), overflowUpper); err == nil {
		t.Fatal("expected upper-bound overflow to fail")
	}
}

func TestRandomGetPutDynamicStringArrayRoundTripFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["dynamic-string-array.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, `Dim names() As String
ReDim names(-1 To 1)
names(-1) = "a"
names(0) = "hello"
names(1) = ""`)
	executeFileSource(t, ctx, `Open "dynamic-string-array.dat" For Random As #22 Len = 22
Put #22, 1, names
Erase names
Get #22, 1, names
Close #22`)

	data := fs.files["dynamic-string-array.dat"].data
	if len(data) != 22 {
		t.Fatalf("Random dynamic String array record length = %d, want 22", len(data))
	}
	if got, want := data[:10], []byte{1, 0, 3, 0, 0, 0, 0xff, 0xff, 0xff, 0xff}; string(got) != string(want) {
		t.Fatalf("dynamic String array descriptor = %v, want %v", got, want)
	}

	array, err := ctx.Variables.Get("names")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 1}) {
		t.Fatalf("dynamic String array bounds = %#v", bounds)
	}
	for i, want := range []string{"a", "hello", ""} {
		value, err := array.ArrayAt([]int64{int64(i - 1)})
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Text()
		if err != nil || got != want {
			t.Fatalf("names(%d) = %q, %v; want %q", i-1, got, err, want)
		}
	}
}

func TestBinaryGetPutExplicitUDTLayoutFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["record.bin"] = &memoryVBAStream{}
	layout, err := NewVBAUDTLayout("Record", []VBAUDTFieldLayout{
		{Name: "ID", Kind: runtime.LongKind, Offset: 0},
		{Name: "Amount", Kind: runtime.DoubleKind, Offset: 8},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"ID": runtime.Long(1234), "Amount": runtime.Double(12.5),
	})
	if err := ctx.Variables.Declare("record", record, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"record.bin\" For Binary Access Read Write As #31\nPut #31,, record\nrecord.ID = 0\nrecord.Amount = 0\nSeek #31, 1\nGet #31,, record\nClose #31")
	got, err := ctx.Variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := got.Field("id")
	if n, _ := id.Int64(); n != 1234 {
		t.Fatalf("record.ID = %d, want 1234", n)
	}
	amount, _ := got.Field("Amount")
	if n, _ := amount.Float64(); n != 12.5 {
		t.Fatalf("record.Amount = %v, want 12.5", n)
	}
	if data := fs.files["record.bin"].data; len(data) != 16 {
		t.Fatalf("Binary UDT byte length = %d, want explicit layout size 16", len(data))
	}
	for _, b := range fs.files["record.bin"].data[4:8] {
		if b != 0 {
			t.Fatalf("explicit padding bytes must be zero, got %v", fs.files["record.bin"].data[4:8])
		}
	}
}

func TestRandomGetPutExplicitUDTLayoutFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["record.dat"] = &memoryVBAStream{}
	layout, err := NewVBAUDTLayout("Record", []VBAUDTFieldLayout{
		{Name: "Code", Kind: runtime.IntegerKind, Offset: 0},
		{Name: "Total", Kind: runtime.CurrencyKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Code": runtime.Integer(17), "Total": runtime.Currency(987654),
	})
	if err := ctx.Variables.Declare("record", record, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"record.dat\" For Random As #32 Len = 12\nPut #32, 2, record\nrecord.Code = 0\nrecord.Total = 0\nGet #32, 2, record\nClose #32")
	got, err := ctx.Variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	code, _ := got.Field("Code")
	if n, _ := code.Int64(); n != 17 {
		t.Fatalf("record.Code = %d, want 17", n)
	}
	total, _ := got.Field("Total")
	if n, _ := total.Int64(); n != 987654 {
		t.Fatalf("record.Total = %d, want 987654", n)
	}
	data := fs.files["record.dat"].data
	if len(data) != 24 {
		t.Fatalf("Random UDT file size = %d, want 24", len(data))
	}
	for _, b := range data[:12] {
		if b != 0 {
			t.Fatalf("unwritten first Random record should remain zero-filled: %v", data[:12])
		}
	}
}


// TestRandomPutRejectsUDTThatExceedsRecordLengthWithoutMutation verifies
// that a UDT whose encoded layout exceeds Len fails before touching the
// destination record or advancing the Random stream.
func TestRandomPutRejectsUDTThatExceedsRecordLengthWithoutMutation(t *testing.T) {
	ctx, fs := newFileIOContext()
	original := []byte{0xde, 0xad, 0xbe, 0xef}
	fs.files["short-udt-record.dat"] = &memoryVBAStream{data: append([]byte(nil), original...)}
	layout, err := NewVBAUDTLayout("Record", []VBAUDTFieldLayout{
		{Name: "Code", Kind: runtime.IntegerKind, Offset: 0},
		{Name: "Total", Kind: runtime.CurrencyKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Code": runtime.Integer(17), "Total": runtime.Currency(987654),
	})
	if err := ctx.Variables.Declare("record", record, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"short-udt-record.dat\" For Random As #33 Len = 4")

	tokens, lexDiagnostics := lexer.New("Put #33, 1, record").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Random Put accepted a UDT larger than the configured record length")
	} else if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 59 {
		t.Fatalf("oversized UDT Random Put error = %#v, want VBA error 59 (Bad record length)", mapped)
	}
	if !bytes.Equal(fs.files["short-udt-record.dat"].data, original) {
		t.Fatalf("oversized UDT Random Put modified file: got %x, want %x", fs.files["short-udt-record.dat"].data, original)
	}
	position, err := ctx.openFiles[33].stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if position != 0 {
		t.Fatalf("oversized UDT Random Put moved stream cursor to %d, want 0", position)
	}
	_ = ctx.CloseFileNumber(33)
}

// TestVBAUDTLayoutRejectsDynamicAndNestedArrayMembers verifies that UDT
// layouts reject dynamic array members and arrays nested inside fixed arrays.
// The runtime Kind model intentionally has no VariantKind: Variant is a
// container whose actual value subtype is carried separately.
func TestVBAUDTLayoutRejectsDynamicAndNestedArrayMembers(t *testing.T) {
	tests := []struct {
		name   string
		fields []VBAUDTFieldLayout
	}{
		{
			name: "dynamic array member",
			fields: []VBAUDTFieldLayout{{Name: "Values", Kind: runtime.ArrayKind, Offset: 0}},
		},
		{
			name: "nested array element",
			fields: []VBAUDTFieldLayout{{Name: "Values", Kind: runtime.ArrayKind, ElementKind: runtime.ArrayKind, Offset: 0,
				ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewVBAUDTLayout("InvalidRecord", test.fields); err == nil {
				t.Fatal("NewVBAUDTLayout accepted a dynamic or nested array member")
			}
		})
	}
}

func TestUDTGetPutRequiresRegisteredExplicitLayout(t *testing.T) {
	ctx, _ := newFileIOContext()
	ctx.Variables.Declare("record", runtime.UserDefinedValue("Unmapped", map[string]runtime.Variant{
		"Value": runtime.Long(1),
	}), false)
	executeFileSource(t, ctx, "Open \"unmapped.bin\" For Binary Access Read Write As #33")
	tokens, _ := lexer.New("Put #33,, record").Scan()
	statements, diagnostics := parser.New(tokens).ParseStatements()
	if len(diagnostics) != 0 {
		t.Fatalf("parse diagnostics: %+v", diagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("expected Put of UDT without explicit layout to fail")
	}
	_ = ctx.CloseFileNumber(33)
}

func TestRegisterVBAUDTLayoutValidatesDeclaredTypeWhenAvailable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	layout, err := NewVBAUDTLayout("Bad", []VBAUDTFieldLayout{
		{Name: "Value", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err == nil {
		t.Fatal("expected duplicate layout registration to fail")
	}
}


func TestRandomGetPutUDTFromSourcePreservesDeclarationIdentity(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["person.dat"] = &memoryVBAStream{}
	childLayout, err := NewVBAUDTLayout("Address", []VBAUDTFieldLayout{
		{Name: "Zip", Kind: runtime.LongKind, Offset: 0},
		{Name: "Unit", Kind: runtime.IntegerKind, Offset: 4},
	})
	if err != nil { t.Fatal(err) }
	personLayout, err := NewVBAUDTLayout("Person", []VBAUDTFieldLayout{
		{Name: "ID", Kind: runtime.LongLongKind, Offset: 0},
		{Name: "Home", Kind: runtime.UserDefinedKind, Offset: 8, Nested: &childLayout},
	})
	if err != nil { t.Fatal(err) }
	if err := ctx.RegisterVBAUDTLayout(personLayout); err != nil { t.Fatal(err) }
	identity := "project:people:person"
	addressIdentity := "project:people:address"
	person := runtime.UserDefinedValueWithIdentity("Person", identity, map[string]runtime.Variant{
		"ID": runtime.LongLong(987654321),
		"Home": runtime.UserDefinedValueWithIdentity("Address", addressIdentity, map[string]runtime.Variant{
			"Zip": runtime.Long(10001), "Unit": runtime.Integer(12),
		}),
	})
	if err := ctx.Variables.Declare("person", person, false); err != nil { t.Fatal(err) }
	executeFileSource(t, ctx, "Open \"person.dat\" For Random As #41 Len = 20\nPut #41, 1, person\nperson.ID = 0\nperson.Home.Zip = 0\nGet #41, 1, person\nClose #41")
	got, err := ctx.Variables.Get("person")
	if err != nil { t.Fatal(err) }
	gotIdentity, _ := got.UserDefinedTypeIdentity()
	idValue, err := got.Field("ID")
	if err != nil { t.Fatal(err) }
	id, _ := idValue.Int64()
	home, err := got.Field("Home")
	if err != nil { t.Fatal(err) }
	gotHomeIdentity, _ := home.UserDefinedTypeIdentity()
	zipValue, err := home.Field("Zip")
	if err != nil { t.Fatal(err) }
	zip, _ := zipValue.Int64()
	if gotIdentity != identity || gotHomeIdentity != addressIdentity || id != 987654321 || zip != 10001 {
		t.Fatalf("Get # result: identity=%q nested=%q ID=%d Zip=%d", gotIdentity, gotHomeIdentity, id, zip)
	}
	if len(fs.files["person.dat"].data) != 20 {
		t.Fatalf("Random record length = %d, want 20", len(fs.files["person.dat"].data))
	}
}


func TestRandomGetPutNestedUDTArrayPreservesDeclarationIdentityFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["drawing.dat"] = &memoryVBAStream{}
	pointLayout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
		{Name: "Y", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	drawingLayout, err := NewVBAUDTLayout("Drawing", []VBAUDTFieldLayout{
		{Name: "Points", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.UserDefinedKind,
			ArrayElementNested: &pointLayout, ArrayBounds: []runtime.ArrayBound{{Lower: 1, Upper: 2}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(drawingLayout); err != nil {
		t.Fatal(err)
	}

	points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	for i, pair := range [][2]int32{{101, 102}, {201, 202}} {
		if err := points.SetArrayAt([]int64{int64(i + 1)}, runtime.UserDefinedValueWithIdentity(
			"Point", fmt.Sprintf("project:geometry:point:%d", i+1), map[string]runtime.Variant{
				"X": runtime.Long(int32(pair[0])), "Y": runtime.Long(int32(pair[1])),
			},
		)); err != nil {
			t.Fatal(err)
		}
	}
	drawing := runtime.UserDefinedValueWithIdentity("Drawing", "project:geometry:drawing", map[string]runtime.Variant{
		"Points": points,
	})
	if err := ctx.Variables.Declare("drawing", drawing, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"drawing.dat\" For Random As #42 Len = 16\nPut #42, 1, drawing\ndrawing.Points(1).X = 0\ndrawing.Points(1).Y = 0\ndrawing.Points(2).X = 0\ndrawing.Points(2).Y = 0\nGet #42, 1, drawing\nClose #42")

	got, err := ctx.Variables.Get("drawing")
	if err != nil {
		t.Fatal(err)
	}
	identity, _ := got.UserDefinedTypeIdentity()
	if identity != "project:geometry:drawing" {
		t.Fatalf("drawing identity = %q", identity)
	}
	gotPoints, err := got.Field("Points")
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][2]int64{{101, 102}, {201, 202}} {
		point, err := gotPoints.ArrayAt([]int64{int64(i + 1)})
		if err != nil {
			t.Fatal(err)
		}
		pointIdentity, _ := point.UserDefinedTypeIdentity()
		x, _ := point.Field("X")
		y, _ := point.Field("Y")
		xv, _ := x.Int64()
		yv, _ := y.Int64()
		wantIdentity := fmt.Sprintf("project:geometry:point:%d", i+1)
		if pointIdentity != wantIdentity || xv != want[0] || yv != want[1] {
			t.Fatalf("point %d: identity=%q X=%d Y=%d; want %q (%d,%d)", i+1, pointIdentity, xv, yv, wantIdentity, want[0], want[1])
		}
	}
	if gotSize := len(fs.files["drawing.dat"].data); gotSize != 16 {
		t.Fatalf("Random record size = %d, want 16", gotSize)
	}
}


func TestBinaryGetPutNestedUDTArrayPreservesDeclarationIdentityFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["drawing.bin"] = &memoryVBAStream{}
	pointLayout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
		{Name: "Y", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	drawingLayout, err := NewVBAUDTLayout("Drawing", []VBAUDTFieldLayout{
		{Name: "Points", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.UserDefinedKind,
			ArrayElementNested: &pointLayout, ArrayBounds: []runtime.ArrayBound{{Lower: -1, Upper: 0}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(drawingLayout); err != nil {
		t.Fatal(err)
	}

	points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	for i, pair := range [][2]int32{{11, 12}, {21, 22}} {
		if err := points.SetArrayAt([]int64{int64(i - 1)}, runtime.UserDefinedValueWithIdentity(
			"Point", fmt.Sprintf("project:binary:point:%d", i+1), map[string]runtime.Variant{
				"X": runtime.Long(int32(pair[0])), "Y": runtime.Long(int32(pair[1])),
			},
		)); err != nil {
			t.Fatal(err)
		}
	}
	drawing := runtime.UserDefinedValueWithIdentity("Drawing", "project:binary:drawing", map[string]runtime.Variant{
		"Points": points,
	})
	if err := ctx.Variables.Declare("drawing", drawing, false); err != nil {
		t.Fatal(err)
	}

	executeFileSource(t, ctx, "Open \"drawing.bin\" For Binary Access Read Write As #43\nPut #43,, drawing\ndrawing.Points(-1).X = 0\ndrawing.Points(-1).Y = 0\ndrawing.Points(0).X = 0\ndrawing.Points(0).Y = 0\nSeek #43, 1\nGet #43,, drawing\nClose #43")

	got, err := ctx.Variables.Get("drawing")
	if err != nil {
		t.Fatal(err)
	}
	parentIdentity, _ := got.UserDefinedTypeIdentity()
	if parentIdentity != "project:binary:drawing" {
		t.Fatalf("drawing identity = %q", parentIdentity)
	}
	gotPoints, err := got.Field("Points")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := gotPoints.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
		t.Fatalf("Points bounds = %#v, want -1 To 0", bounds)
	}
	for i, want := range [][2]int64{{11, 12}, {21, 22}} {
		index := int64(i - 1)
		point, err := gotPoints.ArrayAt([]int64{index})
		if err != nil {
			t.Fatal(err)
		}
		identity, _ := point.UserDefinedTypeIdentity()
		x, err := point.Field("X")
		if err != nil {
			t.Fatal(err)
		}
		y, err := point.Field("Y")
		if err != nil {
			t.Fatal(err)
		}
		xv, _ := x.Int64()
		yv, _ := y.Int64()
		wantIdentity := fmt.Sprintf("project:binary:point:%d", i+1)
		if identity != wantIdentity || xv != want[0] || yv != want[1] {
			t.Fatalf("Points(%d): identity=%q X=%d Y=%d; want %q (%d,%d)", index, identity, xv, yv, wantIdentity, want[0], want[1])
		}
	}
	if size := len(fs.files["drawing.bin"].data); size != 16 {
		t.Fatalf("Binary UDT array file size = %d, want 16", size)
	}
}


func TestBinaryAndRandomGetPutFixedUDTArrayFromSource(t *testing.T) {
	for _, mode := range []string{"Binary", "Random"} {
		t.Run(mode, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			fileName := "points.bin"
			openStatement := "Open \"points.bin\" For Binary Access Read Write As #44"
			putGet := "Put #44,, points\npoints(1).X = 0\npoints(1).Y = 0\npoints(2).X = 0\npoints(2).Y = 0\nSeek #44, 1\nGet #44,, points\nClose #44"
			if mode == "Random" {
				fileName = "points.dat"
				openStatement = "Open \"points.dat\" For Random As #44 Len = 20"
				putGet = "Put #44, 1, points\npoints(1).X = 0\npoints(1).Y = 0\npoints(2).X = 0\npoints(2).Y = 0\nGet #44, 1, points\nClose #44"
			}
			fs.files[fileName] = &memoryVBAStream{}
			layout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
				{Name: "X", Kind: runtime.LongKind, Offset: 0},
				{Name: "Y", Kind: runtime.LongKind, Offset: 4},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
				t.Fatal(err)
			}
			// No project module declares Point here, so the fixture must stay
			// identity-free: an identity-bearing value cannot be checked
			// against a declaration the context does not know.
			defaultPoint := runtime.UserDefinedValue("Point", map[string]runtime.Variant{
				"X": runtime.Long(0), "Y": runtime.Long(0),
			})
			points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, defaultPoint)
			if err != nil {
				t.Fatal(err)
			}
			for index, pair := range [][2]int32{{101, 102}, {201, 202}} {
				point := runtime.UserDefinedValue("Point", map[string]runtime.Variant{
					"X": runtime.Long(int32(pair[0])), "Y": runtime.Long(int32(pair[1])),
				})
				if err := points.SetArrayAt([]int64{int64(index + 1)}, point); err != nil {
					t.Fatal(err)
				}
			}
			if err := ctx.Variables.Declare("points", points, false); err != nil {
				t.Fatal(err)
			}
			cell, err := ctx.findVisibleVariable("points")
			if err != nil {
				t.Fatal(err)
			}
			cell.arrayDeclared = true
			cell.arrayFixed = true
			cell.arrayElementDefault = defaultPoint
			executeFileSource(t, ctx, openStatement+"\n"+putGet)
			got, err := ctx.Variables.Get("points")
			if err != nil {
				t.Fatal(err)
			}
			elements, err := got.Elements()
			if err != nil {
				t.Fatal(err)
			}
			for index, want := range [][2]int64{{101, 102}, {201, 202}} {
				identity, _ := elements[index].UserDefinedTypeIdentity()
				x, _ := elements[index].Field("X")
				y, _ := elements[index].Field("Y")
				xv, _ := x.Int64()
				yv, _ := y.Int64()
				if identity != "" || xv != want[0] || yv != want[1] {
					t.Fatalf("element %d: identity=%q X=%d Y=%d; want no identity (%d,%d)", index, identity, xv, yv, want[0], want[1])
				}
			}
			wantSize := 16
			if mode == "Random" {
				wantSize = 20
			}
			if size := len(fs.files[fileName].data); size != wantSize {
				t.Fatalf("file size = %d, want %d", size, wantSize)
			}
		})
	}
}


func TestPutRejectsUDTArrayElementsFromDifferentDeclarationIdentity(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["identity.bin"] = &memoryVBAStream{}
	layout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	defaultPoint := runtime.UserDefinedValueWithIdentity("Point", "project:one:Point", map[string]runtime.Variant{"X": runtime.Long(0)})
	wrongPoint := runtime.UserDefinedValueWithIdentity("Point", "project:two:Point", map[string]runtime.Variant{"X": runtime.Long(123)})
	// The array's own element declaration is the foreign one; the declaration
	// the context knows about is defaultPoint. Put must reject the mismatch
	// from the declaration-identity validator rather than from array mutation.
	points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 1}}, wrongPoint)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.Declare("points", points, false); err != nil {
		t.Fatal(err)
	}
	cell, err := ctx.findVisibleVariable("points")
	if err != nil {
		t.Fatal(err)
	}
	cell.arrayDeclared = true
	cell.arrayFixed = true
	cell.arrayElementDefault = defaultPoint
	executeFileSource(t, ctx, "Open \"identity.bin\" For Binary Access Read Write As #45")
	tokens, lexDiagnostics := lexer.New("Put #45,, points").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("expected UDT declaration identity mismatch to reject Put")
	}
	if size := len(fs.files["identity.bin"].data); size != 0 {
		t.Fatalf("mismatched UDT array wrote %d bytes before validation", size)
	}
	_ = ctx.CloseFileNumber(45)
}



func TestPutRejectsDynamicUDTArrayWithNestedDeclarationIdentityMismatchAtomically(t *testing.T) {
	ctx, fs := newFileIOContext()
	original := []byte{0xA1, 0xB2, 0xC3, 0xD4}
	fs.files["nested-identity.dat"] = &memoryVBAStream{data: append([]byte(nil), original...)}

	childLayout, err := NewVBAUDTLayout("Coordinate", []VBAUDTFieldLayout{
		{Name: "Value", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	childIdentity := "project:expected:Coordinate"
	childLayout.TypeIdentity = childIdentity
	parentLayout, err := NewVBAUDTLayout("NestedPoint", []VBAUDTFieldLayout{
		{Name: "Position", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &childLayout},
		{Name: "Code", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(parentLayout); err != nil {
		t.Fatal(err)
	}

	newPoint := func(child runtime.Variant) runtime.Variant {
		return runtime.UserDefinedValueWithIdentity("NestedPoint", "project:expected:NestedPoint", map[string]runtime.Variant{
			"Position": child,
			"Code": runtime.Long(7),
		})
	}
	defaultPoint := newPoint(runtime.UserDefinedValueWithIdentity("Coordinate", childIdentity, map[string]runtime.Variant{
		"Value": runtime.Long(0),
	}))
	wrongPoint := newPoint(runtime.UserDefinedValueWithIdentity("Coordinate", "project:foreign:Coordinate", map[string]runtime.Variant{
		"Value": runtime.Long(99),
	}))
	points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: -1}}, wrongPoint)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.Declare("points", points, false); err != nil {
		t.Fatal(err)
	}
	cell, err := ctx.findVisibleVariable("points")
	if err != nil {
		t.Fatal(err)
	}
	cell.arrayDeclared = true
	cell.arrayFixed = false
	cell.arrayElementDefault = defaultPoint

	executeFileSource(t, ctx, "Open \"nested-identity.dat\" For Random Access Read Write As #46 Len = 32")
	tokens, lexDiagnostics := lexer.New("Put #46, 1, points").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("expected nested UDT declaration identity mismatch to reject Put")
	}
	if !bytes.Equal(fs.files["nested-identity.dat"].data, original) {
		t.Fatalf("failed Put changed file bytes: got %x, want %x", fs.files["nested-identity.dat"].data, original)
	}
	position, err := ctx.Loc(46)
	if err != nil {
		t.Fatal(err)
	}
	if position != 0 {
		t.Fatalf("file position after rejected Put = %d, want 0", position)
	}
	if _, open := ctx.openFiles[46]; !open {
		t.Fatal("file was closed after rejected Put")
	}
	_ = ctx.CloseFileNumber(46)
}


func TestPutRejectsFixedNestedUDTArrayIdentityMismatchAtomically(t *testing.T) {
	for _, tt := range []struct {
		name string
		mode VBAFileMode
	}{
		{name: "Binary", mode: VBAFileBinary},
		{name: "Random", mode: VBAFileRandom},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			original := []byte{0xA1, 0xB2, 0xC3, 0xD4, 0xE5, 0xF6, 0x17, 0x28, 0x39, 0x4A, 0x5B, 0x6C}
			path := "fixed-nested-identity.bin"
			if tt.mode == VBAFileRandom {
				path = "fixed-nested-identity.dat"
			}
			fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}

			childLayout, err := NewVBAUDTLayout("ArrayChild", []VBAUDTFieldLayout{
				{Name: "Value", Kind: runtime.LongKind, Offset: 0},
			})
			if err != nil {
				t.Fatal(err)
			}
			childIdentity := "project:expected:ArrayChild"
			childLayout.TypeIdentity = childIdentity
			parentLayout, err := NewVBAUDTLayout("ArrayParent", []VBAUDTFieldLayout{
				{
					Name: "Items", Kind: runtime.ArrayKind, Offset: 0,
					ArrayBounds: []runtime.ArrayBound{{Lower: -1, Upper: 0}},
					ElementKind: runtime.UserDefinedKind, ArrayElementNested: &childLayout,
				},
				{Name: "Tail", Kind: runtime.LongKind, Offset: 8},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterVBAUDTLayout(parentLayout); err != nil {
				t.Fatal(err)
			}

			wrongChild := runtime.UserDefinedValueWithIdentity("ArrayChild", "project:foreign:ArrayChild", map[string]runtime.Variant{
				"Value": runtime.Long(99),
			})
			// Construct the malformed value as the array's initial element.
			// SetArrayAt correctly enforces the declared element identity and
			// therefore cannot be used to manufacture this invalid Put input.
			items, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, wrongChild)
			if err != nil {
				t.Fatal(err)
			}
			parent := runtime.UserDefinedValueWithIdentity("ArrayParent", parentLayout.TypeIdentity, map[string]runtime.Variant{
				"Items": items, "Tail": runtime.Long(7),
			})
			if err := ctx.Variables.Declare("record", parent, false); err != nil {
				t.Fatal(err)
			}

			if tt.mode == VBAFileRandom {
				if err := ctx.OpenFileNumber(47, path, tt.mode, VBAFileReadWrite); err != nil {
					t.Fatal(err)
				}
				if err := ctx.SetRandomRecordLength(47, len(original)); err != nil {
					t.Fatal(err)
				}
			} else if err := ctx.OpenFileNumber(47, path, tt.mode, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			statement := "Put #47, 1, record"
			if tt.mode == VBAFileBinary {
				statement = "Put #47, 1, record"
			}
			tokens, lexDiagnostics := lexer.New(statement).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 {
				t.Fatalf("parse diagnostics: %+v", parseDiagnostics)
			}
			if err := ctx.Execute(statements); err == nil {
				t.Fatal("expected nested fixed-array UDT identity mismatch to reject Put")
			}
			if !bytes.Equal(fs.files[path].data, original) {
				t.Fatalf("failed Put changed file bytes: got %x, want %x", fs.files[path].data, original)
			}
			position, err := ctx.openFiles[47].stream.Seek(0, io.SeekCurrent)
			if err != nil {
				t.Fatal(err)
			}
			if position != 0 {
				t.Fatalf("file position after rejected Put = %d, want 0", position)
			}
			if _, ok := ctx.openFiles[47]; !ok {
				t.Fatal("file was closed after rejected Put")
			}
		})
	}
}


func TestPutRejectsThreeLevelNestedUDTIdentityMismatchAtomically(t *testing.T) {
	for _, tt := range []struct {
		name string
		mode VBAFileMode
	}{{"Binary", VBAFileBinary}, {"Random", VBAFileRandom}} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			original := []byte{0x10, 0x21, 0x32, 0x43, 0x54, 0x65, 0x76, 0x87}
			path := "three-level-nested-identity.bin"
			if tt.mode == VBAFileRandom {
				path = "three-level-nested-identity.dat"
			}
			fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}

			leafLayout, err := NewVBAUDTLayout("DeepLeaf", []VBAUDTFieldLayout{
				{Name: "Value", Kind: runtime.LongKind, Offset: 0},
			})
			if err != nil {
				t.Fatal(err)
			}
			leafLayout.TypeIdentity = "project:expected:DeepLeaf"
			middleLayout, err := NewVBAUDTLayout("DeepMiddle", []VBAUDTFieldLayout{
				{Name: "Leaf", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &leafLayout},
				{Name: "Tail", Kind: runtime.LongKind, Offset: 4},
			})
			if err != nil {
				t.Fatal(err)
			}
			middleLayout.TypeIdentity = "project:expected:DeepMiddle"
			rootLayout, err := NewVBAUDTLayout("DeepRoot", []VBAUDTFieldLayout{
				{Name: "Middle", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &middleLayout},
				{Name: "Tail", Kind: runtime.LongKind, Offset: 8},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterVBAUDTLayout(rootLayout); err != nil {
				t.Fatal(err)
			}

			leaf := runtime.UserDefinedValueWithIdentity("DeepLeaf", "project:foreign:DeepLeaf", map[string]runtime.Variant{
				"Value": runtime.Long(101),
			})
			middle := runtime.UserDefinedValueWithIdentity("DeepMiddle", middleLayout.TypeIdentity, map[string]runtime.Variant{
				"Leaf": leaf, "Tail": runtime.Long(202),
			})
			root := runtime.UserDefinedValue("DeepRoot", map[string]runtime.Variant{
				"Middle": middle, "Tail": runtime.Long(303),
			})
			if err := ctx.Variables.Declare("record", root, false); err != nil {
				t.Fatal(err)
			}
			if err := ctx.OpenFileNumber(48, path, tt.mode, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(48, len(original)); err != nil {
					t.Fatal(err)
				}
			}
			tokens, lexDiagnostics := lexer.New("Put #48, 1, record").Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 {
				t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
			}
			if err := ctx.Execute(statements); err == nil {
				t.Fatal("Put unexpectedly accepted a third-level nested UDT identity mismatch")
			}
			if !bytes.Equal(fs.files[path].data, original) {
				t.Fatalf("failed Put changed file bytes: got %x, want %x", fs.files[path].data, original)
			}
			position, err := ctx.openFiles[48].stream.Seek(0, io.SeekCurrent)
			if err != nil {
				t.Fatal(err)
			}
			if position != 0 {
				t.Fatalf("file position after rejected Put = %d, want 0", position)
			}
			if ctx.openFiles[48] == nil {
				t.Fatal("file was closed after rejected Put")
			}
		})
	}
}



func TestBinaryAndRandomGetThreeLevelNestedUDTDecodeFailurePreservesDestination(t *testing.T) {
	for _, tt := range []struct {
		name string
		mode VBAFileMode
	}{{"Binary", VBAFileBinary}, {"Random", VBAFileRandom}} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			leafLayout, err := NewVBAUDTLayout("GetDeepLeaf", []VBAUDTFieldLayout{
				{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 2, Encoding: "ASCII"},
				{Name: "Code", Kind: runtime.LongKind, Offset: 2},
			})
			if err != nil { t.Fatal(err) }
			leafLayout.TypeIdentity = "project:get:DeepLeaf"
			middleLayout, err := NewVBAUDTLayout("GetDeepMiddle", []VBAUDTFieldLayout{
				{Name: "Leaf", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &leafLayout},
				{Name: "Tail", Kind: runtime.LongKind, Offset: 6},
			})
			if err != nil { t.Fatal(err) }
			middleLayout.TypeIdentity = "project:get:DeepMiddle"
			rootLayout, err := NewVBAUDTLayout("GetDeepRoot", []VBAUDTFieldLayout{
				{Name: "Middle", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &middleLayout},
				{Name: "Tail", Kind: runtime.LongKind, Offset: 10},
			})
			if err != nil { t.Fatal(err) }
			if err := ctx.RegisterVBAUDTLayout(rootLayout); err != nil { t.Fatal(err) }

			leaf := runtime.UserDefinedValueWithIdentity("GetDeepLeaf", leafLayout.TypeIdentity, map[string]runtime.Variant{
				"Label": runtime.String("ok"), "Code": runtime.Long(11),
			})
			middle := runtime.UserDefinedValueWithIdentity("GetDeepMiddle", middleLayout.TypeIdentity, map[string]runtime.Variant{
				"Leaf": leaf, "Tail": runtime.Long(22),
			})
			root := runtime.UserDefinedValue("GetDeepRoot", map[string]runtime.Variant{
				"Middle": middle, "Tail": runtime.Long(33),
			})
			if err := ctx.Variables.Declare("record", root, false); err != nil { t.Fatal(err) }

			data := []byte{0xff, 'x', 1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0}
			path := "get-three-level-nested-invalid.bin"
			if tt.mode == VBAFileRandom { path = "get-three-level-nested-invalid.dat" }
			fs.files[path] = &memoryVBAStream{data: append([]byte(nil), data...)}
			if err := ctx.OpenFileNumber(49, path, tt.mode, VBAFileRead); err != nil { t.Fatal(err) }
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(49, len(data)); err != nil { t.Fatal(err) }
			}
			tokens, lexDiagnostics := lexer.New("Get #49, 1, record").Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
			if err := ctx.Execute(statements); err == nil {
				t.Fatal("Get unexpectedly accepted malformed fixed String at third nesting level")
			}

			got, err := ctx.Variables.Get("record")
			if err != nil { t.Fatal(err) }
			gotMiddle, err := got.Field("Middle")
			if err != nil { t.Fatal(err) }
			gotLeaf, err := gotMiddle.Field("Leaf")
			if err != nil { t.Fatal(err) }
			gotLabel, err := gotLeaf.Field("Label")
			if err != nil { t.Fatal(err) }
			if value, _ := gotLabel.Text(); value != "ok" {
				t.Fatalf("deep Label after failed Get = %q, want unchanged %q", value, "ok")
			}
			gotCode, err := gotLeaf.Field("Code")
			if err != nil { t.Fatal(err) }
			if value, _ := gotCode.Int64(); value != 11 {
				t.Fatalf("deep Code after failed Get = %d, want unchanged 11", value)
			}
			gotMiddleTail, err := gotMiddle.Field("Tail")
			if err != nil { t.Fatal(err) }
			if value, _ := gotMiddleTail.Int64(); value != 22 {
				t.Fatalf("middle Tail after failed Get = %d, want unchanged 22", value)
			}
			gotTail, err := got.Field("Tail")
			if err != nil { t.Fatal(err) }
			if value, _ := gotTail.Int64(); value != 33 {
				t.Fatalf("root Tail after failed Get = %d, want unchanged 33", value)
			}
			position, err := ctx.openFiles[49].stream.Seek(0, io.SeekCurrent)
			if err != nil { t.Fatal(err) }
			if position != int64(len(data)) {
				t.Fatalf("%s stream position after malformed deep Get = %d, want %d", tt.name, position, len(data))
			}
			if ctx.openFiles[49] == nil { t.Fatal("file was closed after failed Get") }
			if !bytes.Equal(fs.files[path].data, data) { t.Fatal("failed Get modified source bytes") }
		})
	}
}



func TestPutRejectsMixedNestedAndFixedUDTArrayIdentityMismatchAtomically(t *testing.T) {
	for _, tt := range []struct {
		name string
		mode VBAFileMode
	}{{"Binary", VBAFileBinary}, {"Random", VBAFileRandom}} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			original := []byte{0x10, 0x21, 0x32, 0x43, 0x54, 0x65, 0x76, 0x87, 0x98, 0xa9, 0xba, 0xcb, 0xdc, 0xed, 0xfe, 0x0f}
			path := "mixed-nested-array-identity.bin"
			if tt.mode == VBAFileRandom {
				path = "mixed-nested-array-identity.dat"
			}
			fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}

			leafLayout, err := NewVBAUDTLayout("MixedLeaf", []VBAUDTFieldLayout{
				{Name: "Value", Kind: runtime.LongKind, Offset: 0},
			})
			if err != nil { t.Fatal(err) }
			leafLayout.TypeIdentity = "project:mixed:MixedLeaf"
			middleLayout, err := NewVBAUDTLayout("MixedMiddle", []VBAUDTFieldLayout{
				{
					Name: "Items", Kind: runtime.ArrayKind, Offset: 0,
					ArrayBounds: []runtime.ArrayBound{{Lower: 1, Upper: 2}},
					ElementKind: runtime.UserDefinedKind, ArrayElementNested: &leafLayout,
				},
				{Name: "Tail", Kind: runtime.LongKind, Offset: 8},
			})
			if err != nil { t.Fatal(err) }
			middleLayout.TypeIdentity = "project:mixed:MixedMiddle"
			rootLayout, err := NewVBAUDTLayout("MixedRoot", []VBAUDTFieldLayout{
				{Name: "Middle", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &middleLayout},
				{Name: "Tail", Kind: runtime.LongKind, Offset: 12},
			})
			if err != nil { t.Fatal(err) }
			if err := ctx.RegisterVBAUDTLayout(rootLayout); err != nil { t.Fatal(err) }

			wrongLeaf := runtime.UserDefinedValueWithIdentity("MixedLeaf", "project:foreign:MixedLeaf", map[string]runtime.Variant{
				"Value": runtime.Long(99),
			})
			// SetArrayAt rejects a foreign declaration identity. Seed the
			// malformed element through the initial array default instead.
			items, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, wrongLeaf)
			if err != nil { t.Fatal(err) }
			middle := runtime.UserDefinedValueWithIdentity("MixedMiddle", middleLayout.TypeIdentity, map[string]runtime.Variant{
				"Items": items, "Tail": runtime.Long(22),
			})
			root := runtime.UserDefinedValue("MixedRoot", map[string]runtime.Variant{
				"Middle": middle, "Tail": runtime.Long(33),
			})
			if err := ctx.Variables.Declare("record", root, false); err != nil { t.Fatal(err) }

			if err := ctx.OpenFileNumber(50, path, tt.mode, VBAFileReadWrite); err != nil { t.Fatal(err) }
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(50, len(original)); err != nil { t.Fatal(err) }
			}
			tokens, lexDiagnostics := lexer.New("Put #50, 1, record").Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
			if err := ctx.Execute(statements); err == nil {
				t.Fatal("Put accepted a mismatched UDT identity inside mixed nested/array members")
			}
			if !bytes.Equal(fs.files[path].data, original) {
				t.Fatalf("failed Put changed file bytes: got %x, want %x", fs.files[path].data, original)
			}
			position, err := ctx.openFiles[50].stream.Seek(0, io.SeekCurrent)
			if err != nil { t.Fatal(err) }
			if position != 0 { t.Fatalf("file position after rejected Put = %d, want 0", position) }
			if ctx.openFiles[50] == nil { t.Fatal("file was closed after rejected Put") }
		})
	}
}


func TestGetRejectsUDTArrayDestinationFromDifferentDeclarationIdentity(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["identity-get.bin"] = &memoryVBAStream{data: []byte{1, 2, 3, 4}}
	layout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	defaultPoint := runtime.UserDefinedValueWithIdentity("Point", "project:one:Point", map[string]runtime.Variant{"X": runtime.Long(0)})
	wrongPoint := runtime.UserDefinedValueWithIdentity("Point", "project:two:Point", map[string]runtime.Variant{"X": runtime.Long(0)})
	points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 1}}, wrongPoint)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.Declare("points", points, false); err != nil {
		t.Fatal(err)
	}
	cell, err := ctx.findVisibleVariable("points")
	if err != nil {
		t.Fatal(err)
	}
	cell.arrayDeclared = true
	cell.arrayFixed = true
	cell.arrayElementDefault = defaultPoint
	executeFileSource(t, ctx, "Open \"identity-get.bin\" For Binary Access Read Write As #46")
	tokens, lexDiagnostics := lexer.New("Get #46,, points").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("expected UDT declaration identity mismatch to reject Get")
	}
	file := ctx.openFiles[46]
	if file == nil {
		t.Fatal("Get validation failure unexpectedly closed the file")
	}
	position, err := file.stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatalf("query stream position: %v", err)
	}
	if position != 0 {
		t.Fatalf("mismatched UDT Get consumed %d bytes, want no stream movement", position)
	}
	if got := fs.files["identity-get.bin"].data; !bytes.Equal(got, []byte{1, 2, 3, 4}) {
		t.Fatalf("mismatched UDT Get changed file contents: %v", got)
	}
	_ = ctx.CloseFileNumber(46)
}


func TestRandomGetPutDynamicUDTArrayFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["dynamic-points.dat"] = &memoryVBAStream{}
	layout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
		{Name: "Y", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	identity := "project:dynamic:Point"
	defaultPoint := runtime.UserDefinedValueWithIdentity("Point", identity, map[string]runtime.Variant{
		"X": runtime.Long(0), "Y": runtime.Long(0),
	})
	points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -2, Upper: 0}}, defaultPoint)
	if err != nil {
		t.Fatal(err)
	}
	for index, pair := range map[int64][2]int64{
		-2: {11, 12},
		-1: {21, 22},
		0:  {31, 32},
	} {
		value := runtime.UserDefinedValueWithIdentity("Point", identity, map[string]runtime.Variant{
			"X": runtime.Long(int32(pair[0])), "Y": runtime.Long(int32(pair[1])),
		})
		if err := points.SetArrayAt([]int64{index}, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Variables.Declare("points", points, false); err != nil {
		t.Fatal(err)
	}
	cell, err := ctx.findVisibleVariable("points")
	if err != nil {
		t.Fatal(err)
	}
	cell.arrayDeclared = true
	cell.arrayFixed = false
	cell.arrayElementDefault = defaultPoint

	executeFileSource(t, ctx, "Open \"dynamic-points.dat\" For Random As #47 Len = 40\nPut #47, 1, points")
	// A dynamic array can be unallocated before Get; the record descriptor
	// supplies its rank and bounds, while the declaration supplies its UDT type.
	if err := ctx.assign("points", runtime.UnallocatedArrayWithDefault(defaultPoint), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Get #47, 1, points\nClose #47")

	got, err := ctx.Variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := got.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -2, Upper: 0}) {
		t.Fatalf("bounds = %#v, want -2 To 0", bounds)
	}
	want := map[int64][2]int64{
		-2: {11, 12},
		-1: {21, 22},
		0:  {31, 32},
	}
	for index, pair := range want {
		item, err := got.ArrayAt([]int64{index})
		if err != nil {
			t.Fatal(err)
		}
		x, err := item.Field("X")
		if err != nil {
			t.Fatal(err)
		}
		y, err := item.Field("Y")
		if err != nil {
			t.Fatal(err)
		}
		xn, err := x.Int64()
		if err != nil {
			t.Fatal(err)
		}
		yn, err := y.Int64()
		if err != nil {
			t.Fatal(err)
		}
		if xn != pair[0] || yn != pair[1] {
			t.Fatalf("points(%d) = (%d,%d), want (%d,%d)", index, xn, yn, pair[0], pair[1])
		}
		actualIdentity, identityErr := item.UserDefinedTypeIdentity()
		if identityErr != nil || actualIdentity != identity {
			t.Fatalf("points(%d) identity = %q, %v; want %q", index, actualIdentity, identityErr, identity)
		}
	}
	if size := len(fs.files["dynamic-points.dat"].data); size != 40 {
		t.Fatalf("Random file size = %d, want 40", size)
	}
}



func TestInputFileTrailingCommaAtEOF(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["input-trailing-comma.txt"] = &memoryVBAStream{data: []byte("value,")}
	executeFileSource(t, ctx, "Open \"input-trailing-comma.txt\" For Input As #1")

	first, err := ctx.readInputFieldFileNumber(1, runtime.StringKind)
	if err != nil {
		t.Fatalf("read first field: %v", err)
	}
	if got, _ := first.Text(); got != "value" {
		t.Fatalf("first field = %q, want %q", got, "value")
	}

	empty, err := ctx.readInputFieldFileNumber(1, runtime.StringKind)
	if err != nil {
		t.Fatalf("read trailing empty field: %v", err)
	}
	if empty.Kind() != runtime.EmptyKind {
		t.Fatalf("trailing field kind = %s, want Empty", empty.Kind())
	}

	_, err = ctx.readInputFieldFileNumber(1, runtime.StringKind)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("read past trailing empty field error = %v, want EOF", err)
	}
}



func TestInputFileQuotedFieldRequiresRecordDelimiter(t *testing.T) {
	t.Run("rejects data after closing quote", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["input-quoted-junk.txt"] = &memoryVBAStream{data: []byte("\"value\"suffix,7")}
		executeFileSource(t, ctx, "Open \"input-quoted-junk.txt\" For Input As #1")
		if _, err := ctx.readInputFieldFileNumber(1, runtime.StringKind); err == nil {
			t.Fatal("quoted field followed by unseparated data should fail")
		}
	})

	t.Run("allows horizontal whitespace before delimiter", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["input-quoted-space.txt"] = &memoryVBAStream{data: []byte("\"value\"  ,7\n")}
		executeFileSource(t, ctx, "Open \"input-quoted-space.txt\" For Input As #1")
		first, err := ctx.readInputFieldFileNumber(1, runtime.StringKind)
		if err != nil {
			t.Fatalf("read quoted field: %v", err)
		}
		if got, _ := first.Text(); got != "value" {
			t.Fatalf("quoted field = %q, want value", got)
		}
		next, err := ctx.readInputFieldFileNumber(1, runtime.LongKind)
		if err != nil {
			t.Fatalf("read following field: %v", err)
		}
		if got, _ := next.Int64(); got != 7 {
			t.Fatalf("following field = %d, want 7", got)
		}
	})
}



func TestInputFileSpecialValueMarkers(t *testing.T) {
	tests := []struct {
		name string
		text string
		kind runtime.Kind
	}{
		{name: "Null", text: "#NULL#", kind: runtime.NullKind},
		{name: "True", text: "#TRUE#", kind: runtime.BooleanKind},
		{name: "False", text: "#FALSE#", kind: runtime.BooleanKind},
		{name: "Error", text: "#ERROR  5#", kind: runtime.ErrorKind},
		{name: "case insensitive error marker", text: "#error 5#", kind: runtime.ErrorKind},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			fs.files["input-special-marker.txt"] = &memoryVBAStream{data: []byte(tt.text)}
			executeFileSource(t, ctx, "Open \"input-special-marker.txt\" For Input As #1")
			got, err := ctx.readInputFieldFileNumber(1, runtime.EmptyKind)
			if err != nil {
				t.Fatalf("read marker: %v", err)
			}
			if got.Kind() != tt.kind {
				t.Fatalf("marker kind = %s, want %s", got.Kind(), tt.kind)
			}
			if tt.text == "#ERROR  5#" || tt.text == "#error 5#" {
				code, err := got.ErrorCode()
				if err != nil || code != 5 {
					t.Fatalf("Error code = %d, %v; want 5", code, err)
				}
			}
		})
	}
}

func TestInputFileRejectsMalformedErrorMarker(t *testing.T) {
	for _, input := range []string{"#ERROR x#", "#ERROR 5", "#ERROR 5##"} {
		t.Run(input, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			fs.files["input-bad-error-marker.txt"] = &memoryVBAStream{data: []byte(input)}
			executeFileSource(t, ctx, "Open \"input-bad-error-marker.txt\" For Input As #1")
			if _, err := ctx.readInputFieldFileNumber(1, runtime.EmptyKind); err == nil {
				t.Fatalf("malformed marker %q should fail", input)
			}
		})
	}
}



func TestWriteInputFieldRoundTripSpecialAndNumericValues(t *testing.T) {
	values := []struct {
		name string
		in   runtime.Variant
		want runtime.Kind
	}{
		{name: "Null", in: runtime.Null(), want: runtime.NullKind},
		{name: "True", in: runtime.Boolean(true), want: runtime.BooleanKind},
		{name: "False", in: runtime.Boolean(false), want: runtime.BooleanKind},
		{name: "Error", in: runtime.ErrorValue(11), want: runtime.ErrorKind},
		{name: "integer", in: runtime.Long(2147483647), want: runtime.LongKind},
		{name: "fractional number", in: runtime.Double(123.125), want: runtime.DoubleKind},
		{name: "exponent number", in: runtime.Double(1.25e+20), want: runtime.DoubleKind},
	}
	for _, tt := range values {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := encodeWriteField(tt.in)
			if err != nil {
				t.Fatalf("encode Write # field: %v", err)
			}
			decoded, err := decodeWriteRecord(encoded)
			if err != nil {
				t.Fatalf("decode Input # field %q: %v", encoded, err)
			}
			if len(decoded) != 1 || decoded[0].Kind() != tt.want {
				t.Fatalf("decoded %q = %#v, want one %s value", encoded, decoded, tt.want)
			}
			switch tt.want {
			case runtime.ErrorKind:
				got, err := decoded[0].ErrorCode()
				if err != nil || got != 11 {
					t.Fatalf("Error code = %d, %v; want 11", got, err)
				}
			case runtime.DoubleKind:
				got, err := decoded[0].Float64()
				want, _ := tt.in.Float64()
				if err != nil || got != want {
					t.Fatalf("numeric value = %v, %v; want %v", got, err, want)
				}
			case runtime.LongKind:
				got, err := decoded[0].Int64()
				if err != nil || got != 2147483647 {
					t.Fatalf("integer = %d, %v; want 2147483647", got, err)
				}
			}
		})
	}
}



func TestWriteInputDateFieldRoundTrip(t *testing.T) {
	values := []struct {
		name string
		time time.Time
	}{
		{name: "date only", time: time.Date(2024, 3, 5, 0, 0, 0, 0, time.UTC)},
		{name: "time only", time: time.Date(1899, 12, 30, 9, 8, 7, 0, time.UTC)},
		{name: "date and time", time: time.Date(2024, 3, 5, 9, 8, 7, 0, time.UTC)},
		{name: "OLE zero date", time: time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)},
	}
	for _, tt := range values {
		t.Run(tt.name, func(t *testing.T) {
			original := runtime.Date(tt.time)
			encoded, err := encodeWriteField(original)
			if err != nil {
				t.Fatalf("encode Date: %v", err)
			}
			decoded, err := decodeWriteRecord(encoded)
			if err != nil {
				t.Fatalf("decode Date field %q: %v", encoded, err)
			}
			if len(decoded) != 1 || decoded[0].Kind() != runtime.DateKind {
				t.Fatalf("decoded %q = %#v, want one Date value", encoded, decoded)
			}
			got, err := decoded[0].Time()
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(tt.time) {
				t.Fatalf("round-trip Date = %s, want %s", got.Format(time.RFC3339), tt.time.Format(time.RFC3339))
			}
		})
	}
}



func TestInputFileFloatingPointLexemes(t *testing.T) {
	tests := []struct {
		input string
		want  float64
	}{
		{input: "1e+3", want: 1000},
		{input: "-1.25E-2", want: -0.0125},
		{input: "+2E+4", want: 20000},
		{input: ".5", want: 0.5},
		{input: "5.", want: 5},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			fs.files["input-float.txt"] = &memoryVBAStream{data: []byte(tt.input)}
			executeFileSource(t, ctx, "Open \"input-float.txt\" For Input As #1")
			value, err := ctx.readInputFieldFileNumber(1, runtime.DoubleKind)
			if err != nil {
				t.Fatalf("read %q: %v", tt.input, err)
			}
			if value.Kind() != runtime.DoubleKind {
				t.Fatalf("read %q = %s, want Double", tt.input, value.Kind())
			}
			got, err := value.Float64()
			if err != nil || got != tt.want {
				t.Fatalf("read %q = %v, %v; want %v", tt.input, got, err, tt.want)
			}
		})
	}
}

func TestInputFileRejectsMalformedFloatingPointLexemes(t *testing.T) {
	for _, input := range []string{"1e", "1e+", "1.2.3", "--1", "+-2"} {
		t.Run(input, func(t *testing.T) {
			if _, err := decodeWriteRecord(input); err == nil {
				t.Fatalf("malformed numeric field %q should fail", input)
			}
		})
	}
}


func TestInputFileRejectsMalformedNumericFieldsForNumericTargets(t *testing.T) {
	for _, input := range []string{"1e", "1e+", "1.2.3", "--1", "+-2", "1e309", "1 2"} {
		t.Run(input, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			fs.files["invalid-number.txt"] = &memoryVBAStream{data: []byte(input)}
			executeFileSource(t, ctx, "Open \"invalid-number.txt\" For Input As #1")
			if _, err := ctx.readInputFieldFileNumber(1, runtime.DoubleKind); err == nil {
				t.Fatalf("reading malformed numeric field %q into Double should fail", input)
			}
		})
	}
}


func TestInputFileNumericFieldAllowsTrailingWhitespace(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["number-space.txt"] = &memoryVBAStream{data: []byte("1.25  ,")}
	executeFileSource(t, ctx, "Open \"number-space.txt\" For Input As #1")
	value, err := ctx.readInputFieldFileNumber(1, runtime.DoubleKind)
	if err != nil {
		t.Fatalf("read numeric field with trailing whitespace: %v", err)
	}
	got, err := value.Float64()
	if err != nil || got != 1.25 {
		t.Fatalf("read value = %v, %v; want 1.25", got, err)
	}
}


func TestInputFileDateFieldRequiresRecordDelimiter(t *testing.T) {
	for _, input := range []string{"#2024-03-05#suffix", "#2024-03-05#17"} {
		t.Run(input, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			fs.files["invalid-date-boundary.txt"] = &memoryVBAStream{data: []byte(input)}
			executeFileSource(t, ctx, "Open \"invalid-date-boundary.txt\" For Input As #1")
			if _, err := ctx.readInputFieldFileNumber(1, runtime.DateKind); err == nil {
				t.Fatalf("Date field %q without a record delimiter should fail", input)
			}
		})
	}
}

func TestVBAFileRandomStringLengthPrefixBoundary(t *testing.T) {
	maximum := strings.Repeat("x", maxVBAFileStringLength)
	encoded, err := encodeVBAFileString(runtime.String(maximum), true)
	if err != nil {
		t.Fatalf("encode maximum supported Random string: %v", err)
	}
	if got := binary.LittleEndian.Uint16(encoded[:2]); got != maxVBAFileStringLength {
		t.Fatalf("Random string length prefix = %d, want %d", got, maxVBAFileStringLength)
	}
	decoded, err := decodeVBAFileString(runtime.String(""), encoded, true)
	if err != nil {
		t.Fatalf("decode maximum supported Random string: %v", err)
	}
	if got, _ := decoded.Text(); got != maximum {
		t.Fatalf("decoded maximum Random string length = %d, want %d", len(got), len(maximum))
	}
}


// TestRandomGetDynamicVariantArrayMalformedElementPreservesDestination verifies
// that Get does not publish a successfully decoded prefix when a later
// recognized Variant element has an invalid payload. Random Get consumes the
// complete fixed-length record while leaving the destination array unchanged.
func TestRandomGetDynamicVariantArrayMalformedElementPreservesDestination(t *testing.T) {
	ctx, fs := newFileIOContext()
	// Rank 1, two elements, lower bound -1; element 0 is a valid Long(1234),
	// element 1 has a recognized Boolean descriptor but an invalid payload.
	wire := []byte{
		1, 0, 2, 0, 0, 0, 0xff, 0xff, 0xff, 0xff,
		3, 0, 0xd2, 0x04, 0, 0,
		0x11, 0, 1, 0,
	}
	const recordLength = 20
	fs.files["random-variant-array-malformed.dat"] = &memoryVBAStream{data: wire}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(-1 To 0)
values(-1) = "keep-a"
values(0) = 77
Open "random-variant-array-malformed.dat" For Random Access Read As #136 Len = 20`)

	before, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	tokens, lexDiagnostics := lexer.New("Get #136, 1, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Get accepted malformed recognized Variant array element payload")
	}

	after, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range []int64{-1, 0} {
		want, getErr := before.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		got, getErr := after.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		equal, equalErr := got.Equal(want)
		if equalErr != nil || !equal {
			t.Fatalf("values(%d) changed to %v; want %v (equal=%v, err=%v)", index, got, want, equal, equalErr)
		}
	}
	bounds, err := after.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
		t.Fatalf("array bounds after failed Get = %#v, want -1 To 0", bounds)
	}
	position, err := ctx.openFiles[136].stream.Seek(0, io.SeekCurrent)
	if err != nil || position != int64(recordLength) {
		t.Fatalf("stream position after malformed Random Get = %d, %v; want %d", position, err, recordLength)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}


// TestRandomGetMultidimensionalVariantArrayMalformedElementPreservesDestination
// verifies failed Random Get does not publish earlier decoded elements of a
// multidimensional dynamic Variant array.
func TestRandomGetMultidimensionalVariantArrayMalformedElementPreservesDestination(t *testing.T) {
	ctx, fs := newFileIOContext()
	wire := []byte{
		2, 0, // rank
		2, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, // first dimension: 2 elements, lower bound -1
		2, 0, 0, 0, 2, 0, 0, 0, // second dimension: 2 elements, lower bound 2
		3, 0, 123, 0, 0, 0, // values(-1, 2): Long(123)
		0x11, 0, 0xff, 0xff, // values(-1, 3): Boolean(True)
		3, 0, 0xc8, 0x01, 0, 0, // values(0, 2): Long(456)
		0x11, 0, 1, 0, // values(0, 3): malformed Boolean
	}
	const recordLength = 38
	fs.files["random-multidimensional-variant-array-malformed.dat"] = &memoryVBAStream{data: wire}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(-1 To 0, 2 To 3)
values(-1, 2) = "keep-a"
values(-1, 3) = "keep-b"
values(0, 2) = "keep-c"
values(0, 3) = "keep-d"
Open "random-multidimensional-variant-array-malformed.dat" For Random Access Read As #139 Len = 38`)

	tokens, lexDiagnostics := lexer.New("Get #139, 1, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Random Get accepted malformed Variant element in multidimensional array")
	}

	array, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		indices []int64
		want    string
	}{
		{[]int64{-1, 2}, "keep-a"},
		{[]int64{-1, 3}, "keep-b"},
		{[]int64{0, 2}, "keep-c"},
		{[]int64{0, 3}, "keep-d"},
	}
	for _, check := range checks {
		got, getErr := array.ArrayAt(check.indices)
		if getErr != nil {
			t.Fatalf("read values%v: %v", check.indices, getErr)
		}
		text, textErr := got.Text()
		if textErr != nil || text != check.want {
			t.Fatalf("values%v = %v, %v; want %q", check.indices, got, textErr, check.want)
		}
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 3}}
	if len(bounds) != len(wantBounds) {
		t.Fatalf("array rank after failed Get = %d, want %d", len(bounds), len(wantBounds))
	}
	for i := range bounds {
		if bounds[i] != wantBounds[i] {
			t.Fatalf("array bounds after failed Get = %#v, want %#v", bounds, wantBounds)
		}
	}
	position, err := ctx.openFiles[139].stream.Seek(0, io.SeekCurrent)
	if err != nil || position != int64(recordLength) {
		t.Fatalf("stream position after malformed multidimensional Random Get = %d, %v; want %d", position, err, recordLength)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}

// TestRandomGetPutDynamicVariantArrayRoundTripFromSource verifies that a
// resizable Variant array writes its rank/bounds descriptor followed by an
// independent type descriptor and payload for each heterogeneous element.
func TestRandomGetPutDynamicVariantArrayRoundTripFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["dynamic-variant-array.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(-1 To 1)
values(-1) = 123456
values(0) = "vba"
values(1) = True`)
	executeFileSource(t, ctx, `Open "dynamic-variant-array.dat" For Random As #23 Len = 27
Put #23, 1, values
Erase values
Get #23, 1, values
Close #23`)

	data := fs.files["dynamic-variant-array.dat"].data
	if len(data) != 27 {
		t.Fatalf("Random Variant array record length = %d, want 27", len(data))
	}
	wantPrefix := []byte{
		1, 0, // rank
		3, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, // count 3, lower bound -1
		3, 0, 0x40, 0xe2, 0x01, 0x00, // Variant Long(123456)
		8, 0, 3, 0, 'v', 'b', 'a', // Variant String("vba")
		0x11, 0, 0xff, 0xff, // Variant Boolean(True)
	}
	if string(data) != string(wantPrefix) {
		t.Fatalf("Random Variant array bytes = %x, want %x", data, wantPrefix)
	}

	array, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 1}) {
		t.Fatalf("Variant array bounds = %#v, want -1 To 1", bounds)
	}
	checks := []struct {
		index int64
		want  runtime.Variant
	}{
		{index: -1, want: runtime.Long(123456)},
		{index: 0, want: runtime.String("vba")},
		{index: 1, want: runtime.Boolean(true)},
	}
	for _, check := range checks {
		got, err := array.ArrayAt([]int64{check.index})
		if err != nil {
			t.Fatalf("read values(%d): %v", check.index, err)
		}
		if equal, _ := got.Equal(check.want); !equal {
			t.Errorf("values(%d) = %v (%s), want %v (%s)", check.index, got, got.Kind(), check.want, check.want.Kind())
		}
	}
}


// TestBinaryPutDynamicVariantArrayOmitsArrayDescriptorButKeepsElementDescriptors
// verifies the distinct Binary layout: no dynamic-array bounds descriptor,
// but one Variant subtype descriptor per element.
func TestBinaryPutDynamicVariantArrayOmitsArrayDescriptorButKeepsElementDescriptors(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["binary-dynamic-variant-array.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(-1 To 1)
values(-1) = 123456
values(0) = "vba"
values(1) = True
Open "binary-dynamic-variant-array.dat" For Binary Access Write As #24
Put #24,, values
Close #24`)

	want := []byte{
		3, 0, 0x40, 0xe2, 0x01, 0x00, // Variant Long(123456)
		8, 0, 'v', 'b', 'a', // Variant String: no Binary length prefix
		0x11, 0, 0xff, 0xff, // Variant Boolean(True)
	}
	if got := fs.files["binary-dynamic-variant-array.dat"].data; string(got) != string(want) {
		t.Fatalf("Binary Variant array bytes = %x, want %x", got, want)
	}
}


// TestBinaryGetPutDynamicVariantArrayRoundTripFromSource verifies that Binary
// Get uses the allocated destination bounds, reads one descriptor per element,
// and uses the destination String length because Binary strings are unprefixed.
func TestBinaryGetPutDynamicVariantArrayRoundTripFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["binary-dynamic-variant-array-roundtrip.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(-1 To 1)
values(-1) = 123456
values(0) = "vba"
values(1) = True
Open "binary-dynamic-variant-array-roundtrip.dat" For Binary Access Write As #25
Put #25,, values
Close #25`)
	executeFileSource(t, ctx, `values(-1) = 0
values(0) = "xxx"
values(1) = False
Open "binary-dynamic-variant-array-roundtrip.dat" For Binary Access Read As #25
Get #25,, values
Close #25`)

	array, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 1}) {
		t.Fatalf("Binary Variant array bounds = %#v, want -1 To 1", bounds)
	}
	checks := []struct {
		index int64
		want  runtime.Variant
	}{
		{index: -1, want: runtime.Long(123456)},
		{index: 0, want: runtime.String("vba")},
		{index: 1, want: runtime.Boolean(true)},
	}
	for _, check := range checks {
		got, err := array.ArrayAt([]int64{check.index})
		if err != nil {
			t.Fatalf("read values(%d): %v", check.index, err)
		}
		if equal, _ := got.Equal(check.want); !equal {
			t.Errorf("values(%d) = %v (%s), want %v (%s)", check.index, got, got.Kind(), check.want, check.want.Kind())
		}
	}
}


// TestBinaryGetDynamicVariantArrayMalformedElementPreservesDestination verifies
// that Binary Get stages every decoded Variant array element before publishing
// any value to the caller's existing array.
func TestBinaryGetDynamicVariantArrayMalformedElementPreservesDestination(t *testing.T) {
	ctx, fs := newFileIOContext()
	// A valid Long(1234) is followed by a recognized Boolean descriptor with
	// an invalid payload. Binary has no array bounds header.
	wire := []byte{3, 0, 0xd2, 0x04, 0, 0, 0x11, 0, 1, 0}
	const consumedLength = 10
	fs.files["binary-variant-array-malformed.dat"] = &memoryVBAStream{data: wire}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(-1 To 0)
values(-1) = "keep-a"
values(0) = 77
Open "binary-variant-array-malformed.dat" For Binary Access Read As #137
Seek #137, 1`)

	before, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	tokens, lexDiagnostics := lexer.New("Get #137,, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Get accepted malformed recognized Variant array element payload")
	}

	after, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range []int64{-1, 0} {
		want, getErr := before.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		got, getErr := after.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		equal, equalErr := got.Equal(want)
		if equalErr != nil || !equal {
			t.Fatalf("values(%d) changed to %v; want %v (equal=%v, err=%v)", index, got, want, equal, equalErr)
		}
	}
	bounds, err := after.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
		t.Fatalf("array bounds after failed Get = %#v, want -1 To 0", bounds)
	}
	position, err := ctx.openFiles[137].stream.Seek(0, io.SeekCurrent)
	if err != nil || position != consumedLength {
		t.Fatalf("stream position after malformed Binary Get = %d, %v; want %d", position, err, consumedLength)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}


// TestBinaryGetMultidimensionalVariantArrayMalformedElementPreservesDestination
// verifies that a malformed element in the final row does not publish values
// decoded from earlier elements of a multidimensional Variant array.
func TestBinaryGetMultidimensionalVariantArrayMalformedElementPreservesDestination(t *testing.T) {
	ctx, fs := newFileIOContext()
	wire := []byte{
		3, 0, 123, 0, 0, 0, // values(-1, 2): Long(123)
		0x11, 0, 0xff, 0xff, // values(-1, 3): Boolean(True)
		3, 0, 0xc8, 0x01, 0, 0, // values(0, 2): Long(456)
		0x11, 0, 1, 0, // values(0, 3): malformed Boolean
	}
	const consumedLength = 20
	fs.files["binary-multidimensional-variant-array-malformed.dat"] = &memoryVBAStream{data: wire}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(-1 To 0, 2 To 3)
values(-1, 2) = "keep-a"
values(-1, 3) = "keep-b"
values(0, 2) = "keep-c"
values(0, 3) = "keep-d"
Open "binary-multidimensional-variant-array-malformed.dat" For Binary Access Read As #138
Seek #138, 1`)

	tokens, lexDiagnostics := lexer.New("Get #138,, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Get accepted malformed Variant element in multidimensional array")
	}

	array, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		indices []int64
		want    string
	}{
		{[]int64{-1, 2}, "keep-a"},
		{[]int64{-1, 3}, "keep-b"},
		{[]int64{0, 2}, "keep-c"},
		{[]int64{0, 3}, "keep-d"},
	}
	for _, check := range checks {
		got, getErr := array.ArrayAt(check.indices)
		if getErr != nil {
			t.Fatalf("read values%v: %v", check.indices, getErr)
		}
		text, textErr := got.Text()
		if textErr != nil || text != check.want {
			t.Fatalf("values%v = %v, %v; want %q", check.indices, got, textErr, check.want)
		}
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 3}}
	if len(bounds) != len(wantBounds) {
		t.Fatalf("array rank after failed Get = %d, want %d", len(bounds), len(wantBounds))
	}
	for i := range bounds {
		if bounds[i] != wantBounds[i] {
			t.Fatalf("array bounds after failed Get = %#v, want %#v", bounds, wantBounds)
		}
	}
	position, err := ctx.openFiles[138].stream.Seek(0, io.SeekCurrent)
	if err != nil || position != consumedLength {
		t.Fatalf("stream position after malformed multidimensional Binary Get = %d, %v; want %d", position, err, consumedLength)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}


func TestBinaryGetDynamicVariantArrayRejectsUndecodableElementLayouts(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		setup string
		want string
	}{
		{
			name: "unknown element descriptor",
			data: []byte{0xff, 0x7f},
			setup: `Dim values() As Variant
ReDim values(0 To 0)`,
			want: "unknown Variant array element 0 descriptor",
		},
		{
			name: "String element without destination width",
			data: []byte{8, 0, 'v', 'b', 'a'},
			setup: `Dim values() As Variant
ReDim values(0 To 0)`,
			want: "requires a pre-sized String destination",
		},
		{
			name: "truncated numeric payload",
			data: []byte{3, 0, 0x40},
			setup: `Dim values() As Variant
ReDim values(0 To 0)`,
			want: "Variant array element 0 payload",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			fs.files["binary-variant-array-invalid.dat"] = &memoryVBAStream{data: append([]byte(nil), test.data...)}
			source := test.setup + `
Open "binary-variant-array-invalid.dat" For Binary Access Read As #26
Get #26,, values`
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 {
				t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
			}
			err := ctx.Execute(statements)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Get error = %v, want containing %q", err, test.want)
			}
			_ = ctx.CloseAllFiles()
		})
	}
}


func TestBinaryGetPutMultidimensionalDynamicVariantArrayFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["binary-multidimensional-variant-array.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(-1 To 0, 2 To 3)
values(-1, 2) = 123
values(-1, 3) = True
values(0, 2) = "xy"
values(0, 3) = 456
Open "binary-multidimensional-variant-array.dat" For Binary Access Write As #27
Put #27,, values
Close #27`)
	executeFileSource(t, ctx, `values(-1, 2) = 0
values(-1, 3) = False
values(0, 2) = "zz"
values(0, 3) = 0
Open "binary-multidimensional-variant-array.dat" For Binary Access Read As #27
Get #27,, values
Close #27`)

	array, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 3}}
	if len(bounds) != len(wantBounds) {
		t.Fatalf("Binary Variant array rank = %d, want %d", len(bounds), len(wantBounds))
	}
	for i := range bounds {
		if bounds[i] != wantBounds[i] {
			t.Fatalf("Binary Variant array bounds = %#v, want %#v", bounds, wantBounds)
		}
	}
	checks := []struct {
		indices []int64
		want runtime.Variant
	}{
		{[]int64{-1, 2}, runtime.Long(123)},
		{[]int64{-1, 3}, runtime.Boolean(true)},
		{[]int64{0, 2}, runtime.String("xy")},
		{[]int64{0, 3}, runtime.Long(456)},
	}
	for _, check := range checks {
		got, err := array.ArrayAt(check.indices)
		if err != nil {
			t.Fatalf("read values%v: %v", check.indices, err)
		}
		if equal, _ := got.Equal(check.want); !equal {
			t.Errorf("values%v = %v (%s), want %v (%s)", check.indices, got, got.Kind(), check.want, check.want.Kind())
		}
	}
}


// TestRandomGetPutMultidimensionalDynamicVariantArrayFromSource exercises Random-mode Put/Get of a heterogeneous Variant array
// with multiple dimensions and non-zero/negative lower bounds.
func TestRandomGetPutMultidimensionalDynamicVariantArrayFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["random-multidimensional-variant-array.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(-1 To 0, 2 To 3)
values(-1, 2) = 123
values(-1, 3) = True
values(0, 2) = "xy"
values(0, 3) = 456
Open "random-multidimensional-variant-array.dat" For Random As #140 Len = 48
Put #140, 1, values
Close #140`)
	data := fs.files["random-multidimensional-variant-array.dat"].data
	if len(data) != 48 {
		t.Fatalf("Random multidimensional Variant record length = %d, want 48", len(data))
	}
	wantPrefix := []byte{
		2, 0, // rank 2
		2, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, // dimension 1: count 2, lower -1
		2, 0, 0, 0, 2, 0, 0, 0, // dimension 2: count 2, lower 2
		3, 0, 123, 0, 0, 0, // Long(123)
		0x11, 0, 0xff, 0xff, // Boolean(True)
		8, 0, 2, 0, 'x', 'y', // String("xy")
		3, 0, 0xc8, 0x01, 0, 0, // Long(456)
	}
	if !bytes.Equal(data[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("Random multidimensional Variant record prefix = %x, want %x", data[:len(wantPrefix)], wantPrefix)
	}
	executeFileSource(t, ctx, `Erase values
Open "random-multidimensional-variant-array.dat" For Random As #140 Len = 48
Get #140, 1, values
Close #140`)
	array, err := ctx.Variables.Get("values")
	if err != nil { t.Fatal(err) }
	bounds, err := array.ArrayBounds()
	if err != nil { t.Fatal(err) }
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 3}}
	if len(bounds) != len(wantBounds) { t.Fatalf("Random Variant array rank = %d, want %d", len(bounds), len(wantBounds)) }
	for i := range bounds {
		if bounds[i] != wantBounds[i] { t.Fatalf("Random Variant array bounds = %#v, want %#v", bounds, wantBounds) }
	}
	checks := []struct { indices []int64; want runtime.Variant }{
		{[]int64{-1, 2}, runtime.Long(123)},
		{[]int64{-1, 3}, runtime.Boolean(true)},
		{[]int64{0, 2}, runtime.String("xy")},
		{[]int64{0, 3}, runtime.Long(456)},
	}
	for _, check := range checks {
		got, getErr := array.ArrayAt(check.indices)
		if getErr != nil { t.Fatalf("read values%v: %v", check.indices, getErr) }
		equal, equalErr := got.Equal(check.want)
		if equalErr != nil || !equal { t.Errorf("values%v = %v (%s), want %v (%s), equal=%v err=%v", check.indices, got, got.Kind(), check.want, check.want.Kind(), equal, equalErr) }
	}
}


func TestBinaryGetPutFixedVariantArrayFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["binary-fixed-variant-array.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, `Dim values(0 To 1) As Variant
values(0) = 789
values(1) = "ok"
Open "binary-fixed-variant-array.dat" For Binary Access Write As #28
Put #28,, values
Close #28`)
	want := []byte{3, 0, 0x15, 0x03, 0x00, 0x00, 8, 0, 'o', 'k'}
	if got := fs.files["binary-fixed-variant-array.dat"].data; string(got) != string(want) {
		t.Fatalf("fixed Variant array bytes = %x, want %x", got, want)
	}
	executeFileSource(t, ctx, `values(0) = 0
values(1) = "zz"
Open "binary-fixed-variant-array.dat" For Binary Access Read As #28
Get #28,, values
Close #28`)
	array, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		index int64
		want runtime.Variant
	}{
		{0, runtime.Long(789)},
		{1, runtime.String("ok")},
	} {
		got, err := array.ArrayAt([]int64{check.index})
		if err != nil {
			t.Fatal(err)
		}
		if equal, _ := got.Equal(check.want); !equal {
			t.Errorf("values(%d) = %v (%s), want %v (%s)", check.index, got, got.Kind(), check.want, check.want.Kind())
		}
	}
}


func TestRandomGetPutFixedVariantArrayRoundTripFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["random-fixed-variant-array.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, `Dim values(0 To 1) As Variant
values(0) = 789
values(1) = "ok"
Open "random-fixed-variant-array.dat" For Random As #29 Len = 16
Put #29, 1, values
Close #29`)
	want := []byte{3, 0, 0x15, 0x03, 0x00, 0x00, 8, 0, 2, 0, 'o', 'k'}
	gotRecord := fs.files["random-fixed-variant-array.dat"].data
	if len(gotRecord) != 16 || string(gotRecord[:len(want)]) != string(want) {
		t.Fatalf("Random fixed Variant array record = %x, want prefix %x and 4 bytes padding", gotRecord, want)
	}
	executeFileSource(t, ctx, `values(0) = 0
values(1) = "zz"
Open "random-fixed-variant-array.dat" For Random As #29 Len = 16
Get #29, 1, values
Close #29`)
	array, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		index int64
		want runtime.Variant
	}{
		{0, runtime.Long(789)},
		{1, runtime.String("ok")},
	} {
		got, err := array.ArrayAt([]int64{check.index})
		if err != nil {
			t.Fatal(err)
		}
		if equal, _ := got.Equal(check.want); !equal {
			t.Errorf("values(%d) = %v (%s), want %v (%s)", check.index, got, got.Kind(), check.want, check.want.Kind())
		}
	}
}


func TestPutGetRandomStringUsesEvaluationContextANSIFileCodec(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.SetFileTextCodec(testPaddedANSIFileTextCodec{}); err != nil {
		t.Fatalf("SetFileTextCodec: %v", err)
	}
	fs.files["ansi-random.dat"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Dim payload As String\nOpen \"ansi-random.dat\" For Random As #48 Len = 8\npayload = \"café\"\nPut #48, 1, payload\npayload = \"\"\nGet #48, 1, payload\nClose #48")
	if got, want := fs.files["ansi-random.dat"].data[:6], []byte{4, 0, 'c', 'a', 'f', 0xe9}; !bytes.Equal(got, want) {
		t.Fatalf("Random ANSI record prefix = %x, want %x", got, want)
	}
	value, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "café" {
		t.Fatalf("Random ANSI round-trip = %q, want café", got)
	}
}


func TestPutGetRandomUDTUsesEvaluationContextANSIFileCodec(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.SetFileTextCodec(testPaddedANSIFileTextCodec{}); err != nil {
		t.Fatalf("SetFileTextCodec: %v", err)
	}
	fs.files["ansi-udt.dat"] = &memoryVBAStream{}
	layout, err := NewVBAUDTLayout("LocalizedRecord", []VBAUDTFieldLayout{
		{Name: "Name", Kind: runtime.StringKind, Offset: 0, Size: 5, Encoding: "ANSI"},
		{Name: "Age", Kind: runtime.IntegerKind, Offset: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	record := runtime.UserDefinedValue("LocalizedRecord", map[string]runtime.Variant{
		"Name": runtime.String("café"), "Age": runtime.Integer(31),
	})
	if err := ctx.Variables.Declare("record", record, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"ansi-udt.dat\" For Random As #49 Len = 12\nPut #49, 1, record\nrecord.Name = \"\"\nrecord.Age = 0\nGet #49, 1, record\nClose #49")
	if got, want := fs.files["ansi-udt.dat"].data[:5], []byte{'c', 'a', 'f', 0xe9, ' '}; !bytes.Equal(got, want) {
		t.Fatalf("Random UDT fixed String bytes = %x, want %x", got, want)
	}
	got, err := ctx.Variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	name, _ := got.Field("Name")
	if text, _ := name.Text(); text != "café " {
		t.Fatalf("Random UDT Name = %q, want %q", text, "café ")
	}
	age, _ := got.Field("Age")
	if value, _ := age.Int64(); value != 31 {
		t.Fatalf("Random UDT Age = %d, want 31", value)
	}
}


func TestPutGetBinaryStringArrayUsesEvaluationContextANSIFileCodec(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.SetFileTextCodec(testPaddedANSIFileTextCodec{}); err != nil {
		t.Fatalf("SetFileTextCodec: %v", err)
	}
	fs.files["ansi-array.bin"] = &memoryVBAStream{}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	values, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	_ = values.SetArrayAt([]int64{-1}, runtime.String("café"))
	_ = values.SetArrayAt([]int64{0}, runtime.String("A"))
	if err := ctx.Variables.Declare("values", values, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"ansi-array.bin\" For Binary Access Read Write As #50\nPut #50,, values\nvalues(-1) = \"????\"\nvalues(0) = \"A\"\nSeek #50, 1\nGet #50,, values\nClose #50")
	if got, want := fs.files["ansi-array.bin"].data, []byte{'c', 'a', 'f', 0xe9, 'A'}; !bytes.Equal(got, want) {
		t.Fatalf("Binary ANSI String array bytes = %x, want %x", got, want)
	}
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ index int64; want string }{{-1, "café"}, {0, "A"}} {
		value, getErr := got.ArrayAt([]int64{item.index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if text, _ := value.Text(); text != item.want {
			t.Errorf("values(%d) = %q, want %q", item.index, text, item.want)
		}
	}
}


func TestPutGetBinaryStringUsesEvaluationContextANSIFileCodec(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.SetFileTextCodec(VBAWindows1252FileTextCodec{}); err != nil {
		t.Fatalf("SetFileTextCodec: %v", err)
	}
	fs.files["ansi-binary.bin"] = &memoryVBAStream{}
	executeFileSource(t, ctx, "Dim payload As String\nOpen \"ansi-binary.bin\" For Binary Access Read Write As #51\npayload = \"€ café\"\nPut #51,, payload\npayload = \"xxxxxx\"\nSeek #51, 1\nGet #51,, payload\nClose #51")
	want := []byte{0x80, ' ', 'c', 'a', 'f', 0xe9}
	if got := fs.files["ansi-binary.bin"].data; !bytes.Equal(got, want) {
		t.Fatalf("Binary ANSI String bytes = %x, want %x", got, want)
	}
	value, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "€ café" {
		t.Fatalf("Binary ANSI String round-trip = %q, want %q", got, "€ café")
	}
}


func TestPutGetVariantStringUsesEvaluationContextANSIFileCodec(t *testing.T) {
	t.Run("Random descriptor carries byte length", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.SetFileTextCodec(VBAWindows1252FileTextCodec{}); err != nil {
			t.Fatal(err)
		}
		fs.files["ansi-variant-random.dat"] = &memoryVBAStream{}
		executeFileSource(t, ctx, "Dim value As Variant\nvalue = \"€ café\"\nOpen \"ansi-variant-random.dat\" For Random As #52 Len = 12\nPut #52, 1, value\nvalue = Empty\nGet #52, 1, value\nClose #52")
		want := []byte{0x08, 0x00, 0x06, 0x00, 0x80, ' ', 'c', 'a', 'f', 0xe9}
		if got := fs.files["ansi-variant-random.dat"].data[:len(want)]; !bytes.Equal(got, want) {
			t.Fatalf("Random Variant ANSI bytes = %x, want %x", got, want)
		}
		value, err := ctx.Variables.Get("value")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Text(); got != "€ café" {
			t.Fatalf("Random Variant ANSI round-trip = %q", got)
		}
	})
	t.Run("Binary uses pre-sized destination", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.SetFileTextCodec(VBAWindows1252FileTextCodec{}); err != nil {
			t.Fatal(err)
		}
		fs.files["ansi-variant-binary.bin"] = &memoryVBAStream{}
		executeFileSource(t, ctx, "Dim value As Variant\nvalue = \"€ café\"\nOpen \"ansi-variant-binary.bin\" For Binary Access Read Write As #53\nPut #53,, value\nvalue = \"xxxxxx\"\nSeek #53, 1\nGet #53,, value\nClose #53")
		want := []byte{0x08, 0x00, 0x80, ' ', 'c', 'a', 'f', 0xe9}
		if got := fs.files["ansi-variant-binary.bin"].data; !bytes.Equal(got, want) {
			t.Fatalf("Binary Variant ANSI bytes = %x, want %x", got, want)
		}
		value, err := ctx.Variables.Get("value")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Text(); got != "€ café" {
			t.Fatalf("Binary Variant ANSI round-trip = %q", got)
		}
	})
}


func TestPutGetFixedUDTArrayUsesEvaluationContextANSIFileCodec(t *testing.T) {
	for _, mode := range []string{"Binary", "Random"} {
		t.Run(mode, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			if err := ctx.SetFileTextCodec(VBAWindows1252FileTextCodec{}); err != nil {
				t.Fatal(err)
			}
			path := "ansi-fixed-points.bin"
			open := fmt.Sprintf("Open %q For Binary Access Read Write As #54", path)
			putGet := "Put #54,, points\npoints(1).Name = \"\"\npoints(2).Name = \"\"\nSeek #54, 1\nGet #54,, points\nClose #54"
			if mode == "Random" {
				path = "ansi-fixed-points.dat"
				open = fmt.Sprintf("Open %q For Random As #54 Len = 20", path)
				putGet = "Put #54, 1, points\npoints(1).Name = \"\"\npoints(2).Name = \"\"\nGet #54, 1, points\nClose #54"
			}
			fs.files[path] = &memoryVBAStream{}
			layout, err := NewVBAUDTLayout("LocalizedPoint", []VBAUDTFieldLayout{
				{Name: "Name", Kind: runtime.StringKind, Offset: 0, Size: 4, Encoding: "ANSI"},
				{Name: "X", Kind: runtime.LongKind, Offset: 4},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
				t.Fatal(err)
			}
			defaultPoint := runtime.UserDefinedValue("LocalizedPoint", map[string]runtime.Variant{
				"Name": runtime.String(""), "X": runtime.Long(0),
			})
			points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, defaultPoint)
			if err != nil {
				t.Fatal(err)
			}
			for index, item := range []struct {
				name string
				x    int32
			}{{"café", 11}, {"€", 22}} {
				point := runtime.UserDefinedValue("LocalizedPoint", map[string]runtime.Variant{
					"Name": runtime.String(item.name), "X": runtime.Long(item.x),
				})
				if err := points.SetArrayAt([]int64{int64(index + 1)}, point); err != nil {
					t.Fatal(err)
				}
			}
			if err := ctx.Variables.Declare("points", points, false); err != nil {
				t.Fatal(err)
			}
			cell, err := ctx.findVisibleVariable("points")
			if err != nil {
				t.Fatal(err)
			}
			cell.arrayDeclared = true
			cell.arrayFixed = true
			cell.arrayElementDefault = defaultPoint

			executeFileSource(t, ctx, open+"\n"+putGet)
			wantPrefix := []byte{'c', 'a', 'f', 0xe9, 11, 0, 0, 0, 0x80, ' ', ' ', ' ', 22, 0, 0, 0}
			if got := fs.files[path].data[:len(wantPrefix)]; !bytes.Equal(got, wantPrefix) {
				t.Fatalf("%s UDT array bytes = %x, want %x", mode, got, wantPrefix)
			}
			got, err := ctx.Variables.Get("points")
			if err != nil {
				t.Fatal(err)
			}
			for index, want := range []struct {
				name string
				x    int64
			}{{"café", 11}, {"€   ", 22}} {
				point, getErr := got.ArrayAt([]int64{int64(index + 1)})
				if getErr != nil {
					t.Fatal(getErr)
				}
				name, _ := point.Field("Name")
				x, _ := point.Field("X")
				nameText, _ := name.Text()
				xValue, _ := x.Int64()
				if nameText != want.name || xValue != want.x {
					t.Errorf("points(%d) = (%q, %d), want (%q, %d)", index+1, nameText, xValue, want.name, want.x)
				}
			}
		})
	}
}

func TestPutGetDynamicUDTArrayUsesEvaluationContextANSIFileCodec(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.SetFileTextCodec(VBAWindows1252FileTextCodec{}); err != nil {
		t.Fatal(err)
	}
	fs.files["ansi-dynamic-points.dat"] = &memoryVBAStream{}
	layout, err := NewVBAUDTLayout("LocalizedPoint", []VBAUDTFieldLayout{
		{Name: "Name", Kind: runtime.StringKind, Offset: 0, Size: 4, Encoding: "ANSI"},
		{Name: "X", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	defaultPoint := runtime.UserDefinedValue("LocalizedPoint", map[string]runtime.Variant{
		"Name": runtime.String(""), "X": runtime.Long(0),
	})
	points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, defaultPoint)
	if err != nil {
		t.Fatal(err)
	}
	for index, item := range []struct {
		name string
		x    int32
	}{{"café", 31}, {"€", 42}} {
		point := runtime.UserDefinedValue("LocalizedPoint", map[string]runtime.Variant{
			"Name": runtime.String(item.name), "X": runtime.Long(item.x),
		})
		if err := points.SetArrayAt([]int64{int64(index - 1)}, point); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Variables.Declare("points", points, false); err != nil {
		t.Fatal(err)
	}
	cell, err := ctx.findVisibleVariable("points")
	if err != nil {
		t.Fatal(err)
	}
	cell.arrayDeclared = true
	cell.arrayFixed = false
	cell.arrayElementDefault = defaultPoint

	executeFileSource(t, ctx, "Open \"ansi-dynamic-points.dat\" For Random As #55 Len = 32\nPut #55, 1, points")
	wantPrefix := []byte{1, 0, 2, 0, 0, 0, 0xff, 0xff, 0xff, 0xff,
		'c', 'a', 'f', 0xe9, 31, 0, 0, 0, 0x80, ' ', ' ', ' ', 42, 0, 0, 0}
	if got := fs.files["ansi-dynamic-points.dat"].data[:len(wantPrefix)]; !bytes.Equal(got, wantPrefix) {
		t.Fatalf("Random dynamic UDT array bytes = %x, want %x", got, wantPrefix)
	}
	if err := ctx.assign("points", runtime.UnallocatedArrayWithDefault(defaultPoint), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Get #55, 1, points\nClose #55")
	got, err := ctx.Variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := got.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
		t.Fatalf("dynamic UDT array bounds = %#v, want -1 To 0", bounds)
	}
	for index, want := range []struct {
		name string
		x    int64
	}{{"café", 31}, {"€   ", 42}} {
		point, getErr := got.ArrayAt([]int64{int64(index - 1)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		name, _ := point.Field("Name")
		x, _ := point.Field("X")
		nameText, _ := name.Text()
		xValue, _ := x.Int64()
		if nameText != want.name || xValue != want.x {
			t.Errorf("points(%d) = (%q, %d), want (%q, %d)", index-1, nameText, xValue, want.name, want.x)
		}
	}
}

func TestInputFileStringUsesEvaluationContextANSIFileCodec(t *testing.T) {
	t.Run("quoted and unquoted fields decode", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.SetFileTextCodec(VBAWindows1252FileTextCodec{}); err != nil {
			t.Fatal(err)
		}
		fs.files["input-ansi.txt"] = &memoryVBAStream{data: []byte{'"', 0x80, ' ', 'c', 'a', 'f', 0xe9, '"', ',', ' ', 'c', 'a', 'f', 0xe9, ',', '\r', '\n'}}
		executeFileSource(t, ctx, "Dim quoted As String\nDim plain As String\nOpen \"input-ansi.txt\" For Input As #54\nInput #54, quoted, plain\nClose #54")
		for _, item := range []struct{ name, want string }{{"quoted", "€ café"}, {"plain", "café"}} {
			value, err := ctx.Variables.Get(item.name)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Text(); got != item.want {
				t.Errorf("%s = %q, want %q", item.name, got, item.want)
			}
		}
	})

	t.Run("undefined byte fails without assigning", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.SetFileTextCodec(VBAWindows1252FileTextCodec{}); err != nil {
			t.Fatal(err)
		}
		fs.files["input-ansi-invalid.txt"] = &memoryVBAStream{data: []byte{'a', 0x81, '\n'}}
		if err := ctx.Variables.Declare("value", runtime.String("unchanged"), false); err != nil {
			t.Fatal(err)
		}
		source := "Open \"input-ansi-invalid.txt\" For Input As #55\nInput #55, value"
		tokens, lexDiagnostics := lexer.New(source).Scan()
		if len(lexDiagnostics) != 0 {
			t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
		}
		statements, parseDiagnostics := parser.New(tokens).ParseStatements()
		if len(parseDiagnostics) != 0 {
			t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
		}
		err := ctx.Execute(statements)
		if err == nil {
			t.Fatal("Input # with undefined Windows-1252 byte succeeded")
		}
		value, getErr := ctx.Variables.Get("value")
		if getErr != nil {
			t.Fatal(getErr)
		}
		if got, _ := value.Text(); got != "unchanged" {
			t.Fatalf("value after decode failure = %q, want unchanged", got)
		}
	})
}

func TestInputStatementRejectsNonInputFileModes(t *testing.T) {
	tests := []struct {
		name string
		open string
	}{
		{name: "Output", open: "Open \"input-mode-output.txt\" For Output As #56"},
		{name: "Append", open: "Open \"input-mode-append.txt\" For Append As #56"},
		{name: "Binary", open: "Open \"input-mode-binary.txt\" For Binary Access Read Write As #56"},
		{name: "Random", open: "Open \"input-mode-random.txt\" For Random As #56"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			for _, name := range []string{"input-mode-output.txt", "input-mode-append.txt", "input-mode-binary.txt", "input-mode-random.txt"} {
				fs.files[name] = &memoryVBAStream{data: []byte("x")}
			}
			executeFileSource(t, ctx, tt.open)
			if _, err := ctx.readInputFieldFileNumber(56, runtime.StringKind); !errors.Is(err, ErrBadFileMode) {
				t.Fatalf("Input field read error = %v, want ErrBadFileMode", err)
			}
		})
	}
}

// TestPutGetWindows1250StringsUseEvaluationContextCodec exercises the
// configured Central European codec through both scalar and Variant Put/Get
// paths, not merely through the codec's standalone byte-table methods.
func TestPutGetWindows1250StringsUseEvaluationContextCodec(t *testing.T) {
	t.Run("Binary scalar String", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.SetFileTextCodec(VBAWindows1250FileTextCodec{}); err != nil {
			t.Fatal(err)
		}
		fs.files["cp1250-binary.bin"] = &memoryVBAStream{}
		executeFileSource(t, ctx, "Dim payload As String\nOpen \"cp1250-binary.bin\" For Binary Access Read Write As #56\npayload = \"Příliš žluťoučký\"\nPut #56,, payload\npayload = \"xxxxxxxxxxxxxxxx\"\nSeek #56, 1\nGet #56,, payload\nClose #56")
		want := []byte{0x50, 0xf8, 0xed, 0x6c, 0x69, 0x9a, 0x20, 0x9e, 0x6c, 0x75, 0x9d, 0x6f, 0x75, 0xe8, 0x6b, 0xfd}
		if got := fs.files["cp1250-binary.bin"].data; !bytes.Equal(got, want) {
			t.Fatalf("Windows-1250 Binary bytes = %x, want %x", got, want)
		}
		value, err := ctx.Variables.Get("payload")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Text(); got != "Příliš žluťoučký" {
			t.Fatalf("Windows-1250 Binary round-trip = %q", got)
		}
	})

	t.Run("Random Variant String", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.SetFileTextCodec(VBAWindows1250FileTextCodec{}); err != nil {
			t.Fatal(err)
		}
		fs.files["cp1250-random.dat"] = &memoryVBAStream{}
		executeFileSource(t, ctx, "Dim value As Variant\nvalue = \"Příliš žluťoučký\"\nOpen \"cp1250-random.dat\" For Random As #57 Len = 32\nPut #57, 1, value\nvalue = Empty\nGet #57, 1, value\nClose #57")
		want := []byte{0x08, 0x00, 0x10, 0x00, 0x50, 0xf8, 0xed, 0x6c, 0x69, 0x9a, 0x20, 0x9e, 0x6c, 0x75, 0x9d, 0x6f, 0x75, 0xe8, 0x6b, 0xfd}
		if got := fs.files["cp1250-random.dat"].data[:len(want)]; !bytes.Equal(got, want) {
			t.Fatalf("Windows-1250 Random Variant bytes = %x, want %x", got, want)
		}
		value, err := ctx.Variables.Get("value")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Text(); got != "Příliš žluťoučký" {
			t.Fatalf("Windows-1250 Random Variant round-trip = %q", got)
		}
	})
}



type prefixThenErrorVBAStream struct {
	VBAFileStream
	limit int
	err   error
}

func (s prefixThenErrorVBAStream) Write(data []byte) (int, error) {
	if len(data) > s.limit {
		data = data[:s.limit]
	}
	n, writeErr := s.VBAFileStream.Write(data)
	if writeErr != nil {
		return n, writeErr
	}
	return n, s.err
}

func TestRandomPutPartialWriteDoesNotAdvanceToNextRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-partial-put.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("........")}
	if err := ctx.OpenFileNumber(117, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(117, 4); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[117]
	file.stream = prefixThenErrorVBAStream{VBAFileStream: file.stream, limit: 2, err: io.ErrClosedPipe}

	err := ctx.PutFileRecord(117, 1, []byte("ABCD"))
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("PutFileRecord error = %v, want wrapped provider error", err)
	}
	if got, want := string(fs.files[path].data), "AB......"; got != want {
		t.Fatalf("file bytes after partial Put = %q, want %q", got, want)
	}
	position, seekErr := file.stream.Seek(0, io.SeekCurrent)
	if seekErr != nil {
		t.Fatal(seekErr)
	}
	if position != 2 {
		t.Fatalf("stream position after failed partial Put = %d, want 2 (actual accepted bytes, not next-record boundary)", position)
	}
	if got, err := ctx.Loc(117); err != nil || got != 0 {
		t.Fatalf("Loc after partial first-record Put = %d, %v; want 0 completed records", got, err)
	}
	if got, err := ctx.SeekFileNumber(117, nil); err != nil || got != 1 {
		t.Fatalf("Seek after partial first-record Put = %d, %v; want current record 1", got, err)
	}
}

type prefixThenErrorReadVBAStream struct {
	VBAFileStream
	limit int
	err   error
}

func (s prefixThenErrorReadVBAStream) Read(data []byte) (int, error) {
	if len(data) > s.limit {
		data = data[:s.limit]
	}
	n, readErr := s.VBAFileStream.Read(data)
	if readErr != nil {
		return n, readErr
	}
	if n > 0 {
		return n, s.err
	}
	return n, nil
}

func TestBinaryAndRandomGetPartialEOFDoNotReturnCompletePayload(t *testing.T) {
	tests := []struct {
		name string
		mode VBAFileMode
		read func(*EvaluationContext) ([]byte, error)
	}{
		{
			name: "Binary",
			mode: VBAFileBinary,
			read: func(ctx *EvaluationContext) ([]byte, error) {
				return ctx.GetFileBytes(118, nil, 4)
			},
		},
		{
			name: "Random",
			mode: VBAFileRandom,
			read: func(ctx *EvaluationContext) ([]byte, error) {
				return ctx.GetFileRecord(118, 1)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "partial-get-" + tt.name + ".dat"
			fs.files[path] = &memoryVBAStream{data: []byte("AB")}
			if err := ctx.OpenFileNumber(118, path, tt.mode, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(118, 4); err != nil {
					t.Fatal(err)
				}
			}
			file := ctx.openFiles[118]
			file.stream = prefixThenErrorReadVBAStream{VBAFileStream: file.stream, limit: 2, err: io.EOF}

			got, err := tt.read(ctx)
			if !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("Get error = %v, want io.ErrUnexpectedEOF", err)
			}
			if string(got) != "AB" {
				t.Fatalf("Get partial bytes = %q, want %q", got, "AB")
			}
			position, seekErr := file.stream.Seek(0, io.SeekCurrent)
			if seekErr != nil {
				t.Fatal(seekErr)
			}
			if position != 2 {
				t.Fatalf("stream position after partial Get = %d, want 2", position)
			}
		})
	}
}


func TestBinaryAndRandomGetPartialReadDoesNotAssignDestination(t *testing.T) {
	tests := []struct {
		name string
		open string
		get  string
	}{
		{
			name: "Binary",
			open: "Open \"partial-get-destination.bin\" For Binary Access Read Write As #119",
			get:  "Get #119,, value",
		},
		{
			name: "Random",
			open: "Open \"partial-get-destination.dat\" For Random As #119 Len = 4",
			get:  "Get #119, 1, value",
		},
	}
	execute := func(t *testing.T, ctx *EvaluationContext, source string) error {
		t.Helper()
		tokens, lexDiagnostics := lexer.New(source).Scan()
		if len(lexDiagnostics) != 0 {
			t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
		}
		statements, parseDiagnostics := parser.New(tokens).ParseStatements()
		if len(parseDiagnostics) != 0 {
			t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
		}
		return ctx.Execute(statements)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "partial-get-destination.bin"
			if tt.name == "Random" {
				path = "partial-get-destination.dat"
			}
			fs.files[path] = &memoryVBAStream{data: []byte("AB")}
			if err := ctx.Variables.Declare("value", runtime.Long(123456), false); err != nil {
				t.Fatal(err)
			}
			if err := execute(t, ctx, tt.open); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[119]
			file.stream = prefixThenErrorReadVBAStream{VBAFileStream: file.stream, limit: 2, err: io.EOF}
			if err := execute(t, ctx, tt.get); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("Get execution error = %v, want io.ErrUnexpectedEOF", err)
			}
			got, err := ctx.Variables.Get("value")
			if err != nil {
				t.Fatal(err)
			}
			if value, _ := got.Int64(); value != 123456 {
				t.Fatalf("destination after incomplete Get = %d, want unchanged 123456", value)
			}
		})
	}
}


func TestBinaryAndRandomGetPartialReadPreservesArrayDestination(t *testing.T) {
	tests := []struct {
		name string
		open string
		get  string
		path string
	}{
		{
			name: "Binary",
			open: `Open "partial-get-array.bin" For Binary Access Read Write As #120`,
			get:  "Get #120,, values",
			path: "partial-get-array.bin",
		},
		{
			name: "Random",
			open: `Open "partial-get-array.dat" For Random As #120 Len = 4`,
			get:  "Get #120, 1, values",
			path: "partial-get-array.dat",
		},
	}
	execute := func(t *testing.T, ctx *EvaluationContext, source string) error {
		t.Helper()
		tokens, lexDiagnostics := lexer.New(source).Scan()
		if len(lexDiagnostics) != 0 {
			t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
		}
		statements, parseDiagnostics := parser.New(tokens).ParseStatements()
		if len(parseDiagnostics) != 0 {
			t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
		}
		return ctx.Execute(statements)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			fs.files[tt.path] = &memoryVBAStream{data: []byte{1, 0, 2, 0}}
			if err := execute(t, ctx, `Dim values(0 To 1) As Integer
values(0) = 111
values(1) = 222`); err != nil {
				t.Fatal(err)
			}
			if err := execute(t, ctx, tt.open); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[120]
			file.stream = prefixThenErrorReadVBAStream{VBAFileStream: file.stream, limit: 2, err: io.EOF}
			if err := execute(t, ctx, tt.get); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("Get execution error = %v, want io.ErrUnexpectedEOF", err)
			}
			values, err := ctx.Variables.Get("values")
			if err != nil {
				t.Fatal(err)
			}
			for index, want := range []int64{111, 222} {
				got, getErr := values.ArrayAt([]int64{int64(index)})
				if getErr != nil {
					t.Fatal(getErr)
				}
				number, numberErr := got.Int64()
				if numberErr != nil || number != want {
					t.Fatalf("values(%d) after incomplete Get = %d, %v; want unchanged %d", index, number, numberErr, want)
				}
			}
		})
	}
}


func TestRandomGetPartialDynamicArrayPayloadPreservesDestinationBoundsAndValues(t *testing.T) {
	ctx, fs := newFileIOContext()
	// One-dimensional descriptor: two elements with lower bound zero,
	// followed by two Integer payloads. The provider stops after the first element's bytes.
	data := []byte{
		1, 0,
		2, 0, 0, 0,
		0, 0, 0, 0,
		1, 0,
		2, 0,
	}
	fs.files["partial-dynamic-array.dat"] = &memoryVBAStream{data: data}
	executeFileSource(t, ctx, `Dim values() As Integer
ReDim values(5 To 5)
values(5) = 777
Open "partial-dynamic-array.dat" For Random As #121 Len = 14`)
	file := ctx.openFiles[121]
	file.stream = prefixThenErrorReadVBAStream{VBAFileStream: file.stream, limit: 12, err: io.EOF}
	tokens, lexDiagnostics := lexer.New("Get #121, 1, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parse diagnostics: %+v", parseDiagnostics)
	}
	err := ctx.Execute(statements)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Get error = %v, want io.ErrUnexpectedEOF", err)
	}
	values, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := values.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 5, Upper: 5}) {
		t.Fatalf("dynamic array bounds after failed Get = %#v, want [5 To 5]", bounds)
	}
	value, err := values.ArrayAt([]int64{5})
	if err != nil {
		t.Fatal(err)
	}
	got, err := value.Int64()
	if err != nil || got != 777 {
		t.Fatalf("values(5) after failed Get = %d, %v; want unchanged 777", got, err)
	}
}


func TestRandomGetPartialReadPreservesVariantStringDestination(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["partial-get-variant.dat"] = &memoryVBAStream{data: []byte{
		0x08, 0x00, 0x06, 0x00, 0x80, 'n', 'e', 'w', ' ', '!',
		0x00, 0x00,
	}}
	executeFileSource(t, ctx, `Dim value As Variant
value = "keep"
Open "partial-get-variant.dat" For Random As #122 Len = 12`)
	file := ctx.openFiles[122]
	file.stream = prefixThenErrorReadVBAStream{VBAFileStream: file.stream, limit: 7, err: io.EOF}

	tokens, lexDiagnostics := lexer.New("Get #122, 1, value").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parse diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Get Variant execution error = %v, want io.ErrUnexpectedEOF", err)
	}
	value, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "keep" {
		t.Fatalf("Variant destination after incomplete Get = %q, want unchanged %q", got, "keep")
	}
}

func TestBinaryAndRandomGetPartialReadPreservesUDTDestination(t *testing.T) {
	tests := []struct {
		name string
		mode VBAFileMode
	}{
		{name: "Binary", mode: VBAFileBinary},
		{name: "Random", mode: VBAFileRandom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			layout, err := NewVBAUDTLayout("PartialReadRecord", []VBAUDTFieldLayout{
				{Name: "Name", Kind: runtime.StringKind, Offset: 0, Size: 4, Encoding: "ASCII"},
				{Name: "Age", Kind: runtime.LongKind, Offset: 4},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
				t.Fatal(err)
			}
			record := runtime.UserDefinedValue("PartialReadRecord", map[string]runtime.Variant{
				"Name": runtime.String("old!"), "Age": runtime.Long(777),
			})
			if err := ctx.Variables.Declare("record", record, false); err != nil {
				t.Fatal(err)
			}
			path := "partial-get-udt.bin"
			if tt.mode == VBAFileRandom {
				path = "partial-get-udt.dat"
			}
			fs.files[path] = &memoryVBAStream{data: []byte{'N', 'E', 'W', '!', 1, 0, 0, 0}}
			if err := ctx.OpenFileNumber(123, path, tt.mode, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(123, 8); err != nil {
					t.Fatal(err)
				}
			}
			file := ctx.openFiles[123]
			file.stream = prefixThenErrorReadVBAStream{VBAFileStream: file.stream, limit: 6, err: io.EOF}
			getStatement := "Get #123,, record"
			if tt.mode == VBAFileRandom {
				getStatement = "Get #123, 1, record"
			}
			tokens, lexDiagnostics := lexer.New(getStatement).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 {
				t.Fatalf("parse diagnostics: %+v", parseDiagnostics)
			}
			if err := ctx.Execute(statements); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("Get UDT execution error = %v, want io.ErrUnexpectedEOF", err)
			}
			got, err := ctx.Variables.Get("record")
			if err != nil {
				t.Fatal(err)
			}
			name, err := got.Field("Name")
			if err != nil {
				t.Fatal(err)
			}
			if text, _ := name.Text(); text != "old!" {
				t.Fatalf("UDT Name after incomplete Get = %q, want unchanged %q", text, "old!")
			}
			age, err := got.Field("Age")
			if err != nil {
				t.Fatal(err)
			}
			if value, _ := age.Int64(); value != 777 {
				t.Fatalf("UDT Age after incomplete Get = %d, want unchanged 777", value)
			}
		})
	}
}


func TestBinaryGetPartialDynamicVariantArrayPreservesAllDestinationElements(t *testing.T) {
	ctx, fs := newFileIOContext()
	// A complete Long Variant element is followed by a Boolean descriptor
	// whose payload is truncated. Binary Variant arrays have no array-level
	// descriptor; each element carries its own Variant descriptor.
	fs.files["partial-binary-variant-array.dat"] = &memoryVBAStream{data: []byte{
		3, 0, 0x40, 0xe2, 0x01, 0x00,
		0x11, 0x00, 0xff,
	}}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(0 To 1)
values(0) = 111
values(1) = False
Open "partial-binary-variant-array.dat" For Binary Access Read As #124`)
	file := ctx.openFiles[124]
	file.stream = prefixThenErrorReadVBAStream{VBAFileStream: file.stream, limit: 8, err: io.EOF}

	tokens, lexDiagnostics := lexer.New("Get #124,, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Binary dynamic Variant array Get error = %v, want io.ErrUnexpectedEOF", err)
	}

	values, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []runtime.Variant{runtime.Long(111), runtime.Boolean(false)} {
		got, getErr := values.ArrayAt([]int64{int64(index)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if equal, _ := got.Equal(want); !equal {
			t.Fatalf("values(%d) after incomplete Get = %v (%s), want unchanged %v (%s)", index, got, got.Kind(), want, want.Kind())
		}
	}
	position, seekErr := file.stream.Seek(0, io.SeekCurrent)
	if seekErr != nil {
		t.Fatal(seekErr)
	}
	if position != 8 {
		t.Fatalf("Binary stream position after truncated second Variant payload = %d, want 8 bytes consumed", position)
	}
}


func TestBinaryGetMalformedDynamicVariantArrayPreservesAllDestinationElements(t *testing.T) {
	ctx, fs := newFileIOContext()
	// The first element is a valid Long Variant. The second element has an
	// unknown descriptor; all bytes are present, so this exercises decoder
	// failure after a complete stream read rather than provider EOF.
	fs.files["malformed-binary-variant-array.dat"] = &memoryVBAStream{data: []byte{
		3, 0, 0x40, 0xe2, 0x01, 0x00,
		0xff, 0xff, 0x12, 0x34,
	}}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(0 To 1)
values(0) = 111
values(1) = False
Open "malformed-binary-variant-array.dat" For Binary Access Read As #124`)

	tokens, lexDiagnostics := lexer.New("Get #124,, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Binary dynamic Variant array Get error = nil, want unknown descriptor error")
	}

	values, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []runtime.Variant{runtime.Long(111), runtime.Boolean(false)} {
		got, getErr := values.ArrayAt([]int64{int64(index)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if equal, _ := got.Equal(want); !equal {
			t.Fatalf("values(%d) after malformed Get = %v (%s), want unchanged %v (%s)", index, got, got.Kind(), want, want.Kind())
		}
	}
	position, seekErr := ctx.openFiles[124].stream.Seek(0, io.SeekCurrent)
	if seekErr != nil {
		t.Fatal(seekErr)
	}
	if position != 8 {
		t.Fatalf("Binary stream position after unknown second descriptor = %d, want 8 bytes consumed", position)
	}
}


func TestBinaryGetInvalidVariantPayloadPreservesAllDestinationElements(t *testing.T) {
	ctx, fs := newFileIOContext()
	// Boolean is a supported Variant subtype, but only 0x0000 and 0xffff
	// are valid payload encodings. Keep the payload complete to distinguish
	// semantic validation from a short read.
	fs.files["invalid-binary-variant-payload.dat"] = &memoryVBAStream{data: []byte{
		3, 0, 0x40, 0xe2, 0x01, 0x00,
		0x11, 0x00, 0x01, 0x00,
	}}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(0 To 1)
values(0) = 111
values(1) = False
Open "invalid-binary-variant-payload.dat" For Binary Access Read As #124`)

	tokens, lexDiagnostics := lexer.New("Get #124,, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Binary dynamic Variant array Get error = nil, want invalid Boolean payload error")
	}

	values, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []runtime.Variant{runtime.Long(111), runtime.Boolean(false)} {
		got, getErr := values.ArrayAt([]int64{int64(index)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if equal, _ := got.Equal(want); !equal {
			t.Fatalf("values(%d) after invalid Variant payload = %v (%s), want unchanged %v (%s)", index, got, got.Kind(), want, want.Kind())
		}
	}
	position, seekErr := ctx.openFiles[124].stream.Seek(0, io.SeekCurrent)
	if seekErr != nil {
		t.Fatal(seekErr)
	}
	if position != 10 {
		t.Fatalf("Binary stream position after complete invalid Boolean payload = %d, want 10 bytes consumed", position)
	}
}


// TestBinaryGetVariantDescriptorAndPayloadFailuresAreAtomic distinguishes
// a truncated descriptor, an unknown complete descriptor, and a truncated
// payload through the language-level Get statement.
func TestBinaryGetVariantDescriptorAndPayloadFailuresAreAtomic(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		wantEOF bool
	}{
		{name: "truncated descriptor", data: []byte{0x03}, wantEOF: true},
		{name: "unknown complete descriptor", data: []byte{0xff, 0xff}, wantEOF: false},
		{name: "truncated Long payload", data: []byte{0x03, 0x00, 0x2a}, wantEOF: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			fs.files["binary-variant-descriptor-boundary.dat"] = &memoryVBAStream{data: append([]byte(nil), tc.data...)}
			executeFileSource(t, ctx, `Dim value As Variant
value = 77
Open "binary-variant-descriptor-boundary.dat" For Binary Access Read As #142`)
			tokens, lexDiagnostics := lexer.New("Get #142,, value").Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
			if err := ctx.Execute(statements); err == nil { t.Fatal("malformed Variant Get unexpectedly succeeded") }
			got, err := ctx.Variables.Get("value")
			if err != nil { t.Fatal(err) }
			if equal, equalErr := got.Equal(runtime.Long(77)); equalErr != nil || !equal {
				t.Fatalf("destination after failed Get = %v (%s), want unchanged Long(77), equal=%v err=%v", got, got.Kind(), equal, equalErr)
			}
			eof, err := ctx.EOF(142)
			if err != nil || eof != tc.wantEOF { t.Fatalf("EOF after %s = %v, %v; want %v", tc.name, eof, err, tc.wantEOF) }
			if !bytes.Equal(fs.files["binary-variant-descriptor-boundary.dat"].data, tc.data) { t.Fatal("Get modified source bytes") }
			if err := ctx.CloseAllFiles(); err != nil { t.Fatal(err) }
		})
	}
}


func TestRandomGetInvalidVariantArrayPayloadPreservesAllDestinationElements(t *testing.T) {
	ctx, fs := newFileIOContext()
	// Random dynamic arrays start with rank and per-dimension bounds. The
	// elements then use ordinary Random Variant descriptors and payloads.
	// The second element is a complete Boolean descriptor with invalid data.
	fs.files["invalid-random-variant-array-payload.dat"] = &memoryVBAStream{data: []byte{
		1, 0, // rank
		2, 0, 0, 0, // dimension element count
		0, 0, 0, 0, // lower bound
		3, 0, 0x40, 0xe2, 0x01, 0x00, // Long Variant(123456)
		11, 0, 0x01, 0x00, // invalid Boolean Variant payload
	}}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(0 To 1)
values(0) = 111
values(1) = False
Open "invalid-random-variant-array-payload.dat" For Random Access Read As #124 Len = 20`)

	tokens, lexDiagnostics := lexer.New("Get #124, 1, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Random dynamic Variant array Get error = nil, want invalid Boolean payload error")
	}

	values, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []runtime.Variant{runtime.Long(111), runtime.Boolean(false)} {
		got, getErr := values.ArrayAt([]int64{int64(index)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if equal, _ := got.Equal(want); !equal {
			t.Fatalf("values(%d) after invalid Random Variant payload = %v (%s), want unchanged %v (%s)", index, got, got.Kind(), want, want.Kind())
		}
	}
}


func TestRandomGetMalformedVariantArrayDescriptorPreservesAllDestinationElements(t *testing.T) {
	ctx, fs := newFileIOContext()
	// The Random dynamic-array header declares one dimension with two
	// elements and lower bound zero. The first element is valid; the second
	// has an unsupported complete 16-bit Variant descriptor.
	fs.files["malformed-random-variant-array-descriptor.dat"] = &memoryVBAStream{data: []byte{
		1, 0, // rank
		2, 0, 0, 0, // dimension element count
		0, 0, 0, 0, // lower bound
		3, 0, 0x40, 0xe2, 0x01, 0x00, // Long Variant(123456)
		0xff, 0xff, 0x12, 0x34, // unsupported descriptor and trailing bytes
	}}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(0 To 1)
values(0) = 111
values(1) = False
Open "malformed-random-variant-array-descriptor.dat" For Random Access Read As #124 Len = 20`)

	tokens, lexDiagnostics := lexer.New("Get #124, 1, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Random dynamic Variant array Get error = nil, want unknown descriptor error")
	}

	values, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []runtime.Variant{runtime.Long(111), runtime.Boolean(false)} {
		got, getErr := values.ArrayAt([]int64{int64(index)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if equal, _ := got.Equal(want); !equal {
			t.Fatalf("values(%d) after malformed Random Variant descriptor = %v (%s), want unchanged %v (%s)", index, got, got.Kind(), want, want.Kind())
		}
	}

	position, seekErr := ctx.openFiles[124].stream.Seek(0, io.SeekCurrent)
	if seekErr != nil {
		t.Fatal(seekErr)
	}
	if position != 20 {
		t.Fatalf("Random stream position after malformed Variant descriptor = %d, want next record boundary 20", position)
	}
}


func TestRandomGetTruncatedVariantArrayPayloadPreservesAllDestinationElements(t *testing.T) {
	ctx, fs := newFileIOContext()
	// The array header and first Long are complete. The second Boolean
	// descriptor is complete but its two-byte payload is truncated.
	fs.files["truncated-random-variant-array-payload.dat"] = &memoryVBAStream{data: []byte{
		1, 0, // rank
		2, 0, 0, 0, // dimension element count
		0, 0, 0, 0, // lower bound
		3, 0, 0x40, 0xe2, 0x01, 0x00, // Long Variant(123456)
		11, 0, 0xff, // truncated Boolean Variant payload
	}}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(0 To 1)
values(0) = 111
values(1) = False
Open "truncated-random-variant-array-payload.dat" For Random Access Read As #124 Len = 20`)
	file := ctx.openFiles[124]
	file.stream = prefixThenErrorReadVBAStream{VBAFileStream: file.stream, limit: 19, err: io.EOF}

	tokens, lexDiagnostics := lexer.New("Get #124, 1, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Random dynamic Variant array Get error = %v, want io.ErrUnexpectedEOF", err)
	}

	values, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []runtime.Variant{runtime.Long(111), runtime.Boolean(false)} {
		got, getErr := values.ArrayAt([]int64{int64(index)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if equal, _ := got.Equal(want); !equal {
			t.Fatalf("values(%d) after truncated Random Variant payload = %v (%s), want unchanged %v (%s)", index, got, got.Kind(), want, want.Kind())
		}
	}
}


func TestRandomGetInvalidVariantArrayRankPreservesDestinationAndAdvancesRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	// Rank zero is not a valid allocated VBA dynamic-array descriptor. Fill
	// the rest of the fixed record so Get obtains the whole record before
	// the descriptor decoder rejects it.
	fs.files["invalid-random-variant-array-rank.dat"] = &memoryVBAStream{data: []byte{
		0, 0, // invalid rank
		2, 0, 0, 0, 0, 0, 0, 0, // otherwise plausible dimension metadata
		3, 0, 0x40, 0xe2, 0x01, 0x00, // Long Variant(123456)
		11, 0, 0xff, 0xff, // Boolean Variant(True)
	}}
	executeFileSource(t, ctx, `Dim values() As Variant
ReDim values(0 To 1)
values(0) = 111
values(1) = False
Open "invalid-random-variant-array-rank.dat" For Random Access Read As #124 Len = 20`)

	tokens, lexDiagnostics := lexer.New("Get #124, 1, values").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Random dynamic Variant array Get error = nil, want invalid rank error")
	}

	values, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []runtime.Variant{runtime.Long(111), runtime.Boolean(false)} {
		got, getErr := values.ArrayAt([]int64{int64(index)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if equal, _ := got.Equal(want); !equal {
			t.Fatalf("values(%d) after invalid Random array rank = %v (%s), want unchanged %v (%s)", index, got, got.Kind(), want, want.Kind())
		}
	}
	position, seekErr := ctx.openFiles[124].stream.Seek(0, io.SeekCurrent)
	if seekErr != nil {
		t.Fatal(seekErr)
	}
	if position != 20 {
		t.Fatalf("Random stream position after descriptor decode failure = %d, want next record boundary 20", position)
	}
	if got, locErr := ctx.Loc(124); locErr != nil || got != 1 {
		t.Fatalf("Loc after complete malformed Random record = %d, %v; want 1 completed record", got, locErr)
	}
	if got, seekErr := ctx.SeekFileNumber(124, nil); seekErr != nil || got != 2 {
		t.Fatalf("Seek after complete malformed Random record = %d, %v; want next implicit record 2", got, seekErr)
	}
}


// TestBinaryGetNestedUDTDecodeFailurePreservesDestination verifies that a
// malformed nested fixed-String field cannot partially update its parent UDT.
func TestBinaryGetNestedUDTDecodeFailurePreservesDestination(t *testing.T) {
	ctx, fs := newFileIOContext()
	childLayout, err := NewVBAUDTLayout("BinaryNestedText", []VBAUDTFieldLayout{
		{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 2, Encoding: "ASCII"},
		{Name: "Code", Kind: runtime.IntegerKind, Offset: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	parentLayout, err := NewVBAUDTLayout("BinaryNestedRecord", []VBAUDTFieldLayout{
		{Name: "Child", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &childLayout},
		{Name: "Tail", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(parentLayout); err != nil {
		t.Fatal(err)
	}
	originalChild := runtime.UserDefinedValue("BinaryNestedText", map[string]runtime.Variant{
		"Label": runtime.String("ok"), "Code": runtime.Integer(7),
	})
	original := runtime.UserDefinedValue("BinaryNestedRecord", map[string]runtime.Variant{
		"Child": originalChild, "Tail": runtime.Long(99),
	})
	if err := ctx.Variables.Declare("record", original, false); err != nil {
		t.Fatal(err)
	}

	// The 8-byte Binary payload contains an invalid ASCII byte in the nested
	// fixed String, followed by otherwise valid nested and parent fields.
	sourceData := []byte{0xaa, 0xbb, 0xff, 'x', 7, 0, 0x2a, 0, 0, 0, 0xcc}
	fs.files["binary-nested-udt-invalid-text.dat"] = &memoryVBAStream{data: append([]byte(nil), sourceData...)}
	if err := ctx.OpenFileNumber(140, "binary-nested-udt-invalid-text.dat", VBAFileBinary, VBAFileRead); err != nil {
		t.Fatal(err)
	}

	tokens, lexDiagnostics := lexer.New("Get #140, 3, record").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Binary nested UDT Get error = nil, want invalid fixed-String byte error")
	}

	got, err := ctx.Variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	gotChild, err := got.Field("Child")
	if err != nil {
		t.Fatal(err)
	}
	gotLabel, err := gotChild.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if label, _ := gotLabel.Text(); label != "ok" {
		t.Fatalf("nested Label after failed Binary Get = %q, want unchanged %q", label, "ok")
	}
	gotCode, err := gotChild.Field("Code")
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := gotCode.Int64(); code != 7 {
		t.Fatalf("nested Code after failed Binary Get = %d, want unchanged 7", code)
	}
	gotTail, err := got.Field("Tail")
	if err != nil {
		t.Fatal(err)
	}
	if tail, _ := gotTail.Int64(); tail != 99 {
		t.Fatalf("Tail after failed Binary Get = %d, want unchanged 99", tail)
	}
	position, err := ctx.openFiles[140].stream.Seek(0, io.SeekCurrent)
	if err != nil || position != 10 {
		t.Fatalf("Binary stream position after nested UDT decode failure = %d, %v; want 10", position, err)
	}
	// The complete byte payload was consumed; a subsequent value-decoding
	// error is not an incomplete Get and must not set EOF.
	eof, err := ctx.EOF(140)
	if err != nil || eof {
		t.Fatalf("EOF after complete but malformed nested UDT Get = %v, %v; want false", eof, err)
	}
	loc, err := ctx.Loc(140)
	if err != nil || loc != 10 {
		t.Fatalf("Loc after complete but malformed nested UDT Get = %d, %v; want 10", loc, err)
	}
	if !bytes.Equal(fs.files["binary-nested-udt-invalid-text.dat"].data, sourceData) {
		t.Fatal("failed nonzero-offset nested UDT Get modified source bytes")
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}


// TestBinaryGetNestedUDTTruncatedPayloadPreservesDestinationAtNonzeroOffset
// distinguishes EOF while decoding the nested member from a malformed value
// already present in a complete payload.
func TestBinaryGetNestedUDTTruncatedPayloadPreservesDestinationAtNonzeroOffset(t *testing.T) {
	truncations := []struct {
		name string
		payload []byte
	}{
		{name: "inside nested child", payload: []byte{0x61, 0x62, 7}},
		{name: "inside parent tail", payload: []byte{'o', 'k', 7, 0, 0x2a, 0}},
	}
	for _, tc := range truncations {
		t.Run(tc.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			childLayout, err := NewVBAUDTLayout("BinaryNestedText", []VBAUDTFieldLayout{
				{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 2, Encoding: "ASCII"},
				{Name: "Code", Kind: runtime.IntegerKind, Offset: 2},
			})
			if err != nil { t.Fatal(err) }
			parentLayout, err := NewVBAUDTLayout("BinaryNestedRecord", []VBAUDTFieldLayout{
				{Name: "Child", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &childLayout},
				{Name: "Tail", Kind: runtime.LongKind, Offset: 4},
			})
			if err != nil { t.Fatal(err) }
			if err := ctx.RegisterVBAUDTLayout(parentLayout); err != nil { t.Fatal(err) }
			originalChild := runtime.UserDefinedValue("BinaryNestedText", map[string]runtime.Variant{
				"Label": runtime.String("ok"), "Code": runtime.Integer(7),
			})
			original := runtime.UserDefinedValue("BinaryNestedRecord", map[string]runtime.Variant{
				"Child": originalChild, "Tail": runtime.Long(99),
			})
			if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
			// End the physical stream at the truncated payload boundary so
			// the short read cannot consume a trailing byte as payload.
			sourceData := append([]byte{0xaa, 0xbb}, tc.payload...)
			fs.files["binary-nested-udt-truncated.dat"] = &memoryVBAStream{data: append([]byte(nil), sourceData...)}
			if err := ctx.OpenFileNumber(141, "binary-nested-udt-truncated.dat", VBAFileBinary, VBAFileRead); err != nil { t.Fatal(err) }
			tokens, lexDiagnostics := lexer.New("Get #141, 3, record").Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
			if err := ctx.Execute(statements); err == nil { t.Fatal("truncated nested UDT Get unexpectedly succeeded") }
			got, err := ctx.Variables.Get("record")
			if err != nil { t.Fatal(err) }
			gotChild, err := got.Field("Child")
			if err != nil { t.Fatal(err) }
			label, err := gotChild.Field("Label")
			if err != nil { t.Fatal(err) }
			if value, _ := label.Text(); value != "ok" { t.Fatalf("nested Label changed to %q", value) }
			code, err := gotChild.Field("Code")
			if err != nil { t.Fatal(err) }
			if value, _ := code.Int64(); value != 7 { t.Fatalf("nested Code changed to %d", value) }
			tail, err := got.Field("Tail")
			if err != nil { t.Fatal(err) }
			if value, _ := tail.Int64(); value != 99 { t.Fatalf("parent Tail changed to %d", value) }
			position, err := ctx.openFiles[141].stream.Seek(0, io.SeekCurrent)
			wantPosition := int64(2 + len(tc.payload))
			if err != nil || position != wantPosition { t.Fatalf("cursor after truncated Get = %d, %v; want %d", position, err, wantPosition) }
			eof, err := ctx.EOF(141)
			if err != nil || !eof { t.Fatalf("EOF after incomplete nested UDT Get = %v, %v; want true", eof, err) }
			// A zero-byte Get is still the most recent Get operation. It must
			// clear the incomplete-read EOF state without moving the cursor.
			zero, err := ctx.GetFileBytes(141, nil, 0)
			if err != nil || len(zero) != 0 { t.Fatalf("zero-byte Get = %v, %v; want empty success", zero, err) }
			eof, err = ctx.EOF(141)
			if err != nil || eof { t.Fatalf("EOF after zero-byte Get = %v, %v; want false", eof, err) }
			position, err = ctx.openFiles[141].stream.Seek(0, io.SeekCurrent)
			if err != nil || position != wantPosition { t.Fatalf("cursor after zero-byte Get = %d, %v; want %d", position, err, wantPosition) }
			// A later complete Get at an explicit position must recover the
			// stream's last-Get state and replace the incomplete cursor state.
			recoveryPosition := int64(3)
			recovered, err := ctx.GetFileBytes(141, &recoveryPosition, 1)
			if err != nil { t.Fatalf("Get after incomplete read: %v", err) }
			if len(recovered) != 1 || recovered[0] != tc.payload[0] { t.Fatalf("recovery Get bytes = %v, want [%d]", recovered, tc.payload[0]) }
			eof, err = ctx.EOF(141)
			if err != nil || eof { t.Fatalf("EOF after successful recovery Get = %v, %v; want false", eof, err) }
			position, err = ctx.openFiles[141].stream.Seek(0, io.SeekCurrent)
			if err != nil || position != 3 { t.Fatalf("cursor after recovery Get = %d, %v; want 3", position, err) }
			if !bytes.Equal(fs.files["binary-nested-udt-truncated.dat"].data, sourceData) { t.Fatal("truncated Get modified source bytes") }
			if err := ctx.CloseAllFiles(); err != nil { t.Fatal(err) }
		})
	}
}

func TestRandomGetNestedUDTDecodeFailurePreservesDestinationAndAdvancesRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	childLayout, err := NewVBAUDTLayout("NestedText", []VBAUDTFieldLayout{
		{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 2, Encoding: "ANSI"},
		{Name: "Code", Kind: runtime.IntegerKind, Offset: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	parentLayout, err := NewVBAUDTLayout("NestedRecord", []VBAUDTFieldLayout{
		{Name: "Child", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &childLayout},
		{Name: "Tail", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(parentLayout); err != nil {
		t.Fatal(err)
	}
	originalChild := runtime.UserDefinedValue("NestedText", map[string]runtime.Variant{
		"Label": runtime.String("ok"), "Code": runtime.Integer(7),
	})
	original := runtime.UserDefinedValue("NestedRecord", map[string]runtime.Variant{
		"Child": originalChild, "Tail": runtime.Long(99),
	})
	if err := ctx.Variables.Declare("record", original, false); err != nil {
		t.Fatal(err)
	}

	// The complete 8-byte Random record contains an invalid ANSI byte inside
	// a nested fixed String. The trailing fields prove record consumption is
	// independent of nested field decode success.
	fs.files["random-nested-udt-invalid-text.dat"] = &memoryVBAStream{data: []byte{
		0xff, 'x', 7, 0, // NestedText.Label (invalid ASCII/ANSI byte) and Code
		0x2a, 0, 0, 0, // NestedRecord.Tail
	}}
	executeFileSource(t, ctx, `Open "random-nested-udt-invalid-text.dat" For Random Access Read As #125 Len = 8`)

	tokens, lexDiagnostics := lexer.New("Get #125, 1, record").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Random nested UDT Get error = nil, want invalid fixed-String byte error")
	}

	got, err := ctx.Variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	gotChild, err := got.Field("Child")
	if err != nil {
		t.Fatal(err)
	}
	gotLabel, err := gotChild.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if label, _ := gotLabel.Text(); label != "ok" {
		t.Fatalf("nested Label after failed Get = %q, want unchanged %q", label, "ok")
	}
	gotCode, err := gotChild.Field("Code")
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := gotCode.Int64(); code != 7 {
		t.Fatalf("nested Code after failed Get = %d, want unchanged 7", code)
	}
	gotTail, err := got.Field("Tail")
	if err != nil {
		t.Fatal(err)
	}
	if tail, _ := gotTail.Int64(); tail != 99 {
		t.Fatalf("Tail after failed Get = %d, want unchanged 99", tail)
	}

	position, err := ctx.openFiles[125].stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if position != 8 {
		t.Fatalf("Random stream position after nested UDT decode failure = %d, want next record boundary 8", position)
	}
}


func TestRandomGetDynamicUDTArrayDecodeFailurePreservesDestinationAndAdvancesRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	layout, err := NewVBAUDTLayout("DynamicTextPoint", []VBAUDTFieldLayout{
		{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 2, Encoding: "ANSI"},
		{Name: "Code", Kind: runtime.LongKind, Offset: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	identity := "project:dynamic:DynamicTextPoint"
	defaultPoint := runtime.UserDefinedValueWithIdentity("DynamicTextPoint", identity, map[string]runtime.Variant{
		"Label": runtime.String("ok"), "Code": runtime.Long(0),
	})
	points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, defaultPoint)
	if err != nil {
		t.Fatal(err)
	}
	for index, code := range map[int64]int32{-1: 11, 0: 22} {
		value := runtime.UserDefinedValueWithIdentity("DynamicTextPoint", identity, map[string]runtime.Variant{
			"Label": runtime.String("ok"), "Code": runtime.Long(code),
		})
		if err := points.SetArrayAt([]int64{index}, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Variables.Declare("points", points, false); err != nil {
		t.Fatal(err)
	}
	cell, err := ctx.findVisibleVariable("points")
	if err != nil {
		t.Fatal(err)
	}
	cell.arrayDeclared = true
	cell.arrayFixed = false
	cell.arrayElementDefault = defaultPoint

	// One-dimensional descriptor: rank=1, count=2, lower=-1. The first
	// element's fixed String starts with an invalid ASCII byte; the remaining
	// bytes form a complete 22-byte record (10-byte descriptor + 12 payload).
	fs.files["random-dynamic-udt-invalid-element.dat"] = &memoryVBAStream{data: []byte{
		1, 0, 2, 0, 0, 0, 0xff, 0xff, 0xff, 0xff,
		0xff, 'x', 99, 0, 0, 0,
		'a', 'b', 88, 0, 0, 0,
	}}
	executeFileSource(t, ctx, `Open "random-dynamic-udt-invalid-element.dat" For Random Access Read As #126 Len = 22`)

	tokens, lexDiagnostics := lexer.New("Get #126, 1, points").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Random dynamic UDT array Get error = nil, want invalid fixed-String byte error")
	}

	got, err := ctx.Variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := got.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
		t.Fatalf("bounds after failed Get = %#v, want [-1 To 0]", bounds)
	}
	for index, wantCode := range map[int64]int64{-1: 11, 0: 22} {
		item, getErr := got.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		label, fieldErr := item.Field("Label")
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		if value, _ := label.Text(); value != "ok" {
			t.Fatalf("points(%d).Label after failed Get = %q, want unchanged %q", index, value, "ok")
		}
		code, fieldErr := item.Field("Code")
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		if value, _ := code.Int64(); value != wantCode {
			t.Fatalf("points(%d).Code after failed Get = %d, want unchanged %d", index, value, wantCode)
		}
		actualIdentity, identityErr := item.UserDefinedTypeIdentity()
		if identityErr != nil || actualIdentity != identity {
			t.Fatalf("points(%d) identity after failed Get = %q, %v; want %q", index, actualIdentity, identityErr, identity)
		}
	}

	position, err := ctx.openFiles[126].stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if position != 22 {
		t.Fatalf("Random stream position after dynamic UDT array decode failure = %d, want next record boundary 22", position)
	}
}


func TestDynamicUDTArrayDescriptorValidationAndMultidimensionalBounds(t *testing.T) {
	layout, err := NewVBAUDTLayout("DescriptorPoint", []VBAUDTFieldLayout{
		{Name: "Code", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	defaultPoint := runtime.UserDefinedValue("DescriptorPoint", map[string]runtime.Variant{
		"Code": runtime.Long(0),
	})

	makeDescriptor := func(dimensions ...runtime.ArrayBound) []byte {
		data := make([]byte, 2+8*len(dimensions))
		binary.LittleEndian.PutUint16(data[:2], uint16(len(dimensions)))
		for i, bound := range dimensions {
			count := uint32(bound.Upper-bound.Lower) + 1
			offset := 2 + i*8
			binary.LittleEndian.PutUint32(data[offset:offset+4], count)
			binary.LittleEndian.PutUint32(data[offset+4:offset+8], uint32(int32(bound.Lower)))
		}
		return data
	}

	t.Run("multidimensional bounds", func(t *testing.T) {
		descriptor := makeDescriptor(
			runtime.ArrayBound{Lower: -1, Upper: 0},
			runtime.ArrayBound{Lower: 3, Upper: 4},
		)
		payload := make([]byte, 4*layout.Size)
		for i, code := range []int32{11, 12, 21, 22} {
			binary.LittleEndian.PutUint32(payload[i*4:(i+1)*4], uint32(code))
		}
		got, decodeErr := decodeVBAFileDynamicUDTArray(layout, defaultPoint, append(descriptor, payload...))
		if decodeErr != nil {
			t.Fatal(decodeErr)
		}
		bounds, boundsErr := got.ArrayBounds()
		if boundsErr != nil {
			t.Fatal(boundsErr)
		}
		wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 3, Upper: 4}}
		if len(bounds) != len(wantBounds) || bounds[0] != wantBounds[0] || bounds[1] != wantBounds[1] {
			t.Fatalf("multidimensional bounds = %#v, want %#v", bounds, wantBounds)
		}
		for i, indices := range [][]int64{{-1, 3}, {-1, 4}, {0, 3}, {0, 4}} {
			item, getErr := got.ArrayAt(indices)
			if getErr != nil {
				t.Fatal(getErr)
			}
			field, fieldErr := item.Field("Code")
			if fieldErr != nil {
				t.Fatal(fieldErr)
			}
			value, valueErr := field.Int64()
			if valueErr != nil {
				t.Fatal(valueErr)
			}
			want := []int64{11, 12, 21, 22}[i]
			if value != want {
				t.Fatalf("element %v Code = %d, want %d", indices, value, want)
			}
		}
	})

	validOneDimension := makeDescriptor(runtime.ArrayBound{Lower: 0, Upper: 1})
	truncatedDimension := append([]byte(nil), validOneDimension[:9]...)
	zeroCount := make([]byte, 10)
	binary.LittleEndian.PutUint16(zeroCount[:2], 1)
	upperOverflow := make([]byte, 10)
	binary.LittleEndian.PutUint16(upperOverflow[:2], 1)
	binary.LittleEndian.PutUint32(upperOverflow[2:6], 2)
	binary.LittleEndian.PutUint32(upperOverflow[6:10], uint32(int32(1<<31-1)))
	shortPayload := append(append([]byte(nil), validOneDimension...), make([]byte, layout.Size)...)
	cases := []struct {
		name string
		data []byte
	}{
		{name: "short rank", data: []byte{1}},
		{name: "zero rank", data: []byte{0, 0}},
		{name: "rank exceeds limit", data: []byte{61, 0}},
		{name: "truncated dimension descriptor", data: truncatedDimension},
		{name: "zero element dimension", data: zeroCount},
		{name: "upper bound overflows VBA Long", data: upperOverflow},
		{name: "truncated element payload", data: shortPayload},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, decodeErr := decodeVBAFileDynamicUDTArray(layout, defaultPoint, tc.data); decodeErr == nil {
				t.Fatal("dynamic UDT array decode error = nil, want malformed descriptor/payload error")
			}
		})
	}
}


// TestBinaryAndRandomGetMalformedFixedUDTArrayElementPreservesDestination
// verifies that a malformed later UDT-array element cannot commit earlier
// decoded elements or partially update the failing element.
// TestBinaryAndRandomGetMalformedNestedUDTArrayFieldPreservesDestination
// verifies failure atomicity for a fixed array of nested UDTs stored inside a
// parent UDT field.
func TestBinaryAndRandomGetMalformedNestedUDTArrayFieldPreservesDestination(t *testing.T) {
	for _, tt := range []struct {
		name string
		mode VBAFileMode
	}{
		{name: "Binary", mode: VBAFileBinary},
		{name: "Random", mode: VBAFileRandom},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			childLayout, err := NewVBAUDTLayout("NestedArrayElement", []VBAUDTFieldLayout{
				{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 2, Encoding: "ASCII"},
				{Name: "Code", Kind: runtime.LongKind, Offset: 2},
			})
			if err != nil {
				t.Fatal(err)
			}
			parentLayout, err := NewVBAUDTLayout("NestedArrayContainer", []VBAUDTFieldLayout{
				{
					Name: "Items", Kind: runtime.ArrayKind, Offset: 0,
					ArrayBounds: []runtime.ArrayBound{{Lower: -1, Upper: 0}},
					ElementKind: runtime.UserDefinedKind, ArrayElementNested: &childLayout,
				},
				{Name: "Tail", Kind: runtime.LongKind, Offset: 12},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterVBAUDTLayout(parentLayout); err != nil {
				t.Fatal(err)
			}

			defaultItem := runtime.UserDefinedValue("NestedArrayElement", map[string]runtime.Variant{
				"Label": runtime.String("zz"), "Code": runtime.Long(0),
			})
			items, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, defaultItem)
			if err != nil {
				t.Fatal(err)
			}
			for index, want := range map[int64]struct {
				label string
				code  int32
			}{-1: {label: "aa", code: 101}, 0: {label: "bb", code: 202}} {
				item := runtime.UserDefinedValue("NestedArrayElement", map[string]runtime.Variant{
					"Label": runtime.String(want.label), "Code": runtime.Long(want.code),
				})
				if err := items.SetArrayAt([]int64{index}, item); err != nil {
					t.Fatal(err)
				}
			}
			original := runtime.UserDefinedValue("NestedArrayContainer", map[string]runtime.Variant{
				"Items": items, "Tail": runtime.Long(909),
			})
			if err := ctx.Variables.Declare("record", original, false); err != nil {
				t.Fatal(err)
			}

			// First nested element is valid; the second has a malformed fixed
			// String byte. The final parent Long is valid and must not be committed.
			data := []byte{'o', 'k', 1, 0, 0, 0, 0xff, 'x', 2, 0, 0, 0, 3, 0, 0, 0}
			path := "malformed-nested-udt-array-field.bin"
			statement := "Get #142,, record"
			if tt.mode == VBAFileRandom {
				path = "malformed-nested-udt-array-field.dat"
				statement = "Get #142, 1, record"
			}
			fs.files[path] = &memoryVBAStream{data: data}
			if err := ctx.OpenFileNumber(142, path, tt.mode, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(142, len(data)); err != nil {
					t.Fatal(err)
				}
			}
			tokens, lexDiagnostics := lexer.New(statement).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 {
				t.Fatalf("parse diagnostics: %+v", parseDiagnostics)
			}
			if err := ctx.Execute(statements); err == nil {
				t.Fatal("Get parent UDT with malformed nested-array element error = nil")
			}

			got, err := ctx.Variables.Get("record")
			if err != nil {
				t.Fatal(err)
			}
			gotItems, err := got.Field("Items")
			if err != nil {
				t.Fatal(err)
			}
			bounds, err := gotItems.ArrayBounds()
			if err != nil {
				t.Fatal(err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
				t.Fatalf("nested Items bounds after failed Get = %#v, want [-1 To 0]", bounds)
			}
			for index, want := range map[int64]struct {
				label string
				code  int64
			}{-1: {label: "aa", code: 101}, 0: {label: "bb", code: 202}} {
				item, getErr := gotItems.ArrayAt([]int64{index})
				if getErr != nil {
					t.Fatal(getErr)
				}
				label, getErr := item.Field("Label")
				if getErr != nil {
					t.Fatal(getErr)
				}
				if value, _ := label.Text(); value != want.label {
					t.Fatalf("Items(%d).Label after failed Get = %q, want unchanged %q", index, value, want.label)
				}
				code, getErr := item.Field("Code")
				if getErr != nil {
					t.Fatal(getErr)
				}
				if value, _ := code.Int64(); value != want.code {
					t.Fatalf("Items(%d).Code after failed Get = %d, want unchanged %d", index, value, want.code)
				}
			}
			tail, err := got.Field("Tail")
			if err != nil {
				t.Fatal(err)
			}
			if value, _ := tail.Int64(); value != 909 {
				t.Fatalf("parent Tail after failed Get = %d, want unchanged 909", value)
			}
			position, err := ctx.openFiles[142].stream.Seek(0, io.SeekCurrent)
			if err != nil {
				t.Fatal(err)
			}
			if position != int64(len(data)) {
				t.Fatalf("%s stream position after failed nested-array Get = %d, want %d", tt.name, position, len(data))
			}
		})
	}
}

// TestBinaryAndRandomGetMalformedMultidimensionalNestedUDTArrayFieldPreservesDestination
// covers a malformed nested UDT element in a two-dimensional fixed array field.
func TestBinaryAndRandomGetMalformedMultidimensionalNestedUDTArrayFieldPreservesDestination(t *testing.T) {
	for _, tt := range []struct {
		name string
		mode VBAFileMode
	}{{"Binary", VBAFileBinary}, {"Random", VBAFileRandom}} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			child, err := NewVBAUDTLayout("NestedGridElement", []VBAUDTFieldLayout{
				{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 2, Encoding: "ASCII"},
				{Name: "Code", Kind: runtime.LongKind, Offset: 2},
			})
			if err != nil { t.Fatal(err) }
			bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 2}}
			parent, err := NewVBAUDTLayout("NestedGridContainer", []VBAUDTFieldLayout{
				{Name: "Items", Kind: runtime.ArrayKind, Offset: 0, ArrayBounds: bounds, ElementKind: runtime.UserDefinedKind, ArrayElementNested: &child},
				{Name: "Tail", Kind: runtime.LongKind, Offset: 12},
			})
			if err != nil { t.Fatal(err) }
			if err := ctx.RegisterVBAUDTLayout(parent); err != nil { t.Fatal(err) }
			defaultItem := runtime.UserDefinedValue("NestedGridElement", map[string]runtime.Variant{
				"Label": runtime.String("zz"), "Code": runtime.Long(0),
			})
			items, err := runtime.ArrayWithBounds(bounds, defaultItem)
			if err != nil { t.Fatal(err) }
			originalItems := []struct { row int64; label string; code int32 }{
				{row: -1, label: "aa", code: 101}, {row: 0, label: "bb", code: 202},
			}
			for _, entry := range originalItems {
				value := runtime.UserDefinedValue("NestedGridElement", map[string]runtime.Variant{
					"Label": runtime.String(entry.label), "Code": runtime.Long(entry.code),
				})
				if err := items.SetArrayAt([]int64{entry.row, 2}, value); err != nil { t.Fatal(err) }
			}
			original := runtime.UserDefinedValue("NestedGridContainer", map[string]runtime.Variant{
				"Items": items, "Tail": runtime.Long(909),
			})
			if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }

			// The later row contains an invalid fixed-String byte. The parent
			// trailing Long is valid but must not be committed after decode fails.
			data := []byte{'o', 'k', 1, 0, 0, 0, 0xff, 'x', 2, 0, 0, 0, 3, 0, 0, 0}
			path, statement := "malformed-nested-grid-field.bin", "Get #143,, record"
			if tt.mode == VBAFileRandom {
				path, statement = "malformed-nested-grid-field.dat", "Get #143, 1, record"
			}
			fs.files[path] = &memoryVBAStream{data: data}
			if err := ctx.OpenFileNumber(143, path, tt.mode, VBAFileRead); err != nil { t.Fatal(err) }
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(143, len(data)); err != nil { t.Fatal(err) }
			}
			tokens, lexDiagnostics := lexer.New(statement).Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
			if err := ctx.Execute(statements); err == nil { t.Fatal("Get with malformed multidimensional nested UDT array element error = nil") }

			got, err := ctx.Variables.Get("record")
			if err != nil { t.Fatal(err) }
			gotItems, err := got.Field("Items")
			if err != nil { t.Fatal(err) }
			gotBounds, err := gotItems.ArrayBounds()
			if err != nil { t.Fatal(err) }
			if len(gotBounds) != 2 || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
				t.Fatalf("Items bounds after failed Get = %#v, want %#v", gotBounds, bounds)
			}
			for _, want := range originalItems {
				item, getErr := gotItems.ArrayAt([]int64{want.row, 2})
				if getErr != nil { t.Fatal(getErr) }
				label, getErr := item.Field("Label")
				if getErr != nil { t.Fatal(getErr) }
				if value, _ := label.Text(); value != want.label {
					t.Fatalf("Items(%d, 2).Label after failed Get = %q, want %q", want.row, value, want.label)
				}
				code, getErr := item.Field("Code")
				if getErr != nil { t.Fatal(getErr) }
				if value, _ := code.Int64(); value != int64(want.code) {
					t.Fatalf("Items(%d, 2).Code after failed Get = %d, want %d", want.row, value, want.code)
				}
			}
			tail, err := got.Field("Tail")
			if err != nil { t.Fatal(err) }
			if value, _ := tail.Int64(); value != 909 { t.Fatalf("Tail after failed Get = %d, want 909", value) }
			position, err := ctx.openFiles[143].stream.Seek(0, io.SeekCurrent)
			if err != nil { t.Fatal(err) }
			if position != int64(len(data)) { t.Fatalf("%s stream position = %d, want %d", tt.name, position, len(data)) }
		})
	}
}

func TestBinaryAndRandomGetMalformedFixedUDTArrayElementPreservesDestination(t *testing.T) {
	for _, tt := range []struct {
		name string
		mode VBAFileMode
	}{
		{name: "Binary", mode: VBAFileBinary},
		{name: "Random", mode: VBAFileRandom},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			layout, err := NewVBAUDTLayout("MalformedFixedArrayPoint", []VBAUDTFieldLayout{
				{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 2, Encoding: "ASCII"},
				{Name: "Code", Kind: runtime.LongKind, Offset: 2},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
				t.Fatal(err)
			}
			defaultPoint := runtime.UserDefinedValue("MalformedFixedArrayPoint", map[string]runtime.Variant{
				"Label": runtime.String("zz"), "Code": runtime.Long(0),
			})
			points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, defaultPoint)
			if err != nil {
				t.Fatal(err)
			}
			for index, item := range map[int64]struct {
				label string
				code  int32
			}{-1: {label: "aa", code: 101}, 0: {label: "bb", code: 202}} {
				value := runtime.UserDefinedValue("MalformedFixedArrayPoint", map[string]runtime.Variant{
					"Label": runtime.String(item.label), "Code": runtime.Long(item.code),
				})
				if err := points.SetArrayAt([]int64{index}, value); err != nil {
					t.Fatal(err)
				}
			}
			if err := ctx.Variables.Declare("points", points, false); err != nil {
				t.Fatal(err)
			}
			cell, err := ctx.findVisibleVariable("points")
			if err != nil {
				t.Fatal(err)
			}
			cell.arrayDeclared = true
			cell.arrayFixed = true
			cell.arrayElementDefault = defaultPoint

			// The first six-byte UDT element is valid. The second has an
			// invalid ASCII byte in Label, followed by a valid Long field.
			data := []byte{'o', 'k', 1, 0, 0, 0, 0xff, 'x', 2, 0, 0, 0}
			path := "malformed-fixed-udt-array.bin"
			statement := "Get #141,, points"
			if tt.mode == VBAFileRandom {
				path = "malformed-fixed-udt-array.dat"
				statement = "Get #141, 1, points"
			}
			fs.files[path] = &memoryVBAStream{data: data}
			if err := ctx.OpenFileNumber(141, path, tt.mode, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(141, len(data)); err != nil {
					t.Fatal(err)
				}
			}
			tokens, lexDiagnostics := lexer.New(statement).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 {
				t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
			}
			if err := ctx.Execute(statements); err == nil {
				t.Fatal("Get fixed UDT array error = nil, want malformed fixed-String byte error")
			}

			got, err := ctx.Variables.Get("points")
			if err != nil {
				t.Fatal(err)
			}
			bounds, err := got.ArrayBounds()
			if err != nil {
				t.Fatal(err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
				t.Fatalf("bounds after failed Get = %#v, want [-1 To 0]", bounds)
			}
			for index, want := range map[int64]struct {
				label string
				code  int64
			}{-1: {label: "aa", code: 101}, 0: {label: "bb", code: 202}} {
				item, getErr := got.ArrayAt([]int64{index})
				if getErr != nil {
					t.Fatal(getErr)
				}
				label, getErr := item.Field("Label")
				if getErr != nil {
					t.Fatal(getErr)
				}
				if value, _ := label.Text(); value != want.label {
					t.Fatalf("points(%d).Label after failed Get = %q, want unchanged %q", index, value, want.label)
				}
				code, getErr := item.Field("Code")
				if getErr != nil {
					t.Fatal(getErr)
				}
				if value, _ := code.Int64(); value != want.code {
					t.Fatalf("points(%d).Code after failed Get = %d, want unchanged %d", index, value, want.code)
				}
			}
			position, err := ctx.openFiles[141].stream.Seek(0, io.SeekCurrent)
			if err != nil {
				t.Fatal(err)
			}
			if position != int64(len(data)) {
				t.Fatalf("%s stream position after failed fixed UDT array Get = %d, want %d", tt.name, position, len(data))
			}
		})
	}
}

func TestBinaryAndRandomGetPartialReadPreservesFixedUDTArrayDestination(t *testing.T) {
	for _, tt := range []struct {
		name string
		mode VBAFileMode
	}{
		{name: "Binary", mode: VBAFileBinary},
		{name: "Random", mode: VBAFileRandom},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			layout, err := NewVBAUDTLayout("ArrayReadPoint", []VBAUDTFieldLayout{
				{Name: "X", Kind: runtime.LongKind, Offset: 0},
				{Name: "Y", Kind: runtime.LongKind, Offset: 4},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
				t.Fatal(err)
			}
			defaultPoint := runtime.UserDefinedValue("ArrayReadPoint", map[string]runtime.Variant{
				"X": runtime.Long(0), "Y": runtime.Long(0),
			})
			points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, defaultPoint)
			if err != nil {
				t.Fatal(err)
			}
			for index, pair := range map[int64][2]int64{-1: {101, 102}, 0: {201, 202}} {
				value := runtime.UserDefinedValue("ArrayReadPoint", map[string]runtime.Variant{
					"X": runtime.Long(int32(pair[0])), "Y": runtime.Long(int32(pair[1])),
				})
				if err := points.SetArrayAt([]int64{index}, value); err != nil {
					t.Fatal(err)
				}
			}
			if err := ctx.Variables.Declare("points", points, false); err != nil {
				t.Fatal(err)
			}
			cell, err := ctx.findVisibleVariable("points")
			if err != nil {
				t.Fatal(err)
			}
			cell.arrayDeclared = true
			cell.arrayFixed = true
			cell.arrayElementDefault = defaultPoint

			path := "partial-fixed-udt-array.bin"
			if tt.mode == VBAFileRandom {
				path = "partial-fixed-udt-array.dat"
			}
			fs.files[path] = &memoryVBAStream{data: []byte{
				1, 0, 0, 0, 2, 0, 0, 0,
				3, 0, 0, 0, 4, 0, 0, 0,
			}}
			if err := ctx.OpenFileNumber(127, path, tt.mode, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(127, 16); err != nil {
					t.Fatal(err)
				}
			}
			ctx.openFiles[127].stream = prefixThenErrorReadVBAStream{
				VBAFileStream: ctx.openFiles[127].stream, limit: 10, err: io.EOF,
			}
			statement := "Get #127,, points"
			if tt.mode == VBAFileRandom {
				statement = "Get #127, 1, points"
			}
			tokens, lexDiagnostics := lexer.New(statement).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 {
				t.Fatalf("parse diagnostics: %+v", parseDiagnostics)
			}
			if err := ctx.Execute(statements); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("Get fixed UDT array error = %v, want io.ErrUnexpectedEOF", err)
			}

			got, err := ctx.Variables.Get("points")
			if err != nil {
				t.Fatal(err)
			}
			bounds, err := got.ArrayBounds()
			if err != nil {
				t.Fatal(err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
				t.Fatalf("array bounds after partial Get = %#v, want [-1 To 0]", bounds)
			}
			for index, want := range map[int64][2]int64{-1: {101, 102}, 0: {201, 202}} {
				item, getErr := got.ArrayAt([]int64{index})
				if getErr != nil {
					t.Fatal(getErr)
				}
				for fieldIndex, fieldName := range []string{"X", "Y"} {
					field, fieldErr := item.Field(fieldName)
					if fieldErr != nil {
						t.Fatal(fieldErr)
					}
					value, valueErr := field.Int64()
					if valueErr != nil {
						t.Fatal(valueErr)
					}
					wantValue := want[fieldIndex]
					if value != wantValue {
						t.Fatalf("points(%d).%s after partial Get = %d, want unchanged %d", index, fieldName, value, wantValue)
					}
				}
			}
		})
	}
}


func TestRandomGetDynamicUDTArrayMalformedDescriptorPreservesDestinationAndAdvancesRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	layout, err := NewVBAUDTLayout("MalformedDescriptorPoint", []VBAUDTFieldLayout{
		{Name: "Code", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	identity := "project:malformed:MalformedDescriptorPoint"
	defaultPoint := runtime.UserDefinedValueWithIdentity("MalformedDescriptorPoint", identity, map[string]runtime.Variant{
		"Code": runtime.Long(0),
	})
	points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -2, Upper: -1}}, defaultPoint)
	if err != nil {
		t.Fatal(err)
	}
	for index, code := range map[int64]int32{-2: 31, -1: 41} {
		value := runtime.UserDefinedValueWithIdentity("MalformedDescriptorPoint", identity, map[string]runtime.Variant{
			"Code": runtime.Long(code),
		})
		if err := points.SetArrayAt([]int64{index}, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Variables.Declare("points", points, false); err != nil {
		t.Fatal(err)
	}
	cell, err := ctx.findVisibleVariable("points")
	if err != nil {
		t.Fatal(err)
	}
	cell.arrayDeclared = true
	cell.arrayFixed = false
	cell.arrayElementDefault = defaultPoint

	// A zero-rank descriptor is malformed. The rest of the fixed-length
	// Random record is padding, and must still be consumed as one record.
	fs.files["random-dynamic-udt-zero-rank.dat"] = &memoryVBAStream{data: make([]byte, 12)}
	executeFileSource(t, ctx, `Open "random-dynamic-udt-zero-rank.dat" For Random Access Read As #128 Len = 12`)
	tokens, lexDiagnostics := lexer.New("Get #128, 1, points").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Random dynamic UDT array Get error = nil, want zero-rank descriptor error")
	}

	got, err := ctx.Variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := got.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -2, Upper: -1}) {
		t.Fatalf("bounds after malformed descriptor = %#v, want [-2 To -1]", bounds)
	}
	for index, wantCode := range map[int64]int64{-2: 31, -1: 41} {
		item, getErr := got.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		code, fieldErr := item.Field("Code")
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		if value, _ := code.Int64(); value != wantCode {
			t.Fatalf("points(%d).Code after malformed descriptor = %d, want unchanged %d", index, value, wantCode)
		}
		actualIdentity, identityErr := item.UserDefinedTypeIdentity()
		if identityErr != nil || actualIdentity != identity {
			t.Fatalf("points(%d) identity = %q, %v; want %q", index, actualIdentity, identityErr, identity)
		}
	}
	position, err := ctx.openFiles[128].stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if position != 12 {
		t.Fatalf("Random stream position after malformed descriptor = %d, want next record boundary 12", position)
	}
}


func TestRandomGetDynamicUDTArrayMalformedDescriptorMatrixPreservesDestination(t *testing.T) {
	cases := []struct {
		name       string
		descriptor []byte
	}{
		{name: "truncated rank", descriptor: []byte{1}},
		{name: "rank exceeds maximum", descriptor: []byte{61, 0}},
		{name: "truncated dimension descriptor", descriptor: []byte{1, 0, 2, 0}},
		{name: "zero dimension count", descriptor: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{name: "upper bound overflows VBA Long", descriptor: []byte{1, 0, 2, 0, 0, 0, 0xff, 0xff, 0xff, 0x7f}},
		{name: "multidimensional element count overflows", descriptor: []byte{2, 0, 0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0x80, 0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0x80}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			layout, err := NewVBAUDTLayout("DescriptorMatrixPoint", []VBAUDTFieldLayout{
				{Name: "Code", Kind: runtime.LongKind, Offset: 0},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
				t.Fatal(err)
			}
			identity := "project:matrix:DescriptorMatrixPoint"
			defaultPoint := runtime.UserDefinedValueWithIdentity("DescriptorMatrixPoint", identity, map[string]runtime.Variant{
				"Code": runtime.Long(0),
			})
			points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -3, Upper: -2}}, defaultPoint)
			if err != nil {
				t.Fatal(err)
			}
			for index, code := range map[int64]int32{-3: 51, -2: 61} {
				value := runtime.UserDefinedValueWithIdentity("DescriptorMatrixPoint", identity, map[string]runtime.Variant{
					"Code": runtime.Long(code),
				})
				if err := points.SetArrayAt([]int64{index}, value); err != nil {
					t.Fatal(err)
				}
			}
			if err := ctx.Variables.Declare("points", points, false); err != nil {
				t.Fatal(err)
			}
			cell, err := ctx.findVisibleVariable("points")
			if err != nil {
				t.Fatal(err)
			}
			cell.arrayDeclared = true
			cell.arrayFixed = false
			cell.arrayElementDefault = defaultPoint

			// The truncated-dimension case must be physically shorter than
			// its descriptor, not padded to a full record with zero bytes:
			// those padding bytes are valid descriptor data on the wire.
			recordLength := 26
			if tt.name == "truncated dimension descriptor" {
				recordLength = len(tt.descriptor)
			}
			record := make([]byte, recordLength)
			copy(record, tt.descriptor)
			filePath := "random-dynamic-udt-descriptor-matrix.dat"
			fs.files[filePath] = &memoryVBAStream{data: record}
			executeFileSource(t, ctx, fmt.Sprintf(`Open "random-dynamic-udt-descriptor-matrix.dat" For Random Access Read As #129 Len = %d`, recordLength))
			tokens, lexDiagnostics := lexer.New("Get #129, 1, points").Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 {
				t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
			}
			if err := ctx.Execute(statements); err == nil {
				t.Fatal("Get malformed descriptor error = nil, want an error")
			}

			got, err := ctx.Variables.Get("points")
			if err != nil {
				t.Fatal(err)
			}
			bounds, err := got.ArrayBounds()
			if err != nil {
				t.Fatal(err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -3, Upper: -2}) {
				t.Fatalf("bounds after malformed Get = %#v, want [-3 To -2]", bounds)
			}
			for index, wantCode := range map[int64]int64{-3: 51, -2: 61} {
				item, getErr := got.ArrayAt([]int64{index})
				if getErr != nil {
					t.Fatal(getErr)
				}
				code, fieldErr := item.Field("Code")
				if fieldErr != nil {
					t.Fatal(fieldErr)
				}
				if value, _ := code.Int64(); value != wantCode {
					t.Fatalf("points(%d).Code = %d, want unchanged %d", index, value, wantCode)
				}
				actualIdentity, identityErr := item.UserDefinedTypeIdentity()
				if identityErr != nil || actualIdentity != identity {
					t.Fatalf("points(%d) identity = %q, %v; want %q", index, actualIdentity, identityErr, identity)
				}
			}
			position, err := ctx.openFiles[129].stream.Seek(0, io.SeekCurrent)
			if err != nil {
				t.Fatal(err)
			}
			if position != int64(recordLength) {
				t.Fatalf("stream position after malformed Get = %d, want record boundary %d", position, recordLength)
			}
		})
	}
}


func TestRandomGetPutMultidimensionalDynamicUDTArrayFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["dynamic-matrix-points.dat"] = &memoryVBAStream{}
	layout, err := NewVBAUDTLayout("MatrixPoint", []VBAUDTFieldLayout{
		{Name: "Code", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	identity := "project:dynamic-matrix:MatrixPoint"
	defaultPoint := runtime.UserDefinedValueWithIdentity("MatrixPoint", identity, map[string]runtime.Variant{
		"Code": runtime.Long(0),
	})
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 3}}
	points, err := runtime.ArrayWithBounds(bounds, defaultPoint)
	if err != nil {
		t.Fatal(err)
	}
	want := map[[2]int64]int64{
		{-1, 2}: 12,
		{-1, 3}: 13,
		{0, 2}: 22,
		{0, 3}: 23,
	}
	for indices, code := range want {
		value := runtime.UserDefinedValueWithIdentity("MatrixPoint", identity, map[string]runtime.Variant{
			"Code": runtime.Long(int32(code)),
		})
		if err := points.SetArrayAt([]int64{indices[0], indices[1]}, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Variables.Declare("points", points, false); err != nil {
		t.Fatal(err)
	}
	cell, err := ctx.findVisibleVariable("points")
	if err != nil {
		t.Fatal(err)
	}
	cell.arrayDeclared = true
	cell.arrayFixed = false
	cell.arrayElementDefault = defaultPoint

	executeFileSource(t, ctx, "Open \"dynamic-matrix-points.dat\" For Random As #130 Len = 40\nPut #130, 1, points")
	encoded := fs.files["dynamic-matrix-points.dat"].data
	wantDescriptor := []byte{2, 0, 2, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 2, 0, 0, 0, 2, 0, 0, 0}
	if len(encoded) < 34 {
		t.Fatalf("dynamic UDT matrix record has %d bytes, want at least 34", len(encoded))
	}
	if !bytes.Equal(encoded[:len(wantDescriptor)], wantDescriptor) {
		t.Fatalf("dynamic UDT matrix descriptor = %x, want %x", encoded[:len(wantDescriptor)], wantDescriptor)
	}
	if err := ctx.assign("points", runtime.UnallocatedArrayWithDefault(defaultPoint), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Get #130, 1, points\nClose #130")
	got, err := ctx.Variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	gotBounds, err := got.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBounds) != len(bounds) {
		t.Fatalf("multidimensional bounds = %#v, want %#v", gotBounds, bounds)
	}
	for dimension := range bounds {
		if gotBounds[dimension] != bounds[dimension] {
			t.Fatalf("dimension %d bounds = %#v, want %#v", dimension+1, gotBounds[dimension], bounds[dimension])
		}
	}
	for indices, wantCode := range want {
		point, getErr := got.ArrayAt([]int64{indices[0], indices[1]})
		if getErr != nil {
			t.Fatal(getErr)
		}
		code, fieldErr := point.Field("Code")
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		if value, _ := code.Int64(); value != wantCode {
			t.Errorf("points(%d,%d).Code = %d, want %d", indices[0], indices[1], value, wantCode)
		}
		actualIdentity, identityErr := point.UserDefinedTypeIdentity()
		if identityErr != nil || actualIdentity != identity {
			t.Errorf("points(%d,%d) identity = %q, %v; want %q", indices[0], indices[1], actualIdentity, identityErr, identity)
		}
	}
}


func TestRandomGetPutDynamicUDTArrayWithNestedUDTFieldsFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["dynamic-nested-points.dat"] = &memoryVBAStream{}
	childLayout, err := NewVBAUDTLayout("Coordinate", []VBAUDTFieldLayout{
		{Name: "Value", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	childIdentity := "project:nested-dynamic:Coordinate"
	childLayout.TypeIdentity = childIdentity
	parentLayout, err := NewVBAUDTLayout("NestedPoint", []VBAUDTFieldLayout{
		{Name: "Position", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &childLayout},
		{Name: "Code", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(parentLayout); err != nil {
		t.Fatal(err)
	}
	identity := "project:nested-dynamic:NestedPoint"
	newPoint := func(position, code int32) runtime.Variant {
		child := runtime.UserDefinedValueWithIdentity("Coordinate", childIdentity, map[string]runtime.Variant{
			"Value": runtime.Long(position),
		})
		return runtime.UserDefinedValueWithIdentity("NestedPoint", identity, map[string]runtime.Variant{
			"Position": child,
			"Code": runtime.Long(code),
		})
	}
	defaultPoint := newPoint(0, 0)
	points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -2, Upper: -1}}, defaultPoint)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64][2]int64{-2: {101, 11}, -1: {202, 22}}
	for index, pair := range want {
		if err := points.SetArrayAt([]int64{index}, newPoint(int32(pair[0]), int32(pair[1]))); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Variables.Declare("points", points, false); err != nil {
		t.Fatal(err)
	}
	cell, err := ctx.findVisibleVariable("points")
	if err != nil {
		t.Fatal(err)
	}
	cell.arrayDeclared = true
	cell.arrayFixed = false
	cell.arrayElementDefault = defaultPoint

	executeFileSource(t, ctx, "Open \"dynamic-nested-points.dat\" For Random As #131 Len = 32\nPut #131, 1, points")
	encoded := fs.files["dynamic-nested-points.dat"].data
	if len(encoded) < 26 {
		t.Fatalf("nested dynamic UDT record length = %d, want at least 26", len(encoded))
	}
	wantDescriptor := []byte{1, 0, 2, 0, 0, 0, 0xfe, 0xff, 0xff, 0xff}
	if !bytes.Equal(encoded[:len(wantDescriptor)], wantDescriptor) {
		t.Fatalf("nested dynamic UDT descriptor = %x, want %x", encoded[:len(wantDescriptor)], wantDescriptor)
	}
	if err := ctx.assign("points", runtime.UnallocatedArrayWithDefault(defaultPoint), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Get #131, 1, points\nClose #131")
	got, err := ctx.Variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	gotBounds, err := got.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBounds) != 1 || gotBounds[0] != (runtime.ArrayBound{Lower: -2, Upper: -1}) {
		t.Fatalf("nested dynamic UDT bounds = %#v, want -2 To -1", gotBounds)
	}
	for index, pair := range want {
		point, getErr := got.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		position, fieldErr := point.Field("Position")
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		positionIdentity, identityErr := position.UserDefinedTypeIdentity()
		if identityErr != nil || positionIdentity != childIdentity {
			t.Fatalf("points(%d).Position identity = %q, %v; want %q", index, positionIdentity, identityErr, childIdentity)
		}
		positionValue, fieldErr := position.Field("Value")
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		code, fieldErr := point.Field("Code")
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		gotPosition, _ := positionValue.Int64()
		gotCode, _ := code.Int64()
		if gotPosition != pair[0] || gotCode != pair[1] {
			t.Errorf("points(%d) = nested value %d, code %d; want %d, %d", index, gotPosition, gotCode, pair[0], pair[1])
		}
		actualIdentity, identityErr := point.UserDefinedTypeIdentity()
		if identityErr != nil || actualIdentity != identity {
			t.Errorf("points(%d) identity = %q, %v; want %q", index, actualIdentity, identityErr, identity)
		}
	}
}


func TestRandomGetPutOmittedRecordUsesAndAdvancesCurrentRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["implicit-records.dat"] = &memoryVBAStream{}
	if err := ctx.Variables.Declare("value", runtime.Long(101), false); err != nil {
		t.Fatal(err)
	}

	executeFileSource(t, ctx, "Open \"implicit-records.dat\" For Random As #132 Len = 4\nPut #132, 1, value\nvalue = 202\nPut #132,, value\nvalue = 303\nPut #132,, value")
	if got := fs.files["implicit-records.dat"].data; !bytes.Equal(got, []byte{
		101, 0, 0, 0,
		202, 0, 0, 0,
		47, 1, 0, 0,
	}) {
		t.Fatalf("Random records = %v, want three consecutive Long records", got)
	}

	executeFileSource(t, ctx, "value = 0\nSeek #132, 1\nGet #132,, value")
	got, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 101 {
		t.Fatalf("first implicit Get value = %v, want 101", number)
	}
	executeFileSource(t, ctx, "Get #132,, value")
	got, err = ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 202 {
		t.Fatalf("second implicit Get value = %v, want 202", number)
	}
	executeFileSource(t, ctx, "Get #132,, value")
	got, err = ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 303 {
		t.Fatalf("third implicit Get value = %v, want 303", number)
	}
	if position, err := ctx.openFiles[132].stream.Seek(0, io.SeekCurrent); err != nil || position != 12 {
		t.Fatalf("stream position after implicit Gets = %d, %v; want 12", position, err)
	}
	if got, err := ctx.Loc(132); err != nil || got != 3 {
		t.Fatalf("Loc after three Random Gets = %d, %v; want record 3", got, err)
	}
}


func TestRandomGetExplicitRecordSetsNextImplicitRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["explicit-then-implicit.dat"] = &memoryVBAStream{}
	if err := ctx.Variables.Declare("value", runtime.Long(11), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"explicit-then-implicit.dat\" For Random As #133 Len = 4\nPut #133, 1, value\nvalue = 22\nPut #133, 2, value\nvalue = 33\nPut #133, 3, value")
	executeFileSource(t, ctx, "value = 0\nGet #133, 2, value")
	got, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 22 {
		t.Fatalf("explicit Get record 2 = %v, want 22", number)
	}
	executeFileSource(t, ctx, "Get #133,, value")
	got, err = ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 33 {
		t.Fatalf("implicit Get after explicit record 2 = %v, want record 3 value 33", number)
	}
	if position, err := ctx.openFiles[133].stream.Seek(0, io.SeekCurrent); err != nil || position != 12 {
		t.Fatalf("stream position after explicit+implicit Gets = %d, %v; want 12", position, err)
	}
	if got, err := ctx.Loc(133); err != nil || got != 3 {
		t.Fatalf("Loc after explicit+implicit Random Gets = %d, %v; want record 3", got, err)
	}
}


func TestRandomSeekSetsCurrentRecordForImplicitGet(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["seek-implicit-record.dat"] = &memoryVBAStream{data: []byte{
		11, 0, 0, 0,
		22, 0, 0, 0,
		33, 0, 0, 0,
	}}
	if err := ctx.Variables.Declare("value", runtime.Long(0), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"seek-implicit-record.dat\" For Random As #134 Len = 4\nSeek #134, 2\nGet #134,, value")
	got, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 22 {
		t.Fatalf("implicit Get after Seek #134, 2 = %v, want record 2 value 22", number)
	}
	executeFileSource(t, ctx, "Get #134,, value")
	got, err = ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 33 {
		t.Fatalf("second implicit Get after Seek = %v, want record 3 value 33", number)
	}
	if position, err := ctx.openFiles[134].stream.Seek(0, io.SeekCurrent); err != nil || position != 12 {
		t.Fatalf("stream position after Seek+implicit Gets = %d, %v; want 12", position, err)
	}
	if got, err := ctx.Loc(134); err != nil || got != 3 {
		t.Fatalf("Loc after Seek+implicit Random Gets = %d, %v; want record 3", got, err)
	}
}


// TestRandomPutExplicitRecordSetsNextImplicitRecord verifies that an
// explicit Random Put advances the file pointer to the following fixed record,
// even when the explicit record number is not the first record in the file.
// TestFileRecordNumberUsesLongLetCoercion pins the MS-VBAL requirement
// that explicit Get/Put record numbers are Let-coerced to Long before the
// mode-specific record/byte positioning is applied.
func TestFileRecordNumberUsesLongLetCoercion(t *testing.T) {
	t.Run("Random Put rounds midpoint to even Long", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-put-record-long-coercion.dat"
		fs.files[path] = &memoryVBAStream{}
		if err := ctx.Variables.Declare("value", runtime.Long(42), false); err != nil {
			t.Fatal(err)
		}
		executeFileSource(t, ctx, "Open \""+path+"\" For Random As #136 Len = 4\nPut #136, 2.5, value")
		want := []byte{0, 0, 0, 0, 42, 0, 0, 0}
		if got := fs.files[path].data; !bytes.Equal(got, want) {
			t.Fatalf("Put #136, 2.5 wrote %v, want record 2 bytes %v", got, want)
		}
	})

	t.Run("Binary Put rounds midpoint to even Long byte position", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "binary-put-position-long-coercion.dat"
		fs.files[path] = &memoryVBAStream{}
		if err := ctx.Variables.Declare("value", runtime.Long(42), false); err != nil {
			t.Fatal(err)
		}
		executeFileSource(t, ctx, "Open \""+path+"\" For Binary As #138\nPut #138, 2.5, value")
		want := []byte{0, 42, 0, 0, 0}
		if got := fs.files[path].data; !bytes.Equal(got, want) {
			t.Fatalf("Put #138, 2.5 wrote %v, want byte position 2 data %v", got, want)
		}
	})

	t.Run("Binary Get rounds midpoint to even Long byte position", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "binary-get-position-long-coercion.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{0, 42, 0, 0, 0}}
		if err := ctx.Variables.Declare("value", runtime.Long(0), false); err != nil {
			t.Fatal(err)
		}
		executeFileSource(t, ctx, "Open \""+path+"\" For Binary As #139\nGet #139, 2.5, value")
		got, err := ctx.Variables.Get("value")
		if err != nil { t.Fatal(err) }
		if number, _ := got.Int64(); number != 42 {
			t.Fatalf("Get #139, 2.5 = %v, want Long 42 from byte position 2", got)
		}
	})

	t.Run("Random Put rounds upper midpoint to even Long", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-put-record-upper-midpoint.dat"
		fs.files[path] = &memoryVBAStream{}
		if err := ctx.Variables.Declare("value", runtime.Long(42), false); err != nil {
			t.Fatal(err)
		}
		executeFileSource(t, ctx, "Open \""+path+"\" For Random As #145 Len = 4\nPut #145, 3.5, value")
		want := []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 42, 0, 0, 0}
		if got := fs.files[path].data; !bytes.Equal(got, want) {
			t.Fatalf("Put #145, 3.5 wrote %v, want record 4 bytes %v", got, want)
		}
	})

	t.Run("Random Put rejects records outside the positive Long range", func(t *testing.T) {
		for _, record := range []string{"0.4", "2147483648"} {
			t.Run(record, func(t *testing.T) {
				ctx, fs := newFileIOContext()
				path := "random-put-record-long-range-" + strings.ReplaceAll(record, ".", "_") + ".dat"
				original := []byte("........")
				stream := &memoryVBAStream{data: append([]byte(nil), original...), pos: 2}
				fs.files[path] = stream
				if err := ctx.OpenFileNumber(144, path, VBAFileRandom, VBAFileReadWrite); err != nil {
					t.Fatal(err)
				}
				if err := ctx.SetRandomRecordLength(144, 4); err != nil {
					t.Fatal(err)
				}
				if err := executeFileSourceResultForTest(ctx, "Put #144, "+record+", 42"); err == nil {
					t.Fatalf("Random Put accepted record argument %s outside the positive Long range", record)
				}
				if got := fs.files[path].data; !bytes.Equal(got, original) {
					t.Fatalf("file changed after rejected record %s: %v; want %v", record, got, original)
				}
				if position, err := stream.Seek(0, io.SeekCurrent); err != nil || position != 2 {
					t.Fatalf("cursor after rejected record %s = %d, %v; want unchanged 2", record, position, err)
				}
				if loc, err := ctx.Loc(144); err != nil || loc != 0 {
					t.Fatalf("Loc after rejected record %s = %d, %v; want unchanged 0", record, loc, err)
				}
				if err := ctx.CloseFileNumber(144); err != nil {
					t.Fatal(err)
				}
			})
		}
	})

	t.Run("Random Get rounds midpoint to even Long", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-get-record-long-coercion.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{
			11, 0, 0, 0,
			22, 0, 0, 0,
			33, 0, 0, 0,
		}}
		if err := ctx.Variables.Declare("value", runtime.Long(0), false); err != nil {
			t.Fatal(err)
		}
		executeFileSource(t, ctx, "Open \""+path+"\" For Random As #137 Len = 4\nGet #137, 2.5, value")
		got, err := ctx.Variables.Get("value")
		if err != nil { t.Fatal(err) }
		if number, _ := got.Int64(); number != 22 {
			t.Fatalf("Get #137, 2.5 = %v, want record 2 value 22 (ties-to-even)", got)
		}
	})
}

// TestSeekPositionUsesLongLetCoercion verifies Seek # applies the same
// Variant-to-Long conversion as Get and Put in both Random and Binary modes.
func TestSeekPositionUsesLongLetCoercion(t *testing.T) {
	t.Run("Random Seek rounds midpoint to even Long record", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-seek-record-long-coercion.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{
			11, 0, 0, 0,
			22, 0, 0, 0,
			33, 0, 0, 0,
		}}
		if err := ctx.Variables.Declare("value", runtime.Long(0), false); err != nil {
			t.Fatal(err)
		}
		executeFileSource(t, ctx, "Open \""+path+"\" For Random As #140 Len = 4\nSeek #140, 2.5\nGet #140,, value")
		got, err := ctx.Variables.Get("value")
		if err != nil { t.Fatal(err) }
		if number, _ := got.Int64(); number != 22 {
			t.Fatalf("Get after Seek #140, 2.5 = %v, want record 2 value 22", got)
		}
	})

	t.Run("Random Seek rounds upper midpoint to even Long record", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-seek-upper-midpoint-long-coercion.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{
			11, 0, 0, 0,
			22, 0, 0, 0,
			33, 0, 0, 0,
			44, 0, 0, 0,
		}}
		if err := ctx.Variables.Declare("value", runtime.Long(0), false); err != nil {
			t.Fatal(err)
		}
		executeFileSource(t, ctx, "Open \""+path+"\" For Random As #144 Len = 4\nSeek #144, 3.5\nGet #144,, value")
		got, err := ctx.Variables.Get("value")
		if err != nil {
			t.Fatal(err)
		}
		if number, _ := got.Int64(); number != 44 {
			t.Fatalf("Get after Random Seek #144, 3.5 = %v, want record 4 value 44", got)
		}
	})

	t.Run("Binary Seek rounds midpoint to even Long byte position", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "binary-seek-position-long-coercion.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{11, 22, 33, 44, 55}}
		if err := ctx.Variables.Declare("value", runtime.Byte(0), false); err != nil {
			t.Fatal(err)
		}
		executeFileSource(t, ctx, "Open \""+path+"\" For Binary As #141\nSeek #141, 2.5\nGet #141,, value")
		got, err := ctx.Variables.Get("value")
		if err != nil { t.Fatal(err) }
		if number, _ := got.Uint64(); number != 22 {
			t.Fatalf("Get after Seek #141, 2.5 = %v, want byte 22 at position 2", got)
		}
	})
}

// TestSeekPositionLongCoercionTiesAndRange verifies ties-to-even on the
// upper midpoint and rejects positions outside the positive VBA Long domain.
func TestSeekPositionLongCoercionTiesAndRange(t *testing.T) {
	t.Run("Binary Seek 3.5 rounds to byte 4", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "binary-seek-upper-midpoint.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{11, 22, 33, 44, 55}}
		if err := ctx.Variables.Declare("value", runtime.Byte(0), false); err != nil {
			t.Fatal(err)
		}
		executeFileSource(t, ctx, "Open \""+path+"\" For Binary As #142\nSeek #142, 3.5\nGet #142,, value")
		got, err := ctx.Variables.Get("value")
		if err != nil { t.Fatal(err) }
		if number, _ := got.Uint64(); number != 44 {
			t.Fatalf("Get after Seek #142, 3.5 = %v, want byte 44 at position 4", got)
		}
	})

	for _, position := range []string{"0.4", "2147483648"} {
		t.Run("reject position "+position, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "binary-seek-invalid-position.dat"
			stream := &memoryVBAStream{data: []byte{11, 22, 33}, pos: 1}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(143, path, VBAFileBinary, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if err := executeFileSourceResultForTest(ctx, "Seek #143, "+position); err == nil {
				t.Fatalf("Seek #143, %s should fail after Long coercion/range validation", position)
			}
			if got, err := stream.Seek(0, io.SeekCurrent); err != nil || got != 1 {
				t.Fatalf("cursor after rejected Seek = %d, %v; want unchanged 1", got, err)
			}
			if got, err := ctx.LOF(143); err != nil || got != 3 {
				t.Fatalf("LOF after rejected Seek = %d, %v; want unchanged 3", got, err)
			}
		})
	}
}

func TestBinarySeekExtendsWritableFileToSelectedByte(t *testing.T) {
	for _, access := range []VBAFileAccess{VBAFileReadWrite, VBAFileWrite} {
		name := "read-write"
		if access == VBAFileWrite {
			name = "write-only"
		}
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "binary-seek-extends-" + name + ".dat"
			stream := &memoryVBAStream{data: []byte("ABCD")}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(149, path, VBAFileBinary, access); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[149]
			file.lastLoc = 2
			file.lastGetIncomplete = true
			if err := executeFileSourceResultForTest(ctx, "Seek #149, 9"); err != nil {
				t.Fatalf("Seek to Binary byte 9: %v", err)
			}
			if got, err := ctx.LOF(149); err != nil || got != 9 {
				t.Fatalf("LOF after Binary Seek to byte 9 = %d, %v; want 9", got, err)
			}
			if got, err := ctx.Loc(149); err != nil || got != 2 {
				t.Fatalf("Loc after Binary Seek = %d, %v; want last completed Get/Put position 2", got, err)
			}
			if got, err := stream.Seek(0, io.SeekCurrent); err != nil || got != 8 {
				t.Fatalf("cursor after Binary Seek = %d, %v; want byte offset 8", got, err)
			}
			if eof, err := ctx.EOF(149); err != nil || !eof {
				t.Fatalf("EOF after Binary Seek = %v, %v; want prior incomplete-Get state true", eof, err)
			}
			if err := ctx.CloseFileNumber(149); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBinarySeekDoesNotExtendReadOnlyFile(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-seek-read-only-no-extension.dat"
	stream := &memoryVBAStream{data: []byte("ABCD")}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(150, path, VBAFileBinary, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[150]
	file.lastLoc = 3
	file.lastGetIncomplete = false
	if err := executeFileSourceResultForTest(ctx, "Seek #150, 9"); err != nil {
		t.Fatalf("read-only Seek to Binary byte 9: %v", err)
	}
	if got, err := ctx.LOF(150); err != nil || got != 4 {
		t.Fatalf("LOF after read-only Binary Seek = %d, %v; want unchanged 4", got, err)
	}
	if got, err := ctx.Loc(150); err != nil || got != 3 {
		t.Fatalf("Loc after read-only Binary Seek = %d, %v; want 3", got, err)
	}
	if got, err := stream.Seek(0, io.SeekCurrent); err != nil || got != 8 {
		t.Fatalf("cursor after read-only Binary Seek = %d, %v; want 8", got, err)
	}
	if eof, err := ctx.EOF(150); err != nil || eof {
		t.Fatalf("EOF after read-only Binary Seek = %v, %v; want false", eof, err)
	}
	if err := ctx.CloseFileNumber(150); err != nil {
		t.Fatal(err)
	}
}

func TestRandomSeekExtendsWritableFileToSelectedRecord(t *testing.T) {
	for _, access := range []VBAFileAccess{VBAFileReadWrite, VBAFileWrite} {
		name := "read-write"
		if access == VBAFileWrite {
			name = "write-only"
		}
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "random-seek-extends-" + name + ".dat"
			fs.files[path] = &memoryVBAStream{data: []byte("ABCD")}
			if err := ctx.OpenFileNumber(147, path, VBAFileRandom, access); err != nil {
				t.Fatal(err)
			}
			if err := ctx.SetRandomRecordLength(147, 4); err != nil {
				t.Fatal(err)
			}
			if err := executeFileSourceResultForTest(ctx, "Seek #147, 3"); err != nil {
				t.Fatalf("Seek to Random record 3: %v", err)
			}
			if got, err := ctx.LOF(147); err != nil || got != 12 {
				t.Fatalf("LOF after Random Seek to record 3 = %d, %v; want 12", got, err)
			}
			if got, err := ctx.Loc(147); err != nil || got != 0 {
				t.Fatalf("Loc after Random Seek to record 3 = %d, %v; want 0 before any successful Get/Put", got, err)
			}
			if got, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || got != 8 {
				t.Fatalf("cursor after Random Seek to record 3 = %d, %v; want byte offset 8", got, err)
			}
			if err := ctx.CloseFileNumber(147); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRandomSeekDoesNotExtendReadOnlyFile(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-seek-read-only-no-extension.dat"
	stream := &memoryVBAStream{data: []byte("ABCD")}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(148, path, VBAFileRandom, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(148, 4); err != nil {
		t.Fatal(err)
	}
	if err := executeFileSourceResultForTest(ctx, "Seek #148, 3"); err != nil {
		t.Fatalf("read-only Seek to record 3: %v", err)
	}
	if got, err := ctx.LOF(148); err != nil || got != 4 {
		t.Fatalf("LOF after read-only Random Seek = %d, %v; want unchanged 4", got, err)
	}
	if got, err := stream.Seek(0, io.SeekCurrent); err != nil || got != 8 {
		t.Fatalf("cursor after read-only Random Seek = %d, %v; want 8", got, err)
	}
	if err := ctx.CloseFileNumber(148); err != nil {
		t.Fatal(err)
	}
}

func TestRandomSeekRejectsInvalidLongPositionWithoutExtendingFile(t *testing.T) {
	for _, position := range []string{"0.4", "2147483648"} {
		t.Run("reject position "+position, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "random-seek-invalid-position.dat"
			stream := &memoryVBAStream{data: []byte("abcdefgh"), pos: 3}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(143, path, VBAFileRandom, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if err := ctx.SetRandomRecordLength(143, 4); err != nil {
				t.Fatal(err)
			}
			if _, err := stream.Seek(3, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			if err := executeFileSourceResultForTest(ctx, "Seek #143, "+position); err == nil {
				t.Fatalf("Random Seek #143, %s should fail after Long coercion/range validation", position)
			}
			if got, err := stream.Seek(0, io.SeekCurrent); err != nil || got != 3 {
				t.Fatalf("cursor after rejected Random Seek = %d, %v; want unchanged 3", got, err)
			}
			if got, err := ctx.LOF(143); err != nil || got != 8 {
				t.Fatalf("LOF after rejected Random Seek = %d, %v; want unchanged 8", got, err)
			}
			if got, err := ctx.Loc(143); err != nil || got != 0 {
				t.Fatalf("Loc after rejected Random Seek = %d, %v; want unchanged 0", got, err)
			}
			if err := ctx.CloseFileNumber(143); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRandomPutExplicitRecordSetsNextImplicitRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["explicit-put-then-implicit.dat"] = &memoryVBAStream{}
	if err := ctx.Variables.Declare("value", runtime.Long(33), false); err != nil {
		t.Fatal(err)
	}

	executeFileSource(t, ctx, "Open \"explicit-put-then-implicit.dat\" For Random As #135 Len = 4\nPut #135, 3, value\nvalue = 44\nPut #135,, value")
	want := []byte{
		0, 0, 0, 0,
		0, 0, 0, 0,
		33, 0, 0, 0,
		44, 0, 0, 0,
	}
	if got := fs.files["explicit-put-then-implicit.dat"].data; !bytes.Equal(got, want) {
		t.Fatalf("Random records after explicit+implicit Put = %v, want %v", got, want)
	}
	if position, err := ctx.openFiles[135].stream.Seek(0, io.SeekCurrent); err != nil || position != 16 {
		t.Fatalf("stream position after explicit+implicit Put = %d, %v; want 16", position, err)
	}
	if got, err := ctx.Loc(135); err != nil || got != 4 {
		t.Fatalf("Loc after explicit+implicit Random Puts = %d, %v; want record 4", got, err)
	}

	// Seek selects the next implicit Put record from the physical file pointer.
	executeFileSource(t, ctx, "Seek #135, 6\nvalue = 55\nPut #135,, value")
	want = append(want, 0, 0, 0, 0, 55, 0, 0, 0)
	if got := fs.files["explicit-put-then-implicit.dat"].data; !bytes.Equal(got, want) {
		t.Fatalf("Random records after Seek+implicit Put = %v, want %v", got, want)
	}
	if position, err := ctx.openFiles[135].stream.Seek(0, io.SeekCurrent); err != nil || position != 24 {
		t.Fatalf("stream position after Seek+implicit Put = %d, %v; want 24", position, err)
	}
	if got, err := ctx.Loc(135); err != nil || got != 6 {
		t.Fatalf("Loc after Seek+implicit Put = %d, %v; want record 6", got, err)
	}
}


func TestRandomPutOversizedRecordPreservesFilePointerAndContents(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-oversized-put-preserves-position.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("abcdefgh")}
	if err := ctx.OpenFileNumber(118, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(118, 4); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[118]
	if err := seekVBAStreamStart(file.stream, 3); err != nil {
		t.Fatal(err)
	}

	err := ctx.PutFileRecord(118, 1, []byte("TOO-LONG"))
	if !errors.Is(err, ErrBadRecordLength) {
		t.Fatalf("PutFileRecord oversized payload error = %v, want ErrBadRecordLength", err)
	}
	if got, want := string(fs.files[path].data), "abcdefgh"; got != want {
		t.Fatalf("file contents after rejected Put = %q, want unchanged %q", got, want)
	}
	position, seekErr := file.stream.Seek(0, io.SeekCurrent)
	if seekErr != nil {
		t.Fatal(seekErr)
	}
	if position != 3 {
		t.Fatalf("file pointer after rejected oversized Put = %d, want unchanged position 3", position)
	}
}


func TestBinaryPutPartialWriteUpdatesLocToLastAcceptedByte(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-partial-put-loc.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("......")}
	if err := ctx.OpenFileNumber(136, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[136]
	file.stream = prefixThenErrorVBAStream{VBAFileStream: file.stream, limit: 2, err: io.ErrClosedPipe}
	position := int64(2)
	err := ctx.PutFileBytes(136, &position, []byte("ABCD"))
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("Binary Put partial write error = %v; want io.ErrClosedPipe", err)
	}
	if got, err := ctx.Loc(136); err != nil || got != 3 {
		t.Fatalf("Loc after partial Binary Put at byte 2 = %d, %v; want last accepted byte 3", got, err)
	}
}


func TestPutUDTUsesRegisteredDeclarationStreamLayout(t *testing.T) {
	for _, mode := range []struct { name string; open string }{
		{name: "Random", open: "Open \"stream-udt-random.dat\" For Random Access Read Write As #201 Len = 16"},
		{name: "Binary", open: "Open \"stream-udt-binary.dat\" For Binary Access Read Write As #201"},
	} {
		t.Run(mode.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "stream-udt-" + strings.ToLower(mode.name) + ".dat"
			fs.files[path] = &memoryVBAStream{}
			module := &ast.Module{Name: "StreamPut" + mode.name, Declarations: []ast.Declaration{&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{{Name: "First", Type: &ast.TypeReference{Name: "Long"}}, {Name: "Second", Type: &ast.TypeReference{Name: "Byte"}}}}}}
			if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
			layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
			if err != nil { t.Fatal(err) }
			if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
			value := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{"First": runtime.Long(0x01020304), "Second": runtime.Byte(0x05)})
			if err := ctx.Variables.Declare("value", value, false); err != nil { t.Fatal(err) }
			open := strings.ReplaceAll(mode.open, "stream-udt-random.dat", path)
			open = strings.ReplaceAll(open, "stream-udt-binary.dat", path)
			executeFileSource(t, ctx, open+"\nPut #201, 1, value")
			want := []byte{4, 3, 2, 1, 5}
			if mode.name == "Random" { want = append(want, make([]byte, 11)...) }
			if got := fs.files[path].data; !bytes.Equal(got, want) { t.Fatalf("UDT Put bytes = %v, want %v", got, want) }
		})
	}
}


func TestRandomGetPutUDTStreamLayoutFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["stream-roundtrip.dat"] = &memoryVBAStream{}
	module := &ast.Module{Name: "StreamRoundTrip", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "First", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Second", Type: &ast.TypeReference{Name: "Byte"}},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil {
		t.Fatal(err)
	}
	value := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
		"First": runtime.Long(0x01020304), "Second": runtime.Byte(5),
	})
	if err := ctx.Variables.Declare("record", value, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \"stream-roundtrip.dat\" For Random Access Read Write As #202 Len = 16\nPut #202, 1, record\nrecord.First = 0\nrecord.Second = 0\nGet #202, 1, record\nClose #202")
	// Assert the wire decoder independently from variable assignment. This
	// separates a field-offset/codec regression from a later UDT commit issue.
	decodedFields, consumed, decodeErr := layout.DecodeRandom(fs.files["stream-roundtrip.dat"].data)
	if decodeErr != nil {
		t.Fatalf("decode Random stream UDT record: %v; bytes=%v", decodeErr, fs.files["stream-roundtrip.dat"].data)
	}
	decodedSecond, fieldErr := decodedFields["Second"].Uint64()
	if fieldErr != nil || decodedSecond != 5 || consumed != 5 {
		t.Fatalf("Random stream UDT decoder = Second:%d consumed:%d err:%v; want Second:5 consumed:5; fields=%v bytes=%v", decodedSecond, consumed, fieldErr, decodedFields, fs.files["stream-roundtrip.dat"].data)
	}
	got, err := ctx.Variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	first, err := got.Field("First")
	if err != nil {
		t.Fatal(err)
	}
	firstValue, _ := first.Int64()
	second, err := got.Field("Second")
	if err != nil {
		t.Fatal(err)
	}
	secondValue, secondValueErr := second.Uint64()
	gotIdentity, _ := got.UserDefinedTypeIdentity()
	if firstValue != 0x01020304 || secondValueErr != nil || secondValue != 5 || gotIdentity != layout.TypeIdentity {
		t.Fatalf("Random stream UDT Get = (%d, %d), byte err=%v, identity %q; record bytes %v; layout fields %+v", firstValue, secondValue, secondValueErr, gotIdentity, fs.files["stream-roundtrip.dat"].data, layout.Fields)
	}
	if len(fs.files["stream-roundtrip.dat"].data) != 16 {
		t.Fatalf("Random record length = %d, want 16", len(fs.files["stream-roundtrip.dat"].data))
	}
}


func TestRandomGetUDTStreamTruncationPreservesDestination(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["stream-truncated.dat"] = &memoryVBAStream{data: []byte{4, 3, 2}}
	module := &ast.Module{Name: "StreamTruncated", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "First", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Second", Type: &ast.TypeReference{Name: "Byte"}},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
	if err != nil { t.Fatal(err) }
	if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
	original := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
		"First": runtime.Long(77), "Second": runtime.Byte(88),
	})
	if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
	source := "Open \"stream-truncated.dat\" For Random Access Read Write As #203 Len = 16\nGet #203, 1, record"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
	getErr := ctx.Execute(statements)
	if getErr == nil { t.Fatal("truncated UDT Get unexpectedly succeeded") }
	got, err := ctx.Variables.Get("record")
	if err != nil { t.Fatal(err) }
	first, _ := got.Field("First")
	firstValue, _ := first.Int64()
	second, _ := got.Field("Second")
	secondValue, secondValueErr := second.Uint64()
	if firstValue != 77 || secondValueErr != nil || secondValue != 88 {
		t.Fatalf("truncated Get changed destination: (%d, %d), want (77, 88); Byte err=%v; Get err=%v; incomplete=%v; Loc=%d; stream bytes=%v", firstValue, secondValue, secondValueErr, getErr, ctx.openFiles[203].lastGetIncomplete, ctx.openFiles[203].lastLoc, fs.files["stream-truncated.dat"].data)
	}
	if !ctx.openFiles[203].lastGetIncomplete {
		t.Fatal("truncated Random Get did not mark the last Get incomplete")
	}
	eof, err := ctx.EOF(203)
	if err != nil || !eof {
		t.Fatalf("EOF after physically truncated Random UDT Get = %v, err=%v; want true", eof, err)
	}
	if loc, locErr := ctx.Loc(203); locErr != nil || loc != 0 {
		t.Fatalf("Loc after incomplete first Random UDT Get = %d, err=%v; want unchanged initial Loc 0", loc, locErr)
	}
	position, err := ctx.openFiles[203].stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if position != 3 {
		t.Fatalf("truncated Random Get cursor = %d, want 3 after consuming available bytes", position)
	}
	if len(fs.files["stream-truncated.dat"].data) != 3 {
		t.Fatalf("truncated source unexpectedly changed: %v", fs.files["stream-truncated.dat"].data)
	}

	// A rejected oversized Put must not publish a new Loc or disturb the
	// incomplete-Get state. The record-length check occurs before seeking.
	if err := ctx.PutFileRecord(203, 2, make([]byte, 17)); !errors.Is(err, ErrBadRecordLength) {
		t.Fatalf("oversized Random Put error = %v, want ErrBadRecordLength", err)
	}
	if eof, err := ctx.EOF(203); err != nil || !eof {
		t.Fatalf("EOF after rejected Random Put = %v, err=%v; want true", eof, err)
	}
	if loc, err := ctx.Loc(203); err != nil || loc != 0 {
		t.Fatalf("Loc after rejected Random Put = %d, err=%v; want unchanged initial Loc 0", loc, err)
	}
	position, err = ctx.openFiles[203].stream.Seek(0, io.SeekCurrent)
	if err != nil || position != 3 {
		t.Fatalf("cursor after rejected Random Put = %d, err=%v; want unchanged position 3", position, err)
	}

	// A successful Put is not a Get: it updates Loc to the written record but
	// must not clear EOF's state for the previous physically incomplete Get.
	executeFileSource(t, ctx, "record.First = 0\nrecord.Second = 0\nPut #203, 2, record")
	eof, err = ctx.EOF(203)
	if err != nil || !eof {
		t.Fatalf("EOF after Random Put following truncated Get = %v, err=%v; want true", eof, err)
	}
	if ctx.openFiles[203].lastGetIncomplete == false {
		t.Fatal("Random Put cleared the incomplete status of the previous Get")
	}
	if loc, locErr := ctx.Loc(203); locErr != nil || loc != 2 {
		t.Fatalf("Loc after Random Put to record 2 = %d, err=%v; want record 2", loc, locErr)
	}
	position, err = ctx.openFiles[203].stream.Seek(0, io.SeekCurrent)
	if err != nil || position != 32 {
		t.Fatalf("cursor after Random Put to record 2 = %d, err=%v; want 32", position, err)
	}

	// Seeking to a writable later Random record extends the file with zero
	// bytes, but does not itself supersede the last Get for EOF purposes.
	executeFileSource(t, ctx, "Seek #203, 2")
	eof, err = ctx.EOF(203)
	if err != nil || !eof {
		t.Fatalf("EOF after Seek but before another Get = %v, err=%v; want true", eof, err)
	}
	if !ctx.openFiles[203].lastGetIncomplete {
		t.Fatal("Seek alone cleared the incomplete status of the last Get")
	}
	if loc, locErr := ctx.Loc(203); locErr != nil || loc != 2 {
		t.Fatalf("Loc after Seek but before another Get = %d, err=%v; want previous completed Put record 2", loc, locErr)
	}
	position, err = ctx.openFiles[203].stream.Seek(0, io.SeekCurrent)
	if err != nil || position != 16 {
		t.Fatalf("cursor after Seek to record 2 = %d, err=%v; want 16", position, err)
	}

	// A subsequent complete Get supersedes the incomplete Get state.
	executeFileSource(t, ctx, "Get #203, 2, record")
	eof, err = ctx.EOF(203)
	if err != nil || eof {
		t.Fatalf("EOF after successful Random UDT recovery Get = %v, err=%v; want false", eof, err)
	}
	if ctx.openFiles[203].lastGetIncomplete {
		t.Fatal("successful complete Random UDT Get left lastGetIncomplete set")
	}
	if loc, locErr := ctx.Loc(203); locErr != nil || loc != 2 {
		t.Fatalf("Loc after successful Random UDT recovery Get = %d, err=%v; want record 2", loc, locErr)
	}
	position, err = ctx.openFiles[203].stream.Seek(0, io.SeekCurrent)
	if err != nil || position != 21 {
		t.Fatalf("cursor after successful Random UDT recovery Get = %d, err=%v; want 21", position, err)
	}
	got, err = ctx.Variables.Get("record")
	if err != nil { t.Fatal(err) }
	first, _ = got.Field("First")
	firstValue, _ = first.Int64()
	second, _ = got.Field("Second")
	secondValue, _ = second.Uint64()
	if firstValue != 0 || secondValue != 0 {
		t.Fatalf("successful recovery Get decoded (%d, %d), want zero-filled record (0, 0)", firstValue, secondValue)
	}
}


func TestBinaryGetPutUDTStreamLayoutFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["stream-binary.dat"] = &memoryVBAStream{data: []byte{0xAA, 0xBB, 0, 0, 0, 0, 0, 0xCC}}
	module := &ast.Module{Name: "BinaryStreamRoundTrip", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "First", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Second", Type: &ast.TypeReference{Name: "Byte"}},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
	if err != nil { t.Fatal(err) }
	if len(layout.Fields) != 2 || layout.Fields[0].Kind != runtime.LongKind || layout.Fields[1].Kind != runtime.ByteKind {
		t.Fatalf("Binary UDT stream fields = %#v, want consecutive Long and Byte", layout.Fields)
	}
	if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
	decodedFields, decodedWidth, decodeErr := layout.DecodeBinary([]byte{4, 3, 2, 1, 5, 0xCC})
	if decodeErr != nil { t.Fatalf("direct Binary UDT decode: %v", decodeErr) }
	decodedSecond, fieldErr := decodedFields["Second"].Uint64()
	if fieldErr != nil || decodedSecond != 5 || decodedWidth != 5 {
		t.Fatalf("direct Binary UDT decode = Second %d, width %d, err %v; want 5 and 5", decodedSecond, decodedWidth, fieldErr)
	}
	original := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
		"First": runtime.Long(0x01020304), "Second": runtime.Byte(5),
	})
	if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
	executeFileSource(t, ctx, "Open \"stream-binary.dat\" For Binary Access Read Write As #204\nPut #204, 3, record")
	if want := []byte{0xAA, 0xBB, 4, 3, 2, 1, 5, 0xCC}; !bytes.Equal(fs.files["stream-binary.dat"].data, want) {
		t.Fatalf("Binary UDT Put bytes = %x, want %x", fs.files["stream-binary.dat"].data, want)
	}
	executeFileSource(t, ctx, "record.First = 0\nrecord.Second = 0\nGet #204, 3, record")
	got, err := ctx.Variables.Get("record")
	if err != nil { t.Fatal(err) }
	first, _ := got.Field("First"); firstValue, _ := first.Int64()
	second, _ := got.Field("Second"); secondValue, secondErr := second.Uint64()
	if secondErr != nil { t.Fatalf("Binary UDT Get Second kind/value: %v", secondErr) }
	if firstValue != 0x01020304 || secondValue != 5 { t.Fatalf("Binary UDT Get = (%d, %d)", firstValue, secondValue) }
	position, err := ctx.SeekFileNumber(204, nil)
	if err != nil { t.Fatal(err) }
	if position != 8 { t.Fatalf("Binary cursor = %d, want 8 (next 1-based byte after reading 5 bytes from position 3)", position) }
}

func TestBinaryGetUDTStreamTruncationPreservesDestinationAndCursor(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["stream-binary-short.dat"] = &memoryVBAStream{data: []byte{0xAA, 0xBB, 4, 3, 2}}
	module := &ast.Module{Name: "BinaryStreamTruncated", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "First", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Second", Type: &ast.TypeReference{Name: "Byte"}},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
	if err != nil { t.Fatal(err) }
	if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
	original := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
		"First": runtime.Long(77), "Second": runtime.Byte(88),
	})
	if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
	source := "Open \"stream-binary-short.dat\" For Binary Access Read Write As #205\nGet #205, 3, record"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
	if err := ctx.Execute(statements); err == nil { t.Fatal("truncated Binary UDT Get unexpectedly succeeded") }
	got, err := ctx.Variables.Get("record")
	if err != nil { t.Fatal(err) }
	first, err := got.Field("First")
	if err != nil { t.Fatal(err) }
	firstValue, err := first.Int64()
	if err != nil { t.Fatal(err) }
	second, err := got.Field("Second")
	if err != nil { t.Fatal(err) }
	if equal, compareErr := second.Equal(runtime.Byte(88)); compareErr != nil || !equal {
		t.Fatalf("truncated Binary Get changed destination Second: %v, want Byte(88) (equal=%v err=%v)", second, equal, compareErr)
	}
	if firstValue != 77 { t.Fatalf("truncated Binary Get changed destination First: %d, want 77", firstValue) }
	position, err := ctx.SeekFileNumber(205, nil)
	if err != nil { t.Fatal(err) }
	if position != 1 { t.Fatalf("failed Binary Get moved cursor to %d, want 1", position) }
	if ctx.openFiles[205].lastGetIncomplete { t.Fatal("staged malformed UDT decode must not mark low-level Get incomplete") }
	if !bytes.Equal(fs.files["stream-binary-short.dat"].data, []byte{0xAA, 0xBB, 4, 3, 2}) { t.Fatalf("Binary Get modified source bytes: %x", fs.files["stream-binary-short.dat"].data) }
}


func TestBinaryGetPutUDTVariantAndDynamicArrayMembersFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["stream-binary-complex.dat"] = &memoryVBAStream{data: append([]byte{0xAA, 0xBB}, append(make([]byte, 126), 0xCC)...)}
	module := &ast.Module{Name: "BinaryComplexStream", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "Payload", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
			{Name: "Tail", Type: &ast.TypeReference{Name: "Byte"}},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
	if err != nil { t.Fatal(err) }
	if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
	values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	for i, value := range []int32{11, 22, 33} {
		if err := values.SetArrayAt([]int64{int64(i-1)}, runtime.Long(value)); err != nil { t.Fatal(err) }
	}
	original := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
		"Payload": runtime.Currency(12345), "Values": values, "Tail": runtime.Byte(9),
	})
	if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
	executeFileSource(t, ctx, "Open \"stream-binary-complex.dat\" For Binary Access Read Write As #206\nPut #206, 3, record\nrecord.Payload = 0\nrecord.Tail = 0\nGet #206, 3, record")
	got, err := ctx.Variables.Get("record")
	if err != nil { t.Fatal(err) }
	payload, err := got.Field("Payload")
	if err != nil { t.Fatal(err) }
	if equal, err := payload.Equal(runtime.Currency(12345)); err != nil || !equal { t.Fatalf("Payload = %v, equal=%v, err=%v", payload, equal, err) }
	gotValues, err := got.Field("Values")
	if err != nil { t.Fatal(err) }
	bounds, err := gotValues.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 1}) { t.Fatalf("Values bounds = %#v", bounds) }
	for i, want := range []int32{11, 22, 33} {
		value, err := gotValues.ArrayAt([]int64{int64(i-1)})
		if err != nil { t.Fatal(err) }
		if equal, err := value.Equal(runtime.Long(want)); err != nil || !equal { t.Errorf("Values(%d) = %v, want %d (equal=%v err=%v)", i-1, value, want, equal, err) }
	}
	tail, err := got.Field("Tail")
	if err != nil { t.Fatal(err) }
	if equal, err := tail.Equal(runtime.Byte(9)); err != nil || !equal { t.Fatalf("Tail = %v, equal=%v, err=%v", tail, equal, err) }
	data := fs.files["stream-binary-complex.dat"].data
	if len(data) < 129 { t.Fatalf("Binary Put unexpectedly shortened stream to %d bytes", len(data)) }
	if !bytes.Equal(data[:2], []byte{0xAA, 0xBB}) { t.Fatalf("Binary Put changed prefix: %x", data[:2]) }
	if data[128] != 0xCC { t.Fatalf("Binary Put changed trailing sentinel at byte 129: %x", data[128]) }
}


func TestBinaryGetPutUDTFixedArrayAndNestedUDTMembersFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	initialData := make([]byte, 129)
	initialData[0], initialData[1], initialData[128] = 0xAA, 0xBB, 0xCC
	fs.files["stream-binary-nested.dat"] = &memoryVBAStream{data: initialData}
	module := &ast.Module{Name: "BinaryNestedStream", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Child", Fields: []*ast.VariableDeclarator{
			{Name: "Code", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Flag", Type: &ast.TypeReference{Name: "Byte"}},
		}},
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "Samples", Type: &ast.TypeReference{Name: "Integer"}, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: resolverInteger("-1"), Upper: resolverInteger("1")}}},
			{Name: "Nested", Type: &ast.TypeReference{Name: "Child"}},
			{Name: "Tail", Type: &ast.TypeReference{Name: "Long"}},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
	if err != nil { t.Fatal(err) }
	if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
	childLayout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Child")
	if err != nil { t.Fatal(err) }
	samples, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 1}}, runtime.Integer(0))
	if err != nil { t.Fatal(err) }
	for i, value := range []int16{101, 202, 303} {
		if err := samples.SetArrayAt([]int64{int64(i-1)}, runtime.Integer(value)); err != nil { t.Fatal(err) }
	}
	nested := runtime.UserDefinedValueWithIdentity("Child", childLayout.TypeIdentity, map[string]runtime.Variant{
		"Code": runtime.Long(0x10203040), "Flag": runtime.Byte(7),
	})
	original := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
		"Samples": samples, "Nested": nested, "Tail": runtime.Long(0x55667788),
	})
	if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
	executeFileSource(t, ctx, "Open \"stream-binary-nested.dat\" For Binary Access Read Write As #207\nPut #207, 3, record\nrecord.Tail = 0\nGet #207, 3, record")
	got, err := ctx.Variables.Get("record")
	if err != nil { t.Fatal(err) }
	gotSamples, err := got.Field("Samples")
	if err != nil { t.Fatal(err) }
	bounds, err := gotSamples.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 1}) { t.Fatalf("Samples bounds = %#v", bounds) }
	for i, want := range []int16{101, 202, 303} {
		value, err := gotSamples.ArrayAt([]int64{int64(i-1)})
		if err != nil { t.Fatal(err) }
		if equal, err := value.Equal(runtime.Integer(want)); err != nil || !equal { t.Errorf("Samples(%d) = %v, want %d (equal=%v err=%v)", i-1, value, want, equal, err) }
	}
	gotNested, err := got.Field("Nested")
	if err != nil { t.Fatal(err) }
	gotNestedIdentity, err := gotNested.UserDefinedTypeIdentity()
	if err != nil { t.Fatal(err) }
	if gotNestedIdentity != childLayout.TypeIdentity {
		t.Fatalf("Nested UDT declaration identity = %q, want %q", gotNestedIdentity, childLayout.TypeIdentity)
	}
	code, err := gotNested.Field("Code")
	if err != nil { t.Fatal(err) }
	if equal, err := code.Equal(runtime.Long(0x10203040)); err != nil || !equal { t.Fatalf("Nested.Code = %v, equal=%v, err=%v", code, equal, err) }
	flag, err := gotNested.Field("Flag")
	if err != nil { t.Fatal(err) }
	if equal, err := flag.Equal(runtime.Byte(7)); err != nil || !equal { t.Fatalf("Nested.Flag = %v, equal=%v, err=%v", flag, equal, err) }
	tail, err := got.Field("Tail")
	if err != nil { t.Fatal(err) }
	if equal, err := tail.Equal(runtime.Long(0x55667788)); err != nil || !equal { t.Fatalf("Tail = %v, equal=%v, err=%v", tail, equal, err) }
	data := fs.files["stream-binary-nested.dat"].data
	if data[0] != 0xAA || data[1] != 0xBB { t.Fatalf("Binary Put changed prefix bytes: %x", data[:2]) }
	if data[128] != 0xCC { t.Fatalf("Binary Put changed trailing sentinel at byte 129: %x", data[128]) }
	if len(data) < 18 { t.Fatalf("Binary Put wrote too few bytes: %d", len(data)) }
}


func TestBinaryGetUDTDynamicArrayMalformedDescriptorsPreserveDestinationAndCursor(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{name: "zero rank", data: []byte{0, 0}},
		{name: "rank exceeds limit", data: []byte{61, 0}},
		{name: "zero dimension size", data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 9}},
		{name: "upper bound overflows Long", data: []byte{1, 0, 1, 0, 0, 0, 0xff, 0xff, 0xff, 0x7f, 9}},
		{name: "truncated dimension descriptor", data: []byte{1, 0, 1, 0, 0}},
	}
	for index, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			fileName := fmt.Sprintf("stream-binary-invalid-array-%d.dat", index)
			streamData := append([]byte{0xAA, 0xBB}, tc.data...)
			streamData = append(streamData, 0xCC)
			fs.files[fileName] = &memoryVBAStream{data: append([]byte(nil), streamData...)}
			module := &ast.Module{Name: fmt.Sprintf("BinaryInvalidArray%d", index), Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
					{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
					{Name: "Tail", Type: &ast.TypeReference{Name: "Byte"}},
				}},
			}}
			if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
			layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
			if err != nil { t.Fatal(err) }
			if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
			emptyArray, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Long(0))
			if err != nil { t.Fatal(err) }
			original := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
				"Values": emptyArray, "Tail": runtime.Byte(77),
			})
			if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
			source := fmt.Sprintf("Open %q For Binary Access Read Write As #208\nGet #208, 3, record", fileName)
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
			if err := ctx.Execute(statements); err == nil { t.Fatal("malformed dynamic-array descriptor unexpectedly decoded") }
			got, err := ctx.Variables.Get("record")
			if err != nil { t.Fatal(err) }
			tail, err := got.Field("Tail")
			if err != nil { t.Fatal(err) }
			if equal, err := tail.Equal(runtime.Byte(77)); err != nil || !equal { t.Fatalf("failed Get changed Tail: %v (equal=%v err=%v)", tail, equal, err) }
			gotArray, err := got.Field("Values")
			if err != nil { t.Fatal(err) }
			bounds, err := gotArray.ArrayBounds()
			if err != nil { t.Fatal(err) }
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 0}) { t.Fatalf("failed Get changed array bounds: %#v", bounds) }
			position, err := ctx.SeekFileNumber(208, nil)
			if err != nil { t.Fatal(err) }
			if position != 1 { t.Fatalf("failed Get moved Binary cursor to %d, want 1", position) }
			if !bytes.Equal(fs.files[fileName].data, streamData) { t.Fatalf("failed Get modified source bytes: %x", fs.files[fileName].data) }
		})
	}
}


// TestRandomGetPutUDTStreamDynamicMembersFromSource covers the source-level
// Random path for a stream-layout UDT containing both a Variant and a dynamic
// array, followed by a scalar whose offset depends on both variable-width
// members.
func TestRandomGetPutUDTStreamDynamicMembersFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["stream-random-dynamic-udt.dat"] = &memoryVBAStream{}
	module := &ast.Module{Name: "RandomDynamicStream", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "Payload", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
			{Name: "Tail", Type: &ast.TypeReference{Name: "Byte"}},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
	if err != nil { t.Fatal(err) }
	if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
	values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	for i, value := range []int32{11, 22, 33} {
		if err := values.SetArrayAt([]int64{int64(i-1)}, runtime.Long(value)); err != nil { t.Fatal(err) }
	}
	original := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
		"Payload": runtime.Currency(12345), "Values": values, "Tail": runtime.Byte(9),
	})
	if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
	executeFileSource(t, ctx, "Open \"stream-random-dynamic-udt.dat\" For Random Access Read Write As #209 Len = 64\nPut #209, 1, record\nrecord.Payload = 0\nrecord.Tail = 0\nGet #209, 1, record")
	got, err := ctx.Variables.Get("record")
	if err != nil { t.Fatal(err) }
	payload, err := got.Field("Payload")
	if err != nil { t.Fatal(err) }
	if equal, err := payload.Equal(runtime.Currency(12345)); err != nil || !equal {
		t.Fatalf("Payload = %v, equal=%v, err=%v", payload, equal, err)
	}
	gotValues, err := got.Field("Values")
	if err != nil { t.Fatal(err) }
	bounds, err := gotValues.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 1}) {
		t.Fatalf("Values bounds = %#v", bounds)
	}
	for i, want := range []int32{11, 22, 33} {
		value, err := gotValues.ArrayAt([]int64{int64(i-1)})
		if err != nil { t.Fatal(err) }
		if equal, err := value.Equal(runtime.Long(want)); err != nil || !equal {
			t.Errorf("Values(%d) = %v, want %d (equal=%v err=%v)", i-1, value, want, equal, err)
		}
	}
	tail, err := got.Field("Tail")
	if err != nil { t.Fatal(err) }
	if equal, err := tail.Equal(runtime.Byte(9)); err != nil || !equal {
		t.Fatalf("Tail = %v, equal=%v, err=%v", tail, equal, err)
	}
	if got := len(fs.files["stream-random-dynamic-udt.dat"].data); got != 64 {
		t.Fatalf("Random record size = %d, want 64", got)
	}
}


func TestRandomGetUDTStreamDynamicArrayMalformedDescriptorPreservesDestinationAndAdvancesRecord(t *testing.T) {
	cases := []struct {
		name string
		descriptor []byte
	}{
		{name: "zero rank", descriptor: []byte{0, 0}},
		{name: "rank exceeds maximum", descriptor: []byte{61, 0}},
		{name: "truncated dimension descriptor", descriptor: []byte{1, 0, 2, 0}},
		{name: "zero dimension count", descriptor: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			recordLength := len(tc.descriptor)
			record := make([]byte, recordLength)
			copy(record, tc.descriptor)
			path := "random-stream-udt-invalid-descriptor.dat"
			fs.files[path] = &memoryVBAStream{data: record}
			module := &ast.Module{Name: "RandomStreamMalformed" + strings.ReplaceAll(strings.Title(tc.name), " ", ""), Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
					{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
					{Name: "Tail", Type: &ast.TypeReference{Name: "Byte"}},
				}},
			}}
			if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
			layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
			if err != nil { t.Fatal(err) }
			if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
			values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Long(0))
			if err != nil { t.Fatal(err) }
			if err := values.SetArrayAt([]int64{-1}, runtime.Long(17)); err != nil { t.Fatal(err) }
			if err := values.SetArrayAt([]int64{0}, runtime.Long(18)); err != nil { t.Fatal(err) }
			original := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
				"Values": values, "Tail": runtime.Byte(91),
			})
			if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
			executeFileSource(t, ctx, fmt.Sprintf("Open %q For Random Access Read As #210 Len = %d", path, recordLength))
			tokens, lexDiagnostics := lexer.New("Get #210, 1, record").Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
			if err := ctx.Execute(statements); err == nil { t.Fatal("malformed Random stream UDT descriptor unexpectedly decoded") }

			got, err := ctx.Variables.Get("record")
			if err != nil { t.Fatal(err) }
			gotValues, err := got.Field("Values")
			if err != nil { t.Fatal(err) }
			bounds, err := gotValues.ArrayBounds()
			if err != nil { t.Fatal(err) }
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
				t.Fatalf("failed Get changed array bounds: %#v", bounds)
			}
			for index, want := range map[int64]int64{-1: 17, 0: 18} {
				value, getErr := gotValues.ArrayAt([]int64{index})
				if getErr != nil { t.Fatal(getErr) }
				if actual, _ := value.Int64(); actual != want { t.Fatalf("Values(%d) = %d, want unchanged %d", index, actual, want) }
			}
			tail, err := got.Field("Tail")
			if err != nil { t.Fatal(err) }
			if equal, err := tail.Equal(runtime.Byte(91)); err != nil || !equal {
				t.Fatalf("failed Get changed Tail: %v (equal=%v err=%v)", tail, equal, err)
			}
			position, err := ctx.openFiles[210].stream.Seek(0, io.SeekCurrent)
			if err != nil { t.Fatal(err) }
			if position != int64(recordLength) { t.Fatalf("Random cursor after malformed full record = %d, want %d", position, recordLength) }
			if ctx.openFiles[210].lastGetIncomplete { t.Fatal("complete malformed record must not be marked as an incomplete physical Get") }
		})
	}
}


func TestRandomGetUDTStreamVariantBeforeMalformedDynamicArrayPreservesDestination(t *testing.T) {
	cases := []struct {
		name string
		descriptor []byte
	}{
		{name: "zero rank", descriptor: []byte{0, 0}},
		{name: "rank exceeds maximum", descriptor: []byte{61, 0}},
		{name: "truncated dimension descriptor", descriptor: []byte{1, 0, 2, 0}},
		{name: "zero dimension count", descriptor: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			recordLength := 10 + len(tc.descriptor)
			record := make([]byte, recordLength)
			// Variant Currency descriptor and payload precede the malformed
			// dynamic-array descriptor in declaration order.
			binary.LittleEndian.PutUint16(record[:2], 0x0006)
			binary.LittleEndian.PutUint64(record[2:10], uint64(12345))
			copy(record[10:], tc.descriptor)
			path := "random-stream-udt-variant-invalid-array.dat"
			fs.files[path] = &memoryVBAStream{data: record}
			module := &ast.Module{Name: "RandomVariantMalformed" + strings.ReplaceAll(strings.Title(tc.name), " ", ""), Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
					{Name: "Payload", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
					{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
					{Name: "Tail", Type: &ast.TypeReference{Name: "Byte"}},
				}},
			}}
			if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
			layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
			if err != nil { t.Fatal(err) }
			if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
			values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 2, Upper: 3}}, runtime.Long(0))
			if err != nil { t.Fatal(err) }
			if err := values.SetArrayAt([]int64{2}, runtime.Long(27)); err != nil { t.Fatal(err) }
			if err := values.SetArrayAt([]int64{3}, runtime.Long(28)); err != nil { t.Fatal(err) }
			original := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
				"Payload": runtime.Currency(98765), "Values": values, "Tail": runtime.Byte(91),
			})
			if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
			executeFileSource(t, ctx, fmt.Sprintf("Open %q For Random Access Read As #211 Len = %d", path, recordLength))
			tokens, lexDiagnostics := lexer.New("Get #211, 1, record").Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
			if err := ctx.Execute(statements); err == nil { t.Fatal("malformed dynamic array after valid Variant unexpectedly decoded") }

			got, err := ctx.Variables.Get("record")
			if err != nil { t.Fatal(err) }
			payload, err := got.Field("Payload")
			if err != nil { t.Fatal(err) }
			if equal, err := payload.Equal(runtime.Currency(98765)); err != nil || !equal {
				t.Fatalf("failed Get changed preceding Variant: %v (equal=%v err=%v)", payload, equal, err)
			}
			gotValues, err := got.Field("Values")
			if err != nil { t.Fatal(err) }
			bounds, err := gotValues.ArrayBounds()
			if err != nil { t.Fatal(err) }
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 2, Upper: 3}) { t.Fatalf("failed Get changed array bounds: %#v", bounds) }
			for index, want := range map[int64]int64{2: 27, 3: 28} {
				value, getErr := gotValues.ArrayAt([]int64{index})
				if getErr != nil { t.Fatal(getErr) }
				if actual, _ := value.Int64(); actual != want { t.Fatalf("Values(%d) = %d, want unchanged %d", index, actual, want) }
			}
			tail, err := got.Field("Tail")
			if err != nil { t.Fatal(err) }
			if equal, err := tail.Equal(runtime.Byte(91)); err != nil || !equal { t.Fatalf("failed Get changed Tail: %v (equal=%v err=%v)", tail, equal, err) }
			position, err := ctx.openFiles[211].stream.Seek(0, io.SeekCurrent)
			if err != nil { t.Fatal(err) }
			if position != int64(recordLength) { t.Fatalf("Random cursor after malformed record = %d, want %d", position, recordLength) }
		})
	}
}


// TestRandomGetUDTStreamDynamicVariantArrayMalformedElementPreservesDestination
// verifies that a malformed Variant element inside a UDT dynamic array does
// not publish the decoded prefix or mutate any destination member. Random Get
// still advances over the complete physical record.
func TestRandomGetUDTStreamDynamicVariantArrayMalformedElementPreservesDestination(t *testing.T) {
	cases := []struct {
		name string
		element []byte
	}{
		{name: "unknown Variant descriptor", element: []byte{0xff, 0xff}},
		{name: "truncated Long payload", element: []byte{0x03, 0x00, 0x34, 0x12}},
	}
	for index, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			const recordLength = 16
			record := make([]byte, recordLength)
			binary.LittleEndian.PutUint16(record[:2], 0x1234) // Prefix
			copy(record[2:], []byte{
				1, 0, // one array dimension
				1, 0, 0, 0, // one element
				0, 0, 0, 0, // lower bound zero
			})
			copy(record[12:], tc.element)
			path := fmt.Sprintf("random-udt-variant-array-malformed-%d.dat", index)
			fs.files[path] = &memoryVBAStream{data: record}
			module := &ast.Module{Name: fmt.Sprintf("RandomUDTVariantArrayMalformed%d", index), Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
					{Name: "Prefix", Type: &ast.TypeReference{Name: "Integer"}},
					{Name: "Values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, IsArray: true},
					{Name: "Tail", Type: &ast.TypeReference{Name: "Long"}},
				}},
			}}
			if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
			layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
			if err != nil { t.Fatal(err) }
			if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
			values := runtime.ArrayWithLowerBound([]runtime.Variant{runtime.String("preserve")}, 2)
			original := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
				"Prefix": runtime.Integer(77), "Values": values, "Tail": runtime.Long(0x12345678),
			})
			if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
			executeFileSource(t, ctx, fmt.Sprintf("Open %q For Random Access Read As #212 Len = %d", path, recordLength))
			tokens, lexDiagnostics := lexer.New("Get #212, 1, record").Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
			if err := ctx.Execute(statements); err == nil {
				t.Fatalf("malformed Variant array element %x unexpectedly decoded", tc.element)
			}
			got, err := ctx.Variables.Get("record")
			if err != nil { t.Fatal(err) }
			prefix, err := got.Field("Prefix")
			if err != nil { t.Fatal(err) }
			if equal, err := prefix.Equal(runtime.Integer(77)); err != nil || !equal {
				t.Fatalf("failed Get changed Prefix: %v (equal=%v err=%v)", prefix, equal, err)
			}
			gotValues, err := got.Field("Values")
			if err != nil { t.Fatal(err) }
			bounds, err := gotValues.ArrayBounds()
			if err != nil { t.Fatal(err) }
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 2, Upper: 2}) {
				t.Fatalf("failed Get changed Values bounds: %#v", bounds)
			}
			value, err := gotValues.ArrayAt([]int64{2})
			if err != nil { t.Fatal(err) }
			if equal, err := value.Equal(runtime.String("preserve")); err != nil || !equal {
				t.Fatalf("failed Get changed Values(2): %v (equal=%v err=%v)", value, equal, err)
			}
			tail, err := got.Field("Tail")
			if err != nil { t.Fatal(err) }
			if equal, err := tail.Equal(runtime.Long(0x12345678)); err != nil || !equal {
				t.Fatalf("failed Get changed Tail: %v (equal=%v err=%v)", tail, equal, err)
			}
			position, err := ctx.openFiles[212].stream.Seek(0, io.SeekCurrent)
			if err != nil { t.Fatal(err) }
			if position != int64(recordLength) {
				t.Fatalf("Random cursor after malformed full record = %d, want %d", position, recordLength)
			}
			if ctx.openFiles[212].lastGetIncomplete {
				t.Fatal("complete malformed Random record must not be marked as physically incomplete")
			}
		})
	}
}


// TestBinaryAndRandomGetUDTStreamDynamicVariantArrayLateMalformedElementPreservesDestination
// places a valid Variant element before a malformed later element. It compares
// Random's full-record advancement with Binary's staged, non-advancing failure.
func TestBinaryAndRandomGetUDTStreamDynamicVariantArrayLateMalformedElementPreservesDestination(t *testing.T) {
	const recordLength = 26
	malformedElements := []struct {
		name string
		data []byte
	}{
		{name: "unknown descriptor", data: []byte{0xff, 0xff}},
		{name: "truncated Long payload", data: []byte{0x03, 0x00, 0xd2, 0x04}},
	}
	for _, malformed := range malformedElements {
		t.Run(malformed.name, func(t *testing.T) {
			record := make([]byte, recordLength)
			binary.LittleEndian.PutUint16(record[:2], 0x1234) // Prefix
			binary.LittleEndian.PutUint32(record[2:6], 0x12345678) // Tail precedes the variable-length array
			copy(record[6:16], []byte{
				1, 0, // one dimension
				2, 0, 0, 0, // two elements
				0xff, 0xff, 0xff, 0xff, // lower bound -1
			})
			copy(record[16:22], []byte{0x03, 0x00, 0xd2, 0x04, 0x00, 0x00}) // Long(1234)
			copy(record[22:], malformed.data)

		for _, mode := range []struct {
			name string
			open string
			recordLength int
			wantPosition int64
		}{
			{name: "Binary", open: "For Binary Access Read", wantPosition: 0},
			{name: "Random", open: "For Random Access Read", recordLength: recordLength, wantPosition: recordLength},
		} {
			t.Run(malformed.name+"/"+mode.name, func(t *testing.T) {
				ctx, fs := newFileIOContext()
				path := "udt-dynamic-variant-late-malformed-" + strings.ToLower(mode.name) + ".dat"
				streamData := append([]byte(nil), record...)
				getPosition := 1
				if mode.name == "Binary" {
					streamData = append([]byte{0xaa, 0xbb}, streamData...)
					streamData = append(streamData, 0xcc)
					getPosition = 3
				}
				fs.files[path] = &memoryVBAStream{data: append([]byte(nil), streamData...)}
				module := &ast.Module{Name: "LateMalformedVariant" + mode.name, Declarations: []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
						{Name: "Prefix", Type: &ast.TypeReference{Name: "Integer"}},
						{Name: "Tail", Type: &ast.TypeReference{Name: "Long"}},
						{Name: "Values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, IsArray: true},
					}},
				}}
				if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
				layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
				if err != nil { t.Fatal(err) }
				if len(layout.Fields) != 3 || !layout.Fields[2].DynamicArray || layout.Fields[2].ElementKind != runtime.EmptyKind {
					t.Fatalf("Values stream layout = %+v, want a dynamic Variant array field", layout.Fields)
				}
				if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
				values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Empty())
				if err != nil { t.Fatal(err) }
				if err := values.SetArrayAt([]int64{-1}, runtime.String("keep")); err != nil { t.Fatal(err) }
				original := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
					"Prefix": runtime.Integer(77), "Values": values, "Tail": runtime.Long(0x12345678),
				})
				if err := ctx.Variables.Declare("record", original, false); err != nil { t.Fatal(err) }
				openSource := fmt.Sprintf("Open %q %s As #213", path, mode.open)
				if mode.recordLength != 0 { openSource = fmt.Sprintf("%s Len = %d", openSource, mode.recordLength) }
				executeFileSource(t, ctx, openSource)
				tokens, lexDiagnostics := lexer.New(fmt.Sprintf("Get #213, %d, record", getPosition)).Scan()
				if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
				statements, parseDiagnostics := parser.New(tokens).ParseStatements()
				if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
				if err := ctx.Execute(statements); err == nil {
					t.Fatal("Get accepted a later malformed Variant array element")
				}
				got, err := ctx.Variables.Get("record")
				if err != nil { t.Fatal(err) }
				prefix, err := got.Field("Prefix")
				if err != nil { t.Fatal(err) }
				if equal, err := prefix.Equal(runtime.Integer(77)); err != nil || !equal {
					t.Fatalf("failed Get changed Prefix: %v (equal=%v err=%v)", prefix, equal, err)
				}
				gotValues, err := got.Field("Values")
				if err != nil { t.Fatal(err) }
				bounds, err := gotValues.ArrayBounds()
				if err != nil { t.Fatal(err) }
				if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
					t.Fatalf("failed Get changed Values bounds: %#v", bounds)
				}
				value, err := gotValues.ArrayAt([]int64{-1})
				if err != nil { t.Fatal(err) }
				if equal, err := value.Equal(runtime.String("keep")); err != nil || !equal {
					t.Fatalf("failed Get changed Values(-1): %v (equal=%v err=%v)", value, equal, err)
				}
				tail, err := got.Field("Tail")
				if err != nil { t.Fatal(err) }
				if equal, err := tail.Equal(runtime.Long(0x12345678)); err != nil || !equal {
					t.Fatalf("failed Get changed Tail: %v (equal=%v err=%v)", tail, equal, err)
				}
				position, err := ctx.openFiles[213].stream.Seek(0, io.SeekCurrent)
				if err != nil { t.Fatal(err) }
				if position != mode.wantPosition {
					t.Fatalf("%s cursor after malformed UDT Get = %d, want %d", mode.name, position, mode.wantPosition)
				}
				if mode.name == "Binary" {
					// io.Seeker exposes a zero-based byte offset. VBA Seek
					// exposes the same unchanged initial position as one-based 1.
					if vbaPosition, seekErr := ctx.SeekFileNumber(213, nil); seekErr != nil || vbaPosition != 1 {
						t.Fatalf("Binary VBA Seek after malformed UDT Get = %d, err=%v; want 1", vbaPosition, seekErr)
					}
				}
				if !bytes.Equal(fs.files[path].data, streamData) {
					t.Fatalf("%s failed Get modified source bytes: %x", mode.name, fs.files[path].data)
				}
				if mode.name == "Random" {
					if ctx.openFiles[213].lastGetIncomplete {
						t.Fatal("complete malformed Random record must not be marked as physically incomplete")
					}
					if loc, locErr := ctx.Loc(213); locErr != nil || loc != 1 {
						t.Fatalf("Loc after complete malformed Random Get = %d, err=%v; want record 1", loc, locErr)
					}
				}
			})
		}
		})
	}
}

// TestUDTStreamDynamicVariantArrayRoundTripsWithPerElementDescriptors verifies
// that dynamic Variant arrays in UDT streams retain their own per-element
// descriptors and their Variant (Empty) element declaration.
func TestUDTStreamDynamicVariantArrayRoundTripsWithPerElementDescriptors(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("Record", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
	})
	if err != nil { t.Fatal(err) }
	values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Empty())
	if err != nil { t.Fatal(err) }
	if err := values.SetArrayAt([]int64{-1}, runtime.Long(1234)); err != nil { t.Fatal(err) }
	if err := values.SetArrayAt([]int64{0}, runtime.String("second")); err != nil { t.Fatal(err) }
	encoded, err := layout.EncodeRandom(map[string]runtime.Variant{"Values": values})
	if err != nil { t.Fatal(err) }
	decoded, consumed, err := layout.DecodeRandom(encoded)
	if err != nil { t.Fatal(err) }
	if consumed != len(encoded) {
		t.Fatalf("decoded UDT stream consumed %d bytes, want %d", consumed, len(encoded))
	}
	got := decoded["Values"]
	bounds, err := got.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
		t.Fatalf("decoded Variant array bounds = %#v", bounds)
	}
	defaultValue, err := got.ArrayElementDefault()
	if err != nil { t.Fatal(err) }
	if defaultValue.Kind() != runtime.EmptyKind {
		t.Fatalf("decoded Variant array element default = %s, want Empty", defaultValue.Kind())
	}
	first, err := got.ArrayAt([]int64{-1})
	if err != nil { t.Fatal(err) }
	if equal, err := first.Equal(runtime.Long(1234)); err != nil || !equal {
		t.Fatalf("decoded first Variant element = %v (equal=%v err=%v)", first, equal, err)
	}
	second, err := got.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if equal, err := second.Equal(runtime.String("second")); err != nil || !equal {
		t.Fatalf("decoded second Variant element = %v (equal=%v err=%v)", second, equal, err)
	}
}

// TestRandomGetVariantExtendedLengthMarkerPreservesDestinationAndConsumesRecord
// verifies that the reserved 0xffff Random String length marker is rejected
// without treating it as an ordinary 65535-byte length. A physically complete
// record is consumed even though its logical Variant payload is unsupported.
func TestRandomGetVariantExtendedLengthMarkerPreservesDestinationAndConsumesRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	const recordLength = 8
	wire := []byte{0x08, 0x00, 0xff, 0xff, 0xaa, 0xbb, 0xcc, 0xdd}
	fs.files["random-variant-extended-length.dat"] = &memoryVBAStream{data: append([]byte(nil), wire...)}
	executeFileSource(t, ctx, `Dim value As Variant
value = 77
Open "random-variant-extended-length.dat" For Random Access Read As #143 Len = 8`)

	tokens, lexDiagnostics := lexer.New("Get #143, 1, value").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Random Get accepted the reserved 0xffff extended-length marker")
	}

	got, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if equal, equalErr := got.Equal(runtime.Long(77)); equalErr != nil || !equal {
		t.Fatalf("destination after failed Get = %v (%s), want unchanged Long(77), equal=%v err=%v", got, got.Kind(), equal, equalErr)
	}
	position, err := ctx.openFiles[143].stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if position != int64(recordLength) {
		t.Fatalf("Random cursor after malformed complete record = %d, want %d", position, recordLength)
	}
	if ctx.openFiles[143].lastGetIncomplete {
		t.Fatal("complete malformed Random record must not be marked as physically incomplete")
	}
	if !bytes.Equal(fs.files["random-variant-extended-length.dat"].data, wire) {
		t.Fatal("failed Random Get modified source bytes")
	}
}




// TestRandomGetImplicitRecordAdvancesByConfiguredRecordLength verifies that
// Get reads only the declared value but consumes the full Random record, so
// the following implicit Get starts at the next Len boundary.
func TestRandomGetImplicitRecordAdvancesByConfiguredRecordLength(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-get-implicit-record.dat"
	fs.files[path] = &memoryVBAStream{data: []byte{
		0x11, 0x22, 0x33, 0x44, 0xaa, 0xbb, 0xcc, 0xdd,
		0x55, 0x66, 0x77, 0x08, 0xee, 0xff, 0x99, 0x88,
	}}
	if err := ctx.Variables.Declare("value", runtime.Long(0), false); err != nil {
		t.Fatal(err)
	}

	executeFileSource(t, ctx, "Open \""+path+"\" For Random Access Read As #14 Len = 8\nGet #14, 1, value")
	first, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := first.Int64(); err != nil || got != 0x44332211 {
		t.Fatalf("first Random Get value = %d, %v; want %d", got, err, int64(0x44332211))
	}
	if position, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || position != 8 {
		t.Fatalf("cursor after first Random Get = %d, %v; want record boundary 8", position, err)
	}
	if got, err := ctx.Loc(14); err != nil || got != 1 {
		t.Fatalf("Loc after first Random Get = %d, %v; want record 1", got, err)
	}

	executeFileSource(t, ctx, "Get #14,,value")
	second, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := second.Int64(); err != nil || got != 0x08776655 {
		t.Fatalf("implicit second Random Get value = %d, %v; want %d", got, err, int64(0x08776655))
	}
	if position, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || position != 16 {
		t.Fatalf("cursor after second Random Get = %d, %v; want 16", position, err)
	}
	if got, err := ctx.Loc(14); err != nil || got != 2 {
		t.Fatalf("Loc after second Random Get = %d, %v; want record 2", got, err)
	}
}


func TestRandomGetTruncatedRecordSetsEOFWithoutCommittingDestination(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-get-truncated-record.dat"
	fs.files[path] = &memoryVBAStream{data: []byte{
		0x11, 0x22, 0x33, 0x44, // complete record 1
		0x55, 0x66, 0x77, // incomplete record 2
	}}
	if err := ctx.Variables.Declare("value", runtime.Long(77), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \""+path+"\" For Random Access Read As #15 Len = 4\nGet #15, 1, value")
	if eof, err := ctx.EOF(15); err != nil || eof {
		t.Fatalf("EOF after complete Random Get = %v, %v; want false", eof, err)
	}

	tokens, lexDiagnostics := lexer.New("Get #15, 2, value").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("expected truncated Random record Get to fail")
	}

	got, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if equal, equalErr := got.Equal(runtime.Long(0x44332211)); equalErr != nil || !equal {
		t.Fatalf("destination after truncated Get = %v, equal=%v err=%v; want previous complete value", got, equal, equalErr)
	}
	if eof, err := ctx.EOF(15); err != nil || !eof {
		t.Fatalf("EOF after truncated Random Get = %v, %v; want true", eof, err)
	}
	if loc, err := ctx.Loc(15); err != nil || loc != 1 {
		t.Fatalf("Loc after truncated second record = %d, %v; want last completed record 1", loc, err)
	}
	if position, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || position != 7 {
		t.Fatalf("cursor after truncated Random Get = %d, %v; want consumed file extent 7", position, err)
	}

	executeFileSource(t, ctx, "Seek #15, 1")
	if eof, err := ctx.EOF(15); err != nil || !eof {
		t.Fatalf("EOF after explicit Seek = %v, %v; want true until a complete Get", eof, err)
	}
	executeFileSource(t, ctx, "Get #15, 1, value")
	if eof, err := ctx.EOF(15); err != nil || eof {
		t.Fatalf("EOF after subsequent complete Random Get = %v, %v; want false", eof, err)
	}
}


func TestBinaryAndRandomGetPartialReadNonEOFErrorPreservesState(t *testing.T) {
	providerErr := errors.New("provider read failure")
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom} {
		name := "Binary"
		if mode == VBAFileRandom {
			name = "Random"
		}
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "partial-provider-error-" + name + ".dat"
			base := &memoryVBAStream{data: []byte("ABCDEFGH")}
			fs.files[path] = base
			if err := ctx.OpenFileNumber(144, path, mode, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(144, 4); err != nil {
					t.Fatal(err)
				}
				if _, err := ctx.GetFileRecord(144, 1); err != nil {
					t.Fatal(err)
				}
			} else if _, err := ctx.GetFileBytes(144, nil, 2); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[144]
			file.stream = prefixThenErrorReadVBAStream{VBAFileStream: base, limit: 2, err: providerErr}
			var got []byte
			var err error
			if mode == VBAFileBinary {
				got, err = ctx.GetFileBytes(144, nil, 4)
			} else {
				got, err = ctx.GetFileRecord(144, 2)
			}
			wantData := []byte("CD")
			if mode == VBAFileRandom {
				wantData = []byte("EF")
			}
			if !errors.Is(err, providerErr) || !bytes.Equal(got, wantData) {
				t.Fatalf("%s partial Get = %q, %v; want two bytes and provider error", name, got, err)
			}
			// Failed reads preserve the last completed logical position;
			// the underlying stream cursor still advances by the consumed prefix.
			wantLoc := int64(1)
			wantCursor := int64(6)
			if mode == VBAFileBinary {
				wantLoc = 2
				wantCursor = 4
			}
			if loc, err := ctx.Loc(144); err != nil || loc != wantLoc {
				t.Fatalf("Loc after partial provider error = %d, %v; want %d", loc, err, wantLoc)
			}
			if eof, err := ctx.EOF(144); err != nil || eof {
				t.Fatalf("EOF after non-EOF provider error = %v, %v; want false", eof, err)
			}
			if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != wantCursor {
				t.Fatalf("stream cursor after partial provider error = %d, %v; want %d", cursor, err, wantCursor)
			}
			// Restore the provider and retry the incomplete operation. Binary
			// resumes at its consumed byte cursor; Random retries the same record.
			file.stream = base
			if mode == VBAFileBinary {
				got, err = ctx.GetFileBytes(144, nil, 4)
				if err != nil || !bytes.Equal(got, []byte("EFGH")) {
					t.Fatalf("Binary retry = %q, %v; want EFGH", got, err)
				}
				if loc, err := ctx.Loc(144); err != nil || loc != 8 {
					t.Fatalf("Binary Loc after retry = %d, %v; want 8", loc, err)
				}
			} else {
				got, err = ctx.GetFileRecord(144, 2)
				if err != nil || !bytes.Equal(got, []byte("EFGH")) {
					t.Fatalf("Random retry = %q, %v; want EFGH", got, err)
				}
				if loc, err := ctx.Loc(144); err != nil || loc != 2 {
					t.Fatalf("Random Loc after retry = %d, %v; want 2", loc, err)
				}
			}
			if eof, err := ctx.EOF(144); err != nil || eof {
				t.Fatalf("EOF after successful retry = %v, %v; want false", eof, err)
			}
			if err := ctx.CloseFileNumber(144); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBinaryAndRandomGetPartialReadEOFAndLocRecovery(t *testing.T) {
	tests := []struct {
		name string
		mode VBAFileMode
		wantPartialLoc int64
		wantCompleteLoc int64
		read func(*EvaluationContext) ([]byte, error)
	}{
		{
			name: "Binary",
			mode: VBAFileBinary,
			wantPartialLoc: 2,
			wantCompleteLoc: 4,
			read: func(ctx *EvaluationContext) ([]byte, error) {
				return ctx.GetFileBytes(221, nil, 4)
			},
		},
		{
			name: "Random",
			mode: VBAFileRandom,
			wantPartialLoc: 0,
			wantCompleteLoc: 1,
			read: func(ctx *EvaluationContext) ([]byte, error) {
				return ctx.GetFileRecord(221, 1)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "partial-eof-loc-" + tt.name + ".dat"
			stream := &memoryVBAStream{data: []byte("ABCD")}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(221, path, tt.mode, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(221, 4); err != nil {
					t.Fatal(err)
				}
			}
			file := ctx.openFiles[221]
			file.stream = prefixThenErrorReadVBAStream{VBAFileStream: stream, limit: 2, err: io.EOF}
			if got, err := tt.read(ctx); !errors.Is(err, io.ErrUnexpectedEOF) || string(got) != "AB" {
				t.Fatalf("partial Get = %q, %v; want AB and io.ErrUnexpectedEOF", got, err)
			}
			if eof, err := ctx.EOF(221); err != nil || !eof {
				t.Fatalf("EOF after partial %s Get = %v, %v; want true", tt.name, eof, err)
			}
			if loc, err := ctx.Loc(221); err != nil || loc != tt.wantPartialLoc {
				t.Fatalf("Loc after partial %s Get = %d, %v; want %d", tt.name, loc, err, tt.wantPartialLoc)
			}

			// Restore the underlying stream provider and prove a later complete
			// Get clears the last-Get EOF condition and publishes the mode-specific Loc.
			file.stream = stream
			if tt.mode == VBAFileBinary {
				position := int64(1)
				if _, err := ctx.GetFileBytes(221, &position, 4); err != nil {
					t.Fatal(err)
				}
			} else if _, err := ctx.GetFileRecord(221, 1); err != nil {
				t.Fatal(err)
			}
			if eof, err := ctx.EOF(221); err != nil || eof {
				t.Fatalf("EOF after complete %s Get = %v, %v; want false", tt.name, eof, err)
			}
			if loc, err := ctx.Loc(221); err != nil || loc != tt.wantCompleteLoc {
				t.Fatalf("Loc after complete %s Get = %d, %v; want %d", tt.name, loc, err, tt.wantCompleteLoc)
			}
		})
	}
}


// TestRandomFileRecordPutPreservesExistingBufferRemainder verifies this
// implementation's short-record behavior: only the supplied prefix is
// overwritten and existing buffer bytes are retained. This matches the VBA
// Put documentation's existing-buffer description, while MS-VBAL specifies
// the remaining bytes as undefined; it is not a universal protocol guarantee.
func TestRandomFileRecordPutPreservesExistingBufferRemainder(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["record-buffer.dat"] = &memoryVBAStream{data: []byte{
		0x10, 0x11, 0x12, 0x13,
		0x20, 0x21, 0x22, 0x23,
	}}
	if err := ctx.OpenFileNumber(221, "record-buffer.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(221, 4); err != nil {
		t.Fatal(err)
	}

	if err := ctx.PutFileRecord(221, 1, []byte{0xA0, 0xA1}); err != nil {
		t.Fatal(err)
	}
	want := []byte{0xA0, 0xA1, 0x12, 0x13, 0x20, 0x21, 0x22, 0x23}
	if got := fs.files["record-buffer.dat"].data; !bytes.Equal(got, want) {
		t.Fatalf("first short Put bytes = %x, want %x", got, want)
	}
	if position, err := ctx.openFiles[221].stream.Seek(0, io.SeekCurrent); err != nil || position != 4 {
		t.Fatalf("position after first short Put = %d, %v; want 4", position, err)
	}

	if err := ctx.PutFileRecord(221, 2, []byte{0xB0}); err != nil {
		t.Fatal(err)
	}
	want = []byte{0xA0, 0xA1, 0x12, 0x13, 0xB0, 0x21, 0x22, 0x23}
	if got := fs.files["record-buffer.dat"].data; !bytes.Equal(got, want) {
		t.Fatalf("second short Put bytes = %x, want %x", got, want)
	}
	if position, err := ctx.openFiles[221].stream.Seek(0, io.SeekCurrent); err != nil || position != 8 {
		t.Fatalf("position after second short Put = %d, %v; want 8", position, err)
	}
	if err := ctx.CloseFileNumber(221); err != nil {
		t.Fatal(err)
	}
}


// TestRandomPutVariableLengthStringPreservesRecordBufferSuffix verifies the
// Put statement's variable-length String descriptor and confirms that the
// unused part of a short Random record retains the pre-existing file-buffer
// bytes.
func TestRandomPutVariableLengthStringPreservesRecordBufferSuffix(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-put-string-buffer-suffix.dat"
	original := []byte{0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17}
	fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}

	executeFileSource(t, ctx, `Dim value As String
value = "A"
Open "`+path+`" For Random Access Read Write As #222 Len = 8
Put #222, 1, value
Close #222`)

	want := []byte{0x01, 0x00, 'A', 0x13, 0x14, 0x15, 0x16, 0x17}
	if got := fs.files[path].data; !bytes.Equal(got, want) {
		t.Fatalf("Random Put String bytes = %x, want %x", got, want)
	}
}


// TestRandomPutVariantStringPreservesRecordBufferSuffix verifies that a
// variable-length String held in a Variant writes both descriptors while
// preserving the existing bytes in the unused part of a Random record.
func TestRandomPutVariantStringPreservesRecordBufferSuffix(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-put-variant-string-buffer-suffix.dat"
	original := []byte{0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17}
	fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}

	executeFileSource(t, ctx, `Dim value As Variant
value = "A"
Open "`+path+`" For Random Access Read Write As #223 Len = 8
Put #223, 1, value
value = Empty
Get #223, 1, value
Close #223`)

	want := []byte{0x08, 0x00, 0x01, 0x00, 'A', 0x15, 0x16, 0x17}
	if got := fs.files[path].data; !bytes.Equal(got, want) {
		t.Fatalf("Random Put Variant String bytes = %x, want %x", got, want)
	}
	value, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Text(); err != nil || got != "A" {
		t.Fatalf("Random Variant String round-trip = %q, %v; want A", got, err)
	}
}


// TestBinaryPutVariableLengthStringUsesRawBytesAtExplicitPosition verifies
// that Binary Put writes a variable-length String without a length descriptor,
// overwrites from the requested 1-based byte position, and preserves the tail.
func TestBinaryPutVariableLengthStringUsesRawBytesAtExplicitPosition(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-put-string-explicit-position.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("0123456789")}

	executeFileSource(t, ctx, `Dim value As String
value = "abc"
Open "`+path+`" For Binary Access Read Write As #224
Put #224, 3, value`)

	if got, want := string(fs.files[path].data), "01abc56789"; got != want {
		t.Fatalf("Binary Put String bytes = %q, want %q", got, want)
	}
	position, err := ctx.openFiles[224].stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if position != 5 {
		t.Fatalf("Binary cursor after positioned String Put = %d, want 5", position)
	}
	if err := ctx.CloseFileNumber(224); err != nil {
		t.Fatal(err)
	}
}


// TestBinaryGetUDTFixedArrayAndNestedUDTTruncationPreservesDestinationAtNonzeroOffset
// complements the successful fixed-array/nested-member round trip with a
// physically truncated payload. A failed Get must not publish any decoded
// prefix of the UDT into the destination value.
func TestBinaryGetUDTFixedArrayAndNestedUDTTruncationPreservesDestinationAtNonzeroOffset(t *testing.T) {
	ctx, fs := newFileIOContext()
	module := &ast.Module{Name: "BinaryNestedTruncated", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Child", Fields: []*ast.VariableDeclarator{
			{Name: "Code", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Flag", Type: &ast.TypeReference{Name: "Byte"}},
		}},
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "Samples", Type: &ast.TypeReference{Name: "Integer"}, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: resolverInteger("-1"), Upper: resolverInteger("1")}}},
			{Name: "Nested", Type: &ast.TypeReference{Name: "Child"}},
			{Name: "Tail", Type: &ast.TypeReference{Name: "Long"}},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
	if err != nil { t.Fatal(err) }
	if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil { t.Fatal(err) }
	childLayout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Child")
	if err != nil { t.Fatal(err) }

	wireSamples, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 1}}, runtime.Integer(0))
	if err != nil { t.Fatal(err) }
	for i, value := range []int16{101, 202, 303} {
		if err := wireSamples.SetArrayAt([]int64{int64(i-1)}, runtime.Integer(value)); err != nil { t.Fatal(err) }
	}
	wireChild := runtime.UserDefinedValueWithIdentity("Child", childLayout.TypeIdentity, map[string]runtime.Variant{
		"Code": runtime.Long(0x10203040), "Flag": runtime.Byte(7),
	})
	encoded, err := layout.EncodeBinary(map[string]runtime.Variant{
		"Samples": wireSamples, "Nested": wireChild, "Tail": runtime.Long(0x55667788),
	})
	if err != nil { t.Fatal(err) }
	if len(encoded) < 2 { t.Fatalf("encoded UDT unexpectedly short: %x", encoded) }
	_, decodedPrefix, directDecodeErr := layout.DecodeBinary(encoded[:len(encoded)-1])
	if directDecodeErr == nil || !errors.Is(directDecodeErr, io.ErrUnexpectedEOF) || decodedPrefix <= 0 {
		t.Fatalf("truncated nested UDT direct decode = prefix %d, err %v; want a positive prefix and io.ErrUnexpectedEOF", decodedPrefix, directDecodeErr)
	}

	// Keep a two-byte prefix, then truncate the final byte of the UDT tail.
	// This ensures the read starts at a nonzero Binary byte position.
	streamData := append([]byte{0xAA, 0xBB}, encoded[:len(encoded)-1]...)
	fs.files["stream-binary-nested-truncated.dat"] = &memoryVBAStream{data: streamData}

	destinationSamples, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 4, Upper: 6}}, runtime.Integer(-1))
	if err != nil { t.Fatal(err) }
	destinationChild := runtime.UserDefinedValueWithIdentity("Child", childLayout.TypeIdentity, map[string]runtime.Variant{
		"Code": runtime.Long(9), "Flag": runtime.Byte(8),
	})
	destination := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
		"Samples": destinationSamples, "Nested": destinationChild, "Tail": runtime.Long(77),
	})
	if err := ctx.Variables.Declare("record", destination, false); err != nil { t.Fatal(err) }

	tokens, lexDiagnostics := lexer.New("Open \"stream-binary-nested-truncated.dat\" For Binary Access Read Write As #208\nGet #208, 3, record").Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
	if err := ctx.Execute(statements); err == nil { t.Fatal("expected truncated fixed-array/nested UDT Get to fail") }

	got, err := ctx.Variables.Get("record")
	if err != nil { t.Fatal(err) }
	gotSamples, err := got.Field("Samples")
	if err != nil { t.Fatal(err) }
	bounds, err := gotSamples.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 4, Upper: 6}) {
		t.Fatalf("destination Samples bounds after failed Get = %#v; want [4,6]", bounds)
	}
	for i := int64(4); i <= 6; i++ {
		value, err := gotSamples.ArrayAt([]int64{i})
		if err != nil { t.Fatal(err) }
		if equal, err := value.Equal(runtime.Integer(-1)); err != nil || !equal {
			t.Fatalf("destination Samples(%d) = %v, equal=%v err=%v; want unchanged -1", i, value, equal, err)
		}
	}
	gotChild, err := got.Field("Nested")
	if err != nil { t.Fatal(err) }
	code, err := gotChild.Field("Code")
	if err != nil { t.Fatal(err) }
	if equal, err := code.Equal(runtime.Long(9)); err != nil || !equal { t.Fatalf("Nested.Code after failed Get = %v, equal=%v err=%v", code, equal, err) }
	flag, err := gotChild.Field("Flag")
	if err != nil { t.Fatal(err) }
	if equal, err := flag.Equal(runtime.Byte(8)); err != nil || !equal { t.Fatalf("Nested.Flag after failed Get = %v, equal=%v err=%v", flag, equal, err) }
	tail, err := got.Field("Tail")
	if err != nil { t.Fatal(err) }
	if equal, err := tail.Equal(runtime.Long(77)); err != nil || !equal { t.Fatalf("Tail after failed Get = %v, equal=%v err=%v", tail, equal, err) }

	if eof, err := ctx.EOF(208); err != nil || !eof { t.Fatalf("EOF after truncated UDT Get = %v, %v; want true", eof, err) }
	position, err := fs.files["stream-binary-nested-truncated.dat"].Seek(0, io.SeekCurrent)
	if err != nil { t.Fatal(err) }
	if position != int64(len(streamData)) {
		t.Fatalf("cursor after truncated UDT Get = %d, want physical EOF %d", position, len(streamData))
	}
	if !bytes.Equal(fs.files["stream-binary-nested-truncated.dat"].data[:2], []byte{0xAA, 0xBB}) {
		t.Fatalf("Get changed nonzero-offset prefix: %x", fs.files["stream-binary-nested-truncated.dat"].data[:2])
	}
}


// TestRandomPutShortWriteWithoutProviderErrorCanBeRetried verifies that a
// provider short write with a nil error is normalized to io.ErrShortWrite.
// The accepted prefix remains visible, Loc is not advanced for an incomplete
// record, and retrying the same record replaces that prefix and completes it.
// TestRandomPutImplicitRetryAfterPartialProviderErrorRetriesSameRecord verifies
// an incomplete explicit Random Put does not advance the implicit record number.
func TestRandomPutImplicitRetryAfterPartialProviderErrorRetriesSameRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-put-provider-error-implicit-retry.dat"
	base := &memoryVBAStream{data: make([]byte, 12)}
	fs.files[path] = base
	if err := ctx.Variables.Declare("value", runtime.Long(101), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \""+path+"\" For Random Access Read Write As #146 Len = 4\nPut #146, 1, value")
	file := ctx.openFiles[146]
	providerErr := errors.New("temporary provider write failure")
	file.stream = prefixThenErrorVBAStream{VBAFileStream: base, limit: 2, err: providerErr}
	if err := ctx.PutFileRecord(146, 2, []byte{202, 0, 0, 0}); !errors.Is(err, providerErr) {
		t.Fatalf("explicit record 2 partial Put = %v; want provider error", err)
	}
	if loc, err := ctx.Loc(146); err != nil || loc != 1 {
		t.Fatalf("Loc after incomplete record 2 Put = %d, %v; want 1", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 6 {
		t.Fatalf("cursor after incomplete record 2 Put = %d, %v; want 6", cursor, err)
	}
	file.stream = base
	executeFileSource(t, ctx, "value = 303\nPut #146,, value\nvalue = 404\nPut #146,, value")
	want := []byte{101, 0, 0, 0, 47, 1, 0, 0, 148, 1, 0, 0}
	if got := fs.files[path].data; !bytes.Equal(got, want) {
		t.Fatalf("Random records after implicit Put retry = %v; want %v", got, want)
	}
	if loc, err := ctx.Loc(146); err != nil || loc != 3 {
		t.Fatalf("Loc after implicit Put retry and advance = %d, %v; want 3", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 12 {
		t.Fatalf("cursor after implicit Put retry and advance = %d, %v; want 12", cursor, err)
	}
	// A subsequent Random Seek supersedes the implicit Put record selected
	// by retry recovery; the next omitted-record Put must target record 5.
	executeFileSource(t, ctx, "Seek #146, 5\nvalue = 505\nPut #146,, value")
	want = []byte{
		101, 0, 0, 0,
		47, 1, 0, 0,
		148, 1, 0, 0,
		0, 0, 0, 0,
		249, 1, 0, 0,
	}
	if got := fs.files[path].data; !bytes.Equal(got, want) {
		t.Fatalf("Random records after Seek+implicit Put = %v; want %v", got, want)
	}
	if loc, err := ctx.Loc(146); err != nil || loc != 5 {
		t.Fatalf("Loc after Seek+implicit Put = %d, %v; want 5", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 20 {
		t.Fatalf("cursor after Seek+implicit Put = %d, %v; want 20", cursor, err)
	}
	// A subsequent omitted-record Get must use the position established by
	// Seek, not the record retained by the earlier partial-Put retry.
	if err := ctx.Variables.Declare("observed", runtime.Long(-1), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Seek #146, 2\nGet #146,, observed")
	observed, err := ctx.Variables.Get("observed")
	if err != nil {
		t.Fatal(err)
	}
	if equal, err := observed.Equal(runtime.Long(303)); err != nil || !equal {
		t.Fatalf("implicit Get after Put retry and Seek = %v, equal=%v err=%v; want 303", observed, equal, err)
	}
	if loc, err := ctx.Loc(146); err != nil || loc != 2 {
		t.Fatalf("Loc after implicit Get following Seek = %d, %v; want 2", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after implicit Get following Seek = %d, %v; want 8", cursor, err)
	}
	// The next omitted-record Get resumes sequentially at record 3.
	executeFileSource(t, ctx, "Get #146,, observed")
	observed, err = ctx.Variables.Get("observed")
	if err != nil {
		t.Fatal(err)
	}
	if equal, err := observed.Equal(runtime.Long(404)); err != nil || !equal {
		t.Fatalf("second implicit Get after Seek = %v, equal=%v err=%v; want 404", observed, equal, err)
	}
	if loc, err := ctx.Loc(146); err != nil || loc != 3 {
		t.Fatalf("Loc after sequential implicit Get = %d, %v; want 3", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 12 {
		t.Fatalf("cursor after sequential implicit Get = %d, %v; want 12", cursor, err)
	}
	if err := ctx.CloseFileNumber(146); err != nil {
		t.Fatal(err)
	}
}

func TestRandomPutShortWriteWithoutProviderErrorCanBeRetried(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-short-put-retry.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("........")}
	if err := ctx.OpenFileNumber(118, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(118, 4); err != nil {
		t.Fatal(err)
	}

	file := ctx.openFiles[118]
	base := file.stream
	file.stream = prefixThenErrorVBAStream{VBAFileStream: base, limit: 2}
	if err := ctx.PutFileRecord(118, 1, []byte("ABCD")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short Put error = %v, want io.ErrShortWrite", err)
	}
	if got, want := string(fs.files[path].data), "AB......"; got != want {
		t.Fatalf("file bytes after short Put = %q, want %q", got, want)
	}
	if position, err := file.stream.Seek(0, io.SeekCurrent); err != nil || position != 2 {
		t.Fatalf("cursor after short Put = %d, %v; want 2", position, err)
	}
	if got, err := ctx.Loc(118); err != nil || got != 0 {
		t.Fatalf("Loc after incomplete Put = %d, %v; want 0", got, err)
	}

	file.stream = base
	if err := ctx.PutFileRecord(118, 1, []byte("WXYZ")); err != nil {
		t.Fatalf("retry Put: %v", err)
	}
	if got, want := string(fs.files[path].data), "WXYZ...."; got != want {
		t.Fatalf("file bytes after successful retry = %q, want %q", got, want)
	}
	if position, err := file.stream.Seek(0, io.SeekCurrent); err != nil || position != 4 {
		t.Fatalf("cursor after successful retry = %d, %v; want 4", position, err)
	}
	if got, err := ctx.Loc(118); err != nil || got != 1 {
		t.Fatalf("Loc after successful retry = %d, %v; want 1", got, err)
	}
	if err := ctx.CloseFileNumber(118); err != nil {
		t.Fatal(err)
	}
}


// TestBinaryPutShortWriteWithoutProviderErrorRetainsActualBytePosition verifies
// that Binary Put reports io.ErrShortWrite while Loc and the stream cursor
// reflect the bytes the provider actually accepted. A retry at the same
// explicit position replaces the partial prefix and completes the write.
func TestBinaryPutShortWriteWithoutProviderErrorRetainsActualBytePosition(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-short-put-retry.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("........")}
	if err := ctx.OpenFileNumber(119, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}

	file := ctx.openFiles[119]
	base := file.stream
	file.stream = prefixThenErrorVBAStream{VBAFileStream: base, limit: 2}
	if err := ctx.PutFileBytes(119, nil, []byte("ABCD")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short Binary Put error = %v, want io.ErrShortWrite", err)
	}
	if got, want := string(fs.files[path].data), "AB......"; got != want {
		t.Fatalf("file bytes after short Binary Put = %q, want %q", got, want)
	}
	if position, err := file.stream.Seek(0, io.SeekCurrent); err != nil || position != 2 {
		t.Fatalf("cursor after short Binary Put = %d, %v; want 2", position, err)
	}
	if got, err := ctx.Loc(119); err != nil || got != 2 {
		t.Fatalf("Loc after short Binary Put = %d, %v; want 2 accepted bytes", got, err)
	}

	file.stream = base
	start := int64(1)
	if err := ctx.PutFileBytes(119, &start, []byte("WXYZ")); err != nil {
		t.Fatalf("retry Binary Put: %v", err)
	}
	if got, want := string(fs.files[path].data), "WXYZ...."; got != want {
		t.Fatalf("file bytes after Binary retry = %q, want %q", got, want)
	}
	if position, err := file.stream.Seek(0, io.SeekCurrent); err != nil || position != 4 {
		t.Fatalf("cursor after Binary retry = %d, %v; want 4", position, err)
	}
	if got, err := ctx.Loc(119); err != nil || got != 4 {
		t.Fatalf("Loc after Binary retry = %d, %v; want 4", got, err)
	}
	if err := ctx.CloseFileNumber(119); err != nil {
		t.Fatal(err)
	}
}


// TestRandomPutFullPayloadWithProviderErrorRetainsAcceptedRecordState
// distinguishes a fully accepted payload from a short write when the
// provider also reports an error. The payload is committed, but the failed
// operation does not advance the stream to the next record boundary.
func TestRandomPutFullPayloadWithProviderErrorRetainsAcceptedRecordState(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-full-put-provider-error.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("........")}
	if err := ctx.OpenFileNumber(120, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(120, 4); err != nil {
		t.Fatal(err)
	}

	file := ctx.openFiles[120]
	file.stream = prefixThenErrorVBAStream{VBAFileStream: file.stream, limit: 8, err: io.ErrClosedPipe}
	err := ctx.PutFileRecord(120, 2, []byte("AB"))
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("PutFileRecord error = %v, want provider error", err)
	}
	if got, want := string(fs.files[path].data), "....AB.."; got != want {
		t.Fatalf("file bytes after fully accepted failed Put = %q, want %q", got, want)
	}
	if position, seekErr := file.stream.Seek(0, io.SeekCurrent); seekErr != nil || position != 6 {
		t.Fatalf("stream position after fully accepted failed Put = %d, %v; want 6 (no next-record advance)", position, seekErr)
	}
	if got, locErr := ctx.Loc(120); locErr != nil || got != 2 {
		t.Fatalf("Loc after fully accepted failed Put = %d, %v; want accepted record 2", got, locErr)
	}
	if err := ctx.CloseFileNumber(120); err != nil {
		t.Fatal(err)
	}
}

// TestBinaryPutFullPayloadWithProviderErrorRetainsAcceptedByteState verifies
// that Binary Put reports a provider error without discarding the byte count
// that the provider confirms it accepted.
func TestBinaryPutFullPayloadWithProviderErrorRetainsAcceptedByteState(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-full-put-provider-error.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("........")}
	if err := ctx.OpenFileNumber(121, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}

	file := ctx.openFiles[121]
	file.stream = prefixThenErrorVBAStream{VBAFileStream: file.stream, limit: 8, err: io.ErrClosedPipe}
	err := ctx.PutFileBytes(121, nil, []byte("ABCD"))
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("PutFileBytes error = %v, want provider error", err)
	}
	if got, want := string(fs.files[path].data), "ABCD...."; got != want {
		t.Fatalf("file bytes after fully accepted failed Put = %q, want %q", got, want)
	}
	if position, seekErr := file.stream.Seek(0, io.SeekCurrent); seekErr != nil || position != 4 {
		t.Fatalf("stream position after fully accepted failed Put = %d, %v; want 4", position, seekErr)
	}
	if got, locErr := ctx.Loc(121); locErr != nil || got != 4 {
		t.Fatalf("Loc after fully accepted failed Put = %d, %v; want 4 accepted bytes", got, locErr)
	}
	if err := ctx.CloseFileNumber(121); err != nil {
		t.Fatal(err)
	}
}


type invalidCountVBAStream struct {
	VBAFileStream
	count int
}

func (s invalidCountVBAStream) Write([]byte) (int, error) {
	return s.count, nil
}

type partialThenZeroProgressVBAStream struct {
	VBAFileStream
	firstRead bool
	calls int
}

func (s *partialThenZeroProgressVBAStream) Read(data []byte) (int, error) {
	s.calls++
	if !s.firstRead {
		s.firstRead = true
		if len(data) > 2 {
			data = data[:2]
		}
		return s.VBAFileStream.Read(data)
	}
	return 0, nil
}

// TestBinaryAndRandomGetPreservePartialReadStateOnZeroProgress verifies that
// bytes consumed before a provider stalls are reported without committing an
// incomplete Random record or misclassifying the failure as physical EOF.
func TestBinaryAndRandomGetPreservePartialReadStateOnZeroProgress(t *testing.T) {
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom} {
		name := "Binary"
		if mode == VBAFileRandom {
			name = "Random"
		}
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "partial-zero-progress-" + name + ".dat"
			base := &memoryVBAStream{data: []byte("ABCDEFGH")}
			fs.files[path] = base
			if err := ctx.OpenFileNumber(143, path, mode, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(143, 4); err != nil {
					t.Fatal(err)
				}
				if _, err := ctx.GetFileRecord(143, 1); err != nil {
					t.Fatal(err)
				}
			} else {
				position := int64(1)
				if _, err := ctx.GetFileBytes(143, &position, 1); err != nil {
					t.Fatal(err)
				}
			}

			provider := &partialThenZeroProgressVBAStream{VBAFileStream: base}
			ctx.openFiles[143].stream = provider
			var got []byte
			var err error
			if mode == VBAFileRandom {
				got, err = ctx.GetFileRecord(143, 2)
			} else {
				position := int64(3)
				got, err = ctx.GetFileBytes(143, &position, 4)
			}
			wantData := []byte("CD")
			if mode == VBAFileRandom {
				// Random record 2 starts at byte offset 4, so its partial
				// read begins with EF rather than Binary position 3's CD.
				wantData = []byte("EF")
			}
			if !errors.Is(err, io.ErrNoProgress) || !bytes.Equal(got, wantData) {
				t.Fatalf("Get after partial progress = %q, %v; want %s and io.ErrNoProgress", got, err, wantData)
			}
			if provider.calls != 101 {
				t.Fatalf("provider Read calls = %d, want 101 (one partial plus 100 empty)", provider.calls)
			}
			wantLoc := int64(1)
			if mode == VBAFileBinary {
				wantLoc = 4
			}
			if loc, err := ctx.Loc(143); err != nil || loc != wantLoc {
				t.Fatalf("Loc after partial zero-progress Get = %d, %v; want %d", loc, err, wantLoc)
			}
			if eof, err := ctx.EOF(143); err != nil || eof {
				t.Fatalf("EOF after partial zero-progress Get = %v, %v; want false", eof, err)
			}
			wantCursor := int64(4)
			if mode == VBAFileRandom {
				wantCursor = 6
			}
			if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != wantCursor {
				t.Fatalf("stream cursor after partial zero-progress Get = %d, %v; want %d", cursor, err, wantCursor)
			}
			if err := ctx.CloseFileNumber(143); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type zeroProgressVBAStream struct {
	VBAFileStream
	calls int
}

func (s *zeroProgressVBAStream) Read([]byte) (int, error) {
	s.calls++
	return 0, nil
}

// TestBinaryAndRandomGetStopAfterZeroProgressProviderReads verifies the
// shared read loop is bounded and does not turn a broken provider into EOF.
func TestBinaryAndRandomGetStopAfterZeroProgressProviderReads(t *testing.T) {
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom} {
		name := "Binary"
		if mode == VBAFileRandom {
			name = "Random"
		}
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "zero-progress-" + name + ".dat"
			stream := &memoryVBAStream{data: []byte("ABCDEFGH")}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(142, path, mode, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(142, 4); err != nil {
					t.Fatal(err)
				}
				if _, err := ctx.GetFileRecord(142, 1); err != nil {
					t.Fatal(err)
				}
			} else {
				position := int64(1)
				if _, err := ctx.GetFileBytes(142, &position, 1); err != nil {
					t.Fatal(err)
				}
			}

			provider := &zeroProgressVBAStream{VBAFileStream: stream}
			ctx.openFiles[142].stream = provider
			var got []byte
			var err error
			if mode == VBAFileRandom {
				got, err = ctx.GetFileRecord(142, 2)
			} else {
				position := int64(3)
				got, err = ctx.GetFileBytes(142, &position, 4)
			}
			if !errors.Is(err, io.ErrNoProgress) || len(got) != 0 {
				t.Fatalf("Get after zero-progress reads = %x, %v; want no data and io.ErrNoProgress", got, err)
			}
			if provider.calls != 100 {
				t.Fatalf("provider Read calls = %d, want bounded limit 100", provider.calls)
			}
			if loc, err := ctx.Loc(142); err != nil || loc != 1 {
				t.Fatalf("Loc after zero-progress reads = %d, %v; want prior completed position 1", loc, err)
			}
			if eof, err := ctx.EOF(142); err != nil || eof {
				t.Fatalf("EOF after zero-progress reads = %v, %v; want false", eof, err)
			}
			if err := ctx.CloseFileNumber(142); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type invalidReadCountVBAStream struct {
	VBAFileStream
	count int
}

func (s invalidReadCountVBAStream) Read(data []byte) (int, error) {
	for i := range data {
		data[i] = 0xEE
	}
	return s.count, nil
}

// TestBinaryAndRandomGetRejectInvalidProviderReadCounts ensures malformed
// provider counts cannot leak scratch-buffer mutations into a VBA value or
// publish a new Loc/EOF state. Both Binary and Random retain the last
// successfully completed Get position.
func TestBinaryAndRandomGetRejectInvalidProviderReadCounts(t *testing.T) {
	for _, tt := range []struct {
		name  string
		count int
	}{
		{name: "negative", count: -1},
		{name: "greater than buffer", count: 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom} {
				name := "Binary"
				if mode == VBAFileRandom {
					name = "Random"
				}
				t.Run(name, func(t *testing.T) {
					ctx, fs := newFileIOContext()
					path := "invalid-read-count-" + name + ".dat"
					stream := &memoryVBAStream{data: []byte("ABCDEFGH")}
					fs.files[path] = stream
					if err := ctx.OpenFileNumber(141, path, mode, VBAFileRead); err != nil {
						t.Fatal(err)
					}
					if mode == VBAFileRandom {
						if err := ctx.SetRandomRecordLength(141, 4); err != nil {
							t.Fatal(err)
						}
						if _, err := ctx.GetFileRecord(141, 1); err != nil {
							t.Fatal(err)
						}
					} else {
						position := int64(1)
						if _, err := ctx.GetFileBytes(141, &position, 1); err != nil {
							t.Fatal(err)
						}
					}
					file := ctx.openFiles[141]
					file.stream = invalidReadCountVBAStream{VBAFileStream: stream, count: tt.count}
					var got []byte
					var err error
					if mode == VBAFileRandom {
						got, err = ctx.GetFileRecord(141, 2)
					} else {
						position := int64(3)
						got, err = ctx.GetFileBytes(141, &position, 4)
					}
					if err == nil || len(got) != 0 {
						t.Fatalf("Get with invalid provider count %d = %x, %v; want empty result and error", tt.count, got, err)
					}
					if bytes.Contains(got, []byte{0xEE}) {
						t.Fatalf("provider-mutated scratch bytes escaped into result: %x", got)
					}
					if loc, err := ctx.Loc(141); err != nil || loc != 1 {
						t.Fatalf("Loc after invalid %s read count = %d, %v; want prior completed position 1", name, loc, err)
					}
					if eof, err := ctx.EOF(141); err != nil || eof {
						t.Fatalf("EOF after invalid %s read count = %v, %v; want false", name, eof, err)
					}
					if err := ctx.CloseFileNumber(141); err != nil {
						t.Fatal(err)
					}
				})
			}
		})
	}
}

func TestBinaryAndRandomPutRejectInvalidProviderWriteCounts(t *testing.T) {
	tests := []struct {
		name  string
		count int
	}{
		{name: "negative", count: -1},
		{name: "greater than payload", count: 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Run("Binary", func(t *testing.T) {
				ctx, fs := newFileIOContext()
				path := "binary-invalid-write-count.dat"
				fs.files[path] = &memoryVBAStream{data: []byte("........")}
				if err := ctx.OpenFileNumber(122, path, VBAFileBinary, VBAFileReadWrite); err != nil {
					t.Fatal(err)
				}
				file := ctx.openFiles[122]
				file.stream = invalidCountVBAStream{VBAFileStream: file.stream, count: tt.count}
				if err := ctx.PutFileBytes(122, nil, []byte("ABCD")); err == nil {
					t.Fatalf("PutFileBytes with provider count %d succeeded", tt.count)
				}
				if got, want := string(fs.files[path].data), "........"; got != want {
					t.Fatalf("file bytes after invalid provider count = %q, want %q", got, want)
				}
				if got, err := ctx.Loc(122); err != nil || got != 0 {
					t.Fatalf("Loc after invalid provider count = %d, %v; want 0", got, err)
				}
				if err := ctx.CloseFileNumber(122); err != nil {
					t.Fatal(err)
				}
			})
			t.Run("Random", func(t *testing.T) {
				ctx, fs := newFileIOContext()
				path := "random-invalid-write-count.dat"
				fs.files[path] = &memoryVBAStream{data: []byte("........")}
				if err := ctx.OpenFileNumber(123, path, VBAFileRandom, VBAFileReadWrite); err != nil {
					t.Fatal(err)
				}
				if err := ctx.SetRandomRecordLength(123, 4); err != nil {
					t.Fatal(err)
				}
				file := ctx.openFiles[123]
				file.stream = invalidCountVBAStream{VBAFileStream: file.stream, count: tt.count}
				if err := ctx.PutFileRecord(123, 1, []byte("ABCD")); err == nil {
					t.Fatalf("PutFileRecord with provider count %d succeeded", tt.count)
				}
				if got, want := string(fs.files[path].data), "........"; got != want {
					t.Fatalf("file bytes after invalid provider count = %q, want %q", got, want)
				}
				if got, err := ctx.Loc(123); err != nil || got != 0 {
					t.Fatalf("Loc after invalid provider count = %d, %v; want 0", got, err)
				}
				if err := ctx.CloseFileNumber(123); err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}


// TestBinaryAndRandomGetNonEOFProviderErrorsDoNotSetEOF verifies that a
// provider failure unrelated to physical EOF clears stale EOF state without
// publishing a partial Binary Loc. The underlying cursor still reflects bytes
// actually consumed by the provider.
func TestBinaryAndRandomGetNonEOFProviderErrorsDoNotSetEOF(t *testing.T) {
	tests := []struct {
		name string
		mode VBAFileMode
		read func(*EvaluationContext) ([]byte, error)
		wantLoc int64
	}{
		{
			name: "Binary",
			mode: VBAFileBinary,
			read: func(ctx *EvaluationContext) ([]byte, error) {
				return ctx.GetFileBytes(124, nil, 4)
			},
			wantLoc: 2,
		},
		{
			name: "Random",
			mode: VBAFileRandom,
			read: func(ctx *EvaluationContext) ([]byte, error) {
				return ctx.GetFileRecord(124, 1)
			},
			wantLoc: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "get-non-eof-provider-error-" + tt.name + ".dat"
			stream := &memoryVBAStream{data: []byte("ABCD")}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(124, path, tt.mode, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(124, 4); err != nil {
					t.Fatal(err)
				}
			}
			file := ctx.openFiles[124]
			file.stream = prefixThenErrorReadVBAStream{
				VBAFileStream: stream,
				limit: 2,
				err: io.EOF,
			}
			if got, err := tt.read(ctx); !errors.Is(err, io.ErrUnexpectedEOF) || string(got) != "AB" {
				t.Fatalf("initial partial Get = %q, %v; want AB and io.ErrUnexpectedEOF", got, err)
			}
			if eof, err := ctx.EOF(124); err != nil || !eof {
				t.Fatalf("EOF after physical EOF %s Get = %v, %v; want true", tt.name, eof, err)
			}

			// A later non-EOF provider failure supersedes the earlier incomplete
			// Get attempt and therefore clears the EOF result.
			file.stream = prefixThenErrorReadVBAStream{
				VBAFileStream: stream,
				limit: 1,
				err: io.ErrClosedPipe,
			}
			got, err := tt.read(ctx)
			wantBytes := "C"
			if tt.mode == VBAFileRandom {
				wantBytes = "A"
			}
			if !errors.Is(err, io.ErrClosedPipe) || string(got) != wantBytes {
				t.Fatalf("later Get = %q, %v; want %s and io.ErrClosedPipe", got, err, wantBytes)
			}
			if eof, err := ctx.EOF(124); err != nil || eof {
				t.Fatalf("EOF after non-EOF %s provider error = %v, %v; want false", tt.name, eof, err)
			}
			wantLoc := tt.wantLoc
			if loc, err := ctx.Loc(124); err != nil || loc != wantLoc {
				t.Fatalf("Loc after non-EOF %s provider error = %d, %v; want %d", tt.name, loc, err, wantLoc)
			}
			wantPosition := int64(3)
			if tt.mode == VBAFileRandom {
				wantPosition = 1
			}
			if position, err := stream.Seek(0, io.SeekCurrent); err != nil || position != wantPosition {
				t.Fatalf("underlying cursor after non-EOF %s provider error = %d, %v; want %d", tt.name, position, err, wantPosition)
			}
			if err := ctx.CloseFileNumber(124); err != nil {
				t.Fatal(err)
			}
		})
	}
}


// noProgressReadVBAStream models a provider that repeatedly reports no progress.
type noProgressReadVBAStream struct { VBAFileStream }

func (s noProgressReadVBAStream) Read([]byte) (int, error) { return 0, nil }

// TestBinaryAndRandomGetNoProgressProviderErrorDoesNotSetEOF verifies that
// exhausting the stream no-progress guard is not mistaken for physical EOF.
func TestBinaryAndRandomGetNoProgressProviderErrorDoesNotSetEOF(t *testing.T) {
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom} {
		name := "Binary"
		if mode == VBAFileRandom { name = "Random" }
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "get-no-progress-" + name + ".dat"
			stream := &memoryVBAStream{data: []byte("ABCD")}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(125, path, mode, VBAFileRead); err != nil { t.Fatal(err) }
			if mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(125, 4); err != nil { t.Fatal(err) }
			}
			file := ctx.openFiles[125]
			file.stream = noProgressReadVBAStream{VBAFileStream: stream}
			var got []byte
			var err error
			if mode == VBAFileBinary { got, err = ctx.GetFileBytes(125, nil, 4) } else { got, err = ctx.GetFileRecord(125, 1) }
			if !errors.Is(err, io.ErrNoProgress) || len(got) != 0 {
				t.Fatalf("Get = %q, %v; want empty payload and io.ErrNoProgress", got, err)
			}
			if eof, err := ctx.EOF(125); err != nil || eof { t.Fatalf("EOF after no-progress %s Get = %v, %v; want false", name, eof, err) }
			if loc, err := ctx.Loc(125); err != nil || loc != 0 { t.Fatalf("Loc after no-progress %s Get = %d, %v; want 0", name, loc, err) }
			if position, err := stream.Seek(0, io.SeekCurrent); err != nil || position != 0 { t.Fatalf("cursor after no-progress %s Get = %d, %v; want 0", name, position, err) }
			if err := ctx.CloseFileNumber(125); err != nil { t.Fatal(err) }
		})
	}
}


// TestBinaryAndRandomGetProviderFailurePreservesLastCompletedLoc ensures a
// failed Get never publishes a new Loc, even after an earlier complete read.
func TestBinaryAndRandomGetProviderFailurePreservesLastCompletedLoc(t *testing.T) {
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom} {
		name := "Binary"
		if mode == VBAFileRandom { name = "Random" }
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "get-provider-error-loc-" + name + ".dat"
			stream := &memoryVBAStream{data: []byte("ABCDEFGH")}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(126, path, mode, VBAFileRead); err != nil { t.Fatal(err) }
			if mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(126, 4); err != nil { t.Fatal(err) }
				if _, err := ctx.GetFileRecord(126, 1); err != nil { t.Fatal(err) }
			} else {
				if _, err := ctx.GetFileBytes(126, nil, 2); err != nil { t.Fatal(err) }
			}
			wantPriorLoc := int64(2)
			if mode == VBAFileRandom { wantPriorLoc = 1 }
			if loc, err := ctx.Loc(126); err != nil || loc != wantPriorLoc { t.Fatalf("Loc after complete %s Get = %d, %v; want %d", name, loc, err, wantPriorLoc) }

			file := ctx.openFiles[126]
			file.stream = prefixThenErrorReadVBAStream{VBAFileStream: stream, limit: 1, err: io.ErrClosedPipe}
			var got []byte
			var err error
			if mode == VBAFileRandom { got, err = ctx.GetFileRecord(126, 2) } else { got, err = ctx.GetFileBytes(126, nil, 3) }
			wantByte := "C"
			wantCursor := int64(3)
			if mode == VBAFileRandom { wantByte = "E"; wantCursor = 5 }
			if !errors.Is(err, io.ErrClosedPipe) || string(got) != wantByte { t.Fatalf("failed %s Get = %q, %v; want %s and io.ErrClosedPipe", name, got, err, wantByte) }
			if loc, err := ctx.Loc(126); err != nil || loc != wantPriorLoc { t.Fatalf("Loc after failed %s Get = %d, %v; want previous completed position %d", name, loc, err, wantPriorLoc) }
			if eof, err := ctx.EOF(126); err != nil || eof { t.Fatalf("EOF after failed %s Get = %v, %v; want false", name, eof, err) }
			if position, err := stream.Seek(0, io.SeekCurrent); err != nil || position != wantCursor { t.Fatalf("cursor after failed %s Get = %d, %v; want %d", name, position, err, wantCursor) }
			if err := ctx.CloseFileNumber(126); err != nil { t.Fatal(err) }
		})
	}
}


// TestBinaryGetPartialReadAtExplicitPositionTracksActualPosition verifies that
// an explicit 1-based Position is honored for a partial read and that Loc and
// the stream cursor describe the bytes actually consumed, not the requested end.
func TestBinaryGetPartialReadAtExplicitPositionTracksActualPosition(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-get-explicit-position-partial.dat"
	stream := &memoryVBAStream{data: []byte("0123456789")}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(127, path, VBAFileBinary, VBAFileRead); err != nil { t.Fatal(err) }
	position := int64(4) // VBA positions are 1-based; this starts at byte offset 3.
	file := ctx.openFiles[127]
	file.stream = prefixThenErrorReadVBAStream{VBAFileStream: stream, limit: 2, err: io.EOF}
	got, err := ctx.GetFileBytes(127, &position, 4)
	if !errors.Is(err, io.ErrUnexpectedEOF) || string(got) != "34" { t.Fatalf("explicit-position partial Get = %q, %v; want 34 and io.ErrUnexpectedEOF", got, err) }
	if loc, err := ctx.Loc(127); err != nil || loc != 5 { t.Fatalf("Loc after explicit-position partial Get = %d, %v; want 5", loc, err) }
	if eof, err := ctx.EOF(127); err != nil || !eof { t.Fatalf("EOF after explicit-position partial Get = %v, %v; want true", eof, err) }
	if cursor, err := stream.Seek(0, io.SeekCurrent); err != nil || cursor != 5 { t.Fatalf("cursor after explicit-position partial Get = %d, %v; want 5", cursor, err) }

	// A complete retry at another explicit position supersedes the incomplete
	// Get state and publishes the new consumed end position.
	file.stream = stream
	position = 7
	got, err = ctx.GetFileBytes(127, &position, 2)
	if err != nil || string(got) != "67" { t.Fatalf("complete explicit-position retry = %q, %v; want 67", got, err) }
	if loc, err := ctx.Loc(127); err != nil || loc != 8 { t.Fatalf("Loc after explicit-position retry = %d, %v; want 8", loc, err) }
	if eof, err := ctx.EOF(127); err != nil || eof { t.Fatalf("EOF after explicit-position retry = %v, %v; want false", eof, err) }
	if cursor, err := stream.Seek(0, io.SeekCurrent); err != nil || cursor != 8 { t.Fatalf("cursor after explicit-position retry = %d, %v; want 8", cursor, err) }
	if err := ctx.CloseFileNumber(127); err != nil { t.Fatal(err) }
}


// TestBinaryGetStatementAtExplicitPositionKeepsDestinationAtomicOnEOF covers
// the source-level Get path: an explicit-position truncated Long must not
// publish a partially decoded value into the destination variable.
func TestBinaryGetStatementAtExplicitPositionKeepsDestinationAtomicOnEOF(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-get-explicit-position-atomic.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("xxAB")}
	if err := ctx.Variables.Declare("value", runtime.Long(123456), false); err != nil { t.Fatal(err) }
	executeFileSource(t, ctx, "Open \""+path+"\" For Binary Access Read Write As #128")
	file := ctx.openFiles[128]
	file.stream = prefixThenErrorReadVBAStream{VBAFileStream: file.stream, limit: 2, err: io.EOF}
	if err := executeFileSourceResult(t, ctx, "Get #128, 3, value"); !errors.Is(err, io.ErrUnexpectedEOF) { t.Fatalf("explicit-position Get error = %v; want io.ErrUnexpectedEOF", err) }
	got, err := ctx.Variables.Get("value")
	if err != nil { t.Fatal(err) }
	if number, err := got.Int64(); err != nil || number != 123456 { t.Fatalf("destination after truncated explicit-position Get = %v, %v; want unchanged 123456", got, err) }
	if loc, err := ctx.Loc(128); err != nil || loc != 4 { t.Fatalf("Loc after truncated explicit-position Get = %d, %v; want 4", loc, err) }
	if eof, err := ctx.EOF(128); err != nil || !eof { t.Fatalf("EOF after truncated explicit-position Get = %v, %v; want true", eof, err) }
	if cursor, err := file.stream.Seek(0, io.SeekCurrent); err != nil || cursor != 4 { t.Fatalf("cursor after truncated explicit-position Get = %d, %v; want 4", cursor, err) }
	if err := ctx.CloseFileNumber(128); err != nil { t.Fatal(err) }
}


func TestBinaryGetZeroByteCountClearsEOFWithoutConsumingBytes(t *testing.T) {
	tests := []struct {
		name string
		position *int64
		wantCursor int64
		wantLoc int64
	}{
		{name: "implicit position", wantCursor: 0, wantLoc: 2},
		{name: "explicit position", position: func() *int64 { value := int64(5); return &value }(), wantCursor: 4, wantLoc: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "binary-get-zero-count-" + strings.ReplaceAll(tt.name, " ", "-") + ".dat"
			stream := &memoryVBAStream{data: []byte("ABCD")}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(129, path, VBAFileBinary, VBAFileRead); err != nil { t.Fatal(err) }
			file := ctx.openFiles[129]
			file.lastLoc = 2
			file.lastGetIncomplete = true
			if _, err := ctx.GetFileBytes(129, tt.position, 0); err != nil { t.Fatalf("zero-byte Get error = %v", err) }
			if eof, err := ctx.EOF(129); err != nil || eof { t.Fatalf("EOF after zero-byte Get = %v, %v; want false", eof, err) }
			if loc, err := ctx.Loc(129); err != nil || loc != tt.wantLoc { t.Fatalf("Loc after zero-byte Get = %d, %v; want %d", loc, err, tt.wantLoc) }
			if cursor, err := stream.Seek(0, io.SeekCurrent); err != nil || cursor != tt.wantCursor { t.Fatalf("cursor after zero-byte Get = %d, %v; want %d", cursor, err, tt.wantCursor) }
			if err := ctx.CloseFileNumber(129); err != nil { t.Fatal(err) }
		})
	}
}


func TestRandomGetImplicitRetryAfterNonEOFProviderErrorRetriesSameRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-get-provider-error-implicit-retry.dat"
	base := &memoryVBAStream{data: []byte{101, 0, 0, 0, 202, 0, 0, 0, 47, 1, 0, 0}}
	fs.files[path] = base
	if err := ctx.Variables.Declare("value", runtime.Long(0), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \""+path+"\" For Random Access Read Write As #145 Len = 4\nGet #145, 1, value")
	file := ctx.openFiles[145]
	providerErr := errors.New("temporary provider failure")
	file.stream = prefixThenErrorReadVBAStream{VBAFileStream: base, limit: 2, err: providerErr}
	partial, err := ctx.GetFileRecord(145, 2)
	if !errors.Is(err, providerErr) || !bytes.Equal(partial, []byte{202, 0}) {
		t.Fatalf("explicit record 2 partial Get = %v, %v; want prefix and provider error", partial, err)
	}
	if loc, err := ctx.Loc(145); err != nil || loc != 1 {
		t.Fatalf("Loc after incomplete record 2 = %d, %v; want 1", loc, err)
	}
	if eof, err := ctx.EOF(145); err != nil || eof {
		t.Fatalf("EOF after non-EOF provider failure = %v, %v; want false", eof, err)
	}
	file.stream = base
	executeFileSource(t, ctx, "Get #145,, value")
	got, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 202 {
		t.Fatalf("implicit Get after provider failure = %v, want record 2 value 202", got)
	}
	if loc, err := ctx.Loc(145); err != nil || loc != 2 {
		t.Fatalf("Loc after implicit retry = %d, %v; want 2", loc, err)
	}
	if eof, err := ctx.EOF(145); err != nil || eof {
		t.Fatalf("EOF after successful implicit retry = %v, %v; want false", eof, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after implicit retry = %d, %v; want 8", cursor, err)
	}
	// A later Seek must supersede the implicit record position established
	// by the retry; the following omitted-record Get starts at record 3.
	executeFileSource(t, ctx, "Seek #145, 3\nGet #145,, value")
	got, err = ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 303 {
		t.Fatalf("implicit Get after Seek following retry = %v, want 303", got)
	}
	if loc, err := ctx.Loc(145); err != nil || loc != 3 {
		t.Fatalf("Loc after Seek+Get = %d, %v; want 3", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 12 {
		t.Fatalf("cursor after Seek+Get = %d, %v; want 12", cursor, err)
	}
	if err := ctx.CloseFileNumber(145); err != nil {
		t.Fatal(err)
	}
}

func TestRandomGetImplicitRetryAfterExplicitRecordEOFReadsNextUncompletedRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-get-explicit-eof-implicit-retry.dat"
	base := &memoryVBAStream{data: []byte{101, 0, 0, 0, 202, 0, 0, 0, 47, 1, 0, 0}}
	fs.files[path] = base
	if err := ctx.Variables.Declare("value", runtime.Long(0), false); err != nil { t.Fatal(err) }
	executeFileSource(t, ctx, "Open \""+path+"\" For Random Access Read Write As #130 Len = 4\nGet #130, 1, value")
	got, err := ctx.Variables.Get("value")
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 101 { t.Fatalf("first Random Get = %v, want 101", got) }

	file := ctx.openFiles[130]
	file.stream = prefixThenErrorReadVBAStream{VBAFileStream: base, limit: 2, err: io.EOF}
	partial, err := ctx.GetFileRecord(130, 2)
	if !errors.Is(err, io.ErrUnexpectedEOF) || len(partial) != 2 { t.Fatalf("explicit record 2 partial Get = %v, %v; want two bytes and io.ErrUnexpectedEOF", partial, err) }
	if loc, err := ctx.Loc(130); err != nil || loc != 1 { t.Fatalf("Loc after incomplete record 2 = %d, %v; want last complete record 1", loc, err) }
	if eof, err := ctx.EOF(130); err != nil || !eof { t.Fatalf("EOF after incomplete record 2 = %v, %v; want true", eof, err) }

	// Restore the underlying provider and omit the record argument. The failed
	// record was never completed, so implicit Get retries record 2, not 3.
	file.stream = base
	executeFileSource(t, ctx, "Get #130,, value")
	got, err = ctx.Variables.Get("value")
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 202 { t.Fatalf("implicit Get after failed record 2 = %v, want record 2 value 202", got) }
	if loc, err := ctx.Loc(130); err != nil || loc != 2 { t.Fatalf("Loc after implicit retry = %d, %v; want 2", loc, err) }
	if eof, err := ctx.EOF(130); err != nil || eof { t.Fatalf("EOF after successful implicit retry = %v, %v; want false", eof, err) }
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 { t.Fatalf("cursor after implicit retry = %d, %v; want 8", cursor, err) }
	if err := ctx.CloseFileNumber(130); err != nil { t.Fatal(err) }
}


func TestRandomGetRecordNumberBoundsAndBeyondEOFState(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-get-record-number-bounds.dat"
	stream := &memoryVBAStream{data: []byte{1, 0, 0, 0, 2, 0, 0, 0}}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(131, path, VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
	if err := ctx.SetRandomRecordLength(131, 4); err != nil { t.Fatal(err) }
	file := ctx.openFiles[131]
	file.lastLoc = 2
	invalidRecords := []int64{0, -1, int64(1 << 31)}
	for _, record := range invalidRecords {
		if _, err := ctx.GetFileRecord(131, record); err == nil { t.Fatalf("Get record %d unexpectedly succeeded", record) }
		if eof, err := ctx.EOF(131); err != nil || eof { t.Fatalf("EOF after invalid record %d = %v, %v; want unchanged false", record, eof, err) }
		if loc, err := ctx.Loc(131); err != nil || loc != 2 { t.Fatalf("Loc after invalid record %d = %d, %v; want unchanged 2", record, loc, err) }
		if cursor, err := stream.Seek(0, io.SeekCurrent); err != nil || cursor != 0 { t.Fatalf("cursor after invalid record %d = %d, %v; want unchanged 0", record, cursor, err) }
	}
	if data, err := ctx.GetFileRecord(131, 3); !errors.Is(err, io.EOF) || len(data) != 0 { t.Fatalf("Get record beyond EOF = %v, %v; want empty payload and io.EOF", data, err) }
	if eof, err := ctx.EOF(131); err != nil || !eof { t.Fatalf("EOF after valid record beyond physical EOF = %v, %v; want true", eof, err) }
	if loc, err := ctx.Loc(131); err != nil || loc != 2 { t.Fatalf("Loc after record beyond physical EOF = %d, %v; want last completed record 2", loc, err) }
	if cursor, err := stream.Seek(0, io.SeekCurrent); err != nil || cursor != 8 { t.Fatalf("cursor after record beyond physical EOF = %d, %v; want 8", cursor, err) }
	if err := ctx.CloseFileNumber(131); err != nil { t.Fatal(err) }
}


func TestBinaryGetExplicitPositionAtAndBeyondEOF(t *testing.T) {
	tests := []struct { name string; position int64; wantCursor int64 }{
		{name: "exact EOF", position: 5, wantCursor: 4},
		{name: "beyond EOF", position: 7, wantCursor: 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "binary-get-position-" + strings.ReplaceAll(tt.name, " ", "-") + ".dat"
			stream := &memoryVBAStream{data: []byte("ABCD")}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(132, path, VBAFileBinary, VBAFileRead); err != nil { t.Fatal(err) }
			file := ctx.openFiles[132]
			file.lastLoc = 2
			position := tt.position
			data, err := ctx.GetFileBytes(132, &position, 1)
			if !errors.Is(err, io.EOF) || len(data) != 0 { t.Fatalf("Get at position %d = %v, %v; want empty payload and io.EOF", position, data, err) }
			if eof, err := ctx.EOF(132); err != nil || !eof { t.Fatalf("EOF at position %d = %v, %v; want true", position, eof, err) }
			if loc, err := ctx.Loc(132); err != nil || loc != 2 { t.Fatalf("Loc at position %d = %d, %v; want retained 2", position, loc, err) }
			if cursor, err := stream.Seek(0, io.SeekCurrent); err != nil || cursor != tt.wantCursor { t.Fatalf("cursor at position %d = %d, %v; want %d", position, cursor, err, tt.wantCursor) }
			if err := ctx.CloseFileNumber(132); err != nil { t.Fatal(err) }
		})
	}
}


func TestRandomGetTruncatedRecordPreservesDestinationAtEveryPrefixLength(t *testing.T) {
	for prefixLength := 0; prefixLength < 4; prefixLength++ {
		t.Run(fmt.Sprintf("prefix_%d", prefixLength), func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := fmt.Sprintf("random-get-truncated-prefix-%d.dat", prefixLength)
			payload := []byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88}
			fs.files[path] = &memoryVBAStream{data: append([]byte(nil), payload[:4+prefixLength]...)}
			if err := ctx.Variables.Declare("value", runtime.Long(99), false); err != nil { t.Fatal(err) }
			executeFileSource(t, ctx, fmt.Sprintf("Open %q For Random Access Read As #133 Len = 4", path))
			tokens, lexDiagnostics := lexer.New("Get #133, 2, value").Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, parseDiagnostics := parser.New(tokens).ParseStatements()
			if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
			if err := ctx.Execute(statements); err == nil { t.Fatalf("Get record 2 with %d-byte prefix unexpectedly succeeded", prefixLength) }
			got, err := ctx.Variables.Get("value")
			if err != nil { t.Fatal(err) }
			if equal, equalErr := got.Equal(runtime.Long(99)); equalErr != nil || !equal { t.Fatalf("destination after %d-byte truncated record = %v, equal=%v err=%v; want unchanged 99", prefixLength, got, equal, equalErr) }
			if eof, err := ctx.EOF(133); err != nil || !eof { t.Fatalf("EOF after %d-byte prefix = %v, %v; want true", prefixLength, eof, err) }
			if loc, err := ctx.Loc(133); err != nil || loc != 0 { t.Fatalf("Loc after incomplete first Get = %d, %v; want 0", loc, err) }
			if position, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || position != int64(4+prefixLength) { t.Fatalf("cursor after %d-byte prefix = %d, %v; want %d", prefixLength, position, err, 4+prefixLength) }

			// Repair the provider contents without replacing the open stream.
			// A repeated source-level Get for the same record must now succeed,
			// clear the last-Get EOF state, and publish the complete value.
			stream := fs.files[path]
			stream.data = append([]byte(nil), payload...)
			executeFileSource(t, ctx, "Get #133, 2, value")
			got, err = ctx.Variables.Get("value")
			if err != nil { t.Fatal(err) }
			want := int64(int32(binary.LittleEndian.Uint32(payload[4:])))
			if value, valueErr := got.Int64(); valueErr != nil || value != want { t.Fatalf("destination after record retry = %v, %v; want %d", got, valueErr, want) }
			if eof, err := ctx.EOF(133); err != nil || eof { t.Fatalf("EOF after successful retry = %v, %v; want false", eof, err) }
			if loc, err := ctx.Loc(133); err != nil || loc != 2 { t.Fatalf("Loc after successful retry = %d, %v; want record 2", loc, err) }
			if position, err := stream.Seek(0, io.SeekCurrent); err != nil || position != 8 { t.Fatalf("cursor after successful retry = %d, %v; want 8", position, err) }
			if err := ctx.CloseFileNumber(133); err != nil { t.Fatal(err) }
		})
	}
}

// TestRandomGetProviderReadFailureDoesNotMasqueradeAsEOF verifies that a
// provider I/O failure is distinct from a physically incomplete Random record.
// Retrying the requested record after provider recovery must publish it once.
func TestRandomGetProviderReadFailureDoesNotMasqueradeAsEOF(t *testing.T) {
	for _, priorEOF := range []bool{false, true} {
		name := "prior EOF false"
		if priorEOF { name = "prior EOF true" }
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "random-get-provider-read-failure-retry.dat"
			base := &memoryVBAStream{data: []byte{11, 0, 0, 0, 22, 0, 0, 0}}
			fs.files[path] = base
			if err := ctx.OpenFileNumber(134, path, VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
			if err := ctx.SetRandomRecordLength(134, 4); err != nil { t.Fatal(err) }

			file := ctx.openFiles[134]
			file.lastLoc = 1
			file.lastGetIncomplete = priorEOF
			providerErr := errors.New("injected provider read failure")
			file.stream = prefixThenErrorReadVBAStream{VBAFileStream: base, limit: 2, err: providerErr}

			partial, err := ctx.GetFileRecord(134, 2)
			if !errors.Is(err, providerErr) || errors.Is(err, io.EOF) {
				t.Fatalf("Random Get provider error = %v; want injected non-EOF error", err)
			}
			if len(partial) != 2 || !bytes.Equal(partial, []byte{22, 0}) {
				t.Fatalf("partial provider read = %v; want [22 0]", partial)
			}
			if loc, locErr := ctx.Loc(134); locErr != nil || loc != 1 {
				t.Fatalf("Loc after provider failure = %d, %v; want prior complete record 1", loc, locErr)
			}
			// EOF describes the latest Get attempt. A non-EOF provider
			// failure must clear any stale incomplete-read result.
			if eof, eofErr := ctx.EOF(134); eofErr != nil || eof {
				t.Fatalf("EOF after non-EOF provider failure = %v, %v; want false (prior EOF %v)", eof, eofErr, priorEOF)
			}

			// Restore the provider and retry the same record. The failed read
			// must not cause implicit advancement or publish a partial value.
			file.stream = base
			got, err := ctx.GetFileRecord(134, 2)
			if err != nil { t.Fatalf("retry Random Get: %v", err) }
			if !bytes.Equal(got, []byte{22, 0, 0, 0}) {
				t.Fatalf("retried record = %v; want [22 0 0 0]", got)
			}
			if loc, locErr := ctx.Loc(134); locErr != nil || loc != 2 {
				t.Fatalf("Loc after successful retry = %d, %v; want 2", loc, locErr)
			}
			if eof, eofErr := ctx.EOF(134); eofErr != nil || eof {
				t.Fatalf("EOF after successful retry = %v, %v; want false", eof, eofErr)
			}
			if cursor, seekErr := base.Seek(0, io.SeekCurrent); seekErr != nil || cursor != 8 {
				t.Fatalf("cursor after successful retry = %d, %v; want 8", cursor, seekErr)
			}
			if err := ctx.CloseFileNumber(134); err != nil { t.Fatal(err) }
		})
	}
}

// TestBinaryAndRandomGetCompleteReadWinsOverDeferredProviderError verifies
// io.Reader's contract that a full requested byte count completes the Get;
// an accompanying error is deferred because no bytes remain to be requested.
func TestBinaryAndRandomGetCompleteReadWinsOverDeferredProviderError(t *testing.T) {
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom} {
		name := "Binary"
		if mode == VBAFileRandom { name = "Random" }
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "get-complete-read-with-deferred-error-" + name + ".dat"
			payload := []byte{0x11, 0x22, 0x33, 0x44}
			base := &memoryVBAStream{data: append([]byte(nil), payload...)}
			fs.files[path] = base
			if err := ctx.OpenFileNumber(135, path, mode, VBAFileRead); err != nil { t.Fatal(err) }
			if mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(135, len(payload)); err != nil { t.Fatal(err) }
			}
			file := ctx.openFiles[135]
			file.stream = prefixThenErrorReadVBAStream{
				VBAFileStream: base,
				limit: len(payload),
				err: errors.New("deferred provider error after complete payload"),
			}

			var got []byte
			var err error
			if mode == VBAFileBinary {
				got, err = ctx.GetFileBytes(135, nil, len(payload))
			} else {
				got, err = ctx.GetFileRecord(135, 1)
			}
			if err != nil || !bytes.Equal(got, payload) {
				t.Fatalf("%s Get = %v, %v; want complete payload %v and nil error", name, got, err, payload)
			}
			if eof, eofErr := ctx.EOF(135); eofErr != nil || eof {
				t.Fatalf("EOF after complete %s Get = %v, %v; want false", name, eof, eofErr)
			}
			wantLoc := int64(len(payload))
			if mode == VBAFileRandom { wantLoc = 1 }
			if loc, locErr := ctx.Loc(135); locErr != nil || loc != wantLoc {
				t.Fatalf("Loc after complete %s Get = %d, %v; want %d", name, loc, locErr, wantLoc)
			}
			if cursor, seekErr := base.Seek(0, io.SeekCurrent); seekErr != nil || cursor != int64(len(payload)) {
				t.Fatalf("cursor after complete %s Get = %d, %v; want %d", name, cursor, seekErr, len(payload))
			}
			if err := ctx.CloseFileNumber(135); err != nil { t.Fatal(err) }
		})
	}
}

// seekFailureVBAStream injects a provider Seek failure without moving the
// underlying stream cursor.
type seekFailureVBAStream struct {
	VBAFileStream
	err error
}

func (s seekFailureVBAStream) Seek(offset int64, whence int) (int64, error) {
	return 0, s.err
}

// TestRandomGetSeekFailurePreservesLastGetState verifies that a failed seek
// does not read bytes, change Loc, or overwrite the previous EOF state.
func TestRandomGetSeekFailurePreservesLastGetState(t *testing.T) {
	for _, priorEOF := range []bool{false, true} {
		name := "prior EOF false"
		if priorEOF { name = "prior EOF true" }
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "random-get-seek-failure-preserves-state.dat"
			base := &memoryVBAStream{data: []byte{11, 0, 0, 0, 22, 0, 0, 0}}
			fs.files[path] = base
			if err := ctx.OpenFileNumber(136, path, VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
			if err := ctx.SetRandomRecordLength(136, 4); err != nil { t.Fatal(err) }

			file := ctx.openFiles[136]
			file.lastLoc = 1
			file.lastGetIncomplete = priorEOF
			seekErr := errors.New("injected provider seek failure")
			file.stream = seekFailureVBAStream{VBAFileStream: base, err: seekErr}

			if got, err := ctx.GetFileRecord(136, 2); !errors.Is(err, seekErr) || len(got) != 0 {
				t.Fatalf("Random Get after seek failure = %v, %v; want empty payload and injected error", got, err)
			}
			if eof, err := ctx.EOF(136); err != nil || eof != priorEOF {
				t.Fatalf("EOF after failed seek = %v, %v; want preserved %v", eof, err, priorEOF)
			}
			if loc, err := ctx.Loc(136); err != nil || loc != 1 {
				t.Fatalf("Loc after failed seek = %d, %v; want prior completed record 1", loc, err)
			}
			if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 0 {
				t.Fatalf("underlying cursor after failed seek = %d, %v; want 0 (no read)", cursor, err)
			}

			// Recovery must permit the same requested record to be read.
			file.stream = base
			got, err := ctx.GetFileRecord(136, 2)
			if err != nil || !bytes.Equal(got, []byte{22, 0, 0, 0}) {
				t.Fatalf("Random Get after seek recovery = %v, %v; want record 2", got, err)
			}
			if eof, err := ctx.EOF(136); err != nil || eof {
				t.Fatalf("EOF after recovered Get = %v, %v; want false", eof, err)
			}
			if loc, err := ctx.Loc(136); err != nil || loc != 2 {
				t.Fatalf("Loc after recovered Get = %d, %v; want 2", loc, err)
			}
			if err := ctx.CloseFileNumber(136); err != nil { t.Fatal(err) }
		})
	}
}

// TestRandomPutSeekFailureDoesNotModifyFileOrAdvanceLoc verifies that a
// provider seek failure happens before any record bytes are written. The
// previous Loc and underlying cursor remain intact, and retry succeeds after
// the provider is restored.
func TestRandomPutSeekFailureDoesNotModifyFileOrAdvanceLoc(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-put-seek-failure-retry.dat"
	original := []byte("........")
	base := &memoryVBAStream{data: append([]byte(nil), original...)}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(137, path, VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
	if err := ctx.SetRandomRecordLength(137, 4); err != nil { t.Fatal(err) }

	file := ctx.openFiles[137]
	file.lastLoc = 1
	seekErr := errors.New("injected Random Put seek failure")
	file.stream = seekFailureVBAStream{VBAFileStream: base, err: seekErr}
	if err := ctx.PutFileRecord(137, 2, []byte("ABCD")); !errors.Is(err, seekErr) {
		t.Fatalf("PutFileRecord error = %v; want injected seek error", err)
	}
	if !bytes.Equal(fs.files[path].data, original) {
		t.Fatalf("file changed after failed pre-write seek: %q; want %q", fs.files[path].data, original)
	}
	if loc, err := ctx.Loc(137); err != nil || loc != 1 {
		t.Fatalf("Loc after failed pre-write seek = %d, %v; want 1", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 0 {
		t.Fatalf("underlying cursor after failed pre-write seek = %d, %v; want 0", cursor, err)
	}

	file.stream = base
	if err := ctx.PutFileRecord(137, 2, []byte("ABCD")); err != nil {
		t.Fatalf("retry Random Put after seek recovery: %v", err)
	}
	if got, want := string(fs.files[path].data), "....ABCD"; got != want {
		t.Fatalf("file after successful retry = %q; want %q", got, want)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after successful retry = %d, %v; want 8", cursor, err)
	}
	if loc, err := ctx.Loc(137); err != nil || loc != 2 {
		t.Fatalf("Loc after successful retry = %d, %v; want 2", loc, err)
	}
	if err := ctx.CloseFileNumber(137); err != nil { t.Fatal(err) }
}

// TestRandomPutZeroProgressWriteCanBeRetried verifies that a provider returning
// (0, nil) for a non-empty record is normalized to io.ErrShortWrite. No record
// is committed, and the same record can be retried after provider recovery.
func TestRandomPutZeroProgressWriteCanBeRetried(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-zero-progress-put-retry.dat"
	original := []byte("........")
	base := &memoryVBAStream{data: append([]byte(nil), original...)}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(138, path, VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
	if err := ctx.SetRandomRecordLength(138, 4); err != nil { t.Fatal(err) }

	file := ctx.openFiles[138]
	file.lastLoc = 1
	file.stream = prefixThenErrorVBAStream{VBAFileStream: base, limit: 0}
	if err := ctx.PutFileRecord(138, 2, []byte("ABCD")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("zero-progress Random Put error = %v; want io.ErrShortWrite", err)
	}
	if !bytes.Equal(fs.files[path].data, original) {
		t.Fatalf("file changed after zero-progress Put: %q; want %q", fs.files[path].data, original)
	}
	if loc, err := ctx.Loc(138); err != nil || loc != 1 {
		t.Fatalf("Loc after zero-progress Put = %d, %v; want prior record 1", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 4 {
		t.Fatalf("cursor after zero-progress Put = %d, %v; want target record offset 4", cursor, err)
	}

	file.stream = base
	if err := ctx.PutFileRecord(138, 2, []byte("ABCD")); err != nil {
		t.Fatalf("retry Random Put after zero-progress write: %v", err)
	}
	if got, want := string(fs.files[path].data), "....ABCD"; got != want {
		t.Fatalf("file after successful retry = %q; want %q", got, want)
	}
	if loc, err := ctx.Loc(138); err != nil || loc != 2 {
		t.Fatalf("Loc after successful retry = %d, %v; want 2", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after successful retry = %d, %v; want 8", cursor, err)
	}
	if err := ctx.CloseFileNumber(138); err != nil { t.Fatal(err) }
}

// failOnceAtSeekVBAStream fails one absolute seek to a selected offset and
// delegates all other stream operations to the backing provider.
type failOnceAtSeekVBAStream struct {
	VBAFileStream
	offset int64
	err error
	failed bool
}

func (s *failOnceAtSeekVBAStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart && offset == s.offset && !s.failed {
		s.failed = true
		return 0, s.err
	}
	return s.VBAFileStream.Seek(offset, whence)
}

// Preserve optional stream capabilities when this fault-injection wrapper is
// installed around a writable provider. Seek tests still need Binary Seek to
// extend the backing file before the selected positioning failure is injected.
func (s *failOnceAtSeekVBAStream) Truncate(size int64) error {
	resizer, ok := s.VBAFileStream.(VBAFileStreamResizer)
	if !ok {
		return fmt.Errorf("backing stream does not support truncate")
	}
	return resizer.Truncate(size)
}

// TestRandomPutAdvanceSeekFailureRetainsWrittenRecordAndCanRetry verifies
// that a failed post-write positioning operation reports an error without
// pretending the accepted record bytes were rolled back.
func TestRandomPutAdvanceSeekFailureRetainsWrittenRecordAndCanRetry(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-put-advance-seek-failure-retry.dat"
	base := &memoryVBAStream{data: []byte("........")}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(139, path, VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
	if err := ctx.SetRandomRecordLength(139, 4); err != nil { t.Fatal(err) }

	advanceErr := errors.New("injected next-record seek failure")
	provider := &failOnceAtSeekVBAStream{VBAFileStream: base, offset: 8, err: advanceErr}
	file := ctx.openFiles[139]
	file.stream = provider
	file.lastLoc = 1

	if err := ctx.PutFileRecord(139, 2, []byte("AB")); !errors.Is(err, advanceErr) {
		t.Fatalf("PutFileRecord post-write seek error = %v; want injected error", err)
	}
	if got, want := string(fs.files[path].data), "....AB.."; got != want {
		t.Fatalf("file after post-write seek failure = %q; want accepted record %q", got, want)
	}
	if loc, err := ctx.Loc(139); err != nil || loc != 2 {
		t.Fatalf("Loc after accepted record with failed advance = %d, %v; want 2", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 6 {
		t.Fatalf("cursor after failed advance seek = %d, %v; want restored post-write position 6", cursor, err)
	}

	if err := ctx.PutFileRecord(139, 2, []byte("AB")); err != nil {
		t.Fatalf("retry Random Put after advance-seek recovery: %v", err)
	}
	if got, want := string(fs.files[path].data), "....AB.."; got != want {
		t.Fatalf("file after successful retry = %q; want %q", got, want)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after successful retry = %d, %v; want 8", cursor, err)
	}
	if loc, err := ctx.Loc(139); err != nil || loc != 2 {
		t.Fatalf("Loc after successful retry = %d, %v; want 2", loc, err)
	}
	if err := ctx.CloseFileNumber(139); err != nil { t.Fatal(err) }
}

// TestBinaryPutZeroProgressWriteCanBeRetried verifies that Binary Put treats
// a zero-byte nil-error write as a short write and preserves byte Loc until a
// retry accepts data.
func TestBinaryPutZeroProgressWriteCanBeRetried(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-zero-progress-put-retry.dat"
	original := []byte("........")
	base := &memoryVBAStream{data: append([]byte(nil), original...)}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(140, path, VBAFileBinary, VBAFileReadWrite); err != nil { t.Fatal(err) }

	file := ctx.openFiles[140]
	file.lastLoc = 3
	file.stream = prefixThenErrorVBAStream{VBAFileStream: base, limit: 0}
	position := int64(2)
	if err := ctx.PutFileBytes(140, &position, []byte("ABCD")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("zero-progress Binary Put error = %v; want io.ErrShortWrite", err)
	}
	if !bytes.Equal(fs.files[path].data, original) {
		t.Fatalf("file changed after zero-progress Binary Put: %q; want %q", fs.files[path].data, original)
	}
	if loc, err := ctx.Loc(140); err != nil || loc != 3 {
		t.Fatalf("Loc after zero-progress Binary Put = %d, %v; want prior byte Loc 3", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 1 {
		t.Fatalf("cursor after zero-progress Binary Put = %d, %v; want explicit position offset 1", cursor, err)
	}

	file.stream = base
	if err := ctx.PutFileBytes(140, &position, []byte("ABCD")); err != nil {
		t.Fatalf("retry Binary Put after zero-progress write: %v", err)
	}
	if got, want := string(fs.files[path].data), ".ABCD..."; got != want {
		t.Fatalf("file after successful Binary retry = %q; want %q", got, want)
	}
	if loc, err := ctx.Loc(140); err != nil || loc != 5 {
		t.Fatalf("Loc after successful Binary retry = %d, %v; want 5", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 5 {
		t.Fatalf("cursor after successful Binary retry = %d, %v; want 5", cursor, err)
	}
	if err := ctx.CloseFileNumber(140); err != nil { t.Fatal(err) }
}

type failOnceTruncateVBAStream struct {
	VBAFileStream
	err error
	failed bool
}

func (s *failOnceTruncateVBAStream) Truncate(size int64) error {
	if !s.failed {
		s.failed = true
		return s.err
	}
	resizer, ok := s.VBAFileStream.(VBAFileStreamResizer)
	if !ok { return fmt.Errorf("backing stream does not support truncate") }
	return resizer.Truncate(size)
}

// TestBinarySeekExtentFailurePreservesStateAndCanRetry verifies that a
// failed Binary Seek extension leaves the stream cursor and last Get/Put
// bookkeeping untouched, and that a retry can extend and reposition.
func TestBinarySeekExtentFailurePreservesStateAndCanRetry(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-seek-extent-failure-retry.dat"
	base := &memoryVBAStream{data: []byte("....")}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(151, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := base.Seek(1, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[151]
	file.lastLoc = 2
	file.lastGetIncomplete = true
	extentErr := errors.New("injected Binary Seek extent failure")
	provider := &failOnceTruncateVBAStream{VBAFileStream: base, err: extentErr}
	file.stream = provider

	position := int64(9)
	if _, err := ctx.SeekFileNumber(151, &position); !errors.Is(err, extentErr) {
		t.Fatalf("Binary Seek extent error = %v; want injected failure", err)
	}
	if got, want := string(fs.files[path].data), "...."; got != want {
		t.Fatalf("file after failed Binary Seek extension = %q; want unchanged %q", got, want)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 1 {
		t.Fatalf("cursor after failed Binary Seek extension = %d, %v; want unchanged 1", cursor, err)
	}
	if loc, err := ctx.Loc(151); err != nil || loc != 2 {
		t.Fatalf("Loc after failed Binary Seek = %d, %v; want prior value 2", loc, err)
	}
	if eof, err := ctx.EOF(151); err != nil || !eof {
		t.Fatalf("EOF after failed Binary Seek = %v, %v; want prior incomplete-Get state true", eof, err)
	}

	gotPosition, err := ctx.SeekFileNumber(151, &position)
	if err != nil || gotPosition != 9 {
		t.Fatalf("retry Binary Seek = %d, %v; want position 9", gotPosition, err)
	}
	if got, want := string(fs.files[path].data), "....\x00\x00\x00\x00\x00"; got != want {
		t.Fatalf("file after successful Binary Seek retry = %q; want %q", got, want)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after successful Binary Seek = %d, %v; want offset 8", cursor, err)
	}
	if loc, err := ctx.Loc(151); err != nil || loc != 2 {
		t.Fatalf("Loc after successful Binary Seek = %d, %v; want prior value 2", loc, err)
	}
	if eof, err := ctx.EOF(151); err != nil || !eof {
		t.Fatalf("EOF after successful Binary Seek = %v, %v; want prior incomplete-Get state true", eof, err)
	}
	if err := ctx.CloseFileNumber(151); err != nil {
		t.Fatal(err)
	}
}

// TestBinarySeekPositionFailureRetainsExtendedFileAndCanRetry verifies that
// a successful extension is retained when the subsequent Binary positioning
// seek fails, while the prior cursor and logical state remain intact.
func TestBinarySeekPositionFailureRetainsExtendedFileAndCanRetry(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-seek-position-failure-retry.dat"
	base := &memoryVBAStream{data: []byte("....")}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(152, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := base.Seek(1, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[152]
	file.lastLoc = 3
	file.lastGetIncomplete = true
	seekErr := errors.New("injected Binary Seek positioning failure")
	provider := &failOnceAtSeekVBAStream{VBAFileStream: base, offset: 8, err: seekErr}
	file.stream = provider

	position := int64(9)
	if _, err := ctx.SeekFileNumber(152, &position); !errors.Is(err, seekErr) {
		t.Fatalf("Binary Seek positioning error = %v; want injected error", err)
	}
	if got, want := string(fs.files[path].data), "....\x00\x00\x00\x00\x00"; got != want {
		t.Fatalf("file after positioning failure = %q; want retained extension %q", got, want)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 1 {
		t.Fatalf("cursor after positioning failure = %d, %v; want unchanged 1", cursor, err)
	}
	if loc, err := ctx.Loc(152); err != nil || loc != 3 {
		t.Fatalf("Loc after positioning failure = %d, %v; want prior value 3", loc, err)
	}
	if eof, err := ctx.EOF(152); err != nil || !eof {
		t.Fatalf("EOF after positioning failure = %v, %v; want prior incomplete-Get state true", eof, err)
	}

	gotPosition, err := ctx.SeekFileNumber(152, &position)
	if err != nil || gotPosition != 9 {
		t.Fatalf("retry Binary Seek = %d, %v; want position 9", gotPosition, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after successful retry = %d, %v; want offset 8", cursor, err)
	}
	if loc, err := ctx.Loc(152); err != nil || loc != 3 {
		t.Fatalf("Loc after successful retry = %d, %v; want prior value 3", loc, err)
	}
	if eof, err := ctx.EOF(152); err != nil || !eof {
		t.Fatalf("EOF after successful retry = %v, %v; want prior incomplete-Get state true", eof, err)
	}
	if err := ctx.CloseFileNumber(152); err != nil {
		t.Fatal(err)
	}
}

// TestRandomPutExtentFailureRetainsWrittenPrefixAndCanRetry covers a short
// Random record whose payload is accepted before the provider fails to extend
// the record extent to its configured length.
func TestRandomPutExtentFailureRetainsWrittenPrefixAndCanRetry(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-put-extent-failure-retry.dat"
	base := &memoryVBAStream{data: []byte("....")}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(141, path, VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
	if err := ctx.SetRandomRecordLength(141, 4); err != nil { t.Fatal(err) }

	extentErr := errors.New("injected record extent failure")
	provider := &failOnceTruncateVBAStream{VBAFileStream: base, err: extentErr}
	file := ctx.openFiles[141]
	file.stream = provider
	file.lastLoc = 1

	if err := ctx.PutFileRecord(141, 2, []byte("AB")); !errors.Is(err, extentErr) {
		t.Fatalf("Random Put extent error = %v; want injected failure", err)
	}
	if got, want := string(fs.files[path].data), "....AB"; got != want {
		t.Fatalf("file after extent failure = %q; want accepted prefix %q", got, want)
	}
	if loc, err := ctx.Loc(141); err != nil || loc != 2 {
		t.Fatalf("Loc after extent failure = %d, %v; want accepted record 2", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 6 {
		t.Fatalf("cursor after extent failure = %d, %v; want 6", cursor, err)
	}

	if err := ctx.PutFileRecord(141, 2, []byte("AB")); err != nil {
		t.Fatalf("retry Random Put after extent recovery: %v", err)
	}
	if got, want := string(fs.files[path].data), "....AB\x00\x00"; got != want {
		t.Fatalf("file after successful extent retry = %q; want %q", got, want)
	}
	if loc, err := ctx.Loc(141); err != nil || loc != 2 {
		t.Fatalf("Loc after successful retry = %d, %v; want 2", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after successful retry = %d, %v; want 8", cursor, err)
	}
	if err := ctx.CloseFileNumber(141); err != nil { t.Fatal(err) }
}

// TestRandomSeekExtentFailurePreservesCursorAndCanRetry verifies that a
// failed file extension prevents Random Seek from moving the stream, while a
// later retry extends the file and positions at the requested record.
func TestRandomSeekExtentFailurePreservesCursorAndCanRetry(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-seek-extent-failure-retry.dat"
	base := &memoryVBAStream{data: []byte("....")}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(142, path, VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
	if err := ctx.SetRandomRecordLength(142, 4); err != nil { t.Fatal(err) }
	if _, err := base.Seek(1, io.SeekStart); err != nil { t.Fatal(err) }

	extentErr := errors.New("injected Random Seek extent failure")
	provider := &failOnceTruncateVBAStream{VBAFileStream: base, err: extentErr}
	file := ctx.openFiles[142]
	file.stream = provider
	file.lastLoc = 1

	if _, err := ctx.SeekFileRecord(142, 3); !errors.Is(err, extentErr) {
		t.Fatalf("SeekFileRecord extent error = %v; want injected failure", err)
	}
	if got, want := string(fs.files[path].data), "...."; got != want {
		t.Fatalf("file after failed Random Seek extension = %q; want %q", got, want)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 1 {
		t.Fatalf("cursor after failed Random Seek extension = %d, %v; want unchanged cursor 1", cursor, err)
	}
	if loc, err := ctx.Loc(142); err != nil || loc != 1 {
		t.Fatalf("Loc after failed Random Seek extension = %d, %v; want prior Loc 1", loc, err)
	}

	gotRecord, err := ctx.SeekFileRecord(142, 3)
	if err != nil || gotRecord != 3 {
		t.Fatalf("retry SeekFileRecord = %d, %v; want record 3", gotRecord, err)
	}
	if got, want := string(fs.files[path].data), "....\x00\x00\x00\x00\x00\x00\x00\x00"; got != want {
		t.Fatalf("file after successful Random Seek extension = %q; want %q", got, want)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after successful Random Seek = %d, %v; want record 3 offset 8", cursor, err)
	}
	if loc, err := ctx.Loc(142); err != nil || loc != 1 {
		t.Fatalf("Loc after successful Random Seek = %d, %v; want last completed record 1", loc, err)
	}
	if err := ctx.CloseFileNumber(142); err != nil { t.Fatal(err) }
}

// TestRandomSeekPositionFailureRetainsExtendedFileAndCanRetry verifies that
// extension is not rolled back when the subsequent positioning seek fails,
// while the stream cursor is restored and a retry can complete the Seek.
func TestRandomSeekPositionFailureRetainsExtendedFileAndCanRetry(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-seek-position-failure-retry.dat"
	base := &memoryVBAStream{data: []byte("....")}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(143, path, VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
	if err := ctx.SetRandomRecordLength(143, 4); err != nil { t.Fatal(err) }
	if _, err := base.Seek(1, io.SeekStart); err != nil { t.Fatal(err) }

	seekErr := errors.New("injected Random Seek positioning failure")
	provider := &failOnceAtSeekVBAStream{VBAFileStream: base, offset: 8, err: seekErr}
	file := ctx.openFiles[143]
	file.stream = provider
	file.lastLoc = 1

	if _, err := ctx.SeekFileRecord(143, 3); !errors.Is(err, seekErr) {
		t.Fatalf("SeekFileRecord positioning error = %v; want injected failure", err)
	}
	if got, want := string(fs.files[path].data), "....\x00\x00\x00\x00\x00\x00\x00\x00"; got != want {
		t.Fatalf("file after positioning failure = %q; want retained extension %q", got, want)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 1 {
		t.Fatalf("cursor after positioning failure = %d, %v; want restored cursor 1", cursor, err)
	}
	if loc, err := ctx.Loc(143); err != nil || loc != 1 {
		t.Fatalf("Loc after positioning failure = %d, %v; want last completed record 1", loc, err)
	}

	gotRecord, err := ctx.SeekFileRecord(143, 3)
	if err != nil || gotRecord != 3 { t.Fatalf("retry SeekFileRecord = %d, %v; want record 3", gotRecord, err) }
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after successful retry = %d, %v; want target offset 8", cursor, err)
	}
	if loc, err := ctx.Loc(143); err != nil || loc != 1 {
		t.Fatalf("Loc after successful retry = %d, %v; want last completed record 1", loc, err)
	}
	if err := ctx.CloseFileNumber(143); err != nil { t.Fatal(err) }
}

// TestBinaryGetPositionSeekFailurePreservesStateAndCanRetry verifies that a
// failed explicit Binary Get positioning seek does not alter the cursor,
// Loc, or prior EOF state, and that the same Get can be retried.
func TestBinaryGetPositionSeekFailurePreservesStateAndCanRetry(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-get-position-seek-failure-retry.dat"
	base := &memoryVBAStream{data: []byte("ABCD")}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(144, path, VBAFileBinary, VBAFileRead); err != nil { t.Fatal(err) }
	file := ctx.openFiles[144]
	file.lastLoc = 4
	file.lastGetIncomplete = false
	if _, err := base.Seek(1, io.SeekStart); err != nil { t.Fatal(err) }

	seekErr := errors.New("injected Binary Get position failure")
	file.stream = &failOnceAtSeekVBAStream{VBAFileStream: base, offset: 2, err: seekErr}
	position := int64(3)
	if data, err := ctx.GetFileBytes(144, &position, 2); !errors.Is(err, seekErr) || len(data) != 0 {
		t.Fatalf("Binary Get after positioning failure = %q, %v; want empty data and injected error", data, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 1 {
		t.Fatalf("cursor after failed Binary Get positioning = %d, %v; want restored cursor 1", cursor, err)
	}
	if loc, err := ctx.Loc(144); err != nil || loc != 4 {
		t.Fatalf("Loc after failed Binary Get positioning = %d, %v; want prior Loc 4", loc, err)
	}
	if eof, err := ctx.EOF(144); err != nil || eof {
		t.Fatalf("EOF after failed Binary Get positioning = %v, %v; want unchanged false", eof, err)
	}

	data, err := ctx.GetFileBytes(144, &position, 2)
	if err != nil || string(data) != "CD" {
		t.Fatalf("retry Binary Get = %q, %v; want CD", data, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 4 {
		t.Fatalf("cursor after successful Binary Get = %d, %v; want 4", cursor, err)
	}
	if loc, err := ctx.Loc(144); err != nil || loc != 4 {
		t.Fatalf("Loc after successful Binary Get = %d, %v; want 4", loc, err)
	}
	if eof, err := ctx.EOF(144); err != nil || eof {
		t.Fatalf("EOF after successful Binary Get = %v, %v; want false", eof, err)
	}
	if err := ctx.CloseFileNumber(144); err != nil { t.Fatal(err) }
}

// TestBinaryPutPositionSeekFailurePreservesStateAndCanRetry verifies that an
// explicit-position Binary Put whose initial seek fails writes no bytes and
// preserves cursor/Loc, then succeeds unchanged after provider recovery.
func TestBinaryPutPositionSeekFailurePreservesStateAndCanRetry(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-put-position-seek-failure-retry.dat"
	base := &memoryVBAStream{data: []byte("ABCD")}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(145, path, VBAFileBinary, VBAFileReadWrite); err != nil { t.Fatal(err) }
	file := ctx.openFiles[145]
	file.lastLoc = 2
	file.lastGetIncomplete = false
	if _, err := base.Seek(1, io.SeekStart); err != nil { t.Fatal(err) }

	seekErr := errors.New("injected Binary Put position failure")
	file.stream = &failOnceAtSeekVBAStream{VBAFileStream: base, offset: 2, err: seekErr}
	position := int64(3)
	if err := ctx.PutFileBytes(145, &position, []byte("XY")); !errors.Is(err, seekErr) {
		t.Fatalf("Binary Put positioning error = %v; want injected error", err)
	}
	if got, want := string(fs.files[path].data), "ABCD"; got != want {
		t.Fatalf("file after failed Binary Put positioning = %q; want unchanged %q", got, want)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 1 {
		t.Fatalf("cursor after failed Binary Put positioning = %d, %v; want restored cursor 1", cursor, err)
	}
	if loc, err := ctx.Loc(145); err != nil || loc != 2 {
		t.Fatalf("Loc after failed Binary Put positioning = %d, %v; want prior Loc 2", loc, err)
	}
	if eof, err := ctx.EOF(145); err != nil || eof {
		t.Fatalf("EOF after failed Binary Put positioning = %v, %v; want false", eof, err)
	}

	if err := ctx.PutFileBytes(145, &position, []byte("XY")); err != nil {
		t.Fatalf("retry Binary Put = %v", err)
	}
	if got, want := string(fs.files[path].data), "ABXY"; got != want {
		t.Fatalf("file after successful Binary Put = %q; want %q", got, want)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 4 {
		t.Fatalf("cursor after successful Binary Put = %d, %v; want 4", cursor, err)
	}
	if loc, err := ctx.Loc(145); err != nil || loc != 4 {
		t.Fatalf("Loc after successful Binary Put = %d, %v; want 4", loc, err)
	}
	if eof, err := ctx.EOF(145); err != nil || eof {
		t.Fatalf("EOF after successful Binary Put = %v, %v; want false", eof, err)
	}
	if err := ctx.CloseFileNumber(145); err != nil { t.Fatal(err) }
}


// TestRandomPutStreamLayoutUDTRejectsRecordOverflowWithoutMutation verifies
// that declaration-stream UDT encoding is checked against the configured
// Random record length before any bytes or file position are changed.
func TestRandomPutStreamLayoutUDTRejectsRecordOverflowWithoutMutation(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "stream-udt-oversized-random-record.dat"
	original := []byte{0xde, 0xad, 0xbe, 0xef}
	fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}

	module := &ast.Module{Name: "OversizedStreamRecord", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "First", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Second", Type: &ast.TypeReference{Name: "Long"}},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	layout, err := ctx.BuildVBAUDTStreamLayout(module.Name, "Record")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil {
		t.Fatal(err)
	}
	record := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{
		"First": runtime.Long(1),
		"Second": runtime.Long(2),
	})
	if err := ctx.Variables.Declare("record", record, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \""+path+"\" For Random Access Read Write As #203 Len = 4")

	tokens, lexDiagnostics := lexer.New("Put #203, 1, record").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parse diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Random Put accepted a stream-layout UDT wider than the configured record length")
	} else if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 59 {
		t.Fatalf("oversized stream-layout UDT Random Put error = %#v, want VBA error 59 (Bad record length)", mapped)
	}
	if !bytes.Equal(fs.files[path].data, original) {
		t.Fatalf("oversized stream-layout UDT Put modified file: got %x, want %x", fs.files[path].data, original)
	}
	position, err := ctx.openFiles[203].stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if position != 0 {
		t.Fatalf("oversized stream-layout UDT Put moved stream cursor to %d, want 0", position)
	}
	if loc, err := ctx.Loc(203); err != nil || loc != 0 {
		t.Fatalf("Loc after rejected stream-layout UDT Put = %d, %v; want 0", loc, err)
	}
	_ = ctx.CloseFileNumber(203)
}


func TestReadFullVBAStreamRejectsInvalidProviderByteCounts(t *testing.T) {
	for _, count := range []int{-1, 5} {
		t.Run(fmt.Sprintf("count_%d", count), func(t *testing.T) {
			stream := invalidReadCountVBAStream{
				VBAFileStream: &memoryVBAStream{data: []byte("ABCD")},
				count:         count,
			}
			buffer := make([]byte, 4)
			n, err := readFullVBAStream(stream, buffer)
			if err == nil {
				t.Fatalf("readFullVBAStream accepted provider count %d", count)
			}
			if n != 0 {
				t.Fatalf("readFullVBAStream returned %d consumed bytes, want 0", n)
			}
			if !bytes.Equal(buffer, make([]byte, len(buffer))) {
				t.Fatalf("readFullVBAStream modified destination for invalid count: %v", buffer)
			}
		})
	}
}

// TestPutGetRandomStringUsesEvaluationContextDBCSCodec verifies that the
// configured multibyte codec reaches the real Random Put/Get path. The
// descriptor currently records encoded byte length; reference-runtime
// confirmation of that unit remains an explicit conformance follow-up.
func TestPutGetRandomStringUsesEvaluationContextDBCSCodec(t *testing.T) {
	t.Run("round trip and record cursor", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.SetFileTextCodec(testDBCSFileTextCodec{}); err != nil {
			t.Fatalf("SetFileTextCodec: %v", err)
		}
		const path = "dbcs-random-string.dat"
		fs.files[path] = &memoryVBAStream{}

		executeFileSource(t, ctx, `Dim payload As String
Open "dbcs-random-string.dat" For Random As #191 Len = 8
payload = "中"
Put #191, 1, payload
payload = ""
Get #191, 1, payload
Close #191`)

		want := []byte{2, 0, 0x81, 0x40, 0, 0, 0, 0}
		if got := fs.files[path].data; !bytes.Equal(got, want) {
			t.Fatalf("Random DBCS String record = %x, want %x", got, want)
		}
		value, err := ctx.Variables.Get("payload")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Text(); got != "中" {
			t.Fatalf("Random DBCS String round-trip = %q, want 中", got)
		}
		if got := fs.files[path].pos; got != 8 {
			t.Fatalf("stream position after Random Get = %d, want next record offset 8", got)
		}
	})

	t.Run("malformed payload does not assign destination", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.SetFileTextCodec(testDBCSFileTextCodec{}); err != nil {
			t.Fatalf("SetFileTextCodec: %v", err)
		}
		const path = "dbcs-random-string-invalid.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{2, 0, 0x81, 0, 0, 0, 0, 0}}
		if err := ctx.Variables.Declare("payload", runtime.String("unchanged"), false); err != nil {
			t.Fatal(err)
		}

		tokens, lexDiagnostics := lexer.New(`Open "dbcs-random-string-invalid.dat" For Random As #192 Len = 8
Get #192, 1, payload`).Scan()
		if len(lexDiagnostics) != 0 {
			t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
		}
		statements, parseDiagnostics := parser.New(tokens).ParseStatements()
		if len(parseDiagnostics) != 0 {
			t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
		}
		if err := ctx.Execute(statements); err == nil {
			t.Fatal("Get with malformed DBCS payload succeeded")
		}
		value, err := ctx.Variables.Get("payload")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Text(); got != "unchanged" {
			t.Fatalf("destination after malformed DBCS Get = %q, want unchanged", got)
		}
		if got := fs.files[path].pos; got != 8 {
			t.Fatalf("stream position after malformed record Get = %d, want 8", got)
		}
	})
}

// inconsistentSeekResultVBAStream moves the backing cursor but reports an
// incorrect successful absolute-seek position once. This violates io.Seeker's
// contract and exercises the interpreter's restore-and-retry boundary.
type inconsistentSeekResultVBAStream struct {
	VBAFileStream
	mismatchOffset int64
	mismatchOnce bool
}

func (s *inconsistentSeekResultVBAStream) Seek(offset int64, whence int) (int64, error) {
	position, err := s.VBAFileStream.Seek(offset, whence)
	if err != nil {
		return position, err
	}
	if whence == io.SeekStart && offset == s.mismatchOffset && s.mismatchOnce {
		s.mismatchOnce = false
		return position + 1, nil
	}
	return position, nil
}

// TestBinaryAndRandomGetRejectInconsistentSuccessfulSeek verifies that a
// provider cannot silently redirect a Get by returning a successful but
// incorrect absolute position. The helper must restore the prior cursor and
// preserve VBA-visible Loc/EOF state so the operation can be retried.
func TestBinaryAndRandomGetRejectInconsistentSuccessfulSeek(t *testing.T) {
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom} {
		name := "Binary"
		if mode == VBAFileRandom {
			name = "Random"
		}
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "inconsistent-successful-seek-" + name + ".dat"
			payload := []byte{11, 0, 0, 0, 22, 0, 0, 0}
			base := &memoryVBAStream{data: append([]byte(nil), payload...)}
			fs.files[path] = base
			if err := ctx.OpenFileNumber(140, path, mode, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(140, 4); err != nil {
					t.Fatal(err)
				}
			}
			file := ctx.openFiles[140]
			file.lastLoc = 1
			file.lastGetIncomplete = true
			provider := &inconsistentSeekResultVBAStream{
				VBAFileStream: base,
				mismatchOffset: 4,
				mismatchOnce: true,
			}
			file.stream = provider

			var got []byte
			var getErr error
			if mode == VBAFileBinary {
				position := int64(5)
				got, getErr = ctx.GetFileBytes(140, &position, 4)
			} else {
				got, getErr = ctx.GetFileRecord(140, 2)
			}
			if getErr == nil || len(got) != 0 {
				t.Fatalf("%s Get with inconsistent seek result = %v, %v; want no data and an error", name, got, getErr)
			}
			if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 0 {
				t.Fatalf("cursor after rejected seek = %d, %v; want restored position 0", cursor, err)
			}
			if loc, err := ctx.Loc(140); err != nil || loc != 1 {
				t.Fatalf("Loc after rejected seek = %d, %v; want prior value 1", loc, err)
			}
			if eof, err := ctx.EOF(140); err != nil || !eof {
				t.Fatalf("EOF after rejected seek = %v, %v; want preserved true", eof, err)
			}

			if mode == VBAFileBinary {
				position := int64(5)
				got, getErr = ctx.GetFileBytes(140, &position, 4)
			} else {
				got, getErr = ctx.GetFileRecord(140, 2)
			}
			if getErr != nil || !bytes.Equal(got, payload[4:8]) {
				t.Fatalf("%s Get after seek-provider recovery = %v, %v; want %v", name, got, getErr, payload[4:8])
			}
			if eof, err := ctx.EOF(140); err != nil || eof {
				t.Fatalf("EOF after successful retry = %v, %v; want false", eof, err)
			}
			wantLoc := int64(8)
			if mode == VBAFileRandom {
				wantLoc = 2
			}
			if loc, err := ctx.Loc(140); err != nil || loc != wantLoc {
				t.Fatalf("Loc after successful retry = %d, %v; want %d", loc, err, wantLoc)
			}
			if err := ctx.CloseFileNumber(140); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// moveThenFailOnceAtSeekVBAStream moves the backing cursor to the requested
// absolute offset, then returns an error once. It models providers that violate
// the usual no-side-effect-on-error assumption of Seek.
type moveThenFailOnceAtSeekVBAStream struct {
	VBAFileStream
	offset int64
	err error
	failed bool
}

func (s *moveThenFailOnceAtSeekVBAStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart && offset == s.offset && !s.failed {
		s.failed = true
		position, err := s.VBAFileStream.Seek(offset, whence)
		if err != nil {
			return position, err
		}
		return position, s.err
	}
	return s.VBAFileStream.Seek(offset, whence)
}

// Truncate forwards the optional writable-stream capability so Seek can reach
// the injected provider failure after applying the normal file-extension rule.
func (s *moveThenFailOnceAtSeekVBAStream) Truncate(size int64) error {
	resizer, ok := s.VBAFileStream.(VBAFileStreamResizer)
	if !ok {
		return fmt.Errorf("underlying stream does not support truncation")
	}
	return resizer.Truncate(size)
}

// TestBinaryAndRandomSeekRestoreCursorWhenProviderMovesThenErrors verifies
// that failed positioning is failure-atomic even when the provider moves the
// underlying cursor before returning its error.
func TestBinaryAndRandomSeekRestoreCursorWhenProviderMovesThenErrors(t *testing.T) {
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom} {
		name := "Binary"
		if mode == VBAFileRandom {
			name = "Random"
		}
		t.Run(name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "seek-move-then-error-" + name + ".dat"
			base := &memoryVBAStream{data: []byte("....")}
			fs.files[path] = base
			if err := ctx.OpenFileNumber(153, path, mode, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(153, 4); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := base.Seek(1, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[153]
			file.lastLoc = 2
			file.lastGetIncomplete = true
			seekErr := errors.New(name + " provider moved cursor then failed")
			file.stream = &moveThenFailOnceAtSeekVBAStream{
				VBAFileStream: base,
				offset: 8,
				err: seekErr,
			}

			if mode == VBAFileBinary {
				position := int64(9)
				if _, err := ctx.SeekFileNumber(153, &position); !errors.Is(err, seekErr) {
					t.Fatalf("Binary Seek error = %v; want injected error", err)
				}
				if got, want := len(fs.files[path].data), 9; got != want {
					t.Fatalf("file length after failed Binary positioning = %d; want retained extension %d", got, want)
				}
			} else {
				if _, err := ctx.SeekFileRecord(153, 3); !errors.Is(err, seekErr) {
					t.Fatalf("Random Seek error = %v; want injected error", err)
				}
				if got, want := len(fs.files[path].data), 12; got != want {
					t.Fatalf("file length after failed Random positioning = %d; want retained extension %d", got, want)
				}
			}
			if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 1 {
				t.Fatalf("%s cursor after provider moved then errored = %d, %v; want restored 1", name, cursor, err)
			}
			if loc, err := ctx.Loc(153); err != nil || loc != 2 {
				t.Fatalf("%s Loc after failed Seek = %d, %v; want prior value 2", name, loc, err)
			}
			if eof, err := ctx.EOF(153); err != nil || !eof {
				t.Fatalf("%s EOF after failed Seek = %v, %v; want preserved true", name, eof, err)
			}

			if mode == VBAFileBinary {
				position := int64(9)
				if got, err := ctx.SeekFileNumber(153, &position); err != nil || got != 9 {
					t.Fatalf("Binary Seek retry = %d, %v; want 9", got, err)
				}
			} else if got, err := ctx.SeekFileRecord(153, 3); err != nil || got != 3 {
				t.Fatalf("Random Seek retry = %d, %v; want record 3", got, err)
			}
			if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
				t.Fatalf("%s cursor after retry = %d, %v; want offset 8", name, cursor, err)
			}
			if loc, err := ctx.Loc(153); err != nil || loc != 2 {
				t.Fatalf("%s Loc after successful Seek = %d, %v; want preserved value 2", name, loc, err)
			}
			if eof, err := ctx.EOF(153); err != nil || !eof {
				t.Fatalf("%s EOF after successful Seek = %v, %v; want preserved true", name, eof, err)
			}
			if err := ctx.CloseFileNumber(153); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// failOnceAtCurrentPositionVBAStream injects a failure while querying the
// current absolute stream position.
type failOnceAtCurrentPositionVBAStream struct {
	VBAFileStream
	err error
	failed bool
}

func (s *failOnceAtCurrentPositionVBAStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekCurrent && offset == 0 && !s.failed {
		s.failed = true
		return 0, s.err
	}
	return s.VBAFileStream.Seek(offset, whence)
}

// Keep optional writable-stream capabilities visible through the injected
// query-failure wrapper so Seek can complete its extension phase first.
func (s *failOnceAtCurrentPositionVBAStream) Truncate(size int64) error {
	resizer, ok := s.VBAFileStream.(VBAFileStreamResizer)
	if !ok {
		return fmt.Errorf("backing stream does not support truncate")
	}
	return resizer.Truncate(size)
}

// moveThenFailAndFailRestoreVBAStream moves to the target, reports an error,
// then fails the helper's one attempt to restore the original position.
type moveThenFailAndFailRestoreVBAStream struct {
	VBAFileStream
	target int64
	original int64
	seekErr error
	restoreErr error
	targetFailed bool
	restoreFailed bool
}

func (s *moveThenFailAndFailRestoreVBAStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart && offset == s.target && !s.targetFailed {
		s.targetFailed = true
		position, err := s.VBAFileStream.Seek(offset, whence)
		if err != nil { return position, err }
		return position, s.seekErr
	}
	if whence == io.SeekStart && offset == s.original && s.targetFailed && !s.restoreFailed {
		s.restoreFailed = true
		return 0, s.restoreErr
	}
	return s.VBAFileStream.Seek(offset, whence)
}

func (s *moveThenFailAndFailRestoreVBAStream) Truncate(size int64) error {
	resizer, ok := s.VBAFileStream.(VBAFileStreamResizer)
	if !ok {
		return fmt.Errorf("backing stream does not support truncate")
	}
	return resizer.Truncate(size)
}

// TestBinarySeekPositionQueryAndRestoreFailuresPreserveErrorContext covers
// failures before positioning and failures while recovering a provider that
// moved its cursor before returning an error.
func TestBinarySeekPositionQueryAndRestoreFailuresPreserveErrorContext(t *testing.T) {
	t.Run("current position query failure", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "binary-seek-current-query-failure.dat"
		base := &memoryVBAStream{data: []byte("....")}
		fs.files[path] = base
		if err := ctx.OpenFileNumber(154, path, VBAFileBinary, VBAFileReadWrite); err != nil { t.Fatal(err) }
		if _, err := base.Seek(1, io.SeekStart); err != nil { t.Fatal(err) }
		file := ctx.openFiles[154]
		file.lastLoc = 2
		file.lastGetIncomplete = true
		queryErr := errors.New("injected current-position query failure")
		file.stream = &failOnceAtCurrentPositionVBAStream{VBAFileStream: base, err: queryErr}
		position := int64(9)
		if _, err := ctx.SeekFileNumber(154, &position); !errors.Is(err, queryErr) {
			t.Fatalf("Seek error = %v; want query error", err)
		}
		if got := len(fs.files[path].data); got != 9 {
			t.Fatalf("file length after query failure = %d; want completed extension length 9", got)
		}
		if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 1 {
			t.Fatalf("cursor after query failure = %d, %v; want unchanged 1", cursor, err)
		}
		if loc, err := ctx.Loc(154); err != nil || loc != 2 { t.Fatalf("Loc = %d, %v; want 2", loc, err) }
		if eof, err := ctx.EOF(154); err != nil || !eof { t.Fatalf("EOF = %v, %v; want true", eof, err) }
		if got, err := ctx.SeekFileNumber(154, &position); err != nil || got != 9 {
			t.Fatalf("Seek retry = %d, %v; want 9", got, err)
		}
		if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
			t.Fatalf("cursor after retry = %d, %v; want 8", cursor, err)
		}
		if err := ctx.CloseFileNumber(154); err != nil { t.Fatal(err) }
	})

	t.Run("restore failure retains both errors", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "binary-seek-restore-failure.dat"
		base := &memoryVBAStream{data: []byte("....")}
		fs.files[path] = base
		if err := ctx.OpenFileNumber(155, path, VBAFileBinary, VBAFileReadWrite); err != nil { t.Fatal(err) }
		if _, err := base.Seek(1, io.SeekStart); err != nil { t.Fatal(err) }
		file := ctx.openFiles[155]
		file.lastLoc = 3
		file.lastGetIncomplete = true
		seekErr := errors.New("injected target positioning failure")
		restoreErr := errors.New("injected cursor restoration failure")
		file.stream = &moveThenFailAndFailRestoreVBAStream{
			VBAFileStream: base, target: 8, original: 1,
			seekErr: seekErr, restoreErr: restoreErr,
		}
		position := int64(9)
		if _, err := ctx.SeekFileNumber(155, &position); !errors.Is(err, seekErr) || !errors.Is(err, restoreErr) {
			t.Fatalf("Seek error = %v; want both target and restoration errors", err)
		}
		if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
			t.Fatalf("cursor after failed restoration = %d, %v; want provider's moved offset 8", cursor, err)
		}
		if loc, err := ctx.Loc(155); err != nil || loc != 3 { t.Fatalf("Loc = %d, %v; want 3", loc, err) }
		if eof, err := ctx.EOF(155); err != nil || !eof { t.Fatalf("EOF = %v, %v; want true", eof, err) }
		if got, err := ctx.SeekFileNumber(155, &position); err != nil || got != 9 {
			t.Fatalf("Seek retry = %d, %v; want 9", got, err)
		}
		if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
			t.Fatalf("cursor after retry = %d, %v; want 8", cursor, err)
		}
		if loc, err := ctx.Loc(155); err != nil || loc != 3 { t.Fatalf("Loc after retry = %d, %v; want 3", loc, err) }
		if eof, err := ctx.EOF(155); err != nil || !eof { t.Fatalf("EOF after retry = %v, %v; want true", eof, err) }
		if err := ctx.CloseFileNumber(155); err != nil { t.Fatal(err) }
	})
}

// TestRandomSeekPositionQueryAndRestoreFailuresPreserveErrorContext mirrors
// the Binary Seek failure coverage for Random record-number positioning.
func TestRandomSeekPositionQueryAndRestoreFailuresPreserveErrorContext(t *testing.T) {
	t.Run("current position query failure", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-seek-current-query-failure.dat"
		base := &memoryVBAStream{data: []byte("........")}
		fs.files[path] = base
		if err := ctx.OpenFileNumber(156, path, VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
		if err := ctx.SetRandomRecordLength(156, 4); err != nil { t.Fatal(err) }
		if _, err := base.Seek(1, io.SeekStart); err != nil { t.Fatal(err) }
		file := ctx.openFiles[156]
		file.lastLoc = 2
		file.lastGetIncomplete = true
		queryErr := errors.New("injected Random current-position query failure")
		file.stream = &failOnceAtCurrentPositionVBAStream{VBAFileStream: base, err: queryErr}
		if _, err := ctx.SeekFileRecord(156, 3); !errors.Is(err, queryErr) {
			t.Fatalf("SeekFileRecord error = %v; want query error", err)
		}
		if got := len(fs.files[path].data); got != 12 {
			t.Fatalf("file length after query failure = %d; want completed extension length 12", got)
		}
		if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 1 {
			t.Fatalf("cursor after query failure = %d, %v; want unchanged 1", cursor, err)
		}
		if loc, err := ctx.Loc(156); err != nil || loc != 2 { t.Fatalf("Loc = %d, %v; want 2", loc, err) }
		if eof, err := ctx.EOF(156); err != nil || !eof { t.Fatalf("EOF = %v, %v; want true", eof, err) }
		if got, err := ctx.SeekFileRecord(156, 3); err != nil || got != 3 {
			t.Fatalf("SeekFileRecord retry = %d, %v; want 3", got, err)
		}
		if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
			t.Fatalf("cursor after retry = %d, %v; want 8", cursor, err)
		}
		if err := ctx.CloseFileNumber(156); err != nil { t.Fatal(err) }
	})

	t.Run("restore failure retains both errors", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-seek-restore-failure.dat"
		base := &memoryVBAStream{data: []byte("........")}
		fs.files[path] = base
		if err := ctx.OpenFileNumber(157, path, VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
		if err := ctx.SetRandomRecordLength(157, 4); err != nil { t.Fatal(err) }
		if _, err := base.Seek(1, io.SeekStart); err != nil { t.Fatal(err) }
		file := ctx.openFiles[157]
		file.lastLoc = 3
		file.lastGetIncomplete = true
		seekErr := errors.New("injected Random target positioning failure")
		restoreErr := errors.New("injected Random cursor restoration failure")
		file.stream = &moveThenFailAndFailRestoreVBAStream{
			VBAFileStream: base, target: 8, original: 1,
			seekErr: seekErr, restoreErr: restoreErr,
		}
		if _, err := ctx.SeekFileRecord(157, 3); !errors.Is(err, seekErr) || !errors.Is(err, restoreErr) {
			t.Fatalf("SeekFileRecord error = %v; want both target and restoration errors", err)
		}
		if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
			t.Fatalf("cursor after failed restoration = %d, %v; want provider's moved offset 8", cursor, err)
		}
		if loc, err := ctx.Loc(157); err != nil || loc != 3 { t.Fatalf("Loc = %d, %v; want 3", loc, err) }
		if eof, err := ctx.EOF(157); err != nil || !eof { t.Fatalf("EOF = %v, %v; want true", eof, err) }
		if got, err := ctx.SeekFileRecord(157, 3); err != nil || got != 3 {
			t.Fatalf("SeekFileRecord retry = %d, %v; want 3", got, err)
		}
		if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
			t.Fatalf("cursor after retry = %d, %v; want 8", cursor, err)
		}
		if loc, err := ctx.Loc(157); err != nil || loc != 3 { t.Fatalf("Loc after retry = %d, %v; want 3", loc, err) }
		if eof, err := ctx.EOF(157); err != nil || !eof { t.Fatalf("EOF after retry = %v, %v; want true", eof, err) }
		if err := ctx.CloseFileNumber(157); err != nil { t.Fatal(err) }
	})
}

// TestSeekCurrentPositionUsesOneBasedByteAndRecordPositions verifies the
// logical position returned by Seek when no explicit position is supplied.
// Random mode reports the containing record for offsets inside a record.
func TestSeekCurrentPositionUsesOneBasedByteAndRecordPositions(t *testing.T) {
	tests := []struct {
		name string
		mode VBAFileMode
		recordLen int
		offset int64
		want int64
	}{
		{name: "Binary at start", mode: VBAFileBinary, offset: 0, want: 1},
		{name: "Binary within file", mode: VBAFileBinary, offset: 1, want: 2},
		{name: "Binary at EOF", mode: VBAFileBinary, offset: 8, want: 9},
		{name: "Binary beyond EOF", mode: VBAFileBinary, offset: 11, want: 12},
		{name: "Random at start", mode: VBAFileRandom, recordLen: 4, offset: 0, want: 1},
		{name: "Random first record interior", mode: VBAFileRandom, recordLen: 4, offset: 1, want: 1},
		{name: "Random last byte of first record", mode: VBAFileRandom, recordLen: 4, offset: 3, want: 1},
		{name: "Random exact record boundary", mode: VBAFileRandom, recordLen: 4, offset: 4, want: 2},
		{name: "Random second record interior", mode: VBAFileRandom, recordLen: 4, offset: 5, want: 2},
		{name: "Random last byte of second record", mode: VBAFileRandom, recordLen: 4, offset: 7, want: 2},
		{name: "Random at EOF", mode: VBAFileRandom, recordLen: 4, offset: 8, want: 3},
		{name: "Random beyond EOF", mode: VBAFileRandom, recordLen: 4, offset: 11, want: 3},
	}
	for index, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := fmt.Sprintf("seek-current-position-%d.dat", index)
			base := &memoryVBAStream{data: []byte("12345678")}
			fs.files[path] = base
			number := 158 + index
			if err := ctx.OpenFileNumber(number, path, tc.mode, VBAFileReadWrite); err != nil { t.Fatal(err) }
			if tc.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(number, tc.recordLen); err != nil { t.Fatal(err) }
			}
			if _, err := base.Seek(tc.offset, io.SeekStart); err != nil { t.Fatal(err) }
			got, err := ctx.SeekFileNumber(number, nil)
			if err != nil { t.Fatalf("Seek current position: %v", err) }
			if got != tc.want { t.Fatalf("Seek current position = %d; want %d at byte offset %d", got, tc.want, tc.offset) }
			if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != tc.offset {
				t.Fatalf("query changed stream cursor: %d, %v; want %d", cursor, err, tc.offset)
			}
			if got := len(fs.files[path].data); got != 8 {
				t.Fatalf("query changed file length to %d; want unchanged length 8", got)
			}
			if err := ctx.CloseFileNumber(number); err != nil { t.Fatal(err) }
		})
	}
}

// TestBinaryPutPartialWriteTracksAcceptedBytesAndCanRetry verifies that a
// failed Binary Put publishes only the byte position actually accepted by the
// provider. A short nil-error Write is normalized to io.ErrShortWrite; retrying
// the same explicit position must not duplicate or skip bytes.
func TestBinaryPutPartialWriteTracksAcceptedBytesAndCanRetry(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-partial-put-retry.dat"
	original := []byte("........")
	base := &memoryVBAStream{data: append([]byte(nil), original...)}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(146, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[146]
	file.lastLoc = 6
	position := int64(3)
	file.stream = prefixThenErrorVBAStream{VBAFileStream: base, limit: 2}

	if err := ctx.PutFileBytes(146, &position, []byte("ABCD")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("partial Binary Put error = %v; want io.ErrShortWrite", err)
	}
	if got, want := string(fs.files[path].data), "..AB...."; got != want {
		t.Fatalf("file after partial Binary Put = %q; want %q", got, want)
	}
	if loc, err := ctx.Loc(146); err != nil || loc != 4 {
		t.Fatalf("Loc after partial Binary Put = %d, %v; want accepted-byte end position 4", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 4 {
		t.Fatalf("cursor after partial Binary Put = %d, %v; want 4", cursor, err)
	}

	file.stream = base
	if err := ctx.PutFileBytes(146, &position, []byte("ABCD")); err != nil {
		t.Fatalf("retry Binary Put: %v", err)
	}
	if got, want := string(fs.files[path].data), "..ABCD.."; got != want {
		t.Fatalf("file after successful Binary retry = %q; want %q", got, want)
	}
	if loc, err := ctx.Loc(146); err != nil || loc != 6 {
		t.Fatalf("Loc after successful Binary retry = %d, %v; want 6", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 6 {
		t.Fatalf("cursor after successful Binary retry = %d, %v; want 6", cursor, err)
	}
	if err := ctx.CloseFileNumber(146); err != nil {
		t.Fatal(err)
	}
}


// maxCurrentPositionVBAStream simulates a provider whose current absolute
// position is at the largest signed offset representable by io.Seeker.
type maxCurrentPositionVBAStream struct {
	VBAFileStream
}

func (s *maxCurrentPositionVBAStream) Seek(offset int64, whence int) (int64, error) {
	if offset == 0 && whence == io.SeekCurrent {
		return int64(^uint64(0) >> 1), nil
	}
	return s.VBAFileStream.Seek(offset, whence)
}

// TestSeekCurrentPositionRejectsUnrepresentableLogicalPosition verifies that
// Binary byte positions and Random record positions cannot overflow when
// converted to VBA's 1-based logical position.
func TestSeekCurrentPositionRejectsUnrepresentableLogicalPosition(t *testing.T) {
	for _, tc := range []struct {
		name      string
		mode      VBAFileMode
		recordLen int
	}{
		{name: "Binary byte position", mode: VBAFileBinary},
		{name: "Random record position", mode: VBAFileRandom, recordLen: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "seek-current-position-overflow.dat"
			base := &memoryVBAStream{data: []byte("x")}
			fs.files[path] = base
			if err := ctx.OpenFileNumber(190, path, tc.mode, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if tc.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(190, tc.recordLen); err != nil {
					t.Fatal(err)
				}
			}
			ctx.openFiles[190].stream = &maxCurrentPositionVBAStream{VBAFileStream: base}
			if _, err := ctx.SeekFileNumber(190, nil); !errors.Is(err, runtime.ErrOverflow) {
				t.Fatalf("Seek current position error = %v; want runtime.ErrOverflow", err)
			}
			if err := ctx.CloseFileNumber(190); err != nil {
				t.Fatal(err)
			}
		})
	}
}


// TestSeekPositionVariantLetCoercionErrorsPreserveFileState verifies that
// Seek applies VBA Long Let-coercion before changing a file's cursor or size.
// Null, Error, and Empty exercise distinct coercion/range failure paths.
func TestSeekPositionVariantLetCoercionErrorsPreserveFileState(t *testing.T) {
	for _, mode := range []struct {
		name      string
		fileMode  VBAFileMode
		recordLen int
	}{
		{name: "Binary", fileMode: VBAFileBinary},
		{name: "Random", fileMode: VBAFileRandom, recordLen: 4},
	} {
		for _, operand := range []struct {
			name       string
			expression string
			wantNumber int
		}{
			{name: "Null", expression: "Null", wantNumber: 94},
			{name: "Error Variant", expression: "CVErr(13)", wantNumber: 13},
			{name: "Empty", expression: "Empty", wantNumber: 5},
			{name: "Non-numeric String", expression: `"not-a-number"`, wantNumber: 13},
		} {
			t.Run(mode.name+"/"+operand.name, func(t *testing.T) {
				ctx, fs := newFileIOContext()
				path := "seek-coercion-" + strings.ToLower(mode.name) + "-" + strings.ToLower(strings.ReplaceAll(operand.name, " ", "-")) + ".dat"
				stream := &memoryVBAStream{data: []byte("abcdefgh"), pos: 3}
				fs.files[path] = stream
				if err := ctx.OpenFileNumber(191, path, mode.fileMode, VBAFileReadWrite); err != nil {
					t.Fatal(err)
				}
				if mode.fileMode == VBAFileRandom {
					if err := ctx.SetRandomRecordLength(191, mode.recordLen); err != nil {
						t.Fatal(err)
					}
				}
				file := ctx.openFiles[191]
				file.lastLoc = 2
				file.lastGetIncomplete = true

				err := executeFileSourceResultForTest(ctx, "Seek #191, "+operand.expression)
				if err == nil {
					t.Fatalf("Seek with %s operand should fail", operand.name)
				}
				if mapped := MapExecutionError(err); mapped == nil || mapped.Number != operand.wantNumber {
					t.Fatalf("Seek with %s error = %v, mapped %#v; want VBA error %d", operand.name, err, mapped, operand.wantNumber)
				}
				if mode.fileMode == VBAFileBinary && !file.binaryLocPreserved {
					t.Fatalf("rejected %s Seek did not preserve Binary Loc; lastLoc=%d, mode=%d", operand.name, file.lastLoc, file.mode)
				}
				if file.lastLoc != 2 {
					t.Fatalf("rejected %s Seek changed logical Loc state to %d; want 2", operand.name, file.lastLoc)
				}
				if cursor, seekErr := stream.Seek(0, io.SeekCurrent); seekErr != nil || cursor != 3 {
					t.Fatalf("cursor after rejected Seek = %d, %v; want unchanged 3", cursor, seekErr)
				}
				if size, sizeErr := ctx.LOF(191); sizeErr != nil || size != 8 {
					t.Fatalf("LOF after rejected Seek = %d, %v; want unchanged 8", size, sizeErr)
				}
				if loc, locErr := ctx.Loc(191); locErr != nil || loc != 2 {
					t.Fatalf("Loc after rejected Seek = %d, %v; want unchanged 2", loc, locErr)
				}
				if eof, eofErr := ctx.EOF(191); eofErr != nil || !eof {
					t.Fatalf("EOF after rejected Seek = %v, %v; want prior incomplete-Get state true", eof, eofErr)
				}
				if err := ctx.CloseFileNumber(191); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}


// TestSeekPositionBooleanLetCoercionPreservesFileState verifies VBA Boolean
// values undergo Long coercion before Seek's positive-position range check.
func TestSeekPositionBooleanLetCoercionPreservesFileState(t *testing.T) {
	for _, operand := range []struct {
		name       string
		expression string
	}{
		{name: "False", expression: "False"},
		{name: "True", expression: "True"},
	} {
		t.Run(operand.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "seek-boolean-" + strings.ToLower(operand.name) + ".dat"
			stream := &memoryVBAStream{data: []byte("abcdefgh"), pos: 3}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(192, path, VBAFileBinary, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[192]
			file.lastLoc = 2
			file.lastGetIncomplete = true

			err := executeFileSourceResultForTest(ctx, "Seek #192, "+operand.expression)
			if err == nil {
				t.Fatalf("Seek with %s operand should fail after Long coercion", operand.name)
			}
			if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 5 {
				t.Fatalf("Seek with %s error = %v, mapped %#v; want VBA error 5", operand.name, err, mapped)
			}
			if !file.binaryLocPreserved {
				t.Fatalf("rejected Boolean Seek did not preserve Binary Loc; lastLoc=%d, mode=%d", file.lastLoc, file.mode)
			}
			if file.lastLoc != 2 {
				t.Fatalf("rejected Boolean Seek changed logical Loc state to %d; want 2", file.lastLoc)
			}
			if cursor, seekErr := stream.Seek(0, io.SeekCurrent); seekErr != nil || cursor != 3 {
				t.Fatalf("cursor after rejected Seek = %d, %v; want unchanged 3", cursor, seekErr)
			}
			if size, sizeErr := ctx.LOF(192); sizeErr != nil || size != 8 {
				t.Fatalf("LOF after rejected Seek = %d, %v; want unchanged 8", size, sizeErr)
			}
			if loc, locErr := ctx.Loc(192); locErr != nil || loc != 2 {
				t.Fatalf("Loc after rejected Seek = %d, %v; want unchanged 2", loc, locErr)
			}
			if eof, eofErr := ctx.EOF(192); eofErr != nil || !eof {
				t.Fatalf("EOF after rejected Seek = %v, %v; want prior incomplete-Get state true", eof, eofErr)
			}
			if err := ctx.CloseFileNumber(192); err != nil {
				t.Fatal(err)
			}
		})
	}
}


// TestSeekPositionDecimalCoercionUsesBankersRounding verifies that Seek's
// Variant-to-Long conversion rounds halfway values to the nearest even Long.
func TestSeekPositionDecimalCoercionUsesBankersRounding(t *testing.T) {
	for _, tc := range []struct {
		name     string
		expr     string
		wantPos  int64
		wantByte int64
	}{
		{name: "2.5 rounds to even 2", expr: "2.5", wantPos: 2, wantByte: 1},
		{name: "3.5 rounds to even 4", expr: "3.5", wantPos: 4, wantByte: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "seek-decimal-rounding.dat"
			stream := &memoryVBAStream{data: []byte("abcdefgh"), pos: 0}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(195, path, VBAFileBinary, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if err := executeFileSourceResultForTest(ctx, "Seek #195, "+tc.expr); err != nil {
				t.Fatalf("Seek with decimal position %s failed: %v", tc.expr, err)
			}
			if cursor, err := stream.Seek(0, io.SeekCurrent); err != nil || cursor != tc.wantByte {
				t.Fatalf("cursor after Seek %s = %d, %v; want byte offset %d", tc.expr, cursor, err, tc.wantByte)
			}
			if position, err := ctx.SeekFileNumber(195, nil); err != nil || position != tc.wantPos {
				t.Fatalf("current Seek position after %s = %d, %v; want %d", tc.expr, position, err, tc.wantPos)
			}
			if size, err := ctx.LOF(195); err != nil || size != 8 {
				t.Fatalf("LOF after Seek %s = %d, %v; want unchanged 8", tc.expr, size, err)
			}
			if err := ctx.CloseFileNumber(195); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestSeekPositionNumericStringCoercionMovesBinaryCursor verifies that a
// numeric String position is coerced to Long before applying Binary Seek.
// TestBinaryPositionQueriesPreserveLogicalStateOnProviderSeekFailure ensures
// that a transient cursor-query failure does not erase the last completed
// Binary Get/Put state used by EOF and Loc.
func TestBinaryPositionQueriesPreserveLogicalStateOnProviderSeekFailure(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-position-query-seek-failure.dat"
	base := &memoryVBAStream{data: []byte("abcdefgh")}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(138, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[138]
	file.lastLoc = 5
	file.lastGetIncomplete = true
	seekErr := errors.New("injected Binary position-query failure")
	file.stream = seekFailureVBAStream{VBAFileStream: base, err: seekErr}

	if eof, err := ctx.EOF(138); err != nil || !eof {
		t.Fatalf("Binary EOF after provider position-query failure = %v, %v; want preserved true", eof, err)
	}
	if loc, err := ctx.Loc(138); err != nil || loc != 5 {
		t.Fatalf("Binary Loc after provider position-query failure = %d, %v; want preserved 5", loc, err)
	}
	if cursor, err := base.Seek(0, io.SeekCurrent); err != nil || cursor != 0 {
		t.Fatalf("underlying cursor after failed position queries = %d, %v; want unchanged 0", cursor, err)
	}

	file.stream = base
	if eof, err := ctx.EOF(138); err != nil || !eof {
		t.Fatalf("Binary EOF after provider recovery = %v, %v; want preserved true", eof, err)
	}
	if loc, err := ctx.Loc(138); err != nil || loc != 5 {
		t.Fatalf("Binary Loc after provider recovery = %d, %v; want 5", loc, err)
	}
	if err := ctx.CloseFileNumber(138); err != nil {
		t.Fatal(err)
	}
}

// TestBinaryEOFProviderFailurePreservesLocAcrossRecovery verifies that an
// EOF query which cannot inspect the provider cursor preserves Binary Loc,
// even when Loc itself is not queried until after the provider recovers.
func TestBinaryEOFProviderFailurePreservesLocAcrossRecovery(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-eof-provider-failure-preserves-loc.dat"
	base := &memoryVBAStream{data: []byte("abcdefgh")}
	fs.files[path] = base
	if err := ctx.OpenFileNumber(139, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[139]
	file.lastLoc = 5
	file.lastGetIncomplete = true
	seekErr := errors.New("injected Binary EOF position-query failure")
	file.stream = seekFailureVBAStream{VBAFileStream: base, err: seekErr}

	if eof, err := ctx.EOF(139); err != nil || !eof {
		t.Fatalf("Binary EOF after provider position-query failure = %v, %v; want preserved true", eof, err)
	}
	if !file.binaryLocPreserved {
		t.Fatal("Binary EOF provider failure did not preserve the last confirmed Loc")
	}

	file.stream = base
	if loc, err := ctx.Loc(139); err != nil || loc != 5 {
		t.Fatalf("Binary Loc after provider recovery = %d, %v; want preserved 5", loc, err)
	}
	if err := ctx.CloseFileNumber(139); err != nil {
		t.Fatal(err)
	}
}

func TestSeekPositionNumericStringCoercionMovesBinaryCursor(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "seek-numeric-string.dat"
	stream := &memoryVBAStream{data: []byte("abcdefgh"), pos: 0}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(193, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}

	if err := executeFileSourceResultForTest(ctx, "Seek #193, \"3\""); err != nil {
		t.Fatalf("Seek with numeric String position failed: %v", err)
	}
	if cursor, err := stream.Seek(0, io.SeekCurrent); err != nil || cursor != 2 {
		t.Fatalf("cursor after numeric String Seek = %d, %v; want byte offset 2", cursor, err)
	}
	if size, err := ctx.LOF(193); err != nil || size != 8 {
		t.Fatalf("LOF after numeric String Seek = %d, %v; want unchanged 8", size, err)
	}
	if err := ctx.CloseFileNumber(193); err != nil {
		t.Fatal(err)
	}

	// Random Seek uses the same Variant-to-Long coercion before translating
	// the 1-based record number into a byte offset.
	randomPath := "seek-numeric-string-random.dat"
	randomStream := &memoryVBAStream{data: []byte("abcdefgh"), pos: 0}
	fs.files[randomPath] = randomStream
	if err := ctx.OpenFileNumber(194, randomPath, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(194, 4); err != nil {
		t.Fatal(err)
	}
	if err := executeFileSourceResultForTest(ctx, `Seek #194, "3"`); err != nil {
		t.Fatalf("Random Seek with numeric String position failed: %v", err)
	}
	if cursor, err := randomStream.Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after Random numeric String Seek = %d, %v; want byte offset 8", cursor, err)
	}
	if size, err := ctx.LOF(194); err != nil || size != 12 {
		t.Fatalf("LOF after Random numeric String Seek = %d, %v; want record-3 extent 12", size, err)
	}
	if loc, err := ctx.Loc(194); err != nil || loc != 0 {
		t.Fatalf("Loc after Random numeric String Seek = %d, %v; want 0 before any successful Get/Put", loc, err)
	}
	if err := ctx.CloseFileNumber(194); err != nil {
		t.Fatal(err)
	}
}

func TestPutEvaluatesRecordNumberBeforeDataExpression(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "put-record-before-data.bin"
	fs.files[path] = &memoryVBAStream{}
	err := executeFileSourceResultForTest(ctx, "Open \""+path+"\" For Binary Access Read Write As #147\nPut #147, \"not-a-position\", 1 / 0")
	if err == nil {
		t.Fatal("expected invalid Put record position to fail")
	}
	if !strings.Contains(err.Error(), "Put position") {
		t.Fatalf("error = %v; want record-position coercion error before data evaluation", err)
	}
	if strings.Contains(strings.ToLower(err.Error()), "division") {
		t.Fatalf("data expression was evaluated before invalid record position: %v", err)
	}
	if got := fs.files[path].data; len(got) != 0 {
		t.Fatalf("invalid Put wrote bytes before failing: %v", got)
	}
}

func TestGetEvaluatesRecordNumberBeforeResolvingTarget(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "get-record-before-target.bin"
	fs.files[path] = &memoryVBAStream{data: []byte{42, 0, 0, 0}}
	err := executeFileSourceResultForTest(ctx, "Open \""+path+"\" For Binary Access Read Write As #148\nGet #148, \"not-a-position\", missingTarget")
	if err == nil {
		t.Fatal("expected invalid Get record position to fail")
	}
	if !strings.Contains(err.Error(), "Get position") {
		t.Fatalf("error = %v; want record-position coercion error before target resolution", err)
	}
	if strings.Contains(strings.ToLower(err.Error()), "missingtarget") {
		t.Fatalf("target was resolved before invalid record position: %v", err)
	}
}

func TestBinaryGetIntoArrayElementVariableExpression(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "get-array-element.bin"
	fs.files[path] = &memoryVBAStream{data: []byte{0x34, 0x12}}
	values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Integer(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.Declare("values", values, false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Open \""+path+"\" For Binary Access Read Write As #149\nGet #149,, values(0)\nClose #149")
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	elements, err := got.Elements()
	if err != nil {
		t.Fatal(err)
	}
	first, err := elements[0].Int64()
	if err != nil || first != 0x1234 {
		t.Fatalf("values(0) = %d, %v; want %d", first, err, 0x1234)
	}
	second, err := elements[1].Int64()
	if err != nil || second != 0 {
		t.Fatalf("values(1) = %d, %v; want untouched zero", second, err)
	}
}


func TestBinaryGetOutOfRangeArrayElementTargetPreservesStreamAndValue(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "get-array-element-out-of-range.bin"
	fs.files[path] = &memoryVBAStream{data: []byte{0x34, 0x12}}
	values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Integer(7))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.Declare("values", values, false); err != nil {
		t.Fatal(err)
	}

	source := "Open \"" + path + "\" For Binary Access Read Write As #149\nGet #149,, values(1)"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Get into an out-of-range array element succeeded, want bounds error")
	}

	file := ctx.openFiles[149]
	if file == nil {
		t.Fatal("Get failure unexpectedly closed the file")
	}
	position, err := file.stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatalf("query stream position: %v", err)
	}
	if position != 0 {
		t.Fatalf("failed Get consumed %d bytes, want no stream movement", position)
	}
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	elements, err := got.Elements()
	if err != nil {
		t.Fatal(err)
	}
	value, err := elements[0].Int64()
	if err != nil || value != 7 {
		t.Fatalf("values(0) = %d, %v; want unchanged value 7", value, err)
	}
}


// TestBinaryGetIntoNestedUDTFieldVariableExpression verifies that Get resolves
// a nested UDT member as a writable variable-expression and updates only the
// selected leaf field.
func TestBinaryGetIntoNestedUDTFieldVariableExpression(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "get-nested-udt-field.bin"
	// Long occupies four bytes; provide the complete little-endian payload.
	fs.files[path] = &memoryVBAStream{data: []byte{0x34, 0x12, 0x00, 0x00}}
	leaf := runtime.UserDefinedValue("GetLeaf", map[string]runtime.Variant{
		"Value": runtime.Long(7),
	})
	record := runtime.UserDefinedValue("GetRecord", map[string]runtime.Variant{
		"Payload": leaf,
		"Other":   runtime.Long(99),
	})
	if err := ctx.Variables.Declare("record", record, false); err != nil {
		t.Fatal(err)
	}

	executeFileSource(t, ctx, "Open \""+path+"\" For Binary Access Read Write As #150\nGet #150,, record.Payload.Value\nClose #150")
	got, err := ctx.Variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := got.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	value, err := payload.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, valueErr := value.Int64(); valueErr != nil || number != 0x1234 {
		t.Fatalf("record.Payload.Value = %d, %v; want %d", number, valueErr, 0x1234)
	}
	other, err := got.Field("Other")
	if err != nil {
		t.Fatal(err)
	}
	if number, valueErr := other.Int64(); valueErr != nil || number != 99 {
		t.Fatalf("record.Other = %d, %v; want unchanged 99", number, valueErr)
	}
}

// TestBinaryGetRejectsNonVariableTargetBeforeReading verifies that a parsed
// expression which is not an assignable variable cannot consume file data.
func TestBinaryGetRejectsNonVariableTargetBeforeReading(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "get-non-variable-target.bin"
	fs.files[path] = &memoryVBAStream{data: []byte{0x34, 0x12}}

	source := "Open \"" + path + "\" For Binary Access Read Write As #151\nGet #151,, 1 + 2"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Get into a non-variable expression succeeded, want assignment-target error")
	}

	file := ctx.openFiles[151]
	if file == nil {
		t.Fatal("Get target failure unexpectedly closed the file")
	}
	position, err := file.stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatalf("query stream position: %v", err)
	}
	if position != 0 {
		t.Fatalf("failed Get consumed %d bytes, want no stream movement", position)
	}
	if got := fs.files[path].data; !bytes.Equal(got, []byte{0x34, 0x12}) {
		t.Fatalf("failed Get changed file contents: %v", got)
	}
}

// TestBinaryGetRejectsObjectDestinationBeforeReading verifies the MS-VBAL Get
// target restriction for Object variables and preserves the stream on failure.
func TestBinaryGetRejectsObjectDestinationBeforeReading(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "get-object-target.bin"
	fs.files[path] = &memoryVBAStream{data: []byte{0x34, 0x12}}
	if err := ctx.Variables.Declare("target", runtime.ObjectValue(new(struct{})), false); err != nil {
		t.Fatal(err)
	}

	source := "Open \"" + path + "\" For Binary Access Read Write As #152\nGet #152,, target"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Get into an Object variable succeeded, want unsupported-target error")
	}

	file := ctx.openFiles[152]
	if file == nil {
		t.Fatal("Get target failure unexpectedly closed the file")
	}
	position, err := file.stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatalf("query stream position: %v", err)
	}
	if position != 0 {
		t.Fatalf("failed Get consumed %d bytes, want no stream movement", position)
	}
	if got := fs.files[path].data; !bytes.Equal(got, []byte{0x34, 0x12}) {
		t.Fatalf("failed Get changed file contents: %v", got)
	}
}

// TestBinaryGetRejectsNamedClassDestinationBeforeReading verifies that a
// variable declared as a named class remains an invalid Get target even after
// it has been assigned a live class instance. The stream must not advance.
func TestBinaryGetRejectsNamedClassDestinationBeforeReading(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "get-named-class-target.bin"
	fs.files[path] = &memoryVBAStream{data: []byte{0x34, 0x12}}
	className := "GetFileClassTargetProbe"
	if err := ctx.RegisterClassModule(&ast.Module{Name: className, Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register class module: %v", err)
	}

	source := "Dim target As " + className + "\n" +
		"Set target = New " + className + "\n" +
		"Open \"" + path + "\" For Binary Access Read Write As #153\n" +
		"Get #153,, target"
	if err := executeFileSourceResultForTest(ctx, source); err == nil {
		t.Fatal("Get into a named class instance succeeded, want unsupported-target error")
	}

	file := ctx.openFiles[153]
	if file == nil {
		t.Fatal("Get target failure unexpectedly closed the file")
	}
	position, err := file.stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatalf("query stream position: %v", err)
	}
	if position != 0 {
		t.Fatalf("failed Get consumed %d bytes, want no stream movement", position)
	}
	if got := fs.files[path].data; !bytes.Equal(got, []byte{0x34, 0x12}) {
		t.Fatalf("failed Get changed file contents: %v", got)
	}
}
