package lexer

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/token"
)

func TestScanCommonVBA(t *testing.T) {
	input := "Option Explicit\r\nSub Main()\n  Dim total As Long\n  total = 12 + 3.5\n  Debug.Print \"hello \"\"VBA\"\"\" ' note\nEnd Sub"
	tokens, diagnostics := New(input).Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	want := []token.Kind{token.Keyword, token.Keyword, token.Newline, token.Keyword, token.Identifier, token.LeftParen, token.RightParen, token.Newline, token.Keyword, token.Identifier, token.Keyword, token.Keyword, token.Newline, token.Identifier, token.Equal, token.IntegerLiteral, token.Plus, token.FloatingLiteral, token.Newline, token.Identifier, token.Dot, token.Identifier, token.StringLiteral, token.Comment, token.Newline, token.Keyword, token.Keyword, token.EOF}
	if len(tokens) != len(want) {
		t.Fatalf("got %d tokens, want %d: %+v", len(tokens), len(want), tokens)
	}
	for i, kind := range want {
		if tokens[i].Kind != kind {
			t.Errorf("token %d = %s (%q), want %s", i, tokens[i].Kind, tokens[i].Lexeme, kind)
		}
		if !tokens[i].IsValid() {
			t.Errorf("token %d is invalid: %+v", i, tokens[i])
		}
	}
}
func TestScanNumbersAndDates(t *testing.T) {
	tokens, diagnostics := New("42 &HFF &O17 .25 1.0e-3 #1/2/2020#").Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	want := []token.Kind{token.IntegerLiteral, token.IntegerLiteral, token.IntegerLiteral, token.FloatingLiteral, token.FloatingLiteral, token.DateLiteral, token.EOF}
	if len(tokens) != len(want) {
		t.Fatalf("got %d tokens, want %d", len(tokens), len(want))
	}
	for i, kind := range want {
		if tokens[i].Kind != kind {
			t.Errorf("token %d = %s, want %s", i, tokens[i].Kind, kind)
		}
	}
}
func TestRemCommentOnlyAtStatementStart(t *testing.T) {
	tokens, diagnostics := New("Rem this is a comment\nvalue = Rem").Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	if tokens[0].Kind != token.Comment {
		t.Fatalf("first token = %s, want Comment", tokens[0].Kind)
	}
	if tokens[4].Kind != token.Identifier {
		t.Fatalf("Rem after assignment = %s, want Identifier", tokens[4].Kind)
	}
}
func TestScanReportsMalformedLiterals(t *testing.T) {
	_, diagnostics := New("\"unterminated\n1e+ #date").Scan()
	if len(diagnostics) != 3 {
		t.Fatalf("got %d diagnostics, want 3: %+v", len(diagnostics), diagnostics)
	}
}
func TestUnicodeCoordinates(t *testing.T) {
	tokens, diagnostics := New("变量 = 1\n").Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	if tokens[0].Span.End.Column != 3 {
		t.Fatalf("identifier end column = %d, want 3", tokens[0].Span.End.Column)
	}
	if tokens[1].Span.Start.Offset != len("变量 ") {
		t.Fatalf("equal offset = %d", tokens[1].Span.Start.Offset)
	}
}


func TestExplicitLineContinuation(t *testing.T) {
	tokens, diagnostics := New("total = 1 + _\r\n  2").Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	want := []token.Kind{token.Identifier, token.Equal, token.IntegerLiteral, token.Plus, token.IntegerLiteral, token.EOF}
	if len(tokens) != len(want) {
		t.Fatalf("got %d tokens, want %d: %+v", len(tokens), len(want), tokens)
	}
	for i, kind := range want {
		if tokens[i].Kind != kind {
			t.Errorf("token %d = %s, want %s", i, tokens[i].Kind, kind)
		}
	}
	if tokens[4].Span.Start.Line != 2 {
		t.Errorf("continued token starts on line %d, want 2", tokens[4].Span.Start.Line)
	}
}

func TestCompilerDirectivesAndDateLiteral(t *testing.T) {
	input := "#If VBA7 Then\r\n#Const Feature = True\r\n#Else\r\n#End If\r\nvalue = #1/2/2020#"
	tokens, diagnostics := New(input).Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	want := []token.Kind{
		token.CompilerDirective, token.Newline,
		token.CompilerDirective, token.Newline,
		token.CompilerDirective, token.Newline,
		token.CompilerDirective, token.Newline,
		token.Identifier, token.Equal, token.DateLiteral, token.EOF,
	}
	if len(tokens) != len(want) {
		t.Fatalf("got %d tokens, want %d: %+v", len(tokens), len(want), tokens)
	}
	for i, kind := range want {
		if tokens[i].Kind != kind {
			t.Errorf("token %d = %s (%q), want %s", i, tokens[i].Kind, tokens[i].Lexeme, kind)
		}
	}
}

func TestUnderscoreIdentifierIsNotContinuation(t *testing.T) {
	tokens, diagnostics := New("_value = 1").Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	if tokens[0].Kind != token.Identifier || tokens[0].Lexeme != "_value" {
		t.Fatalf("first token = %+v, want _value identifier", tokens[0])
	}
}


func TestCompilerDirectiveTokenIsValid(t *testing.T) {
	tokens, diagnostics := New("#If VBA7 Then").Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	if len(tokens) != 2 || tokens[0].Kind != token.CompilerDirective {
		t.Fatalf("unexpected tokens: %+v", tokens)
	}
	if !tokens[0].IsValid() {
		t.Fatalf("compiler directive token is invalid: %+v", tokens[0])
	}
}
