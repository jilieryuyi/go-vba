package lexer

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

type Lexer struct {
	input          string
	offset         int
	line           int
	column         int
	statementStart bool
	tokens         []token.Token
	diagnostics    []source.Diagnostic
}

func New(input string) *Lexer {
	return &Lexer{input: input, line: 1, column: 1, statementStart: true}
}

func (l *Lexer) Scan() ([]token.Token, []source.Diagnostic) {
	for !l.atEnd() {
		r := l.peek()
		switch {
		case r == ' ' || r == '\t' || r == '\v' || r == '\f' || unicode.IsSpace(r) && r != '\r' && r != '\n':
			l.advance()
		case r == '\r' || r == '\n':
			l.scanNewline()
		case r == '\'':
			l.scanComment()
		case r == '_' && l.isLineContinuation():
			l.scanLineContinuation()
		case isIdentifierStart(r):
			l.scanIdentifierOrRem()
		case unicode.IsDigit(r) || r == '.' && unicode.IsDigit(l.peekNext()):
			l.scanNumber()
		case r == '"':
			l.scanString()
		case r == '#' && l.statementStart && l.isCompilerDirective():
			l.scanCompilerDirective()
		case r == '#' && !l.isFileNumberContext():
			l.scanDate()
		case r == '#':
			l.scanHash()
		default:
			l.scanOperatorOrIllegal()
		}
	}
	p := l.position()
	l.emit(token.EOF, "", p)
	return append([]token.Token(nil), l.tokens...), append([]source.Diagnostic(nil), l.diagnostics...)
}

func (l *Lexer) atEnd() bool { return l.offset >= len(l.input) }
func (l *Lexer) position() source.Position {
	return source.Position{Offset: l.offset, Line: l.line, Column: l.column}
}
func (l *Lexer) peek() rune {
	if l.atEnd() {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.input[l.offset:])
	return r
}
func (l *Lexer) peekNext() rune {
	if l.atEnd() {
		return 0
	}
	_, size := utf8.DecodeRuneInString(l.input[l.offset:])
	next := l.offset + size
	if next >= len(l.input) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.input[next:])
	return r
}
func (l *Lexer) advance() rune {
	if l.atEnd() {
		return 0
	}
	r, size := utf8.DecodeRuneInString(l.input[l.offset:])
	l.offset += size
	l.column++
	return r
}
func (l *Lexer) emit(kind token.Kind, lexeme string, start source.Position) {
	l.tokens = append(l.tokens, token.Token{Kind: kind, Lexeme: lexeme, Span: source.Span{Start: start, End: l.position()}})
}
func (l *Lexer) diagnose(code, message string, start source.Position) {
	l.diagnostics = append(l.diagnostics, source.Diagnostic{Code: code, Severity: source.SeverityError, Message: message, Span: source.Span{Start: start, End: l.position()}})
}
func (l *Lexer) scanNewline() {
	start, offset := l.position(), l.offset
	if l.peek() == '\r' {
		l.advance()
		if l.peek() == '\n' {
			l.advance()
		}
	} else {
		l.advance()
	}
	l.line++
	l.column = 1
	l.emit(token.Newline, l.input[offset:l.offset], start)
	l.statementStart = true
}
func (l *Lexer) scanComment() {
	start, offset := l.position(), l.offset
	for !l.atEnd() && l.peek() != '\r' && l.peek() != '\n' {
		l.advance()
	}
	l.emit(token.Comment, l.input[offset:l.offset], start)
}
func (l *Lexer) scanIdentifierOrRem() {
	start, offset := l.position(), l.offset
	l.advance()
	for !l.atEnd() && isIdentifierPart(l.peek()) {
		l.advance()
	}
	if strings.ContainsRune("%&@!#$", l.peek()) {
		l.advance()
	}
	lexeme := l.input[offset:l.offset]
	if l.statementStart && strings.EqualFold(lexeme, "Rem") {
		for !l.atEnd() && l.peek() != '\r' && l.peek() != '\n' {
			l.advance()
		}
		l.emit(token.Comment, l.input[offset:l.offset], start)
		return
	}
	kind := token.Identifier
	if isKeyword(lexeme) {
		kind = token.Keyword
	}
	l.emit(kind, lexeme, start)
	l.statementStart = false
}
func isIdentifierStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isIdentifierPart(r rune) bool  { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
func isKeyword(s string) bool       { _, ok := keywords[strings.ToLower(s)]; return ok }

var keywords = map[string]struct{}{
	"and": {}, "as": {}, "boolean": {}, "byref": {}, "byval": {}, "call": {}, "case": {}, "class": {}, "const": {}, "currency": {},
	"date": {}, "declare": {}, "dim": {}, "do": {}, "double": {}, "each": {}, "else": {}, "elseif": {}, "end": {}, "enum": {},
	"eqv": {}, "erase": {}, "error": {}, "event": {}, "exit": {}, "explicit": {}, "false": {}, "for": {}, "friend": {}, "function": {},
	"get": {}, "global": {}, "goto": {}, "gosub": {}, "if": {}, "imp": {}, "integer": {}, "is": {}, "let": {}, "like": {}, "long": {},
	"loop": {}, "me": {}, "mod": {}, "new": {}, "next": {}, "not": {}, "nothing": {}, "object": {}, "on": {}, "option": {},
	"optional": {}, "or": {}, "paramarray": {}, "preserve": {}, "private": {}, "property": {}, "public": {}, "raiseevent": {},
	"redim": {}, "resume": {}, "return": {}, "select": {}, "set": {}, "single": {}, "static": {}, "step": {}, "stop": {}, "string": {}, "sub": {},
	"then": {}, "to": {}, "true": {}, "type": {}, "until": {}, "variant": {}, "wend": {}, "while": {}, "with": {}, "withevents": {},
	"write": {}, "xor": {}, "empty": {}, "null": {},
}

func (l *Lexer) scanNumber() {
	start, offset := l.position(), l.offset
	kind := token.IntegerLiteral
	if l.peek() == '&' && (l.peekNext() == 'H' || l.peekNext() == 'h' || l.peekNext() == 'O' || l.peekNext() == 'o') {
		l.advance()
		base := l.advance()
		digits := 0
		for !l.atEnd() && isBaseDigit(l.peek(), base) {
			l.advance()
			digits++
		}
		if digits == 0 {
			l.diagnose("LEX002", "expected digits after hexadecimal or octal prefix", start)
		}
		l.consumeNumericSuffix()
		l.emit(kind, l.input[offset:l.offset], start)
		l.statementStart = false
		return
	}
	if l.peek() == '.' {
		kind = token.FloatingLiteral
		l.advance()
		for unicode.IsDigit(l.peek()) {
			l.advance()
		}
	} else {
		for unicode.IsDigit(l.peek()) {
			l.advance()
		}
		if l.peek() == '.' {
			kind = token.FloatingLiteral
			l.advance()
			for unicode.IsDigit(l.peek()) {
				l.advance()
			}
		}
	}
	if l.peek() == 'e' || l.peek() == 'E' {
		kind = token.FloatingLiteral
		expStart := l.position()
		l.advance()
		if l.peek() == '+' || l.peek() == '-' {
			l.advance()
		}
		digits := 0
		for unicode.IsDigit(l.peek()) {
			l.advance()
			digits++
		}
		if digits == 0 {
			l.diagnose("LEX003", "expected exponent digits", expStart)
		}
	}
	l.consumeNumericSuffix()
	l.emit(kind, l.input[offset:l.offset], start)
	l.statementStart = false
}
func isBaseDigit(r, base rune) bool {
	if base == 'H' || base == 'h' {
		return unicode.IsDigit(r) || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F'
	}
	return r >= '0' && r <= '7'
}
func (l *Lexer) consumeNumericSuffix() {
	if strings.ContainsRune("%&^!#@", l.peek()) {
		l.advance()
	}
}
func (l *Lexer) scanString() {
	start, offset := l.position(), l.offset
	l.advance()
	closed := false
	for !l.atEnd() {
		switch l.peek() {
		case '"':
			l.advance()
			if l.peek() == '"' {
				l.advance()
			} else {
				closed = true
			}
		case '\r', '\n':
			l.diagnose("LEX004", "newline in string literal", start)
			l.emit(token.StringLiteral, l.input[offset:l.offset], start)
			l.statementStart = false
			return
		default:
			l.advance()
		}
		if closed {
			break
		}
	}
	if !closed {
		l.diagnose("LEX005", "unterminated string literal", start)
	}
	l.emit(token.StringLiteral, l.input[offset:l.offset], start)
	l.statementStart = false
}

func (l *Lexer) isCompilerDirective() bool {
	rest := strings.TrimLeft(l.input[l.offset+1:], " \t")
	for _, directive := range []string{"If", "ElseIf", "Else", "End If", "Const"} {
		if len(rest) >= len(directive) && strings.EqualFold(rest[:len(directive)], directive) {
			end := len(directive)
			if len(rest) == end || rest[end] == ' ' || rest[end] == '\t' || rest[end] == '\r' || rest[end] == '\n' {
				return true
			}
		}
	}
	return false
}

func (l *Lexer) scanCompilerDirective() {
	start, offset := l.position(), l.offset
	for !l.atEnd() && l.peek() != '\r' && l.peek() != '\n' {
		l.advance()
	}
	l.emit(token.CompilerDirective, l.input[offset:l.offset], start)
	l.statementStart = false
}

func (l *Lexer) isLineContinuation() bool {
	if l.offset == 0 || (l.input[l.offset-1] != ' ' && l.input[l.offset-1] != '\t') {
		return false
	}
	next := l.offset + 1
	for next < len(l.input) && (l.input[next] == ' ' || l.input[next] == '\t') {
		next++
	}
	return next < len(l.input) && (l.input[next] == '\r' || l.input[next] == '\n')
}

func (l *Lexer) scanLineContinuation() {
	l.advance()
	for l.peek() == ' ' || l.peek() == '\t' {
		l.advance()
	}
	if l.peek() == '\r' {
		l.advance()
		if l.peek() == '\n' {
			l.advance()
		}
	} else if l.peek() == '\n' {
		l.advance()
	}
	l.line++
	l.column = 1
}

// hasDateLiteralTerminator reports whether a closing # occurs before the
// physical line ends. A lone # in "Open ... As #1" is a file-number marker,
// not the beginning of an unterminated date literal.
func (l *Lexer) isFileNumberContext() bool {
	if len(l.tokens) == 0 {
		return false
	}
	// Only the syntactic file-number marker is a Hash token. Later #...#
	// sequences on the same statement remain date literals.
	last := l.tokens[len(l.tokens)-1]
	first := len(l.tokens) - 1
	for first >= 0 && l.tokens[first].Kind != token.Newline && l.tokens[first].Kind != token.Colon {
		first--
	}
	first++
	if first >= len(l.tokens) {
		return false
	}
	head := strings.ToLower(l.tokens[first].Lexeme)
	switch head {
	case "open":
		return strings.EqualFold(last.Lexeme, "as")
	case "print", "write", "input", "get", "put", "seek":
		return first == len(l.tokens)-1
	case "line":
		return strings.EqualFold(last.Lexeme, "input")
	case "close":
		return first == len(l.tokens)-1 || last.Kind == token.Comma
	case "width", "reset":
		return first == len(l.tokens)-1
	case "lock", "unlock":
		return first == len(l.tokens)-1
	default:
		return false
	}
}

func (l *Lexer) scanHash() {
	start := l.position()
	l.advance()
	l.emit(token.Hash, "#", start)
	l.statementStart = false
}

func (l *Lexer) scanDate() {
	start, offset := l.position(), l.offset
	l.advance()
	for !l.atEnd() && l.peek() != '#' && l.peek() != '\r' && l.peek() != '\n' {
		l.advance()
	}
	if l.peek() == '#' {
		l.advance()
	} else {
		l.diagnose("LEX006", "unterminated date literal", start)
	}
	l.emit(token.DateLiteral, l.input[offset:l.offset], start)
	l.statementStart = false
}
func (l *Lexer) scanOperatorOrIllegal() {
	start, offset := l.position(), l.offset
	r := l.advance()
	kind := token.Illegal
	switch r {
	case ',':
		kind = token.Comma
	case '.':
		kind = token.Dot
	case ':':
		kind = token.Colon
		l.statementStart = true
	case ';':
		kind = token.Semicolon
	case '(':
		kind = token.LeftParen
	case ')':
		kind = token.RightParen
	case '{':
		kind = token.LeftBrace
	case '}':
		kind = token.RightBrace
	case '+':
		kind = token.Plus
	case '-':
		kind = token.Minus
	case '*':
		kind = token.Star
	case '/':
		kind = token.Slash
	case '\\':
		kind = token.Backslash
	case '^':
		kind = token.Caret
	case '&':
		if l.peek() == 'H' || l.peek() == 'h' || l.peek() == 'O' || l.peek() == 'o' {
			l.offset = offset
			l.column--
			l.scanNumber()
			return
		}
		kind = token.Ampersand
	case '=':
		kind = token.Equal
	case '<':
		if l.peek() == '=' {
			l.advance()
			kind = token.LessEqual
		} else if l.peek() == '>' {
			l.advance()
			kind = token.NotEqual
		} else {
			kind = token.Less
		}
	case '>':
		if l.peek() == '=' {
			l.advance()
			kind = token.GreaterEqual
		} else {
			kind = token.Greater
		}
	}
	lexeme := l.input[offset:l.offset]
	l.emit(kind, lexeme, start)
	if kind == token.Illegal {
		l.diagnose("LEX001", "unexpected character "+lexeme, start)
	}
	if kind != token.Colon {
		l.statementStart = false
	}
}
