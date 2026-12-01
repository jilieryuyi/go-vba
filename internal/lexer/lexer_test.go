package lexer

import (
	"strings"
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

func TestLineLabelsAndStatementSeparators(t *testing.T) {
	input := "100: GoTo StartHere\r\nStartHere: value = 1: value = 2"
	tokens, diagnostics := New(input).Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	want := []token.Kind{
		token.IntegerLiteral, token.Colon, token.Keyword, token.Identifier, token.Newline,
		token.Identifier, token.Colon, token.Identifier, token.Equal, token.IntegerLiteral,
		token.Colon, token.Identifier, token.Equal, token.IntegerLiteral, token.EOF,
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

func TestLineContinuationPreservesSourceCoordinates(t *testing.T) {
	input := "result = 10 _  \r\n\t+ 20"
	tokens, diagnostics := New(input).Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	if len(tokens) != 6 {
		t.Fatalf("got %d tokens, want 6: %+v", len(tokens), tokens)
	}
	if tokens[3].Kind != token.Plus || tokens[4].Kind != token.IntegerLiteral {
		t.Fatalf("unexpected continued expression tokens: %+v", tokens[3:])
	}
	if tokens[3].Span.Start.Line != 2 || tokens[4].Span.Start.Line != 2 {
		t.Fatalf("continued tokens should retain physical line 2 coordinates: %+v", tokens[3:5])
	}
	if tokens[4].Span.Start.Column != 4 {
		t.Fatalf("continued literal starts at column %d, want 4", tokens[4].Span.Start.Column)
	}
}

func TestCompilerDirectiveRecognitionBoundaries(t *testing.T) {
	input := "#Ifx = 1\n#ElseIf VBA7 Then\n#End If\nvalue = #1/2/2020#"
	tokens, diagnostics := New(input).Scan()
	if len(diagnostics) != 1 {
		t.Fatalf("expected one malformed date diagnostic for #Ifx, got %+v", diagnostics)
	}
	if tokens[0].Kind != token.DateLiteral {
		t.Fatalf("#Ifx should not be treated as a compiler directive: %+v", tokens[:2])
	}
	foundElseIf, foundEndIf, foundDate := false, false, false
	for _, tok := range tokens {
		switch {
		case tok.Kind == token.CompilerDirective && strings.EqualFold(tok.Lexeme, "#ElseIf VBA7 Then"):
			foundElseIf = true
		case tok.Kind == token.CompilerDirective && strings.EqualFold(tok.Lexeme, "#End If"):
			foundEndIf = true
		case tok.Kind == token.DateLiteral:
			foundDate = true
		}
	}
	if !foundElseIf || !foundEndIf || !foundDate {
		t.Fatalf("directive/date recognition incomplete: elseIf=%v endIf=%v date=%v tokens=%+v", foundElseIf, foundEndIf, foundDate, tokens)
	}
}

func TestCROnlyNewlines(t *testing.T) {
	tokens, diagnostics := New("a = 1\rb = 2").Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	newlines := 0
	for _, tok := range tokens {
		if tok.Kind == token.Newline {
			newlines++
			if tok.Lexeme != "\r" {
				t.Errorf("CR-only newline lexeme = %q, want CR", tok.Lexeme)
			}
		}
	}
	if newlines != 1 {
		t.Fatalf("got %d newline tokens, want 1", newlines)
	}
}

func TestFileNumberHashIsNotDateLiteral(t *testing.T) {
	tokens, diagnostics := New("Open \"data.txt\" For Input As #1\nClose #1\nGet #1, value\nPut #1, value\nSeek #1, 3").Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	hashes := 0
	for _, tok := range tokens {
		if tok.Kind == token.Hash {
			hashes++
		}
		if tok.Kind == token.DateLiteral {
			t.Fatalf("file number marker was misclassified as date: %+v", tok)
		}
	}
	if hashes != 5 {
		t.Fatalf("got %d hash tokens, want 5: %+v", hashes, tokens)
	}
}

func TestHashDateLiteralStillRecognized(t *testing.T) {
	tokens, diagnostics := New("value = #1/2/2020#").Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	if len(tokens) != 4 || tokens[2].Kind != token.DateLiteral {
		t.Fatalf("date literal tokens = %+v", tokens)
	}
}
