package token

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/source"
)

func TestKindString(t *testing.T) {
	if got := Identifier.String(); got != "Identifier" {
		t.Fatalf("Identifier.String() = %q", got)
	}
	if got := Kind(999).String(); got != "Unknown" {
		t.Fatalf("unknown kind String() = %q", got)
	}
}

func TestTokenValidation(t *testing.T) {
	start := source.Position{Offset: 0, Line: 1, Column: 1}
	end := source.Position{Offset: 3, Line: 1, Column: 4}
	if !(Token{Kind: Identifier, Lexeme: "Sub", Span: source.Span{Start: start, End: end}}).IsValid() {
		t.Fatal("expected identifier token to be valid")
	}
	if !(Token{Kind: EOF, Span: source.Span{Start: end, End: end}}).IsValid() {
		t.Fatal("expected EOF token with empty span to be valid")
	}
	if (Token{Kind: Identifier}).IsValid() {
		t.Fatal("token without source span must be invalid")
	}
}
