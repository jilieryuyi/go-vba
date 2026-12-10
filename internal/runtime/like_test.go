package runtime

import "testing"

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
