package runtime

import (
	"errors"
	"testing"
	"time"
)

func TestCompareValuesNumericAcrossSubtypes(t *testing.T) {
	tests := []struct {
		name  string
		left  Variant
		right Variant
		op    ComparisonOperator
		want  bool
	}{
		{"integer equals double", Long(4), Double(4), CompareEqual, true},
		{"byte less than long", Byte(3), Long(4), CompareLess, true},
		{"boolean true equals minus one", Boolean(true), Long(-1), CompareEqual, true},
		{"empty equals zero", Empty(), Long(0), CompareEqual, true},
		{"currency equals decimal", Currency(12500), mustDecimal(t, "1.25"), CompareEqual, true},
		{"not equal", Long(2), Long(3), CompareNotEqual, true},
		{"greater equal", Long(3), Long(3), CompareGreaterEqual, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CompareValues(tc.left, tc.right, tc.op, CompareBinary)
			if err != nil {
				t.Fatal(err)
			}
			value, err := got.Bool()
			if err != nil || value != tc.want {
				t.Fatalf("got %v (%v), want %v", value, err, tc.want)
			}
		})
	}
}

func TestCompareValuesStringModes(t *testing.T) {
	got, err := CompareValues(String("Alpha"), String("alpha"), CompareEqual, CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	value, _ := got.Bool()
	if value {
		t.Fatal("binary comparison unexpectedly ignored case")
	}
	got, err = CompareValues(String("Alpha"), String("alpha"), CompareEqual, CompareText)
	if err != nil {
		t.Fatal(err)
	}
	value, _ = got.Bool()
	if !value {
		t.Fatal("text comparison should ignore case")
	}
	got, err = CompareValues(String("abc"), String("abd"), CompareLess, CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	value, _ = got.Bool()
	if !value {
		t.Fatal("expected abc < abd")
	}
}

func TestCompareValuesDateAndNumber(t *testing.T) {
	date, err := DateFromOADate(2)
	if err != nil {
		t.Fatal(err)
	}
	got, err := CompareValues(date, Long(2), CompareEqual, CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	value, _ := got.Bool()
	if !value {
		t.Fatal("Date serial 2 should equal numeric 2 in current comparison subset")
	}
	later := Date(time.Date(1900, time.January, 2, 0, 0, 0, 0, time.UTC))
	got, err = CompareValues(date, later, CompareLess, CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	value, _ = got.Bool()
	if !value {
		t.Fatal("expected earlier date to compare less")
	}
}

func TestCompareValuesSpecialValuesAndErrors(t *testing.T) {
	got, err := CompareValues(Null(), Long(1), CompareEqual, CompareBinary)
	if err != nil || got.Kind() != NullKind {
		t.Fatalf("Null comparison = %v, %v", got.Kind(), err)
	}
	got, err = CompareValues(ErrorValue(2049), Long(1), CompareLess, CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := got.ErrorCode()
	if got.Kind() != ErrorKind || code != 2049 {
		t.Fatalf("Error propagation = %v, code %d", got.Kind(), code)
	}
	_, err = CompareValues(Nothing(), Long(1), CompareEqual, CompareBinary)
	var runtimeErr *RuntimeError
	if !errors.As(err, &runtimeErr) || runtimeErr.Number != ErrNumberObjectNotSet {
		t.Fatalf("Nothing comparison error = %v", err)
	}
	_, err = CompareValues(Array(nil), Array(nil), CompareEqual, CompareBinary)
	if !errors.As(err, &runtimeErr) || runtimeErr.Number != ErrNumberTypeMismatch {
		t.Fatalf("Array comparison error = %v", err)
	}
}

func TestEvalBinaryDispatcher(t *testing.T) {
	got, err := EvalBinary(BinaryAdd, Long(2), Long(3), CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	n, err := numericFloat64(got)
	if err != nil || n != 5 {
		t.Fatalf("addition dispatch = %v, %v", n, err)
	}
	got, err = EvalBinary(BinaryGreater, Long(5), Long(3), CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	value, _ := got.Bool()
	if !value {
		t.Fatal("comparison dispatch returned false")
	}
	if _, err := EvalBinary(BinaryOperator(255), Long(1), Long(2), CompareBinary); err == nil {
		t.Fatal("unknown operation should fail")
	}
}

func mustDecimal(t *testing.T, value string) Variant {
	t.Helper()
	result, err := Decimal(decimalRat(t, value))
	if err != nil {
		t.Fatal(err)
	}
	return result
}


func TestCompareValuesTextModeUsesUnicodeSimpleFold(t *testing.T) {
	// Unicode simple folding places Greek capital sigma, small sigma, and
	// final sigma in one equivalence class. Lowercasing alone does not:
	// strings.ToLower("ς") remains distinct from strings.ToLower("σ").
	pairs := [][2]string{
		{"Σ", "σ"},
		{"Σ", "ς"},
		{"σ", "ς"},
	}
	for _, pair := range pairs {
		t.Run(pair[0]+"_"+pair[1], func(t *testing.T) {
			got, err := CompareValues(String(pair[0]), String(pair[1]), CompareEqual, CompareText)
			if err != nil { t.Fatal(err) }
			equal, err := got.Bool()
			if err != nil || !equal {
				t.Fatalf("text comparison %q == %q = %v, %v; want true", pair[0], pair[1], equal, err)
			}
			binary, err := CompareValues(String(pair[0]), String(pair[1]), CompareEqual, CompareBinary)
			if err != nil { t.Fatal(err) }
			binaryEqual, _ := binary.Bool()
			if binaryEqual {
				t.Fatalf("binary comparison %q == %q unexpectedly true", pair[0], pair[1])
			}
		})
	}
}


func TestCompareValuesRejectsUnknownComparisonMode(t *testing.T) {
	for _, mode := range []CompareMode{CompareMode(2), CompareMode(255)} {
		if _, err := CompareValues(String("a"), String("A"), CompareEqual, mode); !errors.Is(err, ErrTypeMismatch) {
			t.Errorf("CompareValues with mode %d error = %v, want ErrTypeMismatch", mode, err)
		}
	}
}


func TestLikePatterns(t *testing.T) {
	tests := []struct {
		name, value, pattern string
		mode CompareMode
		want bool
	}{
		{"star", "report-final.xlsx", "report*.xlsx", CompareBinary, true},
		{"single character", "cat", "c?t", CompareBinary, true},
		{"digit", "item7", "item#", CompareBinary, true},
		{"range", "m", "[a-z]", CompareBinary, true},
		{"negated class", "q", "[!a-p]", CompareBinary, true},
		{"text case", "Alpha", "a*", CompareText, true},
		{"binary case", "Alpha", "a*", CompareBinary, false},
		{"unicode case", "Σ", "ς", CompareText, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Like(String(tc.value), String(tc.pattern), tc.mode)
			if err != nil { t.Fatal(err) }
			matched, err := got.Bool()
			if err != nil || matched != tc.want { t.Fatalf("Like(%q, %q) = %v, %v; want %v", tc.value, tc.pattern, matched, err, tc.want) }
		})
	}
}

func TestLikeRejectsMalformedPatternsAndTypes(t *testing.T) {
	if _, err := Like(String("x"), String("[abc"), CompareBinary); err == nil {
		t.Fatal("unterminated character class must fail")
	}
	if _, err := Like(ObjectValue(struct{}{}), String("*"), CompareBinary); err == nil {
		t.Fatal("non-convertible operands must fail")
	}
}


func TestLikeCoercesStringConvertibleVariants(t *testing.T) {
	got, err := Like(Long(42), String("4#"), CompareBinary)
	if err != nil { t.Fatal(err) }
	matched, _ := got.Bool()
	if !matched { t.Fatal("numeric Variant should be converted to its VBA string representation") }

	got, err = Like(Empty(), String(""), CompareBinary)
	if err != nil { t.Fatal(err) }
	matched, _ = got.Bool()
	if !matched { t.Fatal("Empty should convert to an empty string") }
}

func TestLikeInvalidPatternUsesVBAError93(t *testing.T) {
	_, err := Like(String("x"), String("[abc"), CompareBinary)
	var runtimeErr *RuntimeError
	if !errors.As(err, &runtimeErr) || runtimeErr.Number != ErrNumberInvalidPatternString {
		t.Fatalf("invalid pattern error = %v, want VBA error 93", err)
	}
}

func TestLikeWildcardMatchesLineBreaks(t *testing.T) {
	got, err := Like(String("a\nb"), String("a*b"), CompareBinary)
	if err != nil { t.Fatal(err) }
	matched, _ := got.Bool()
	if !matched { t.Fatal("asterisk should match line breaks within a VBA string") }
}


func TestLikeInvalidCharacterRangeUsesVBAError93(t *testing.T) {
	_, err := Like(String("m"), String("[z-a]"), CompareBinary)
	var runtimeErr *RuntimeError
	if !errors.As(err, &runtimeErr) || runtimeErr.Number != ErrNumberInvalidPatternString {
		t.Fatalf("invalid range error = %v, want VBA error 93", err)
	}
}


func TestCompareValuesUsesExactUTF16Payload(t *testing.T) {
	left := StringFromUTF16([]uint16{0xD800})
	right := StringFromUTF16([]uint16{0xD801})
	got, err := CompareValues(left, right, CompareNotEqual, CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	value, err := got.Bool()
	if err != nil || !value {
		t.Fatalf("distinct surrogate strings compare not-equal = %v, %v; want true", value, err)
	}
}

func TestCompareValuesTextModeDoesNotMergeDifferentLoneSurrogates(t *testing.T) {
	left := StringFromUTF16([]uint16{'x', 0xD800})
	right := StringFromUTF16([]uint16{'x', 0xD801})
	got, err := CompareValues(left, right, CompareEqual, CompareText)
	if err != nil {
		t.Fatal(err)
	}
	value, err := got.Bool()
	if err != nil || value {
		t.Fatalf("different lone surrogates compare equal = %v, %v; want false", value, err)
	}
}


func TestLikePreservesUTF16SurrogateUnits(t *testing.T) {
	value := StringFromUTF16([]uint16{'x', 0xD800, 'y'})
	pattern := StringFromUTF16([]uint16{'x', '?', 'y'})
	got, err := Like(value, pattern, CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	matched, _ := got.Bool()
	if !matched {
		t.Fatal("Like '?' should match the isolated surrogate code unit")
	}
}

func TestLikeDistinguishesDifferentLoneSurrogates(t *testing.T) {
	value := StringFromUTF16([]uint16{0xD800})
	pattern := StringFromUTF16([]uint16{0xD801})
	got, err := Like(value, pattern, CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	matched, _ := got.Bool()
	if matched {
		t.Fatal("different isolated surrogate literals must not match")
	}
}

func TestLikeTextModeUsesUnicodeSimpleFold(t *testing.T) {
	got, err := Like(String("Σigma"), String("ςIGMA"), CompareText)
	if err != nil {
		t.Fatal(err)
	}
	matched, _ := got.Bool()
	if !matched {
		t.Fatal("Text Compare should use Unicode simple-fold equivalence")
	}
}

func TestLikeCharacterClassRangesAndNegation(t *testing.T) {
	for _, tc := range []struct {
		value   string
		pattern string
		want    bool
	}{
		{"m", "[a-z]", true},
		{"M", "[a-z]", false},
		{"7", "[!0-6]", true},
		{"4", "[!0-6]", false},
	} {
		got, err := Like(String(tc.value), String(tc.pattern), CompareBinary)
		if err != nil {
			t.Fatalf("Like(%q, %q): %v", tc.value, tc.pattern, err)
		}
		matched, _ := got.Bool()
		if matched != tc.want {
			t.Errorf("Like(%q, %q) = %v, want %v", tc.value, tc.pattern, matched, tc.want)
		}
	}
}


func TestCompareValuesStandardErrorsByNumericCode(t *testing.T) {
	tests := []struct {
		name string
		left, right int32
		op ComparisonOperator
		want bool
	}{
		{"equal", 5, 5, CompareEqual, true},
		{"not equal", 5, 6, CompareNotEqual, true},
		{"less", 5, 6, CompareLess, true},
		{"less equal", 5, 5, CompareLessEqual, true},
		{"greater", 6, 5, CompareGreater, true},
		{"greater equal", 6, 6, CompareGreaterEqual, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CompareValues(ErrorValue(tc.left), ErrorValue(tc.right), tc.op, CompareBinary)
			if err != nil {
				t.Fatalf("CompareValues() error = %v", err)
			}
			value, err := got.Bool()
			if err != nil || value != tc.want {
				t.Fatalf("comparison = %v, %v; want %v", value, err, tc.want)
			}
		})
	}
}

func TestCompareValuesPropagatesSingleErrorOperand(t *testing.T) {
	for _, pair := range [][2]Variant{
		{ErrorValue(5), Long(5)},
		{Long(5), ErrorValue(5)},
		{ErrorValue(5), Null()},
		{Null(), ErrorValue(5)},
	} {
		got, err := CompareValues(pair[0], pair[1], CompareEqual, CompareBinary)
		if err != nil {
			t.Errorf("CompareValues(%v, %v) error = %v", pair[0].Kind(), pair[1].Kind(), err)
			continue
		}
		if code, codeErr := got.ErrorCode(); got.Kind() != ErrorKind || codeErr != nil || code != 5 {
			t.Errorf("CompareValues(%v, %v) = %v, want propagated Error(5)", pair[0].Kind(), pair[1].Kind(), got.Kind())
		}
	}
}

func TestCompareValuesImplementationDefinedErrorCodeIsNotOrdered(t *testing.T) {
	for _, code := range []int32{-1, 65536} {
		if _, err := CompareValues(ErrorValue(code), ErrorValue(5), CompareEqual, CompareBinary); !errors.Is(err, ErrTypeMismatch) {
			t.Errorf("comparison with implementation-defined error code %d = %v, want deterministic unsupported result", code, err)
		}
	}
}
