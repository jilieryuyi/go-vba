package runtime

import (
	"errors"
	"testing"
)

func TestVariantArithmeticBasic(t *testing.T) {
	tests := []struct {
		name  string
		fn    func(Variant, Variant) (Variant, error)
		left  Variant
		right Variant
		want  float64
	}{
		{"add", Add, Long(7), Long(5), 12},
		{"sub", Sub, Long(7), Long(5), 2},
		{"mul", Mul, Long(7), Long(5), 35},
		{"div", Div, Long(7), Long(2), 3.5},
		{"idiv", IDiv, Long(7), Long(2), 3},
		{"mod", Mod, Long(7), Long(4), 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.fn(tc.left, tc.right)
			if err != nil {
				t.Fatal(err)
			}
			n, err := numericFloat64(got)
			if err != nil || n != tc.want {
				t.Fatalf("got %v (%v), want %v", n, err, tc.want)
			}
		})
	}
}

func TestVariantArithmeticSpecialPropagation(t *testing.T) {
	got, err := Add(Null(), Long(1))
	if err != nil || got.Kind() != NullKind {
		t.Fatalf("Null propagation: %v %v", got.Kind(), err)
	}
	marker := ErrorValue(2042)
	got, err = Mul(Long(3), marker)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := got.ErrorCode()
	if got.Kind() != ErrorKind || code != 2042 {
		t.Fatalf("Error propagation lost code: %v %d", got.Kind(), code)
	}
	_, err = Add(Nothing(), Long(1))
	var runtimeErr *RuntimeError
	if !errors.As(err, &runtimeErr) || runtimeErr.Number != ErrNumberObjectNotSet {
		t.Fatalf("Nothing error = %v", err)
	}
}

func TestVariantArithmeticErrors(t *testing.T) {
	for _, fn := range []func(Variant, Variant) (Variant, error){Div, IDiv, Mod} {
		_, err := fn(Long(1), Long(0))
		var runtimeErr *RuntimeError
		if !errors.As(err, &runtimeErr) || runtimeErr.Number != ErrNumberDivisionByZero {
			t.Fatalf("division error = %v", err)
		}
	}
	if _, err := Add(String("abc"), Long(1)); err == nil {
		t.Fatal("expected type mismatch")
	}
}

func TestVariantConcat(t *testing.T) {
	got, err := Concat(String("value="), Long(42))
	if err != nil {
		t.Fatal(err)
	}
	text, _ := got.Text()
	if text != "value=42" {
		t.Fatalf("Concat = %q", text)
	}
	got, err = Concat(Empty(), String("x"))
	if err != nil {
		t.Fatal(err)
	}
	text, _ = got.Text()
	if text != "x" {
		t.Fatalf("Empty concat = %q", text)
	}
}

func TestDecimalArithmeticKeepsDecimalSubtype(t *testing.T) {
	a, err := Decimal(decimalRat(t, "1.25"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Decimal(decimalRat(t, "2.5"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Add(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind() != DecimalKind {
		t.Fatalf("kind = %s", got.Kind())
	}
	value, _ := got.DecimalValue()
	if value.Cmp(decimalRat(t, "3.75")) != 0 {
		t.Fatalf("sum = %s", value.RatString())
	}
}


func TestConcatPreservesExactUTF16Payload(t *testing.T) {
	left := StringFromUTF16([]uint16{'A', 0xD800})
	right := StringFromUTF16([]uint16{0xDC00, 'B'})
	got, err := Concat(left, right)
	if err != nil {
		t.Fatal(err)
	}
	units, err := got.TextUTF16()
	if err != nil {
		t.Fatal(err)
	}
	want := []uint16{'A', 0xD800, 0xDC00, 'B'}
	if len(units) != len(want) {
		t.Fatalf("Concat units=%#v want %#v", units, want)
	}
	for i := range want {
		if units[i] != want[i] {
			t.Fatalf("Concat units=%#v want %#v", units, want)
		}
	}
}

func TestConcatPreservesEmbeddedNUL(t *testing.T) {
	got, err := Concat(StringFromUTF16([]uint16{'A', 0}), StringFromUTF16([]uint16{0, 'B'}))
	if err != nil {
		t.Fatal(err)
	}
	units, err := got.TextUTF16()
	if err != nil {
		t.Fatal(err)
	}
	want := []uint16{'A', 0, 0, 'B'}
	if len(units) != len(want) {
		t.Fatalf("Concat units=%#v want %#v", units, want)
	}
	for i := range want {
		if units[i] != want[i] {
			t.Fatalf("Concat units=%#v want %#v", units, want)
		}
	}
}
