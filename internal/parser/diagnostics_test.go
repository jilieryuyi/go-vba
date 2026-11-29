package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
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

func TestModuleAndDeclarationDiagnosticsFollowCommonContract(t *testing.T) {
	cases := []struct {
		name  string
		src   string
		parse func([]token.Token) []source.Diagnostic
	}{
		{
			name: "module attribute",
			src:  "Attribute VB_Name \"Broken\"\nDim count As Long",
			parse: func(tokens []token.Token) []source.Diagnostic {
				_, diagnostics := New(tokens).ParseModule("Broken", ast.StandardModule)
				return diagnostics
			},
		},
		{
			name: "variable declaration",
			src:  "Dim = 1",
			parse: func(tokens []token.Token) []source.Diagnostic {
				_, diagnostics := New(tokens).ParseDeclaration()
				return diagnostics
			},
		},
		{
			name: "procedure terminator",
			src:  "Sub Run()\nEnd Function",
			parse: func(tokens []token.Token) []source.Diagnostic {
				_, diagnostics := New(tokens).ParseProcedureDeclaration()
				return diagnostics
			},
		},
		{
			name: "external declaration",
			src:  "Declare Function MissingLib() As Long",
			parse: func(tokens []token.Token) []source.Diagnostic {
				_, diagnostics := New(tokens).ParseModule("External", ast.StandardModule)
				return diagnostics
			},
		},
		{
			name: "enum declaration",
			src:  "Enum\nEnd Enum",
			parse: func(tokens []token.Token) []source.Diagnostic {
				_, diagnostics := New(tokens).ParseModule("EnumModule", ast.StandardModule)
				return diagnostics
			},
		},
		{
			name: "user-defined type",
			src:  "Type\nEnd Type",
			parse: func(tokens []token.Token) []source.Diagnostic {
				_, diagnostics := New(tokens).ParseModule("TypeModule", ast.StandardModule)
				return diagnostics
			},
		},
		{
			name: "event declaration",
			src:  "Event\n",
			parse: func(tokens []token.Token) []source.Diagnostic {
				_, diagnostics := New(tokens).ParseModule("EventModule", ast.StandardModule)
				return diagnostics
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(tc.src).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			diagnostics := tc.parse(tokens)
			if len(diagnostics) == 0 {
				t.Fatal("expected parser diagnostic")
			}
			for _, diagnostic := range diagnostics {
				if !diagnostic.IsValid() {
					t.Errorf("diagnostic violates common contract: %+v", diagnostic)
				}
			}
		})
	}
}
