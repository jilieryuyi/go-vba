package runtime

import (
	"math/big"
	"testing"
)

func decimalRat(t *testing.T, text string) *big.Rat {
	t.Helper()
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("invalid test decimal %q", text)
	}
	return value
}

func TestDecimal96BitMaximumAndOverflow(t *testing.T) {
	maximum := decimalRat(t, "79228162514264337593543950335")
	value, err := Decimal(maximum)
	if err != nil {
		t.Fatalf("maximum Decimal rejected: %v", err)
	}
	actual, err := value.DecimalValue()
	if err != nil || actual.Cmp(maximum) != 0 {
		t.Fatalf("maximum Decimal = %v, %v", actual, err)
	}
	if _, err := Decimal(decimalRat(t, "79228162514264337593543950336")); err == nil {
		t.Fatal("value above 96-bit coefficient limit unexpectedly accepted")
	}
	if _, err := Decimal(decimalRat(t, "-79228162514264337593543950336")); err == nil {
		t.Fatal("negative value below 96-bit coefficient limit unexpectedly accepted")
	}
}

func TestDecimalScale28AndTiesToEven(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"0.1234567890123456789012345678", "617283945061728394506172839/5000000000000000000000000000"},
		{"0.00000000000000000000000000005", "0"},
		{"0.00000000000000000000000000015", "1/5000000000000000000000000000"},
		{"-0.00000000000000000000000000015", "-1/5000000000000000000000000000"},
	}
	for _, tc := range cases {
		got, err := Decimal(decimalRat(t, tc.input))
		if err != nil {
			t.Fatalf("Decimal(%s): %v", tc.input, err)
		}
		actual, _ := got.DecimalValue()
		want := decimalRat(t, tc.want)
		if actual.Cmp(want) != 0 {
			t.Errorf("Decimal(%s) = %s, want %s", tc.input, actual.RatString(), want.RatString())
		}
	}
}

func TestDecimalReducesScaleToFitCoefficient(t *testing.T) {
	input := decimalRat(t, "12345678901234567890123456789.123456")
	got, err := Decimal(input)
	if err != nil {
		t.Fatal(err)
	}
	actual, _ := got.DecimalValue()
	if actual.Cmp(decimalRat(t, "12345678901234567890123456789")) != 0 {
		t.Fatalf("large Decimal rounded unexpectedly: %s", actual.RatString())
	}
}

func TestCDecAppliesDecimalEnvelope(t *testing.T) {
	got, err := CDec(String("79228162514264337593543950335"))
	if err != nil {
		t.Fatal(err)
	}
	actual, _ := got.DecimalValue()
	if actual.Cmp(decimalRat(t, "79228162514264337593543950335")) != 0 {
		t.Fatalf("CDec returned %s", actual.RatString())
	}
	if _, err := CDec(String("79228162514264337593543950336")); err == nil {
		t.Fatal("CDec should overflow above Decimal maximum")
	}
}
