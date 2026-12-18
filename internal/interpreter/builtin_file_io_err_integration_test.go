package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestFileIOQueryBuiltinsMapHandleFailuresToErrNumber(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{name: "EOF invalid number", source: "result = EOF(0)"},
		{name: "EOF unopened number", source: "result = EOF(1)"},
		{name: "LOF unopened number", source: "result = LOF(1)"},
		{name: "Loc unopened number", source: "result = Loc(1)"},
		{name: "Seek unopened number", source: "result = Seek(1)"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			if err := executeFileSourceResultForTest(ctx, "On Error Resume Next\n"+test.source); err != nil {
				t.Fatalf("execute %q: %v", test.source, err)
			}

			value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
			if err != nil {
				t.Fatalf("read Err.Number: %v", err)
			}
			got, err := value.Int64()
			if err != nil {
				t.Fatalf("convert Err.Number: %v", err)
			}
			if got != 52 {
				t.Fatalf("Err.Number = %d, want 52 (Bad file name or number)", got)
			}
		})
	}
}

func TestFileIOStatementsMapHandleFailuresToErrNumber(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   int64
	}{
		{name: "Print unopened number", source: `Print #1, "value"`, want: 52},
		{name: "Write unopened number", source: `Write #1, "value"`, want: 52},
		{name: "Close unopened number", source: `Close #1`, want: 52},
		{name: "Line Input unopened number", source: `Line Input #1, value`, want: 52},
		{name: "Input unopened number", source: `Input #1, value`, want: 52},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			source := "Dim value As String\nOn Error Resume Next\n" + test.source
			if err := executeFileSourceResultForTest(ctx, source); err != nil {
				t.Fatalf("execute %q: %v", test.source, err)
			}

			value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
			if err != nil {
				t.Fatalf("read Err.Number: %v", err)
			}
			got, err := value.Int64()
			if err != nil {
				t.Fatalf("convert Err.Number: %v", err)
			}
			if got != test.want {
				t.Fatalf("Err.Number = %d, want %d", got, test.want)
			}
		})
	}
}

func TestGetPutStatementsMapShortReadAndAccessErrors(t *testing.T) {
	t.Run("Get short read maps to input past end", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["short.bin"] = &memoryVBAStream{data: []byte{0x01}}
		source := `Dim value As Long
On Error Resume Next
Open "short.bin" For Binary Access Read As #1
Get #1,, value`
		if err := executeFileSourceResultForTest(ctx, source); err != nil {
			t.Fatalf("execute Get: %v", err)
		}
		value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil || got != 62 {
			t.Fatalf("Err.Number = %d, %v; want 62", got, err)
		}
	})

	t.Run("Put on read-only file maps to bad file mode", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["readonly.bin"] = &memoryVBAStream{}
		source := `Dim value As Long
value = 7
On Error Resume Next
Open "readonly.bin" For Binary Access Read As #1
Put #1,, value`
		if err := executeFileSourceResultForTest(ctx, source); err != nil {
			t.Fatalf("execute Put: %v", err)
		}
		value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil || got != 54 {
			t.Fatalf("Err.Number = %d, %v; want 54", got, err)
		}
	})
}


func TestGetPutShortWriteErrorsReachVBAErrNumber(t *testing.T) {
	tests := []struct {
		name string
		open string
		put  string
	}{
		{
			name: "Binary Put short write",
			open: `Open "short.bin" For Binary Access Write As #1`,
			put:  `Put #1,, value`,
		},
		{
			name: "Random Put short write",
			open: `Open "short.dat" For Random Access Write As #1 Len = 4`,
			put:  `Put #1, 1, value`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			if err := executeFileSourceResultForTest(ctx, "Dim value As Long\nvalue = 7\n"+test.open); err != nil {
				t.Fatalf("open file: %v", err)
			}
			file := ctx.openFiles[1]
			file.stream = shortWriteVBAStream{VBAFileStream: file.stream}

			if err := executeFileSourceResultForTest(ctx, "On Error Resume Next\n"+test.put); err != nil {
				t.Fatalf("execute Put: %v", err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
			if err != nil {
				t.Fatalf("read Err.Number: %v", err)
			}
			got, err := value.Int64()
			if err != nil || got != 61 {
				t.Fatalf("Err.Number = %d, %v; want 61 (Disk full)", got, err)
			}
		})
	}
}


func TestSequentialPrintWriteShortWritesReachVBAErrNumber(t *testing.T) {
	tests := []struct {
		name      string
		statement string
	}{
		{name: "Print short write", statement: `Print #1, "value"`},
		{name: "Write short write", statement: `Write #1, "value"`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			if err := executeFileSourceResultForTest(ctx, `Open "sequential-short-write.txt" For Output As #1`); err != nil {
				t.Fatalf("open file: %v", err)
			}
			file := ctx.openFiles[1]
			file.stream = shortWriteVBAStream{VBAFileStream: file.stream}

			source := "On Error Resume Next\n" + test.statement
			if err := executeFileSourceResultForTest(ctx, source); err != nil {
				t.Fatalf("execute %s: %v", test.name, err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
			if err != nil {
				t.Fatalf("read Err.Number: %v", err)
			}
			got, err := value.Int64()
			if err != nil || got != 61 {
				t.Fatalf("Err.Number = %d, %v; want 61 (Disk full)", got, err)
			}
		})
	}
}


func TestRandomPutOversizedRecordReachesVBAErrNumber(t *testing.T) {
	ctx, _ := newFileIOContext()
	source := `Dim value As String
value = "abc"
Open "oversized-record.dat" For Random Access Write As #1 Len = 4
On Error Resume Next
Put #1, 1, value`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute oversized Random Put: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 59 {
		t.Fatalf("Err.Number = %d, %v; want 59 (Bad record length)", got, err)
	}
}


func TestRandomPutOversizedVariantStringReachesVBAErrNumber(t *testing.T) {
	ctx, _ := newFileIOContext()
	source := `Dim value As Variant
value = "abc"
Open "oversized-variant-record.dat" For Random Access Write As #1 Len = 6
On Error Resume Next
Put #1, 1, value`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute oversized Random Variant Put: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 59 {
		t.Fatalf("Err.Number = %d, %v; want 59 (Bad record length)", got, err)
	}
}


func TestRandomPutOversizedDynamicArrayReachesVBAErrNumber(t *testing.T) {
	ctx, _ := newFileIOContext()
	source := `Dim matrix() As Integer
ReDim matrix(1 To 2, -1 To 0)
matrix(1, -1) = 11
matrix(1, 0) = 12
matrix(2, -1) = 21
matrix(2, 0) = 22
Open "oversized-dynamic-array.dat" For Random Access Write As #1 Len = 25
On Error Resume Next
Put #1, 1, matrix`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute oversized Random dynamic-array Put: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 59 {
		t.Fatalf("Err.Number = %d, %v; want 59 (Bad record length)", got, err)
	}
}
