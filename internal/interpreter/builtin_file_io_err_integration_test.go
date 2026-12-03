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

