package runtime

import (
	"math"
	"testing"
	"time"
)

func TestDateFromOADateEpochAndPositiveValues(t *testing.T) {
	cases := []struct {
		serial float64
		want   time.Time
	}{
		{0, time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)},
		{1, time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC)},
		{0.5, time.Date(1899, 12, 30, 12, 0, 0, 0, time.UTC)},
		{2.25, time.Date(1900, 1, 1, 6, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		got, err := DateFromOADate(tc.serial)
		if err != nil {
			t.Fatalf("DateFromOADate(%v): %v", tc.serial, err)
		}
		actual, _ := got.Time()
		if !actual.Equal(tc.want) {
			t.Errorf("DateFromOADate(%v) = %s, want %s", tc.serial, actual, tc.want)
		}
	}
}

func TestDateFromOADateNegativeFractionSemantics(t *testing.T) {
	cases := []struct {
		serial float64
		want   time.Time
	}{
		{-0.5, time.Date(1899, 12, 30, 12, 0, 0, 0, time.UTC)},
		{-1.25, time.Date(1899, 12, 29, 6, 0, 0, 0, time.UTC)},
		{-1.75, time.Date(1899, 12, 29, 18, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		got, err := DateFromOADate(tc.serial)
		if err != nil {
			t.Fatalf("DateFromOADate(%v): %v", tc.serial, err)
		}
		actual, _ := got.Time()
		if !actual.Equal(tc.want) {
			t.Errorf("DateFromOADate(%v) = %s, want %s", tc.serial, actual, tc.want)
		}
	}
}

func TestDateToOADateRoundTrip(t *testing.T) {
	cases := []struct {
		serial float64
	}{
		{0}, {1}, {0.5}, {2.25}, {-1.25}, {-1.75}, {45000.123456},
	}
	for _, tc := range cases {
		date, err := DateFromOADate(tc.serial)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DateToOADate(date)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(got-tc.serial) > 1.0/86400000 {
			t.Errorf("round trip %v -> %.12f", tc.serial, got)
		}
	}
}

func TestCDateExplicitConversions(t *testing.T) {
	for _, tc := range []struct {
		input Variant
		want  time.Time
	}{
		{Long(0), time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)},
		{Double(0.5), time.Date(1899, 12, 30, 12, 0, 0, 0, time.UTC)},
		{String("2024-02-29"), time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)},
		{String("2024-02-29 13:45:12"), time.Date(2024, 2, 29, 13, 45, 12, 0, time.UTC)},
		{String("1/1/1900"), time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)},
	} {
		got, err := CDate(tc.input)
		if err != nil {
			t.Fatalf("CDate(%s): %v", tc.input.Kind(), err)
		}
		actual, _ := got.Time()
		if !actual.Equal(tc.want) {
			t.Errorf("CDate(%s) = %s, want %s", tc.input.Kind(), actual, tc.want)
		}
	}
}

func TestCDateRejectsAmbiguousAndInvalidText(t *testing.T) {
	for _, input := range []string{"02/03/2024", "2023-02-29", "not a date"} {
		if _, err := CDate(String(input)); err == nil {
			t.Errorf("CDate(%q) unexpectedly succeeded", input)
		}
	}
}

func TestDateConversionSpecialValuesAndOverflow(t *testing.T) {
	for _, tc := range []struct {
		value  Variant
		number int
	}{{Null(), ErrNumberInvalidUseNull}, {Nothing(), ErrNumberObjectNotSet}, {ErrorValue(5), ErrNumberTypeMismatch}} {
		if _, err := CDate(tc.value); err == nil {
			t.Errorf("CDate(%s) unexpectedly succeeded", tc.value.Kind())
		}
	}
	for _, serial := range []float64{math.NaN(), math.Inf(1), oaMinSerial - 1, oaMaxSerial + 1} {
		if _, err := DateFromOADate(serial); err == nil {
			t.Errorf("DateFromOADate(%v) unexpectedly succeeded", serial)
		}
	}
}

func TestDateToOADateUsesCivilTimeNotTimezoneConversion(t *testing.T) {
	local := time.Date(2024, 1, 2, 3, 4, 5, 0, time.FixedZone("offset", 8*3600))
	got, err := DateToOADate(Date(local))
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := DateFromOADate(got)
	if err != nil {
		t.Fatal(err)
	}
	actual, _ := roundTrip.Time()
	if actual.Hour() != 3 || actual.Minute() != 4 || actual.Day() != 2 {
		t.Fatalf("civil time changed during conversion: %s", actual)
	}
}

func TestDateFromOADateCivilRangeBoundaries(t *testing.T) {
	minimum := time.Date(100, 1, 1, 0, 0, 0, 0, time.UTC)
	maximum := time.Date(9999, 12, 31, 23, 59, 59, 999000000, time.UTC)
	cases := []struct {
		name   string
		serial float64
		want   time.Time
	}{
		{name: "minimum civil date", serial: -657434, want: minimum},
		// The lower OA limit is open: the closest representable value above
		// -657435 rounds to the first supported civil millisecond.
		{name: "just above lower OA limit", serial: math.Nextafter(-657435, math.Inf(1)), want: minimum},
		{name: "last supported millisecond", serial: 2958465 + 86399999.0/86400000, want: maximum},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DateFromOADate(tc.serial)
			if err != nil {
				t.Fatalf("DateFromOADate(%.17g): %v", tc.serial, err)
			}
			actual, _ := got.Time()
			if !actual.Equal(tc.want) {
				t.Fatalf("DateFromOADate(%.17g) = %s, want %s", tc.serial, actual, tc.want)
			}
		})
	}

	for _, serial := range []float64{-657435, math.Nextafter(2958466, math.Inf(1))} {
		if _, err := DateFromOADate(serial); err == nil {
			t.Errorf("DateFromOADate(%.17g) unexpectedly accepted an out-of-range value", serial)
		}
	}

	encoded, err := DateToOADate(Date(minimum))
	if err != nil {
		t.Fatal(err)
	}
	if encoded != -657434 {
		t.Fatalf("DateToOADate(minimum) = %.17g, want -657434", encoded)
	}
}
