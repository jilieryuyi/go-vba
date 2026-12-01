// Package token defines lexical token kinds and token values.
package token

// Kind identifies the syntactic category of a token.
type Kind uint16

const (
	Illegal Kind = iota
	EOF
	Newline
	Comment
	Identifier
	Keyword
	IntegerLiteral
	FloatingLiteral
	StringLiteral
	DateLiteral
	Hash // file-number marker (#) when not part of a date literal

	// Punctuation and grouping.
	Comma
	Dot
	Colon
	Semicolon
	LeftParen
	RightParen
	LeftBrace
	RightBrace

	// Operators.
	Plus
	Minus
	Star
	Slash
	Backslash
	Caret
	Ampersand
	Equal
	NotEqual
	Less
	LessEqual
	Greater
	GreaterEqual
	CompilerDirective
)

// String returns a stable diagnostic/debug name for k.
func (k Kind) String() string {
	switch k {
	case Illegal:
		return "Illegal"
	case EOF:
		return "EOF"
	case Newline:
		return "Newline"
	case Comment:
		return "Comment"
	case Identifier:
		return "Identifier"
	case Keyword:
		return "Keyword"
	case IntegerLiteral:
		return "IntegerLiteral"
	case FloatingLiteral:
		return "FloatingLiteral"
	case StringLiteral:
		return "StringLiteral"
	case DateLiteral:
		return "DateLiteral"
	case Hash:
		return "Hash"
	case CompilerDirective:
		return "CompilerDirective"
	case Comma:
		return "Comma"
	case Dot:
		return "Dot"
	case Colon:
		return "Colon"
	case Semicolon:
		return "Semicolon"
	case LeftParen:
		return "LeftParen"
	case RightParen:
		return "RightParen"
	case LeftBrace:
		return "LeftBrace"
	case RightBrace:
		return "RightBrace"
	case Plus:
		return "Plus"
	case Minus:
		return "Minus"
	case Star:
		return "Star"
	case Slash:
		return "Slash"
	case Backslash:
		return "Backslash"
	case Caret:
		return "Caret"
	case Ampersand:
		return "Ampersand"
	case Equal:
		return "Equal"
	case NotEqual:
		return "NotEqual"
	case Less:
		return "Less"
	case LessEqual:
		return "LessEqual"
	case Greater:
		return "Greater"
	case GreaterEqual:
		return "GreaterEqual"
	default:
		return "Unknown"
	}
}
