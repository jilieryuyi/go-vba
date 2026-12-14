package runtime

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func TestLikeLiteralClosingBracketInCharacterClass(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		pattern string
		want    bool
	}{
		{name: "closing bracket literal", value: "]", pattern: "[]]", want: true},
		{name: "other character rejected", value: "A", pattern: "[]]", want: false},
		{name: "closing bracket with additional members", value: "]", pattern: "[]A]", want: true},
		{name: "additional member after literal bracket", value: "A", pattern: "[]A]", want: true},
		{name: "not a member", value: "B", pattern: "[]A]", want: false},
		{name: "negated closing bracket", value: "]", pattern: "[!]]", want: false},
		{name: "negated class matches other character", value: "A", pattern: "[!]]", want: true},
		{name: "literal bracket with range", value: "C", pattern: "[]A-C]", want: true},
		{name: "literal bracket outside range", value: "]", pattern: "[]A-C]", want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := Like(String(test.value), String(test.pattern), CompareBinary)
			if err != nil {
				t.Fatalf("Like(%q, %q): %v", test.value, test.pattern, err)
			}
			matched, err := got.Bool()
			if err != nil {
				t.Fatal(err)
			}
			if matched != test.want {
				t.Fatalf("Like(%q, %q) = %v, want %v", test.value, test.pattern, matched, test.want)
			}
		})
	}
}

func TestLikeLiteralClosingBracketRequiresTerminator(t *testing.T) {
	for _, pattern := range []string{"[]", "[!]"} {
		if _, err := Like(String("]"), String(pattern), CompareBinary); err == nil {
			t.Fatalf("Like pattern %q should be rejected as unterminated", pattern)
		}
	}
}

func TestLikeMatcherHandlesLongValuesWithoutRecursiveBacktracking(t *testing.T) {
	value := strings.Repeat("a", 100000)
	tests := []struct {
		pattern string
		want    bool
	}{
		{pattern: "*", want: true},
		{pattern: "a*", want: true},
		{pattern: "*a", want: true},
		{pattern: "*b", want: false},
	}
	for _, test := range tests {
		got, err := Like(String(value), String(test.pattern), CompareBinary)
		if err != nil {
			t.Fatalf("Like(long value, %q): %v", test.pattern, err)
		}
		matched, err := got.Bool()
		if err != nil {
			t.Fatal(err)
		}
		if matched != test.want {
			t.Fatalf("Like(long value, %q) = %v, want %v", test.pattern, matched, test.want)
		}
	}
}


func TestLikeIterativeMatcherMatchesReferenceExhaustively(t *testing.T) {
	tokenSet := []likeToken{
		{kind: likeLiteral, unit: 'a'},
		{kind: likeLiteral, unit: 'b'},
		{kind: likeAny},
		{kind: likeMany},
		{kind: likeDigit},
		{kind: likeClass, ranges: []likeRange{{first: 'a', last: 'b'}}},
		{kind: likeClass, ranges: []likeRange{{first: 'a', last: 'a'}}, negated: true},
	}
	values := enumerateLikeTestStrings([]uint16{'a', 'b', '1'}, 4)
	var enumeratePatterns func([]likeToken, int)
	enumeratePatterns = func(prefix []likeToken, remaining int) {
		if len(prefix) > 0 {
			for _, value := range values {
				for _, mode := range []CompareMode{CompareBinary, CompareText} {
					want := referenceMatchLikeUTF16(value, prefix, mode)
					got := matchLikeUTF16(value, prefix, mode)
					if got != want {
						t.Fatalf("value=%q tokens=%#v mode=%d: got %v, want %v", string(utf16.Decode(value)), prefix, mode, got, want)
					}
				}
			}
		}
		if remaining == 0 {
			return
		}
		for _, token := range tokenSet {
			next := append(append([]likeToken(nil), prefix...), token)
			enumeratePatterns(next, remaining-1)
		}
	}
	enumeratePatterns(nil, 4)
}

func enumerateLikeTestStrings(alphabet []uint16, maxLength int) [][]uint16 {
	values := [][]uint16{{}}
	var extend func([]uint16, int)
	extend = func(prefix []uint16, remaining int) {
		if remaining == 0 {
			return
		}
		for _, unit := range alphabet {
			next := append(append([]uint16(nil), prefix...), unit)
			values = append(values, next)
			extend(next, remaining-1)
		}
	}
	extend(nil, maxLength)
	return values
}

func referenceMatchLikeUTF16(value []uint16, tokens []likeToken, mode CompareMode) bool {
	type state struct{ value, token int }
	memo := make(map[state]bool)
	known := make(map[state]bool)
	var match func(int, int) bool
	match = func(valueIndex, tokenIndex int) bool {
		key := state{value: valueIndex, token: tokenIndex}
		if known[key] {
			return memo[key]
		}
		known[key] = true
		result := false
		if tokenIndex == len(tokens) {
			result = valueIndex == len(value)
		} else if tokens[tokenIndex].kind == likeMany {
			result = match(valueIndex, tokenIndex+1)
			if !result && valueIndex < len(value) {
				result = match(valueIndex+1, tokenIndex)
			}
		} else if valueIndex < len(value) {
			result = likeTokenMatchesUnit(tokens[tokenIndex], value[valueIndex], mode) &&
				match(valueIndex+1, tokenIndex+1)
		}
		memo[key] = result
		return result
	}
	return match(0, 0)
}


func TestLikeCompareModeAndSpecialValues(t *testing.T) {
	textMatch, err := Like(String("AbC"), String("a*c"), CompareText)
	if err != nil {
		t.Fatal(err)
	}
	if matched, _ := textMatch.Bool(); !matched {
		t.Fatal("CompareText Like should ignore case")
	}
	binaryMatch, err := Like(String("AbC"), String("a*c"), CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	if matched, _ := binaryMatch.Bool(); matched {
		t.Fatal("CompareBinary Like must remain case-sensitive")
	}

	nullResult, err := Like(Null(), String("*"), CompareBinary)
	if err != nil || nullResult.Kind() != NullKind {
		t.Fatalf("Null propagation = %v, %v", nullResult.Kind(), err)
	}
	errorResult, err := Like(String("x"), ErrorValue(2042), CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := errorResult.ErrorCode(); errorResult.Kind() != ErrorKind || code != 2042 {
		t.Fatalf("Error propagation = %v, %d", errorResult.Kind(), code)
	}
	if _, err := Like(Nothing(), String("*"), CompareBinary); err == nil {
		t.Fatal("Nothing must raise an object-not-set error")
	}
	if _, err := Like(String("x"), String("*"), CompareMode(255)); err == nil {
		t.Fatal("invalid comparison mode must be rejected")
	}
}

func TestLikePreservesUTF16CodeUnits(t *testing.T) {
	value := StringFromUTF16([]uint16{'A', 0xD800, 0xDC00})
	pattern := StringFromUTF16([]uint16{'A', 0xD800, 0xDC00})
	got, err := Like(value, pattern, CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	if matched, _ := got.Bool(); !matched {
		t.Fatal("Like must preserve an exact supplementary UTF-16 sequence")
	}

	unpaired := StringFromUTF16([]uint16{0xD800})
	got, err = Like(unpaired, unpaired, CompareText)
	if err != nil {
		t.Fatal(err)
	}
	if matched, _ := got.Bool(); !matched {
		t.Fatal("Like must preserve an isolated surrogate code unit")
	}
}
