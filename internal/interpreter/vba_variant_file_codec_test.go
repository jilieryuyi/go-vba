package interpreter

import (
	"bytes"
	"encoding/binary"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestDeclaredVariantMetadataIsIndependentOfCurrentSubtype(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareVariant("value", runtime.Long(42), false); err != nil {
		t.Fatal(err)
	}
	declared, err := env.IsDeclaredVariant("VALUE")
	if err != nil || !declared {
		t.Fatalf("IsDeclaredVariant = %v, %v; want true", declared, err)
	}
	if err := env.Assign("value", runtime.String("text"), 0); err != nil {
		t.Fatal(err)
	}
	declared, err = env.IsDeclaredVariant("value")
	if err != nil || !declared {
		t.Fatalf("metadata changed after assignment: %v, %v", declared, err)
	}

	child := NewChildEnvironment(env)
	if err := child.BindReference("alias", mustFindVariable(t, env, "value")); err != nil {
		t.Fatal(err)
	}
	declared, err = child.IsDeclaredVariant("alias")
	if err != nil || !declared {
		t.Fatalf("ByRef alias lost declaration metadata: %v, %v", declared, err)
	}
}

func mustFindVariable(t *testing.T, env *Environment, name string) *variable {
	t.Helper()
	cell, err := env.findVariable(name)
	if err != nil {
		t.Fatal(err)
	}
	return cell
}

func TestVBAFileVariantByteDescriptorRoundTrip(t *testing.T) {
	encoded, err := encodeVBAFileVariant(runtime.Byte(0xfe), false)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x12, 0x00, 0xfe}
	if !bytes.Equal(encoded, want) {
		t.Fatalf("Binary Variant Byte = %x, want %x", encoded, want)
	}
	decoded, consumed, err := decodeVBAFileVariant(runtime.Empty(), encoded, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decoded.Uint64()
	if err != nil || got != 0xfe || consumed != len(encoded) {
		t.Fatalf("decoded Byte = %d, consumed %d, err %v; want 254 and %d bytes", got, consumed, err, len(encoded))
	}
}

func TestVBAFileVariantNumericDescriptorRoundTrip(t *testing.T) {
	value := runtime.Long(123456)
	encoded, err := encodeVBAFileVariant(value, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint16(encoded[:2]); got != 0x0003 {
		t.Fatalf("descriptor = 0x%04x, want Long (0x0003)", got)
	}
	decoded, consumed, err := decodeVBAFileVariant(runtime.Empty(), encoded, false)
	if err != nil {
		t.Fatal(err)
	}
	number, err := decoded.Int64()
	if err != nil || number != 123456 || consumed != len(encoded) {
		t.Fatalf("decoded = %v, consumed %d, err %v", number, consumed, err)
	}
}


func TestVBAFileVariantStringArrayUsesModeSpecificLengthDescriptors(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	makeArray := func(values []string) runtime.Variant {
		t.Helper()
		array, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
		if err != nil { t.Fatal(err) }
		for i, value := range values {
			if err := array.SetArrayAt([]int64{int64(i - 1)}, runtime.String(value)); err != nil {
				t.Fatal(err)
			}
		}
		return array
	}
	values := []string{"a", "hello"}
	for _, test := range []struct {
		name string
		random bool
		want []byte
	}{
		{name: "Binary", want: []byte{0x08, 0x00, 'a', 0x08, 0x00, 'h', 'e', 'l', 'l', 'o'}},
		{name: "Random", random: true, want: []byte{0x08, 0x00, 0x01, 0x00, 'a', 0x08, 0x00, 0x05, 0x00, 'h', 'e', 'l', 'l', 'o'}},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := makeArray(values)
			encoded, err := encodeVBAFileVariantArrayElements(source, test.random)
			if err != nil { t.Fatal(err) }
			if !bytes.Equal(encoded, test.want) {
				t.Fatalf("encoded Variant String array = %x, want %x", encoded, test.want)
			}
			destination := makeArray([]string{"x", "xxxxx"})
			decoded, err := decodeVBAFileVariantArrayInto(destination, encoded, test.random)
			if err != nil { t.Fatal(err) }
			for i, want := range values {
				got, getErr := decoded.ArrayAt([]int64{int64(i - 1)})
				if getErr != nil { t.Fatal(getErr) }
				text, textErr := got.Text()
				if textErr != nil || text != want {
					t.Errorf("decoded element %d = %q, err %v; want %q", i, text, textErr, want)
				}
			}
			for end := 0; end < len(test.want); end++ {
				truncated := append([]byte(nil), test.want[:end]...)
				if _, decodeErr := decodeVBAFileVariantArrayInto(destination, truncated, test.random); decodeErr == nil {
					t.Errorf("accepted truncated %s Variant String array prefix %d/%d", test.name, end, len(test.want))
				}
			}
		})
	}
}


func TestVBAFileVariantStringArrayMultidimensionalRoundTripAndFailureAtomicity(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: 1, Upper: 2}, {Lower: -1, Upper: 0}}
	makeArray := func(values []string) runtime.Variant {
		t.Helper()
		array, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
		if err != nil { t.Fatal(err) }
		coordinates := [][]int64{{1, -1}, {1, 0}, {2, -1}, {2, 0}}
		for i, value := range values {
			if err := array.SetArrayAt(coordinates[i], runtime.String(value)); err != nil { t.Fatal(err) }
		}
		return array
	}
	values := []string{"a", "bc", "def", "ghij"}
	for _, random := range []bool{false, true} {
		name := "Binary"
		if random { name = "Random" }
		t.Run(name, func(t *testing.T) {
			source := makeArray(values)
			encoded, err := encodeVBAFileVariantArrayElements(source, random)
			if err != nil { t.Fatal(err) }
			destination := makeArray([]string{"x", "xx", "xxx", "xxxx"})
			decoded, err := decodeVBAFileVariantArrayInto(destination, encoded, random)
			if err != nil { t.Fatal(err) }
			coordinates := [][]int64{{1, -1}, {1, 0}, {2, -1}, {2, 0}}
			for i, coordinate := range coordinates {
				got, getErr := decoded.ArrayAt(coordinate)
				if getErr != nil { t.Fatal(getErr) }
				text, textErr := got.Text()
				if textErr != nil || text != values[i] {
					t.Errorf("element %v = %q, err %v; want %q", coordinate, text, textErr, values[i])
				}
			}

			// Fail while decoding the final element. The returned value must
			// not expose the successfully decoded prefix as a partial array.
			truncated := append([]byte(nil), encoded[:len(encoded)-1]...)
			if _, err := decodeVBAFileVariantArrayInto(destination, truncated, random); err == nil {
				t.Fatal("expected truncated final Variant array element to fail")
			}
			for i, coordinate := range coordinates {
				got, getErr := destination.ArrayAt(coordinate)
				if getErr != nil { t.Fatal(getErr) }
				text, textErr := got.Text()
				want := []string{"x", "xx", "xxx", "xxxx"}[i]
				if textErr != nil || text != want {
					t.Errorf("destination element %v mutated to %q, err %v; want original %q", coordinate, text, textErr, want)
				}
			}
		})
	}
}


func TestVBAFileVariantStringArraysRemainAdjacentRecords(t *testing.T) {
	makeArray := func(values ...string) runtime.Variant {
		t.Helper()
		array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -2, Upper: int64(len(values)-3)}}, runtime.Empty())
		if err != nil { t.Fatal(err) }
		for i, value := range values {
			if err := array.SetArrayAt([]int64{int64(i-2)}, runtime.String(value)); err != nil { t.Fatal(err) }
		}
		return array
	}
	first := makeArray("first", "record")
	second := makeArray("next", "record", "payload")
	for _, random := range []bool{false, true} {
		name := "Binary"
		if random { name = "Random" }
		t.Run(name, func(t *testing.T) {
			firstBytes, err := encodeVBAFileVariantArrayElements(first, random)
			if err != nil { t.Fatal(err) }
			secondBytes, err := encodeVBAFileVariantArrayElements(second, random)
			if err != nil { t.Fatal(err) }
			stream := append(append([]byte(nil), firstBytes...), secondBytes...)
			// Binary Variant Strings have no per-value length prefix: Get uses
			// each destination String's declared width. Keep the destination
			// element widths aligned with the encoded record while Random mode
			// continues to use its on-stream length descriptors.
			gotFirst, err := decodeVBAFileVariantArrayInto(makeArray("xxxxx", "xxxxxx"), stream[:len(firstBytes)], random)
			if err != nil { t.Fatalf("decode first adjacent record: %v", err) }
			gotSecond, err := decodeVBAFileVariantArrayInto(makeArray("xxxx", "xxxxxx", "xxxxxxx"), stream[len(firstBytes):], random)
			if err != nil { t.Fatalf("decode second adjacent record: %v", err) }
			for _, check := range []struct{ value runtime.Variant; want []string }{
				{gotFirst, []string{"first", "record"}},
				{gotSecond, []string{"next", "record", "payload"}},
			} {
				for i, want := range check.want {
					item, getErr := check.value.ArrayAt([]int64{int64(i-2)})
					if getErr != nil { t.Fatal(getErr) }
					text, textErr := item.Text()
					if textErr != nil || text != want {
						t.Errorf("array element %d = %q, err %v; want %q", i, text, textErr, want)
					}
				}
			}
			if !bytes.Equal(stream[:len(firstBytes)], firstBytes) || !bytes.Equal(stream[len(firstBytes):], secondBytes) {
				t.Fatal("decoding adjacent array records must not alter their encoded byte ranges")
			}
		})
	}
}

func TestVBAFileVariantStringBinaryDescriptorHasNoLengthPrefix(t *testing.T) {
	encoded, err := encodeVBAFileVariant(runtime.String("hello"), false)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x08, 0x00, 'h', 'e', 'l', 'l', 'o'}
	if string(encoded) != string(want) {
		t.Fatalf("Binary Variant String = %v, want %v", encoded, want)
	}
	decoded, consumed, err := decodeVBAFileVariant(runtime.String("hello"), encoded, false)
	if err != nil {
		t.Fatal(err)
	}
	text, err := decoded.Text()
	if err != nil || text != "hello" || consumed != len(encoded) {
		t.Fatalf("decoded = %q, consumed %d, err %v; want %q and %d bytes", text, consumed, err, "hello", len(encoded))
	}
}

func TestVBAFileVariantStringRandomDescriptorAndLength(t *testing.T) {
	encoded, err := encodeVBAFileVariant(runtime.String("hello"), true)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x08, 0x00, 0x05, 0x00, 'h', 'e', 'l', 'l', 'o'}
	if string(encoded) != string(want) {
		t.Fatalf("encoded = %v, want %v", encoded, want)
	}
	decoded, consumed, err := decodeVBAFileVariant(runtime.Empty(), encoded, true)
	if err != nil {
		t.Fatal(err)
	}
	text, err := decoded.Text()
	if err != nil || text != "hello" || consumed != len(encoded) {
		t.Fatalf("decoded = %q, consumed %d, err %v", text, consumed, err)
	}
}

func TestVBAFileVariantRejectsUnknownAndTruncatedDescriptors(t *testing.T) {
	if _, _, err := decodeVBAFileVariant(runtime.Empty(), []byte{0x03}, true); err == nil {
		t.Fatal("expected truncated descriptor error")
	}
	if _, _, err := decodeVBAFileVariant(runtime.Empty(), []byte{0xff, 0x7f}, true); err == nil {
		t.Fatal("expected unknown descriptor error")
	}
	for _, descriptor := range []uint16{0x000a, 0x000b, 0x000e} {
		encoded := []byte{byte(descriptor), byte(descriptor >> 8)}
		if _, _, err := decodeVBAFileVariant(runtime.Empty(), encoded, true); err == nil {
			t.Errorf("descriptor 0x%04x is not a supported MS-VBAL descriptor", descriptor)
		}
	}
	for _, descriptor := range []uint16{0x0009, 0x000c, 0x000d, 0x000f} {
		encoded := []byte{byte(descriptor), byte(descriptor >> 8)}
		if _, _, err := decodeVBAFileVariant(runtime.Empty(), encoded, true); err == nil {
			t.Errorf("descriptor 0x%04x is not a supported VBA Variant subtype", descriptor)
		}
	}
	if _, err := encodeVBAFileVariant(runtime.ObjectValue(struct{}{}), true); err == nil {
		t.Fatal("expected object Variant to be rejected")
	}
}

func TestVBAFileVariantErrorPayloadRoundTrip(t *testing.T) {
	value := runtime.ErrorValue(-2146828283)
	encoded, err := encodeVBAFileVariant(value, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x10, 0x00, 0x05, 0x00, 0x0a, 0x80}
	if string(encoded) != string(want) {
		t.Fatalf("encoded Error = %v, want %v", encoded, want)
	}
	decoded, consumed, err := decodeVBAFileVariant(runtime.Empty(), encoded, false)
	if err != nil {
		t.Fatal(err)
	}
	code, err := decoded.ErrorCode()
	if err != nil || uint32(code) != 0x800A0005 || consumed != len(encoded) {
		t.Fatalf("decoded Error = 0x%08x, consumed %d, err %v", uint32(code), consumed, err)
	}
}

func TestVBAFileVariantDecimalPayloadRoundTrip(t *testing.T) {
	value, err := runtime.Decimal(big.NewRat(12345, 1000))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := encodeVBAFileVariant(value, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x14, 0x00, 0x00, 0x00, 0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x39, 0x30, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	if string(encoded) != string(want) {
		t.Fatalf("encoded Decimal = %v, want %v", encoded, want)
	}
	decoded, consumed, err := decodeVBAFileVariant(runtime.Empty(), encoded, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decoded.DecimalValue()
	if err != nil || got.Cmp(big.NewRat(12345, 1000)) != 0 || consumed != len(encoded) {
		t.Fatalf("decoded Decimal = %v, consumed %d, err %v", got, consumed, err)
	}
}

func TestVBAFileDecimalRejectsInvalidScaleSignAndTruncation(t *testing.T) {
	if _, err := decodeVBAFileDecimal(make([]byte, 15)); err == nil {
		t.Fatal("expected short Decimal payload error")
	}
	invalidScale := make([]byte, 16)
	invalidScale[2] = 29
	if _, err := decodeVBAFileDecimal(invalidScale); err == nil {
		t.Fatal("expected invalid scale error")
	}
	invalidSign := make([]byte, 16)
	invalidSign[3] = 1
	if _, err := decodeVBAFileDecimal(invalidSign); err == nil {
		t.Fatal("expected invalid sign error")
	}
}

func TestVBAFileVariantDescriptorTableMatchesMSVBAL(t *testing.T) {
	tests := []struct {
		name  string
		value runtime.Variant
		want  uint16
	}{
		{"Empty", runtime.Empty(), 0x0000},
		{"Null", runtime.Null(), 0x0001},
		{"Integer", runtime.Integer(7), 0x0002},
		{"Long", runtime.Long(7), 0x0003},
		{"Single", runtime.Single(1.5), 0x0004},
		{"Double", runtime.Double(1.5), 0x0005},
		{"Currency", runtime.Currency(15000), 0x0006},
		{"Date", runtime.Date(time.Date(2024, 3, 14, 0, 0, 0, 0, time.UTC)), 0x0007},
		{"String", runtime.String("x"), 0x0008},
		{"Error", runtime.ErrorValue(13), 0x0010},
		{"Boolean", runtime.Boolean(true), 0x0011},
		{"Byte", runtime.Byte(7), 0x0012},
		{"Decimal", mustVBAFileTestDecimal(t, "1.5"), 0x0014},
		{"LongLong", runtime.LongLong(7), 0x0020},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, mode := range []struct {
				name string
				random bool
			}{
				{name: "Binary"},
				{name: "Random", random: true},
			} {
				t.Run(mode.name, func(t *testing.T) {
					encoded, err := encodeVBAFileVariant(test.value, mode.random)
					if err != nil {
						t.Fatal(err)
					}
					if len(encoded) < 2 {
						t.Fatalf("encoded Variant has %d bytes, want descriptor", len(encoded))
					}
					if got := binary.LittleEndian.Uint16(encoded[:2]); got != test.want {
						t.Fatalf("descriptor = 0x%04x, want 0x%04x", got, test.want)
					}
					destination := test.value
					if mode.random {
						destination = runtime.Empty()
					}
					decoded, consumed, err := decodeVBAFileVariant(destination, encoded, mode.random)
					if err != nil {
						t.Fatal(err)
					}
					if consumed != len(encoded) {
						t.Fatalf("consumed %d bytes, encoded %d", consumed, len(encoded))
					}
					if decoded.Kind() != test.value.Kind() {
						t.Fatalf("decoded kind = %s, want %s", decoded.Kind(), test.value.Kind())
					}
					equal, err := decoded.Equal(test.value)
					if err != nil || !equal {
						t.Fatalf("decoded value = %v, equal=%v, err=%v; want %v", decoded, equal, err, test.value)
					}
				})
			}
		})
	}
}

func TestVBAFileVariantRejectsScalarVariantContainingArray(t *testing.T) {
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetElement(0, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := array.SetElement(1, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	if _, err := encodeVBAFileVariant(array, true); err == nil {
		t.Fatal("expected scalar Variant containing an array to be rejected")
	}
}

func TestVBAFileVariantRejectsByteAndUnsupportedValueKinds(t *testing.T) {
	for _, value := range []runtime.Variant{
		runtime.ObjectValue(struct{}{}),
	} {
		if _, err := encodeVBAFileVariant(value, true); err == nil {
			t.Errorf("encodeVBAFileVariant(%s) succeeded; want unsupported subtype error", value.Kind())
		}
	}
}

func TestVBAFileVariantDescriptorBytesMatchMSVBAL(t *testing.T) {
	tests := []struct {
		kind runtime.Kind
		want uint16
	}{
		{runtime.ErrorKind, 0x10},
		{runtime.BooleanKind, 0x11},
		{runtime.DecimalKind, 0x14},
		{runtime.LongLongKind, 0x20},
	}
	for _, test := range tests {
		if got := vbaVariantTypeDescriptors[test.kind]; got != test.want {
			t.Errorf("%s descriptor = %d (0x%04x), want VARTYPE %d (0x%04x)",
				test.kind, got, got, test.want, test.want)
		}
	}
}

// TestVBAFileVariantStringRecordsAdvanceByTheirEncodedByteLength exercises
// consecutive Variant records. Get must consume exactly the current value so
// the next descriptor is read at the correct file position in both modes.
func TestVBAFileVariantStringRecordsAdvanceByTheirEncodedByteLength(t *testing.T) {
	for _, random := range []bool{false, true} {
		mode := "Binary"
		destination := runtime.String("   ")
		if random {
			mode = "Random"
			destination = runtime.Empty()
		}
		t.Run(mode, func(t *testing.T) {
			first, err := encodeVBAFileVariant(runtime.String("abc"), random)
			if err != nil {
				t.Fatal(err)
			}
			second, err := encodeVBAFileVariant(runtime.Long(99), random)
			if err != nil {
				t.Fatal(err)
			}
			stream := append(append([]byte(nil), first...), second...)

			decodedString, consumed, err := decodeVBAFileVariant(destination, stream, random)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := decodedString.Text(); got != "abc" {
				t.Fatalf("first value = %q, want abc", got)
			}
			if consumed != len(first) {
				t.Fatalf("first record consumed %d bytes, want %d", consumed, len(first))
			}

			decodedLong, nextConsumed, err := decodeVBAFileVariant(runtime.Empty(), stream[consumed:], random)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := decodedLong.Int64(); got != 99 {
				t.Fatalf("second value = %d, want 99", got)
			}
			if nextConsumed != len(second) {
				t.Fatalf("second record consumed %d bytes, want %d", nextConsumed, len(second))
			}
		})
	}
}

func TestVBAFileVariantDescriptorDomainIsExact(t *testing.T) {
	if len(vbaVariantTypeDescriptors) != 14 {
		t.Fatalf("descriptor table has %d entries, want 14", len(vbaVariantTypeDescriptors))
	}
	if len(vbaVariantDescriptorKinds) != len(vbaVariantTypeDescriptors) {
		t.Fatalf("reverse descriptor table has %d entries, want %d", len(vbaVariantDescriptorKinds), len(vbaVariantTypeDescriptors))
	}

	seen := make(map[uint16]runtime.Kind, len(vbaVariantTypeDescriptors))
	for kind, descriptor := range vbaVariantTypeDescriptors {
		if descriptor&0xff00 != 0 {
			t.Errorf("%s descriptor 0x%04x has nonzero reserved high byte", kind, descriptor)
		}
		if previous, exists := seen[descriptor]; exists {
			t.Errorf("descriptor 0x%04x is shared by %s and %s", descriptor, previous, kind)
		}
		seen[descriptor] = kind
		if reverse, ok := vbaVariantDescriptorKinds[descriptor]; !ok || reverse != kind {
			t.Errorf("reverse mapping for %s descriptor 0x%04x = %s, present=%v", kind, descriptor, reverse, ok)
		}
	}

	// The descriptor is an unsigned 16-bit field. Exhausting its entire
	// domain ensures the decoder accepts exactly the normative table and
	// does not accidentally recognize reserved or implementation-specific
	// values through a permissive bit mask.
	for raw := uint32(0); raw <= 0xffff; raw++ {
		descriptor := uint16(raw)
		_, got := vbaVariantDescriptorKinds[descriptor]
		_, want := seen[descriptor]
		if got != want {
			t.Errorf("descriptor 0x%04x recognized=%v, want %v", descriptor, got, want)
		}
	}
}


// TestVBAFileVariantDecoderRecognizesOnlyDeclaredDescriptors exhausts the
// complete 16-bit descriptor domain through the public decode path, rather
// than validating only the lookup table. A sufficiently large zero payload
// keeps every supported fixed-width subtype decodable.
func TestVBAFileVariantDecoderRecognizesOnlyDeclaredDescriptors(t *testing.T) {
	payload := make([]byte, 16)
	for raw := uint32(0); raw <= 0xffff; raw++ {
		descriptor := uint16(raw)
		data := make([]byte, 2+len(payload))
		binary.LittleEndian.PutUint16(data[:2], descriptor)
		copy(data[2:], payload)

		_, _, err := decodeVBAFileVariant(runtime.String(""), data, false)
		_, supported := vbaVariantDescriptorKinds[descriptor]
		if supported && err != nil {
			t.Errorf("supported descriptor 0x%04x rejected: %v", descriptor, err)
		}
		if !supported && err == nil {
			t.Errorf("unsupported descriptor 0x%04x accepted", descriptor)
		}
	}
}


// TestVBAFileVariantBooleanPayloadAcceptsOnlyCanonicalOLEValues exhausts
// the complete 16-bit Boolean payload domain. OLE Automation Boolean uses
// 0x0000 for False and 0xffff for True; other bit patterns are malformed.
func TestVBAFileVariantBooleanPayloadAcceptsOnlyCanonicalOLEValues(t *testing.T) {
	for raw := uint32(0); raw <= 0xffff; raw++ {
		data := []byte{0x11, 0x00, byte(raw), byte(raw >> 8)}
		value, consumed, err := decodeVBAFileVariant(runtime.Empty(), data, false)
		wantValid := raw == 0 || raw == 0xffff
		if wantValid {
			if err != nil {
				t.Errorf("Boolean payload 0x%04x rejected: %v", raw, err)
				continue
			}
			got, valueErr := value.Bool()
			if valueErr != nil || got != (raw == 0xffff) || consumed != len(data) {
				t.Errorf("Boolean payload 0x%04x decoded as %v, consumed %d, err %v", raw, got, consumed, valueErr)
			}
			continue
		}
		if err == nil {
			t.Errorf("noncanonical Boolean payload 0x%04x accepted as %v", raw, value)
		}
	}
}

// TestVBAFileVariantFixedWidthPayloadTruncation checks every short prefix for
// each fixed-width scalar subtype, including the 16-byte Decimal representation.
func TestVBAFileVariantFixedWidthPayloadTruncation(t *testing.T) {
	tests := []struct {
		name string
		desc uint16
		size int
	}{
		{"Integer", 0x0002, 2},
		{"Long", 0x0003, 4},
		{"Single", 0x0004, 4},
		{"Double", 0x0005, 8},
		{"Currency", 0x0006, 8},
		{"Date", 0x0007, 8},
		{"Error", 0x0010, 4},
		{"Boolean", 0x0011, 2},
		{"Byte", 0x0012, 1},
		{"Decimal", 0x0014, 16},
		{"LongLong", 0x0020, 8},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for payloadLength := 0; payloadLength < test.size; payloadLength++ {
				data := make([]byte, 2+payloadLength)
				binary.LittleEndian.PutUint16(data[:2], test.desc)
				_, consumed, err := decodeVBAFileVariant(runtime.Empty(), data, false)
				if err == nil {
					t.Errorf("payload length %d accepted (consumed %d), want truncation error", payloadLength, consumed)
					continue
				}
				if consumed != 0 {
					t.Errorf("truncated payload length %d consumed %d bytes, want 0", payloadLength, consumed)
				}
			}
		})
	}
}


// TestVBAFileVariantRandomStringLengthBoundaries validates the 16-bit
// Random String length descriptor at empty, maximum, over-limit, sentinel,
// and truncated-payload boundaries. The trailing marker must remain outside
// the consumed record even when the input buffer contains subsequent data.
// Empty and Null carry only their two-byte subtype descriptor. They must
// leave the following record untouched in both file modes.
func TestVBAFileVariantEmptyAndNullConsumeDescriptorOnly(t *testing.T) {
	for _, test := range []struct {
		name string
		desc uint16
		want runtime.Variant
	}{
		{name: "Empty", desc: 0x0000, want: runtime.Empty()},
		{name: "Null", desc: 0x0001, want: runtime.Null()},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, random := range []bool{false, true} {
				data := []byte{byte(test.desc), byte(test.desc >> 8), 0xfa, 0xce}
				got, consumed, err := decodeVBAFileVariant(runtime.Empty(), data, random)
				if err != nil {
					t.Fatalf("random=%v: %v", random, err)
				}
				if consumed != 2 {
					t.Fatalf("random=%v consumed %d bytes, want descriptor width 2", random, consumed)
				}
				if equal, equalErr := got.Equal(test.want); equalErr != nil || !equal {
					t.Fatalf("random=%v decoded %v, want %v (equal=%v, err=%v)", random, got, test.want, equal, equalErr)
				}
				if !bytes.Equal(data[consumed:], []byte{0xfa, 0xce}) {
					t.Fatalf("random=%v following record = %x, want face", random, data[consumed:])
				}
			}
		})
	}
}

func TestVBAFileVariantRandomStringLengthBoundaries(t *testing.T) {
	tests := []struct {
		name      string
		length    uint16
		payload   int
		wantError bool
		wantUsed  int
	}{
		{"empty", 0, 0, false, 4},
		{"one-byte", 1, 1, false, 5},
		{"maximum", uint16(maxVBAFileStringLength), maxVBAFileStringLength, false, 2 + 2 + maxVBAFileStringLength},
		{"maximum-truncated", uint16(maxVBAFileStringLength), maxVBAFileStringLength - 1, true, 0},
		{"over-limit", uint16(maxVBAFileStringLength + 1), 0, true, 0},
		{"extended-sentinel", 0xffff, 0, true, 0},
		{"missing-prefix-byte", 0, -1, true, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := []byte{0x08, 0x00}
			if test.payload == -1 {
				data = append(data, 0)
			} else {
				prefix := make([]byte, 2)
				binary.LittleEndian.PutUint16(prefix, test.length)
				data = append(data, prefix...)
				data = append(data, make([]byte, test.payload)...)
			}
			if test.name == "empty" || test.name == "one-byte" {
				data = append(data, 0xaa, 0xbb)
			}
			value, consumed, err := decodeVBAFileVariant(runtime.Empty(), data, true)
			if (err != nil) != test.wantError {
				t.Fatalf("decode error = %v, wantError %v", err, test.wantError)
			}
			if err == nil {
				if consumed != test.wantUsed {
					t.Fatalf("consumed = %d, want %d", consumed, test.wantUsed)
				}
				got, textErr := value.Text()
				if textErr != nil || len(got) != test.payload {
					t.Fatalf("decoded string length = %d, err %v; want %d", len(got), textErr, test.payload)
				}
			}
		})
	}
}

// TestVBAFileVariantBinaryStringUsesDestinationLength verifies that Binary
// String records have no length prefix and consume exactly the pre-sized
// destination byte count, rejecting every shorter payload.
func TestVBAFileVariantBinaryStringUsesDestinationLength(t *testing.T) {
	const destination = "VBA"
	for payloadLength := 0; payloadLength <= len(destination); payloadLength++ {
		data := append([]byte{0x08, 0x00}, []byte(destination[:payloadLength])...)
		value, consumed, err := decodeVBAFileVariant(runtime.String(destination), data, false)
		if payloadLength != len(destination) {
			if err == nil {
				t.Errorf("payload length %d decoded as %v; want truncation error", payloadLength, value)
			}
			continue
		}
		if err != nil {
			t.Fatalf("full payload rejected: %v", err)
		}
		got, textErr := value.Text()
		if textErr != nil || got != destination || consumed != 2+len(destination) {
			t.Fatalf("decoded = %q, consumed %d, err %v", got, consumed, textErr)
		}
	}
}

// A failed Get must leave the caller's file position unchanged. Keep this
// contract at the Variant boundary, where a valid subtype descriptor may be
// followed by a malformed subtype-specific payload.
func TestVBAFileVariantDecoderNeverConsumesMalformedRecords(t *testing.T) {
	tests := []struct {
		name        string
		destination runtime.Variant
		data        []byte
		random      bool
	}{
		{"short descriptor", runtime.Empty(), []byte{0x03}, true},
		{"unknown descriptor", runtime.Empty(), []byte{0xff, 0x7f}, true},
		{"truncated Long", runtime.Empty(), []byte{0x03, 0x00, 0x01, 0x02}, false},
		{"noncanonical Boolean", runtime.Empty(), []byte{0x11, 0x00, 0x01, 0x00}, false},
		{"invalid Date", runtime.Empty(), []byte{0x07, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xf8, 0x7f}, false},
		{"invalid Decimal", runtime.Empty(), []byte{0x14, 0x00, 0x00, 0x00, 0x1d, 0x00, 0x00, 0x00, 0, 0, 0, 0, 0, 0, 0, 0}, false},
		{"Random String missing length", runtime.Empty(), []byte{0x08, 0x00, 0x01}, true},
		{"Random String truncated payload", runtime.Empty(), []byte{0x08, 0x00, 0x03, 0x00, 'a', 'b'}, true},
		{"Random String extended sentinel", runtime.Empty(), []byte{0x08, 0x00, 0xff, 0xff}, true},
		{"Binary String missing destination", runtime.Empty(), []byte{0x08, 0x00}, false},
		{"Binary String truncated payload", runtime.String("abc"), []byte{0x08, 0x00, 'a', 'b'}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, consumed, err := decodeVBAFileVariant(test.destination, test.data, test.random)
			if err == nil {
				t.Fatal("malformed Variant record was accepted")
			}
			if consumed != 0 {
				t.Fatalf("malformed Variant record consumed %d bytes, want 0", consumed)
			}
		})
	}
}



// TestVBAFileVariantRandomDescriptorRoundTripAndRecordConsumption covers every
// supported scalar Variant subtype in Random mode. Each value is followed by
// another record marker so the decoder must stop at the exact subtype boundary.
func TestVBAFileVariantRandomDescriptorRoundTripAndRecordConsumption(t *testing.T) {
	decimal := mustVBAFileTestDecimal(t, "1.5")
	tests := []struct {
		name  string
		value runtime.Variant
		want  uint16
	}{
		{"Empty", runtime.Empty(), 0x0000},
		{"Null", runtime.Null(), 0x0001},
		{"Integer", runtime.Integer(-7), 0x0002},
		{"Long", runtime.Long(123456), 0x0003},
		{"Single", runtime.Single(1.5), 0x0004},
		{"Double", runtime.Double(1.5), 0x0005},
		{"Currency", runtime.Currency(15000), 0x0006},
		{"Date", runtime.Date(time.Date(2024, 3, 14, 0, 0, 0, 0, time.UTC)), 0x0007},
		{"String", runtime.String("protocol"), 0x0008},
		{"Error", runtime.ErrorValue(13), 0x0010},
		{"Boolean", runtime.Boolean(true), 0x0011},
		{"Decimal", decimal, 0x0014},
		{"LongLong", runtime.LongLong(7), 0x0020},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := encodeVBAFileVariant(test.value, true)
			if err != nil {
				t.Fatal(err)
			}
			if got := binary.LittleEndian.Uint16(encoded[:2]); got != test.want {
				t.Fatalf("descriptor = 0x%04x, want 0x%04x", got, test.want)
			}
			stream := append(append([]byte(nil), encoded...), 0xfa, 0xce)
			decoded, consumed, err := decodeVBAFileVariant(runtime.Empty(), stream, true)
			if err != nil {
				t.Fatal(err)
			}
			if consumed != len(encoded) {
				t.Fatalf("consumed %d bytes, want exactly %d", consumed, len(encoded))
			}
			if decoded.Kind() != test.value.Kind() {
				t.Fatalf("decoded kind = %s, want %s", decoded.Kind(), test.value.Kind())
			}
			equal, equalErr := decoded.Equal(test.value)
			if equalErr != nil || !equal {
				t.Fatalf("decoded value = %v, want %v (equal=%v, err=%v)", decoded, test.value, equal, equalErr)
			}
			if !bytes.Equal(stream[consumed:], []byte{0xfa, 0xce}) {
				t.Fatalf("next record marker = %x, want face", stream[consumed:])
			}
		})
	}
}


func TestVBAFileDecimalAcceptsMaximumScaleAndCanonicalNegativeSign(t *testing.T) {
	data := make([]byte, 16)
	data[2] = 28
	data[3] = 0x80
	binary.LittleEndian.PutUint64(data[8:16], 1)

	value, err := decodeVBAFileDecimal(data)
	if err != nil {
		t.Fatalf("decode Decimal at maximum scale with negative sign: %v", err)
	}
	got, err := value.DecimalValue()
	if err != nil {
		t.Fatal(err)
	}
	want := new(big.Rat).SetFrac(big.NewInt(-1), new(big.Int).Exp(big.NewInt(10), big.NewInt(28), nil))
	if got.Cmp(want) != 0 {
		t.Fatalf("decoded Decimal = %s, want %s", got.RatString(), want.RatString())
	}
}

func TestVBAFileDecimalRejectsEveryNonzeroReservedFieldByte(t *testing.T) {
	for index := 0; index < 2; index++ {
		for raw := 1; raw <= 0xff; raw++ {
			data := make([]byte, 16)
			data[index] = byte(raw)
			if _, err := decodeVBAFileDecimal(data); err == nil {
				t.Errorf("reserved byte %d value 0x%02x accepted", index, raw)
			}
		}
	}
}


func TestVBAFileDecimalEncoderAcceptsMaximum96BitCoefficient(t *testing.T) {
	maximum := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 96), big.NewInt(1))
	value, err := runtime.Decimal(new(big.Rat).SetInt(maximum))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := encodeVBAFileDecimal(value)
	if err != nil {
		t.Fatalf("encode maximum 96-bit Decimal coefficient: %v", err)
	}
	if len(encoded) != 16 || encoded[2] != 0 || encoded[3] != 0 {
		t.Fatalf("encoded Decimal header = %x, want 16 bytes, scale 0, positive sign", encoded)
	}
	decoded, err := decodeVBAFileDecimal(encoded)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decoded.DecimalValue()
	if err != nil || got.Cmp(new(big.Rat).SetInt(maximum)) != 0 {
		t.Fatalf("decoded maximum coefficient = %v, err %v", got, err)
	}
}

func TestVBAFileDecimalRejectsCoefficientBeyond96BitsAtConstruction(t *testing.T) {
	tooLarge := new(big.Int).Lsh(big.NewInt(1), 96)
	if _, err := runtime.Decimal(new(big.Rat).SetInt(tooLarge)); err == nil {
		t.Fatal("runtime.Decimal accepted a coefficient beyond the 96-bit VBA limit")
	}

	// Decimal construction normalizes to the greatest supported scale (28),
	// using banker's rounding. A value smaller than half of 10^-28 therefore
	// becomes zero and is valid to serialize; the encoder cannot receive an
	// invalid scale-29 coefficient through the public Variant constructor.
	tooPrecise := new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Exp(big.NewInt(10), big.NewInt(29), nil))
	preciseValue, err := runtime.Decimal(tooPrecise)
	if err != nil {
		t.Fatalf("normalize scale-29 Decimal: %v", err)
	}
	got, err := preciseValue.DecimalValue()
	if err != nil {
		t.Fatal(err)
	}
	if got.Sign() != 0 {
		t.Fatalf("scale-29 value normalized to %s, want zero", got.RatString())
	}
	if _, err := encodeVBAFileDecimal(preciseValue); err != nil {
		t.Fatalf("encode normalized scale-28 Decimal: %v", err)
	}
}


func TestVBAFileVariantLongLongPayloadPreservesSignedBoundaries(t *testing.T) {
	for _, raw := range []int64{-1 << 63, (-1 << 63) + 1, -1, 0, 1, (1 << 63) - 2, (1 << 63) - 1} {
		value := runtime.LongLong(raw)
		encoded, err := encodeVBAFileVariant(value, false)
		if err != nil {
			t.Fatalf("encode Variant LongLong(%d): %v", raw, err)
		}
		if len(encoded) != 10 || binary.LittleEndian.Uint16(encoded[:2]) != 0x0020 {
			t.Fatalf("Variant LongLong(%d) encoded as %x; want descriptor 20 00 and eight-byte payload", raw, encoded)
		}
		wantPayload := make([]byte, 8)
		binary.LittleEndian.PutUint64(wantPayload, uint64(raw))
		if !bytes.Equal(encoded[2:], wantPayload) {
			t.Errorf("Variant LongLong(%d) payload = %x, want %x", raw, encoded[2:], wantPayload)
			continue
		}
		decoded, consumed, err := decodeVBAFileVariant(runtime.Empty(), encoded, false)
		if err != nil {
			t.Fatalf("decode Variant LongLong(%d): %v", raw, err)
		}
		got, valueErr := decoded.Int64()
		if valueErr != nil || decoded.Kind() != runtime.LongLongKind || got != raw || consumed != len(encoded) {
			t.Errorf("decoded Variant LongLong(%d) = kind %s, value %d, consumed %d, err %v",
				raw, decoded.Kind(), got, consumed, valueErr)
		}
	}
}


// TestVBAFileVariantStringUsesModeSpecificLengthDescriptor verifies the
// MS-VBAL Variant String wire table: Random carries a length prefix; Binary
// does not. Both retain the two-byte VarType descriptor.
func TestVBAFileVariantStringUsesModeSpecificLengthDescriptor(t *testing.T) {
	value := runtime.String("hello")
	for _, test := range []struct {
		name string
		random bool
		want []byte
	}{
		{name: "Binary", random: false, want: []byte{0x08, 0x00, 'h', 'e', 'l', 'l', 'o'}},
		{name: "Random", random: true, want: []byte{0x08, 0x00, 0x05, 0x00, 'h', 'e', 'l', 'l', 'o'}},
	} {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := encodeVBAFileVariant(value, test.random)
			if err != nil { t.Fatal(err) }
			if !bytes.Equal(encoded, test.want) {
				t.Fatalf("encoded Variant String = %x, want %x", encoded, test.want)
			}
			destination := runtime.Empty()
			if !test.random { destination = runtime.String("xxxxx") }
			stream := append(append([]byte(nil), encoded...), 0xfa, 0xce)
			decoded, consumed, err := decodeVBAFileVariant(destination, stream, test.random)
			if err != nil { t.Fatal(err) }
			if consumed != len(test.want) { t.Fatalf("consumed = %d, want %d", consumed, len(test.want)) }
			got, err := decoded.Text()
			if err != nil || got != "hello" { t.Fatalf("decoded = %q, err = %v", got, err) }
			if !bytes.Equal(stream[consumed:], []byte{0xfa, 0xce}) {
				t.Fatalf("trailing bytes = %x, want face", stream[consumed:])
			}
			for end := 0; end < len(test.want); end++ {
				truncated := append([]byte(nil), test.want[:end]...)
				_, partialConsumed, partialErr := decodeVBAFileVariant(destination, truncated, test.random)
				if partialErr == nil {
					t.Errorf("accepted truncated %s Variant String prefix %d/%d", test.name, end, len(test.want))
				} else if partialConsumed != 0 {
					t.Errorf("truncated %s prefix %d consumed %d bytes", test.name, end, partialConsumed)
				}
			}
		})
	}
}



// TestVBAFileVariantDescriptorRecognizesOnlyDefined16BitValues exhausts the
// complete descriptor domain. Every descriptor not listed by MS-VBAL must be
// rejected as unknown, including values with otherwise plausible low bytes
// and every non-zero high byte.
func TestVBAFileVariantDescriptorRecognizesOnlyDefined16BitValues(t *testing.T) {
	for raw := uint32(0); raw <= 0xffff; raw++ {
		data := []byte{byte(raw), byte(raw >> 8)}
		_, _, err := decodeVBAFileVariant(runtime.Empty(), data, false)
		_, defined := vbaVariantDescriptorKinds[uint16(raw)]
		unknown := err != nil && strings.Contains(err.Error(), "unknown Variant type descriptor")
		if defined && unknown {
			t.Errorf("defined Variant descriptor 0x%04x was rejected as unknown: %v", raw, err)
		}
		if !defined && !unknown {
			t.Errorf("undefined Variant descriptor 0x%04x was not rejected as unknown: %v", raw, err)
		}
	}
}

// TestVBAFileVariantBinaryDescriptorRoundTripCoversEveryScalarSubtype checks
// every supported scalar Variant descriptor in Binary mode. String is decoded
// into a pre-sized destination because Binary String payloads carry no length.
func TestVBAFileVariantBinaryDescriptorRoundTripCoversEveryScalarSubtype(t *testing.T) {
	decimal := mustVBAFileTestDecimal(t, "-123.45")
	tests := []struct {
		name  string
		value runtime.Variant
		want  uint16
	}{
		{"Empty", runtime.Empty(), 0x0000},
		{"Null", runtime.Null(), 0x0001},
		{"Integer", runtime.Integer(-7), 0x0002},
		{"Long", runtime.Long(123456), 0x0003},
		{"Single", runtime.Single(1.5), 0x0004},
		{"Double", runtime.Double(1.5), 0x0005},
		{"Currency", runtime.Currency(15000), 0x0006},
		{"Date", runtime.Date(time.Date(2024, 3, 14, 0, 0, 0, 0, time.UTC)), 0x0007},
		{"String", runtime.String("protocol"), 0x0008},
		{"Error", runtime.ErrorValue(13), 0x0010},
		{"Boolean", runtime.Boolean(true), 0x0011},
		{"Decimal", decimal, 0x0014},
		{"LongLong", runtime.LongLong(7), 0x0020},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := encodeVBAFileVariant(test.value, false)
			if err != nil {
				t.Fatalf("encode Binary Variant: %v", err)
			}
			if len(encoded) < 2 || binary.LittleEndian.Uint16(encoded[:2]) != test.want {
				t.Fatalf("descriptor bytes = %x, want 0x%04x", encoded[:min(len(encoded), 2)], test.want)
			}
			destination := runtime.Empty()
			if test.value.Kind() == runtime.StringKind {
				destination = runtime.String("xxxxxxxx")
			}
			stream := append(append([]byte(nil), encoded...), 0xfa, 0xce)
			decoded, consumed, err := decodeVBAFileVariant(destination, stream, false)
			if err != nil {
				t.Fatalf("decode Binary Variant: %v", err)
			}
			if consumed != len(encoded) {
				t.Fatalf("consumed %d bytes, want %d", consumed, len(encoded))
			}
			if decoded.Kind() != test.value.Kind() {
				t.Fatalf("decoded kind = %s, want %s", decoded.Kind(), test.value.Kind())
			}
			equal, equalErr := decoded.Equal(test.value)
			if equalErr != nil || !equal {
				t.Fatalf("decoded value = %v, want %v (equal=%v, err=%v)", decoded, test.value, equal, equalErr)
			}
			if !bytes.Equal(stream[consumed:], []byte{0xfa, 0xce}) {
				t.Fatalf("trailing bytes = %x, want face", stream[consumed:])
			}
		})
	}
}

// TestVBAFileVariantRandomDescriptorRoundTripCoversEveryScalarSubtype checks
// every supported scalar Variant descriptor in Random mode, including the
// mode-specific length-prefixed String payload.
func TestVBAFileVariantRandomDescriptorRoundTripCoversEveryScalarSubtype(t *testing.T) {
	decimal := mustVBAFileTestDecimal(t, "-123.45")
	tests := []struct {
		name  string
		value runtime.Variant
		want  uint16
	}{
		{"Empty", runtime.Empty(), 0x0000},
		{"Null", runtime.Null(), 0x0001},
		{"Integer", runtime.Integer(-7), 0x0002},
		{"Long", runtime.Long(123456), 0x0003},
		{"Single", runtime.Single(1.5), 0x0004},
		{"Double", runtime.Double(1.5), 0x0005},
		{"Currency", runtime.Currency(15000), 0x0006},
		{"Date", runtime.Date(time.Date(2024, 3, 14, 0, 0, 0, 0, time.UTC)), 0x0007},
		{"String", runtime.String("protocol"), 0x0008},
		{"Error", runtime.ErrorValue(13), 0x0010},
		{"Boolean", runtime.Boolean(true), 0x0011},
		{"Decimal", decimal, 0x0014},
		{"LongLong", runtime.LongLong(7), 0x0020},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := encodeVBAFileVariant(test.value, true)
			if err != nil {
				t.Fatalf("encode Random Variant: %v", err)
			}
			if len(encoded) < 2 || binary.LittleEndian.Uint16(encoded[:2]) != test.want {
				t.Fatalf("descriptor bytes = %x, want 0x%04x", encoded[:min(len(encoded), 2)], test.want)
			}
			stream := append(append([]byte(nil), encoded...), 0xfa, 0xce)
			decoded, consumed, err := decodeVBAFileVariant(runtime.Empty(), stream, true)
			if err != nil {
				t.Fatalf("decode Random Variant: %v", err)
			}
			if consumed != len(encoded) {
				t.Fatalf("consumed %d bytes, want %d", consumed, len(encoded))
			}
			if decoded.Kind() != test.value.Kind() {
				t.Fatalf("decoded kind = %s, want %s", decoded.Kind(), test.value.Kind())
			}
			equal, equalErr := decoded.Equal(test.value)
			if equalErr != nil || !equal {
				t.Fatalf("decoded value = %v, want %v (equal=%v, err=%v)", decoded, test.value, equal, equalErr)
			}
			if !bytes.Equal(stream[consumed:], []byte{0xfa, 0xce}) {
				t.Fatalf("trailing bytes = %x, want face", stream[consumed:])
			}
		})
	}
}

// TestVBAFileVariantArrayRoundTripCoversEveryScalarSubtype verifies that
// the dedicated array-element stream handles the complete supported scalar
// Variant descriptor set in both Binary and Random modes.
func TestVBAFileVariantArrayRoundTripCoversEveryScalarSubtype(t *testing.T) {
	values := []runtime.Variant{
		runtime.Empty(), runtime.Null(), runtime.Integer(-7), runtime.Long(123456),
		runtime.Single(1.5), runtime.Double(2.5), runtime.Currency(15000),
		runtime.Date(time.Date(2024, 3, 14, 0, 0, 0, 0, time.UTC)),
		runtime.String("protocol"), runtime.ErrorValue(13), runtime.Boolean(true),
		mustVBAFileTestDecimal(t, "-123.45"), runtime.LongLong(7),
	}
	for _, random := range []bool{false, true} {
		mode := map[bool]string{false: "Binary", true: "Random"}[random]
		t.Run(mode, func(t *testing.T) {
			want := runtime.Array(values)
			wire, err := encodeVBAFileVariantArrayElements(want, random)
			if err != nil {
				t.Fatalf("encode %s Variant array: %v", mode, err)
			}
			destinationElements := make([]runtime.Variant, len(values))
			for i, value := range values {
				if value.Kind() == runtime.StringKind && !random {
					// Binary String carries no length prefix; the destination
					// must supply the exact UTF-16 width expected by Get.
					destinationElements[i] = runtime.String("xxxxxxxx")
				} else {
					destinationElements[i] = runtime.Empty()
				}
			}
			got, err := decodeVBAFileVariantArrayInto(runtime.Array(destinationElements), wire, random)
			if err != nil {
				t.Fatalf("decode %s Variant array: %v", mode, err)
			}
			decoded, err := got.Elements()
			if err != nil {
				t.Fatal(err)
			}
			if len(decoded) != len(values) {
				t.Fatalf("decoded %d elements, want %d", len(decoded), len(values))
			}
			for i, value := range values {
				equal, equalErr := decoded[i].Equal(value)
				if equalErr != nil || !equal {
					t.Errorf("element %d (%s) = %v, want %v (equal=%v, err=%v)", i, value.Kind(), decoded[i], value, equal, equalErr)
				}
			}
		})
	}
}

// TestVBAFileVariantArrayRoundTripPreservesMultidimensionalBounds verifies the flattened Variant element stream does not erase
// the destination's multidimensional shape or non-zero/negative subscripts.
func TestVBAFileVariantArrayRoundTripPreservesMultidimensionalBounds(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -2, Upper: -1}, {Lower: 3, Upper: 4}}
	makeArray := func(values []runtime.Variant) runtime.Variant {
		t.Helper()
		array, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
		if err != nil { t.Fatal(err) }
		indices := [][]int64{{-2, 3}, {-2, 4}, {-1, 3}, {-1, 4}}
		for i, value := range values {
			if err := array.SetArrayAt(indices[i], value); err != nil { t.Fatal(err) }
		}
		return array
	}
	values := []runtime.Variant{runtime.String("alpha"), runtime.Long(42), runtime.Boolean(true), runtime.String("omega")}
	for _, random := range []bool{false, true} {
		mode := map[bool]string{false: "Binary", true: "Random"}[random]
		t.Run(mode, func(t *testing.T) {
			wire, err := encodeVBAFileVariantArrayElements(makeArray(values), random)
			if err != nil { t.Fatalf("encode %s: %v", mode, err) }
			placeholders := []runtime.Variant{runtime.String("xxxxx"), runtime.Empty(), runtime.Empty(), runtime.String("xxxxx")}
			got, err := decodeVBAFileVariantArrayInto(makeArray(placeholders), wire, random)
			if err != nil { t.Fatalf("decode %s: %v", mode, err) }
			gotBounds, err := got.ArrayBounds()
			if err != nil { t.Fatal(err) }
			if len(gotBounds) != len(bounds) || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
				t.Fatalf("decoded bounds = %+v, want %+v", gotBounds, bounds)
			}
			indices := [][]int64{{-2, 3}, {-2, 4}, {-1, 3}, {-1, 4}}
			for i, index := range indices {
				value, err := got.ArrayAt(index)
				if err != nil { t.Fatalf("ArrayAt(%v): %v", index, err) }
				equal, equalErr := value.Equal(values[i])
				if equalErr != nil || !equal { t.Errorf("ArrayAt(%v) = %v, want %v (equal=%v, err=%v)", index, value, values[i], equal, equalErr) }
			}
		})
	}
}

// TestVBAFileVariantArrayDecodeIsAtomicOnMalformedCompleteElement verifies
// that a syntactically complete first element is not published when a later
// Variant descriptor is invalid. Both file modes must preserve the complete
// destination array on failure.
func TestVBAFileVariantArrayDecodeIsAtomicOnMalformedCompleteElement(t *testing.T) {
	for _, random := range []bool{false, true} {
		t.Run(map[bool]string{false: "Binary", true: "Random"}[random], func(t *testing.T) {
			destination, err := runtime.ArrayWithBounds(
				[]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Empty())
			if err != nil {
				t.Fatal(err)
			}
			for index, value := range []runtime.Variant{runtime.String("keep-a"), runtime.Long(77)} {
				if err := destination.SetArrayAt([]int64{int64(index - 1)}, value); err != nil {
					t.Fatal(err)
				}
			}
			before, err := destination.Elements()
			if err != nil {
				t.Fatal(err)
			}

			first, err := encodeVBAFileVariant(runtime.Long(1234), random)
			if err != nil {
				t.Fatal(err)
			}
			// 0x7fff is not a declared MS-VBAL Variant type descriptor.
			wire := append(append([]byte(nil), first...), 0xff, 0x7f)
			if _, err := decodeVBAFileVariantArrayInto(destination, wire, random); err == nil {
				t.Fatal("array with malformed second Variant element was accepted")
			}

			after, err := destination.Elements()
			if err != nil {
				t.Fatal(err)
			}
			if len(after) != len(before) {
				t.Fatalf("destination length changed from %d to %d", len(before), len(after))
			}
			for i := range before {
				equal, equalErr := after[i].Equal(before[i])
				if equalErr != nil || !equal {
					t.Fatalf("destination element %d mutated to %v; want %v (equal=%v, err=%v)",
						i, after[i], before[i], equal, equalErr)
				}
			}
		})
	}
}

// TestVBAFileVariantArrayDecodeIsAtomicOnMalformedRecognizedElement extends
// the undefined-descriptor atomicity check to recognized subtype descriptors
// whose payloads violate the scalar wire contract. A valid first element must
// not leak into the destination when the second element fails validation.
func TestVBAFileVariantArrayDecodeIsAtomicOnMalformedRecognizedElement(t *testing.T) {
	// Every recognized descriptor must validate its own payload before an
	// earlier successfully decoded array element can become observable.
	tests := []struct {
		name    string
		payload []byte
	}{
		{name: "Integer truncated", payload: []byte{0x02, 0x00, 0x01}},
		{name: "Long truncated", payload: []byte{0x03, 0x00, 1, 2, 3}},
		{name: "Single truncated", payload: []byte{0x04, 0x00, 1, 2, 3}},
		{name: "Double truncated", payload: []byte{0x05, 0x00, 1, 2, 3, 4, 5, 6, 7}},
		{name: "Currency truncated", payload: []byte{0x06, 0x00, 1, 2, 3, 4, 5, 6, 7}},
		{name: "Date invalid", payload: []byte{0x07, 0x00, 0, 0, 0, 0, 0, 0, 0xf8, 0x7f}},
		{name: "String truncated", payload: []byte{0x08, 0x00, 0x03, 0x00, 'a'}},
		{name: "Error truncated", payload: []byte{0x10, 0x00, 0x01}},
		{name: "Boolean invalid", payload: []byte{0x11, 0x00, 0x01, 0x00}},
		{name: "Decimal invalid scale", payload: []byte{0x14, 0x00, 0x1d, 0x00, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{name: "LongLong truncated", payload: []byte{0x20, 0x00, 1, 2, 3, 4, 5, 6, 7}},
	}
	for _, test := range tests {
		for _, random := range []bool{false, true} {
			t.Run(test.name+map[bool]string{false: "/Binary", true: "/Random"}[random], func(t *testing.T) {
				destination, err := runtime.ArrayWithBounds(
					[]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Empty())
				if err != nil {
					t.Fatal(err)
				}
				for index, value := range []runtime.Variant{runtime.String("keep-a"), runtime.Long(77)} {
					if err := destination.SetArrayAt([]int64{int64(index - 1)}, value); err != nil {
						t.Fatal(err)
					}
				}
				before, err := destination.Elements()
				if err != nil {
					t.Fatal(err)
				}
				first, err := encodeVBAFileVariant(runtime.Long(1234), random)
				if err != nil {
					t.Fatal(err)
				}
				wire := append(append([]byte(nil), first...), test.payload...)
				if _, err := decodeVBAFileVariantArrayInto(destination, wire, random); err == nil {
					t.Fatal("array with malformed recognized Variant payload was accepted")
				}
				after, err := destination.Elements()
				if err != nil {
					t.Fatal(err)
				}
				for i := range before {
					equal, equalErr := after[i].Equal(before[i])
					if equalErr != nil || !equal {
						t.Fatalf("destination element %d mutated to %v; want %v (equal=%v, err=%v)",
							i, after[i], before[i], equal, equalErr)
					}
				}
			})
		}
	}
}


// TestVBAFileRandomStringEncoderRespectsRecommendedLimitAndNeverEmitsExtendedSentinel
// keeps the implementation's documented MS-VBAL recommended character limit
// explicit. 65526 is below the 64-KiB threshold, so the FF FF extended marker
// is intentionally unreachable for strings accepted by this implementation.
func TestVBAFileRandomStringEncoderRespectsRecommendedLimitAndNeverEmitsExtendedSentinel(t *testing.T) {
	maxText := strings.Repeat("x", maxVBAFileStringLength)
	encoded, err := encodeVBAFileStringWithCodec(runtime.String(maxText), true, VBAASCIIFileTextCodec{})
	if err != nil {
		t.Fatalf("encode maximum supported Random String: %v", err)
	}
	if got := binary.LittleEndian.Uint16(encoded[:2]); got != uint16(maxVBAFileStringLength) {
		t.Fatalf("maximum descriptor = 0x%04x, want %d", got, maxVBAFileStringLength)
	}
	if len(encoded) != 2+maxVBAFileStringLength {
		t.Fatalf("maximum encoded length = %d, want %d", len(encoded), 2+maxVBAFileStringLength)
	}
	if binary.LittleEndian.Uint16(encoded[:2]) == 0xffff {
		t.Fatal("accepted string must not emit the reserved extended-length sentinel")
	}

	tooLong := runtime.String(strings.Repeat("x", maxVBAFileStringLength+1))
	if _, err := encodeVBAFileStringWithCodec(tooLong, true, VBAASCIIFileTextCodec{}); err == nil {
		t.Fatal("string beyond the configured MS-VBAL recommended limit must be rejected")
	}
}


func TestVBAFileVariantEmptyAndNullDescriptorsDoNotConsumeFollowingValues(t *testing.T) {
	// Empty and Null have descriptor-only payloads in both Binary and Random
	// Variant streams. In particular, they must not consume bytes belonging
	// to the next adjacent value.
	for _, random := range []bool{false, true} {
		mode := map[bool]string{false: "Binary", true: "Random"}[random]
		t.Run(mode, func(t *testing.T) {
			values := []runtime.Variant{runtime.Empty(), runtime.Null(), runtime.Long(0x12345678)}
			var stream []byte
			for _, value := range values {
				encoded, err := encodeVBAFileVariant(value, random)
				if err != nil {
					t.Fatalf("encode %s: %v", value.Kind(), err)
				}
				stream = append(stream, encoded...)
			}

			offset := 0
			for index, want := range values {
				got, consumed, err := decodeVBAFileVariant(runtime.Empty(), stream[offset:], random)
				if err != nil {
					t.Fatalf("decode value %d (%s): %v", index, want.Kind(), err)
				}
				if consumed <= 0 || consumed > len(stream)-offset {
					t.Fatalf("decode value %d consumed %d bytes with %d remaining", index, consumed, len(stream)-offset)
				}
				equal, equalErr := got.Equal(want)
				if equalErr != nil || !equal {
					t.Fatalf("decoded value %d = %v; want %v (equal=%v, err=%v)", index, got, want, equal, equalErr)
				}
				if index < 2 && consumed != 2 {
					t.Fatalf("descriptor-only %s consumed %d bytes; want exactly 2", want.Kind(), consumed)
				}
				offset += consumed
			}
			if offset != len(stream) {
				t.Fatalf("decoded %d of %d stream bytes; trailing=%x", offset, len(stream), stream[offset:])
			}
		})
	}
}


// TestVBAFileVariantScalarRejectsArrayPayload keeps the scalar Variant
// descriptor boundary distinct from the dedicated Variant-array wire path.
// A Variant whose current value is an array is not a scalar subtype with a
// descriptor in the MS-VBAL Variant data type table.
func TestVBAFileVariantScalarRejectsArrayPayload(t *testing.T) {
	array := runtime.Array([]runtime.Variant{runtime.Long(1), runtime.String("two")})
	for _, random := range []bool{false, true} {
		mode := map[bool]string{false: "Binary", true: "Random"}[random]
		t.Run(mode, func(t *testing.T) {
			if _, err := encodeVBAFileVariant(array, random); err == nil ||
				!strings.Contains(err.Error(), "unsupported Variant subtype Array") {
				t.Fatalf("encode scalar Variant containing array error = %v; want explicit unsupported-subtype error", err)
			}
		})
	}
}


// TestVBAFileVariantArrayRejectsNestedArrayElement ensures that the Variant
// descriptor table is not extended with an invented Array subtype. The Put
// descriptor table defines scalar Variant payloads but no array-valued
// descriptor; a nested array therefore cannot be encoded as one element by
// the scalar-element wire path.
func TestVBAFileVariantArrayRejectsNestedArrayElement(t *testing.T) {
	nested := runtime.Array([]runtime.Variant{runtime.Long(1)})
	outer := runtime.Array([]runtime.Variant{nested})
	for _, random := range []bool{false, true} {
		mode := map[bool]string{false: "Binary", true: "Random"}[random]
		t.Run(mode, func(t *testing.T) {
			if _, err := encodeVBAFileVariantArrayElements(outer, random); err == nil ||
				!strings.Contains(err.Error(), "Variant array element 0: VBA file I/O: unsupported Variant subtype Array") {
				t.Fatalf("encode nested Variant array error = %v; want explicit unsupported Array-element descriptor error", err)
			}
		})
	}
}


// TestVBAFileBinaryVariantStringRequiresDestinationWidth prevents a Binary
// Variant String descriptor from being treated as an empty String when the
// destination has no String width. Binary String payloads have no length
// prefix, so Get must have an existing String destination to determine the
// exact number of bytes to consume.
func TestVBAFileBinaryVariantStringRequiresDestinationWidth(t *testing.T) {
	wire, err := encodeVBAFileVariant(runtime.String("abc"), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, consumed, err := decodeVBAFileVariant(runtime.Empty(), wire, false); err == nil || consumed != 0 {
		t.Fatalf("Binary Variant String into Empty destination = consumed %d, err %v; want width error and no consumption", consumed, err)
	}
	decoded, consumed, err := decodeVBAFileVariant(runtime.String("xxx"), wire, false)
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(wire) {
		t.Fatalf("Binary Variant String consumed %d bytes, want %d", consumed, len(wire))
	}
	if got, _ := decoded.Text(); got != "abc" {
		t.Fatalf("Binary Variant String = %q, want abc", got)
	}
}


// TestVBAFileBinaryVariantArrayStringUsesDestinationWidths verifies that
// Binary Variant-array String elements consume exactly the width supplied by
// each destination String, while later scalar elements remain aligned.
func TestVBAFileBinaryVariantArrayStringUsesDestinationWidths(t *testing.T) {
	values := runtime.Array([]runtime.Variant{runtime.String("abc"), runtime.Long(42)})
	wire, err := encodeVBAFileVariantArrayElements(values, false)
	if err != nil {
		t.Fatal(err)
	}
	destination := runtime.Array([]runtime.Variant{runtime.String("xxx"), runtime.Long(0)})
	decoded, err := decodeVBAFileVariantArrayInto(destination, wire, false)
	if err != nil {
		t.Fatalf("decode Binary Variant array: %v", err)
	}
	got, err := decoded.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := got[0].Text(); text != "abc" {
		t.Fatalf("String element = %q, want abc", text)
	}
	if value, _ := got[1].Int64(); value != 42 {
		t.Fatalf("following Long element = %d, want 42", value)
	}
}

// TestVBAFileBinaryVariantArrayStringWithoutDestinationWidthIsAtomic verifies
// that an Empty destination cannot guess a Binary String's missing length
// prefix and that a later decode failure leaves the original array untouched.
func TestVBAFileBinaryVariantArrayStringWithoutDestinationWidthIsAtomic(t *testing.T) {
	values := runtime.Array([]runtime.Variant{runtime.String("abc"), runtime.Long(42)})
	wire, err := encodeVBAFileVariantArrayElements(values, false)
	if err != nil {
		t.Fatal(err)
	}
	destination := runtime.Array([]runtime.Variant{runtime.Empty(), runtime.Long(7)})
	before, err := destination.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeVBAFileVariantArrayInto(destination, wire, false); err == nil {
		t.Fatal("Binary Variant String with Empty destination was accepted")
	}
	after, err := destination.Elements()
	if err != nil {
		t.Fatal(err)
	}
	for i := range before {
		equal, equalErr := before[i].Equal(after[i])
		if equalErr != nil || !equal {
			t.Fatalf("destination element %d changed from %v to %v (equal=%v, err=%v)", i, before[i], after[i], equal, equalErr)
		}
	}
}


// TestVBAFileVariantEmptyStringAndMalformedANSIStringBoundaries covers empty
// Variant Strings adjacent to other subtypes, the reserved extended-length
// marker, and strict rejection of undefined Windows-1252 bytes.
func TestVBAFileVariantEmptyStringAndMalformedANSIStringBoundaries(t *testing.T) {
	for _, mode := range []struct {
		name string
		random bool
		want []byte
	}{
		{name: "Binary", want: []byte{0x08, 0x00, 0x08, 0x00, 'x', 0x03, 0x00, 42, 0, 0, 0, 0x08, 0x00}},
		{name: "Random", random: true, want: []byte{0x08, 0x00, 0, 0, 0x08, 0x00, 1, 0, 'x', 0x03, 0x00, 42, 0, 0, 0, 0x08, 0x00, 0, 0}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			values := []runtime.Variant{runtime.String(""), runtime.String("x"), runtime.Long(42), runtime.String("")}
			var encoded []byte
			for _, value := range values {
				part, err := encodeVBAFileVariant(value, mode.random)
				if err != nil { t.Fatalf("encode %s: %v", value.Kind(), err) }
				encoded = append(encoded, part...)
			}
			if !bytes.Equal(encoded, mode.want) {
				t.Fatalf("adjacent Variant values = %x, want %x", encoded, mode.want)
			}
			offset := 0
			for index, want := range values {
				destination := want
				if mode.random {
					destination = runtime.Empty()
				}
				got, consumed, err := decodeVBAFileVariant(destination, encoded[offset:], mode.random)
				if err != nil { t.Fatalf("decode element %d at %d: %v", index, offset, err) }
				if consumed <= 0 { t.Fatalf("element %d consumed %d bytes", index, consumed) }
				if equal, equalErr := got.Equal(want); equalErr != nil || !equal {
					t.Errorf("element %d = %v, want %v (equal=%v err=%v)", index, got, want, equal, equalErr)
				}
				offset += consumed
			}
			if offset != len(encoded) { t.Fatalf("consumed %d of %d bytes", offset, len(encoded)) }
		})
	}

	// 0xffff is reserved as the extended-length marker, not an ordinary
	// 65535-byte payload length in the currently supported implementation.
	for _, payload := range [][]byte{
		{0x08, 0x00, 0xff, 0xff},
		{0x08, 0x00, 0xff, 0xff, 'x'},
	} {
		if _, consumed, err := decodeVBAFileVariantWithCodec(runtime.Empty(), payload, true, VBAWindows1252FileTextCodec{}); err == nil || consumed != 0 {
			t.Fatalf("accepted extended-length Variant String %x (consumed=%d err=%v)", payload, consumed, err)
		}
	}

	// Windows-1252 leaves 0x81 undefined. Decoding must fail without exposing
	// a partially decoded value or a nonzero consumed length.
	malformed := []byte{0x08, 0x00, 1, 0, 0x81}
	if _, consumed, err := decodeVBAFileVariantWithCodec(runtime.String("keep"), malformed, true, VBAWindows1252FileTextCodec{}); err == nil || consumed != 0 {
		t.Fatalf("accepted malformed ANSI Variant String (consumed=%d err=%v)", consumed, err)
	}
}
