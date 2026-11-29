package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/lexer"
)

func TestParserDiagnosticsFollowCommonContract(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{name: "expression operand", source: "value = 1 +"},
		{name: "call delimiter", source: "CallTarget(1"},
		{name: "If condition", source: "If Then"},
		{name: "For terminator", source: "For i = 1 To 2\nvalue = i"},
		{name: "Do terminator", source: "Do While ready\nready = False"},
		{name: "While terminator", source: "While ready\nready = False"},
		{name: "Select terminator", source: "Select Case value\nCase 1\nvalue = 2"},
		{name: "With terminator", source: "With target\n.Value = 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(tc.source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			_, diagnostics := New(tokens).ParseStatements()
			if len(diagnostics) == 0 {
				t.Fatal("expected at least one parser diagnostic")
			}
			for _, diagnostic := range diagnostics {
				if !diagnostic.IsValid() {
					t.Errorf("diagnostic violates common contract: %+v", diagnostic)
				}
				if diagnostic.Severity.String() != "error" {
					t.Errorf("severity = %q, want error", diagnostic.Severity.String())
				}
			}
		})
	}
}
