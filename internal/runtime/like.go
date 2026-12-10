package runtime

import (
	"fmt"
	"regexp"
	"strings"
)

// Like evaluates the VBA Like pattern operator for String Variants.
// Supported metacharacters are *, ?, #, and bracket character lists/ranges,
// including [!...] negation. Locale-specific collation remains host policy.
func Like(value, pattern Variant, mode CompareMode) (Variant, error) {
	if mode > CompareText {
		return Variant{}, ErrTypeMismatch
	}
	if propagated, ok, err := propagateBinary(value, pattern); ok {
		return propagated, err
	}
	value, err := Convert(value, StringKind)
	if err != nil {
		return Variant{}, err
	}
	pattern, err = Convert(pattern, StringKind)
	if err != nil {
		return Variant{}, err
	}
	re, err := compileLikePattern(pattern.text, mode)
	if err != nil {
		return Variant{}, err
	}
	return Boolean(re.MatchString(value.text)), nil
}

func compileLikePattern(pattern string, mode CompareMode) (*regexp.Regexp, error) {
	var b strings.Builder
	if mode == CompareText {
		b.WriteString("(?i)")
	}
	b.WriteString("^(?:")
	runes := []rune(pattern)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch r {
		case '*':
			b.WriteString("(?s:.*)")
		case '?':
			b.WriteString("(?s:.)")
		case '#':
			b.WriteString("[0-9]")
		case '[':
			end := i + 1
			for end < len(runes) && runes[end] != ']' { end++ }
			if end == len(runes) || end == i+1 {
				return nil, conversionError(ErrNumberInvalidPatternString, "Invalid pattern string", ErrInvalidPatternString)
			}
			class := string(runes[i+1:end])
			negated := strings.HasPrefix(class, "!")
			if negated { class = class[1:] }
			if class == "" { return nil, conversionError(ErrNumberInvalidPatternString, "Invalid pattern string", ErrInvalidPatternString) }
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
	if err != nil {
		return nil, conversionError(ErrNumberInvalidPatternString, "Invalid pattern string", ErrInvalidPatternString)
	}
	return re, nil
}
