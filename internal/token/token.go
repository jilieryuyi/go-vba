package token

import "github.com/jilieryuyi/go-vba/internal/source"

// Token is one lexical unit produced from VBA source text.
//
// Lexeme preserves the exact source spelling. Literal interpretation is
// deliberately deferred to later front-end/runtime stages.
type Token struct {
	Kind   Kind
	Lexeme string
	Span   source.Span
}

// IsValid reports whether the token has a known kind and a valid source span.
// EOF may have an empty span at the end of the source.
func (t Token) IsValid() bool {
	if t.Kind == Illegal || t.Kind > CompilerDirective || !t.Span.IsValid() {
		return false
	}
	if t.Kind == EOF {
		return t.Span.Empty()
	}
	return true
}
