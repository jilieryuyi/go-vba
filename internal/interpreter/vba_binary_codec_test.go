package interpreter

import (
	"bytes"
	"encoding/binary"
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

func TestRandomDynamicVariantArrayRoundTrip(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -2, Upper: 2}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	values := []runtime.Variant{
		runtime.Long(42), runtime.String("mixed"), runtime.Null(),
		runtime.Empty(), runtime.ErrorValue(-2146828283),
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
	if got := binary.LittleEndian.Uint32(encoded[2:6]); got != 5 {
		t.Fatalf("element count = %d, want 5", got)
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


func TestVBAFileUDTCodecUsesExplicitOffsetsAndPreservesIdentity(t *testing.T) {
	layout := vbaUDTLayout{TypeName: "RecordInfo", Size: 12, Fields: []vbaUDTFieldLayout{{Name: "Code", Kind: runtime.IntegerKind, Offset: 0}, {Name: "Amount", Kind: runtime.DoubleKind, Offset: 4}}}
	identity := "project-a:module1:recordinfo"
	value := runtime.UserDefinedValueWithIdentity("RecordInfo", identity, map[string]runtime.Variant{"Code": runtime.Integer(23), "Amount": runtime.Double(12.5)})
	encoded, err := encodeVBAFileUDT(value, layout)
	if err != nil { t.Fatal(err) }
	if len(encoded) != 12 || encoded[2] != 0 || encoded[3] != 0 { t.Fatalf("encoded UDT = %v; want 12-byte record with explicit padding", encoded) }
	destination := runtime.UserDefinedValueWithIdentity("RecordInfo", identity, map[string]runtime.Variant{"Code": runtime.Integer(0), "Amount": runtime.Double(0)})
	decoded, err := decodeVBAFileUDT(destination, encoded, layout)
	if err != nil { t.Fatal(err) }
	gotCode, err := decoded.Field("code")
	if err != nil { t.Fatal(err) }
	code, _ := gotCode.Int64()
	gotAmount, err := decoded.Field("AMOUNT")
	if err != nil { t.Fatal(err) }
	amount, _ := gotAmount.Float64()
	gotIdentity, _ := decoded.UserDefinedTypeIdentity()
	if code != 23 || amount != 12.5 || gotIdentity != identity { t.Fatalf("decoded UDT = Code %d, Amount %v, identity %q", code, amount, gotIdentity) }
}

func TestVBAFileUDTCodecRejectsInvalidLayoutsAndMismatchedValues(t *testing.T) {
	value := runtime.UserDefinedValue("Pair", map[string]runtime.Variant{"A": runtime.Long(1), "B": runtime.Long(2)})
	tests := []struct { name string; layout vbaUDTLayout }{
		{name: "overlap", layout: vbaUDTLayout{TypeName: "Pair", Size: 8, Fields: []vbaUDTFieldLayout{{Name: "A", Kind: runtime.LongKind, Offset: 0}, {Name: "B", Kind: runtime.LongKind, Offset: 2}}}},
		{name: "out of bounds", layout: vbaUDTLayout{TypeName: "Pair", Size: 4, Fields: []vbaUDTFieldLayout{{Name: "A", Kind: runtime.LongKind, Offset: 1}}}},
		{name: "duplicate field", layout: vbaUDTLayout{TypeName: "Pair", Size: 8, Fields: []vbaUDTFieldLayout{{Name: "A", Kind: runtime.LongKind, Offset: 0}, {Name: "a", Kind: runtime.LongKind, Offset: 4}}}},
	}
	for _, test := range tests { t.Run(test.name, func(t *testing.T) { if _, err := encodeVBAFileUDT(value, test.layout); err == nil { t.Fatal("expected invalid layout error") } }) }
	wrongType := runtime.UserDefinedValue("Other", map[string]runtime.Variant{"A": runtime.Long(1), "B": runtime.Long(2)})
	layout := vbaUDTLayout{TypeName: "Pair", Size: 8, Fields: []vbaUDTFieldLayout{{Name: "A", Kind: runtime.LongKind, Offset: 0}, {Name: "B", Kind: runtime.LongKind, Offset: 4}}}
	if _, err := encodeVBAFileUDT(wrongType, layout); err == nil { t.Fatal("expected UDT type mismatch") }
	if _, err := decodeVBAFileUDT(value, make([]byte, 4), layout); err == nil { t.Fatal("expected truncated UDT record error") }
}
