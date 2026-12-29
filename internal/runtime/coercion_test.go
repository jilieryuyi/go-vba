package runtime

import (
	"errors"
	"math"
	"math/big"
	"testing"
)

func TestConvertSpecialValues(t *testing.T) {
	if got, err := Convert(Empty(), LongKind); err != nil {
		t.Fatal(err)
	} else if n, _ := got.Int64(); n != 0 {
		t.Fatalf("Empty to Long = %d, want 0", n)
	}
	if got, err := Convert(Empty(), StringKind); err != nil {
		t.Fatal(err)
	} else if s, _ := got.Text(); s != "" {
		t.Fatalf("Empty to String = %q, want empty", s)
	}
	for _, tc := range []struct {
		value  Variant
		number int
	}{{Null(), ErrNumberInvalidUseNull}, {Nothing(), ErrNumberObjectNotSet}, {ErrorValue(2042), ErrNumberTypeMismatch}} {
		_, err := Convert(tc.value, LongKind)
		var runtimeErr *RuntimeError
		if !errors.As(err, &runtimeErr) || runtimeErr.Number != tc.number {
			t.Fatalf("Convert(%s) error = %#v, want VBA error %d", tc.value.Kind(), err, tc.number)
		}
	}
}

func TestConvertBooleanUsesVBAIntegerConvention(t *testing.T) {
	for _, tc := range []struct {
		value Variant
		want  bool
	}{{Long(0), false}, {Long(1), true}, {Long(-1), true}, {Empty(), false}, {String("True"), true}, {String("false"), false}} {
		got, err := Convert(tc.value, BooleanKind)
		if err != nil {
			t.Fatalf("Convert(%s): %v", tc.value.Kind(), err)
		}
		actual, _ := got.Bool()
		if actual != tc.want {
			t.Fatalf("Convert(%s) = %v, want %v", tc.value.Kind(), actual, tc.want)
		}
	}
}

func TestConvertNumericRoundingAndOverflow(t *testing.T) {
	for _, tc := range []struct {
		input float64
		want  int64
	}{{2.5, 2}, {3.5, 4}, {-2.5, -2}, {-3.5, -4}} {
		got, err := Convert(Double(tc.input), LongKind)
		if err != nil {
			t.Fatal(err)
		}
		actual, _ := got.Int64()
		if actual != tc.want {
			t.Fatalf("round(%v) = %d, want %d", tc.input, actual, tc.want)
		}
	}
	if _, err := Convert(Double(math.MaxFloat64), IntegerKind); err == nil {
		t.Fatal("expected integer overflow")
	}
	if _, err := Convert(Double(math.NaN()), LongKind); err == nil {
		t.Fatal("expected NaN conversion failure")
	}
}

func TestConvertStringAndCurrency(t *testing.T) {
	if got, err := Convert(Boolean(true), StringKind); err != nil {
		t.Fatal(err)
	} else if s, _ := got.Text(); s != "True" {
		t.Fatalf("Boolean string = %q", s)
	}
	if got, err := Convert(Currency(123456), StringKind); err != nil {
		t.Fatal(err)
	} else if s, _ := got.Text(); s != "12.3456" {
		t.Fatalf("Currency string = %q", s)
	}
	if got, err := Convert(String("12.34565"), CurrencyKind); err != nil {
		t.Fatal(err)
	} else if n, _ := got.Int64(); n != 123456 {
		t.Fatalf("Currency rounding scaled = %d, want 123456", n)
	}
}

func TestConvertDecimalPreservesExactText(t *testing.T) {
	got, err := Convert(String("123456789.125"), DecimalKind)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := got.DecimalValue()
	if r.RatString() != "987654313/8" {
		t.Fatalf("Decimal = %s", r.RatString())
	}
}

func TestConvertUsesExactRationalForIntegerBoundaries(t *testing.T) {
	got, err := Convert(String("9223372036854775807"), LongLongKind)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Int64(); n != int64(^uint64(0)>>1) {
		t.Fatalf("LongLong max = %d", n)
	}
	if _, err := Convert(String("9223372036854775808"), LongLongKind); err == nil {
		t.Fatal("expected LongLong overflow")
	}
	if got, err := Convert(String("2.5"), IntegerKind); err != nil {
		t.Fatal(err)
	} else if n, _ := got.Int64(); n != 2 {
		t.Fatalf("2.5 converted to Integer = %d, want 2", n)
	}
}

func TestConvertCurrencyRangeAndTiesToEven(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int64
	}{{"0.00005", 0}, {"0.00015", 2}, {"-0.00005", 0}, {"-0.00015", -2}} {
		got, err := Convert(String(tc.input), CurrencyKind)
		if err != nil {
			t.Fatalf("Convert(%q): %v", tc.input, err)
		}
		if n, _ := got.Int64(); n != tc.want {
			t.Fatalf("Currency(%s) scaled = %d, want %d", tc.input, n, tc.want)
		}
	}
	if _, err := Convert(String("999999999999999.9999"), CurrencyKind); err == nil {
		t.Fatal("expected Currency overflow")
	}
}

func TestConvertOverflowUsesVBAErrorNumber(t *testing.T) {
	_, err := Convert(Double(math.MaxFloat64), IntegerKind)
	var runtimeErr *RuntimeError
	if !errors.As(err, &runtimeErr) {
		t.Fatalf("expected RuntimeError, got %v", err)
	}
	if runtimeErr.Number != ErrNumberOverflow {
		t.Fatalf("overflow number = %d, want %d", runtimeErr.Number, ErrNumberOverflow)
	}
	if _, err := Convert(Double(math.NaN()), BooleanKind); err == nil {
		t.Fatal("expected NaN Boolean conversion failure")
	}
}

func TestNamedConversionEntryPoints(t *testing.T) {
	cases := []struct {
		name string
		fn   func(Variant) (Variant, error)
		kind Kind
	}{
		{"CBool", CBool, BooleanKind},
		{"CByte", CByte, ByteKind},
		{"CInt", CInt, IntegerKind},
		{"CLng", CLng, LongKind},
		{"CLngLng", CLngLng, LongLongKind},
		{"CLngPtr", CLngPtr, LongPtrKind},
		{"CSng", CSng, SingleKind},
		{"CDbl", CDbl, DoubleKind},
		{"CCur", CCur, CurrencyKind},
		{"CDec", CDec, DecimalKind},
		{"CStr", CStr, StringKind},
	}
	for _, tc := range cases {
		got, err := tc.fn(Long(1))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got.Kind() != tc.kind {
			t.Errorf("%s returned %s, want %s", tc.name, got.Kind(), tc.kind)
		}
	}
}

func TestMapErrorClassifiesCommonVBARuntimeFailures(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"division", ErrDivisionByZero, ErrNumberDivisionByZero},
		{"overflow", ErrOverflow, ErrNumberOverflow},
		{"type mismatch", ErrTypeMismatch, ErrNumberTypeMismatch},
		{"object not set", ErrObjectNotSet, ErrNumberObjectNotSet},
		{"invalid use of null", ErrInvalidUseNull, ErrNumberInvalidUseNull},
		{"unknown", errors.New("host failure"), ErrNumberApplicationDefined},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MapError(tc.err)
			if got == nil || got.Number != tc.want {
				t.Fatalf("MapError(%v) = %#v, want number %d", tc.err, got, tc.want)
			}
			if got.Cause == nil {
				t.Fatal("mapped error must retain original cause")
			}
		})
	}
}

func TestHostErrorPreservesExplicitVBAMetadata(t *testing.T) {
	cause := errors.New("underlying storage failure")
	got := MapError(NewHostError(4321, "workbook is read-only", "Office.Workbook.Save", "office.chm", 17, cause))
	if got.Number != 4321 || got.Description != "workbook is read-only" || got.Source != "Office.Workbook.Save" || got.HelpFile != "office.chm" || got.HelpContext != 17 {
		t.Fatalf("host metadata not preserved: %+v", got)
	}
	if !errors.Is(got, cause) {
		t.Fatal("host cause is not reachable through errors.Is")
	}
}

func TestHostErrorCanDelegateClassificationToRuntime(t *testing.T) {
	got := MapError(NewHostError(0, "", "Office.Range.Value", "", 0, ErrObjectNotSet))
	if got.Number != ErrNumberObjectNotSet || got.Description != "Object variable or With block variable not set" {
		t.Fatalf("classified host error = %+v", got)
	}
}

func TestErrorDefinitionLookup(t *testing.T) {
	definition, ok := ErrorDefinitionFor(ErrNumberDivisionByZero)
	if !ok || definition.Name != "DivisionByZero" || definition.Description != "Division by zero" {
		t.Fatalf("division-by-zero definition = %+v, found=%v", definition, ok)
	}
	if _, ok := ErrorDefinitionFor(987654); ok {
		t.Fatal("unknown error number unexpectedly found")
	}
}


func TestConvertDateToStringAndNumeric(t *testing.T) {
	date, err := DateFromOADate(45292.5)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Convert(date, StringKind); err != nil {
		t.Fatal(err)
	} else if value, _ := got.Text(); value != "2024-01-01 12:00:00" {
		t.Fatalf("Date to String = %q, want 2024-01-01 12:00:00", value)
	}
	if got, err := Convert(date, DoubleKind); err != nil {
		t.Fatal(err)
	} else if value, _ := got.Float64(); value != 45292.5 {
		t.Fatalf("Date to Double = %v, want 45292.5", value)
	}
	if got, err := Convert(date, LongKind); err != nil {
		t.Fatal(err)
	} else if value, _ := got.Int64(); value != 45292 {
		t.Fatalf("Date to Long = %d, want ties-to-even 45292", value)
	}
	if got, err := Convert(date, CurrencyKind); err != nil {
		t.Fatal(err)
	} else if value, _ := got.Int64(); value != 452925000 {
		t.Fatalf("Date to Currency scaled = %d, want 452925000", value)
	}
}


func TestStringCoercionRejectsUnpairedUTF16Surrogates(t *testing.T) {
	invalid := StringFromUTF16([]uint16{'1', 0xD800})
	for _, tc := range []struct {
		name   string
		target Kind
	}{
		{name: "Boolean", target: BooleanKind},
		{name: "Double", target: DoubleKind},
		{name: "Date", target: DateKind},
		{name: "Decimal", target: DecimalKind},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Convert(invalid, tc.target); err == nil {
				t.Fatalf("Convert(invalid UTF-16, %v) unexpectedly succeeded", tc.target)
			}
		})
	}
}

func TestStringCoercionAcceptsValidSupplementaryUTF16(t *testing.T) {
	value := StringFromUTF16([]uint16{'1', 0xD83D, 0xDE00})
	if _, err := Convert(value, DoubleKind); err == nil {
		t.Fatal("numeric conversion should reject a valid but non-numeric supplementary character")
	}
	boolean, err := Convert(StringFromUTF16([]uint16{'T', 'r', 'u', 'e'}), BooleanKind)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := boolean.Bool()
	if !got {
		t.Fatal("Boolean conversion of valid UTF-16 True should be true")
	}
}


func TestLetCoerceNumericUsesMSVBAL30AssignmentMatrix(t *testing.T) {
	fixed, err := Decimal(big.NewRat(24689, 20000))
	if err != nil { t.Fatal(err) }
	tests := []struct {
		name string
		value Variant
		target Kind
		want int64
	}{
		{"integral to Long", Long(12), LongKind, 12},
		{"integral to Double", Long(12), DoubleKind, 12},
		{"floating to integral ties even down", Double(2.5), LongKind, 2},
		{"floating to integral ties even up", Double(3.5), LongKind, 4},
		{"fixed to integral ties even", Currency(25000), LongKind, 2},
		{"fixed Decimal to Currency ties even", fixed, CurrencyKind, 12344},
		{"integral to Currency", Long(12), CurrencyKind, 120000},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := LetCoerceNumeric(tc.value, tc.target)
			if err != nil {
				t.Fatalf("LetCoerceNumeric() error = %v", err)
			}
			switch tc.target {
			case DoubleKind:
				value, err := got.Float64()
				if err != nil || value != float64(tc.want) {
					t.Fatalf("result = %v, %v; want %d", value, err, tc.want)
				}
			case CurrencyKind:
				value, err := got.Int64()
				if err != nil || value != tc.want {
					t.Fatalf("Currency scaled result = %d, %v; want %d", value, err, tc.want)
				}
			default:
				value, err := got.Int64()
				if err != nil || value != tc.want {
					t.Fatalf("integral result = %d, %v; want %d", value, err, tc.want)
				}
			}
		})
	}
}

func TestLetCoerceNumericChecksSourceMagnitudeBeforeRounding(t *testing.T) {
	decimalMax, ok := new(big.Int).SetString("79228162514264337593543950335", 10)
	if !ok { t.Fatal("invalid Decimal maximum fixture") }
	currencyAbove := new(big.Rat).Add(big.NewRat(math.MaxInt64, 10000), big.NewRat(1, 100000))
	currencyValue, err := Decimal(currencyAbove)
	if err != nil { t.Fatalf("construct Currency overflow fixture: %v", err) }
	decimalLimitFloat, _ := new(big.Rat).SetInt(decimalMax).Float64()
	decimalAbove := Double(math.Nextafter(decimalLimitFloat, math.Inf(1)))

	cases := []struct {
		name string
		value Variant
		target Kind
	}{
		{"Integer upper bound before rounding", Double(32767.4), IntegerKind},
		{"Integer lower bound before rounding", Double(-32768.4), IntegerKind},
		{"Byte lower bound before rounding", Double(-0.1), ByteKind},
		{"Long upper bound before rounding", Double(2147483647.1), LongKind},
		{"Currency upper bound before rounding", currencyValue, CurrencyKind},
		{"Decimal upper bound before rounding", decimalAbove, DecimalKind},
		{"Single magnitude before rounding", Double(math.Nextafter(float64(math.MaxFloat32), math.Inf(1))), SingleKind},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := LetCoerceNumeric(tc.value, tc.target); !errors.Is(err, ErrOverflow) {
				t.Fatalf("LetCoerceNumeric(%v -> %v) error = %v, want Overflow", tc.value.Kind(), tc.target, err)
			}
		})
	}
}

func TestLetCoerceNumericSingleRoundsFromExactDecimal(t *testing.T) {
	// This value is just above the midpoint between 1.0 and the next Single.
	// Converting through Float64 first rounds it to the exact midpoint, then
	// incorrectly rounds the tie down to 1.0. Direct rational-to-Single
	// conversion must round the original Decimal upward.
	midpoint := new(big.Rat).Add(big.NewRat(1, 1), big.NewRat(1, 1<<24))
	justAbove := new(big.Rat).Add(new(big.Rat).Set(midpoint), big.NewRat(1, 1<<54))
	value, err := Decimal(justAbove)
	if err != nil { t.Fatal(err) }

	got, err := LetCoerceNumeric(value, SingleKind)
	if err != nil { t.Fatal(err) }
	actual, err := got.Float64()
	if err != nil { t.Fatal(err) }
	want := float64(math.Nextafter32(1, 2))
	if actual != want {
		t.Fatalf("Single rounded value = %.10g, want next Single %.10g", actual, want)
	}

	tie, err := Decimal(midpoint)
	if err != nil { t.Fatal(err) }
	tied, err := LetCoerceNumeric(tie, SingleKind)
	if err != nil { t.Fatal(err) }
	if actual, _ := tied.Float64(); actual != 1 {
		t.Fatalf("exact Single midpoint = %.10g, want ties-to-even 1", actual)
	}
}

func TestLetCoerceNumericAcceptsDestinationEndpointsAndSingleUnderflow(t *testing.T) {
	for _, tc := range []struct {
		name string
		value Variant
		target Kind
		want int64
	}{
		{"Integer minimum", Long(math.MinInt16), IntegerKind, math.MinInt16},
		{"Integer maximum", Long(math.MaxInt16), IntegerKind, math.MaxInt16},
		{"Byte maximum", Long(math.MaxUint8), ByteKind, math.MaxUint8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := LetCoerceNumeric(tc.value, tc.target)
			if err != nil { t.Fatal(err) }
			if tc.target == ByteKind {
				if n, err := got.Uint64(); err != nil || n != uint64(tc.want) {
					t.Fatalf("result = %d, %v; want %d", n, err, tc.want)
				}
				return
			}
			if n, err := got.Int64(); err != nil || n != tc.want {
				t.Fatalf("result = %d, %v; want %d", n, err, tc.want)
			}
		})
	}
	got, err := LetCoerceNumeric(Double(math.SmallestNonzeroFloat64), SingleKind)
	if err != nil { t.Fatalf("finite Single underflow must round to zero: %v", err) }
	if value, err := got.Float64(); err != nil || value != 0 {
		t.Fatalf("Single underflow result = %v, %v; want zero", value, err)
	}
}

func TestLetCoerceNumericCoversEveryMSVBALNumericTypePair(t *testing.T) {
	decimal, err := Decimal(big.NewRat(49, 4))
	if err != nil { t.Fatal(err) }
	sources := []struct {
		name string
		value Variant
	}{
		{"Byte", Byte(12)},
		{"Integer", Integer(12)},
		{"Long", Long(12)},
		{"LongLong", LongLong(12)},
		{"Single", Single(12.25)},
		{"Double", Double(12.25)},
		{"Currency", Currency(122500)},
		{"Decimal", decimal},
	}
	targets := []Kind{
		ByteKind, IntegerKind, LongKind, LongLongKind,
		SingleKind, DoubleKind, CurrencyKind, DecimalKind,
	}
	for _, source := range sources {
		for _, target := range targets {
			t.Run(source.name+"To"+target.String(), func(t *testing.T) {
				got, err := LetCoerceNumeric(source.value, target)
				if err != nil {
					t.Fatalf("LetCoerceNumeric(%s -> %s): %v", source.name, target, err)
				}
				if got.Kind() != target {
					t.Fatalf("result kind = %s, want %s", got.Kind(), target)
				}
			})
		}
	}
}

func TestLetCoerceNumericRejectsNonFiniteValuesIncludingSameType(t *testing.T) {
	for _, value := range []Variant{Double(math.NaN()), Double(math.Inf(1)), Double(math.Inf(-1)), Single(float32(math.NaN()))} {
		if _, err := LetCoerceNumeric(value, value.Kind()); !errors.Is(err, ErrOverflow) {
			t.Errorf("LetCoerceNumeric(%v, same kind) error = %v, want Overflow", value.Kind(), err)
		}
	}
}

func TestLetCoerceNumericRejectsNonNumericSourceAndTarget(t *testing.T) {
	for _, value := range []Variant{String("12"), Boolean(true), Empty(), DateFromOADateMustForTest(t, 1)} {
		if _, err := LetCoerceNumeric(value, LongKind); !errors.Is(err, ErrTypeMismatch) {
			t.Errorf("source %v error = %v, want Type mismatch", value.Kind(), err)
		}
	}
	if _, err := LetCoerceNumeric(Long(1), StringKind); !errors.Is(err, ErrTypeMismatch) {
		t.Errorf("string target error = %v, want Type mismatch", err)
	}
}

func DateFromOADateMustForTest(t *testing.T, value float64) Variant {
	t.Helper()
	result, err := DateFromOADate(value)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
