package interpreter

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"strings"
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
		{"Long", runtime.Long(int32(-1234567))},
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

func TestVBAFileCurrencyCodecPreservesInt64Boundaries(t *testing.T) {
	for _, test := range []struct {
		name  string
		value int64
	}{
		{"minimum", math.MinInt64},
		{"minimum plus one", math.MinInt64 + 1},
		{"minus one", -1},
		{"zero", 0},
		{"maximum minus one", math.MaxInt64 - 1},
		{"maximum", math.MaxInt64},
	} {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := encodeVBAFileValue(runtime.Currency(test.value))
			if err != nil {
				t.Fatal(err)
			}
			if got := binary.LittleEndian.Uint64(encoded); got != uint64(test.value) {
				t.Fatalf("encoded Currency bits = 0x%016x, want 0x%016x", got, uint64(test.value))
			}
			decoded, consumed, err := decodeVBAFileValue(runtime.CurrencyKind, encoded)
			if err != nil {
				t.Fatal(err)
			}
			if consumed != 8 {
				t.Fatalf("consumed %d bytes, want 8", consumed)
			}
			got, err := decoded.Int64()
			if err != nil || got != test.value {
				t.Fatalf("decoded Currency = %d, err = %v; want %d", got, err, test.value)
			}
		})
	}
}

func TestVBAFileDateCodecPreservesOADateRangeBoundaries(t *testing.T) {
	dates := []struct {
		name string
		date time.Time
	}{
		{"minimum supported date", time.Date(100, time.January, 1, 0, 0, 0, 0, time.UTC)},
		{"pre-epoch fractional date", time.Date(1899, time.December, 29, 12, 34, 56, 789000000, time.UTC)},
		{"OLE epoch", time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)},
		{"post-epoch fractional date", time.Date(1899, time.December, 30, 12, 34, 56, 789000000, time.UTC)},
		{"maximum supported date", time.Date(9999, time.December, 31, 23, 59, 59, 999000000, time.UTC)},
	}
	for _, test := range dates {
		t.Run(test.name, func(t *testing.T) {
			value := runtime.Date(test.date)
			serial, err := runtime.DateToOADate(value)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := encodeVBAFileValue(value)
			if err != nil {
				t.Fatal(err)
			}
			if got := math.Float64frombits(binary.LittleEndian.Uint64(encoded)); got != serial {
				t.Fatalf("encoded OLE Automation serial = %.12g, want %.12g", got, serial)
			}
			decoded, consumed, err := decodeVBAFileValue(runtime.DateKind, encoded)
			if err != nil {
				t.Fatal(err)
			}
			if consumed != 8 {
				t.Fatalf("consumed %d bytes, want 8", consumed)
			}
			reencoded, err := encodeVBAFileValue(decoded)
			if err != nil || !bytes.Equal(reencoded, encoded) {
				t.Fatalf("Date round trip = %x, err = %v; want %x", reencoded, err, encoded)
			}
		})
	}
}

func TestVBAFileDateDecoderRejectsInvalidOADateSerials(t *testing.T) {
	tests := []struct {
		name   string
		serial float64
	}{
		{"NaN", math.NaN()},
		{"positive infinity", math.Inf(1)},
		{"negative infinity", math.Inf(-1)},
		{"below supported range", -657436.0},
		{"above supported range", 2958467.0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := make([]byte, 8)
			binary.LittleEndian.PutUint64(data, math.Float64bits(test.serial))
			if _, _, err := decodeVBAFileValue(runtime.DateKind, data); err == nil {
				t.Fatalf("accepted invalid OLE Automation Date serial %v", test.serial)
			}
		})
	}
}

func TestVBAFileFloatingPointCodecPreservesIEEE754SpecialValues(t *testing.T) {
	tests := []struct {
		name  string
		value runtime.Variant
		check func(float64) bool
	}{
		{"Single positive infinity", runtime.Single(float32(math.Inf(1))), func(v float64) bool { return math.IsInf(v, 1) }},
		{"Single negative infinity", runtime.Single(float32(math.Inf(-1))), func(v float64) bool { return math.IsInf(v, -1) }},
		{"Single NaN", runtime.Single(float32(math.NaN())), math.IsNaN},
		{"Single negative zero", runtime.Single(float32(math.Copysign(0, -1))), func(v float64) bool { return v == 0 && math.Signbit(v) }},
		{"Single smallest subnormal", runtime.Single(math.SmallestNonzeroFloat32), func(v float64) bool { return math.Float32bits(float32(v)) == 1 }},
		{"Single maximum finite", runtime.Single(math.MaxFloat32), func(v float64) bool { return math.Float32bits(float32(v)) == math.Float32bits(math.MaxFloat32) }},
		{"Double positive infinity", runtime.Double(math.Inf(1)), func(v float64) bool { return math.IsInf(v, 1) }},
		{"Double negative infinity", runtime.Double(math.Inf(-1)), func(v float64) bool { return math.IsInf(v, -1) }},
		{"Double NaN", runtime.Double(math.NaN()), math.IsNaN},
		{"Double negative zero", runtime.Double(math.Copysign(0, -1)), func(v float64) bool { return v == 0 && math.Signbit(v) }},
		{"Double smallest subnormal", runtime.Double(math.SmallestNonzeroFloat64), func(v float64) bool { return math.Float64bits(v) == 1 }},
		{"Double maximum finite", runtime.Double(math.MaxFloat64), func(v float64) bool { return math.Float64bits(v) == math.Float64bits(math.MaxFloat64) }},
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
				t.Fatalf("consumed %d bytes, want %d", consumed, len(encoded))
			}
			got, err := decoded.Float64()
			if err != nil {
				t.Fatal(err)
			}
			if !test.check(got) {
				t.Fatalf("decoded floating-point value %v does not satisfy its IEEE-754 check", got)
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

func TestVBAFileRandomStringLengthDescriptorBoundary(t *testing.T) {
	maximum := string(bytes.Repeat([]byte("r"), maxVBAFileStringLength))
	encoded, err := encodeVBAFileString(runtime.String(maximum), true)
	if err != nil {
		t.Fatalf("maximum ordinary Random string length rejected: %v", err)
	}
	if got := binary.LittleEndian.Uint16(encoded[:2]); got != uint16(maxVBAFileStringLength) {
		t.Fatalf("maximum Random string descriptor = 0x%04x, want 0x%04x", got, maxVBAFileStringLength)
	}
	if !bytes.Equal(encoded[2:], []byte(maximum)) {
		t.Fatal("maximum Random string payload differs from source")
	}
	decoded, err := decodeVBAFileString(runtime.String(""), encoded, true)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := decoded.Text(); got != maximum {
		t.Fatal("maximum Random string did not round-trip")
	}

	// MS-VBAL recommends an implementation string limit of at most
	// 2^16-10 characters; this implementation consistently enforces it.
	tooLong := maximum + "x"
	if _, err := encodeVBAFileString(runtime.String(tooLong), true); err == nil {
		t.Fatal("expected 65,535-byte Random string to be rejected rather than encoded as the reserved 0xffff sentinel")
	}

	// A one-byte descriptor is malformed, while 0xffff is the protocol's special over-64-KiB marker and 65,527..65,534 exceed this
	// implementation's protocol-safe String limit.
	if _, err := decodeVBAFileString(runtime.String(""), []byte{0xff}, true); err == nil {
		t.Fatal("accepted a truncated Random string length descriptor")
	}
	for _, descriptor := range []uint16{65527, 65534, 0xffff} {
		data := make([]byte, 2)
		binary.LittleEndian.PutUint16(data, descriptor)
		if _, err := decodeVBAFileString(runtime.String(""), data, true); err == nil {
			t.Errorf("accepted unsupported Random string descriptor 0x%04x", descriptor)
		}
	}
	if decoded, err := decodeVBAFileString(runtime.String("stale"), []byte{0, 0}, true); err != nil {
		t.Fatalf("zero-length Random string descriptor rejected: %v", err)
	} else if got, textErr := decoded.Text(); textErr != nil || got != "" {
		t.Errorf("zero-length Random string = %q, %v; want empty string", got, textErr)
	}
}

func TestVBAFileStringLengthLimitAppliesToBinaryAndRandomModes(t *testing.T) {
	maximum := string(bytes.Repeat([]byte("x"), maxVBAFileStringLength))
	for _, random := range []bool{false, true} {
		encoded, err := encodeVBAFileString(runtime.String(maximum), random)
		if err != nil {
			t.Fatalf("mode random=%t rejected maximum string: %v", random, err)
		}
		decoded, err := decodeVBAFileString(runtime.String(maximum), encoded, random)
		if err != nil {
			t.Fatalf("mode random=%t could not decode maximum string: %v", random, err)
		}
		if got, _ := decoded.Text(); got != maximum {
			t.Fatalf("mode random=%t changed maximum string", random)
		}
	}
	tooLong := maximum + "x"
	for _, random := range []bool{false, true} {
		if _, err := encodeVBAFileString(runtime.String(tooLong), random); err == nil {
			t.Fatalf("mode random=%t accepted string beyond implementation limit", random)
		}
	}
	// Binary Get also applies the implementation's String value limit even
	// though the byte count is supplied by the destination variable.
	if _, err := decodeVBAFileString(runtime.String(tooLong), []byte(tooLong), false); err == nil {
		t.Fatal("Binary decoder accepted a destination String beyond the implementation limit")
	}
}

func TestVBAFileBooleanDecoderAcceptsOnlyProtocolValues(t *testing.T) {
	tests := []struct {
		name    string
		data    []byte
		want    bool
		wantErr bool
	}{
		{name: "False", data: []byte{0x00, 0x00}, want: false},
		{name: "True", data: []byte{0xff, 0xff}, want: true},
		{name: "noncanonical low byte", data: []byte{0x01, 0x00}, wantErr: true},
		{name: "noncanonical high byte", data: []byte{0x00, 0xff}, wantErr: true},
		{name: "partial true", data: []byte{0xff, 0x00}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, consumed, err := decodeVBAFileValue(runtime.BooleanKind, test.data)
			if test.wantErr {
				if err == nil {
					t.Fatal("expected noncanonical Boolean representation to be rejected")
				}
				if consumed != 0 {
					t.Fatalf("consumed %d bytes on invalid Boolean, want 0", consumed)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if consumed != 2 {
				t.Fatalf("consumed %d bytes, want 2", consumed)
			}
			if value, _ := got.Bool(); value != test.want {
				t.Fatalf("decoded Boolean = %t, want %t", value, test.want)
			}
		})
	}

	// Exhaustively verify the complete 16-bit input domain: only the two
	// protocol-defined bit patterns represent Boolean values.
	for encoded := 0; encoded <= 0xffff; encoded++ {
		data := []byte{byte(encoded), byte(encoded >> 8)}
		_, consumed, err := decodeVBAFileValue(runtime.BooleanKind, data)
		valid := encoded == 0x0000 || encoded == 0xffff
		if valid {
			if err != nil || consumed != 2 {
				t.Fatalf("canonical Boolean 0x%04x: consumed=%d err=%v", encoded, consumed, err)
			}
		} else if err == nil || consumed != 0 {
			t.Fatalf("noncanonical Boolean 0x%04x accepted: consumed=%d err=%v", encoded, consumed, err)
		}
	}

}

func TestRandomDynamicVariantArrayRoundTrip(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -2, Upper: 10}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	decimal := mustVBAFileTestDecimal(t, "-123.45")
	values := []runtime.Variant{
		runtime.Empty(),
		runtime.Null(),
		runtime.Integer(-1234),
		runtime.Long(42),
		runtime.Single(1.25),
		runtime.Double(-9876.125),
		runtime.Currency(-123456),
		runtime.Date(time.Date(2024, 3, 14, 15, 9, 26, 0, time.UTC)),
		runtime.String("mixed"),
		runtime.ErrorValue(-2146828283),
		runtime.Boolean(true),
		decimal,
		runtime.LongLong(-1 << 40),
	}
	for i, value := range values {
		if err := array.SetElement(i, value); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := encodeVBAFileDynamicArray(array, runtime.EmptyKind)
	if err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint16(encoded[:2]); got != 1 {
		t.Fatalf("rank = %d, want 1", got)
	}
	if got := binary.LittleEndian.Uint32(encoded[2:6]); got != uint32(len(values)) {
		t.Fatalf("element count = %d, want %d", got, len(values))
	}
	if got := int32(binary.LittleEndian.Uint32(encoded[6:10])); got != -2 {
		t.Fatalf("lower bound = %d, want -2", got)
	}
	decoded, err := decodeVBAFileDynamicArray(runtime.Empty(), encoded)
	if err != nil {
		t.Fatal(err)
	}
	gotBounds, err := decoded.ArrayBounds()
	if err != nil || len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("bounds = %+v, err = %v", gotBounds, err)
	}
	got, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(values) {
		t.Fatalf("decoded %d elements, want %d", len(got), len(values))
	}
	for i := range values {
		equal, equalErr := got[i].Equal(values[i])
		if equalErr != nil || !equal {
			t.Errorf("element %d mismatch: equal=%v err=%v", i, equal, equalErr)
		}
	}
}

func TestRandomDynamicVariantArrayRejectsObjectElement(t *testing.T) {
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetElement(0, runtime.ObjectValue(struct{}{})); err != nil {
		t.Fatal(err)
	}
	if _, err := encodeVBAFileDynamicArray(array, runtime.EmptyKind); err == nil {
		t.Fatal("expected object Variant element to be rejected")
	}
}

func TestDynamicArrayDecoderRejectsHugeDescriptorBeforeAllocation(t *testing.T) {
	// A syntactically valid 1-D descriptor can claim billions of elements.
	// The decoder must compare the payload size before allocating the array.
	data := make([]byte, 10)
	binary.LittleEndian.PutUint16(data[:2], 1)
	binary.LittleEndian.PutUint32(data[2:6], math.MaxUint32)
	binary.LittleEndian.PutUint32(data[6:10], 0x80000000)

	if _, err := decodeVBAFileDynamicArray(runtime.Long(0), data); err == nil {
		t.Fatal("expected undersized payload to reject huge dynamic array descriptor")
	}
}

func TestFixedArrayDecoderRejectsTruncatedPayload(t *testing.T) {
	destination, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 1}},
		runtime.Long(0),
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeVBAFileArray(destination, []byte{1, 2, 3, 4}); err == nil {
		t.Fatal("expected truncated second array element to be rejected")
	}
}

func TestVBAFileDecimalDecoderRejectsInvalidMetadata(t *testing.T) {
	valid, err := encodeVBAFileDecimal(mustVBAFileTestDecimal(t, "123"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		mutate func([]byte)
	}{
		{"reserved field", func(data []byte) { data[0] = 1 }},
		{"scale above 28", func(data []byte) { data[2] = 29 }},
		{"invalid sign", func(data []byte) { data[3] = 1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := append([]byte(nil), valid...)
			test.mutate(data)
			if _, err := decodeVBAFileDecimal(data); err == nil {
				t.Fatal("expected invalid Decimal metadata to be rejected")
			}
		})
	}
	for length := 0; length < 16; length++ {
		t.Run(fmt.Sprintf("truncated payload length %d", length), func(t *testing.T) {
			if _, err := decodeVBAFileDecimal(valid[:length]); err == nil {
				t.Fatalf("expected %d-byte Decimal payload to be rejected", length)
			}
		})
	}
	for _, offset := range []int{0, 1} {
		t.Run(fmt.Sprintf("reserved byte %d", offset), func(t *testing.T) {
			data := append([]byte(nil), valid...)
			data[offset] = 0x80
			if _, err := decodeVBAFileDecimal(data); err == nil {
				t.Fatalf("expected non-zero reserved byte %d to be rejected", offset)
			}
		})
	}

	t.Run("all scale byte values", func(t *testing.T) {
		for scale := 0; scale <= 0xff; scale++ {
			data := append([]byte(nil), valid...)
			data[2] = byte(scale)
			_, err := decodeVBAFileDecimal(data)
			if (scale <= 28) != (err == nil) {
				t.Fatalf("scale byte %d: err=%v; valid iff scale <= 28", scale, err)
			}
		}
	})
	t.Run("all sign byte values", func(t *testing.T) {
		for sign := 0; sign <= 0xff; sign++ {
			data := append([]byte(nil), valid...)
			data[3] = byte(sign)
			_, err := decodeVBAFileDecimal(data)
			validSign := sign == 0 || sign == 0x80
			if validSign != (err == nil) {
				t.Fatalf("sign byte 0x%02x: err=%v; only 0x00 and 0x80 are valid", sign, err)
			}
		}
	})
}

func mustVBAFileTestDecimal(t *testing.T, value string) runtime.Variant {
	t.Helper()
	decimal, err := runtime.CDec(runtime.String(value))
	if err != nil {
		t.Fatal(err)
	}
	return decimal
}

func TestVBAFileDecimalCodecBoundaryValues(t *testing.T) {
	maxCoefficient := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 96), big.NewInt(1))
	overflowCoefficient := new(big.Int).Lsh(big.NewInt(1), 96)
	pow10 := func(scale int64) *big.Int {
		return new(big.Int).Exp(big.NewInt(10), big.NewInt(scale), nil)
	}
	tests := []struct {
		name          string
		value         *big.Rat
		wantCreateErr bool
	}{
		{"maximum positive coefficient", new(big.Rat).SetInt(maxCoefficient), false},
		{"maximum negative coefficient", new(big.Rat).SetInt(new(big.Int).Neg(new(big.Int).Set(maxCoefficient))), false},
		{"maximum scale", new(big.Rat).SetFrac(big.NewInt(1), pow10(28)), false},
		// Decimal construction rounds to the greatest representable scale.
		{"scale above maximum rounds", new(big.Rat).SetFrac(big.NewInt(1), pow10(29)), false},
		{"coefficient above 96 bits", new(big.Rat).SetInt(overflowCoefficient), true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value, err := runtime.Decimal(test.value)
			if test.wantCreateErr {
				if err == nil {
					t.Fatal("expected Decimal constructor to reject an out-of-range coefficient")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			expected, err := value.DecimalValue()
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := encodeVBAFileDecimal(value)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := decodeVBAFileDecimal(encoded)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decoded.DecimalValue()
			if err != nil || got.Cmp(expected) != 0 {
				t.Fatalf("decoded Decimal = %v, err = %v; want %v", got, err, expected)
			}
		})
	}
}

func TestRandomDynamicArrayDescriptorRejectsInvalidDimensions(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{"missing rank", nil},
		{"zero rank", []byte{0, 0}},
		{"rank above VBA limit", []byte{61, 0}},
		{"truncated dimension", []byte{1, 0, 1, 0, 0, 0}},
		{"zero element count", []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{"upper bound overflow", []byte{1, 0, 2, 0, 0, 0, 0xff, 0xff, 0xff, 0x7f}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := decodeVBAFileDynamicArray(runtime.Long(0), test.data); err == nil {
				t.Fatal("expected malformed dynamic array descriptor to be rejected")
			}
		})
	}
}

func TestRandomTwoDimensionalDynamicArrayPreservesBoundsAndOrder(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 3, Upper: 4}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Integer(0))
	if err != nil {
		t.Fatal(err)
	}
	values := []runtime.Variant{runtime.Integer(11), runtime.Integer(12), runtime.Integer(21), runtime.Integer(22)}
	for i, value := range values {
		if err := array.SetElement(i, value); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := encodeVBAFileDynamicArray(array, runtime.IntegerKind)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeVBAFileDynamicArray(runtime.Integer(0), encoded)
	if err != nil {
		t.Fatal(err)
	}
	gotBounds, err := decoded.ArrayBounds()
	if err != nil || len(gotBounds) != len(bounds) {
		t.Fatalf("decoded bounds = %+v, err = %v", gotBounds, err)
	}
	for i := range bounds {
		if gotBounds[i] != bounds[i] {
			t.Errorf("dimension %d bounds = %+v, want %+v", i+1, gotBounds[i], bounds[i])
		}
	}
	got, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	for i := range values {
		equal, equalErr := got[i].Equal(values[i])
		if equalErr != nil || !equal {
			t.Errorf("row-major element %d mismatch: equal=%v err=%v", i, equal, equalErr)
		}
	}
}


func TestRandomDynamicStringArrayRoundTripPreservesBoundsAndEmptyElements(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -2, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	values := []string{"", "A\x00B", "", "omega"}
	for i, value := range values {
		if err := array.SetElement(i, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}

	encoded, err := encodeVBAFileDynamicArray(array, runtime.StringKind)
	if err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint16(encoded[:2]); got != 1 {
		t.Fatalf("rank = %d, want 1", got)
	}
	if got := binary.LittleEndian.Uint32(encoded[2:6]); got != uint32(len(values)) {
		t.Fatalf("element count = %d, want %d", got, len(values))
	}
	if got := int32(binary.LittleEndian.Uint32(encoded[6:10])); got != -2 {
		t.Fatalf("lower bound = %d, want -2", got)
	}

	// Random records may contain unused bytes after the serialized array.
	withRecordPadding := append(append([]byte(nil), encoded...), 0xCC, 0xDD)
	decoded, err := decodeVBAFileDynamicArray(runtime.String(""), withRecordPadding)
	if err != nil {
		t.Fatal(err)
	}
	gotBounds, err := decoded.ArrayBounds()
	if err != nil || len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("bounds = %+v, err = %v", gotBounds, err)
	}
	got, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(values) {
		t.Fatalf("decoded %d elements, want %d", len(got), len(values))
	}
	for i, want := range values {
		value, textErr := got[i].Text()
		if textErr != nil || value != want {
			t.Errorf("element %d = %q, %v; want %q", i, value, textErr, want)
		}
	}
}

func TestRandomDynamicStringArrayRejectsTruncatedLengthAndExtendedLength(t *testing.T) {
	// One dimension, one element at lower bound zero, followed by an
	// incomplete 16-bit string length descriptor.
	truncated := []byte{
		1, 0,
		1, 0, 0, 0,
		0, 0, 0, 0,
		1,
	}
	if _, err := decodeVBAFileDynamicArray(runtime.String(""), truncated); err == nil {
		t.Fatal("expected truncated string length descriptor to be rejected")
	}

	extended := []byte{
		1, 0,
		1, 0, 0, 0,
		0, 0, 0, 0,
		0xff, 0xff,
	}
	if _, err := decodeVBAFileDynamicArray(runtime.String(""), extended); err == nil {
		t.Fatal("expected unsupported extended-length string to be rejected")
	}
}


func TestRandomTwoDimensionalDynamicStringArrayPreservesBoundsAndOrder(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 3}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	values := []string{"", "north", "south", ""}
	for i, value := range values {
		if err := array.SetElement(i, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}

	encoded, err := encodeVBAFileDynamicArray(array, runtime.StringKind)
	if err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint16(encoded[:2]); got != 2 {
		t.Fatalf("rank = %d, want 2", got)
	}
	if got := binary.LittleEndian.Uint32(encoded[2:6]); got != 2 {
		t.Fatalf("first dimension count = %d, want 2", got)
	}
	if got := int32(binary.LittleEndian.Uint32(encoded[6:10])); got != -1 {
		t.Fatalf("first dimension lower bound = %d, want -1", got)
	}
	if got := binary.LittleEndian.Uint32(encoded[10:14]); got != 2 {
		t.Fatalf("second dimension count = %d, want 2", got)
	}
	if got := int32(binary.LittleEndian.Uint32(encoded[14:18])); got != 2 {
		t.Fatalf("second dimension lower bound = %d, want 2", got)
	}

	// The decoder must consume each variable-length string in row-major order
	// and ignore bytes remaining in the fixed-length Random record.
	withRecordPadding := append(append([]byte(nil), encoded...), 0xA5, 0x5A)
	decoded, err := decodeVBAFileDynamicArray(runtime.String(""), withRecordPadding)
	if err != nil {
		t.Fatal(err)
	}
	gotBounds, err := decoded.ArrayBounds()
	if err != nil || len(gotBounds) != len(bounds) {
		t.Fatalf("decoded bounds = %+v, err = %v", gotBounds, err)
	}
	for i := range bounds {
		if gotBounds[i] != bounds[i] {
			t.Errorf("dimension %d bounds = %+v, want %+v", i+1, gotBounds[i], bounds[i])
		}
	}
	got, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(values) {
		t.Fatalf("decoded %d elements, want %d", len(got), len(values))
	}
	for i, want := range values {
		value, textErr := got[i].Text()
		if textErr != nil || value != want {
			t.Errorf("row-major element %d = %q, %v; want %q", i, value, textErr, want)
		}
	}
}


func TestRandomDynamicArrayEncoderRejectsInvalidBoundsAndElementTypes(t *testing.T) {
	tests := []struct {
		name   string
		bounds []runtime.ArrayBound
		initial runtime.Variant
		kind   runtime.Kind
	}{
		{
			name: "lower bound below VBA Long",
			bounds: []runtime.ArrayBound{{Lower: math.MinInt32 - 1, Upper: math.MinInt32 - 1}},
			initial: runtime.Long(1), kind: runtime.LongKind,
		},
		{
			name: "upper bound above VBA Long",
			bounds: []runtime.ArrayBound{{Lower: math.MaxInt32 + 1, Upper: math.MaxInt32 + 1}},
			initial: runtime.Long(1), kind: runtime.LongKind,
		},
		{
			name: "unsupported object element type",
			bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}},
			initial: runtime.ObjectValue(struct{}{}), kind: runtime.ObjectKind,
		},
		{
			name: "element subtype differs from descriptor",
			bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}},
			initial: runtime.Long(1), kind: runtime.IntegerKind,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			array, err := runtime.ArrayWithBounds(test.bounds, test.initial)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := encodeVBAFileDynamicArray(array, test.kind); err == nil {
				t.Fatal("expected dynamic array encoder to reject invalid bounds or element type")
			}
		})
	}
}


func TestBinaryFileStringArrayUsesDestinationLengthsWithoutDescriptors(t *testing.T) {
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []string{"abc", "xy"} {
		if err := source.SetElement(i, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := encodeVBAFileArray(source)
	if err != nil {
		t.Fatalf("encode Binary String array: %v", err)
	}
	if got, want := string(encoded), "abcxy"; got != want {
		t.Fatalf("encoded bytes = %q, want %q (no per-element length descriptors)", got, want)
	}

	destination, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []string{"   ", "  "} {
		if err := destination.SetElement(i, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}
	decoded, err := decodeVBAFileArray(destination, encoded)
	if err != nil {
		t.Fatalf("decode Binary String array: %v", err)
	}
	values, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"abc", "xy"} {
		got, textErr := values[i].Text()
		if textErr != nil || got != want {
			t.Errorf("element %d = %q, err=%v; want %q", i, got, textErr, want)
		}
	}
	bounds, err := decoded.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) {
		t.Fatalf("decoded bounds = %#v, want [-1, 0]", bounds)
	}
}

func TestBinaryFileStringArrayRejectsShortDestinationPayload(t *testing.T) {
	destination, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.String("  "))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeVBAFileArray(destination, []byte("abc")); err == nil {
		t.Fatal("expected short Binary String array payload to be rejected")
	}
}

func TestRandomDynamicArrayEncoderValidatesDescriptorBeforePayload(t *testing.T) {
	tests := []struct {
		name   string
		bounds []runtime.ArrayBound
	}{
		{
			name:   "lower bound below VBA Long",
			bounds: []runtime.ArrayBound{{Lower: math.MinInt32 - 1, Upper: math.MinInt32 - 1}},
		},
		{
			name:   "upper bound above VBA Long",
			bounds: []runtime.ArrayBound{{Lower: math.MaxInt32 + 1, Upper: math.MaxInt32 + 1}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			array, err := runtime.ArrayWithBounds(test.bounds, runtime.Long(0))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := encodeVBAFileDynamicArray(array, runtime.LongKind); err == nil {
				t.Fatal("expected invalid dynamic-array descriptor to be rejected")
			}
		})
	}
}

func TestRandomDynamicArrayDecoderReportsExactConsumedBytes(t *testing.T) {
	tests := []struct {
		name string
		defaultValue runtime.Variant
		kind runtime.Kind
		values []runtime.Variant
	}{
		{
			name: "fixed width Long elements",
			defaultValue: runtime.Long(0), kind: runtime.LongKind,
			values: []runtime.Variant{runtime.Long(10), runtime.Long(20), runtime.Long(30)},
		},
		{
			name: "variable width String elements",
			defaultValue: runtime.String(""), kind: runtime.StringKind,
			values: []runtime.Variant{runtime.String(""), runtime.String("alpha"), runtime.String("z")},
		},
		{
			name: "variable width Variant elements",
			defaultValue: runtime.Empty(), kind: runtime.EmptyKind,
			values: []runtime.Variant{runtime.Long(7), runtime.String("vba"), runtime.Boolean(true)},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -2, Upper: 0}}, test.defaultValue)
			if err != nil {
				t.Fatal(err)
			}
			for i, value := range test.values {
				if err := array.SetElement(i, value); err != nil {
					t.Fatal(err)
				}
			}
			encoded, err := encodeVBAFileDynamicArray(array, test.kind)
			if err != nil {
				t.Fatal(err)
			}
			trailingField := []byte{0xDE, 0xAD, 0xBE, 0xEF}
			combined := append(append([]byte(nil), encoded...), trailingField...)
			decoded, consumed, err := decodeVBAFileDynamicArrayWithConsumed(test.defaultValue, combined)
			if err != nil {
				t.Fatal(err)
			}
			if consumed != len(encoded) {
				t.Fatalf("consumed = %d, want encoded payload length %d", consumed, len(encoded))
			}
			if !bytes.Equal(combined[consumed:], trailingField) {
				t.Fatalf("remaining bytes = %x, want following field %x", combined[consumed:], trailingField)
			}
			got, err := decoded.Elements()
			if err != nil || len(got) != len(test.values) {
				t.Fatalf("decoded elements = %d, err = %v; want %d", len(got), err, len(test.values))
			}
			for i := range got {
				equal, equalErr := got[i].Equal(test.values[i])
				if equalErr != nil || !equal {
					t.Errorf("element %d mismatch: equal=%v err=%v", i, equal, equalErr)
				}
			}
		})
	}
}


func TestRandomVariantDynamicArrayConsumesEmptyAndNullDescriptors(t *testing.T) {
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 4, Upper: 5}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	values := []runtime.Variant{runtime.Empty(), runtime.Null()}
	for i, value := range values {
		if err := array.SetElement(i, value); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := encodeVBAFileDynamicArray(array, runtime.EmptyKind)
	if err != nil {
		t.Fatal(err)
	}
	// Each Empty/Null element consists solely of its two-byte VarType
	// descriptor; no scalar payload follows either descriptor.
	if got, want := len(encoded), 2+8+2*2; got != want {
		t.Fatalf("encoded length = %d, want %d", got, want)
	}
	padding := []byte{0xCA, 0xFE}
	combined := append(append([]byte(nil), encoded...), padding...)
	decoded, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Empty(), combined)
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed = %d, want %d", consumed, len(encoded))
	}
	if !bytes.Equal(combined[consumed:], padding) {
		t.Fatalf("remaining bytes = %x, want padding %x", combined[consumed:], padding)
	}
	got, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range values {
		if got[i].Kind() != want.Kind() {
			t.Errorf("element %d kind = %s, want %s", i, got[i].Kind(), want.Kind())
			continue
		}
		equal, equalErr := got[i].Equal(want)
		if equalErr != nil || !equal {
			t.Errorf("element %d decoded as %v, want %v (equal=%v, err=%v)", i, got[i], want, equal, equalErr)
		}
	}
}

func TestRandomVariantDynamicArrayRejectsUnsupportedElementDescriptor(t *testing.T) {
	// One-dimensional, one-element array followed by an unsupported VarType.
	data := []byte{
		1, 0,
		1, 0, 0, 0,
		0, 0, 0, 0,
		0x09, 0x00,
	}
	if _, _, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Empty(), data); err == nil {
		t.Fatal("expected unsupported Variant element descriptor to be rejected")
	}
}


func TestRandomDynamicArrayDecoderRejectsMalformedDimensionDescriptors(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{name: "missing rank", data: nil},
		{name: "zero rank", data: []byte{0, 0}},
		{name: "rank above protocol maximum", data: []byte{61, 0}},
		{name: "truncated dimension", data: []byte{1, 0, 1, 0, 0, 0, 0}},
		{name: "zero element count", data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{name: "upper bound overflows VBA Long", data: []byte{1, 0, 2, 0, 0, 0, 0xff, 0xff, 0xff, 0x7f}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, _, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), test.data); err == nil {
				t.Fatal("expected malformed dynamic-array descriptor to be rejected")
			}
		})
	}
}

func TestRandomDynamicArrayDecoderAcceptsMaximumProtocolRank(t *testing.T) {
	// MS-VBAL permits up to 60 dimensions. A one-element extent in every
	// dimension keeps the payload small while exercising the rank boundary.
	data := make([]byte, 2+8*60+4)
	binary.LittleEndian.PutUint16(data[:2], 60)
	for dimension := 0; dimension < 60; dimension++ {
		offset := 2 + dimension*8
		binary.LittleEndian.PutUint32(data[offset:offset+4], 1)
		binary.LittleEndian.PutUint32(data[offset+4:offset+8], uint32(int32(dimension-30)))
	}
	binary.LittleEndian.PutUint32(data[len(data)-4:], 0x12345678)
	decoded, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), data)
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(data) {
		t.Fatalf("consumed = %d, want %d", consumed, len(data))
	}
	bounds, err := decoded.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 60 {
		t.Fatalf("dimension count = %d, want 60", len(bounds))
	}
	for dimension, bound := range bounds {
		want := int64(dimension - 30)
		if bound.Lower != want || bound.Upper != want {
			t.Errorf("dimension %d bounds = %d To %d, want %d To %d", dimension+1, bound.Lower, bound.Upper, want, want)
		}
	}
}


func TestRandomDynamicStringArrayMaximumLengthElementKeepsFollowingElementAligned(t *testing.T) {
	maximum := string(bytes.Repeat([]byte("m"), maxVBAFileStringLength))
	array, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: -1, Upper: 0}},
		runtime.String(""),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetElement(0, runtime.String(maximum)); err != nil {
		t.Fatal(err)
	}
	if err := array.SetElement(1, runtime.String("tail")); err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeVBAFileDynamicArray(array, runtime.StringKind)
	if err != nil {
		t.Fatalf("encode maximum-length Random string array: %v", err)
	}
	descriptorSize := 2 + 8
	firstLengthOffset := descriptorSize
	if got := binary.LittleEndian.Uint16(encoded[firstLengthOffset : firstLengthOffset+2]); got != uint16(maxVBAFileStringLength) {
		t.Fatalf("first element length = 0x%04x, want 0x%04x", got, maxVBAFileStringLength)
	}
	secondLengthOffset := firstLengthOffset + 2 + maxVBAFileStringLength
	if got := binary.LittleEndian.Uint16(encoded[secondLengthOffset : secondLengthOffset+2]); got != 4 {
		t.Fatalf("second element descriptor is misaligned: length = %d, want 4", got)
	}

	// Bytes after the encoded array belong to the enclosing Random record.
	withPadding := append(append([]byte(nil), encoded...), 0xa5, 0x5a)
	decoded, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.String(""), withPadding)
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed %d bytes, want encoded array length %d", consumed, len(encoded))
	}
	values, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 {
		t.Fatalf("decoded %d elements, want 2", len(values))
	}
	if got, _ := values[0].Text(); got != maximum {
		t.Fatalf("first element length = %d, want %d", len(got), len(maximum))
	}
	if got, _ := values[1].Text(); got != "tail" {
		t.Fatalf("second element = %q, want tail", got)
	}
}

func TestRandomDynamicStringArrayRejectsElementBeyondOrdinaryLengthDescriptor(t *testing.T) {
	tooLong := string(bytes.Repeat([]byte("x"), maxVBAFileStringLength+1))
	array, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.String(""),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetElement(0, runtime.String(tooLong)); err != nil {
		t.Fatal(err)
	}
	if _, err := encodeVBAFileDynamicArray(array, runtime.StringKind); err == nil {
		t.Fatal("expected a 65,535-byte dynamic Random string element to be rejected")
	}
}


func TestVBAFileDecimalWireDescriptorUsesCanonicalScaleAndSign(t *testing.T) {
	tests := []struct {
		name       string
		value      string
		wantScale  byte
		wantSign   byte
		wantHi32    uint32
		wantCoeff   uint64
	}{
		{name: "positive integer", value: "123", wantScale: 0, wantCoeff: 123},
		{name: "positive fraction", value: "123.45", wantScale: 2, wantCoeff: 12345},
		{name: "negative fraction", value: "-123.45", wantScale: 2, wantSign: 0x80, wantCoeff: 12345},
		{name: "smallest scale", value: "0.0000000000000000000000000001", wantScale: 28, wantCoeff: 1},
		{name: "zero", value: "0", wantScale: 0, wantCoeff: 0},
		{name: "maximum 96-bit coefficient", value: "79228162514264337593543950335", wantHi32: 0xffffffff, wantCoeff: 0xffffffffffffffff},
		{name: "negative maximum 96-bit coefficient", value: "-79228162514264337593543950335", wantSign: 0x80, wantHi32: 0xffffffff, wantCoeff: 0xffffffffffffffff},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := encodeVBAFileDecimal(mustVBAFileTestDecimal(t, test.value))
			if err != nil {
				t.Fatal(err)
			}
			if len(encoded) != 16 {
				t.Fatalf("encoded Decimal length = %d, want 16", len(encoded))
			}
			if got := binary.LittleEndian.Uint16(encoded[:2]); got != 0 {
				t.Errorf("reserved field = 0x%04x, want zero", got)
			}
			if encoded[2] != test.wantScale {
				t.Errorf("scale = %d, want %d", encoded[2], test.wantScale)
			}
			if encoded[3] != test.wantSign {
				t.Errorf("sign = 0x%02x, want 0x%02x", encoded[3], test.wantSign)
			}
			if got := binary.LittleEndian.Uint32(encoded[4:8]); got != test.wantHi32 {
				t.Errorf("Hi32 = 0x%08x, want 0x%08x", got, test.wantHi32)
			}
			if got := binary.LittleEndian.Uint64(encoded[8:16]); got != test.wantCoeff {
				t.Errorf("Lo64 = %d, want %d", got, test.wantCoeff)
			}

			decoded, err := decodeVBAFileDecimal(encoded)
			if err != nil {
				t.Fatal(err)
			}
			want := mustVBAFileTestDecimal(t, test.value)
			equal, err := decoded.Equal(want)
			if err != nil || !equal {
				t.Fatalf("decoded Decimal = %v, err = %v; want %v", decoded, err, want)
			}
		})
	}
}


func TestVBAFileCurrencyCodecCoversSigned64BitBoundaries(t *testing.T) {
	for _, raw := range []int64{-1 << 63, (-1 << 63) + 1, -1, 0, 1, (1 << 63) - 2, (1 << 63) - 1} {
		encoded, err := encodeVBAFileValue(runtime.Currency(raw))
		if err != nil {
			t.Fatalf("encode Currency(%d): %v", raw, err)
		}
		if got := int64(binary.LittleEndian.Uint64(encoded)); got != raw {
			t.Fatalf("Currency(%d) wire value = %d", raw, got)
		}
		decoded, consumed, err := decodeVBAFileValue(runtime.CurrencyKind, encoded)
		if err != nil {
			t.Fatalf("decode Currency(%d): %v", raw, err)
		}
		got, valueErr := decoded.Int64()
		if valueErr != nil || got != raw || consumed != 8 {
			t.Fatalf("Currency(%d) decoded as %d, consumed %d, err %v", raw, got, consumed, valueErr)
		}
	}
}

func TestVBAFileFloatingPointCodecAcceptsIEEE754SpecialValues(t *testing.T) {
	doublePatterns := []struct {
		name string
		bits uint64
	}{
		{"positive zero", 0x0000000000000000},
		{"negative zero", 0x8000000000000000},
		{"positive infinity", 0x7ff0000000000000},
		{"negative infinity", 0xfff0000000000000},
		{"quiet NaN", 0x7ff8000000000001},
		{"negative quiet NaN", 0xfff8000000000001},
	}
	for _, test := range doublePatterns {
		t.Run("Double/"+test.name, func(t *testing.T) {
			data := make([]byte, 8)
			binary.LittleEndian.PutUint64(data, test.bits)
			value, consumed, err := decodeVBAFileValue(runtime.DoubleKind, data)
			if err != nil || consumed != 8 {
				t.Fatalf("decode IEEE-754 bits 0x%016x: consumed %d, err %v", test.bits, consumed, err)
			}
			number, valueErr := value.Float64()
			if valueErr != nil {
				t.Fatal(valueErr)
			}
			switch {
			case math.IsNaN(math.Float64frombits(test.bits)):
				if !math.IsNaN(number) {
					t.Fatalf("decoded value %v is not NaN", number)
				}
			case math.IsInf(math.Float64frombits(test.bits), 0):
				if math.IsInf(number, 0) != true || math.Signbit(number) != (test.bits>>63 != 0) {
					t.Fatalf("decoded infinity = %v, sign bit mismatch", number)
				}
			default:
				if math.Float64bits(number) != test.bits {
					t.Fatalf("decoded bits = 0x%016x, want 0x%016x", math.Float64bits(number), test.bits)
				}
			}
		})
	}

	singlePatterns := []struct {
		name string
		bits uint32
	}{
		{"positive zero", 0x00000000},
		{"negative zero", 0x80000000},
		{"positive infinity", 0x7f800000},
		{"negative infinity", 0xff800000},
		{"quiet NaN", 0x7fc00001},
	}
	for _, test := range singlePatterns {
		t.Run("Single/"+test.name, func(t *testing.T) {
			data := make([]byte, 4)
			binary.LittleEndian.PutUint32(data, test.bits)
			value, consumed, err := decodeVBAFileValue(runtime.SingleKind, data)
			if err != nil || consumed != 4 {
				t.Fatalf("decode IEEE-754 bits 0x%08x: consumed %d, err %v", test.bits, consumed, err)
			}
			number, valueErr := value.Float64()
			if valueErr != nil {
				t.Fatal(valueErr)
			}
			want := float64(math.Float32frombits(test.bits))
			if math.IsNaN(want) {
				if !math.IsNaN(number) {
					t.Fatalf("decoded value %v is not NaN", number)
				}
			} else if math.Float64bits(number) != math.Float64bits(want) {
				t.Fatalf("decoded value = %v, want %v", number, want)
			}
		})
	}
}


func TestVBAFileDateDecoderUsesAbsoluteFractionForNegativeOADates(t *testing.T) {
	tests := []struct {
		name   string
		serial float64
		want   time.Time
	}{
		{"negative one and quarter", -1.25, time.Date(1899, time.December, 29, 6, 0, 0, 0, time.UTC)},
		{"negative one and three quarters", -1.75, time.Date(1899, time.December, 29, 18, 0, 0, 0, time.UTC)},
		{"negative three quarters", -0.75, time.Date(1899, time.December, 30, 18, 0, 0, 0, time.UTC)},
		{"negative half day", -0.5, time.Date(1899, time.December, 30, 12, 0, 0, 0, time.UTC)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := make([]byte, 8)
			binary.LittleEndian.PutUint64(data, math.Float64bits(test.serial))
			decoded, consumed, err := decodeVBAFileValue(runtime.DateKind, data)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decoded.Time()
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(test.want) {
				t.Fatalf("serial %.17g decoded as %s, want %s", test.serial, got, test.want)
			}
			if consumed != 8 {
				t.Fatalf("consumed %d bytes, want 8", consumed)
			}
		})
	}
}

func TestVBAFileDateDecoderAcceptsExactCivilYearEndpoints(t *testing.T) {
	tests := []struct {
		name   string
		serial float64
		want   time.Time
	}{
		{"year 0100 lower endpoint", -657435, time.Date(100, time.January, 1, 0, 0, 0, 0, time.UTC)},
		{"year 9999 final day", 2958466, time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := make([]byte, 8)
			binary.LittleEndian.PutUint64(data, math.Float64bits(test.serial))
			decoded, _, err := decodeVBAFileValue(runtime.DateKind, data)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decoded.Time()
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(test.want) {
				t.Fatalf("serial %.17g decoded as %s, want %s", test.serial, got, test.want)
			}
		})
	}
}

func TestRandomDynamicArrayDescriptorAcceptsVBAExtremeLongBounds(t *testing.T) {
	tests := []struct {
		name  string
		bound runtime.ArrayBound
	}{
		{"minimum Long lower bound", runtime.ArrayBound{Lower: math.MinInt32, Upper: math.MinInt32}},
		{"maximum Long upper bound", runtime.ArrayBound{Lower: math.MaxInt32, Upper: math.MaxInt32}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{test.bound}, runtime.Long(0))
			if err != nil {
				t.Fatal(err)
			}
			if err := array.SetElement(int(test.bound.Lower), runtime.Long(0x12345678)); err != nil {
				t.Fatal(err)
			}

			encoded, err := encodeVBAFileDynamicArray(array, runtime.LongKind)
			if err != nil {
				t.Fatalf("encode descriptor: %v", err)
			}
			if len(encoded) < 10 {
				t.Fatalf("encoded descriptor has %d bytes, want at least 10", len(encoded))
			}
			if got := binary.LittleEndian.Uint16(encoded[:2]); got != 1 {
				t.Fatalf("rank = %d, want 1", got)
			}
			if got := binary.LittleEndian.Uint32(encoded[2:6]); got != 1 {
				t.Fatalf("element count = %d, want 1", got)
			}
			if got := int32(binary.LittleEndian.Uint32(encoded[6:10])); got != int32(test.bound.Lower) {
				t.Fatalf("lower bound wire value = %d, want %d", got, test.bound.Lower)
			}

			decoded, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), encoded)
			if err != nil {
				t.Fatalf("decode descriptor: %v", err)
			}
			if consumed != len(encoded) {
				t.Fatalf("consumed %d bytes, want %d", consumed, len(encoded))
			}
			bounds, err := decoded.ArrayBounds()
			if err != nil {
				t.Fatal(err)
			}
			if len(bounds) != 1 || bounds[0] != test.bound {
				t.Fatalf("decoded bounds = %#v, want %#v", bounds, test.bound)
			}
			value, err := decoded.ArrayAt([]int64{test.bound.Lower})
			if err != nil {
				t.Fatal(err)
			}
			if got, err := value.Int64(); err != nil || got != 0x12345678 {
				t.Fatalf("decoded element = %d, err = %v", got, err)
			}
		})
	}
}

func TestVBAFileStringCodecPreservesEmbeddedNULWithoutTerminator(t *testing.T) {
	value := runtime.String("A\x00B")
	for _, mode := range []struct {
		name   string
		random bool
		want   []byte
	}{
		{name: "Random", random: true, want: []byte{3, 0, 'A', 0, 'B'}},
		{name: "Binary", random: false, want: []byte{'A', 0, 'B'}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			encoded, err := encodeVBAFileString(value, mode.random)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(encoded, mode.want) {
				t.Fatalf("encoded bytes = % x, want % x", encoded, mode.want)
			}
			destination := runtime.String("   ")
			if mode.random {
				destination = runtime.String("")
			}
			decoded, err := decodeVBAFileString(destination, encoded, mode.random)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decoded.Text()
			if err != nil || got != "A\x00B" {
				t.Fatalf("decoded string = %q, err = %v; want embedded NUL preserved", got, err)
			}
		})
	}
}

func TestBinaryFileStringArrayPreservesEmbeddedNULAndZeroLengthElements(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	source, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []string{"A\x00B", "", "Z"} {
		if err := source.SetElement(i, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := encodeVBAFileArray(source)
	if err != nil {
		t.Fatalf("encode Binary String array: %v", err)
	}
	if want := []byte{'A', 0, 'B', 'Z'}; !bytes.Equal(encoded, want) {
		t.Fatalf("encoded bytes = % x, want % x", encoded, want)
	}

	destination, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []string{"   ", "", " "} {
		if err := destination.SetElement(i, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}
	decoded, err := decodeVBAFileArray(destination, encoded)
	if err != nil {
		t.Fatalf("decode Binary String array: %v", err)
	}
	values, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"A\x00B", "", "Z"} {
		got, textErr := values[i].Text()
		if textErr != nil || got != want {
			t.Errorf("element %d = %q, err = %v; want %q", i, got, textErr, want)
		}
	}
	gotBounds, err := decoded.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("decoded bounds = %#v, want %#v", gotBounds, bounds)
	}
}

// Every fixed-width scalar decoder must reject every incomplete prefix without
// reporting partial consumption. This protects callers that advance a record
// cursor only after a complete value has been decoded.
func TestVBAFileScalarDecoderRejectsEveryTruncatedPrefix(t *testing.T) {
	tests := []struct {
		name string
		kind runtime.Kind
		size int
	}{
		{name: "Byte", kind: runtime.ByteKind, size: 1},
		{name: "Boolean", kind: runtime.BooleanKind, size: 2},
		{name: "Integer", kind: runtime.IntegerKind, size: 2},
		{name: "Long", kind: runtime.LongKind, size: 4},
		{name: "Error", kind: runtime.ErrorKind, size: 4},
		{name: "Single", kind: runtime.SingleKind, size: 4},
		{name: "Currency", kind: runtime.CurrencyKind, size: 8},
		{name: "LongLong", kind: runtime.LongLongKind, size: 8},
		{name: "Double", kind: runtime.DoubleKind, size: 8},
		{name: "Date", kind: runtime.DateKind, size: 8},
		{name: "Decimal", kind: runtime.DecimalKind, size: 16},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			full := make([]byte, test.size)
			for prefix := 0; prefix < test.size; prefix++ {
				_, consumed, err := decodeVBAFileValue(test.kind, full[:prefix])
				if err == nil {
					t.Fatalf("accepted truncated prefix of %d/%d bytes", prefix, test.size)
				}
				if consumed != 0 {
					t.Fatalf("truncated prefix of %d/%d bytes reported %d consumed bytes", prefix, test.size, consumed)
				}
			}
			_, consumed, err := decodeVBAFileValue(test.kind, full)
			if err != nil {
				t.Fatalf("complete zero-valued %s payload was rejected: %v", test.name, err)
			}
			if consumed != test.size {
				t.Fatalf("complete %d-byte value reported %d consumed bytes", test.size, consumed)
			}
		})
	}
}

// Malformed fixed-width values must not advance a caller's record cursor.
// Length alone is insufficient: Date and Decimal payloads have semantic
// constraints that can fail after all bytes have been read.
func TestVBAFileScalarDecoderReportsNoConsumptionForMalformedPayloads(t *testing.T) {
	date := make([]byte, 8)
	binary.LittleEndian.PutUint64(date, math.Float64bits(math.NaN()))

	decimalReserved := make([]byte, 16)
	binary.LittleEndian.PutUint16(decimalReserved[:2], 1)

	decimalScale := make([]byte, 16)
	decimalScale[2] = 29

	tests := []struct {
		name string
		kind runtime.Kind
		data []byte
	}{
		{name: "Date NaN", kind: runtime.DateKind, data: date},
		{name: "Decimal reserved field", kind: runtime.DecimalKind, data: decimalReserved},
		{name: "Decimal scale above 28", kind: runtime.DecimalKind, data: decimalScale},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, consumed, err := decodeVBAFileValue(test.kind, test.data); err == nil {
				t.Fatal("expected malformed scalar payload to be rejected")
			} else if consumed != 0 {
				t.Fatalf("malformed payload reported %d consumed bytes, want 0", consumed)
			}
		})
	}
}

// A Random dynamic-array value is atomic at the decoder boundary: every
// incomplete prefix of its descriptor or element payload must fail without
// returning a partially decoded array or a non-zero consumed length.
func TestRandomDynamicArrayDecoderRejectsEveryTruncatedPayloadPrefix(t *testing.T) {
	tests := []struct {
		name         string
		defaultValue runtime.Variant
		array        runtime.Variant
	}{
		{
			name:         "fixed-width Long elements",
			defaultValue: runtime.Long(0),
			array: mustVBAFileTestArray(t, []runtime.ArrayBound{{Lower: -1, Upper: 1}}, runtime.Long(0), []runtime.Variant{
				runtime.Long(11), runtime.Long(22), runtime.Long(33),
			}),
		},
		{
			name:         "length-prefixed String elements",
			defaultValue: runtime.String(""),
			array: mustVBAFileTestArray(t, []runtime.ArrayBound{{Lower: 2, Upper: 3}}, runtime.String(""), []runtime.Variant{
				runtime.String("alpha"), runtime.String(""),
			}),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := encodeVBAFileDynamicArray(test.array, test.defaultValue.Kind())
			if err != nil {
				t.Fatal(err)
			}
			for prefix := 0; prefix < len(encoded); prefix++ {
				decoded, consumed, decodeErr := decodeVBAFileDynamicArrayWithConsumed(test.defaultValue, encoded[:prefix])
				if decodeErr == nil {
					t.Fatalf("accepted truncated prefix of %d/%d bytes: %#v", prefix, len(encoded), decoded)
				}
				if consumed != 0 {
					t.Fatalf("truncated prefix of %d/%d bytes reported %d consumed bytes", prefix, len(encoded), consumed)
				}
			}
			if _, consumed, err := decodeVBAFileDynamicArrayWithConsumed(test.defaultValue, encoded); err != nil {
				t.Fatalf("complete payload rejected: %v", err)
			} else if consumed != len(encoded) {
				t.Fatalf("complete payload consumed %d bytes, want %d", consumed, len(encoded))
			}
		})
	}
}

func mustVBAFileTestArray(t *testing.T, bounds []runtime.ArrayBound, defaultValue runtime.Variant, values []runtime.Variant) runtime.Variant {
	t.Helper()
	array, err := runtime.ArrayWithBounds(bounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	for index, value := range values {
		if err := array.SetElement(index, value); err != nil {
			t.Fatal(err)
		}
	}
	return array
}

// Variant elements carry per-element VarType descriptors and may have
// variable-sized payloads. Exercise every truncation boundary across both
// descriptor and payload bytes, not only the fixed-width array element path.
func TestRandomVariantDynamicArrayRejectsEveryTruncatedDescriptorAndPayloadPrefix(t *testing.T) {
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -2, Upper: 4}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	values := []runtime.Variant{
		runtime.Empty(),
		runtime.Null(),
		runtime.Boolean(true),
		runtime.Long(-123456),
		runtime.String("variant payload"),
		runtime.ErrorValue(-2146828283),
		runtime.Double(3.25),
	}
	for i, value := range values {
		if err := array.SetElement(i, value); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := encodeVBAFileDynamicArray(array, runtime.EmptyKind)
	if err != nil {
		t.Fatal(err)
	}
	for prefix := 0; prefix < len(encoded); prefix++ {
		decoded, consumed, decodeErr := decodeVBAFileDynamicArrayWithConsumed(runtime.Empty(), encoded[:prefix])
		if decodeErr == nil {
			t.Fatalf("accepted truncated Variant array prefix %d/%d: %#v", prefix, len(encoded), decoded)
		}
		if consumed != 0 {
			t.Fatalf("truncated Variant array prefix %d/%d reported %d consumed bytes", prefix, len(encoded), consumed)
		}
	}
	decoded, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Empty(), encoded)
	if err != nil {
		t.Fatalf("complete Variant array rejected: %v", err)
	}
	if consumed != len(encoded) {
		t.Fatalf("complete Variant array consumed %d bytes, want %d", consumed, len(encoded))
	}
	got, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(values) {
		t.Fatalf("decoded %d elements, want %d", len(got), len(values))
	}
	for i := range values {
		equal, equalErr := got[i].Equal(values[i])
		if equalErr != nil || !equal {
			t.Errorf("element %d mismatch: equal=%v err=%v", i, equal, equalErr)
		}
	}
}



type testSingleByteTextCodec struct{}

func (testSingleByteTextCodec) Encode(value string) ([]byte, error) {
	switch value {
	case "café":
		return []byte{'c', 'a', 'f', 0xe9}, nil
	case "A":
		return []byte{'A'}, nil
	default:
		return nil, fmt.Errorf("unmapped test character sequence %q", value)
	}
}

func (testSingleByteTextCodec) Decode(data []byte) (string, error) {
	if bytes.Equal(data, []byte{'c', 'a', 'f', 0xe9}) {
		return "café", nil
	}
	if bytes.Equal(data, []byte{'A'}) {
		return "A", nil
	}
	return "", fmt.Errorf("invalid test byte sequence %x", data)
}

func TestVBAFileStringCodecUsesHostSingleByteEncoding(t *testing.T) {
	codec := testSingleByteTextCodec{}
	for _, random := range []bool{false, true} {
		encoded, err := encodeVBAFileStringWithCodec(runtime.String("café"), random, codec)
		if err != nil {
			t.Fatalf("random=%t encode: %v", random, err)
		}
		want := []byte{'c', 'a', 'f', 0xe9}
		if random {
			want = append([]byte{4, 0}, want...)
		}
		if !bytes.Equal(encoded, want) {
			t.Fatalf("random=%t bytes = %x, want %x", random, encoded, want)
		}
		decoded, err := decodeVBAFileStringWithCodec(runtime.String("????"), encoded, random, codec)
		if err != nil {
			t.Fatalf("random=%t decode: %v", random, err)
		}
		if got, _ := decoded.Text(); got != "café" {
			t.Fatalf("random=%t decoded = %q, want café", random, got)
		}
	}
}

func TestVBAFileRandomStringCodecSupportsDBCSByteLengths(t *testing.T) {
	codec := testDBCSFileTextCodec{}
	encoded, err := encodeVBAFileStringWithCodec(runtime.String("中"), true, codec)
	if err != nil {
		t.Fatalf("encode Random DBCS String: %v", err)
	}
	want := []byte{2, 0, 0x81, 0x40}
	if !bytes.Equal(encoded, want) {
		t.Fatalf("Random DBCS bytes = %x, want %x", encoded, want)
	}
	decoded, err := decodeVBAFileStringWithCodec(runtime.String(""), encoded, true, codec)
	if err != nil {
		t.Fatalf("decode Random DBCS String: %v", err)
	}
	if got, _ := decoded.Text(); got != "中" {
		t.Fatalf("Random DBCS decoded = %q, want 中", got)
	}
	if _, err := encodeVBAFileStringWithCodec(runtime.String("中"), false, codec); err == nil {
		t.Fatal("Binary String without a byte-length descriptor must retain fixed-width validation")
	}
}

func TestVBAFileRandomStringCodecRejectsMalformedDBCSPayloads(t *testing.T) {
	codec := testDBCSFileTextCodec{}
	tests := []struct {
		name string
		data []byte
	}{
		{name: "truncated descriptor", data: []byte{2}},
		{name: "truncated DBCS payload", data: []byte{2, 0, 0x81}},
		{name: "invalid DBCS lead byte", data: []byte{1, 0, 0x81}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := decodeVBAFileStringWithCodec(runtime.String(""), test.data, true, codec); err == nil {
				t.Fatal("expected malformed Random DBCS string to be rejected")
			}
		})
	}
}

type testDBCSFileTextCodec struct{}

func (testDBCSFileTextCodec) Encode(value string) ([]byte, error) {
	switch value {
	case "中":
		return []byte{0x81, 0x40}, nil
	case "A":
		return []byte{'A'}, nil
	case "":
		return nil, nil
	default:
		return nil, fmt.Errorf("unmapped DBCS test text %q", value)
	}
}

func (testDBCSFileTextCodec) Decode(data []byte) (string, error) {
	switch {
	case bytes.Equal(data, []byte{0x81, 0x40}):
		return "中", nil
	case bytes.Equal(data, []byte{'A'}):
		return "A", nil
	case len(data) == 0:
		return "", nil
	default:
		return "", fmt.Errorf("invalid DBCS test bytes %x", data)
	}
}

func TestVBAFileStringCodecRejectsInvalidCodecBehavior(t *testing.T) {
	tests := []struct {
		name string
		codec VBAFileTextCodec
		value string
	}{
		{name: "nil codec", codec: nil, value: "A"},
		{name: "unmappable character", codec: testSingleByteTextCodec{}, value: "中"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := encodeVBAFileStringWithCodec(runtime.String(test.value), false, test.codec); err == nil {
				t.Fatal("expected codec failure")
			}
		})
	}
	if _, err := decodeVBAFileStringWithCodec(runtime.String("?"), []byte{'?'}, false, testSingleByteTextCodec{}); err == nil {
		t.Fatal("expected malformed encoded bytes to be rejected")
	}
	if _, err := decodeVBAFileStringWithCodec(runtime.String(""), []byte{'A'}, false, testInvalidUTF8DecodeTextCodec{}); err == nil || !strings.Contains(err.Error(), "invalid UTF-8") {
		t.Fatalf("codec returning invalid UTF-8 produced error %v; want invalid UTF-8 rejection", err)
	}
}

type testInvalidUTF8DecodeTextCodec struct{}

func (testInvalidUTF8DecodeTextCodec) Encode(string) ([]byte, error) { return []byte{'A'}, nil }
func (testInvalidUTF8DecodeTextCodec) Decode([]byte) (string, error) { return string([]byte{0xff}), nil }

func TestVBAASCIIFileTextCodecPreservesASCIIAndRejectsNonASCII(t *testing.T) {
	codec := VBAASCIIFileTextCodec{}
	encoded, err := codec.Encode("ASCII\x00 text")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(encoded), "ASCII\x00 text"; got != want {
		t.Fatalf("ASCII encoded = %q, want %q", got, want)
	}
	if got, err := codec.Decode(encoded); err != nil || got != "ASCII\x00 text" {
		t.Fatalf("ASCII decoded = %q, err=%v", got, err)
	}
	if _, err := codec.Encode("café"); err == nil {
		t.Fatal("expected ASCII codec to reject non-ASCII text")
	}
	if _, err := codec.Decode([]byte{0x80}); err == nil {
		t.Fatal("expected ASCII codec to reject non-ASCII bytes")
	}
}


func TestVBAFileStringArraysUseConfiguredHostCodec(t *testing.T) {
	codec := testSingleByteTextCodec{}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{-1}, runtime.String("café")); err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{0}, runtime.String("A")); err != nil {
		t.Fatal(err)
	}
	encoded, err := encodeVBAFileArrayWithCodec(array, codec)
	if err != nil {
		t.Fatalf("encode Binary String array: %v", err)
	}
	if want := []byte{'c', 'a', 'f', 0xe9, 'A'}; !bytes.Equal(encoded, want) {
		t.Fatalf("Binary String array bytes = %x, want %x", encoded, want)
	}
	destination, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	_ = destination.SetArrayAt([]int64{-1}, runtime.String("????"))
	_ = destination.SetArrayAt([]int64{0}, runtime.String("A"))
	decoded, err := decodeVBAFileArrayWithCodec(destination, encoded, codec)
	if err != nil {
		t.Fatalf("decode Binary String array: %v", err)
	}
	for _, item := range []struct{ index int64; want string }{{-1, "café"}, {0, "A"}} {
		value, getErr := decoded.ArrayAt([]int64{item.index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if got, _ := value.Text(); got != item.want {
			t.Errorf("array(%d) = %q, want %q", item.index, got, item.want)
		}
	}

	randomBytes, err := encodeVBAFileDynamicArrayWithCodec(array, runtime.StringKind, 0, codec)
	if err != nil {
		t.Fatalf("encode Random dynamic String array: %v", err)
	}
	randomDecoded, err := decodeVBAFileDynamicArrayWithCodec(runtime.String(""), randomBytes, codec)
	if err != nil {
		t.Fatalf("decode Random dynamic String array: %v", err)
	}
	for _, item := range []struct{ index int64; want string }{{-1, "café"}, {0, "A"}} {
		value, getErr := randomDecoded.ArrayAt([]int64{item.index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if got, _ := value.Text(); got != item.want {
			t.Errorf("dynamic array(%d) = %q, want %q", item.index, got, item.want)
		}
	}
}


func TestVBAWindows1252FileTextCodecRoundTripAndRejectsUndefinedMappings(t *testing.T) {
	codec := VBAWindows1252FileTextCodec{}
	value := "€ café — ™"
	encoded, err := codec.Encode(value)
	if err != nil {
		t.Fatal(err)
	}
	if want := []byte{0x80, ' ', 'c', 'a', 'f', 0xe9, ' ', 0x97, ' ', 0x99}; !bytes.Equal(encoded, want) {
		t.Fatalf("Windows-1252 bytes = %x, want %x", encoded, want)
	}
	decoded, err := codec.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded != value {
		t.Fatalf("Windows-1252 decoded = %q, want %q", decoded, value)
	}
	if _, err := codec.Encode("emoji 😀"); err == nil {
		t.Fatal("expected Windows-1252 to reject an unmappable supplementary character")
	}
	if _, err := codec.Decode([]byte{0x81}); err == nil {
		t.Fatal("expected Windows-1252 decoder to reject an undefined byte")
	}
}


func TestVBAWindows1251FileTextCodecRoundTripsCompleteByteTable(t *testing.T) {
	codec := VBAWindows1251FileTextCodec{}
	for value := 0; value <= 0xff; value++ {
		encoded := []byte{byte(value)}
		decoded, err := codec.Decode(encoded)
		if value == 0x98 {
			if err == nil {
				t.Fatal("Windows-1251 undefined byte 0x98 was accepted")
			}
			continue
		}
		if err != nil {
			t.Fatalf("decode byte 0x%02x: %v", value, err)
		}
		reencoded, err := codec.Encode(decoded)
		if err != nil {
			t.Fatalf("encode decoded byte 0x%02x (%q): %v", value, decoded, err)
		}
		if !bytes.Equal(reencoded, encoded) {
			t.Fatalf("byte 0x%02x round-tripped as %x", value, reencoded)
		}
	}

	for _, test := range []struct {
		text string
		want []byte
	}{
		{"€", []byte{0x88}},
		{"Ёж", []byte{0xa8, 0xe6}},
		{"Привет", []byte{0xcf, 0xf0, 0xe8, 0xe2, 0xe5, 0xf2}},
		{"я", []byte{0xff}},
		{" ", []byte{0xa0}},
	} {
		encoded, err := codec.Encode(test.text)
		if err != nil {
			t.Fatalf("encode %q: %v", test.text, err)
		}
		if !bytes.Equal(encoded, test.want) {
			t.Errorf("encode %q = %x, want %x", test.text, encoded, test.want)
		}
		decoded, err := codec.Decode(test.want)
		if err != nil || decoded != test.text {
			t.Errorf("decode %x = %q, %v; want %q", test.want, decoded, err, test.text)
		}
	}
	if _, err := codec.Encode("😀"); err == nil {
		t.Fatal("Windows-1251 accepted an unmappable supplementary character")
	}
	if _, err := codec.Decode([]byte{0x98}); err == nil {
		t.Fatal("Windows-1251 accepted undefined byte 0x98")
	}
}


// TestVBAWindows1252FileTextCodecRoundTripsCompleteByteTable checks every
// defined Windows-1252 byte and rejects each of the five undefined C1 slots.
// This guards the complete mapping rather than only a handful of common glyphs.
func TestVBAWindows1252FileTextCodecRoundTripsCompleteByteTable(t *testing.T) {
	codec := VBAWindows1252FileTextCodec{}
	undefined := map[byte]bool{0x81: true, 0x8d: true, 0x8f: true, 0x90: true, 0x9d: true}
	for value := 0; value <= 0xff; value++ {
		encoded := []byte{byte(value)}
		decoded, err := codec.Decode(encoded)
		if undefined[byte(value)] {
			if err == nil {
				t.Errorf("Windows-1252 undefined byte 0x%02x was accepted", value)
			}
			continue
		}
		if err != nil {
			t.Fatalf("decode byte 0x%02x: %v", value, err)
		}
		reencoded, err := codec.Encode(decoded)
		if err != nil {
			t.Fatalf("encode decoded byte 0x%02x (%q): %v", value, decoded, err)
		}
		if !bytes.Equal(reencoded, encoded) {
			t.Errorf("byte 0x%02x round-tripped as %x", value, reencoded)
		}
	}
	for value := range undefined {
		if _, err := codec.Decode([]byte{value}); err == nil {
			t.Errorf("Windows-1252 accepted undefined byte 0x%02x", value)
		}
	}
}

// TestVBAWindows1252FileTextCodecRejectsMalformedAndUnmappableInput verifies
// strict failure behavior and stable byte offsets for malformed host data.
func TestVBAWindows1252FileTextCodecRejectsMalformedAndUnmappableInput(t *testing.T) {
	codec := VBAWindows1252FileTextCodec{}
	for _, test := range []struct {
		name string
		data []byte
		want string
	}{
		{name: "undefined 0x81 after prefix", data: []byte{'A', 0x81}, want: "offset 1"},
		{name: "undefined 0x8d after prefix", data: []byte{'A', 0x8d}, want: "offset 1"},
		{name: "undefined 0x8f after prefix", data: []byte{'A', 0x8f}, want: "offset 1"},
		{name: "undefined 0x90 after prefix", data: []byte{'A', 0x90}, want: "offset 1"},
		{name: "undefined 0x9d after prefix", data: []byte{'A', 0x9d}, want: "offset 1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			decoded, err := codec.Decode(test.data)
			if err == nil {
				t.Fatalf("Decode(%x) = %q, want an undefined-byte error", test.data, decoded)
			}
			if decoded != "" {
				t.Fatalf("Decode(%x) returned partial text %q on error", test.data, decoded)
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Decode(%x) error = %v, want %q", test.data, err, test.want)
			}
		})
	}
	for _, value := range []string{"😀", "Ā", "漢"} {
		if encoded, err := codec.Encode(value); err == nil {
			t.Errorf("Encode(%q) = %x, want an unmappable-character error", value, encoded)
		}
	}
	if encoded, err := codec.Encode(string([]byte{0xff})); err == nil {
		t.Errorf("Encode(invalid UTF-8) = %x, want a UTF-8 validation error", encoded)
	}
}

func TestVBAWindows1251FileTextCodecRejectsMalformedAndUnmappableInput(t *testing.T) {
	codec := VBAWindows1251FileTextCodec{}
	decoded, err := codec.Decode([]byte{'A', 0x98})
	if err == nil {
		t.Fatal("Windows-1251 accepted undefined byte 0x98 after valid input")
	}
	if decoded != "" {
		t.Fatalf("Decode returned partial text %q after an undefined byte", decoded)
	}
	if !strings.Contains(err.Error(), "offset 1") {
		t.Fatalf("Decode error = %v, want byte offset 1", err)
	}
	for _, value := range []string{"😀", "漢", "Ā"} {
		if encoded, err := codec.Encode(value); err == nil {
			t.Errorf("Encode(%q) = %x, want an unmappable-character error", value, encoded)
		}
	}
	if encoded, err := codec.Encode(string([]byte{0xff})); err == nil {
		t.Errorf("Encode(invalid UTF-8) = %x, want a UTF-8 validation error", encoded)
	}
}

// TestVBAWindows1250FileTextCodecRoundTripsCompleteByteTable verifies every
// defined Windows-1250 byte and rejects the five undefined C1 positions.
func TestVBAWindows1250FileTextCodecRoundTripsCompleteByteTable(t *testing.T) {
	codec := VBAWindows1250FileTextCodec{}
	undefined := map[byte]bool{0x81: true, 0x83: true, 0x88: true, 0x90: true, 0x98: true}
	for value := 0; value <= 0xff; value++ {
		encoded := []byte{byte(value)}
		decoded, err := codec.Decode(encoded)
		if undefined[byte(value)] {
			if err == nil {
				t.Errorf("Windows-1250 undefined byte 0x%02x was accepted", value)
			}
			continue
		}
		if err != nil {
			t.Fatalf("decode byte 0x%02x: %v", value, err)
		}
		reencoded, err := codec.Encode(decoded)
		if err != nil {
			t.Fatalf("encode decoded byte 0x%02x (%q): %v", value, decoded, err)
		}
		if !bytes.Equal(reencoded, encoded) {
			t.Errorf("byte 0x%02x round-tripped as %x", value, reencoded)
		}
	}

	for _, test := range []struct {
		text string
		want []byte
	}{
		{"€", []byte{0x80}},
		{"ĄŻ", []byte{0xa5, 0xaf}},
		{"Příliš žluťoučký", []byte{0x50, 0xf8, 0xed, 0x6c, 0x69, 0x9a, 0x20, 0x9e, 0x6c, 0x75, 0x9d, 0x6f, 0x75, 0xe8, 0x6b, 0xfd}},
		{" ", []byte{0xa0}},
	} {
		encoded, err := codec.Encode(test.text)
		if err != nil {
			t.Fatalf("encode %q: %v", test.text, err)
		}
		if !bytes.Equal(encoded, test.want) {
			t.Errorf("encode %q = %x, want %x", test.text, encoded, test.want)
		}
		decoded, err := codec.Decode(test.want)
		if err != nil || decoded != test.text {
			t.Errorf("decode %x = %q, %v; want %q", test.want, decoded, err, test.text)
		}
	}
	if _, err := codec.Encode("😀"); err == nil {
		t.Fatal("Windows-1250 accepted an unmappable supplementary character")
	}
	if decoded, err := codec.Decode([]byte{'A', 0x81}); err == nil || decoded != "" || !strings.Contains(err.Error(), "offset 1") {
		t.Fatalf("undefined byte after prefix decoded as %q, error = %v; want atomic offset-1 failure", decoded, err)
	}
	if _, err := codec.Encode(string([]byte{0xff})); err == nil {
		t.Fatal("Windows-1250 accepted malformed UTF-8")
	}
}



func TestVBAFileDynamicArrayDecoderRejectsMalformedDimensionHeaders(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{
			name: "zero element count",
			data: []byte{
				1, 0, // rank = 1
				0, 0, 0, 0, // invalid zero count
				0, 0, 0, 0, // lower bound = 0
			},
			want: "invalid dynamic array dimension 1 size 0",
		},
		{
			name: "upper bound exceeds VBA Long",
			data: []byte{
				1, 0, // rank = 1
				2, 0, 0, 0, // count = 2
				0xff, 0xff, 0xff, 0x7f, // lower bound = MaxInt32
			},
			want: "upper bound overflows VBA Long",
		},
		{
			name: "truncated rank two descriptor",
			data: []byte{
				2, 0, // rank = 2 requires 18 descriptor bytes
				1, 0, 0, 0, 0, 0, 0, 0, // only first dimension present
			},
			want: "short dynamic array descriptor",
		},
		{
			name: "dimension product overflows uint64",
			data: []byte{
				3, 0, // rank = 3
				0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0x80, // count MaxUint32, lower MinInt32
				0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0x80,
				0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0x80,
			},
			want: "dynamic array element count overflows at dimension 3",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), test.data)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("decode error = %v, want error containing %q", err, test.want)
			}
		})
	}
}


func TestVBAFileDynamicArrayDecoderRankAndLowerBoundBoundaries(t *testing.T) {
	t.Run("rank exceeds VBA SAFEARRAY limit", func(t *testing.T) {
		data := []byte{61, 0}
		if _, _, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), data); err == nil || !strings.Contains(err.Error(), "invalid dynamic array rank 61") {
			t.Fatalf("decode error = %v, want rank-61 validation error", err)
		}
	})

	for _, test := range []struct {
		name  string
		lower int32
	}{
		{name: "minimum signed lower bound", lower: math.MinInt32},
		{name: "maximum signed lower bound", lower: math.MaxInt32},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := make([]byte, 14)
			binary.LittleEndian.PutUint16(data[:2], 1)
			binary.LittleEndian.PutUint32(data[2:6], 1)
			binary.LittleEndian.PutUint32(data[6:10], uint32(test.lower))
			binary.LittleEndian.PutUint32(data[10:14], 42)
			array, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), data)
			if err != nil {
				t.Fatalf("decode valid boundary lower bound %d: %v", test.lower, err)
			}
			if consumed != len(data) {
				t.Fatalf("consumed %d bytes, want %d", consumed, len(data))
			}
			got, err := array.ArrayAt([]int64{int64(test.lower)})
			if err != nil {
				t.Fatal(err)
			}
			if value, _ := got.Int64(); value != 42 {
				t.Fatalf("array(%d) = %d, want 42", test.lower, value)
			}
		})
	}
}


// TestVBAFileDynamicArrayDecoderAcceptsMaximumRankAndRejectsZeroRank pins
// both ends of the descriptor-rank domain and checks every incomplete prefix
// of the largest legal descriptor before any array allocation can occur.
func TestVBAFileDynamicArrayDecoderAcceptsMaximumRankAndRejectsZeroRank(t *testing.T) {
	if _, _, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), []byte{0, 0}); err == nil || !strings.Contains(err.Error(), "invalid dynamic array rank 0") {
		t.Fatalf("zero-rank descriptor error = %v, want rank-0 validation error", err)
	}

	const rank = 60
	descriptor := make([]byte, 2+8*rank)
	binary.LittleEndian.PutUint16(descriptor[:2], rank)
	for i := 0; i < rank; i++ {
		offset := 2 + i*8
		binary.LittleEndian.PutUint32(descriptor[offset:offset+4], 1)
		binary.LittleEndian.PutUint32(descriptor[offset+4:offset+8], 0)
	}
	complete := append(descriptor, 0x2a, 0, 0, 0)
	for cut := 0; cut < len(descriptor); cut++ {
		if _, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), complete[:cut]); err == nil || !strings.Contains(err.Error(), "short dynamic array descriptor") {
			t.Errorf("prefix %d/%d: error = %v, consumed = %d; want short-descriptor error and zero consumption", cut, len(descriptor), err, consumed)
		} else if consumed != 0 {
			t.Errorf("prefix %d/%d consumed %d bytes, want 0", cut, len(descriptor), consumed)
		}
	}

	array, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), complete)
	if err != nil {
		t.Fatalf("decode maximum-rank descriptor: %v", err)
	}
	if consumed != len(complete) {
		t.Fatalf("consumed %d bytes, want %d", consumed, len(complete))
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != rank {
		t.Fatalf("decoded rank = %d, want %d", len(bounds), rank)
	}
	for i, bound := range bounds {
		if bound != (runtime.ArrayBound{Lower: 0, Upper: 0}) {
			t.Errorf("dimension %d bounds = %#v, want [0,0]", i+1, bound)
		}
	}
	value, err := array.ArrayAt(make([]int64, rank))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 42 {
		t.Fatalf("maximum-rank element = %d, err %v; want 42", got, err)
	}
}


// TestVBAFileDynamicArrayDecoderChecksPayloadTruncationAndConsumedBoundary
// verifies that fixed-width element payloads are rejected atomically when
// truncated and that a containing record's following field is not consumed.
func TestVBAFileDynamicArrayDecoderChecksPayloadTruncationAndConsumedBoundary(t *testing.T) {
	descriptor := []byte{
		1, 0, // rank = 1
		1, 0, 0, 0, // one element
		0, 0, 0, 0, // lower bound = 0
	}
	payload := []byte{0x78, 0x56, 0x34, 0x12}
	for cut := 0; cut < len(payload); cut++ {
		data := append(append([]byte(nil), descriptor...), payload[:cut]...)
		_, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), data)
		if err == nil || !strings.Contains(err.Error(), "payload is too short for 1 elements") {
			t.Errorf("payload prefix %d/%d: error = %v, consumed = %d; want short-payload error", cut, len(payload), err, consumed)
		}
		if consumed != 0 {
			t.Errorf("payload prefix %d/%d consumed %d bytes on failure, want 0", cut, len(payload), consumed)
		}
	}

	// The four-byte Long payload is followed by a sentinel field belonging to
	// the enclosing Random record. The consumed-aware decoder must stop first.
	data := append(append([]byte(nil), descriptor...), payload...)
	data = append(data, 0xaa, 0xbb, 0xcc)
	array, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), data)
	if err != nil {
		t.Fatalf("decode complete array followed by sibling field: %v", err)
	}
	if consumed != len(descriptor)+len(payload) {
		t.Fatalf("consumed %d bytes, want array extent %d (excluding sibling field)", consumed, len(descriptor)+len(payload))
	}
	if !bytes.Equal(data[consumed:], []byte{0xaa, 0xbb, 0xcc}) {
		t.Fatalf("sibling field after array = %x, want aabbcc", data[consumed:])
	}
	value, err := array.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 0x12345678 {
		t.Fatalf("decoded Long element = 0x%x, err %v; want 0x12345678", got, err)
	}
}


// TestVBAFileDynamicArrayStringDecoderRejectsTruncationAndPreservesSiblingBytes
// covers the per-element length prefix and payload boundary for Random Strings.
func TestVBAFileDynamicArrayStringDecoderRejectsTruncationAndPreservesSiblingBytes(t *testing.T) {
	descriptor := []byte{1, 0, 1, 0, 0, 0, 0, 0, 0, 0}
	stringRecord := []byte{3, 0, 'v', 'b', 'a'}
	for cut := 0; cut < len(stringRecord); cut++ {
		data := append(append([]byte(nil), descriptor...), stringRecord[:cut]...)
		_, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.String(""), data)
		if err == nil {
			t.Errorf("String record prefix %d/%d accepted, consumed %d bytes", cut, len(stringRecord), consumed)
		}
		if consumed != 0 {
			t.Errorf("String record prefix %d/%d consumed %d bytes on failure, want 0", cut, len(stringRecord), consumed)
		}
	}

	data := append(append([]byte(nil), descriptor...), stringRecord...)
	data = append(data, 0xde, 0xad)
	array, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.String(""), data)
	if err != nil {
		t.Fatalf("decode complete String array followed by sibling field: %v", err)
	}
	if want := len(descriptor) + len(stringRecord); consumed != want {
		t.Fatalf("consumed %d bytes, want String array extent %d", consumed, want)
	}
	if !bytes.Equal(data[consumed:], []byte{0xde, 0xad}) {
		t.Fatalf("sibling field = %x, want dead", data[consumed:])
	}
	value, err := array.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Text(); err != nil || got != "vba" {
		t.Fatalf("decoded String = %q, err %v; want vba", got, err)
	}
}


// TestVBAFileDynamicArrayVariantDecoderRejectsTruncationAndPreservesSiblingBytes
// exercises Variant type descriptors plus their subtype-specific payloads.
func TestVBAFileDynamicArrayVariantDecoderRejectsTruncationAndPreservesSiblingBytes(t *testing.T) {
	descriptor := []byte{1, 0, 1, 0, 0, 0, 0, 0, 0, 0}
	variantPayload, err := encodeVBAFileVariant(runtime.Long(0x12345678), true)
	if err != nil {
		t.Fatalf("encode Variant Long fixture: %v", err)
	}
	for cut := 0; cut < len(variantPayload); cut++ {
		data := append(append([]byte(nil), descriptor...), variantPayload[:cut]...)
		_, consumed, decodeErr := decodeVBAFileDynamicArrayWithConsumed(runtime.Empty(), data)
		if decodeErr == nil {
			t.Errorf("Variant record prefix %d/%d accepted, consumed %d bytes", cut, len(variantPayload), consumed)
		}
		if consumed != 0 {
			t.Errorf("Variant record prefix %d/%d consumed %d bytes on failure, want 0", cut, len(variantPayload), consumed)
		}
	}

	data := append(append([]byte(nil), descriptor...), variantPayload...)
	data = append(data, 0xde, 0xad)
	array, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Empty(), data)
	if err != nil {
		t.Fatalf("decode complete Variant array followed by sibling field: %v", err)
	}
	if want := len(descriptor) + len(variantPayload); consumed != want {
		t.Fatalf("consumed %d bytes, want Variant array extent %d", consumed, want)
	}
	if !bytes.Equal(data[consumed:], []byte{0xde, 0xad}) {
		t.Fatalf("sibling field = %x, want dead", data[consumed:])
	}
	value, err := array.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 0x12345678 || value.Kind() != runtime.LongKind {
		t.Fatalf("decoded Variant element = kind %s value %x err %v; want Long 0x12345678", value.Kind(), got, err)
	}
}


// TestVBAFileDynamicArrayVariantDecoderConsumesMixedSequentialSubtypes
// verifies element-by-element framing when Variant subtypes have different
// payload widths, including a length-prefixed String subtype.
func TestVBAFileDynamicArrayVariantDecoderConsumesMixedSequentialSubtypes(t *testing.T) {
	values := []runtime.Variant{
		runtime.Long(0x12345678),
		runtime.String("vba"),
		runtime.Double(3.25),
		runtime.Boolean(true),
		runtime.Empty(),
	}
	descriptor := []byte{1, 0, byte(len(values)), 0, 0, 0, 0, 0, 0, 0}
	payload := make([]byte, 0)
	for i, value := range values {
		encoded, err := encodeVBAFileVariant(value, true)
		if err != nil {
			t.Fatalf("encode Variant element %d (%s): %v", i, value.Kind(), err)
		}
		payload = append(payload, encoded...)
	}
	for cut := 0; cut < len(payload); cut++ {
		data := append(append([]byte(nil), descriptor...), payload[:cut]...)
		_, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Empty(), data)
		if err == nil {
			t.Errorf("mixed Variant payload prefix %d/%d accepted, consumed %d bytes", cut, len(payload), consumed)
		}
		if consumed != 0 {
			t.Errorf("mixed Variant payload prefix %d/%d consumed %d bytes on failure, want 0", cut, len(payload), consumed)
		}
	}

	data := append(append([]byte(nil), descriptor...), payload...)
	data = append(data, 0xca, 0xfe)
	array, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Empty(), data)
	if err != nil {
		t.Fatalf("decode mixed Variant array: %v", err)
	}
	if want := len(descriptor) + len(payload); consumed != want {
		t.Fatalf("consumed %d bytes, want mixed Variant array extent %d", consumed, want)
	}
	if !bytes.Equal(data[consumed:], []byte{0xca, 0xfe}) {
		t.Fatalf("sibling field = %x, want cafe", data[consumed:])
	}
	for i, want := range values {
		got, err := array.ArrayAt([]int64{int64(i)})
		if err != nil {
			t.Fatalf("read Variant element %d: %v", i, err)
		}
		equal, err := got.Equal(want)
		if err != nil || !equal {
			t.Errorf("Variant element %d = %v, want %v (equal=%v, err=%v)", i, got, want, equal, err)
		}
	}
}


func TestVBAFileDynamicArrayVariantStringCodecBoundaries(t *testing.T) {
	tests := []struct {
		name  string
		value string
		codec VBAFileTextCodec
		want  []byte
	}{
		{name: "zero length", value: "", codec: VBAASCIIFileTextCodec{}, want: []byte{0, 0}},
		{name: "single byte non ASCII", value: "café", codec: testSingleByteTextCodec{}, want: []byte{4, 0, 'c', 'a', 'f', 0xe9}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := encodeVBAFileVariantWithCodec(runtime.String(test.value), true, test.codec)
			if err != nil {
				t.Fatalf("encode Variant String: %v", err)
			}
			if !bytes.Equal(encoded[2:], test.want) {
				t.Fatalf("String payload = %x, want %x", encoded[2:], test.want)
			}
			descriptor := []byte{1, 0, 1, 0, 0, 0, 0, 0, 0, 0}
			for cut := 0; cut < len(encoded); cut++ {
				data := append(append([]byte(nil), descriptor...), encoded[:cut]...)
				_, consumed, err := decodeVBAFileDynamicArrayWithConsumedAndFixedStringSizeWithCodec(runtime.Empty(), data, 0, test.codec)
				if err == nil {
					t.Errorf("Variant String prefix %d/%d accepted, consumed %d", cut, len(encoded), consumed)
				}
				if consumed != 0 {
					t.Errorf("Variant String prefix %d/%d consumed %d on failure, want 0", cut, len(encoded), consumed)
				}
			}
			data := append(append([]byte(nil), descriptor...), encoded...)
			data = append(data, 0xca, 0xfe)
			array, consumed, err := decodeVBAFileDynamicArrayWithConsumedAndFixedStringSizeWithCodec(runtime.Empty(), data, 0, test.codec)
			if err != nil {
				t.Fatalf("decode Variant String array: %v", err)
			}
			if want := len(descriptor) + len(encoded); consumed != want {
				t.Fatalf("consumed %d, want %d", consumed, want)
			}
			if !bytes.Equal(data[consumed:], []byte{0xca, 0xfe}) {
				t.Fatalf("sibling bytes = %x, want cafe", data[consumed:])
			}
			got, err := array.ArrayAt([]int64{0})
			if err != nil {
				t.Fatal(err)
			}
			if text, _ := got.Text(); text != test.value {
				t.Fatalf("decoded String = %q, want %q", text, test.value)
			}
		})
	}
}


func TestVBAFileDynamicArrayFixedStringDecoderBoundaries(t *testing.T) {
	const width = 3
	bounds := []runtime.ArrayBound{{Lower: -2, Upper: 0}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	values := []string{"A", "abcd", ""}
	for i, value := range values {
		if err := array.SetArrayAt([]int64{int64(i - 2)}, runtime.String(value)); err != nil {
			t.Fatalf("set element %d: %v", i, err)
		}
	}
	codec := VBAASCIIFileTextCodec{}
	encoded, err := encodeVBAFileDynamicArrayWithCodec(array, runtime.StringKind, width, codec)
	if err != nil {
		t.Fatalf("encode fixed String dynamic array: %v", err)
	}
	descriptor := []byte{1, 0, 3, 0, 0, 0, 0xfe, 0xff, 0xff, 0xff}
	if !bytes.Equal(encoded[:len(descriptor)], descriptor) {
		t.Fatalf("descriptor = %x, want %x", encoded[:len(descriptor)], descriptor)
	}
	wantPayload := []byte{'A', ' ', ' ', 'a', 'b', 'c', ' ', ' ', ' '}
	if !bytes.Equal(encoded[len(descriptor):], wantPayload) {
		t.Fatalf("fixed String payload = %x, want %x", encoded[len(descriptor):], wantPayload)
	}
	for cut := len(descriptor); cut < len(encoded); cut++ {
		_, consumed, err := decodeVBAFileDynamicArrayWithConsumedAndFixedStringSizeWithCodec(runtime.String(""), encoded[:cut], width, codec)
		if err == nil {
			t.Errorf("fixed String array prefix %d/%d accepted, consumed %d", cut, len(encoded), consumed)
		}
		if consumed != 0 {
			t.Errorf("fixed String array prefix %d/%d consumed %d on failure, want 0", cut, len(encoded), consumed)
		}
	}

	data := append(append([]byte(nil), encoded...), 0xca, 0xfe)
	decoded, consumed, err := decodeVBAFileDynamicArrayWithConsumedAndFixedStringSizeWithCodec(runtime.String(""), data, width, codec)
	if err != nil {
		t.Fatalf("decode fixed String dynamic array: %v", err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed %d bytes, want %d", consumed, len(encoded))
	}
	if !bytes.Equal(data[consumed:], []byte{0xca, 0xfe}) {
		t.Fatalf("sibling bytes = %x, want cafe", data[consumed:])
	}
	wantValues := []string{"A  ", "abc", "   "}
	for i, want := range wantValues {
		got, err := decoded.ArrayAt([]int64{int64(i - 2)})
		if err != nil {
			t.Fatalf("read fixed String element %d: %v", i, err)
		}
		if value, _ := got.Text(); value != want {
			t.Errorf("fixed String element %d = %q, want %q", i, value, want)
		}
	}
}

func TestVBAFileDynamicArrayFixedStringWidthValidation(t *testing.T) {
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{0}, runtime.String("A")); err != nil {
		t.Fatal(err)
	}
	if _, err := encodeVBAFileDynamicArrayWithFixedStringSize(array, runtime.StringKind, maxVBAUDTFixedStringLength+1); err == nil {
		t.Fatal("expected oversized fixed String width to be rejected by encoder")
	}
	if _, _, err := decodeVBAFileDynamicArrayWithConsumedAndFixedStringSize(runtime.String(""), []byte{1, 0, 1, 0, 0, 0, 0, 0, 0, 0}, maxVBAUDTFixedStringLength+1); err == nil {
		t.Fatal("expected oversized fixed String width to be rejected by decoder")
	}
	if _, _, err := decodeVBAFileDynamicArrayWithConsumedAndFixedStringSize(runtime.Long(0), []byte{1, 0, 1, 0, 0, 0, 0, 0, 0, 0}, 1); err == nil {
		t.Fatal("expected fixed String width on non-String elements to be rejected")
	}
}


func TestVBAFileDynamicArrayMultidimensionalFixedStringBoundaries(t *testing.T) {
	const width = 2
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 3, Upper: 4}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	values := []struct {
		index []int64
		text  string
	}{
		{[]int64{-1, 3}, "A"},
		{[]int64{-1, 4}, "BC"},
		{[]int64{0, 3}, "XYZ"},
		{[]int64{0, 4}, ""},
	}
	for _, item := range values {
		if err := array.SetArrayAt(item.index, runtime.String(item.text)); err != nil {
			t.Fatalf("set element at %v: %v", item.index, err)
		}
	}
	codec := VBAASCIIFileTextCodec{}
	encoded, err := encodeVBAFileDynamicArrayWithCodec(array, runtime.StringKind, width, codec)
	if err != nil {
		t.Fatalf("encode two-dimensional fixed String array: %v", err)
	}
	descriptor := []byte{
		2, 0,
		2, 0, 0, 0, 0xff, 0xff, 0xff, 0xff,
		2, 0, 0, 0, 3, 0, 0, 0,
	}
	if !bytes.Equal(encoded[:len(descriptor)], descriptor) {
		t.Fatalf("descriptor = %x, want %x", encoded[:len(descriptor)], descriptor)
	}
	wantPayload := []byte{'A', ' ', 'B', 'C', 'X', 'Y', ' ', ' '}
	if !bytes.Equal(encoded[len(descriptor):], wantPayload) {
		t.Fatalf("payload = %x, want %x", encoded[len(descriptor):], wantPayload)
	}
	for cut := len(descriptor); cut < len(encoded); cut++ {
		_, consumed, err := decodeVBAFileDynamicArrayWithConsumedAndFixedStringSizeWithCodec(runtime.String(""), encoded[:cut], width, codec)
		if err == nil {
			t.Errorf("two-dimensional fixed String prefix %d/%d accepted, consumed %d", cut, len(encoded), consumed)
		}
		if consumed != 0 {
			t.Errorf("two-dimensional fixed String prefix %d/%d consumed %d on failure, want 0", cut, len(encoded), consumed)
		}
	}
	data := append(append([]byte(nil), encoded...), 0xca, 0xfe)
	decoded, consumed, err := decodeVBAFileDynamicArrayWithConsumedAndFixedStringSizeWithCodec(runtime.String(""), data, width, codec)
	if err != nil {
		t.Fatalf("decode two-dimensional fixed String array: %v", err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed %d bytes, want %d", consumed, len(encoded))
	}
	if !bytes.Equal(data[consumed:], []byte{0xca, 0xfe}) {
		t.Fatalf("sibling bytes = %x, want cafe", data[consumed:])
	}
	wantValues := []string{"A ", "BC", "XY", "  "}
	for i, item := range values {
		got, err := decoded.ArrayAt(item.index)
		if err != nil {
			t.Fatalf("read element %v: %v", item.index, err)
		}
		if value, _ := got.Text(); value != wantValues[i] {
			t.Errorf("element %v = %q, want %q", item.index, value, wantValues[i])
		}
	}
}

func TestVBAFileFixedStringDecoderRejectsMalformedHostCodepageData(t *testing.T) {
	_, err := decodeVBAUDTFixedStringWithCodec([]byte{0xff}, testSingleByteTextCodec{})
	if err == nil {
		t.Fatal("expected malformed host-codepage byte to be rejected")
	}
	if _, err := decodeVBAUDTFixedStringWithCodec([]byte{'A'}, nil); err == nil {
		t.Fatal("expected nil host-codepage codec to be rejected")
	}
}


func TestVBAFileFixedArrayDecoderRejectsEveryTruncatedPrefixAtomically(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	destination, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []int64{11, 22, 33} {
		if err := destination.SetArrayAt([]int64{int64(i - 1)}, runtime.Long(int32(value))); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := encodeVBAFileArray(destination)
	if err != nil {
		t.Fatalf("encode fixed Long array: %v", err)
	}
	if len(encoded) != 12 {
		t.Fatalf("encoded size = %d, want 12", len(encoded))
	}
	for cut := 0; cut < len(encoded); cut++ {
		decoded, err := decodeVBAFileArray(destination, encoded[:cut])
		if err == nil {
			t.Errorf("fixed Long array prefix %d/%d accepted as %v", cut, len(encoded), decoded)
			continue
		}
		original, elementsErr := destination.Elements()
		if elementsErr != nil {
			t.Fatal(elementsErr)
		}
		for i, want := range []int64{11, 22, 33} {
			got, _ := original[i].Int64()
			if got != want {
				t.Fatalf("destination mutated after failed decode at prefix %d: element %d = %d, want %d", cut, i, got, want)
			}
		}
	}
	withSibling := append(append([]byte(nil), encoded...), 0xca, 0xfe)
	decoded, err := decodeVBAFileArray(destination, withSibling)
	if err != nil {
		t.Fatalf("decode complete fixed Long array with sibling: %v", err)
	}
	if !bytes.Equal(withSibling[len(encoded):], []byte{0xca, 0xfe}) {
		t.Fatalf("sibling bytes = %x, want cafe", withSibling[len(encoded):])
	}
	gotBounds, err := decoded.ArrayBounds()
	if err != nil || len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("decoded bounds = %+v, err = %v; want %+v", gotBounds, err, bounds)
	}
	got, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int64{11, 22, 33} {
		value, _ := got[i].Int64()
		if value != want {
			t.Errorf("decoded element %d = %d, want %d", i, value, want)
		}
	}
}


func TestVBAFileFloatingPointCodecsPreserveIEEE754SpecialBitPatterns(t *testing.T) {
	tests := []struct {
		name string
		kind runtime.Kind
		data []byte
	}{
		{"Single negative zero", runtime.SingleKind, []byte{0, 0, 0, 0x80}},
		{"Single positive infinity", runtime.SingleKind, []byte{0, 0, 0x80, 0x7f}},
		{"Single NaN payload", runtime.SingleKind, []byte{0x45, 0x23, 0xc1, 0x7f}},
		{"Double negative zero", runtime.DoubleKind, []byte{0, 0, 0, 0, 0, 0, 0, 0x80}},
		{"Double positive infinity", runtime.DoubleKind, []byte{0, 0, 0, 0, 0, 0, 0xf0, 0x7f}},
		{"Double NaN payload", runtime.DoubleKind, []byte{0x45, 0x23, 0x01, 0, 0, 0, 0xf8, 0x7f}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value, consumed, err := decodeVBAFileValue(test.kind, test.data)
			if err != nil {
				t.Fatalf("decode IEEE-754 payload: %v", err)
			}
			if consumed != len(test.data) {
				t.Fatalf("consumed %d bytes, want %d", consumed, len(test.data))
			}
			encoded, err := encodeVBAFileValue(value)
			if err != nil {
				t.Fatalf("re-encode IEEE-754 value: %v", err)
			}
			if !bytes.Equal(encoded, test.data) {
				t.Fatalf("round-trip bits = %x, want exact original %x", encoded, test.data)
			}
		})
	}
}


// TestVBAFileBooleanScalarPayloadAcceptsOnlyCanonicalOLEValues exhausts the
// complete 16-bit scalar Boolean payload domain. MS-VBAL's file representation
// is OLE Automation Boolean: only 0x0000 (False) and 0xffff (True) are valid.
func TestVBAFileBooleanScalarPayloadAcceptsOnlyCanonicalOLEValues(t *testing.T) {
	for raw := uint32(0); raw <= 0xffff; raw++ {
		data := []byte{byte(raw), byte(raw >> 8), 0xfa, 0xce}
		value, consumed, err := decodeVBAFileValue(runtime.BooleanKind, data)
		wantValid := raw == 0 || raw == 0xffff
		if !wantValid {
			if err == nil {
				t.Errorf("Boolean payload 0x%04x accepted as %v", raw, value)
			}
			if consumed != 0 {
				t.Errorf("invalid Boolean payload 0x%04x consumed %d bytes, want 0", raw, consumed)
			}
			continue
		}
		if err != nil {
			t.Errorf("canonical Boolean payload 0x%04x rejected: %v", raw, err)
			continue
		}
		if consumed != 2 {
			t.Errorf("canonical Boolean payload 0x%04x consumed %d bytes, want 2", raw, consumed)
		}
		got, boolErr := value.Bool()
		want := raw == 0xffff
		if boolErr != nil || got != want {
			t.Errorf("payload 0x%04x decoded as %v, err %v; want %v", raw, got, boolErr, want)
			continue
		}
		encoded, encodeErr := encodeVBAFileValue(value)
		wantBytes := []byte{byte(raw), byte(raw >> 8)}
		if encodeErr != nil || !bytes.Equal(encoded, wantBytes) {
			t.Errorf("payload 0x%04x re-encoded as %x, err %v; want %x", raw, encoded, encodeErr, wantBytes)
		}
		if !bytes.Equal(data[consumed:], []byte{0xfa, 0xce}) {
			t.Errorf("payload 0x%04x consumed following bytes: %x", raw, data[consumed:])
		}
	}
}


// TestVBAFileErrorScalarPreservesHRESULTBitPatterns verifies that Binary
// scalar Error values are the raw four-byte HRESULT payload, including signed
// boundary values; the codec must not reinterpret the high bit as a magnitude.
func TestVBAFileErrorScalarPreservesHRESULTBitPatterns(t *testing.T) {
	for _, code := range []int32{math.MinInt32, -1, 0, 1, math.MaxInt32, -2146828283} {
		value := runtime.ErrorValue(code)
		encoded, err := encodeVBAFileValue(value)
		if err != nil {
			t.Fatalf("encode Error(%d): %v", code, err)
		}
		want := make([]byte, 4)
		binary.LittleEndian.PutUint32(want, uint32(code))
		if !bytes.Equal(encoded, want) {
			t.Errorf("Error(%d) encoded as %x, want little-endian HRESULT %x", code, encoded, want)
			continue
		}
		decoded, consumed, err := decodeVBAFileValue(runtime.ErrorKind, encoded)
		if err != nil {
			t.Fatalf("decode Error(%d): %v", code, err)
		}
		if consumed != 4 {
			t.Errorf("Error(%d) consumed %d bytes, want 4", code, consumed)
		}
		got, err := decoded.ErrorCode()
		if err != nil || got != code {
			t.Errorf("decoded Error code = %d, err %v; want %d", got, err, code)
		}
		reencoded, err := encodeVBAFileValue(decoded)
		if err != nil || !bytes.Equal(reencoded, encoded) {
			t.Errorf("Error(%d) re-encoded as %x, err %v; want %x", code, reencoded, err, encoded)
		}
	}
}


// TestVBAFileLongLongCodecCoversSigned64BitBoundaries verifies the complete
// signed-width endpoints and adjacent values of the LongLong wire scalar.
func TestVBAFileLongLongCodecCoversSigned64BitBoundaries(t *testing.T) {
	for _, raw := range []int64{math.MinInt64, math.MinInt64 + 1, -1, 0, 1, math.MaxInt64 - 1, math.MaxInt64} {
		encoded, err := encodeVBAFileValue(runtime.LongLong(raw))
		if err != nil {
			t.Fatalf("encode LongLong(%d): %v", raw, err)
		}
		want := make([]byte, 8)
		binary.LittleEndian.PutUint64(want, uint64(raw))
		if !bytes.Equal(encoded, want) {
			t.Errorf("LongLong(%d) encoded as %x, want %x", raw, encoded, want)
			continue
		}
		decoded, consumed, err := decodeVBAFileValue(runtime.LongLongKind, encoded)
		if err != nil {
			t.Fatalf("decode LongLong(%d): %v", raw, err)
		}
		got, valueErr := decoded.Int64()
		if valueErr != nil || got != raw || consumed != 8 {
			t.Errorf("LongLong(%d) decoded as %d, consumed %d, err %v", raw, got, consumed, valueErr)
			continue
		}
		reencoded, err := encodeVBAFileValue(decoded)
		if err != nil || !bytes.Equal(reencoded, encoded) {
			t.Errorf("LongLong(%d) re-encoded as %x, err %v; want %x", raw, reencoded, err, encoded)
		}
	}
}

// TestRandomVariantArrayAllScalarSubtypesRoundTrip exercises every scalar
// Variant descriptor in one fixed-size top-level array. The array has no
// dimension descriptor in the file stream; each element owns its VarType
// descriptor and Random String length prefix.
func TestRandomVariantArrayAllScalarSubtypesRoundTrip(t *testing.T) {
	values := []runtime.Variant{
		runtime.Empty(),
		runtime.Null(),
		runtime.Byte(0xfe),
		runtime.Integer(-123),
		runtime.Long(456789),
		runtime.Single(1.25),
		runtime.Double(-2.5),
		runtime.Currency(-123456),
		runtime.Date(time.Date(2024, 3, 14, 0, 0, 0, 0, time.UTC)),
		runtime.String("mixed"),
		runtime.ErrorValue(13),
		runtime.Boolean(true),
		mustVBAFileTestDecimal(t, "123.45"),
		runtime.LongLong(1<<40 + 7),
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -6, Upper: 7}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range values {
		if err := array.SetArrayAt([]int64{int64(i - 6)}, value); err != nil {
			t.Fatalf("set element %d: %v", i, err)
		}
	}

	encoded, err := encodeVBAFileVariantArrayElements(array, true)
	if err != nil {
		t.Fatalf("encode Random Variant array: %v", err)
	}
	var wantWire []byte
	for i, value := range values {
		part, encodeErr := encodeVBAFileVariant(value, true)
		if encodeErr != nil {
			t.Fatalf("encode element %d: %v", i, encodeErr)
		}
		wantWire = append(wantWire, part...)
	}
	if !bytes.Equal(encoded, wantWire) {
		t.Fatalf("Variant array wire = %x, want concatenated per-element records %x", encoded, wantWire)
	}
	for cut := 0; cut < len(encoded); cut++ {
		if _, decodeErr := decodeVBAFileVariantArrayInto(array, encoded[:cut], true); decodeErr == nil {
			t.Errorf("truncated Random Variant array prefix %d/%d was accepted", cut, len(encoded))
		}
	}
	decoded, err := decodeVBAFileVariantArrayInto(array, encoded, true)
	if err != nil {
		t.Fatalf("decode Random Variant array: %v", err)
	}
	got, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(values) {
		t.Fatalf("decoded element count = %d, want %d", len(got), len(values))
	}
	for i, want := range values {
		if got[i].Kind() != want.Kind() {
			t.Errorf("element %d kind = %s, want %s", i, got[i].Kind(), want.Kind())
			continue
		}
		equal, equalErr := got[i].Equal(want)
		if equalErr != nil || !equal {
			t.Errorf("element %d decoded as %v, want %v (equal=%v, err=%v)", i, got[i], want, equal, equalErr)
		}
	}
	bounds, err := decoded.ArrayBounds()
	if err != nil || len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -6, Upper: 7}) {
		t.Fatalf("decoded bounds = %+v, err = %v; want [-6, 7]", bounds, err)
	}
}

// TestBinaryVariantArrayAllScalarSubtypesRoundTrip exercises the complete
// scalar Variant descriptor set in Binary mode. The String destination is
// pre-sized because Binary Variant String payloads carry no length prefix.
func TestBinaryVariantArrayAllScalarSubtypesRoundTrip(t *testing.T) {
	values := []runtime.Variant{
		runtime.Empty(),
		runtime.Null(),
		runtime.Byte(0xfe),
		runtime.Integer(-123),
		runtime.Long(456789),
		runtime.Single(1.25),
		runtime.Double(-2.5),
		runtime.Currency(-123456),
		runtime.Date(time.Date(2024, 3, 14, 0, 0, 0, 0, time.UTC)),
		runtime.String("mixed"),
		runtime.ErrorValue(13),
		runtime.Boolean(true),
		mustVBAFileTestDecimal(t, "123.45"),
		runtime.LongLong(1<<40 + 7),
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -6, Upper: 7}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range values {
		if err := array.SetArrayAt([]int64{int64(i - 6)}, value); err != nil {
			t.Fatalf("set element %d: %v", i, err)
		}
	}

	encoded, err := encodeVBAFileVariantArrayElements(array, false)
	if err != nil {
		t.Fatalf("encode Binary Variant array: %v", err)
	}
	var wantWire []byte
	for i, value := range values {
		part, encodeErr := encodeVBAFileVariant(value, false)
		if encodeErr != nil {
			t.Fatalf("encode element %d: %v", i, encodeErr)
		}
		wantWire = append(wantWire, part...)
	}
	if !bytes.Equal(encoded, wantWire) {
		t.Fatalf("Binary Variant array wire = %x, want concatenated per-element records %x", encoded, wantWire)
	}
	for cut := 0; cut < len(encoded); cut++ {
		if _, decodeErr := decodeVBAFileVariantArrayInto(array, encoded[:cut], false); decodeErr == nil {
			t.Errorf("truncated Binary Variant array prefix %d/%d was accepted", cut, len(encoded))
		}
	}
	decoded, err := decodeVBAFileVariantArrayInto(array, encoded, false)
	if err != nil {
		t.Fatalf("decode Binary Variant array: %v", err)
	}
	got, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(values) {
		t.Fatalf("decoded element count = %d, want %d", len(got), len(values))
	}
	for i, want := range values {
		if got[i].Kind() != want.Kind() {
			t.Errorf("element %d kind = %s, want %s", i, got[i].Kind(), want.Kind())
			continue
		}
		equal, equalErr := got[i].Equal(want)
		if equalErr != nil || !equal {
			t.Errorf("element %d decoded as %v, want %v (equal=%v, err=%v)", i, got[i], want, equal, equalErr)
		}
	}
	bounds, err := decoded.ArrayBounds()
	if err != nil || len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -6, Upper: 7}) {
		t.Fatalf("decoded bounds = %+v, err = %v; want [-6, 7]", bounds, err)
	}
}




func TestAdditionalWindowsANSIFileTextCodecsRoundTripCompleteByteTables(t *testing.T) {
	tests := []struct {
		name string
		codec VBAFileTextCodec
		want map[byte]string
	}{
		{name: "Windows-1253", codec: VBAWindows1253FileTextCodec{}, want: map[byte]string{0xc1: "Α", 0xe1: "α", 0xa2: "Ά"}},
		{name: "Windows-1254", codec: VBAWindows1254FileTextCodec{}, want: map[byte]string{0xd0: "Ğ", 0xdd: "İ", 0xfd: "ı"}},
		{name: "Windows-1257", codec: VBAWindows1257FileTextCodec{}, want: map[byte]string{0xc0: "Ą", 0xc1: "Į", 0xe0: "ą"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for value := 0; value < 256; value++ {
				input := []byte{byte(value)}
				decoded, err := tt.codec.Decode(input)
				if err != nil {
					if decoded != "" {
						t.Fatalf("Decode(%02x) returned partial text %q with error %v", value, decoded, err)
					}
					continue // Undefined code-page bytes must fail atomically.
				}
				encoded, err := tt.codec.Encode(decoded)
				if err != nil {
					t.Fatalf("Encode(Decode(%02x)=%q): %v", value, decoded, err)
				}
				if !bytes.Equal(encoded, input) {
					t.Fatalf("round trip byte %02x = %x, want %x (text %q)", value, encoded, input, decoded)
				}
			}
			for value, want := range tt.want {
				got, err := tt.codec.Decode([]byte{value})
				if err != nil || got != want {
					t.Errorf("Decode(%02x) = %q, %v; want %q", value, got, err, want)
				}
			}
			if _, err := tt.codec.Encode("漢"); err == nil {
				t.Error("Encode(unmappable character) succeeded")
			}
			if _, err := tt.codec.Encode(string([]byte{0xff})); err == nil {
				t.Error("Encode(invalid UTF-8) succeeded")
			}
		})
	}
}


func TestRandomDynamicArrayEncoderAcceptsMaximumProtocolRank(t *testing.T) {
	// The Random dynamic-array descriptor supports at most 60 dimensions.
	// Use a single element in each dimension so the test isolates descriptor
	// rank and wire layout rather than large allocation behavior.
	bounds := make([]runtime.ArrayBound, 60)
	for dimension := range bounds {
		bounds[dimension] = runtime.ArrayBound{Lower: int64(dimension - 30), Upper: int64(dimension - 30)}
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(0x12345678))
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := encodeVBAFileDynamicArray(array, runtime.LongKind)
	if err != nil {
		t.Fatalf("encode 60-dimensional Random array: %v", err)
	}
	wantLength := 2 + 8*60 + 4
	if len(encoded) != wantLength {
		t.Fatalf("encoded 60-dimensional array length = %d, want %d", len(encoded), wantLength)
	}
	if got := binary.LittleEndian.Uint16(encoded[:2]); got != 60 {
		t.Fatalf("encoded rank = %d, want 60", got)
	}
	for dimension, bound := range bounds {
		offset := 2 + dimension*8
		if got := binary.LittleEndian.Uint32(encoded[offset : offset+4]); got != 1 {
			t.Errorf("dimension %d element count = %d, want 1", dimension+1, got)
		}
		if got := int32(binary.LittleEndian.Uint32(encoded[offset+4 : offset+8])); got != int32(bound.Lower) {
			t.Errorf("dimension %d lower bound = %d, want %d", dimension+1, got, bound.Lower)
		}
	}
	if got := binary.LittleEndian.Uint32(encoded[len(encoded)-4:]); got != 0x12345678 {
		t.Fatalf("encoded scalar payload = %#x, want %#x", got, uint32(0x12345678))
	}

	decoded, consumed, err := decodeVBAFileDynamicArrayWithConsumed(runtime.Long(0), encoded)
	if err != nil {
		t.Fatalf("decode maximum-rank encoder output: %v", err)
	}
	if consumed != len(encoded) {
		t.Fatalf("decoded bytes consumed = %d, want %d", consumed, len(encoded))
	}
	decodedBounds, err := decoded.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(decodedBounds) != len(bounds) {
		t.Fatalf("decoded rank = %d, want %d", len(decodedBounds), len(bounds))
	}
	for dimension, want := range bounds {
		if decodedBounds[dimension] != want {
			t.Errorf("decoded dimension %d bounds = %#v, want %#v", dimension+1, decodedBounds[dimension], want)
		}
	}
}


func TestRandomDynamicArrayEncoderRejectsRankAboveProtocolMaximum(t *testing.T) {
	// Keep the descriptor just one dimension beyond the supported 60-rank
	// boundary, with a single element per dimension to isolate rank validation.
	bounds := make([]runtime.ArrayBound, 61)
	for dimension := range bounds {
		bounds[dimension] = runtime.ArrayBound{Lower: int64(dimension), Upper: int64(dimension)}
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Long(1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := encodeVBAFileDynamicArray(array, runtime.LongKind); err == nil {
		t.Fatal("expected 61-dimensional Random array to be rejected")
	}
}
