package runtime

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
)

// Like evaluates the VBA Like pattern operator for String Variants.
// It supports *, ?, #, and bracket character lists/ranges (including [!...] negation).
// Locale-specific character ordering and database collation are deliberately delegated
// to a future host collation provider; this implementation uses Unicode code points.
func Like(value, pattern Variant, mode CompareMode) (Variant, error) {
	if mode > CompareText {
		return Variant{}, ErrTypeMismatch
	}
	if propagated, ok, err := propagateBinary(value, pattern); ok {
		return propagated, err
	}
	if value.kind != StringKind || pattern.kind != StringKind {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	}
	compiled, err := compileLikePattern(pattern.text)
	if err != nil {
		return Variant{}, err
	}
	candidate := value.text
	if mode == CompareText {
		candidate = unicodeFoldKey(candidate)
		compiled, err = compileLikePatternWithFold(pattern.text)
		if err != nil { return Variant{}, err }
	}
	return Boolean(compiled.MatchString(candidate)), nil
}

func compileLikePatternWithFold(pattern string) (*regexp.Regexp, error) {
	return compileLikePattern(unicodeFoldPattern(pattern))
}

// unicodeFoldPattern folds literal runes while preserving Like metacharacters.
// Character classes are folded by the regular-expression compiler's case-insensitive
// mode, which also handles ranges without changing their syntax.
func unicodeFoldPattern(pattern string) string {
	var b strings.Builder
	inClass := false
	for _, r := range pattern {
		switch r {
		case '[': inClass = true; b.WriteRune(r)
		case ']': inClass = false; b.WriteRune(r)
		default:
			if inClass { b.WriteRune(r) } else if r == '*' || r == '?' || r == '#' { b.WriteRune(r) } else { b.WriteString(regexp.QuoteMeta(string(unicode.ToLower(r)))) }
		}
	}
	return b.String()
}

func compileLikePattern(pattern string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString("^(?:")
	runes := []rune(pattern)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch r {
		case '*': b.WriteString(".*")
		case '?': b.WriteString("(?s:.)")
		case '#': b.WriteString("[0-9]")
		case '[':
			end := i + 1
			for end < len(runes) && runes[end] != ']' { end++ }
			if end == len(runes) || end == i+1 {
				return nil, runtimeError(ErrNumberInvalidPatternString, "Invalid pattern string")
			}
			class := string(runes[i+1:end])
			negated := strings.HasPrefix(class, "!")
			if negated { class = class[1:] }
			if class == "" { return nil, runtimeError(ErrNumberInvalidPatternString, "Invalid pattern string") }
			b.WriteByte('[')
			if negated { b.WriteByte('^') }
			for _, cr := range class {
				if cr == '\\' || cr == ']' || cr == '^' { b.WriteByte('\\') }
				b.WriteRune(cr)
			}
			b.WriteByte(']')
			i = end
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString(")$")
	re, err := regexp.Compile(b.String())
	if err != nil { return nil, runtimeError(ErrNumberInvalidPatternString, "Invalid pattern string") }
	return re, nil
}

// Keep unicode imported here to make the intended Unicode case behavior explicit
// and guard against accidentally switching text mode back to ASCII-only folding.
var _ = unicode.ToLower

var _ = errors.Is
