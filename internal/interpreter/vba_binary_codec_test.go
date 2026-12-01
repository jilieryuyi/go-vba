package interpreter

import (
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestVBAFileScalarCodecRoundTripsFixedWidthTypes(t *testing.T) {
	date := runtime.Date(time.Date(2024, time.March, 14, 15, 9, 26, 0, time.UTC))
	tests := []struct {
		name  string
		value runtime.Variant
	}{
		{"Byte", runtime.Byte(0xFE)},
		{"Boolean", runtime.Boolean(true)},
		{"Integer", runtime.Integer(-1234)},
		{"Long", runtime.Long(-1234567)},
		{"LongLong", runtime.LongLong(-1234567890123)},
		{"Single", runtime.Single(1.25)},
		{"Double", runtime.Double(-math.Pi)},
		{"Currency", runtime.Currency(-123456)},
		{"Date", date},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := encodeVBAFileValue(test.value)
			if err != nil {
				t.Fatal(err)
			}
			decoded, consumed, err := decodeVBAFileValue(test.value.Kind(), encoded)
			if err != nil {
				t.Fatal(err)
			}
			if consumed != len(encoded) {
				t.Fatalf("consumed %d bytes, encoded %d", consumed, len(encoded))
			}
			reencoded, err := encodeVBAFileValue(decoded)
			if err != nil || !bytes.Equal(reencoded, encoded) {
				t.Fatalf("round trip = %x, %v; want %x", reencoded, err, encoded)
			}
		})
	}
}

func TestVBAFileScalarCodecRejectsUnsupportedAndShortValues(t *testing.T) {
	if _, err := encodeVBAFileValue(runtime.String("not a fixed-width value")); err == nil {
		t.Fatal("expected variable-length string rejection")
	}
	if _, _, err := decodeVBAFileValue(runtime.LongKind, []byte{1, 2}); err == nil {
		t.Fatal("expected short buffer error")
	}
}
