package interpreter

import (
	"bytes"
	"errors"
	"io"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestVBAUDTLayoutRoundTripWithExplicitPadding(t *testing.T) {
	layout, err := NewVBAUDTLayout("Record", []VBAUDTFieldLayout{
		{Name: "Code", Kind: runtime.IntegerKind, Offset: 0},
		{Name: "Amount", Kind: runtime.DoubleKind, Offset: 4},
		{Name: "Enabled", Kind: runtime.BooleanKind, Offset: 12},
	})
	if err != nil {
		t.Fatal(err)
	}
	if layout.Size != 14 {
		t.Fatalf("layout size = %d, want 14", layout.Size)
	}
	encoded, err := layout.Encode(map[string]runtime.Variant{
		"code":    runtime.Integer(17),
		"AMOUNT":  runtime.Double(12.5),
		"Enabled": runtime.Boolean(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) != 14 || !bytes.Equal(encoded[2:4], []byte{0, 0}) {
		t.Fatalf("encoded bytes = %x; expected two explicit zero padding bytes", encoded)
	}
	decoded, err := layout.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]runtime.Variant{
		"Code":    runtime.Integer(17),
		"Amount":  runtime.Double(12.5),
		"Enabled": runtime.Boolean(true),
	} {
		equal, equalErr := decoded[name].Equal(want)
		if equalErr != nil || !equal {
			t.Errorf("%s = %v, want %v (err=%v)", name, decoded[name], want, equalErr)
		}
	}
}

func TestVBAUDTLayoutRejectsAmbiguousLayouts(t *testing.T) {
	tests := []struct {
		name   string
		fields []VBAUDTFieldLayout
	}{
		{"overlap", []VBAUDTFieldLayout{
			{Name: "A", Kind: runtime.LongKind, Offset: 0},
			{Name: "B", Kind: runtime.IntegerKind, Offset: 2},
		}},
		{"duplicate", []VBAUDTFieldLayout{
			{Name: "Value", Kind: runtime.LongKind, Offset: 0},
			{Name: "value", Kind: runtime.LongKind, Offset: 4},
		}},
		{"variable-width", []VBAUDTFieldLayout{
			{Name: "Text", Kind: runtime.StringKind, Offset: 0},
		}},
		{"wrong-width", []VBAUDTFieldLayout{
			{Name: "Value", Kind: runtime.LongKind, Offset: 0, Size: 8},
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewVBAUDTLayout("Invalid", test.fields); err == nil {
				t.Fatal("expected layout validation error")
			}
		})
	}
}

func TestVBAUDTLayoutRejectsMissingValuesAndShortRecords(t *testing.T) {
	layout, err := NewVBAUDTLayout("Pair", []VBAUDTFieldLayout{
		{Name: "Left", Kind: runtime.LongKind, Offset: 0},
		{Name: "Right", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := layout.Encode(map[string]runtime.Variant{"Left": runtime.Long(1)}); err == nil {
		t.Fatal("expected missing field error")
	}
	if _, err := layout.Decode(make([]byte, 7)); err == nil {
		t.Fatal("expected short record error")
	}
}

func TestVBAUDTLayoutFixedStringASCIIWithPadding(t *testing.T) {
	layout, err := NewVBAUDTLayout("Person", []VBAUDTFieldLayout{
		{Name: "Name", Kind: runtime.StringKind, Offset: 0, Size: 8, Encoding: "ASCII"},
		{Name: "Age", Kind: runtime.IntegerKind, Offset: 8},
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := layout.Encode(map[string]runtime.Variant{
		"Name": runtime.String("Ada"),
		"Age":  runtime.Integer(37),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(encoded[:8]), "Ada     "; got != want {
		t.Fatalf("fixed string bytes = %q, want %q", got, want)
	}
	decoded, err := layout.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	name, err := decoded["Name"].Text()
	if err != nil {
		t.Fatal(err)
	}
	if name != "Ada     " {
		t.Fatalf("decoded Name = %q, want the full 8-byte fixed String value", name)
	}
	if len(name) != 8 {
		t.Fatalf("decoded fixed String length = %d, want 8", len(name))
	}
	reencoded, err := layout.Encode(decoded)
	if err != nil {
		t.Fatalf("re-encode decoded fixed String: %v", err)
	}
	if !bytes.Equal(reencoded, encoded) {
		t.Fatalf("fixed String encode/decode/encode changed bytes: got %x, want %x", reencoded, encoded)
	}
	age, err := decoded["Age"].Int64()
	if err != nil || age != 37 {
		t.Fatalf("decoded Age = %d, err=%v; want 37", age, err)
	}
}

func TestVBAUDTLayoutFixedStringEnforcesVBADeclarationLimit(t *testing.T) {
	for _, tc := range []struct {
		width int
		want  bool
	}{
		{width: maxVBAUDTFixedStringLength, want: true},
		{width: maxVBAUDTFixedStringLength + 1, want: false},
	} {
		_, err := NewVBAUDTLayout("Fixed", []VBAUDTFieldLayout{
			{Name: "Text", Kind: runtime.StringKind, Offset: 0, Size: tc.width, Encoding: "ASCII"},
		})
		if (err == nil) != tc.want {
			t.Errorf("fixed String width %d: err = %v, want success = %v", tc.width, err, tc.want)
		}
	}
}

func TestVBAUDTLayoutFixedStringRejectsUnspecifiedEncodingAndTruncatesOverflow(t *testing.T) {
	if _, err := NewVBAUDTLayout("Bad", []VBAUDTFieldLayout{
		{Name: "Text", Kind: runtime.StringKind, Offset: 0, Size: 4},
	}); err == nil {
		t.Fatal("expected missing encoding to be rejected")
	}
	layout, err := NewVBAUDTLayout("Fixed", []VBAUDTFieldLayout{
		{Name: "Text", Kind: runtime.StringKind, Offset: 0, Size: 3, Encoding: "ASCII"},
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := layout.Encode(map[string]runtime.Variant{"Text": runtime.String("long")})
	if err != nil {
		t.Fatalf("overlong fixed String should be truncated: %v", err)
	}
	if got, want := string(encoded), "lon"; got != want {
		t.Fatalf("fixed String bytes = %q, want truncated value %q", got, want)
	}
	if _, err := layout.Encode(map[string]runtime.Variant{"Text": runtime.String("中")}); err == nil {
		t.Fatal("expected non-ASCII input to be rejected without an ANSI code-page mapping")
	}
}

func TestVBAUDTLayoutNestedUDTRoundTrip(t *testing.T) {
	address, err := NewVBAUDTLayout("Address", []VBAUDTFieldLayout{
		{Name: "Zip", Kind: runtime.LongKind, Offset: 0},
		{Name: "Unit", Kind: runtime.IntegerKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	person, err := NewVBAUDTLayout("Person", []VBAUDTFieldLayout{
		{Name: "ID", Kind: runtime.LongLongKind, Offset: 0},
		{Name: "Home", Kind: runtime.UserDefinedKind, Offset: 8, Nested: &address},
	})
	if err != nil {
		t.Fatal(err)
	}
	value := runtime.UserDefinedValue("Person", map[string]runtime.Variant{
		"ID": runtime.LongLong(99),
		"Home": runtime.UserDefinedValue("Address", map[string]runtime.Variant{
			"Zip": runtime.Long(10001), "Unit": runtime.Integer(12),
		}),
	})
	encoded, err := EncodeVBAUDTValue(person, value)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeVBAUDTValue(person, encoded)
	if err != nil {
		t.Fatal(err)
	}
	home, err := decoded.Field("Home")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := home.UserDefinedTypeName(); got != "Address" {
		t.Fatalf("nested type = %q, want Address", got)
	}
	zip, err := home.Field("Zip")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := zip.Int64(); got != 10001 {
		t.Fatalf("nested Zip = %d, want 10001", got)
	}
}

func TestVBAUDTLayoutFixedStringDecodeRejectsInvalidUTF8CodecOutput(t *testing.T) {
	codec := testInvalidUTF8DecodeTextCodec{}
	if _, err := decodeVBAUDTFixedStringWithCodec([]byte{'A'}, codec); err == nil || !strings.Contains(err.Error(), "invalid UTF-8") {
		t.Fatalf("fixed String decode error = %v, want invalid UTF-8 rejection", err)
	}
}

func TestVBAUDTLayoutFixedStringDecodeRejectsNonASCII(t *testing.T) {
	scalar, err := NewVBAUDTLayout("Scalar", []VBAUDTFieldLayout{
		{Name: "Text", Kind: runtime.StringKind, Offset: 0, Size: 3, Encoding: "ASCII"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scalar.Decode([]byte{'A', 0x80, ' '}); err == nil {
		t.Fatal("expected scalar fixed String decoder to reject non-ASCII bytes")
	}
	decoded, err := scalar.Decode([]byte{'A', 0x00, ' '})
	if err != nil {
		t.Fatalf("ASCII fixed String containing NUL: %v", err)
	}
	if got, _ := decoded["Text"].Text(); got != "A\x00 " {
		t.Fatalf("decoded fixed String = %q, want embedded NUL preserved", got)
	}

	array, err := NewVBAUDTLayout("Array", []VBAUDTFieldLayout{
		{Name: "Items", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.StringKind,
			ElementSize: 2, Encoding: "ASCII", ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := array.Decode([]byte{0x80, ' '}); err == nil {
		t.Fatal("expected fixed String array decoder to reject non-ASCII bytes")
	}
}

func TestVBAUDTLayoutFixedStringArrayRoundTrip(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	layout, err := NewVBAUDTLayout("Labels", []VBAUDTFieldLayout{
		{Name: "Items", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.StringKind,
			ElementSize: 3, Encoding: "ASCII", ArrayBounds: bounds},
	})
	if err != nil {
		t.Fatal(err)
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	for index, value := range []string{"A", "BC", "XYZ"} {
		if err := array.SetArrayAt([]int64{int64(index - 1)}, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}
	if err := array.SetArrayAt([]int64{0}, runtime.String("LONG")); err != nil {
		t.Fatal(err)
	}
	encoded, err := layout.Encode(map[string]runtime.Variant{"Items": array})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(encoded), "A  LON XYZ"; got != want {
		t.Fatalf("encoded fixed String array = %q, want %q", got, want)
	}
	decoded, err := layout.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	gotArray := decoded["Items"]
	for index, want := range []string{"A  ", "LON", "XYZ"} {
		got, getErr := gotArray.ArrayAt([]int64{int64(index - 1)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		actual, textErr := got.Text()
		if textErr != nil || actual != want {
			t.Errorf("element %d = %q, %v; want %q", index, actual, textErr, want)
		}
	}
	reencoded, err := layout.Encode(map[string]runtime.Variant{"Items": gotArray})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reencoded, encoded) {
		t.Fatalf("re-encoded bytes = %x, want %x", reencoded, encoded)
	}
}

func TestVBAUDTLayoutFixedStringArrayRequiresElementWidthAndEncoding(t *testing.T) {
	for _, tc := range []struct {
		name  string
		field VBAUDTFieldLayout
	}{
		{"missing width", VBAUDTFieldLayout{Kind: runtime.ArrayKind, ElementKind: runtime.StringKind, Encoding: "ASCII", ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}},
		{"missing encoding", VBAUDTFieldLayout{Kind: runtime.ArrayKind, ElementKind: runtime.StringKind, ElementSize: 4, ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}},
		{"unsupported encoding", VBAUDTFieldLayout{Kind: runtime.ArrayKind, ElementKind: runtime.StringKind, ElementSize: 4, Encoding: "UTF-8", ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}},
		{"oversized element", VBAUDTFieldLayout{Kind: runtime.ArrayKind, ElementKind: runtime.StringKind, ElementSize: maxVBAUDTFixedStringLength + 1, Encoding: "ASCII", ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.field.Name = "Items"
			tc.field.Offset = 0
			if _, err := NewVBAUDTLayout("Invalid", []VBAUDTFieldLayout{tc.field}); err == nil {
				t.Fatal("expected invalid fixed String array declaration")
			}
		})
	}
}

func TestVBAUDTLayoutFixedArrayRoundTripAndBoundsValidation(t *testing.T) {
	layout, err := NewVBAUDTLayout("Samples", []VBAUDTFieldLayout{
		{Name: "Values", Kind: runtime.ArrayKind, Offset: 0, ArrayBounds: []runtime.ArrayBound{{Lower: 1, Upper: 3}}, ElementKind: runtime.IntegerKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 3}}, runtime.Integer(0))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []int16{10, 20, 30} {
		if err := array.SetArrayAt([]int64{int64(i + 1)}, runtime.Integer(value)); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := layout.Encode(map[string]runtime.Variant{"Values": array})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := layout.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	gotArray, err := decoded["Values"].ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := gotArray.Int64(); got != 20 {
		t.Fatalf("array element = %d, want 20", got)
	}
	wrongBounds, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, runtime.Integer(0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := layout.Encode(map[string]runtime.Variant{"Values": wrongBounds}); err == nil {
		t.Fatal("expected mismatched array bounds to be rejected")
	}
	if _, err := layout.Encode(map[string]runtime.Variant{"Values": runtime.UnallocatedArrayWithDefault(runtime.Integer(0))}); err == nil {
		t.Fatal("expected unallocated dynamic array to be rejected")
	}
}

func TestVBAUDTLayoutNestedTypeMismatchAndArrayMetadataValidation(t *testing.T) {
	child, err := NewVBAUDTLayout("Child", []VBAUDTFieldLayout{{Name: "N", Kind: runtime.LongKind, Offset: 0}})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := NewVBAUDTLayout("Parent", []VBAUDTFieldLayout{{Name: "Child", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &child}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parent.Encode(map[string]runtime.Variant{"Child": runtime.UserDefinedValue("Other", map[string]runtime.Variant{"N": runtime.Long(1)})}); err == nil {
		t.Fatal("expected nested UDT type mismatch")
	}
	if _, err := NewVBAUDTLayout("BadArray", []VBAUDTFieldLayout{{Name: "Values", Kind: runtime.ArrayKind, Offset: 0}}); err == nil {
		t.Fatal("expected array without fixed bounds to be rejected")
	}
}

func TestVBAUDTLayoutFixedArrayOfNestedUDTRoundTrip(t *testing.T) {
	child, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
		{Name: "Y", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTLayout("Drawing", []VBAUDTFieldLayout{
		{Name: "Points", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.UserDefinedKind,
			ArrayElementNested: &child, ArrayBounds: []runtime.ArrayBound{{Lower: 1, Upper: 2}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	points, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	for i, pair := range [][2]int32{{10, 20}, {30, 40}} {
		value := runtime.UserDefinedValue("Point", map[string]runtime.Variant{
			"X": runtime.Long(int32(pair[0])), "Y": runtime.Long(int32(pair[1])),
		})
		if err := points.SetArrayAt([]int64{int64(i + 1)}, value); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := layout.Encode(map[string]runtime.Variant{"Points": points})
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) != 16 {
		t.Fatalf("encoded size = %d, want 16", len(encoded))
	}
	decoded, err := layout.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	gotPoints := decoded["Points"]
	for i, want := range [][2]int64{{10, 20}, {30, 40}} {
		got, err := gotPoints.ArrayAt([]int64{int64(i + 1)})
		if err != nil {
			t.Fatal(err)
		}
		if name, _ := got.UserDefinedTypeName(); name != "Point" {
			t.Fatalf("element %d type = %q, want Point", i+1, name)
		}
		x, err := got.Field("X")
		if err != nil {
			t.Fatal(err)
		}
		y, err := got.Field("Y")
		if err != nil {
			t.Fatal(err)
		}
		xv, _ := x.Int64()
		yv, _ := y.Int64()
		if xv != want[0] || yv != want[1] {
			t.Fatalf("element %d = (%d,%d), want (%d,%d)", i+1, xv, yv, want[0], want[1])
		}
	}
	reencoded, err := layout.Encode(decoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reencoded, encoded) {
		t.Fatalf("nested UDT array round-trip changed bytes: got %x, want %x", reencoded, encoded)
	}
}

func TestVBAUDTLayoutRejectsOverflowingFixedArrayBounds(t *testing.T) {
	tests := []struct {
		name  string
		bound runtime.ArrayBound
	}{
		{name: "full-int64-range", bound: runtime.ArrayBound{Lower: -1 << 63, Upper: 1<<63 - 1}},
		{name: "oversized-negative-range", bound: runtime.ArrayBound{Lower: -1 << 63, Upper: -1<<63 + (1 << 24)}},
		{name: "over-limit-positive-range", bound: runtime.ArrayBound{Lower: 0, Upper: 1 << 24}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewVBAUDTLayout("Overflow", []VBAUDTFieldLayout{{
				Name: "Values", Kind: runtime.ArrayKind, Offset: 0,
				ArrayBounds: []runtime.ArrayBound{test.bound}, ElementKind: runtime.ByteKind,
			}})
			if err == nil {
				t.Fatalf("expected oversized bounds %d To %d to be rejected", test.bound.Lower, test.bound.Upper)
			}
		})
	}
}

func TestVBAUDTLayoutSnapshotsNestedLayoutMetadata(t *testing.T) {
	child, err := NewVBAUDTLayout("Child", []VBAUDTFieldLayout{
		{Name: "Value", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := NewVBAUDTLayout("Parent", []VBAUDTFieldLayout{
		{Name: "Nested", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Mutating the original child after parent construction must not alter
	// the parent's validated nested byte layout.
	child.Fields[0].Offset = 4
	child.Size = 8
	value := runtime.UserDefinedValue("Parent", map[string]runtime.Variant{
		"Nested": runtime.UserDefinedValue("Child", map[string]runtime.Variant{
			"Value": runtime.Long(int32(0x12345678)),
		}),
	})
	nested, err := value.Field("Nested")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := parent.Encode(map[string]runtime.Variant{"Nested": nested})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(encoded); got != 4 {
		t.Fatalf("encoded parent size = %d, want 4 (original nested layout)", got)
	}
	decoded, err := parent.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	decodedNested, err := decoded["Nested"].Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := decodedNested.Int64(); got != 0x12345678 {
		t.Fatalf("nested value = %#x, want %#x", got, int64(0x12345678))
	}
}

func TestVBAUDTLayoutRejectsUnknownValueFields(t *testing.T) {
	layout, err := NewVBAUDTLayout("Pair", []VBAUDTFieldLayout{
		{Name: "Left", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := layout.Encode(map[string]runtime.Variant{
		"Left": runtime.Long(1), "Typo": runtime.Long(2),
	}); err == nil {
		t.Fatal("expected unknown field to be rejected")
	}
}

func TestVBAUDTLayoutRejectsRecursiveNestedLayout(t *testing.T) {
	cyclic := &VBAUDTLayout{Name: "Recursive", Size: 4}
	cyclic.Fields = []VBAUDTFieldLayout{{
		Name: "Next", Kind: runtime.UserDefinedKind, Offset: 0, Size: 4, Nested: cyclic,
	}}
	_, err := NewVBAUDTLayout("Root", []VBAUDTFieldLayout{{
		Name: "Child", Kind: runtime.UserDefinedKind, Offset: 0, Nested: cyclic,
	}})
	if err == nil {
		t.Fatal("expected recursive by-value nested layout to be rejected")
	}
}


func TestRandomFileUDTRecordRoundTripPreservesNestedIdentity(t *testing.T) {
	child, err := NewVBAUDTLayout("Address", []VBAUDTFieldLayout{
		{Name: "Zip", Kind: runtime.LongKind, Offset: 0},
		{Name: "Unit", Kind: runtime.IntegerKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := NewVBAUDTLayout("Person", []VBAUDTFieldLayout{
		{Name: "ID", Kind: runtime.LongLongKind, Offset: 0},
		{Name: "Home", Kind: runtime.UserDefinedKind, Offset: 8, Nested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, fs := newFileIOContext()
	fs.files["udt-records.dat"] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(31, "udt-records.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(31, parent.Size); err != nil {
		t.Fatal(err)
	}
	value := runtime.UserDefinedValueWithIdentity("Person", "project:module:person", map[string]runtime.Variant{
		"ID": runtime.LongLong(99),
		"Home": runtime.UserDefinedValueWithIdentity("Address", "project:module:address", map[string]runtime.Variant{
			"Zip": runtime.Long(10001), "Unit": runtime.Integer(12),
		}),
	})
	if err := ctx.PutFileUDTRecord(31, 1, parent, value); err != nil {
		t.Fatal(err)
	}
	destination := runtime.UserDefinedValueWithIdentity("Person", "project:module:person", map[string]runtime.Variant{
		"ID": runtime.LongLong(0),
		"Home": runtime.UserDefinedValueWithIdentity("Address", "project:module:address", map[string]runtime.Variant{
			"Zip": runtime.Long(0), "Unit": runtime.Integer(0),
		}),
	})
	got, err := ctx.GetFileUDTRecord(31, 1, parent, destination)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := got.UserDefinedTypeIdentity()
	home, err := got.Field("Home")
	if err != nil {
		t.Fatal(err)
	}
	homeID, _ := home.UserDefinedTypeIdentity()
	zip, err := home.Field("Zip")
	if err != nil {
		t.Fatal(err)
	}
	zipValue, _ := zip.Int64()
	if id != "project:module:person" || homeID != "project:module:address" || zipValue != 10001 {
		t.Fatalf("decoded identities/value = %q, %q, %d", id, homeID, zipValue)
	}
}

func TestRandomFileUDTRecordRequiresMatchingRecordLengthAndType(t *testing.T) {
	layout, err := NewVBAUDTLayout("Pair", []VBAUDTFieldLayout{
		{Name: "Left", Kind: runtime.LongKind, Offset: 0},
		{Name: "Right", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, fs := newFileIOContext()
	fs.files["udt-mismatch.dat"] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(32, "udt-mismatch.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(32, layout.Size+4); err != nil {
		t.Fatal(err)
	}
	value := runtime.UserDefinedValue("Pair", map[string]runtime.Variant{"Left": runtime.Long(1), "Right": runtime.Long(2)})
	if err := ctx.PutFileUDTRecord(32, 1, layout, value); err == nil {
		t.Fatal("expected configured record length mismatch")
	}
	if len(fs.files["udt-mismatch.dat"].data) != 0 {
		t.Fatalf("record-length mismatch wrote bytes: %v", fs.files["udt-mismatch.dat"].data)
	}
	if position, err := fs.files["udt-mismatch.dat"].Seek(0, io.SeekCurrent); err != nil || position != 0 {
		t.Fatalf("record-length mismatch moved stream to %d, %v; want 0", position, err)
	}
	if got, err := ctx.Loc(32); err != nil || got != 0 {
		t.Fatalf("record-length mismatch changed Random Loc to %d, %v; want 0", got, err)
	}
	if err := ctx.SetRandomRecordLength(32, layout.Size); err != nil {
		t.Fatal(err)
	}
	wrong := runtime.UserDefinedValue("Other", map[string]runtime.Variant{"Left": runtime.Long(1), "Right": runtime.Long(2)})
	file := ctx.openFiles[32]
	file.lastGetIncomplete = true
	if err := ctx.PutFileUDTRecord(32, 1, layout, wrong); err == nil {
		t.Fatal("expected UDT type mismatch")
	}
	if len(fs.files["udt-mismatch.dat"].data) != 0 {
		t.Fatalf("UDT type mismatch wrote bytes: %v", fs.files["udt-mismatch.dat"].data)
	}
	if position, seekErr := fs.files["udt-mismatch.dat"].Seek(0, io.SeekCurrent); seekErr != nil || position != 0 {
		t.Fatalf("UDT type mismatch moved stream to %d, %v; want 0", position, seekErr)
	}
	if got, locErr := ctx.Loc(32); locErr != nil || got != 0 {
		t.Fatalf("UDT type mismatch changed Random Loc to %d, %v; want 0", got, locErr)
	}
	if !file.lastGetIncomplete {
		t.Fatal("UDT type mismatch cleared the previous incomplete-Get state")
	}
}


func TestVBAUDTLayoutRejectsOversizedRecordBeforeAllocation(t *testing.T) {
	_, err := NewVBAUDTLayout("Oversized", []VBAUDTFieldLayout{
		{Name: "Value", Kind: runtime.ByteKind, Offset: 1 << 24},
	})
	if err == nil {
		t.Fatal("expected record size limit error")
	}
}


func TestVBAUDTLayoutMultidimensionalNestedUDTArrayRoundTrip(t *testing.T) {
	pointLayout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
		{Name: "Y", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 3, Upper: 4}}
	layout, err := NewVBAUDTLayout("Grid", []VBAUDTFieldLayout{
		{Name: "Cells", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.UserDefinedKind,
			ArrayElementNested: &pointLayout, ArrayBounds: bounds},
	})
	if err != nil {
		t.Fatal(err)
	}
	cells, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	items := []struct {
		indices []int64
		x, y    int32
	}{
		{[]int64{-1, 3}, 13, 14},
		{[]int64{-1, 4}, 15, 16},
		{[]int64{0, 3}, 23, 24},
		{[]int64{0, 4}, 25, 26},
	}
	for _, item := range items {
		value := runtime.UserDefinedValue("Point", map[string]runtime.Variant{
			"X": runtime.Long(int32(item.x)), "Y": runtime.Long(int32(item.y)),
		})
		if err := cells.SetArrayAt(item.indices, value); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := layout.Encode(map[string]runtime.Variant{"Cells": cells})
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) != 32 {
		t.Fatalf("encoded size = %d, want 32", len(encoded))
	}
	decoded, err := layout.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	gotCells := decoded["Cells"]
	gotBounds, err := gotCells.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBounds) != 2 || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
		t.Fatalf("decoded bounds = %#v, want %#v", gotBounds, bounds)
	}
	for _, item := range items {
		got, err := gotCells.ArrayAt(item.indices)
		if err != nil {
			t.Fatal(err)
		}
		x, err := got.Field("X")
		if err != nil {
			t.Fatal(err)
		}
		y, err := got.Field("Y")
		if err != nil {
			t.Fatal(err)
		}
		xv, _ := x.Int64()
		yv, _ := y.Int64()
		if xv != int64(item.x) || yv != int64(item.y) {
			t.Fatalf("Cells%v = (%d,%d), want (%d,%d)", item.indices, xv, yv, item.x, item.y)
		}
	}
	reencoded, err := layout.Encode(decoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reencoded, encoded) {
		t.Fatalf("multidimensional nested UDT array changed bytes: got %x, want %x", reencoded, encoded)
	}
}


func TestVBAUDTLayoutCodecRevalidatesMutatedFieldOffsets(t *testing.T) {
	layout, err := NewVBAUDTLayout("Mutable", []VBAUDTFieldLayout{
		{Name: "First", Kind: runtime.LongKind, Offset: 0},
		{Name: "Second", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	layout.Fields[1].Offset = 2
	values := map[string]runtime.Variant{
		"First": runtime.Long(1), "Second": runtime.Long(2),
	}
	if _, err := layout.Encode(values); err == nil {
		t.Fatal("Encode accepted overlapping fields after layout mutation")
	}
	if _, err := layout.Decode(make([]byte, layout.Size)); err == nil {
		t.Fatal("Decode accepted overlapping fields after layout mutation")
	}
}

func TestVBAUDTLayoutCodecRejectsMutatedRecordSizeAndPreservesTailPadding(t *testing.T) {
	layout, err := NewVBAUDTLayout("MutableSize", []VBAUDTFieldLayout{
		{Name: "Value", Kind: runtime.ByteKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	layout.Size = 0
	if _, err := layout.Encode(map[string]runtime.Variant{"Value": runtime.Byte(7)}); err == nil {
		t.Fatal("Encode accepted zero record size after mutation")
	}
	if _, err := layout.Decode([]byte{7}); err == nil {
		t.Fatal("Decode accepted zero record size after mutation")
	}

	padded, err := NewVBAUDTLayout("Padded", []VBAUDTFieldLayout{
		{Name: "Value", Kind: runtime.ByteKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	padded.Size = 8
	encoded, err := padded.Encode(map[string]runtime.Variant{"Value": runtime.Byte(9)})
	if err != nil {
		t.Fatalf("encode valid aggregate tail padding: %v", err)
	}
	if len(encoded) != 8 {
		t.Fatalf("encoded size = %d, want 8 including aggregate tail padding", len(encoded))
	}
	decoded, err := padded.Decode(encoded)
	if err != nil {
		t.Fatalf("decode valid aggregate tail padding: %v", err)
	}
	value, _ := decoded["Value"].Uint64()
	if value != 9 {
		t.Fatalf("decoded Value = %d, want 9", value)
	}
}

func TestVBAUDTLayoutCodecRevalidatesMutatedNestedLayout(t *testing.T) {
	child, err := NewVBAUDTLayout("Child", []VBAUDTFieldLayout{
		{Name: "Left", Kind: runtime.LongKind, Offset: 0},
		{Name: "Right", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := NewVBAUDTLayout("Parent", []VBAUDTFieldLayout{
		{Name: "Nested", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}
	parent.Fields[0].Nested.Fields[1].Offset = 2
	value := runtime.UserDefinedValue("Parent", map[string]runtime.Variant{
		"Nested": runtime.UserDefinedValue("Child", map[string]runtime.Variant{
			"Left": runtime.Long(1), "Right": runtime.Long(2),
		}),
	})
	if _, err := EncodeVBAUDTValue(parent, value); err == nil {
		t.Fatal("nested layout mutation bypassed codec validation")
	}
	if _, err := parent.Decode(make([]byte, parent.Size)); err == nil {
		t.Fatal("nested layout mutation bypassed decode validation")
	}
}


func TestVBAUDTLayoutRejectsForeignNestedDeclarationIdentity(t *testing.T) {
	child, err := NewVBAUDTLayout("Address", []VBAUDTFieldLayout{
		{Name: "Zip", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil { t.Fatal(err) }
	child.TypeIdentity = "project.module.address"
	parent, err := NewVBAUDTLayout("Person", []VBAUDTFieldLayout{
		{Name: "Home", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &child},
		{Name: "Homes", Kind: runtime.ArrayKind, Offset: 4, ElementKind: runtime.UserDefinedKind,
			ArrayElementNested: &child, ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}},
	})
	if err != nil { t.Fatal(err) }
	foreign := runtime.UserDefinedValueWithIdentity("Address", "other.module.address", map[string]runtime.Variant{"Zip": runtime.Long(10001)})
	foreignHomes, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, foreign)
	if err != nil { t.Fatal(err) }
	local := runtime.UserDefinedValueWithIdentity("Address", child.TypeIdentity, map[string]runtime.Variant{"Zip": runtime.Long(10001)})
	localHomes, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, local)
	if err != nil { t.Fatal(err) }
	if _, err := parent.Encode(map[string]runtime.Variant{"Home": foreign, "Homes": localHomes}); err == nil {
		t.Fatal("encoder accepted a same-named scalar nested UDT from another declaration")
	}
	if _, err := parent.Encode(map[string]runtime.Variant{"Home": local, "Homes": foreignHomes}); err == nil {
		t.Fatal("encoder accepted a same-named array element UDT from another declaration")
	}
	encoded, err := parent.Encode(map[string]runtime.Variant{"Home": local, "Homes": localHomes})
	if err != nil { t.Fatalf("encoder rejected matching nested UDT identities: %v", err) }
	decoded, err := parent.Decode(encoded)
	if err != nil { t.Fatal(err) }
	gotHome, err := decoded["Home"].UserDefinedTypeIdentity()
	if err != nil || gotHome != child.TypeIdentity {
		t.Fatalf("decoded nested identity = %q, err=%v", gotHome, err)
	}
	gotHomes, err := decoded["Homes"].ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	gotArrayIdentity, err := gotHomes.UserDefinedTypeIdentity()
	if err != nil || gotArrayIdentity != child.TypeIdentity {
		t.Fatalf("decoded nested array identity = %q, err=%v", gotArrayIdentity, err)
	}
}


func TestVBAUDTFixedEnumArrayRetainsElementAssignmentConstraintAfterDecode(t *testing.T) {
	enumValue, err := runtime.Long(1).WithEnumType("Color", "project:module:Color")
	if err != nil { t.Fatal(err) }
	foreignEnum, err := runtime.Long(2).WithEnumType("State", "project:module:State")
	if err != nil { t.Fatal(err) }
	layout, err := NewVBAUDTLayout("Palette", []VBAUDTFieldLayout{
		{Name: "Colors", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.LongKind,
			ElementEnumTypeName: "Color", ElementEnumTypeIdentity: "project:module:Color",
			ArrayBounds: []runtime.ArrayBound{{Lower: 1, Upper: 2}}},
	})
	if err != nil { t.Fatal(err) }
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, enumValue)
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{1}, enumValue); err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{2}, enumValue); err != nil { t.Fatal(err) }
	encoded, err := layout.Encode(map[string]runtime.Variant{"Colors": array})
	if err != nil { t.Fatal(err) }
	decoded, err := layout.Decode(encoded)
	if err != nil { t.Fatal(err) }
	got := decoded["Colors"]
	if err := got.SetArrayAt([]int64{1}, foreignEnum); err == nil {
		t.Fatal("decoded fixed Enum array accepted an element from another Enum declaration")
	}
	if err := got.SetArrayAt([]int64{1}, enumValue); err != nil {
		t.Fatalf("decoded fixed Enum array rejected a value of its declared Enum: %v", err)
	}
}

func TestVBAUDTFixedNestedUDTArrayRetainsElementAssignmentConstraintAfterDecode(t *testing.T) {
	child, err := NewVBAUDTLayout("Address", []VBAUDTFieldLayout{
		{Name: "Zip", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil { t.Fatal(err) }
	child.TypeIdentity = "project:moduleA:Address"
	foreign := runtime.UserDefinedValueWithIdentity("Address", "project:moduleB:Address", map[string]runtime.Variant{"Zip": runtime.Long(2)})
	local := runtime.UserDefinedValueWithIdentity("Address", child.TypeIdentity, map[string]runtime.Variant{"Zip": runtime.Long(1)})
	layout, err := NewVBAUDTLayout("Directory", []VBAUDTFieldLayout{
		{Name: "Entries", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.UserDefinedKind,
			ArrayElementNested: &child, ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}},
	})
	if err != nil { t.Fatal(err) }
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, local)
	if err != nil { t.Fatal(err) }
	encoded, err := layout.Encode(map[string]runtime.Variant{"Entries": array})
	if err != nil { t.Fatal(err) }
	decoded, err := layout.Decode(encoded)
	if err != nil { t.Fatal(err) }
	got := decoded["Entries"]
	if err := got.SetArrayAt([]int64{0}, foreign); err == nil {
		t.Fatal("decoded fixed UDT array accepted an element from another declaration")
	}
	if err := got.SetArrayAt([]int64{0}, local); err != nil {
		t.Fatalf("decoded fixed UDT array rejected its declared element type: %v", err)
	}
}


func TestVBAUDTMultidimensionalFixedEnumArrayRetainsDeclarationAfterDecode(t *testing.T) {
	const enumIdentity = "project:module:Priority"
	value, err := runtime.Long(1).WithEnumType("Priority", enumIdentity)
	if err != nil { t.Fatal(err) }
	foreign, err := runtime.Long(2).WithEnumType("Status", "project:module:Status")
	if err != nil { t.Fatal(err) }
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 3}}
	layout, err := NewVBAUDTLayout("MatrixRecord", []VBAUDTFieldLayout{
		{Name: "Priorities", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.LongKind,
			ElementEnumTypeName: "Priority", ElementEnumTypeIdentity: enumIdentity, ArrayBounds: bounds},
	})
	if err != nil { t.Fatal(err) }
	array, err := runtime.ArrayWithBounds(bounds, value)
	if err != nil { t.Fatal(err) }
	for _, indices := range [][]int64{{-1, 2}, {-1, 3}, {0, 2}, {0, 3}} {
		if err := array.SetArrayAt(indices, value); err != nil { t.Fatal(err) }
	}
	encoded, err := layout.Encode(map[string]runtime.Variant{"Priorities": array})
	if err != nil { t.Fatal(err) }
	decoded, err := layout.Decode(encoded)
	if err != nil { t.Fatal(err) }
	got := decoded["Priorities"]
	gotBounds, err := got.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(gotBounds) != 2 || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
		t.Fatalf("decoded bounds = %#v, want %#v", gotBounds, bounds)
	}
	if err := got.SetArrayAt([]int64{0, 3}, foreign); err == nil {
		t.Fatal("decoded multidimensional fixed Enum array accepted a foreign Enum declaration")
	}
	if err := got.SetArrayAt([]int64{0, 3}, value); err != nil {
		t.Fatalf("decoded multidimensional fixed Enum array rejected its declared Enum: %v", err)
	}
}


func TestVBAUDTStreamRandomRoundTripUsesDeclarationOrderWithoutPadding(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("Child", []VBAUDTStreamField{
		{Name: "Code", Kind: runtime.IntegerKind},
		{Name: "Label", Kind: runtime.StringKind},
	})
	if err != nil { t.Fatal(err) }
	child.TypeIdentity = "project:Child"
	parent, err := NewVBAUDTStreamLayout("Parent", []VBAUDTStreamField{
		{Name: "Prefix", Kind: runtime.ByteKind},
		{Name: "Payload", Variant: true},
		{Name: "Child", Kind: runtime.UserDefinedKind, Nested: &child},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil { t.Fatal(err) }
	parent.TypeIdentity = "project:Parent"
	childValue := runtime.UserDefinedValueWithIdentity("Child", child.TypeIdentity, map[string]runtime.Variant{
		"Code": runtime.Integer(7), "Label": runtime.String("ok"),
	})
	values := map[string]runtime.Variant{
		"Prefix": runtime.Byte(0x5a),
		"Payload": runtime.String("v\x00ba"),
		"Child": childValue,
		"Tail": runtime.Long(0x12345678),
	}
	encoded, err := parent.EncodeRandom(values)
	if err != nil { t.Fatal(err) }
	// Byte, Variant descriptor + Random string descriptor/payload, nested
	// Integer + Random string descriptor/payload, and Long: no alignment gaps.
	want := []byte{0x5a, 0x08, 0x00, 0x04, 0x00, 'v', 0x00, 'b', 'a', 0x07, 0x00, 0x02, 0x00, 'o', 'k', 0x78, 0x56, 0x34, 0x12}
	if !bytes.Equal(encoded, want) { t.Fatalf("encoded = %x, want %x", encoded, want) }
	withTail := append(append([]byte(nil), encoded...), 0xaa, 0xbb)
	decoded, consumed, err := parent.DecodeRandom(withTail)
	if err != nil { t.Fatal(err) }
	if consumed != len(encoded) { t.Fatalf("consumed = %d, want %d", consumed, len(encoded)) }
	if decoded["Prefix"].Kind() != runtime.ByteKind { t.Fatalf("Prefix kind = %s", decoded["Prefix"].Kind()) }
	if equal, _ := decoded["Payload"].Equal(runtime.String("v\x00ba")); !equal { t.Fatalf("Payload = %v", decoded["Payload"]) }
	if equal, _ := decoded["Tail"].Equal(runtime.Long(0x12345678)); !equal { t.Fatalf("Tail = %v", decoded["Tail"]) }
	gotChild, err := decoded["Child"].Field("Label")
	if err != nil { t.Fatal(err) }
	if equal, _ := gotChild.Equal(runtime.String("ok")); !equal { t.Fatalf("nested Label = %v", gotChild) }
	if identity, _ := decoded["Child"].UserDefinedTypeIdentity(); identity != child.TypeIdentity {
		t.Fatalf("nested identity = %q, want %q", identity, child.TypeIdentity)
	}
}

func TestVBAUDTStreamVariantScalarRoundTripsAllSupportedSubtypes(t *testing.T) {
	decimal := mustVBAFileTestDecimal(t, "-123.45")
	tests := []struct {
		name       string
		value      runtime.Variant
		descriptor uint16
	}{
		{name: "Empty", value: runtime.Empty(), descriptor: 0x0000},
		{name: "Null", value: runtime.Null(), descriptor: 0x0001},
		{name: "Integer", value: runtime.Integer(-1234), descriptor: 0x0002},
		{name: "Long", value: runtime.Long(-1234567), descriptor: 0x0003},
		{name: "Single", value: runtime.Single(1.25), descriptor: 0x0004},
		{name: "Double", value: runtime.Double(-9876.125), descriptor: 0x0005},
		{name: "Currency", value: runtime.Currency(-123456), descriptor: 0x0006},
		{name: "Date", value: runtime.Date(time.Date(2024, 3, 14, 15, 9, 26, 0, time.UTC)), descriptor: 0x0007},
		{name: "String", value: runtime.String("vba"), descriptor: 0x0008},
		{name: "Error", value: runtime.ErrorValue(-2146828283), descriptor: 0x0010},
		{name: "Boolean", value: runtime.Boolean(true), descriptor: 0x0011},
		{name: "Decimal", value: decimal, descriptor: 0x0014},
		{name: "LongLong", value: runtime.LongLong(-1 << 40), descriptor: 0x0020},
	}

	layout, err := NewVBAUDTStreamLayout("VariantScalarRecord", []VBAUDTStreamField{
		{Name: "Value", Variant: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := layout.EncodeRandom(map[string]runtime.Variant{"Value": test.value})
			if err != nil {
				t.Fatalf("EncodeRandom: %v", err)
			}
			if len(encoded) < 2 {
				t.Fatalf("encoded record has no complete Variant descriptor: %x", encoded)
			}
			if got := binary.LittleEndian.Uint16(encoded[:2]); got != test.descriptor {
				t.Fatalf("Variant descriptor = 0x%04x, want 0x%04x", got, test.descriptor)
			}

			withFollowing := append(append([]byte(nil), encoded...), 0xfa, 0xce)
			decoded, consumed, err := layout.DecodeRandom(withFollowing)
			if err != nil {
				t.Fatalf("DecodeRandom: %v", err)
			}
			if consumed != len(encoded) {
				t.Fatalf("consumed = %d, want %d", consumed, len(encoded))
			}
			if !bytes.Equal(withFollowing[consumed:], []byte{0xfa, 0xce}) {
				t.Fatalf("following record bytes = %x, want face", withFollowing[consumed:])
			}
			got := decoded["Value"]
			if got.Kind() != test.value.Kind() {
				t.Fatalf("decoded subtype = %s, want %s", got.Kind(), test.value.Kind())
			}
			equal, equalErr := got.Equal(test.value)
			if equalErr != nil || !equal {
				t.Fatalf("decoded value = %v, want %v (equal=%v, err=%v)", got, test.value, equal, equalErr)
			}
		})
	}
}

func TestVBAUDTStreamRandomRejectsInvalidLayoutsAndValues(t *testing.T) {
	if _, err := NewVBAUDTStreamLayout("Bad", []VBAUDTStreamField{{Name: "Value", Kind: runtime.LongPtrKind}}); err == nil {
		t.Fatal("expected unsupported scalar kind to be rejected")
	}
	layout, err := NewVBAUDTStreamLayout("Record", []VBAUDTStreamField{{Name: "Value", Kind: runtime.LongKind}})
	if err != nil { t.Fatal(err) }
	if _, err := layout.EncodeRandom(map[string]runtime.Variant{"Value": runtime.String("wrong")}); err == nil {
		t.Fatal("expected mismatched field kind to be rejected")
	}
	if _, err := layout.EncodeRandom(map[string]runtime.Variant{}); err == nil {
		t.Fatal("expected missing field to be rejected")
	}
	if _, _, err := layout.DecodeRandom([]byte{1, 2}); err == nil {
		t.Fatal("expected truncated scalar member to be rejected")
	}
	variantLayout, err := NewVBAUDTStreamLayout("VariantRecord", []VBAUDTStreamField{{Name: "Value", Variant: true}})
	if err != nil { t.Fatal(err) }
	if _, err := variantLayout.EncodeRandom(map[string]runtime.Variant{"Value": runtime.Nothing()}); err == nil {
		t.Fatal("expected unsupported Variant subtype to be rejected")
	}
}


func TestVBAUDTStreamRandomRoundTripDynamicArrayMembers(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -2, Upper: 0}, {Lower: 4, Upper: 4}}
	longArray, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	for i, value := range []int32{11, 22, 33} {
		if err := longArray.SetElement(i, runtime.Long(value)); err != nil { t.Fatal(err) }
	}
	stringBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	stringArray, err := runtime.ArrayWithBounds(stringBounds, runtime.String(""))
	if err != nil { t.Fatal(err) }
	if err := stringArray.SetElement(0, runtime.String("alpha")); err != nil { t.Fatal(err) }
	if err := stringArray.SetElement(1, runtime.String("be\x00ta")); err != nil { t.Fatal(err) }
	variantBounds := []runtime.ArrayBound{{Lower: 1, Upper: 2}}
	variantArray, err := runtime.ArrayWithBounds(variantBounds, runtime.Empty())
	if err != nil { t.Fatal(err) }
	if err := variantArray.SetElement(0, runtime.String("fi\x00rst")); err != nil { t.Fatal(err) }
	if err := variantArray.SetElement(1, runtime.Long(99)); err != nil { t.Fatal(err) }
	layout, err := NewVBAUDTStreamLayout("ArrayRecord", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.LongKind},
		{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
		{Name: "Names", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind},
		{Name: "End", Kind: runtime.IntegerKind},
	})
	if err != nil { t.Fatal(err) }
	encoded, err := layout.EncodeRandom(map[string]runtime.Variant{
		"Values": longArray, "Items": variantArray, "Names": stringArray, "End": runtime.Integer(7),
	})
	if err != nil { t.Fatal(err) }
	withTrailing := append(append([]byte(nil), encoded...), 0xaa, 0xbb)
	decoded, consumed, err := layout.DecodeRandom(withTrailing)
	if err != nil { t.Fatal(err) }
	if consumed != len(encoded) { t.Fatalf("consumed = %d, want %d", consumed, len(encoded)) }
	gotBounds, err := decoded["Values"].ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(gotBounds) != len(bounds) || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
		t.Fatalf("dynamic Long bounds = %#v, want %#v", gotBounds, bounds)
	}
	for i, want := range []int32{11, 22, 33} {
		got, err := decoded["Values"].Element(i)
		if err != nil { t.Fatal(err) }
		if n, _ := got.Int64(); n != int64(want) { t.Errorf("Values[%d] = %d, want %d", i, n, want) }
	}
	first, err := decoded["Items"].Element(0)
	if err != nil { t.Fatal(err) }
	if equal, _ := first.Equal(runtime.String("fi\x00rst")); !equal { t.Fatalf("Items[0] = %v", first) }
	second, err := decoded["Items"].Element(1)
	if err != nil { t.Fatal(err) }
	if n, _ := second.Int64(); n != 99 { t.Fatalf("Items[1] = %d, want 99", n) }
	name, err := decoded["Names"].Element(1)
	if err != nil { t.Fatal(err) }
	if equal, _ := name.Equal(runtime.String("be\x00ta")); !equal { t.Fatalf("Names[1] = %v", name) }
	if equal, _ := decoded["End"].Equal(runtime.Integer(7)); !equal { t.Fatalf("End = %v", decoded["End"]) }
}

func TestVBAUDTStreamRandomRejectsInvalidDynamicArrayMembers(t *testing.T) {
	if _, err := NewVBAUDTStreamLayout("Bad", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.ArrayKind},
	}); err == nil { t.Fatal("expected unsupported nested array element kind to be rejected") }
	layout, err := NewVBAUDTStreamLayout("Record", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.LongKind},
	})
	if err != nil { t.Fatal(err) }
	if _, err := layout.EncodeRandom(map[string]runtime.Variant{"Values": runtime.Long(1)}); err == nil {
		t.Fatal("expected non-array dynamic member to be rejected")
	}
	if _, err := layout.EncodeRandom(map[string]runtime.Variant{"Values": runtime.UnallocatedArrayWithDefault(runtime.Long(0))}); err == nil {
		t.Fatal("expected an unallocated dynamic array with no dimensions to be rejected")
	}
	if _, _, err := layout.DecodeRandom([]byte{1, 0, 0, 0}); err == nil {
		t.Fatal("expected truncated dynamic-array descriptor to be rejected")
	}
}


func TestVBAUDTStreamRandomRoundTripFixedArrayMembers(t *testing.T) {
	longBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	longs, err := runtime.ArrayWithBounds(longBounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	for i, value := range []int32{101, 202, 303} {
		if err := longs.SetElement(i, runtime.Long(value)); err != nil { t.Fatal(err) }
	}
	stringBounds := []runtime.ArrayBound{{Lower: 2, Upper: 3}}
	stringsArray, err := runtime.ArrayWithBounds(stringBounds, runtime.String(""))
	if err != nil { t.Fatal(err) }
	if err := stringsArray.SetElement(0, runtime.String("A")); err != nil { t.Fatal(err) }
	if err := stringsArray.SetElement(1, runtime.String("BC")); err != nil { t.Fatal(err) }
	layout, err := NewVBAUDTStreamLayout("FixedArrayRecord", []VBAUDTStreamField{
		{Name: "Numbers", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: longBounds, ElementKind: runtime.LongKind},
		{Name: "Names", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: stringBounds, ElementKind: runtime.StringKind, ElementSize: 3},
		{Name: "Tail", Kind: runtime.IntegerKind},
	})
	if err != nil { t.Fatal(err) }
	encoded, err := layout.EncodeRandom(map[string]runtime.Variant{
		"Numbers": longs, "Names": stringsArray, "Tail": runtime.Integer(9),
	})
	if err != nil { t.Fatal(err) }
	withTrailing := append(append([]byte(nil), encoded...), 0xaa)
	decoded, consumed, err := layout.DecodeRandom(withTrailing)
	if err != nil { t.Fatal(err) }
	if consumed != len(encoded) { t.Fatalf("consumed = %d, want %d", consumed, len(encoded)) }
	gotBounds, err := decoded["Numbers"].ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(gotBounds) != 1 || gotBounds[0] != longBounds[0] { t.Fatalf("Numbers bounds = %#v", gotBounds) }
	for i, want := range []int64{101, 202, 303} {
		got, err := decoded["Numbers"].Element(i)
		if err != nil { t.Fatal(err) }
		if value, _ := got.Int64(); value != want { t.Errorf("Numbers[%d] = %d, want %d", i, value, want) }
	}
	first, err := decoded["Names"].Element(0)
	if err != nil { t.Fatal(err) }
	if value, _ := first.Text(); value != "A  " { t.Fatalf("Names[0] = %q, want fixed-width padding", value) }
	if equal, _ := decoded["Tail"].Equal(runtime.Integer(9)); !equal { t.Fatalf("Tail = %v", decoded["Tail"]) }
}

func TestVBAUDTStreamArrayBoundsValidation(t *testing.T) {
	tests := []struct {
		name    string
		bounds  []runtime.ArrayBound
		wantErr bool
	}{
		{name: "zero dimensions", bounds: nil, wantErr: true},
		{name: "maximum supported rank", bounds: func() []runtime.ArrayBound {
			bounds := make([]runtime.ArrayBound, 60)
			for i := range bounds {
				bounds[i] = runtime.ArrayBound{Lower: 0, Upper: 0}
			}
			return bounds
		}()},
		{name: "rank above maximum", bounds: func() []runtime.ArrayBound {
			bounds := make([]runtime.ArrayBound, 61)
			for i := range bounds {
				bounds[i] = runtime.ArrayBound{Lower: 0, Upper: 0}
			}
			return bounds
		}(), wantErr: true},
		{name: "lower bound below VBA Long", bounds: []runtime.ArrayBound{{Lower: math.MinInt32 - 1, Upper: math.MinInt32 - 1}}, wantErr: true},
		{name: "upper bound above VBA Long", bounds: []runtime.ArrayBound{{Lower: math.MaxInt32 + 1, Upper: math.MaxInt32 + 1}}, wantErr: true},
		{name: "minimum VBA Long lower bound", bounds: []runtime.ArrayBound{{Lower: math.MinInt32, Upper: math.MinInt32}}},
		{name: "maximum VBA Long upper bound", bounds: []runtime.ArrayBound{{Lower: math.MaxInt32, Upper: math.MaxInt32}}},
		{name: "full signed 64-bit range rejected before span overflow", bounds: []runtime.ArrayBound{{Lower: math.MinInt64, Upper: math.MaxInt64}}, wantErr: true},
		{name: "empty dimension", bounds: []runtime.ArrayBound{{Lower: 1, Upper: 0}}, wantErr: true},
		{name: "maximum supported element count", bounds: []runtime.ArrayBound{{Lower: 0, Upper: (1 << 24) - 1}}},
		{name: "element count above maximum", bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1 << 24}}, wantErr: true},
		{name: "multidimensional maximum supported element count", bounds: []runtime.ArrayBound{
			{Lower: -2048, Upper: 2047}, {Lower: 10, Upper: 4105},
		}},
		{name: "multidimensional element count above maximum", bounds: []runtime.ArrayBound{
			{Lower: -2048, Upper: 2048}, {Lower: 10, Upper: 4105},
		}, wantErr: true},
		{name: "product exceeds maximum before later dimensions", bounds: []runtime.ArrayBound{
			{Lower: 0, Upper: 1 << 24}, {Lower: 0, Upper: 1},
		}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := validateVBAUDTStreamArrayBounds(test.bounds)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateVBAUDTStreamArrayBounds() error = %v, wantErr %v", err, test.wantErr)
			}
			if err == nil && len(got) != len(test.bounds) {
				t.Fatalf("returned %d dimensions, want %d", len(got), len(test.bounds))
			}
		})
	}
}

func TestVBAUDTStreamFixedArrayBoundsMustFitVBALong(t *testing.T) {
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
			_, err := NewVBAUDTStreamLayout("OutOfRangeBounds", []VBAUDTStreamField{
				{Name: "Values", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: test.bounds, ElementKind: runtime.LongKind},
			})
			if err == nil {
				t.Fatal("expected fixed-array bounds outside the VBA Long range to be rejected")
			}
		})
	}
}

func TestVBAUDTStreamRandomRejectsInvalidFixedArrayMembers(t *testing.T) {
	if _, err := NewVBAUDTStreamLayout("MissingBounds", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, FixedArray: true, ElementKind: runtime.LongKind},
	}); err == nil { t.Fatal("expected fixed array without bounds to be rejected") }
	// Fixed Variant arrays are supported: each element carries its own
	// Random Put descriptor. Their round-trip and truncation coverage lives
	// with TestVBAUDTStreamFixedVariantArrayRoundTrip and its adjacent cases.
	if _, err := NewVBAUDTStreamLayout("VariantElements", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}, ElementKind: runtime.EmptyKind},
	}); err != nil { t.Fatalf("fixed Variant array layout: %v", err) }
	layout, err := NewVBAUDTStreamLayout("Record", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}, ElementKind: runtime.LongKind},
	})
	if err != nil { t.Fatal(err) }
	if _, _, err := layout.DecodeRandom([]byte{1, 2, 3}); err == nil { t.Fatal("expected truncated fixed array to be rejected") }
}


func TestVBAUDTStreamRandomRoundTripFixedNestedUDTArrayMembers(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("Child", []VBAUDTStreamField{
		{Name: "Code", Kind: runtime.LongKind},
		{Name: "Label", Kind: runtime.StringKind},
	})
	if err != nil { t.Fatal(err) }
	bounds := []runtime.ArrayBound{{Lower: -2, Upper: -1}, {Lower: 3, Upper: 3}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.UserDefinedValue("Child", map[string]runtime.Variant{
		"Code": runtime.Long(0), "Label": runtime.String(""),
	}))
	if err != nil { t.Fatal(err) }
	values := []runtime.Variant{
		runtime.UserDefinedValue("Child", map[string]runtime.Variant{"Code": runtime.Long(17), "Label": runtime.String("north")}),
		runtime.UserDefinedValue("Child", map[string]runtime.Variant{"Code": runtime.Long(29), "Label": runtime.String("south")}),
	}
	for i, value := range values {
		if err := array.SetElement(i, value); err != nil { t.Fatal(err) }
	}
	layout, err := NewVBAUDTStreamLayout("Parent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds, ElementKind: runtime.UserDefinedKind, ElementNested: &child},
		{Name: "Tail", Kind: runtime.IntegerKind},
	})
	if err != nil { t.Fatal(err) }
	encoded, err := layout.EncodeRandom(map[string]runtime.Variant{"Children": array, "Tail": runtime.Integer(5)})
	if err != nil { t.Fatal(err) }
	withTrailing := append(append([]byte(nil), encoded...), 0xee)
	decoded, consumed, err := layout.DecodeRandom(withTrailing)
	if err != nil { t.Fatal(err) }
	if consumed != len(encoded) { t.Fatalf("consumed = %d, want %d", consumed, len(encoded)) }
	gotBounds, err := decoded["Children"].ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(gotBounds) != len(bounds) || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] { t.Fatalf("bounds = %#v, want %#v", gotBounds, bounds) }
	for i, want := range []int64{17, 29} {
		got, err := decoded["Children"].Element(i)
		if err != nil { t.Fatal(err) }
		code, err := got.Field("Code")
		if err != nil { t.Fatal(err) }
		if n, _ := code.Int64(); n != want { t.Errorf("Children[%d].Code = %d, want %d", i, n, want) }
	}
	label, err := decoded["Children"].Element(1)
	if err != nil { t.Fatal(err) }
	gotLabel, err := label.Field("Label")
	if err != nil { t.Fatal(err) }
	if text, _ := gotLabel.Text(); text != "south" { t.Fatalf("Children[1].Label = %q", text) }
	if equal, _ := decoded["Tail"].Equal(runtime.Integer(5)); !equal { t.Fatalf("Tail = %v", decoded["Tail"]) }
}

func TestVBAUDTStreamRandomRejectsInvalidFixedNestedUDTArrayMembers(t *testing.T) {
	// Large declared bounds with a tiny payload must fail before allocating
	// storage proportional to the attacker-controlled element count.
	childForBounds, err := NewVBAUDTStreamLayout("LargeChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	largeLayout, err := NewVBAUDTStreamLayout("LargeParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, FixedArray: true,
			ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: (1 << 20) - 1}},
			ElementKind: runtime.UserDefinedKind, ElementNested: &childForBounds},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := largeLayout.DecodeRandom([]byte{0}); err == nil {
		t.Fatal("expected oversized fixed nested UDT array with truncated payload to be rejected")
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	if _, err := NewVBAUDTStreamLayout("MissingElementLayout", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds, ElementKind: runtime.UserDefinedKind},
	}); err == nil { t.Fatal("expected nested UDT array without ElementNested to be rejected") }
	child, err := NewVBAUDTStreamLayout("Child", []VBAUDTStreamField{{Name: "Code", Kind: runtime.LongKind}})
	if err != nil { t.Fatal(err) }
	layout, err := NewVBAUDTStreamLayout("Parent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds, ElementKind: runtime.UserDefinedKind, ElementNested: &child},
	})
	if err != nil { t.Fatal(err) }
	wrong, err := runtime.ArrayWithBounds(bounds, runtime.Long(1))
	if err != nil { t.Fatal(err) }
	if _, err := layout.EncodeRandom(map[string]runtime.Variant{"Children": wrong}); err == nil { t.Fatal("expected wrong nested array element kind to be rejected") }
}


func TestVBAUDTStreamDynamicNestedUDTArrayBinaryRandomParityAndTruncation(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("DynamicChild", []VBAUDTStreamField{
		{Name: "ID", Kind: runtime.LongKind},
		{Name: "Text", Kind: runtime.StringKind},
	})
	if err != nil { t.Fatal(err) }
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 4, Upper: 4}}
	placeholder := runtime.UserDefinedValue("DynamicChild", map[string]runtime.Variant{
		"ID": runtime.Long(0), "Text": runtime.String(""),
	})
	array, err := runtime.ArrayWithBounds(bounds, placeholder)
	if err != nil { t.Fatal(err) }
	values := []runtime.Variant{
		runtime.UserDefinedValue("DynamicChild", map[string]runtime.Variant{"ID": runtime.Long(41), "Text": runtime.String("alpha")}),
		runtime.UserDefinedValue("DynamicChild", map[string]runtime.Variant{"ID": runtime.Long(52), "Text": runtime.String("be\x00ta")}),
	}
	for i, value := range values { if err := array.SetElement(i, value); err != nil { t.Fatal(err) } }
	layout, err := NewVBAUDTStreamLayout("DynamicParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.UserDefinedKind, ElementNested: &child},
		{Name: "Tail", Kind: runtime.IntegerKind},
	})
	if err != nil { t.Fatal(err) }
	encoded, err := layout.EncodeRandom(map[string]runtime.Variant{"Children": array, "Tail": runtime.Integer(7)})
	if err != nil { t.Fatal(err) }
	withTrailing := append(append([]byte(nil), encoded...), 0xfe)
	decoded, consumed, err := layout.DecodeRandom(withTrailing)
	if err != nil { t.Fatal(err) }
	if consumed != len(encoded) { t.Fatalf("consumed = %d, want %d", consumed, len(encoded)) }
	gotBounds, err := decoded["Children"].ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(gotBounds)!=2 || gotBounds[0]!=bounds[0] || gotBounds[1]!=bounds[1] { t.Fatalf("bounds = %#v, want %#v",gotBounds,bounds) }
	for i,want:=range []int64{41,52}{
		got,err:=decoded["Children"].Element(i);if err!=nil{t.Fatal(err)}
		id,err:=got.Field("ID");if err!=nil{t.Fatal(err)}
		if n,_:=id.Int64();n!=want{t.Errorf("Children[%d].ID = %d, want %d",i,n,want)}
	}
	second,err:=decoded["Children"].Element(1);if err!=nil{t.Fatal(err)}
	textValue,err:=second.Field("Text");if err!=nil{t.Fatal(err)}
	if got,_:=textValue.Text();got!="be\x00ta"{t.Fatalf("Children[1].Text = %q",got)}
	if equal,_:=decoded["Tail"].Equal(runtime.Integer(7));!equal{t.Fatalf("Tail = %v",decoded["Tail"])}

	// Binary UDT members use the same per-member dynamic-array descriptor
	// grammar as Random mode; only the outer file positioning differs.
	binaryEncoded, err := layout.EncodeBinary(map[string]runtime.Variant{"Children": array, "Tail": runtime.Integer(7)})
	if err != nil {
		t.Fatalf("EncodeBinary: %v", err)
	}
	if !bytes.Equal(binaryEncoded, encoded) {
		t.Fatalf("Binary bytes = %x, Random bytes = %x; want identical UDT member representation", binaryEncoded, encoded)
	}
	for end := 0; end < len(binaryEncoded); end++ {
		if _, _, decodeErr := layout.DecodeBinary(binaryEncoded[:end]); decodeErr == nil {
			t.Errorf("DecodeBinary accepted truncated prefix %d/%d", end, len(binaryEncoded))
		}
	}
	binaryWithTrailing := append(append([]byte(nil), binaryEncoded...), 0xfa, 0xce)
	binaryDecoded, binaryConsumed, binaryErr := layout.DecodeBinary(binaryWithTrailing)
	if binaryErr != nil {
		t.Fatalf("DecodeBinary: %v", binaryErr)
	}
	if binaryConsumed != len(binaryEncoded) {
		t.Fatalf("DecodeBinary consumed %d bytes, want %d", binaryConsumed, len(binaryEncoded))
	}
	if !bytes.Equal(binaryWithTrailing[binaryConsumed:], []byte{0xfa, 0xce}) {
		t.Fatalf("following Binary bytes = %x, want face", binaryWithTrailing[binaryConsumed:])
	}
	binaryChildren, err := binaryDecoded["Children"].ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(binaryChildren) != len(bounds) || binaryChildren[0] != bounds[0] || binaryChildren[1] != bounds[1] {
		t.Fatalf("Binary Children bounds = %#v, want %#v", binaryChildren, bounds)
	}
	binaryTail, err := binaryDecoded["Tail"].Int64()
	if err != nil || binaryTail != 7 {
		t.Fatalf("Binary Tail = %d, %v; want 7", binaryTail, err)
	}
	for i, want := range []int64{41, 52} {
		got, getErr := binaryDecoded["Children"].Element(i)
		if getErr != nil {
			t.Fatal(getErr)
		}
		id, getErr := got.Field("ID")
		if getErr != nil {
			t.Fatal(getErr)
		}
		if n, _ := id.Int64(); n != want {
			t.Errorf("Binary Children[%d].ID = %d, want %d", i, n, want)
		}
	}

}

func TestVBAUDTStreamDynamicNestedArrayAcceptsMaximumRank(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("RankChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTStreamLayout("RankParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true,
			ElementKind: runtime.UserDefinedKind, ElementNested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}

	// A 60-dimensional descriptor with one element in each dimension is
	// valid and must not be confused with the rank-above-limit case.
	data := make([]byte, 2+8*60+4)
	data[0] = 60
	for dimension := 0; dimension < 60; dimension++ {
		data[2+8*dimension] = 1 // element count = 1
	}
	data[len(data)-4] = 0x2a

	arrayBounds := make([]runtime.ArrayBound, 60)
	for i := range arrayBounds {
		arrayBounds[i] = runtime.ArrayBound{Lower: 0, Upper: 0}
	}
	childValue := newVBAUDTLayoutValue(
		VBAUDTLayout{Name: child.Name, TypeIdentity: child.TypeIdentity},
		map[string]runtime.Variant{"Value": runtime.Long(42)},
	)
	arrayValue, err := runtime.ArrayWithBounds(arrayBounds, childValue)
	if err != nil {
		t.Fatalf("ArrayWithBounds(maximum rank): %v", err)
	}
	encoded, err := layout.EncodeRandom(map[string]runtime.Variant{"Children": arrayValue})
	if err != nil {
		t.Fatalf("EncodeRandom(maximum-rank array): %v", err)
	}
	if !bytes.Equal(encoded, data) {
		t.Fatalf("encoded maximum-rank array = %x, want %x", encoded, data)
	}

	decoded, consumed, err := layout.DecodeRandom(data)
	if err != nil {
		t.Fatalf("DecodeRandom(maximum-rank descriptor): %v", err)
	}
	if consumed != len(data) {
		t.Fatalf("consumed = %d, want %d", consumed, len(data))
	}
	bounds, err := decoded["Children"].ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 60 {
		t.Fatalf("decoded rank = %d, want 60", len(bounds))
	}
	decodedChildValue, err := decoded["Children"].Element(0)
	if err != nil {
		t.Fatal(err)
	}
	value, err := decodedChildValue.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("decoded child value = %d, want 42", got)
	}
}

func TestVBAUDTStreamRandomRejectsInvalidDynamicNestedUDTArrayMembers(t *testing.T) {
	if _,err:=NewVBAUDTStreamLayout("MissingLayout",[]VBAUDTStreamField{
		{Name:"Children",Kind:runtime.ArrayKind,DynamicArray:true,ElementKind:runtime.UserDefinedKind},
	});err==nil{t.Fatal("expected dynamic UDT array without ElementNested to be rejected")}
	child,err:=NewVBAUDTStreamLayout("Child",[]VBAUDTStreamField{{Name:"ID",Kind:runtime.LongKind}})
	if err!=nil{t.Fatal(err)}
	layout,err:=NewVBAUDTStreamLayout("Parent",[]VBAUDTStreamField{
		{Name:"Children",Kind:runtime.ArrayKind,DynamicArray:true,ElementKind:runtime.UserDefinedKind,ElementNested:&child},
	})
	if err!=nil{t.Fatal(err)}
	if _,_,err:=layout.DecodeRandom([]byte{1,0,1});err==nil{t.Fatal("expected truncated dynamic UDT array descriptor to be rejected")}

	// Reject malformed dimension metadata before allocating or decoding
	// any array elements.
	malformedDescriptors := []struct { name string; data []byte }{
		{name:"zero rank",data:[]byte{0,0}},
		{name:"rank above VBA limit",data:[]byte{61,0}},
		{name:"zero element count",data:[]byte{1,0,0,0,0,0,0,0,0,0}},
		{name:"upper bound overflow",data:[]byte{1,0,2,0,0,0,0xff,0xff,0xff,0x7f}},
		{name:"multidimensional element count overflow",data:[]byte{2,0,1,16,0,0,0,0,0,0,0,16,0,0,0,0,0,0}},
		{name:"element payload shorter than descriptor count",data:[]byte{1,0,2,0,0,0,0,0,0,0,0x01}},
	}
	for _,test:=range malformedDescriptors{t.Run(test.name,func(t *testing.T){
		if _,_,err:=layout.DecodeRandom(test.data);err==nil{t.Fatal("expected malformed dynamic UDT array descriptor to be rejected")}
	})}
	// A valid Long lower bound plus a maximal dimension count must be
	// rejected by the implementation's element-count guard before allocation.
	oversized := []byte{1, 0, 0xff, 0xff, 0xff, 0xff, 0x00, 0x00, 0x00, 0x80}
	if _, _, err := layout.DecodeRandom(oversized); err == nil {
		t.Fatal("expected oversized dynamic UDT array dimension to be rejected before allocation")
	}
	bounds:=[]runtime.ArrayBound{{Lower:0,Upper:0}}
	wrong,err:=runtime.ArrayWithBounds(bounds,runtime.Long(1));if err!=nil{t.Fatal(err)}
	if _,err:=layout.EncodeRandom(map[string]runtime.Variant{"Children":wrong});err==nil{t.Fatal("expected non-UDT dynamic array elements to be rejected")}
}


func TestVBAUDTStreamBinaryUsesRandomMemberRepresentation(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("BinaryChild", []VBAUDTStreamField{
		{Name: "Code", Kind: runtime.LongKind},
		{Name: "Text", Kind: runtime.StringKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	children, err := runtime.ArrayWithBounds(bounds, runtime.UserDefinedValue("BinaryChild", map[string]runtime.Variant{
		"Code": runtime.Long(0), "Text": runtime.String(""),
	}))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []runtime.Variant{
		runtime.UserDefinedValue("BinaryChild", map[string]runtime.Variant{"Code": runtime.Long(17), "Text": runtime.String("alpha")}),
		runtime.UserDefinedValue("BinaryChild", map[string]runtime.Variant{"Code": runtime.Long(29), "Text": runtime.String("beta")}),
	} {
		if err := children.SetElement(i, value); err != nil {
			t.Fatal(err)
		}
	}
	layout, err := NewVBAUDTStreamLayout("BinaryParent", []VBAUDTStreamField{
		{Name: "Label", Kind: runtime.StringKind},
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.UserDefinedKind, ElementNested: &child},
		{Name: "Tail", Kind: runtime.IntegerKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]runtime.Variant{
		"Label": runtime.String("record"), "Children": children, "Tail": runtime.Integer(7),
	}
	randomBytes, err := layout.EncodeRandom(values)
	if err != nil {
		t.Fatal(err)
	}
	binaryBytes, err := layout.EncodeBinary(values)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(binaryBytes, randomBytes) {
		t.Fatalf("Binary UDT bytes = %x, Random UDT bytes = %x; want identical member representation", binaryBytes, randomBytes)
	}

	withFollowingData := append(append([]byte(nil), binaryBytes...), 0xfe, 0xed)
	decoded, consumed, err := layout.DecodeBinary(withFollowingData)
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(binaryBytes) {
		t.Fatalf("Binary decoder consumed %d bytes, want %d", consumed, len(binaryBytes))
	}
	if !bytes.Equal(withFollowingData[consumed:], []byte{0xfe, 0xed}) {
		t.Fatalf("following Binary data = %x, want sentinel bytes preserved", withFollowingData[consumed:])
	}
	if got, _ := decoded["Label"].Text(); got != "record" {
		t.Fatalf("Label = %q, want record", got)
	}
	gotChild, err := decoded["Children"].Element(1)
	if err != nil {
		t.Fatal(err)
	}
	gotText, err := gotChild.Field("Text")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := gotText.Text(); got != "beta" {
		t.Fatalf("second nested String member = %q, want beta", got)
	}
	if equal, _ := decoded["Tail"].Equal(runtime.Integer(7)); !equal {
		t.Fatalf("Tail = %v, want 7", decoded["Tail"])
	}
}

func TestVBAUDTStreamBinaryRejectsTruncatedMemberDescriptors(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("BinaryStrings", []VBAUDTStreamField{
		{Name: "Text", Kind: runtime.StringKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{
		nil,
		{0x02},
		{0x03, 0x00, 'a', 'b'},
	} {
		if _, _, err := layout.DecodeBinary(data); err == nil {
			t.Errorf("DecodeBinary(%x) succeeded; want truncated descriptor/payload error", data)
		}
	}
}


func TestVBAUDTStreamRandomRejectsStringBeyondImplementationLimit(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("OversizedString", []VBAUDTStreamField{
		{Name: "Text", Kind: runtime.StringKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	// 0xFFF7 is one above the supported 65,526-byte String limit.
	data := []byte{0xf7, 0xff}
	if _, _, err := layout.DecodeRandom(data); err == nil || !strings.Contains(err.Error(), "exceeds supported maximum") {
		t.Fatalf("DecodeRandom error = %v, want String implementation-limit error", err)
	}
}


func TestVBAUDTStreamRandomFixedStringMemberUsesDeclaredWidth(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("FixedTextRecord", []VBAUDTStreamField{
		{Name: "Label", Kind: runtime.StringKind, FixedStringSize: 5, Encoding: "ASCII"},
		{Name: "Count", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]runtime.Variant{
		"Label": runtime.String("Hi"),
		"Count": runtime.Long(42),
	}
	encoded, err := layout.EncodeRandom(values)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{'H', 'i', ' ', ' ', ' '}
	want = append(want, 42, 0, 0, 0)
	if !bytes.Equal(encoded, want) {
		t.Fatalf("Random UDT bytes = %x, want fixed String bytes followed directly by Long: %x", encoded, want)
	}
	decoded, consumed, err := layout.DecodeRandom(append(append([]byte(nil), encoded...), 0x7f))
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(want) {
		t.Fatalf("Random UDT consumed %d bytes, want %d (following sentinel must remain)", consumed, len(want))
	}
	label, err := decoded["Label"].Text()
	if err != nil || label != "Hi   " {
		t.Fatalf("decoded fixed String = %q, err=%v; want padded value %q", label, err, "Hi   ")
	}
	count, err := decoded["Count"].Int64()
	if err != nil || count != 42 {
		t.Fatalf("decoded following Long = %d, err=%v; want 42", count, err)
	}
}

func TestVBAUDTStreamBinaryFixedStringMemberMatchesRandomWireFormat(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("BinaryFixedTextRecord", []VBAUDTStreamField{
		{Name: "Label", Kind: runtime.StringKind, FixedStringSize: 3, Encoding: "ASCII"},
		{Name: "Flag", Kind: runtime.BooleanKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]runtime.Variant{
		"Label": runtime.String("VBA"),
		"Flag": runtime.Boolean(true),
	}
	randomBytes, err := layout.EncodeRandom(values)
	if err != nil {
		t.Fatal(err)
	}
	binaryBytes, err := layout.EncodeBinary(values)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(binaryBytes, randomBytes) {
		t.Fatalf("Binary UDT bytes = %x, Random UDT bytes = %x; fixed String member must use the same declared-width representation", binaryBytes, randomBytes)
	}
	decoded, consumed, err := layout.DecodeBinary(append(append([]byte(nil), binaryBytes...), 0xaa))
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(binaryBytes) {
		t.Fatalf("Binary UDT consumed %d bytes, want %d", consumed, len(binaryBytes))
	}
	if got, _ := decoded["Label"].Text(); got != "VBA" {
		t.Fatalf("decoded fixed String = %q, want VBA", got)
	}
}

func TestVBAUDTStreamFixedStringMemberRejectsInvalidMetadataAndValues(t *testing.T) {
	for _, test := range []struct {
		name  string
		field VBAUDTStreamField
	}{
		{name: "missing explicit encoding", field: VBAUDTStreamField{Name: "Text", Kind: runtime.StringKind, FixedStringSize: 4}},
		{name: "encoding without fixed width", field: VBAUDTStreamField{Name: "Text", Kind: runtime.StringKind, Encoding: "ASCII"}},
		{name: "unsupported encoding", field: VBAUDTStreamField{Name: "Text", Kind: runtime.StringKind, FixedStringSize: 4, Encoding: "UTF-8"}},
		{name: "negative width", field: VBAUDTStreamField{Name: "Text", Kind: runtime.StringKind, FixedStringSize: -1, Encoding: "ASCII"}},
		{name: "width exceeds VBA limit", field: VBAUDTStreamField{Name: "Text", Kind: runtime.StringKind, FixedStringSize: maxVBAUDTFixedStringLength + 1, Encoding: "ASCII"}},
		{name: "metadata on non-string", field: VBAUDTStreamField{Name: "Value", Kind: runtime.LongKind, FixedStringSize: 4, Encoding: "ASCII"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewVBAUDTStreamLayout("InvalidFixedString", []VBAUDTStreamField{test.field}); err == nil {
				t.Fatal("expected invalid fixed String metadata to be rejected")
			}
		})
	}

	layout, err := NewVBAUDTStreamLayout("FixedTextValue", []VBAUDTStreamField{
		{Name: "Text", Kind: runtime.StringKind, FixedStringSize: 3, Encoding: "ASCII"},
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := layout.EncodeRandom(map[string]runtime.Variant{"Text": runtime.String("long")})
	if err != nil {
		t.Fatalf("overlong fixed String should be truncated according to VBA assignment semantics: %v", err)
	}
	if got, want := string(encoded), "lon"; got != want {
		t.Fatalf("overlong fixed String bytes = %q, want truncated value %q", got, want)
	}
	if _, err := layout.EncodeRandom(map[string]runtime.Variant{"Text": runtime.String("é")}); err == nil {
		t.Fatal("expected non-ASCII fixed String value to be rejected without a code-page mapping")
	}
	if _, _, err := layout.DecodeRandom([]byte{'A', 0x80, 'B'}); err == nil {
		t.Fatal("expected non-ASCII fixed String payload to be rejected")
	}
	if _, _, err := layout.DecodeRandom([]byte{'A', 'B'}); err == nil {
		t.Fatal("expected truncated fixed String payload to be rejected")
	}
}


func TestVBAUDTStreamDynamicFixedStringArrayRoundTripAndBoundary(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("DynamicFixedText", []VBAUDTStreamField{
		{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind, ElementSize: 3, Encoding: "ASCII"},
		{Name: "Count", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []string{"A", "LONG", "XYZ"} {
		if err := array.SetArrayAt([]int64{int64(i - 1)}, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}
	values := map[string]runtime.Variant{"Items": array, "Count": runtime.Long(17)}
	encoded, err := layout.EncodeRandom(values)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{1, 0, 3, 0, 0, 0, 0xff, 0xff, 0xff, 0xff}
	want = append(want, []byte("A  LONXYZ")...)
	want = append(want, 17, 0, 0, 0)
	if !bytes.Equal(encoded, want) {
		t.Fatalf("dynamic fixed String UDT bytes = %x, want %x", encoded, want)
	}
	withTail := append(append([]byte(nil), encoded...), 0xaa, 0xbb)
	decoded, consumed, err := layout.DecodeRandom(withTail)
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(encoded) {
		t.Fatalf("decoded %d bytes, want %d; following sentinel must remain", consumed, len(encoded))
	}
	gotArray := decoded["Items"]
	for i, wantValue := range []string{"A  ", "LON", "XYZ"} {
		got, getErr := gotArray.ArrayAt([]int64{int64(i - 1)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		actual, textErr := got.Text()
		if textErr != nil || actual != wantValue {
			t.Errorf("element %d = %q, %v; want %q", i, actual, textErr, wantValue)
		}
	}
	count, err := decoded["Count"].Int64()
	if err != nil || count != 17 {
		t.Fatalf("following Count = %d, %v; want 17", count, err)
	}
}

func TestVBAUDTStreamDynamicFixedStringArrayValidatesMetadata(t *testing.T) {
	for _, test := range []struct {
		name  string
		field VBAUDTStreamField
	}{
		{name: "missing encoding", field: VBAUDTStreamField{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind, ElementSize: 3}},
		{name: "encoding without width", field: VBAUDTStreamField{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind, Encoding: "ASCII"}},
		{name: "unsupported encoding", field: VBAUDTStreamField{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind, ElementSize: 3, Encoding: "UTF-8"}},
		{name: "width over declaration limit", field: VBAUDTStreamField{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind, ElementSize: maxVBAUDTFixedStringLength + 1, Encoding: "ASCII"}},
		{name: "metadata on numeric array", field: VBAUDTStreamField{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.LongKind, ElementSize: 4, Encoding: "ASCII"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewVBAUDTStreamLayout("InvalidDynamicFixedText", []VBAUDTStreamField{test.field}); err == nil {
				t.Fatal("expected invalid dynamic fixed String metadata to be rejected")
			}
		})
	}
}


func TestVBAUDTStreamDynamicFixedStringArrayRejectsTruncatedAndNonASCIIPayload(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("DynamicFixedTextErrors", []VBAUDTStreamField{
		{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind, ElementSize: 3, Encoding: "ASCII"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// One dimension, two elements, lower bound zero, followed by one complete
	// element and an incomplete second element.
	descriptor := []byte{1, 0, 2, 0, 0, 0, 0, 0, 0, 0}
	truncated := append(append([]byte(nil), descriptor...), []byte("A  B")...)
	if _, _, err := layout.DecodeRandom(truncated); err == nil || !strings.Contains(err.Error(), "dynamic array payload is too short for 2 elements") {
		t.Fatalf("truncated fixed String array error = %v, want descriptor payload-size error", err)
	}

	nonASCII := append(append([]byte(nil), descriptor...), []byte("A  ")...)
	nonASCII = append(nonASCII, 0x80, ' ', ' ')
	if _, _, err := layout.DecodeRandom(nonASCII); err == nil || !strings.Contains(err.Error(), "non-ASCII byte") {
		t.Fatalf("non-ASCII fixed String array error = %v, want encoding error", err)
	}

	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{0}, runtime.String("é")); err != nil {
		t.Fatal(err)
	}
	if _, err := layout.EncodeRandom(map[string]runtime.Variant{"Items": array}); err == nil || !strings.Contains(err.Error(), "non-ASCII") {
		t.Fatalf("encoding non-ASCII fixed String element error = %v, want encoding error", err)
	}
}


func TestVBAUDTStreamDynamicNestedArrayComposesFixedStringMembers(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("FixedTextChild", []VBAUDTStreamField{
		{Name: "ID", Kind: runtime.LongKind},
		{Name: "Tag", Kind: runtime.StringKind, FixedStringSize: 4, Encoding: "ASCII"},
	})
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 3, Upper: 3}}
	placeholder := runtime.UserDefinedValue("FixedTextChild", map[string]runtime.Variant{
		"ID": runtime.Long(0), "Tag": runtime.String(""),
	})
	children, err := runtime.ArrayWithBounds(bounds, placeholder)
	if err != nil {
		t.Fatal(err)
	}
	for i, item := range []struct {
		id  int32
		tag string
	}{{id: 101, tag: "A"}, {id: 202, tag: "LONGER"}} {
		value := runtime.UserDefinedValue("FixedTextChild", map[string]runtime.Variant{
			"ID": runtime.Long(item.id), "Tag": runtime.String(item.tag),
		})
		if err := children.SetElement(i, value); err != nil {
			t.Fatal(err)
		}
	}
	parent, err := NewVBAUDTStreamLayout("FixedTextParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.UserDefinedKind, ElementNested: &child},
		{Name: "Tail", Kind: runtime.IntegerKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]runtime.Variant{"Children": children, "Tail": runtime.Integer(23)}
	randomBytes, err := parent.EncodeRandom(values)
	if err != nil {
		t.Fatal(err)
	}
	binaryBytes, err := parent.EncodeBinary(values)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(binaryBytes, randomBytes) {
		t.Fatalf("Binary nested fixed-String UDT bytes = %x, Random bytes = %x", binaryBytes, randomBytes)
	}
	decoded, consumed, err := parent.DecodeRandom(append(append([]byte(nil), randomBytes...), 0xfa))
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(randomBytes) {
		t.Fatalf("consumed = %d, want %d", consumed, len(randomBytes))
	}
	gotBounds, err := decoded["Children"].ArrayBounds()
	if err != nil || len(gotBounds) != 2 || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
		t.Fatalf("nested dynamic bounds = %#v, err=%v; want %#v", gotBounds, err, bounds)
	}
	for i, want := range []struct {
		id  int64
		tag string
	}{{id: 101, tag: "A   "}, {id: 202, tag: "LONG"}} {
		got, err := decoded["Children"].Element(i)
		if err != nil {
			t.Fatal(err)
		}
		id, err := got.Field("ID")
		if err != nil {
			t.Fatal(err)
		}
		if actual, _ := id.Int64(); actual != want.id {
			t.Errorf("Children[%d].ID = %d, want %d", i, actual, want.id)
		}
		tag, err := got.Field("Tag")
		if err != nil {
			t.Fatal(err)
		}
		if actual, _ := tag.Text(); actual != want.tag {
			t.Errorf("Children[%d].Tag = %q, want %q", i, actual, want.tag)
		}
	}
	if equal, _ := decoded["Tail"].Equal(runtime.Integer(23)); !equal {
		t.Fatalf("Tail = %v, want 23", decoded["Tail"])
	}
}


func TestVBAUDTStreamVariantDynamicArrayPreservesSubtypeDescriptorsAndBoundary(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -3, Upper: 9}}
	values := []runtime.Variant{
		runtime.Empty(),
		runtime.Null(),
		runtime.Long(314),
		runtime.String("mixed"),
		runtime.Boolean(true),
		runtime.ErrorValue(-2146828283),
		runtime.Double(2.5),
		runtime.Integer(-1234),
		runtime.Single(1.25),
		runtime.Currency(987654),
		runtime.LongLong(1<<40 + 17),
		runtime.Date(time.Date(2025, 6, 7, 8, 9, 10, 0, time.UTC)),
		mustVBAFileTestDecimal(t, "123.456"),
	}
	if bounds[0].Upper-bounds[0].Lower+1 != int64(len(values)) {
		t.Fatalf("test bounds describe %d elements, want %d", bounds[0].Upper-bounds[0].Lower+1, len(values))
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range values {
		if err := array.SetElement(i, value); err != nil {
			t.Fatal(err)
		}
	}
	layout, err := NewVBAUDTStreamLayout("VariantArrayRecord", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]runtime.Variant{
		"Values": array,
		"Tail":   runtime.Long(0x12345678),
	}
	encoded, err := layout.EncodeRandom(fields)
	if err != nil {
		t.Fatal(err)
	}
	binaryEncoded, err := layout.EncodeBinary(fields)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(binaryEncoded, encoded) {
		t.Fatalf("Binary UDT bytes = %x, Random bytes = %x; want identical member streams", binaryEncoded, encoded)
	}
	withFollowing := append(append([]byte(nil), encoded...), 0xde, 0xad)
	decoded, consumed, err := layout.DecodeRandom(withFollowing)
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed = %d, want %d", consumed, len(encoded))
	}
	if !bytes.Equal(withFollowing[consumed:], []byte{0xde, 0xad}) {
		t.Fatalf("following bytes = %x, want sentinel preserved", withFollowing[consumed:])
	}
	gotBounds, err := decoded["Values"].ArrayBounds()
	if err != nil || len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("Variant array bounds = %#v, err=%v; want %#v", gotBounds, err, bounds)
	}
	gotValues, err := decoded["Values"].Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(gotValues) != len(values) {
		t.Fatalf("decoded %d Variant elements, want %d", len(gotValues), len(values))
	}
	for i, want := range values {
		if gotValues[i].Kind() != want.Kind() {
			t.Errorf("Values[%d] subtype = %s, want %s", i, gotValues[i].Kind(), want.Kind())
			continue
		}
		equal, equalErr := gotValues[i].Equal(want)
		if equalErr != nil || !equal {
			t.Errorf("Values[%d] = %v, want %v (equal=%v, err=%v)", i, gotValues[i], want, equal, equalErr)
		}
	}
	if equal, _ := decoded["Tail"].Equal(runtime.Long(0x12345678)); !equal {
		t.Fatalf("Tail = %v, want 0x12345678", decoded["Tail"])
	}

	// Binary UDT members follow the Random member representation, including
	// the dynamic-array descriptor and each Variant element's subtype framing.
	binaryWithFollowing := append(append([]byte(nil), binaryEncoded...), 0xbe, 0xef)
	binaryDecoded, binaryConsumed, binaryErr := layout.DecodeBinary(binaryWithFollowing)
	if binaryErr != nil {
		t.Fatalf("DecodeBinary: %v", binaryErr)
	}
	if binaryConsumed != len(binaryEncoded) {
		t.Fatalf("Binary consumed = %d, want %d", binaryConsumed, len(binaryEncoded))
	}
	if !bytes.Equal(binaryWithFollowing[binaryConsumed:], []byte{0xbe, 0xef}) {
		t.Fatalf("Binary following bytes = %x, want beef", binaryWithFollowing[binaryConsumed:])
	}
	binaryBounds, binaryBoundsErr := binaryDecoded["Values"].ArrayBounds()
	if binaryBoundsErr != nil || len(binaryBounds) != 1 || binaryBounds[0] != bounds[0] {
		t.Fatalf("Binary Variant bounds = %#v, err=%v; want %#v", binaryBounds, binaryBoundsErr, bounds)
	}
	binaryValues, binaryValuesErr := binaryDecoded["Values"].Elements()
	if binaryValuesErr != nil {
		t.Fatal(binaryValuesErr)
	}
	if len(binaryValues) != len(values) {
		t.Fatalf("Binary decoded %d Variant elements, want %d", len(binaryValues), len(values))
	}
	for i, want := range values {
		if binaryValues[i].Kind() != want.Kind() {
			t.Errorf("Binary Values[%d] subtype = %s, want %s", i, binaryValues[i].Kind(), want.Kind())
			continue
		}
		equal, equalErr := binaryValues[i].Equal(want)
		if equalErr != nil || !equal {
			t.Errorf("Binary Values[%d] = %v, want %v (equal=%v, err=%v)", i, binaryValues[i], want, equal, equalErr)
		}
	}
	if equal, _ := binaryDecoded["Tail"].Equal(runtime.Long(0x12345678)); !equal {
		t.Fatalf("Binary Tail = %v, want 0x12345678", binaryDecoded["Tail"])
	}
}


func TestVBAUDTStreamVariantDynamicArrayRejectsMalformedElementDescriptors(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("VariantDescriptorRecord", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Rank 1, one element, lower bound 0. The Variant element descriptor
	// follows immediately; the trailing Long is deliberately absent because
	// malformed element metadata must fail before the next member is read.
	arrayDescriptor := []byte{1, 0, 1, 0, 0, 0, 0, 0, 0, 0}
	tests := []struct {
		name    string
		element []byte
	}{
		{name: "truncated Variant descriptor", element: []byte{0x03}},
		{name: "unknown Variant descriptor", element: []byte{0xff, 0x7f}},
		{name: "unsupported reserved descriptor", element: []byte{0x0a, 0x00}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload := append(append([]byte(nil), arrayDescriptor...), test.element...)
			payload = append(payload, 0x78, 0x56, 0x34, 0x12)
			for _, mode := range []struct {
				name   string
				decode func([]byte) (map[string]runtime.Variant, int, error)
			}{
				{name: "Random", decode: layout.DecodeRandom},
				{name: "Binary", decode: layout.DecodeBinary},
			} {
				t.Run(mode.name, func(t *testing.T) {
					if _, _, err := mode.decode(payload); err == nil {
						t.Fatal("expected malformed Variant array element descriptor to be rejected")
					}
				})
			}
		})
	}
}


// A nested stream declaration is mutable through its exported fields. The
// parent constructor must revalidate a child snapshot instead of trusting that
// the child was valid when it was originally constructed.
func TestVBAUDTStreamRejectsRecursiveNestedDeclarations(t *testing.T) {
	// Public layout fields can be assembled or mutated directly, so reject
	// recursive declarations even when they bypass the normal constructor.
	recursive := VBAUDTStreamLayout{Name: "Recursive"}
	recursive.Fields = []VBAUDTStreamField{
		{Name: "Self", Kind: runtime.UserDefinedKind, Nested: &recursive},
	}

	t.Run("direct nested member", func(t *testing.T) {
		if _, err := NewVBAUDTStreamLayout("Parent", []VBAUDTStreamField{
			{Name: "Child", Kind: runtime.UserDefinedKind, Nested: &recursive},
		}); err == nil {
			t.Fatal("expected recursive nested UDT declaration to be rejected")
		}
	})

	t.Run("dynamic UDT array element", func(t *testing.T) {
		if _, err := NewVBAUDTStreamLayout("ArrayParent", []VBAUDTStreamField{
			{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true,
				ElementKind: runtime.UserDefinedKind, ElementNested: &recursive},
		}); err == nil {
			t.Fatal("expected recursive dynamic UDT array element declaration to be rejected")
		}
	})

	t.Run("fixed UDT array element", func(t *testing.T) {
		if _, err := NewVBAUDTStreamLayout("FixedArrayParent", []VBAUDTStreamField{
			{Name: "Children", Kind: runtime.ArrayKind, FixedArray: true,
				ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}},
				ElementKind: runtime.UserDefinedKind, ElementNested: &recursive},
		}); err == nil {
			t.Fatal("expected recursive fixed UDT array element declaration to be rejected")
		}
	})
}

func TestVBAUDTStreamRejectsMutatedNestedDeclaration(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("MutableChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	child.Fields[0].Kind = runtime.ArrayKind // ArrayKind requires array metadata.

	if _, err := NewVBAUDTStreamLayout("Parent", []VBAUDTStreamField{
		{Name: "Child", Kind: runtime.UserDefinedKind, Nested: &child},
	}); err == nil {
		t.Fatal("expected mutated nested UDT declaration to be rejected")
	}

	if _, err := NewVBAUDTStreamLayout("ArrayParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true,
			ElementKind: runtime.UserDefinedKind, ElementNested: &child},
	}); err == nil {
		t.Fatal("expected mutated nested UDT array element declaration to be rejected")
	}

	// A parent must validate every leaf in a multi-level nested declaration,
	// not merely the immediate child's field descriptors.
	leaf, err := NewVBAUDTStreamLayout("Leaf", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	middle, err := NewVBAUDTStreamLayout("Middle", []VBAUDTStreamField{
		{Name: "Leaf", Kind: runtime.UserDefinedKind, Nested: &leaf},
	})
	if err != nil {
		t.Fatal(err)
	}
	middle.Fields[0].Nested.Fields[0].Kind = runtime.ArrayKind
	if _, err := NewVBAUDTStreamLayout("Root", []VBAUDTStreamField{
		{Name: "Middle", Kind: runtime.UserDefinedKind, Nested: &middle},
	}); err == nil {
		t.Fatal("expected invalid leaf metadata in a deeply nested UDT to be rejected")
	}

	// The same recursive validation applies when the mutated child is used
	// as the element declaration of a dynamic UDT array.
	if _, err := NewVBAUDTStreamLayout("ArrayRoot", []VBAUDTStreamField{
		{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true,
			ElementKind: runtime.UserDefinedKind, ElementNested: &middle},
	}); err == nil {
		t.Fatal("expected invalid leaf metadata in a dynamic UDT array element to be rejected")
	}

	// Exported declaration metadata can also be mutated after construction.
	// Both codec entry points must revalidate the complete nested snapshot.
	validLeaf, err := NewVBAUDTStreamLayout("ValidLeaf", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	validRoot, err := NewVBAUDTStreamLayout("ValidRoot", []VBAUDTStreamField{
		{Name: "Child", Kind: runtime.UserDefinedKind, Nested: &validLeaf},
	})
	if err != nil {
		t.Fatal(err)
	}
	validRoot.Fields[0].Nested.Fields[0].Kind = runtime.ArrayKind
	if _, err := validRoot.EncodeRandom(nil); err == nil {
		t.Fatal("EncodeRandom accepted mutated nested leaf metadata")
	}
	if _, _, err := validRoot.DecodeRandom(nil); err == nil {
		t.Fatal("DecodeRandom accepted mutated nested leaf metadata")
	}
}


func TestVBAUDTStreamDynamicNestedArrayPreservesVBAIntegerBoundaryBounds(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("BoundaryChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTStreamLayout("BoundaryParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true,
			ElementKind: runtime.UserDefinedKind, ElementNested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, boundary := range []struct {
		name  string
		lower int64
	}{
		{name: "minimum VBA Long", lower: math.MinInt32},
		{name: "maximum VBA Long", lower: math.MaxInt32},
	} {
		lower := boundary.lower
		t.Run(boundary.name, func(t *testing.T) {
			bounds := []runtime.ArrayBound{{Lower: lower, Upper: lower}}
			element := runtime.UserDefinedValue("BoundaryChild", map[string]runtime.Variant{
				"Value": runtime.Long(42),
			})
			array, err := runtime.ArrayWithBounds(bounds, element)
			if err != nil {
				t.Fatalf("ArrayWithBounds(%d): %v", lower, err)
			}
			encoded, err := layout.EncodeRandom(map[string]runtime.Variant{"Children": array})
			if err != nil {
				t.Fatalf("EncodeRandom(%d): %v", lower, err)
			}
			want := []byte{1, 0, 1, 0, 0, 0}
			want = append(want, byte(uint32(int32(lower))), byte(uint32(int32(lower))>>8),
				byte(uint32(int32(lower))>>16), byte(uint32(int32(lower))>>24))
			want = append(want, 42, 0, 0, 0)
			if !bytes.Equal(encoded, want) {
				t.Fatalf("encoded = %x, want %x", encoded, want)
			}

			decoded, consumed, err := layout.DecodeRandom(encoded)
			if err != nil {
				t.Fatalf("DecodeRandom(%d): %v", lower, err)
			}
			if consumed != len(encoded) {
				t.Fatalf("consumed = %d, want %d", consumed, len(encoded))
			}
			gotBounds, err := decoded["Children"].ArrayBounds()
			if err != nil {
				t.Fatal(err)
			}
			if len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
				t.Fatalf("decoded bounds = %#v, want %#v", gotBounds, bounds)
			}
		})
	}
}


func TestVBAUDTStreamDynamicNestedArrayDescriptorDimensionOrder(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("OrderedChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTStreamLayout("OrderedParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true,
			ElementKind: runtime.UserDefinedKind, ElementNested: &child},
		{Name: "Tail", Kind: runtime.IntegerKind},
	})
	if err != nil {
		t.Fatal(err)
	}

	bounds := []runtime.ArrayBound{
		{Lower: -2, Upper: 0},
		{Lower: 4, Upper: 5},
	}
	placeholder := runtime.UserDefinedValue("OrderedChild", map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	array, err := runtime.ArrayWithBounds(bounds, placeholder)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int64{11, 22, 33, 44, 55, 66} {
		value := runtime.UserDefinedValue("OrderedChild", map[string]runtime.Variant{
			"Value": runtime.Long(int32(want)),
		})
		if err := array.SetElement(i, value); err != nil {
			t.Fatalf("SetElement(%d): %v", i, err)
		}
	}

	encoded, err := layout.EncodeRandom(map[string]runtime.Variant{
		"Children": array,
		"Tail":     runtime.Integer(77),
	})
	if err != nil {
		t.Fatalf("EncodeRandom: %v", err)
	}
	// Rank, then (element count, lower bound) for each dimension, followed
	// by row-major UDT member bytes and the next UDT member.
	want := []byte{
		2, 0,
		3, 0, 0, 0, 0xfe, 0xff, 0xff, 0xff,
		2, 0, 0, 0, 4, 0, 0, 0,
		11, 0, 0, 0, 22, 0, 0, 0,
		33, 0, 0, 0, 44, 0, 0, 0,
		55, 0, 0, 0, 66, 0, 0, 0,
		77, 0,
	}
	if !bytes.Equal(encoded, want) {
		t.Fatalf("encoded = %x, want %x", encoded, want)
	}

	// UDT members use the same declaration-order representation in Binary
	// mode as in Random mode. Keep both public entry points pinned to the
	// exact descriptor, row-major payload, and following-member boundary.
	binaryEncoded, err := layout.EncodeBinary(map[string]runtime.Variant{
		"Children": array,
		"Tail":     runtime.Integer(77),
	})
	if err != nil {
		t.Fatalf("EncodeBinary: %v", err)
	}
	if !bytes.Equal(binaryEncoded, want) {
		t.Fatalf("Binary encoded = %x, want %x", binaryEncoded, want)
	}
	binaryDecoded, binaryConsumed, err := layout.DecodeBinary(append(append([]byte(nil), binaryEncoded...), 0xfa, 0xfb))
	if err != nil {
		t.Fatalf("DecodeBinary: %v", err)
	}
	if binaryConsumed != len(binaryEncoded) {
		t.Fatalf("Binary consumed = %d, want %d", binaryConsumed, len(binaryEncoded))
	}
	if got, err := binaryDecoded["Tail"].Int64(); err != nil || got != 77 {
		t.Fatalf("Binary Tail = %d, err=%v; want 77", got, err)
	}
	binaryChildren, err := binaryDecoded["Children"].Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(binaryChildren) != 6 {
		t.Fatalf("Binary Children length = %d, want 6", len(binaryChildren))
	}
	for i, wantValue := range []int64{11, 22, 33, 44, 55, 66} {
		value, fieldErr := binaryChildren[i].Field("Value")
		if fieldErr != nil {
			t.Fatalf("Binary Children[%d].Value: %v", i, fieldErr)
		}
		got, fieldErr := value.Int64()
		if fieldErr != nil || got != wantValue {
			t.Errorf("Binary Children[%d].Value = %d, err=%v; want %d", i, got, fieldErr, wantValue)
		}
	}

	decoded, consumed, err := layout.DecodeRandom(append(append([]byte(nil), encoded...), 0xfa, 0xfb))
	if err != nil {
		t.Fatalf("DecodeRandom: %v", err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed = %d, want %d", consumed, len(encoded))
	}
	gotBounds, err := decoded["Children"].ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBounds) != len(bounds) || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
		t.Fatalf("decoded bounds = %#v, want %#v", gotBounds, bounds)
	}
	for i, wantValue := range []int64{11, 22, 33, 44, 55, 66} {
		element, err := decoded["Children"].Element(i)
		if err != nil {
			t.Fatalf("Element(%d): %v", i, err)
		}
		value, err := element.Field("Value")
		if err != nil {
			t.Fatalf("Element(%d).Value: %v", i, err)
		}
		got, err := value.Int64()
		if err != nil || got != wantValue {
			t.Errorf("Children[%d].Value = %d, err=%v; want %d", i, got, err, wantValue)
		}
	}
	if got, err := decoded["Tail"].Int64(); err != nil || got != 77 {
		t.Fatalf("Tail = %d, err=%v; want 77", got, err)
	}
}


func TestVBAUDTStreamDynamicNestedArrayRejectsMalformedDescriptors(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("MalformedChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTStreamLayout("MalformedParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true,
			ElementKind: runtime.UserDefinedKind, ElementNested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Each descriptor declares one dimension. The child UDT requires four
	// bytes, so the final case also distinguishes a valid descriptor from a
	// truncated member payload.
	validDescriptor := []byte{1, 0, 1, 0, 0, 0, 0, 0, 0, 0}
	tests := []struct {
		name string
		data []byte
	}{
		{name: "missing rank", data: nil},
		{name: "zero rank", data: []byte{0, 0}},
		{name: "rank above protocol maximum", data: []byte{61, 0}},
		{name: "truncated dimension descriptor", data: []byte{1, 0, 1, 0, 0, 0}},
		{name: "zero dimension size", data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{name: "upper bound overflows VBA Long", data: []byte{1, 0, 2, 0, 0, 0, 0xff, 0xff, 0xff, 0x7f}},
		{name: "dimension product exceeds allocation limit", data: []byte{2, 0, 0x01, 0x10, 0, 0, 0, 0, 0, 0, 0x00, 0x10, 0, 0, 0, 0, 0, 0}},
		{name: "missing child payload", data: validDescriptor},
		{name: "truncated child payload", data: append(append([]byte(nil), validDescriptor...), 0x01, 0x02, 0x03)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, mode := range []struct {
				name   string
				decode func([]byte) (map[string]runtime.Variant, int, error)
			}{
				{name: "Random", decode: layout.DecodeRandom},
				{name: "Binary", decode: layout.DecodeBinary},
			} {
				t.Run(mode.name, func(t *testing.T) {
					values, consumed, err := mode.decode(test.data)
					if err == nil {
						t.Fatal("expected malformed dynamic nested UDT array to be rejected")
					}
					if consumed != 0 {
						t.Fatalf("consumed %d bytes on malformed descriptor, want 0", consumed)
					}
					if values != nil {
						t.Fatalf("returned partial fields on malformed descriptor: %#v", values)
					}
				})
			}
		})
	}
}


func TestVBAUDTStreamRejectsForeignNestedDeclarationIdentity(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("StreamAddress", []VBAUDTStreamField{
		{Name: "Zip", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	child.TypeIdentity = "project:moduleA:StreamAddress"
	parent, err := NewVBAUDTStreamLayout("StreamPerson", []VBAUDTStreamField{
		{Name: "Home", Kind: runtime.UserDefinedKind, Nested: &child},
		{Name: "Homes", Kind: runtime.ArrayKind, DynamicArray: true,
			ElementKind: runtime.UserDefinedKind, ElementNested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}

	local := runtime.UserDefinedValueWithIdentity("StreamAddress", child.TypeIdentity,
		map[string]runtime.Variant{"Zip": runtime.Long(10001)})
	foreign := runtime.UserDefinedValueWithIdentity("StreamAddress", "project:moduleB:StreamAddress",
		map[string]runtime.Variant{"Zip": runtime.Long(10002)})
	localHomes, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, local)
	if err != nil {
		t.Fatal(err)
	}
	if err := localHomes.SetArrayAt([]int64{0}, local); err != nil {
		t.Fatal(err)
	}
	foreignHomes, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, foreign)
	if err != nil {
		t.Fatal(err)
	}
	if err := foreignHomes.SetArrayAt([]int64{0}, foreign); err != nil {
		t.Fatal(err)
	}

	if _, err := parent.EncodeRandom(map[string]runtime.Variant{"Home": foreign, "Homes": localHomes}); err == nil {
		t.Fatal("encoder accepted a same-named scalar nested UDT from another declaration")
	}
	if _, err := parent.EncodeRandom(map[string]runtime.Variant{"Home": local, "Homes": foreignHomes}); err == nil {
		t.Fatal("encoder accepted a same-named dynamic-array UDT element from another declaration")
	}

	encoded, err := parent.EncodeRandom(map[string]runtime.Variant{"Home": local, "Homes": localHomes})
	if err != nil {
		t.Fatalf("EncodeRandom rejected matching nested UDT identities: %v", err)
	}
	decoded, consumed, err := parent.DecodeRandom(encoded)
	if err != nil {
		t.Fatalf("DecodeRandom: %v", err)
	}
	if consumed != len(encoded) {
		t.Fatalf("DecodeRandom consumed = %d, want %d", consumed, len(encoded))
	}
	for _, field := range []string{"Home", "Homes"} {
		value := decoded[field]
		if field == "Homes" {
			value, err = value.ArrayAt([]int64{-1})
			if err != nil {
				t.Fatalf("Homes(-1): %v", err)
			}
		}
		identity, identityErr := value.UserDefinedTypeIdentity()
		if identityErr != nil || identity != child.TypeIdentity {
			t.Errorf("%s identity = %q, err=%v; want %q", field, identity, identityErr, child.TypeIdentity)
		}
	}
}


func TestVBAUDTStreamLayoutSnapshotsNestedDeclarations(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("SnapshotChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	child.TypeIdentity = "project:SnapshotChild"
	parent, err := NewVBAUDTStreamLayout("SnapshotParent", []VBAUDTStreamField{
		{Name: "Child", Kind: runtime.UserDefinedKind, Nested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Layout fields are exported for declaration construction. Mutating the
	// source declaration after embedding must not mutate the parent's snapshot.
	child.Fields[0].Name = "Changed"
	child.Fields[0].Kind = runtime.StringKind
	child.TypeIdentity = "project:ChangedChild"

	value := runtime.UserDefinedValueWithIdentity("SnapshotChild", "project:SnapshotChild",
		map[string]runtime.Variant{"Value": runtime.Long(123456)})
	encoded, err := parent.EncodeRandom(map[string]runtime.Variant{"Child": value})
	if err != nil {
		t.Fatalf("parent layout changed after source declaration mutation: %v", err)
	}
	decoded, consumed, err := parent.DecodeRandom(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed = %d, want %d", consumed, len(encoded))
	}
	got, err := decoded["Child"].Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, err := got.Int64(); err != nil || number != 123456 {
		t.Fatalf("decoded nested Value = %d, err=%v; want 123456", number, err)
	}
	identity, err := decoded["Child"].UserDefinedTypeIdentity()
	if err != nil || identity != "project:SnapshotChild" {
		t.Fatalf("nested declaration identity = %q, err=%v", identity, err)
	}
}


func TestVBAUDTStreamRejectsDynamicUDTArrayElementWidthMetadata(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("WidthChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		elementSize int
		encoding    string
	}{
		{name: "element width", elementSize: 4},
		{name: "encoding", encoding: "ASCII"},
		{name: "both", elementSize: 4, encoding: "ASCII"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewVBAUDTStreamLayout("WidthParent", []VBAUDTStreamField{
				{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true,
					ElementKind: runtime.UserDefinedKind, ElementSize: tc.elementSize,
					Encoding: tc.encoding, ElementNested: &child},
			}); err == nil {
				t.Fatal("accepted dynamic UDT array element width/encoding metadata")
			}
		})
	}
}


func TestVBAUDTStreamRejectsEnumMetadataOnNestedMembers(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("EnumChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		enumName string
		enumID   string
	}{
		{name: "enum name only", enumName: "State"},
		{name: "enum identity only", enumID: "project:State"},
		{name: "complete enum metadata", enumName: "State", enumID: "project:State"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewVBAUDTStreamLayout("EnumParent", []VBAUDTStreamField{
				{Name: "Child", Kind: runtime.UserDefinedKind, Nested: &child,
					EnumName: tc.enumName, EnumID: tc.enumID},
			}); err == nil {
				t.Fatal("accepted Enum metadata on nested UDT member")
			}
		})
	}
}


func TestVBAUDTStreamRejectsMutatedIntermediateNestedFieldMetadata(t *testing.T) {
	leaf, err := NewVBAUDTStreamLayout("IntermediateLeaf", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*VBAUDTStreamField)
	}{
		{name: "nested field kind", mutate: func(field *VBAUDTStreamField) {
			field.Kind = runtime.LongKind
		}},
		{name: "nested field enum metadata", mutate: func(field *VBAUDTStreamField) {
			field.EnumName = "State"
			field.EnumID = "project:State"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			middle, err := NewVBAUDTStreamLayout("IntermediateMiddle", []VBAUDTStreamField{
				{Name: "Child", Kind: runtime.UserDefinedKind, Nested: &leaf},
			})
			if err != nil {
				t.Fatal(err)
			}
			tc.mutate(&middle.Fields[0])
			if _, err := NewVBAUDTStreamLayout("IntermediateRoot", []VBAUDTStreamField{
				{Name: "Middle", Kind: runtime.UserDefinedKind, Nested: &middle},
			}); err == nil {
				t.Fatal("accepted mutated metadata on an intermediate nested UDT field")
			}
		})
	}
}


func TestVBAUDTStreamRejectsArrayMetadataOnScalarMembers(t *testing.T) {
	for _, tc := range []struct {
		name        string
		elementKind runtime.Kind
		elementSize int
		bounds      []runtime.ArrayBound
	}{
		{name: "element kind", elementKind: runtime.ByteKind},
		{name: "element size", elementSize: 1},
		{name: "array bounds", bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}},
		{name: "all array metadata", elementKind: runtime.ByteKind, elementSize: 1, bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewVBAUDTStreamLayout("ScalarMetadata", []VBAUDTStreamField{
				{Name: "Value", Kind: runtime.LongKind, ElementKind: tc.elementKind, ElementSize: tc.elementSize, ArrayBounds: tc.bounds},
			})
			if err == nil {
				t.Fatal("accepted array element metadata on a scalar member")
			}
		})
	}
}


func TestVBAUDTStreamRejectsMutatedNestedScalarArrayMetadata(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*VBAUDTStreamField)
	}{
		{name: "element kind", mutate: func(field *VBAUDTStreamField) {
			field.ElementKind = runtime.ByteKind
		}},
		{name: "element size", mutate: func(field *VBAUDTStreamField) {
			field.ElementSize = 1
		}},
		{name: "array bounds", mutate: func(field *VBAUDTStreamField) {
			field.ArrayBounds = []runtime.ArrayBound{{Lower: 0, Upper: 0}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			child, err := NewVBAUDTStreamLayout("MutatedScalarChild", []VBAUDTStreamField{
				{Name: "Value", Kind: runtime.LongKind},
			})
			if err != nil {
				t.Fatal(err)
			}
			tc.mutate(&child.Fields[0])
			if _, err := NewVBAUDTStreamLayout("MutatedScalarParent", []VBAUDTStreamField{
				{Name: "Child", Kind: runtime.UserDefinedKind, Nested: &child},
			}); err == nil {
				t.Fatal("accepted mutated array metadata on a nested scalar member")
			}
		})
	}
}


func TestVBAUDTStreamRejectsDuplicateNamesAfterNestedLayoutMutation(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("MutableNames", []VBAUDTStreamField{
		{Name: "First", Kind: runtime.LongKind},
		{Name: "Second", Kind: runtime.IntegerKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	child.Fields[1].Name = " first "
	if _, err := NewVBAUDTStreamLayout("NameMutationParent", []VBAUDTStreamField{
		{Name: "Child", Kind: runtime.UserDefinedKind, Nested: &child},
	}); err == nil {
		t.Fatal("accepted duplicate nested field names after layout mutation")
	}
}


func TestVBAUDTStreamNormalizesMutatedNestedLayoutName(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("Child", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	child.Name = "  Child  "
	parent, err := NewVBAUDTStreamLayout("Parent", []VBAUDTStreamField{
		{Name: "Nested", Kind: runtime.UserDefinedKind, Nested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := parent.Fields[0].Nested.Name; got != "Child" {
		t.Fatalf("nested layout name = %q, want normalized name %q", got, "Child")
	}
}


func TestVBAUDTStreamRejectsMutatedNestedArrayElementMetadata(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fixed  bool
		mutate func(*VBAUDTStreamField)
	}{
		{name: "dynamic array element kind", mutate: func(field *VBAUDTStreamField) {
			field.ElementKind = runtime.LongKind
		}},
		{name: "dynamic array missing nested layout", mutate: func(field *VBAUDTStreamField) {
			field.ElementNested = nil
		}},
		{name: "fixed array element width", fixed: true, mutate: func(field *VBAUDTStreamField) {
			field.ElementSize = 4
		}},
		{name: "fixed array missing nested layout", fixed: true, mutate: func(field *VBAUDTStreamField) {
			field.ElementNested = nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			child, err := NewVBAUDTStreamLayout("ArrayElement", []VBAUDTStreamField{
				{Name: "Value", Kind: runtime.LongKind},
			})
			if err != nil {
				t.Fatal(err)
			}
			field := VBAUDTStreamField{
				Name: "Items", Kind: runtime.ArrayKind, ElementKind: runtime.UserDefinedKind,
				ElementNested: &child,
			}
			if tc.fixed {
				field.FixedArray = true
				field.ArrayBounds = []runtime.ArrayBound{{Lower: 0, Upper: 1}}
			} else {
				field.DynamicArray = true
			}
			middle, err := NewVBAUDTStreamLayout("ArrayContainer", []VBAUDTStreamField{field})
			if err != nil {
				t.Fatal(err)
			}
			tc.mutate(&middle.Fields[0])
			if _, err := NewVBAUDTStreamLayout("ArrayRoot", []VBAUDTStreamField{
				{Name: "Middle", Kind: runtime.UserDefinedKind, Nested: &middle},
			}); err == nil {
				t.Fatal("accepted mutated nested array element metadata")
			}
		})
	}
}


func TestVBAUDTStreamDynamicNestedArrayExhaustsDescriptorAndPayloadTruncation(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("BoundaryChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTStreamLayout("BoundaryParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true,
			ElementKind: runtime.UserDefinedKind, ElementNested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}
	field := layout.Fields[0]

	// One dimension, one element, lower bound zero. The descriptor is exactly
	// ten bytes; each child UDT contributes a four-byte Long payload.
	descriptor := []byte{1, 0, 1, 0, 0, 0, 0, 0, 0, 0}
	valid := append(append([]byte(nil), descriptor...), 0x78, 0x56, 0x34, 0x12)
	for length := 0; length < len(valid); length++ {
		_, consumed, decodeErr := decodeVBAUDTStreamDynamicNestedArray(valid[:length], field)
		if decodeErr == nil {
			t.Errorf("accepted truncated record prefix length %d (consumed %d)", length, consumed)
		}
	}
	decoded, consumed, err := decodeVBAUDTStreamDynamicNestedArray(valid, field)
	if err != nil {
		t.Fatalf("valid boundary record rejected: %v", err)
	}
	if consumed != len(valid) {
		t.Fatalf("consumed %d bytes, want %d", consumed, len(valid))
	}
	bounds, err := decoded.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 0}) {
		t.Fatalf("decoded bounds = %#v, want [0 To 0]", bounds)
	}
}

func TestVBAUDTStreamDynamicNestedArrayAcceptsVBAIntegerBoundEndpoints(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("EndpointChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTStreamLayout("EndpointParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true,
			ElementKind: runtime.UserDefinedKind, ElementNested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}
	field := layout.Fields[0]
	for _, lower := range []int32{-1 << 31, 1<<31 - 1} {
		data := []byte{
			1, 0, // rank
			1, 0, 0, 0, // element count
			byte(lower), byte(uint32(lower) >> 8), byte(uint32(lower) >> 16), byte(uint32(lower) >> 24),
			0x01, 0x00, 0x00, 0x00, // child Long
		}
		value, consumed, err := decodeVBAUDTStreamDynamicNestedArray(data, field)
		if err != nil {
			t.Fatalf("lower bound %d rejected: %v", lower, err)
		}
		if consumed != len(data) {
			t.Fatalf("lower bound %d consumed %d, want %d", lower, consumed, len(data))
		}
		bounds, err := value.ArrayBounds()
		if err != nil {
			t.Fatal(err)
		}
		if len(bounds) != 1 || bounds[0].Lower != int64(lower) || bounds[0].Upper != int64(lower) {
			t.Fatalf("lower bound %d decoded as %#v", lower, bounds)
		}
	}
}

func TestVBAUDTStreamDynamicNestedArrayRejectsEveryTruncatedPrefix(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("TruncationChild", []VBAUDTStreamField{
		{Name: "ID", Kind: runtime.LongKind},
		{Name: "Text", Kind: runtime.StringKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	placeholder := runtime.UserDefinedValue("TruncationChild", map[string]runtime.Variant{
		"ID": runtime.Long(0), "Text": runtime.String(""),
	})
	children, err := runtime.ArrayWithBounds(bounds, placeholder)
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []runtime.Variant{
		runtime.UserDefinedValue("TruncationChild", map[string]runtime.Variant{
			"ID": runtime.Long(0x1020304), "Text": runtime.String("first"),
		}),
		runtime.UserDefinedValue("TruncationChild", map[string]runtime.Variant{
			"ID": runtime.Long(-7), "Text": runtime.String("second payload"),
		}),
	} {
		if err := children.SetElement(i, value); err != nil {
			t.Fatal(err)
		}
	}
	layout, err := NewVBAUDTStreamLayout("TruncationParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.UserDefinedKind, ElementNested: &child},
		{Name: "Tail", Kind: runtime.IntegerKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := layout.EncodeRandom(map[string]runtime.Variant{
		"Children": children,
		"Tail":     runtime.Integer(0x1234),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Every strict prefix must fail, including truncation inside the array
	// descriptor, either nested UDT's fixed-width member, each String length
	// descriptor, each String payload, and the following UDT member.
	for end := 0; end < len(encoded); end++ {
		if _, _, err := layout.DecodeRandom(encoded[:end]); err == nil {
			t.Errorf("DecodeRandom accepted truncated prefix of %d/%d bytes", end, len(encoded))
		}
	}
	decoded, consumed, err := layout.DecodeRandom(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed = %d, want %d", consumed, len(encoded))
	}
	if equal, _ := decoded["Tail"].Equal(runtime.Integer(0x1234)); !equal {
		t.Fatalf("Tail = %v, want 0x1234", decoded["Tail"])
	}
}

func TestVBAUDTStreamFixedNestedArrayRejectsEveryTruncatedPrefix(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("FixedTruncationChild", []VBAUDTStreamField{
		{Name: "Code", Kind: runtime.LongKind},
		{Name: "Label", Kind: runtime.StringKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: 2, Upper: 3}}
	children, err := runtime.ArrayWithBounds(bounds, runtime.UserDefinedValue("FixedTruncationChild", map[string]runtime.Variant{
		"Code": runtime.Long(0), "Label": runtime.String(""),
	}))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []runtime.Variant{
		runtime.UserDefinedValue("FixedTruncationChild", map[string]runtime.Variant{
			"Code": runtime.Long(0x1020304), "Label": runtime.String("first"),
		}),
		runtime.UserDefinedValue("FixedTruncationChild", map[string]runtime.Variant{
			"Code": runtime.Long(-7), "Label": runtime.String("second payload"),
		}),
	} {
		if err := children.SetArrayAt([]int64{int64(i + 2)}, value); err != nil {
			t.Fatal(err)
		}
	}
	layout, err := NewVBAUDTStreamLayout("FixedTruncationParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds, ElementKind: runtime.UserDefinedKind, ElementNested: &child},
		{Name: "Tail", Kind: runtime.IntegerKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := layout.EncodeRandom(map[string]runtime.Variant{
		"Children": children,
		"Tail":     runtime.Integer(0x1234),
	})
	if err != nil {
		t.Fatal(err)
	}

	// A fixed UDT array has no descriptor: every byte belongs to a nested
	// member or the following field. Reject every incomplete prefix.
	for end := 0; end < len(encoded); end++ {
		if _, _, err := layout.DecodeRandom(encoded[:end]); err == nil {
			t.Errorf("DecodeRandom accepted truncated fixed-array prefix of %d/%d bytes", end, len(encoded))
		}
	}
	withTrailing := append(append([]byte(nil), encoded...), 0xfa, 0xce)
	decoded, consumed, err := layout.DecodeRandom(withTrailing)
	if err != nil {
		t.Fatal(err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed = %d, want %d", consumed, len(encoded))
	}
	if !bytes.Equal(withTrailing[consumed:], []byte{0xfa, 0xce}) {
		t.Fatalf("following record bytes = %x, want face", withTrailing[consumed:])
	}
	gotBounds, err := decoded["Children"].ArrayBounds()
	if err != nil || len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("decoded fixed-array bounds = %#v, err=%v; want %#v", gotBounds, err, bounds)
	}
	if equal, _ := decoded["Tail"].Equal(runtime.Integer(0x1234)); !equal {
		t.Fatalf("Tail = %v, want 0x1234", decoded["Tail"])
	}
}



func TestVBAUDTStreamDynamicNestedArrayRejectsMalformedDescriptorsAtFieldDecoder(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("MalformedDescriptorChild", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTStreamLayout("MalformedDescriptorParent", []VBAUDTStreamField{
		{Name: "Children", Kind: runtime.ArrayKind, DynamicArray: true,
			ElementKind: runtime.UserDefinedKind, ElementNested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}
	field := layout.Fields[0]

	tests := []struct {
		name string
		data []byte
	}{
		{name: "zero rank", data: []byte{0, 0}},
		{name: "rank above VBA limit", data: []byte{61, 0}},
		{name: "truncated dimension descriptor", data: []byte{1, 0}},
		{name: "zero element count", data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{name: "upper bound overflows Long", data: []byte{1, 0, 2, 0, 0, 0, 0xff, 0xff, 0xff, 0x7f}},
		{name: "element count exceeds supported limit", data: []byte{1, 0, 0, 0, 0, 1, 0, 0, 0, 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, consumed, err := decodeVBAUDTStreamDynamicNestedArray(tt.data, field)
			if err == nil {
				t.Fatalf("accepted malformed descriptor: value=%v consumed=%d", value, consumed)
			}
			if consumed != 0 {
				t.Fatalf("consumed = %d on error, want 0", consumed)
			}
		})
	}
}


func TestVBAUDTLayoutFixedArrayEnforcesVBADimensionAndLongBounds(t *testing.T) {
	validEndpoint := []runtime.ArrayBound{{Lower: math.MinInt32, Upper: math.MinInt32}}
	validUpperEndpoint := []runtime.ArrayBound{{Lower: math.MaxInt32, Upper: math.MaxInt32}}
	tests := []struct {
		name   string
		bounds []runtime.ArrayBound
		wantOK bool
	}{
		{name: "zero dimensions", bounds: nil},
		{name: "more than 60 dimensions", bounds: func() []runtime.ArrayBound {
			bounds := make([]runtime.ArrayBound, 61)
			for i := range bounds {
				bounds[i] = runtime.ArrayBound{Lower: 0, Upper: 0}
			}
			return bounds
		}()},
		{name: "lower bound below VBA Long", bounds: []runtime.ArrayBound{{Lower: math.MinInt32 - 1, Upper: math.MinInt32 - 1}}},
		{name: "upper bound above VBA Long", bounds: []runtime.ArrayBound{{Lower: math.MaxInt32 + 1, Upper: math.MaxInt32 + 1}}},
		{name: "minimum VBA Long endpoint", bounds: validEndpoint, wantOK: true},
		{name: "maximum VBA Long endpoint", bounds: validUpperEndpoint, wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewVBAUDTLayout("ArrayBounds", []VBAUDTFieldLayout{
				{Name: "Items", Kind: runtime.ArrayKind, ElementKind: runtime.LongKind, ArrayBounds: tt.bounds},
			})
			if tt.wantOK && err != nil {
				t.Fatalf("valid VBA array declaration rejected: %v", err)
			}
			if !tt.wantOK && err == nil {
				t.Fatal("accepted array declaration outside VBA dimension/Long bounds")
			}
		})
	}
}

func TestVBAUDTLayoutFixedArrayAcceptsMaximumRankAndSnapshotsBounds(t *testing.T) {
	// MS-VBAL permits up to 60 dimensions. A singleton extent in each
	// dimension exercises the protocol rank limit without a large payload.
	bounds := make([]runtime.ArrayBound, 60)
	for i := range bounds {
		bounds[i] = runtime.ArrayBound{Lower: int64(i - 30), Upper: int64(i - 30)}
	}

	layout, err := NewVBAUDTLayout("MaximumRank", []VBAUDTFieldLayout{{
		Name: "Values", Kind: runtime.ArrayKind, Offset: 0,
		ArrayBounds: bounds, ElementKind: runtime.LongKind,
	}})
	if err != nil {
		t.Fatalf("accept 60-dimensional fixed array: %v", err)
	}

	// The validated layout owns its bounds; later caller mutation must not
	// change the declaration that will be used by the codec.
	bounds[0] = runtime.ArrayBound{Lower: 0, Upper: 1}
	layoutBounds := layout.Fields[0].ArrayBounds
	if len(layoutBounds) != 60 {
		t.Fatalf("layout rank = %d, want 60", len(layoutBounds))
	}
	if layoutBounds[0] != (runtime.ArrayBound{Lower: -30, Upper: -30}) {
		t.Fatalf("layout first bound changed with caller input: %#v", layoutBounds[0])
	}

	array, err := runtime.ArrayWithBounds(layoutBounds, runtime.Long(0))
	if err != nil {
		t.Fatalf("create 60-dimensional value: %v", err)
	}
	if err := array.SetElement(0, runtime.Long(0x12345678)); err != nil {
		t.Fatalf("set fixed-array element: %v", err)
	}

	encoded, err := layout.Encode(map[string]runtime.Variant{"Values": array})
	if err != nil {
		t.Fatalf("encode 60-dimensional fixed array: %v", err)
	}
	if len(encoded) != 4 {
		t.Fatalf("encoded byte length = %d, want 4", len(encoded))
	}
	decoded, err := layout.Decode(encoded)
	if err != nil {
		t.Fatalf("decode 60-dimensional fixed array: %v", err)
	}
	decodedBounds, err := decoded["Values"].ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(decodedBounds) != 60 {
		t.Fatalf("decoded rank = %d, want 60", len(decodedBounds))
	}
	for dimension, bound := range decodedBounds {
		want := int64(dimension - 30)
		if bound.Lower != want || bound.Upper != want {
			t.Errorf("dimension %d bounds = %d To %d, want %d To %d",
				dimension+1, bound.Lower, bound.Upper, want, want)
		}
	}
	indices := make([]int64, 60)
	for dimension := range indices {
		indices[dimension] = int64(dimension - 30)
	}
	value, err := decoded["Values"].ArrayAt(indices)
	if err != nil {
		t.Fatalf("read decoded fixed-array element: %v", err)
	}
	if got, err := value.Int64(); err != nil || got != 0x12345678 {
		t.Fatalf("decoded element = %d, err = %v; want 0x12345678", got, err)
	}
}




func TestVBAUDTStreamNestedVariantArrayComposesDescriptorsWithoutPadding(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("Payload", []VBAUDTStreamField{
		{Name: "Label", Variant: true},
		{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	child.TypeIdentity = "project:Payload"
	parent, err := NewVBAUDTStreamLayout("Envelope", []VBAUDTStreamField{
		{Name: "Prefix", Kind: runtime.ByteKind},
		{Name: "Payload", Kind: runtime.UserDefinedKind, Nested: &child},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}

	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	items, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	if err := items.SetElement(0, runtime.Long(9)); err != nil {
		t.Fatal(err)
	}
	if err := items.SetElement(1, runtime.String("yz")); err != nil {
		t.Fatal(err)
	}
	payload := runtime.UserDefinedValueWithIdentity("Payload", child.TypeIdentity, map[string]runtime.Variant{
		"Label": runtime.String("x"),
		"Items": items,
	})
	encoded, err := parent.EncodeRandom(map[string]runtime.Variant{
		"Prefix": runtime.Byte(0xaa),
		"Payload": payload,
		"Tail": runtime.Long(0x11223344),
	})
	if err != nil {
		t.Fatalf("EncodeRandom: %v", err)
	}

	// Prefix; Variant String descriptor + payload; dynamic-array rank/count/
	// lower-bound descriptor; Variant Long and String elements; Tail. Nested
	// UDT members are concatenated in declaration order with no alignment.
	want := []byte{
		0xaa,
		0x08, 0x00, 0x01, 0x00, 'x',
		0x01, 0x00, 0x02, 0x00, 0x00, 0x00, 0xff, 0xff, 0xff, 0xff,
		0x03, 0x00, 0x09, 0x00, 0x00, 0x00,
		0x08, 0x00, 0x02, 0x00, 'y', 'z',
		0x44, 0x33, 0x22, 0x11,
	}
	if !bytes.Equal(encoded, want) {
		t.Fatalf("encoded = %x, want %x", encoded, want)
	}

	decoded, consumed, err := parent.DecodeRandom(append(append([]byte(nil), encoded...), 0xfa))
	if err != nil {
		t.Fatalf("DecodeRandom: %v", err)
	}
	if consumed != len(want) {
		t.Fatalf("consumed = %d, want %d", consumed, len(want))
	}
	gotPayload := decoded["Payload"]
	if identity, err := gotPayload.UserDefinedTypeIdentity(); err != nil || identity != child.TypeIdentity {
		t.Fatalf("nested identity = %q, %v; want %q", identity, err, child.TypeIdentity)
	}
	gotItems, err := gotPayload.Field("Items")
	if err != nil {
		t.Fatal(err)
	}
	first, err := gotItems.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatal(err)
	}
	if equal, _ := first.Equal(runtime.Long(9)); !equal {
		t.Fatalf("first Variant array item = %v, want Long(9)", first)
	}
	second, err := gotItems.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if equal, _ := second.Equal(runtime.String("yz")); !equal {
		t.Fatalf("second Variant array item = %v, want String(yz)", second)
	}
	if equal, _ := decoded["Tail"].Equal(runtime.Long(0x11223344)); !equal {
		t.Fatalf("Tail = %v, want 0x11223344", decoded["Tail"])
	}
}


func TestVBAUDTStreamDynamicStringArrayDescriptorBoundary(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("StringArrayRecord", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}

	maxValue := strings.Repeat("x", maxVBAFileStringLength)
	values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: -1}}, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := values.SetArrayAt([]int64{-1}, runtime.String(maxValue)); err != nil {
		t.Fatal(err)
	}
	input := map[string]runtime.Variant{"Values": values, "Tail": runtime.Long(0x12345678)}
	encoded, err := layout.EncodeRandom(input)
	if err != nil {
		t.Fatalf("encode maximum ordinary Random String array element: %v", err)
	}
	// rank + (count, lower bound) + per-element 16-bit length + bytes + Tail.
	if got, want := len(encoded), 2+8+2+maxVBAFileStringLength+4; got != want {
		t.Fatalf("encoded length = %d, want %d", got, want)
	}
	if got := binary.LittleEndian.Uint16(encoded[10:12]); got != uint16(maxVBAFileStringLength) {
		t.Fatalf("String descriptor = %d, want %d", got, maxVBAFileStringLength)
	}
	decoded, consumed, err := layout.DecodeRandom(encoded)
	if err != nil {
		t.Fatalf("decode maximum ordinary Random String array element: %v", err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed = %d, want %d", consumed, len(encoded))
	}
	gotValues, err := decoded["Values"].Elements()
	if err != nil {
		t.Fatal(err)
	}
	gotText, err := gotValues[0].Text()
	if err != nil || gotText != maxValue {
		t.Fatalf("decoded String length = %d, err = %v; want %d", len(gotText), err, len(maxValue))
	}
	if equal, _ := decoded["Tail"].Equal(runtime.Long(0x12345678)); !equal {
		t.Fatalf("Tail = %v, want 0x12345678", decoded["Tail"])
	}

	binaryEncoded, binaryEncodeErr := layout.EncodeBinary(input)
	if binaryEncodeErr != nil {
		t.Fatalf("encode maximum Binary UDT String array element: %v", binaryEncodeErr)
	}
	if !bytes.Equal(binaryEncoded, encoded) {
		t.Fatalf("maximum Binary UDT String array = %x, Random = %x", binaryEncoded, encoded)
	}
	binaryWithTail := append(append([]byte(nil), binaryEncoded...), 0xfa, 0xce)
	binaryDecoded, binaryConsumed, binaryDecodeErr := layout.DecodeBinary(binaryWithTail)
	if binaryDecodeErr != nil {
		t.Fatalf("decode maximum Binary UDT String array element: %v", binaryDecodeErr)
	}
	if binaryConsumed != len(binaryEncoded) || !bytes.Equal(binaryWithTail[binaryConsumed:], []byte{0xfa, 0xce}) {
		t.Fatalf("Binary consumed = %d/%d, trailing = %x", binaryConsumed, len(binaryEncoded), binaryWithTail[binaryConsumed:])
	}
	binaryValues, binaryValuesErr := binaryDecoded["Values"].Elements()
	if binaryValuesErr != nil {
		t.Fatal(binaryValuesErr)
	}
	binaryText, binaryTextErr := binaryValues[0].Text()
	if binaryTextErr != nil || binaryText != maxValue {
		t.Fatalf("Binary decoded String length = %d, err = %v; want %d", len(binaryText), binaryTextErr, len(maxValue))
	}
	if equal, _ := binaryDecoded["Tail"].Equal(runtime.Long(0x12345678)); !equal {
		t.Fatalf("Binary Tail = %v, want 0x12345678", binaryDecoded["Tail"])
	}

	tooLong := runtime.String(strings.Repeat("y", maxVBAFileStringLength+1))
	if err := values.SetArrayAt([]int64{-1}, tooLong); err != nil {
		t.Fatal(err)
	}
	input["Values"] = values
	if _, err := layout.EncodeRandom(input); err == nil {
		t.Fatal("accepted dynamic UDT String array element beyond the ordinary 16-bit Random descriptor limit")
	}
}


func TestVBAUDTStreamDynamicStringArrayBinaryRandomParityAndTruncation(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("StringArrayModes", []VBAUDTStreamField{
		{Name: "Prefix", Kind: runtime.ByteKind},
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: -2, Upper: 0}}
	values, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []string{"", "alpha", "omega"} {
		if err := values.SetArrayAt([]int64{int64(i - 2)}, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}
	input := map[string]runtime.Variant{
		"Prefix": runtime.Byte(0xa5),
		"Values": values,
		"Tail": runtime.Long(0x12345678),
	}
	randomBytes, err := layout.EncodeRandom(input)
	if err != nil {
		t.Fatalf("EncodeRandom: %v", err)
	}
	binaryBytes, err := layout.EncodeBinary(input)
	if err != nil {
		t.Fatalf("EncodeBinary: %v", err)
	}
	if !bytes.Equal(binaryBytes, randomBytes) {
		t.Fatalf("Binary UDT bytes = %x, Random UDT bytes = %x; want identical member representation", binaryBytes, randomBytes)
	}

	for _, mode := range []struct {
		name string
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", decode: layout.DecodeRandom},
		{name: "Binary", decode: layout.DecodeBinary},
	} {
		t.Run(mode.name+"Truncation", func(t *testing.T) {
			for end := 0; end < len(randomBytes); end++ {
				if _, consumed, decodeErr := mode.decode(randomBytes[:end]); decodeErr == nil {
					t.Errorf("%s accepted truncated prefix %d/%d", mode.name, end, len(randomBytes))
				} else if consumed != 0 {
					t.Errorf("%s consumed %d bytes for truncated prefix %d/%d", mode.name, consumed, end, len(randomBytes))
				}
			}
		})
	}
	withTrailing := append(append([]byte(nil), binaryBytes...), 0xfa, 0xce)
	decoded, consumed, err := layout.DecodeBinary(withTrailing)
	if err != nil {
		t.Fatalf("DecodeBinary: %v", err)
	}
	if consumed != len(binaryBytes) {
		t.Fatalf("DecodeBinary consumed %d, want %d", consumed, len(binaryBytes))
	}
	if equal, _ := decoded["Prefix"].Equal(runtime.Byte(0xa5)); !equal {
		t.Fatalf("Prefix = %v, want 0xa5", decoded["Prefix"])
	}
	if equal, _ := decoded["Tail"].Equal(runtime.Long(0x12345678)); !equal {
		t.Fatalf("Tail = %v, want 0x12345678", decoded["Tail"])
	}
	gotBounds, err := decoded["Values"].ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("decoded String array bounds = %#v, want %#v", gotBounds, bounds)
	}
	gotValues, err := decoded["Values"].Elements()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"", "alpha", "omega"} {
		got, err := gotValues[i].Text()
		if err != nil || got != want {
			t.Errorf("Values(%d) = %q, err=%v; want %q", i-2, got, err, want)
		}
	}
	if !bytes.Equal(withTrailing[consumed:], []byte{0xfa, 0xce}) {
		t.Fatalf("following Binary record bytes = %x, want face", withTrailing[consumed:])
	}

	randomWithTrailing := append(append([]byte(nil), randomBytes...), 0xfa, 0xce)
	randomDecoded, randomConsumed, randomErr := layout.DecodeRandom(randomWithTrailing)
	if randomErr != nil {
		t.Fatalf("DecodeRandom: %v", randomErr)
	}
	if randomConsumed != len(randomBytes) || !bytes.Equal(randomWithTrailing[randomConsumed:], []byte{0xfa, 0xce}) {
		t.Fatalf("Random consumed = %d/%d, trailing = %x", randomConsumed, len(randomBytes), randomWithTrailing[randomConsumed:])
	}
	randomValues, randomValuesErr := randomDecoded["Values"].Elements()
	if randomValuesErr != nil {
		t.Fatal(randomValuesErr)
	}
	for i, want := range []string{"", "alpha", "omega"} {
		got, textErr := randomValues[i].Text()
		if textErr != nil || got != want {
			t.Errorf("Random Values(%d) = %q, err=%v; want %q", i-2, got, textErr, want)
		}
	}
}


 // TestVBAUDTStreamFixedVariantArrayAllScalarSubtypes checks every scalar
 // subtype admitted by the MS-VBAL Variant file descriptor table when used
 // as an element of a declared fixed-size Variant array.
func TestVBAUDTStreamFixedVariantArrayAllScalarSubtypes(t *testing.T) {
	values := []runtime.Variant{
		runtime.Empty(),
		runtime.Null(),
		runtime.Integer(-1234),
		runtime.Long(123456),
		runtime.Single(1.25),
		runtime.Double(-3.5),
		runtime.Currency(1234567),
		runtime.Date(time.Date(2024, 3, 14, 0, 0, 0, 0, time.UTC)),
		runtime.String("variant"),
		runtime.ErrorValue(-2146828283),
		runtime.Boolean(true),
		mustVBAFileTestDecimal(t, "123.45"),
		runtime.LongLong(0x102030405060708),
	}
	bounds := []runtime.ArrayBound{{Lower: -6, Upper: 6}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil { t.Fatal(err) }
	for i, value := range values {
		if err := array.SetArrayAt([]int64{int64(i-6)}, value); err != nil {
			t.Fatalf("set element %d (%s): %v", i, value.Kind(), err)
		}
	}
	layout, err := NewVBAUDTStreamLayout("AllVariantSubtypes", []VBAUDTStreamField{
		{Name: "Before", Kind: runtime.IntegerKind},
		{Name: "Values", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds, ElementKind: runtime.EmptyKind},
		{Name: "After", Kind: runtime.StringKind},
	})
	if err != nil { t.Fatalf("NewVBAUDTStreamLayout: %v", err) }
	input := map[string]runtime.Variant{
		"Before": runtime.Integer(17), "Values": array, "After": runtime.String("tail"),
	}
	for _, mode := range []struct {
		name string
		encode func(map[string]runtime.Variant) ([]byte, error)
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{"Random", layout.EncodeRandom, layout.DecodeRandom},
		{"Binary", layout.EncodeBinary, layout.DecodeBinary},
	} {
		t.Run(mode.name, func(t *testing.T) {
			encoded, err := mode.encode(input)
			if err != nil { t.Fatalf("encode: %v", err) }
			decoded, consumed, err := mode.decode(encoded)
			if err != nil { t.Fatalf("decode: %v", err) }
			if consumed != len(encoded) { t.Fatalf("consumed %d, want %d", consumed, len(encoded)) }
			for i, want := range values {
				got, err := decoded["Values"].ArrayAt([]int64{int64(i-6)})
				if err != nil { t.Fatalf("element %d: %v", i, err) }
				if equal, _ := got.Equal(want); !equal {
					t.Errorf("element %d decoded as %v (%s), want %v (%s)", i, got, got.Kind(), want, want.Kind())
				}
			}
			if got, _ := decoded["After"].Text(); got != "tail" {
				t.Errorf("following member = %q, want tail", got)
			}
		})
	}
}

// TestVBAUDTStreamFixedVariantArrayRoundTrip covers fixed-size Variant arrays,
// whose elements are independently tagged and may therefore be heterogeneous.
func TestVBAUDTStreamCodecRevalidatesMutatedTopLevelArrayBounds(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	values, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	if err := values.SetArrayAt([]int64{-1}, runtime.Long(11)); err != nil {
		t.Fatal(err)
	}
	if err := values.SetArrayAt([]int64{0}, runtime.Long(22)); err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTStreamLayout("MutableTopLevelArray", []VBAUDTStreamField{{
		Name: "Values", Kind: runtime.ArrayKind, FixedArray: true,
		ArrayBounds: bounds, ElementKind: runtime.EmptyKind,
	}})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := layout.EncodeRandom(map[string]runtime.Variant{"Values": values})
	if err != nil {
		t.Fatal(err)
	}

	// Fields are exported for declaration construction. The codec must
	// revalidate the declaration on every public encode/decode operation.
	layout.Fields[0].ArrayBounds[0].Upper = math.MaxInt64
	if _, err := layout.EncodeRandom(map[string]runtime.Variant{"Values": values}); err == nil {
		t.Fatal("EncodeRandom accepted mutated out-of-range top-level array bounds")
	}
	if _, _, err := layout.DecodeRandom(encoded); err == nil {
		t.Fatal("DecodeRandom accepted mutated out-of-range top-level array bounds")
	}
}

func TestVBAUDTStreamFixedVariantArrayRoundTrip(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
	values, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil { t.Fatal(err) }
	for index, value := range []runtime.Variant{
		runtime.Empty(),
		runtime.Long(0x12345678),
		runtime.String("mixed"),
		runtime.Boolean(true),
	} {
		if err := values.SetArrayAt([]int64{int64(index - 1)}, value); err != nil { t.Fatal(err) }
	}
	if _, err := NewVBAUDTStreamLayout("InvalidFixedVariantArray", []VBAUDTStreamField{{
		Name: "Values", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds,
		ElementKind: runtime.EmptyKind, ElementSize: 1,
	}}); err == nil {
		t.Fatal("accepted an element width on a fixed Variant array")
	}
	layout, err := NewVBAUDTStreamLayout("FixedVariantArrayRecord", []VBAUDTStreamField{
		{Name: "Prefix", Kind: runtime.ByteKind},
		{Name: "Values", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds, ElementKind: runtime.EmptyKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil { t.Fatalf("NewVBAUDTStreamLayout: %v", err) }
	input := map[string]runtime.Variant{"Prefix": runtime.Byte(0xa5), "Values": values, "Tail": runtime.Long(0x10203040)}
	randomBytes, err := layout.EncodeRandom(input)
	if err != nil { t.Fatalf("EncodeRandom: %v", err) }
	binaryBytes, err := layout.EncodeBinary(input)
	if err != nil { t.Fatalf("EncodeBinary: %v", err) }
	if !bytes.Equal(binaryBytes, randomBytes) { t.Fatalf("Binary bytes %x differ from Random bytes %x", binaryBytes, randomBytes) }
	for end := 0; end < len(randomBytes); end++ {
		if _, _, err := layout.DecodeRandom(randomBytes[:end]); err == nil {
			t.Errorf("DecodeRandom accepted truncated prefix %d/%d", end, len(randomBytes))
		}
	}
	withTrailing := append(append([]byte(nil), randomBytes...), 0xfa, 0xce)
	decoded, consumed, err := layout.DecodeRandom(withTrailing)
	if err != nil { t.Fatalf("DecodeRandom: %v", err) }
	if consumed != len(randomBytes) { t.Fatalf("consumed %d, want %d", consumed, len(randomBytes)) }
	if !bytes.Equal(withTrailing[consumed:], []byte{0xfa, 0xce}) { t.Fatalf("trailing bytes = %x", withTrailing[consumed:]) }
	if equal, _ := decoded["Prefix"].Equal(runtime.Byte(0xa5)); !equal { t.Fatalf("Prefix = %v", decoded["Prefix"]) }
	if equal, _ := decoded["Tail"].Equal(runtime.Long(0x10203040)); !equal { t.Fatalf("Tail = %v", decoded["Tail"]) }
	gotBounds, err := decoded["Values"].ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(gotBounds) != 1 || gotBounds[0] != bounds[0] { t.Fatalf("bounds = %#v, want %#v", gotBounds, bounds) }
	for index, want := range []runtime.Variant{runtime.Empty(), runtime.Long(0x12345678), runtime.String("mixed"), runtime.Boolean(true)} {
		got, err := decoded["Values"].ArrayAt([]int64{int64(index - 1)})
		if err != nil { t.Fatal(err) }
		if equal, _ := got.Equal(want); !equal { t.Errorf("Values(%d) = %v, want %v", index-1, got, want) }
	}
}


type testPaddedANSIFileTextCodec struct{}

func (testPaddedANSIFileTextCodec) Encode(value string) ([]byte, error) {
	out := make([]byte, 0, len(value))
	for _, r := range value {
		switch {
		case r <= 0x7f:
			out = append(out, byte(r))
		case r == 'é':
			out = append(out, 0xe9)
		default:
			return nil, fmt.Errorf("unmapped rune %U", r)
		}
	}
	return out, nil
}

func (testPaddedANSIFileTextCodec) Decode(data []byte) (string, error) {
	var out strings.Builder
	for _, b := range data {
		switch {
		case b <= 0x7f:
			out.WriteByte(b)
		case b == 0xe9:
			out.WriteRune('é')
		default:
			return "", fmt.Errorf("invalid ANSI byte 0x%02x", b)
		}
	}
	return out.String(), nil
}

func TestVBAUDTLayoutHostCodecCoversFixedStringsAndStringArrays(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: 1, Upper: 2}}
	layout, err := NewVBAUDTLayout("Localized", []VBAUDTFieldLayout{
		{Name: "Title", Kind: runtime.StringKind, Offset: 0, Size: 5, Encoding: "ANSI"},
		{Name: "Labels", Kind: runtime.ArrayKind, Offset: 5, ElementKind: runtime.StringKind,
			ElementSize: 4, Encoding: "ANSI", ArrayBounds: bounds},
	})
	if err != nil {
		t.Fatal(err)
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []string{"café", "A"} {
		if err := array.SetArrayAt([]int64{int64(i + 1)}, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}
	codec := testPaddedANSIFileTextCodec{}
	values := map[string]runtime.Variant{"Title": runtime.String("café"), "Labels": array}
	encoded, err := layout.EncodeWithCodec(values, codec)
	if err != nil {
		t.Fatalf("EncodeWithCodec: %v", err)
	}
	if got, want := encoded[:5], []byte{'c', 'a', 'f', 0xe9, ' '}; !bytes.Equal(got, want) {
		t.Fatalf("fixed String bytes = %x, want %x", got, want)
	}
	if got, want := encoded[5:], []byte{'c', 'a', 'f', 0xe9, 'A', ' ', ' ', ' '}; !bytes.Equal(got, want) {
		t.Fatalf("String array bytes = %x, want %x", got, want)
	}
	decoded, err := layout.DecodeWithCodec(encoded, codec)
	if err != nil {
		t.Fatalf("DecodeWithCodec: %v", err)
	}
	if got, _ := decoded["Title"].Text(); got != "café " {
		t.Fatalf("decoded Title = %q, want %q", got, "café ")
	}
	gotArray := decoded["Labels"]
	for i, want := range []string{"café", "A   "} {
		got, getErr := gotArray.ArrayAt([]int64{int64(i + 1)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if text, _ := got.Text(); text != want {
			t.Errorf("Labels(%d) = %q, want %q", i+1, text, want)
		}
	}
	reencoded, err := layout.EncodeWithCodec(decoded, codec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reencoded, encoded) {
		t.Fatalf("codec round trip changed bytes: got %x, want %x", reencoded, encoded)
	}
}

func TestVBAUDTLayoutHostCodecRejectsUnmappableFixedString(t *testing.T) {
	layout, err := NewVBAUDTLayout("Localized", []VBAUDTFieldLayout{
		{Name: "Title", Kind: runtime.StringKind, Offset: 0, Size: 4, Encoding: "ANSI"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := layout.EncodeWithCodec(map[string]runtime.Variant{"Title": runtime.String("漢字")}, testPaddedANSIFileTextCodec{}); err == nil {
		t.Fatal("expected unmappable fixed String to be rejected")
	}
	if _, err := layout.DecodeWithCodec([]byte{'A', 0xff, ' ', ' '}, testPaddedANSIFileTextCodec{}); err == nil {
		t.Fatal("expected malformed fixed String bytes to be rejected")
	}
}


func TestVBAUDTASCIIFieldDoesNotSilentlyUseHostANSIOverride(t *testing.T) {
	layout, err := NewVBAUDTLayout("Invariant", []VBAUDTFieldLayout{
		{Name: "Text", Kind: runtime.StringKind, Offset: 0, Size: 4, Encoding: "ASCII"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := layout.EncodeWithCodec(map[string]runtime.Variant{"Text": runtime.String("café")}, VBAWindows1252FileTextCodec{}); err == nil {
		t.Fatal("ASCII field must not silently switch to the host ANSI code page")
	}
}


func TestVBAUDTStreamLayoutUsesHostCodecForStringsAndArrays(t *testing.T) {
	codec := VBAWindows1252FileTextCodec{}
	layout, err := NewVBAUDTStreamLayout("ANSIStream", []VBAUDTStreamField{
		{Name: "Fixed", Kind: runtime.StringKind, FixedStringSize: 5, Encoding: "ANSI"},
		{Name: "Variable", Kind: runtime.StringKind},
		{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind, ElementSize: 4, Encoding: "ANSI"},
		{Name: "FixedItems", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: []runtime.ArrayBound{{Lower: 1, Upper: 2}}, ElementKind: runtime.StringKind, ElementSize: 4, Encoding: "ANSI"},
	})
	if err != nil {
		t.Fatalf("NewVBAUDTStreamLayout: %v", err)
	}
	items, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := items.SetArrayAt([]int64{-1}, runtime.String("café")); err != nil {
		t.Fatal(err)
	}
	if err := items.SetArrayAt([]int64{0}, runtime.String("€")); err != nil {
		t.Fatal(err)
	}
	fixedItems, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	_ = fixedItems.SetArrayAt([]int64{1}, runtime.String("café"))
	_ = fixedItems.SetArrayAt([]int64{2}, runtime.String("€"))
	values := map[string]runtime.Variant{
		"Fixed": runtime.String("€"),
		"Variable": runtime.String("café"),
		"Items": items,
		"FixedItems": fixedItems,
	}
	encoded, err := layout.EncodeRandomWithCodec(values, codec)
	if err != nil {
		t.Fatalf("EncodeRandomWithCodec: %v", err)
	}
	decoded, consumed, err := layout.DecodeRandomWithCodec(encoded, codec)
	if err != nil {
		t.Fatalf("DecodeRandomWithCodec: %v", err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed %d bytes, want %d", consumed, len(encoded))
	}
	for field, want := range map[string]string{"Fixed": "€    ", "Variable": "café"} {
		value, getErr := decoded[field].Text()
		if getErr != nil || value != want {
			t.Errorf("%s = %q, %v; want %q", field, value, getErr, want)
		}
	}
	gotItems := decoded["Items"]
	for _, item := range []struct{ index int64; want string }{{-1, "café"}, {0, "€   "}} {
		value, getErr := gotItems.ArrayAt([]int64{item.index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if got, _ := value.Text(); got != item.want {
			t.Errorf("Items(%d) = %q, want %q", item.index, got, item.want)
		}
	}
	gotFixedItems := decoded["FixedItems"]
	for _, item := range []struct{ index int64; want string }{{1, "café"}, {2, "€   "}} {
		value, getErr := gotFixedItems.ArrayAt([]int64{item.index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if got, _ := value.Text(); got != item.want {
			t.Errorf("FixedItems(%d) = %q, want %q", item.index, got, item.want)
		}
	}

	binaryEncoded, err := layout.EncodeBinaryWithCodec(values, codec)
	if err != nil {
		t.Fatalf("EncodeBinaryWithCodec: %v", err)
	}
	binaryDecoded, binaryConsumed, err := layout.DecodeBinaryWithCodec(binaryEncoded, codec)
	if err != nil {
		t.Fatalf("DecodeBinaryWithCodec: %v", err)
	}
	if binaryConsumed != len(binaryEncoded) || binaryDecoded["Variable"].Kind() != runtime.StringKind {
		t.Fatalf("Binary UDT consumed %d/%d bytes or lost String member", binaryConsumed, len(binaryEncoded))
	}
	if !bytes.Equal(binaryEncoded, encoded) {
		t.Fatalf("Binary member bytes = %x, Random member bytes = %x; want identical UDT member grammar", binaryEncoded, encoded)
	}
}

func TestVBAUDTStreamLayoutPropagatesHostCodecIntoNestedUDT(t *testing.T) {
	codec := VBAWindows1252FileTextCodec{}
	child, err := NewVBAUDTStreamLayout("ANSIChild", []VBAUDTStreamField{
		{Name: "Name", Kind: runtime.StringKind, FixedStringSize: 4, Encoding: "ANSI"},
	})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := NewVBAUDTStreamLayout("ANSIParent", []VBAUDTStreamField{
		{Name: "Child", Kind: runtime.UserDefinedKind, Nested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}
	childValue := runtime.UserDefinedValue("ANSIChild", map[string]runtime.Variant{"Name": runtime.String("café")})
	encoded, err := parent.EncodeRandomWithCodec(map[string]runtime.Variant{"Child": childValue}, codec)
	if err != nil {
		t.Fatalf("EncodeRandomWithCodec: %v", err)
	}
	decoded, consumed, err := parent.DecodeRandomWithCodec(encoded, codec)
	if err != nil {
		t.Fatalf("DecodeRandomWithCodec: %v", err)
	}
	if consumed != len(encoded) {
		t.Fatalf("consumed %d bytes, want %d", consumed, len(encoded))
	}
	name, err := decoded["Child"].Field("Name")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := name.Text(); got != "café" {
		t.Fatalf("nested ANSI String = %q, want café", got)
	}
}


func TestVBAUDTStreamLayoutPropagatesHostCodecIntoNestedUDTArrays(t *testing.T) {
	codec := VBAWindows1252FileTextCodec{}
	child, err := NewVBAUDTStreamLayout("LocalizedPoint", []VBAUDTStreamField{
		{Name: "Label", Kind: runtime.StringKind, FixedStringSize: 4, Encoding: "ANSI"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, dynamic := range []bool{false, true} {
		name := "FixedChildren"
		field := VBAUDTStreamField{Name: name, Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: []runtime.ArrayBound{{Lower: -1, Upper: 0}}, ElementKind: runtime.UserDefinedKind, ElementNested: &child}
		if dynamic {
			name = "DynamicChildren"
			field = VBAUDTStreamField{Name: name, Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.UserDefinedKind, ElementNested: &child}
		}
		layout, layoutErr := NewVBAUDTStreamLayout("LocalizedCollection", []VBAUDTStreamField{field})
		if layoutErr != nil {
			t.Fatalf("%s layout: %v", name, layoutErr)
		}
		first := runtime.UserDefinedValue("LocalizedPoint", map[string]runtime.Variant{"Label": runtime.String("café")})
		second := runtime.UserDefinedValue("LocalizedPoint", map[string]runtime.Variant{"Label": runtime.String("€")})
		array, arrayErr := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, first)
		if arrayErr != nil {
			t.Fatal(arrayErr)
		}
		if err := array.SetArrayAt([]int64{0}, second); err != nil {
			t.Fatal(err)
		}
		encoded, encodeErr := layout.EncodeRandomWithCodec(map[string]runtime.Variant{name: array}, codec)
		if encodeErr != nil {
			t.Fatalf("%s encode: %v", name, encodeErr)
		}
		decoded, consumed, decodeErr := layout.DecodeRandomWithCodec(encoded, codec)
		if decodeErr != nil {
			t.Fatalf("%s decode: %v", name, decodeErr)
		}
		if consumed != len(encoded) {
			t.Fatalf("%s consumed %d bytes, want %d", name, consumed, len(encoded))
		}
		gotArray := decoded[name]
		for _, item := range []struct{ index int64; want string }{{-1, "café"}, {0, "€   "}} {
			gotValue, getErr := gotArray.ArrayAt([]int64{item.index})
			if getErr != nil {
				t.Fatal(getErr)
			}
			label, getErr := gotValue.Field("Label")
			if getErr != nil {
				t.Fatal(getErr)
			}
			if got, _ := label.Text(); got != item.want {
				t.Errorf("%s(%d).Label = %q, want %q", name, item.index, got, item.want)
			}
		}
	}
}


func TestVBAUDTDecodeIntoRejectsMalformedLaterFieldWithoutChangingDestination(t *testing.T) {
	layout, err := NewVBAUDTLayout("StableRecord", []VBAUDTFieldLayout{
		{Name: "ID", Kind: runtime.LongKind, Offset: 0},
		{Name: "Enabled", Kind: runtime.BooleanKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	destination := runtime.UserDefinedValue("StableRecord", map[string]runtime.Variant{
		"ID": runtime.Long(41), "Enabled": runtime.Boolean(true),
	})
	// The Long field is valid and differs from the destination, but the
	// following Boolean uses a non-canonical two-byte OLE Automation value.
	// Decoding must fail before any field is committed to the destination.
	data := []byte{0x2a, 0, 0, 0, 0x01, 0x00}
	if _, err := decodeVBAUDTInto(layout, destination, data); err == nil {
		t.Fatal("decodeVBAUDTInto accepted non-canonical Boolean payload")
	}
	id, err := destination.Field("ID")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := id.Int64(); got != 41 {
		t.Fatalf("destination ID after failed decode = %d, want unchanged 41", got)
	}
	enabled, err := destination.Field("Enabled")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := enabled.Bool(); !got {
		t.Fatal("destination Enabled changed after failed decode; want true")
	}
}


// TestVBAUDTStreamScalarFieldMalformedPayloadMatrix verifies malformed
// primitive UDT members are rejected consistently by Random and Binary codecs.
func TestVBAUDTStreamScalarFieldMalformedPayloadMatrix(t *testing.T) {
	tests := []struct {
		name   string
		field  VBAUDTStreamField
		data   []byte
	}{
		{
			name: "truncated Long after valid member",
			field: VBAUDTStreamField{Name: "Broken", Kind: runtime.LongKind},
			data: []byte{0x2a, 0, 0, 0, 0x01, 0x02},
		},
		{
			name: "noncanonical Boolean after valid member",
			field: VBAUDTStreamField{Name: "Broken", Kind: runtime.BooleanKind},
			data: []byte{0x2a, 0, 0, 0, 0x01, 0x00},
		},
		{
			name: "invalid ASCII fixed String after valid member",
			field: VBAUDTStreamField{Name: "Broken", Kind: runtime.StringKind, FixedStringSize: 2, Encoding: "ASCII"},
			data: []byte{0x2a, 0, 0, 0, 0xff, 'x'},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			layout, err := NewVBAUDTStreamLayout("MalformedScalarMembers", []VBAUDTStreamField{
				{Name: "Prefix", Kind: runtime.LongKind},
				test.field,
			})
			if err != nil { t.Fatal(err) }
			for _, mode := range []struct {
				name string
				decode func([]byte) (map[string]runtime.Variant, int, error)
			}{
				{name: "Random", decode: layout.DecodeRandom},
				{name: "Binary", decode: layout.DecodeBinary},
			} {
				t.Run(mode.name, func(t *testing.T) {
					decoded, consumed, decodeErr := mode.decode(test.data)
					if decodeErr == nil {
						t.Fatalf("decoder accepted malformed %s payload: %#v", test.name, decoded)
					}
					if consumed != 0 {
						t.Fatalf("decoder consumed %d bytes on failure, want 0", consumed)
					}
				})
			}
		})
	}
}

func TestVBAUDTStreamVariantScalarRejectsEveryTruncatedPrefix(t *testing.T) {
	decimal := mustVBAFileTestDecimal(t, "-123.45")
	values := []struct {
		name  string
		value runtime.Variant
	}{
		{"Empty", runtime.Empty()},
		{"Null", runtime.Null()},
		{"Integer", runtime.Integer(-1234)},
		{"Long", runtime.Long(-1234567)},
		{"Single", runtime.Single(1.25)},
		{"Double", runtime.Double(-9876.125)},
		{"Currency", runtime.Currency(-123456)},
		{"Date", runtime.Date(time.Date(2024, 3, 14, 15, 9, 26, 0, time.UTC))},
		{"String", runtime.String("vba\x00protocol")},
		{"Error", runtime.ErrorValue(-2146828283)},
		{"Boolean", runtime.Boolean(true)},
		{"Decimal", decimal},
		{"LongLong", runtime.LongLong(-1 << 40)},
	}
	layout, err := NewVBAUDTStreamLayout("VariantScalarRecord", []VBAUDTStreamField{{Name: "Value", Variant: true}})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range values {
		t.Run(test.name, func(t *testing.T) {
			encoded, encodeErr := layout.EncodeRandom(map[string]runtime.Variant{"Value": test.value})
			if encodeErr != nil {
				t.Fatalf("EncodeRandom: %v", encodeErr)
			}
			for cut := 0; cut < len(encoded); cut++ {
				decoded, consumed, decodeErr := layout.DecodeRandom(encoded[:cut])
				if decodeErr == nil {
					t.Errorf("DecodeRandom accepted truncated prefix %d/%d: %#v", cut, len(encoded), decoded)
				}
				if consumed != 0 {
					t.Errorf("DecodeRandom consumed %d bytes for truncated prefix %d/%d", consumed, cut, len(encoded))
				}
			}
		})
	}
}


func TestVBAUDTStreamFixedVariantArrayAllSubtypesRejectEveryTruncatedPrefix(t *testing.T) {
	values := []runtime.Variant{
		runtime.Empty(), runtime.Null(), runtime.Integer(-1234), runtime.Long(-1234567),
		runtime.Single(1.25), runtime.Double(-9876.125), runtime.Currency(-123456),
		runtime.Date(time.Date(2024, 3, 14, 15, 9, 26, 0, time.UTC)),
		runtime.String("variant\\x00array"), runtime.ErrorValue(-2146828283),
		runtime.Boolean(true), mustVBAFileTestDecimal(t, "-123.45"),
		runtime.LongLong(-1 << 40),
	}
	bounds := []runtime.ArrayBound{{Lower: -6, Upper: 6}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil { t.Fatal(err) }
	for i, value := range values {
		if err := array.SetArrayAt([]int64{int64(i - 6)}, value); err != nil {
			t.Fatalf("set element %d (%s): %v", i, value.Kind(), err)
		}
	}
	layout, err := NewVBAUDTStreamLayout("FixedVariantArrayTruncation", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds, ElementKind: runtime.EmptyKind},
	})
	if err != nil { t.Fatal(err) }
	for _, mode := range []struct {
		name string
		encode func(map[string]runtime.Variant) ([]byte, error)
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{"Random", layout.EncodeRandom, layout.DecodeRandom},
		{"Binary", layout.EncodeBinary, layout.DecodeBinary},
	} {
		t.Run(mode.name, func(t *testing.T) {
			encoded, encodeErr := mode.encode(map[string]runtime.Variant{"Values": array})
			if encodeErr != nil { t.Fatalf("encode: %v", encodeErr) }
			for cut := 0; cut < len(encoded); cut++ {
				decoded, consumed, decodeErr := mode.decode(encoded[:cut])
				if decodeErr == nil {
					t.Errorf("decoder accepted truncated prefix %d/%d: %#v", cut, len(encoded), decoded)
				}
				if consumed != 0 {
					t.Errorf("decoder consumed %d bytes for truncated prefix %d/%d", consumed, cut, len(encoded))
				}
			}
		})
	}
}


func TestVBAUDTStreamDynamicVariantArrayRejectsEveryTruncatedPrefix(t *testing.T) {
	values := []runtime.Variant{
		runtime.Empty(), runtime.Null(), runtime.Integer(-1234), runtime.Long(-1234567),
		runtime.Single(1.25), runtime.Double(-9876.125), runtime.Currency(-123456),
		runtime.Date(time.Date(2024, 3, 14, 15, 9, 26, 0, time.UTC)),
		runtime.String("dynamic\x00variant"), runtime.ErrorValue(-2146828283),
		runtime.Boolean(true), mustVBAFileTestDecimal(t, "-123.45"),
		runtime.LongLong(-1 << 40),
	}
	bounds := []runtime.ArrayBound{{Lower: -6, Upper: 6}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil { t.Fatal(err) }
	for i, value := range values {
		if err := array.SetArrayAt([]int64{int64(i - 6)}, value); err != nil {
			t.Fatalf("set element %d (%s): %v", i, value.Kind(), err)
		}
	}
	layout, err := NewVBAUDTStreamLayout("DynamicVariantArrayTruncation", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil { t.Fatal(err) }
	input := map[string]runtime.Variant{"Values": array, "Tail": runtime.Long(0x12345678)}
	for _, mode := range []struct {
		name string
		encode func(map[string]runtime.Variant) ([]byte, error)
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{"Random", layout.EncodeRandom, layout.DecodeRandom},
		{"Binary", layout.EncodeBinary, layout.DecodeBinary},
	} {
		t.Run(mode.name, func(t *testing.T) {
			encoded, encodeErr := mode.encode(input)
			if encodeErr != nil { t.Fatalf("encode: %v", encodeErr) }
			for cut := 0; cut < len(encoded); cut++ {
				decoded, consumed, decodeErr := mode.decode(encoded[:cut])
				if decodeErr == nil {
					t.Errorf("decoder accepted truncated prefix %d/%d: %#v", cut, len(encoded), decoded)
				}
				if consumed != 0 {
					t.Errorf("decoder consumed %d bytes for truncated prefix %d/%d", consumed, cut, len(encoded))
				}
			}
		})
	}
}


func TestVBAUDTStreamDynamicVariantArrayPreservesMultidimensionalOrder(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -2, Upper: -1}, {Lower: 3, Upper: 5}}
	values := []runtime.Variant{
		runtime.Long(11), runtime.String("row0-col1"), runtime.Boolean(true),
		runtime.Double(4.5), runtime.Integer(-7), runtime.ErrorValue(-2146828283),
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil { t.Fatal(err) }
	for i, value := range values {
		if err := array.SetElement(i, value); err != nil {
			t.Fatalf("SetElement(%d): %v", i, err)
		}
	}
	layout, err := NewVBAUDTStreamLayout("MultidimensionalVariantArray", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
		{Name: "Tail", Kind: runtime.IntegerKind},
	})
	if err != nil { t.Fatal(err) }
	fields := map[string]runtime.Variant{"Values": array, "Tail": runtime.Integer(321)}
	encoded, err := layout.EncodeRandom(fields)
	if err != nil { t.Fatalf("EncodeRandom: %v", err) }
	descriptor := []byte{
		2, 0,
		2, 0, 0, 0, 0xfe, 0xff, 0xff, 0xff,
		3, 0, 0, 0, 3, 0, 0, 0,
	}
	if !bytes.Equal(encoded[:len(descriptor)], descriptor) {
		t.Fatalf("dynamic Variant descriptor = %x, want %x", encoded[:len(descriptor)], descriptor)
	}
	binaryEncoded, err := layout.EncodeBinary(fields)
	if err != nil { t.Fatalf("EncodeBinary: %v", err) }
	if !bytes.Equal(binaryEncoded, encoded) {
		t.Fatalf("Binary stream = %x, Random stream = %x", binaryEncoded, encoded)
	}
	withSentinel := append(append([]byte(nil), encoded...), 0xfa, 0xfb)
	decoded, consumed, err := layout.DecodeRandom(withSentinel)
	if err != nil { t.Fatalf("DecodeRandom: %v", err) }
	if consumed != len(encoded) { t.Fatalf("consumed = %d, want %d", consumed, len(encoded)) }
	if !bytes.Equal(withSentinel[consumed:], []byte{0xfa, 0xfb}) {
		t.Fatalf("sentinel = %x, want fa fb", withSentinel[consumed:])
	}
	gotBounds, err := decoded["Values"].ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(gotBounds) != len(bounds) || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
		t.Fatalf("decoded bounds = %#v, want %#v", gotBounds, bounds)
	}
	for i, want := range values {
		indices := fixedArrayIndices(i, bounds)
		got, err := decoded["Values"].ArrayAt(indices)
		if err != nil { t.Fatalf("ArrayAt(%v): %v", indices, err) }
		equal, equalErr := got.Equal(want)
		if equalErr != nil || !equal {
			t.Errorf("Values%v = %v, want %v (equal=%v, err=%v)", indices, got, want, equal, equalErr)
		}
	}
	if equal, _ := decoded["Tail"].Equal(runtime.Integer(321)); !equal {
		t.Fatalf("Tail = %v, want Integer(321)", decoded["Tail"])
	}

	binaryWithSentinel := append(append([]byte(nil), binaryEncoded...), 0xfc, 0xfd)
	binaryDecoded, binaryConsumed, binaryErr := layout.DecodeBinary(binaryWithSentinel)
	if binaryErr != nil {
		t.Fatalf("DecodeBinary: %v", binaryErr)
	}
	if binaryConsumed != len(binaryEncoded) {
		t.Fatalf("Binary consumed = %d, want %d", binaryConsumed, len(binaryEncoded))
	}
	if !bytes.Equal(binaryWithSentinel[binaryConsumed:], []byte{0xfc, 0xfd}) {
		t.Fatalf("Binary sentinel = %x, want fc fd", binaryWithSentinel[binaryConsumed:])
	}
	binaryBounds, binaryBoundsErr := binaryDecoded["Values"].ArrayBounds()
	if binaryBoundsErr != nil || len(binaryBounds) != len(bounds) || binaryBounds[0] != bounds[0] || binaryBounds[1] != bounds[1] {
		t.Fatalf("Binary bounds = %#v, err = %v; want %#v", binaryBounds, binaryBoundsErr, bounds)
	}
	for i, want := range values {
		indices := fixedArrayIndices(i, bounds)
		got, getErr := binaryDecoded["Values"].ArrayAt(indices)
		if getErr != nil {
			t.Fatalf("Binary ArrayAt(%v): %v", indices, getErr)
		}
		equal, equalErr := got.Equal(want)
		if equalErr != nil || !equal {
			t.Errorf("Binary Values%v = %v, want %v (equal=%v, err=%v)", indices, got, want, equal, equalErr)
		}
	}
	if equal, _ := binaryDecoded["Tail"].Equal(runtime.Integer(321)); !equal {
		t.Fatalf("Binary Tail = %v, want Integer(321)", binaryDecoded["Tail"])
	}

	for _, mode := range []struct {
		name string
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{"Random", layout.DecodeRandom},
		{"Binary", layout.DecodeBinary},
	} {
		t.Run(mode.name+"Truncation", func(t *testing.T) {
			for cut := 0; cut < len(encoded); cut++ {
				_, consumed, decodeErr := mode.decode(encoded[:cut])
				if decodeErr == nil {
					t.Errorf("accepted truncated multidimensional stream prefix %d/%d", cut, len(encoded))
				}
				if consumed != 0 {
					t.Errorf("consumed %d bytes for truncated prefix %d/%d", consumed, cut, len(encoded))
				}
			}
		})
	}
}


// TestVBAUDTStreamScalarFieldNumericMalformedPayloadMatrix extends the
// malformed-member matrix to every fixed-width numeric storage kind. Decimal
// has additional reserved/scale/sign invariants beyond simple truncation.
func TestVBAUDTStreamScalarFieldNumericMalformedPayloadMatrix(t *testing.T) {
	tests := []struct {
		name  string
		field VBAUDTStreamField
		tail  []byte
	}{
		{name: "truncated Byte", field: VBAUDTStreamField{Name: "Broken", Kind: runtime.ByteKind}, tail: nil},
		{name: "truncated Integer", field: VBAUDTStreamField{Name: "Broken", Kind: runtime.IntegerKind}, tail: []byte{0x01}},
		{name: "truncated Single", field: VBAUDTStreamField{Name: "Broken", Kind: runtime.SingleKind}, tail: []byte{0x01, 0x02, 0x03}},
		{name: "truncated Double", field: VBAUDTStreamField{Name: "Broken", Kind: runtime.DoubleKind}, tail: []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07}},
		{name: "truncated Currency", field: VBAUDTStreamField{Name: "Broken", Kind: runtime.CurrencyKind}, tail: []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07}},
		{name: "truncated Date", field: VBAUDTStreamField{Name: "Broken", Kind: runtime.DateKind}, tail: []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07}},
		{name: "truncated LongLong", field: VBAUDTStreamField{Name: "Broken", Kind: runtime.LongLongKind}, tail: []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07}},
		{name: "truncated Decimal", field: VBAUDTStreamField{Name: "Broken", Kind: runtime.DecimalKind}, tail: make([]byte, 15)},
		{name: "Decimal reserved bytes", field: VBAUDTStreamField{Name: "Broken", Kind: runtime.DecimalKind}, tail: append([]byte{0x01}, make([]byte, 15)...)},
		{name: "Decimal scale above 28", field: VBAUDTStreamField{Name: "Broken", Kind: runtime.DecimalKind}, tail: append([]byte{0, 0, 29}, make([]byte, 13)...)},
		{name: "Decimal invalid sign", field: VBAUDTStreamField{Name: "Broken", Kind: runtime.DecimalKind}, tail: append([]byte{0, 0, 0, 1}, make([]byte, 12)...)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			layout, err := NewVBAUDTStreamLayout("MalformedNumericScalarMembers", []VBAUDTStreamField{
				{Name: "Prefix", Kind: runtime.LongKind},
				test.field,
			})
			if err != nil {
				t.Fatal(err)
			}
			data := append([]byte{0x2a, 0, 0, 0}, test.tail...)
			for _, mode := range []struct {
				name   string
				decode func([]byte) (map[string]runtime.Variant, int, error)
			}{
				{name: "Random", decode: layout.DecodeRandom},
				{name: "Binary", decode: layout.DecodeBinary},
			} {
				t.Run(mode.name, func(t *testing.T) {
					decoded, consumed, decodeErr := mode.decode(data)
					if decodeErr == nil {
						t.Fatalf("decoder accepted malformed %s payload: %#v", test.name, decoded)
					}
					if consumed != 0 {
						t.Fatalf("decoder consumed %d bytes on failure, want 0", consumed)
					}
				})
			}
		})
	}
}


// TestVBAUDTStreamScalarEnumRoundTripAndDeclarationIdentity exercises the
// sequential Random/Binary scalar Enum descriptor contract: storage remains
// Long, while declaration identity is restored on decode and enforced on encode.
func TestVBAUDTStreamScalarEnumRoundTripAndDeclarationIdentity(t *testing.T) {
	const enumName = "Priority"
	const enumID = "project:module:Priority"
	value, err := runtime.Long(3).WithEnumType(enumName, enumID)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := runtime.Long(3).WithEnumType("Status", "project:module:Status")
	if err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTStreamLayout("TaskRecord", []VBAUDTStreamField{
		{Name: "Level", Kind: runtime.LongKind, EnumName: enumName, EnumID: enumID},
		{Name: "Tail", Kind: runtime.IntegerKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct {
		name   string
		encode func(map[string]runtime.Variant) ([]byte, error)
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", encode: layout.EncodeRandom, decode: layout.DecodeRandom},
		{name: "Binary", encode: layout.EncodeBinary, decode: layout.DecodeBinary},
	} {
		t.Run(mode.name, func(t *testing.T) {
			input := map[string]runtime.Variant{"Level": value, "Tail": runtime.Integer(17)}
			encoded, encodeErr := mode.encode(input)
			if encodeErr != nil {
				t.Fatalf("encode matching Enum: %v", encodeErr)
			}
			decoded, consumed, decodeErr := mode.decode(encoded)
			if decodeErr != nil {
				t.Fatalf("decode matching Enum: %v", decodeErr)
			}
			if consumed != len(encoded) {
				t.Fatalf("consumed %d bytes, want %d", consumed, len(encoded))
			}
			gotName, gotID, tagged := decoded["Level"].EnumType()
			if !tagged || gotName != enumName || gotID != enumID {
				t.Fatalf("decoded Enum identity = %q (%q), tagged=%v", gotName, gotID, tagged)
			}
			if _, encodeErr := mode.encode(map[string]runtime.Variant{"Level": foreign, "Tail": runtime.Integer(17)}); encodeErr == nil {
				t.Fatal("encoder accepted a same-valued Long from a different Enum declaration")
			}
			if _, encodeErr := mode.encode(map[string]runtime.Variant{"Level": runtime.Long(3), "Tail": runtime.Integer(17)}); encodeErr == nil {
				t.Fatal("encoder accepted an untagged Long for an Enum member")
			}
		})
	}
}

func TestVBAUDTStreamRejectsMalformedScalarEnumMetadata(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    runtime.Kind
		enumName string
		enumID   string
	}{
		{name: "name only", kind: runtime.LongKind, enumName: "State"},
		{name: "identity only", kind: runtime.LongKind, enumID: "project:State"},
		{name: "Enum on Integer", kind: runtime.IntegerKind, enumName: "State", enumID: "project:State"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewVBAUDTStreamLayout("InvalidEnumMetadata", []VBAUDTStreamField{
				{Name: "Value", Kind: tc.kind, EnumName: tc.enumName, EnumID: tc.enumID},
			}); err == nil {
				t.Fatal("accepted malformed scalar Enum metadata")
			}
		})
	}
}


func TestVBAUDTStreamFixedEnumArrayRoundTripAndDeclarationIdentity(t *testing.T) {
	const enumName = "Priority"
	const enumID = "project:module:Priority"
	value, err := runtime.Long(2).WithEnumType(enumName, enumID)
	if err != nil { t.Fatal(err) }
	foreign, err := runtime.Long(2).WithEnumType("Status", "project:module:Status")
	if err != nil { t.Fatal(err) }
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 3}}
	layout, err := NewVBAUDTStreamLayout("PriorityMatrix", []VBAUDTStreamField{
		{Name: "Priorities", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds,
			ElementKind: runtime.LongKind, ElementEnumName: enumName, ElementEnumID: enumID},
	})
	if err != nil { t.Fatal(err) }
	array, err := runtime.ArrayWithBounds(bounds, value)
	if err != nil { t.Fatal(err) }
	for _, indices := range [][]int64{{-1, 2}, {-1, 3}, {0, 2}, {0, 3}} {
		if err := array.SetArrayAt(indices, value); err != nil { t.Fatal(err) }
	}
	for _, mode := range []struct {
		name string
		encode func(map[string]runtime.Variant) ([]byte, error)
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", encode: layout.EncodeRandom, decode: layout.DecodeRandom},
		{name: "Binary", encode: layout.EncodeBinary, decode: layout.DecodeBinary},
	} {
		t.Run(mode.name, func(t *testing.T) {
			encoded, encodeErr := mode.encode(map[string]runtime.Variant{"Priorities": array})
			if encodeErr != nil { t.Fatalf("encode Enum array: %v", encodeErr) }
			decoded, consumed, decodeErr := mode.decode(encoded)
			if decodeErr != nil { t.Fatalf("decode Enum array: %v", decodeErr) }
			if consumed != len(encoded) { t.Fatalf("consumed %d bytes, want %d", consumed, len(encoded)) }
			got := decoded["Priorities"]
			gotBounds, boundsErr := got.ArrayBounds()
			if boundsErr != nil { t.Fatal(boundsErr) }
			if len(gotBounds) != len(bounds) || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
				t.Fatalf("decoded bounds = %#v, want %#v", gotBounds, bounds)
			}
			for _, indices := range [][]int64{{-1, 2}, {-1, 3}, {0, 2}, {0, 3}} {
				element, elementErr := got.ArrayAt(indices)
				if elementErr != nil { t.Fatal(elementErr) }
				name, id, tagged := element.EnumType()
				if !tagged || name != enumName || id != enumID {
					t.Fatalf("element %v Enum identity = %q (%q), tagged=%v", indices, name, id, tagged)
				}
			}
			if err := got.SetArrayAt([]int64{-1, 2}, foreign); err == nil {
				t.Fatal("decoded dynamic Enum array accepted a foreign Enum declaration")
			}
			if err := got.SetArrayAt([]int64{-1, 2}, value); err != nil {
				t.Fatalf("decoded dynamic Enum array rejected its declared Enum: %v", err)
			}
		})
	}
}

func TestVBAUDTStreamRejectsMalformedFixedArrayEnumMetadata(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind runtime.Kind
		enumName string
		enumID string
	}{
		{name: "name only", kind: runtime.LongKind, enumName: "State"},
		{name: "identity only", kind: runtime.LongKind, enumID: "project:State"},
		{name: "non Long element", kind: runtime.IntegerKind, enumName: "State", enumID: "project:State"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewVBAUDTStreamLayout("InvalidFixedEnumArray", []VBAUDTStreamField{
				{Name: "Values", Kind: runtime.ArrayKind, FixedArray: true,
					ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
					ElementKind: tc.kind, ElementEnumName: tc.enumName, ElementEnumID: tc.enumID},
			})
			if err == nil { t.Fatal("accepted malformed fixed-array Enum metadata") }
		})
	}
}


func TestVBAUDTStreamRejectsEnumElementMetadataOutsideLongArrays(t *testing.T) {
	for _, tc := range []struct {
		name string
		field VBAUDTStreamField
	}{
		{name: "dynamic non-Long array", field: VBAUDTStreamField{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.IntegerKind, ElementEnumName: "State", ElementEnumID: "project:State"}},
		{name: "scalar Long", field: VBAUDTStreamField{Name: "Value", Kind: runtime.LongKind, ElementEnumName: "State", ElementEnumID: "project:State"}},
		{name: "Variant", field: VBAUDTStreamField{Name: "Value", Variant: true, ElementEnumName: "State", ElementEnumID: "project:State"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewVBAUDTStreamLayout("MisplacedEnumElementMetadata", []VBAUDTStreamField{tc.field}); err == nil {
				t.Fatal("accepted Enum element metadata outside a Long array")
			}
		})
	}
}


func TestVBAUDTStreamDynamicEnumArrayRoundTripAndDeclarationIdentity(t *testing.T) {
	const enumName = "Priority"
	const enumID = "project:module:Priority"
	value, err := runtime.Long(4).WithEnumType(enumName, enumID)
	if err != nil { t.Fatal(err) }
	foreign, err := runtime.Long(4).WithEnumType("Status", "project:module:Status")
	if err != nil { t.Fatal(err) }
	bounds := []runtime.ArrayBound{{Lower: -2, Upper: 0}, {Lower: 3, Upper: 4}}
	layout, err := NewVBAUDTStreamLayout("DynamicPriorityMatrix", []VBAUDTStreamField{
		{Name: "Priorities", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.LongKind,
			ElementEnumName: enumName, ElementEnumID: enumID},
	})
	if err != nil { t.Fatal(err) }
	array, err := runtime.ArrayWithBounds(bounds, value)
	if err != nil { t.Fatal(err) }
	for _, indices := range [][]int64{{-2, 3}, {-2, 4}, {-1, 3}, {-1, 4}, {0, 3}, {0, 4}} {
		if err := array.SetArrayAt(indices, value); err != nil { t.Fatal(err) }
	}
	for _, mode := range []struct {
		name string
		encode func(map[string]runtime.Variant) ([]byte, error)
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", encode: layout.EncodeRandom, decode: layout.DecodeRandom},
		{name: "Binary", encode: layout.EncodeBinary, decode: layout.DecodeBinary},
	} {
		t.Run(mode.name, func(t *testing.T) {
			encoded, encodeErr := mode.encode(map[string]runtime.Variant{"Priorities": array})
			if encodeErr != nil { t.Fatalf("encode dynamic Enum array: %v", encodeErr) }
			decoded, consumed, decodeErr := mode.decode(encoded)
			if decodeErr != nil { t.Fatalf("decode dynamic Enum array: %v", decodeErr) }
			if consumed != len(encoded) { t.Fatalf("consumed %d bytes, want %d", consumed, len(encoded)) }
			got := decoded["Priorities"]
			gotBounds, boundsErr := got.ArrayBounds()
			if boundsErr != nil { t.Fatal(boundsErr) }
			if len(gotBounds) != len(bounds) || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
				t.Fatalf("decoded bounds = %#v, want %#v", gotBounds, bounds)
			}
			for _, indices := range [][]int64{{-2, 3}, {-2, 4}, {-1, 3}, {-1, 4}, {0, 3}, {0, 4}} {
				element, elementErr := got.ArrayAt(indices)
				if elementErr != nil { t.Fatal(elementErr) }
				name, id, tagged := element.EnumType()
				if !tagged || name != enumName || id != enumID {
					t.Fatalf("element %v Enum identity = %q (%q), tagged=%v", indices, name, id, tagged)
				}
			}
			if err := got.SetArrayAt([]int64{-2, 3}, foreign); err == nil {
				t.Fatal("decoded dynamic Enum array accepted a foreign Enum declaration")
			}
			if err := got.SetArrayAt([]int64{-2, 3}, value); err != nil {
				t.Fatalf("decoded dynamic Enum array rejected its declared Enum: %v", err)
			}
			if _, encodeErr := mode.encode(map[string]runtime.Variant{"Priorities": mustVBAUDTTestArray(t, bounds, foreign)}); encodeErr == nil {
				t.Fatal("encoder accepted a dynamic array containing a foreign Enum declaration")
			}
		})
	}
}

func mustVBAUDTTestArray(t *testing.T, bounds []runtime.ArrayBound, value runtime.Variant) runtime.Variant {
	t.Helper()
	array, err := runtime.ArrayWithBounds(bounds, value)
	if err != nil { t.Fatal(err) }
	return array
}


func TestVBAUDTStreamVariantArraysEncodeEnumValuesAsLongSubtypes(t *testing.T) {
	const enumName = "Priority"
	const enumID = "project:module:Priority"
	enumValue, err := runtime.Long(7).WithEnumType(enumName, enumID)
	if err != nil { t.Fatal(err) }
	fixedBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	dynamicBounds := []runtime.ArrayBound{{Lower: 2, Upper: 3}, {Lower: -2, Upper: -2}}
	newValues := func(bounds []runtime.ArrayBound) runtime.Variant {
		t.Helper()
		array, arrayErr := runtime.ArrayWithBounds(bounds, runtime.Empty())
		if arrayErr != nil { t.Fatal(arrayErr) }
		indices := make([][]int64, 0, 2)
		if len(bounds) == 1 {
			indices = append(indices, []int64{-1}, []int64{0})
		} else {
			indices = append(indices, []int64{2, -2}, []int64{3, -2})
		}
		for i, index := range indices {
			value := enumValue
			if i == 1 { value = runtime.Long(9) }
			if setErr := array.SetArrayAt(index, value); setErr != nil { t.Fatal(setErr) }
		}
		return array
	}
	tests := []struct {
		name string
		field VBAUDTStreamField
		bounds []runtime.ArrayBound
	}{
		{name: "fixed", field: VBAUDTStreamField{Name: "Values", Kind: runtime.ArrayKind, FixedArray: true, ElementKind: runtime.EmptyKind, ArrayBounds: fixedBounds}, bounds: fixedBounds},
		{name: "dynamic", field: VBAUDTStreamField{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind}, bounds: dynamicBounds},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			layout, layoutErr := NewVBAUDTStreamLayout("VariantEnumArray", []VBAUDTStreamField{tc.field})
			if layoutErr != nil { t.Fatal(layoutErr) }
			input := map[string]runtime.Variant{"Values": newValues(tc.bounds)}
			for _, mode := range []struct {
				name string
				encode func(map[string]runtime.Variant) ([]byte, error)
				decode func([]byte) (map[string]runtime.Variant, int, error)
			}{
				{name: "Random", encode: layout.EncodeRandom, decode: layout.DecodeRandom},
				{name: "Binary", encode: layout.EncodeBinary, decode: layout.DecodeBinary},
			} {
				t.Run(mode.name, func(t *testing.T) {
					encoded, encodeErr := mode.encode(input)
					if encodeErr != nil { t.Fatalf("encode: %v", encodeErr) }
					descriptorOffset := 0
					if tc.field.DynamicArray { descriptorOffset = 2 + 8*len(tc.bounds) }
					if len(encoded) < descriptorOffset+2 || binary.LittleEndian.Uint16(encoded[descriptorOffset:descriptorOffset+2]) != 0x0003 {
						t.Fatalf("first Variant subtype descriptor = %x, want Long descriptor 0300 (payload %x)", encoded[descriptorOffset:descriptorOffset+2], encoded)
					}
					decoded, consumed, decodeErr := mode.decode(encoded)
					if decodeErr != nil { t.Fatalf("decode: %v", decodeErr) }
					if consumed != len(encoded) { t.Fatalf("consumed %d, want %d", consumed, len(encoded)) }
					gotBounds, boundsErr := decoded["Values"].ArrayBounds()
					if boundsErr != nil { t.Fatal(boundsErr) }
					if len(gotBounds) != len(tc.bounds) { t.Fatalf("rank = %d, want %d", len(gotBounds), len(tc.bounds)) }
					for i := range tc.bounds { if gotBounds[i] != tc.bounds[i] { t.Fatalf("bound %d = %#v, want %#v", i, gotBounds[i], tc.bounds[i]) } }
					firstIndex := []int64{-1}
					if tc.field.DynamicArray { firstIndex = []int64{2, -2} }
					got, getErr := decoded["Values"].ArrayAt(firstIndex)
					if getErr != nil { t.Fatal(getErr) }
					if got.Kind() != runtime.LongKind { t.Fatalf("decoded Enum value kind = %s, want Long", got.Kind()) }
					if name, id, tagged := got.EnumType(); tagged || name != "" || id != "" {
						t.Fatalf("Variant Long unexpectedly retained static Enum identity %q (%q), tagged=%v", name, id, tagged)
					}
					if numeric, numericErr := got.Int64(); numericErr != nil || numeric != 7 {
						t.Fatalf("decoded Enum numeric value = %d, err=%v; want 7", numeric, numericErr)
					}
				})
			}
		})
	}
}

func TestVBAUDTStreamRejectsEnumElementMetadataOnVariantArrays(t *testing.T) {
	for _, field := range []VBAUDTStreamField{
		{Name: "Fixed", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}, ElementKind: runtime.EmptyKind, ElementEnumName: "Priority", ElementEnumID: "project:Priority"},
		{Name: "Dynamic", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind, ElementEnumName: "Priority", ElementEnumID: "project:Priority"},
	} {
		if _, err := NewVBAUDTStreamLayout("InvalidVariantEnumArray", []VBAUDTStreamField{field}); err == nil {
			t.Errorf("%s Variant array accepted static Enum element metadata", field.Name)
		}
	}
}


func TestVBAUDTStreamVariantArrayRejectsInvalidDescriptorMatrixAtomically(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	layouts := []struct {
		name string
		layout VBAUDTStreamLayout
		prefix []byte
	}{
		{
			name: "fixed",
			layout: mustVBAUDTStreamLayoutForTest(t, "FixedVariantDescriptorMatrix", []VBAUDTStreamField{
				{Name: "Values", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds, ElementKind: runtime.EmptyKind},
				{Name: "Tail", Kind: runtime.LongKind},
			}),
		},
		{
			name: "dynamic",
			layout: mustVBAUDTStreamLayoutForTest(t, "DynamicVariantDescriptorMatrix", []VBAUDTStreamField{
				{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
				{Name: "Tail", Kind: runtime.LongKind},
			}),
			prefix: []byte{1, 0, 1, 0, 0, 0, 0, 0, 0, 0},
		},
	}
	invalidDescriptors := []struct {
		name string
		bytes []byte
	}{
		{name: "unassigned 09", bytes: []byte{0x09, 0x00}},
		{name: "unassigned 0a", bytes: []byte{0x0a, 0x00}},
		{name: "unassigned 0f", bytes: []byte{0x0f, 0x00}},
		{name: "unassigned 12", bytes: []byte{0x12, 0x00}},
		{name: "unassigned 13", bytes: []byte{0x13, 0x00}},
		{name: "unassigned 15", bytes: []byte{0x15, 0x00}},
		{name: "unassigned 1f", bytes: []byte{0x1f, 0x00}},
		{name: "unassigned 21", bytes: []byte{0x21, 0x00}},
		{name: "nonzero high byte", bytes: []byte{0x03, 0x01}},
		{name: "reversed bytes", bytes: []byte{0x00, 0x03}},
		{name: "unknown large value", bytes: []byte{0xff, 0x7f}},
	}
	for _, layoutCase := range layouts {
		t.Run(layoutCase.name, func(t *testing.T) {
			for _, descriptor := range invalidDescriptors {
				t.Run(descriptor.name, func(t *testing.T) {
					payload := append(append([]byte(nil), layoutCase.prefix...), descriptor.bytes...)
					payload = append(payload, 0x78, 0x56, 0x34, 0x12)
					for _, mode := range []struct {
						name string
						decode func([]byte) (map[string]runtime.Variant, int, error)
					}{
						{name: "Random", decode: layoutCase.layout.DecodeRandom},
						{name: "Binary", decode: layoutCase.layout.DecodeBinary},
					} {
						t.Run(mode.name, func(t *testing.T) {
							values, consumed, err := mode.decode(payload)
							if err == nil { t.Fatal("accepted invalid Variant descriptor") }
							if consumed != 0 { t.Fatalf("consumed %d bytes on failure, want 0", consumed) }
							if values != nil { t.Fatalf("returned partial values on failure: %#v", values) }
						})
					}
				})
			}
		})
	}
}

func mustVBAUDTStreamLayoutForTest(t *testing.T, name string, fields []VBAUDTStreamField) VBAUDTStreamLayout {
	t.Helper()
	layout, err := NewVBAUDTStreamLayout(name, fields)
	if err != nil { t.Fatalf("NewVBAUDTStreamLayout(%s): %v", name, err) }
	return layout
}


func TestVBAUDTStreamVariantArraysRejectMalformedRecognizedPayloadsAtomically(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	malformed := []struct {
		name string
		wire []byte
	}{
		{name: "Integer truncated", wire: []byte{0x02, 0x00, 0x01}},
		{name: "Long truncated", wire: []byte{0x03, 0x00, 1, 2, 3}},
		{name: "Single truncated", wire: []byte{0x04, 0x00, 1, 2, 3}},
		{name: "Double truncated", wire: []byte{0x05, 0x00, 1, 2, 3, 4, 5, 6, 7}},
		{name: "Currency truncated", wire: []byte{0x06, 0x00, 1, 2, 3, 4, 5, 6, 7}},
		{name: "Date invalid", wire: []byte{0x07, 0x00, 0, 0, 0, 0, 0, 0, 0xf8, 0x7f}},
		{name: "Random String missing payload", wire: []byte{0x08, 0x00, 0x02, 0x00, 'a'}},
		{name: "Error truncated", wire: []byte{0x10, 0x00, 0x01}},
		{name: "Boolean noncanonical", wire: []byte{0x11, 0x00, 0x01, 0x00}},
		{name: "Decimal invalid scale", wire: []byte{0x14, 0x00, 0x1d, 0x00, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{name: "LongLong truncated", wire: []byte{0x20, 0x00, 1, 2, 3, 4, 5, 6, 7}},
	}
	layouts := []struct {
		name string
		layout VBAUDTStreamLayout
		prefix []byte
	}{
		{
			name: "fixed",
			layout: mustVBAUDTStreamLayoutForTest(t, "FixedVariantMalformedPayload", []VBAUDTStreamField{
				{Name: "Values", Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds, ElementKind: runtime.EmptyKind},
				{Name: "Tail", Kind: runtime.LongKind},
			}),
		},
		{
			name: "dynamic",
			layout: mustVBAUDTStreamLayoutForTest(t, "DynamicVariantMalformedPayload", []VBAUDTStreamField{
				{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
				{Name: "Tail", Kind: runtime.LongKind},
			}),
			prefix: []byte{1, 0, 1, 0, 0, 0, 0, 0, 0, 0},
		},
	}
	for _, layoutCase := range layouts {
		t.Run(layoutCase.name, func(t *testing.T) {
			for _, test := range malformed {
				t.Run(test.name, func(t *testing.T) {
					payload := append(append([]byte(nil), layoutCase.prefix...), test.wire...)
					payload = append(payload, 0x78, 0x56, 0x34, 0x12)
					for _, mode := range []struct {
						name string
						decode func([]byte) (map[string]runtime.Variant, int, error)
					}{
						{name: "Random", decode: layoutCase.layout.DecodeRandom},
						{name: "Binary", decode: layoutCase.layout.DecodeBinary},
					} {
						t.Run(mode.name, func(t *testing.T) {
							values, consumed, err := mode.decode(payload)
							if err == nil { t.Fatal("accepted malformed recognized Variant payload") }
							if consumed != 0 { t.Fatalf("consumed %d bytes on failure, want 0", consumed) }
							if values != nil { t.Fatalf("returned partial field map on failure: %#v", values) }
						})
					}
				})
			}
		})
	}
}


func TestVBAUDTStreamDynamicScalarArrayDescriptorBoundaryMatrix(t *testing.T) {
	layout := mustVBAUDTStreamLayoutForTest(t, "DynamicLongDescriptorBoundary", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.LongKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	makeDescriptor := func(bounds ...runtime.ArrayBound) []byte {
		data := make([]byte, 2+8*len(bounds))
		binary.LittleEndian.PutUint16(data[:2], uint16(len(bounds)))
		for i, bound := range bounds {
			offset := 2 + i*8
			count := uint32(bound.Upper-bound.Lower) + 1
			binary.LittleEndian.PutUint32(data[offset:offset+4], count)
			binary.LittleEndian.PutUint32(data[offset+4:offset+8], uint32(int32(bound.Lower)))
		}
		return data
	}
	invalid := []struct {
		name string
		data []byte
	}{
		{name: "missing rank", data: nil},
		{name: "zero rank", data: []byte{0, 0}},
		{name: "rank above 60", data: []byte{61, 0}},
		{name: "truncated dimension header", data: []byte{1, 0, 1, 0, 0, 0}},
		{name: "zero dimension size", data: makeDescriptor(runtime.ArrayBound{Lower: 0, Upper: -1})},
		{name: "upper bound overflows VBA Long", data: makeDescriptor(runtime.ArrayBound{Lower: math.MaxInt32, Upper: math.MaxInt32 + 1})},
		{name: "maximum legal dimension size exceeds available payload", data: func() []byte {
			data := make([]byte, 10)
			binary.LittleEndian.PutUint16(data[:2], 1)
			binary.LittleEndian.PutUint32(data[2:6], math.MaxUint32)
			binary.LittleEndian.PutUint32(data[6:10], uint32(1 << 31))
			return data
		}()},
		{name: "dimension product overflows uint64", data: func() []byte {
			data := make([]byte, 2+8*3)
			binary.LittleEndian.PutUint16(data[:2], 3)
			for i := 0; i < 3; i++ {
				offset := 2 + i*8
				binary.LittleEndian.PutUint32(data[offset:offset+4], math.MaxUint32)
				binary.LittleEndian.PutUint32(data[offset+4:offset+8], uint32(1 << 31))
			}
			return data
		}()},
	}
	modes := []struct {
		name string
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", decode: layout.DecodeRandom},
		{name: "Binary", decode: layout.DecodeBinary},
	}
	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			for _, mode := range modes {
				t.Run(mode.name, func(t *testing.T) {
					values, consumed, err := mode.decode(test.data)
					if err == nil { t.Fatal("accepted malformed dynamic-array descriptor") }
					if consumed != 0 { t.Fatalf("consumed %d bytes on failure, want 0", consumed) }
					if values != nil { t.Fatalf("returned partial field map on failure: %#v", values) }
				})
			}
		})
	}

	for _, lower := range []int64{math.MinInt32, math.MaxInt32} {
		t.Run(fmt.Sprintf("valid endpoint lower=%d", lower), func(t *testing.T) {
			bounds := []runtime.ArrayBound{{Lower: lower, Upper: lower}}
			wire := makeDescriptor(bounds...)
			wire = append(wire, 0x78, 0x56, 0x34, 0x12, 0xef, 0xcd, 0xab, 0x90)
			for _, mode := range modes {
				t.Run(mode.name, func(t *testing.T) {
					values, consumed, err := mode.decode(wire)
					if err != nil { t.Fatalf("decode valid endpoint: %v", err) }
					if consumed != len(wire) { t.Fatalf("consumed %d bytes, want %d", consumed, len(wire)) }
					gotBounds, boundsErr := values["Values"].ArrayBounds()
					if boundsErr != nil || len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
						t.Fatalf("decoded bounds = %#v, err=%v; want %#v", gotBounds, boundsErr, bounds)
					}
					if got, valueErr := values["Tail"].Int64(); valueErr != nil || got != -1867788817 {
						t.Fatalf("Tail = %d, err=%v; want signed 0x90abcdef", got, valueErr)
					}
				})
			}
		})
	}
}


func TestVBAUDTStreamDynamicStringArrayRejectsExtendedAndTruncatedLengthsAtomically(t *testing.T) {
	layout := mustVBAUDTStreamLayoutForTest(t, "DynamicStringLengthFailures", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	arrayDescriptor := []byte{1, 0, 1, 0, 0, 0, 0, 0, 0, 0}
	tests := []struct {
		name string
		stringPayload []byte
	}{
		{name: "extended length sentinel", stringPayload: []byte{0xff, 0xff}},
		{name: "declared payload truncated", stringPayload: []byte{3, 0, 'a', 'b'}},
		{name: "maximum supported length truncated", stringPayload: []byte{0xf6, 0xff, 'x'}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload := append(append([]byte(nil), arrayDescriptor...), test.stringPayload...)
			payload = append(payload, 0x78, 0x56, 0x34, 0x12)
			for _, mode := range []struct {
				name string
				decode func([]byte) (map[string]runtime.Variant, int, error)
			}{
				{name: "Random", decode: layout.DecodeRandom},
				{name: "Binary", decode: layout.DecodeBinary},
			} {
				t.Run(mode.name, func(t *testing.T) {
					values, consumed, err := mode.decode(payload)
					if err == nil { t.Fatal("accepted unsupported or truncated dynamic String payload") }
					if consumed != 0 { t.Fatalf("consumed %d bytes on failure, want 0", consumed) }
					if values != nil { t.Fatalf("returned partial field map on failure: %#v", values) }
				})
			}
		})
	}
}


func TestVBAUDTStreamDynamicStringArrayHostCodecErrorsAreAtomic(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("DynamicANSIStrings", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind, Encoding: "ANSI"},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: -1}}
	values, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := values.SetArrayAt([]int64{-1}, runtime.String("漢字")); err != nil {
		t.Fatal(err)
	}
	if _, err := layout.EncodeRandomWithCodec(map[string]runtime.Variant{
		"Values": values, "Tail": runtime.Long(0x12345678),
	}, VBAWindows1252FileTextCodec{}); err == nil {
		t.Fatal("expected unmappable dynamic String array element to fail encoding")
	}

	if err := values.SetArrayAt([]int64{-1}, runtime.String("A")); err != nil {
		t.Fatal(err)
	}
	input := map[string]runtime.Variant{"Values": values, "Tail": runtime.Long(0x12345678)}
	encoded, err := layout.EncodeRandomWithCodec(input, testPaddedANSIFileTextCodec{})
	if err != nil {
		t.Fatalf("encode valid dynamic String array: %v", err)
	}
	// One-dimensional array descriptor (10 bytes), 16-bit String length,
	// then one ANSI byte. Corrupt only that byte; the following Tail remains.
	if len(encoded) < 13 {
		t.Fatalf("encoded payload unexpectedly short: %x", encoded)
	}
	malformed := append([]byte(nil), encoded...)
	malformed[12] = 0xff
	for _, mode := range []struct {
		name string
		decode func([]byte, VBAFileTextCodec) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", decode: layout.DecodeRandomWithCodec},
		{name: "Binary", decode: layout.DecodeBinaryWithCodec},
	} {
		t.Run(mode.name, func(t *testing.T) {
			decoded, consumed, decodeErr := mode.decode(malformed, testPaddedANSIFileTextCodec{})
			if decodeErr == nil {
				t.Fatal("accepted invalid ANSI byte in dynamic String array")
			}
			if consumed != 0 {
				t.Fatalf("consumed %d bytes on codec failure, want 0", consumed)
			}
			if decoded != nil {
				t.Fatalf("returned partial field map on codec failure: %#v", decoded)
			}
		})
	}
}


func TestVBAUDTStreamDynamicVariableStringArrayHostCodecRoundTrip(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("DynamicANSIStringsRoundTrip", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind, Encoding: "ANSI"},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatalf("construct variable-width ANSI String array layout: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	values, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	for index, value := range []string{"café", "A"} {
		if err := values.SetArrayAt([]int64{int64(index - 1)}, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}
	input := map[string]runtime.Variant{"Values": values, "Tail": runtime.Long(0x12345678)}
	codec := testPaddedANSIFileTextCodec{}
	randomBytes, err := layout.EncodeRandomWithCodec(input, codec)
	if err != nil {
		t.Fatalf("encode variable-width ANSI String array: %v", err)
	}
	// rank + dimension descriptor, then two variable String descriptors and
	// payloads ("café" is four bytes in the test ANSI codec), then the Long.
	wantPrefix := []byte{1, 0, 2, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 4, 0, 'c', 'a', 'f', 0xe9, 1, 0, 'A'}
	if len(randomBytes) != len(wantPrefix)+4 || !bytes.Equal(randomBytes[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("Random bytes = %x, want prefix %x and four-byte Long tail", randomBytes, wantPrefix)
	}
	decoded, consumed, err := layout.DecodeRandomWithCodec(randomBytes, codec)
	if err != nil {
		t.Fatalf("decode variable-width ANSI String array: %v", err)
	}
	if consumed != len(randomBytes) {
		t.Fatalf("Random consumed %d bytes, want %d", consumed, len(randomBytes))
	}
	for index, want := range []string{"café", "A"} {
		got, getErr := decoded["Values"].ArrayAt([]int64{int64(index - 1)})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if text, textErr := got.Text(); textErr != nil || text != want {
			t.Errorf("Values(%d) = %q, err=%v; want %q", index-1, text, textErr, want)
		}
	}
	if equal, _ := decoded["Tail"].Equal(runtime.Long(0x12345678)); !equal {
		t.Fatalf("Random Tail = %v, want 0x12345678", decoded["Tail"])
	}

	// Also exercise the production Windows-1252 codec rather than relying
	// only on the deliberately small test codec above.
	windows1252 := VBAWindows1252FileTextCodec{}
	windowsBytes, err := layout.EncodeRandomWithCodec(input, windows1252)
	if err != nil {
		t.Fatalf("encode variable-width ANSI String array with Windows-1252: %v", err)
	}
	if got, want := windowsBytes[12:16], []byte{'c', 'a', 'f', 0xe9}; !bytes.Equal(got, want) {
		t.Fatalf("Windows-1252 String payload = %x, want %x", got, want)
	}
	windowsDecoded, windowsConsumed, err := layout.DecodeRandomWithCodec(windowsBytes, windows1252)
	if err != nil {
		t.Fatalf("decode variable-width ANSI String array with Windows-1252: %v", err)
	}
	if windowsConsumed != len(windowsBytes) {
		t.Fatalf("Windows-1252 consumed %d bytes, want %d", windowsConsumed, len(windowsBytes))
	}
	windowsFirst, err := windowsDecoded["Values"].ArrayAt([]int64{-1})
	if err != nil {
		t.Fatal(err)
	}
	if got, textErr := windowsFirst.Text(); textErr != nil || got != "café" {
		t.Fatalf("Windows-1252 decoded first element = %q, err=%v; want café", got, textErr)
	}

	binaryBytes, err := layout.EncodeBinaryWithCodec(input, codec)
	if err != nil {
		t.Fatalf("encode Binary variable-width ANSI String array: %v", err)
	}
	if !bytes.Equal(binaryBytes, randomBytes) {
		t.Fatalf("Binary bytes = %x, Random bytes = %x", binaryBytes, randomBytes)
	}
	binaryDecoded, binaryConsumed, err := layout.DecodeBinaryWithCodec(binaryBytes, codec)
	if err != nil {
		t.Fatalf("decode Binary variable-width ANSI String array: %v", err)
	}
	if binaryConsumed != len(binaryBytes) {
		t.Fatalf("Binary consumed %d bytes, want %d", binaryConsumed, len(binaryBytes))
	}
	if equal, _ := binaryDecoded["Tail"].Equal(runtime.Long(0x12345678)); !equal {
		t.Fatalf("Binary Tail = %v, want 0x12345678", binaryDecoded["Tail"])
	}
}


func TestVBAUDTStreamNestedVariantArrayBinaryParityAndTruncation(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("NestedVariantPayload", []VBAUDTStreamField{
		{Name: "Tag", Kind: runtime.ByteKind},
		{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := NewVBAUDTStreamLayout("NestedVariantEnvelope", []VBAUDTStreamField{
		{Name: "Payload", Kind: runtime.UserDefinedKind, Nested: &child},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	items, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -2, Upper: 0}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	for index, value := range []runtime.Variant{runtime.Integer(-7), runtime.String("nested"), runtime.Boolean(true)} {
		if err := items.SetArrayAt([]int64{int64(index - 2)}, value); err != nil {
			t.Fatal(err)
		}
	}
	payload := runtime.UserDefinedValue("NestedVariantPayload", map[string]runtime.Variant{
		"Tag": runtime.Byte(0xa5), "Items": items,
	})
	input := map[string]runtime.Variant{
		"Payload": payload, "Tail": runtime.Long(0x76543210),
	}
	randomBytes, err := parent.EncodeRandom(input)
	if err != nil {
		t.Fatalf("encode Random nested Variant array: %v", err)
	}
	binaryBytes, err := parent.EncodeBinary(input)
	if err != nil {
		t.Fatalf("encode Binary nested Variant array: %v", err)
	}
	if !bytes.Equal(binaryBytes, randomBytes) {
		t.Fatalf("Binary bytes %x differ from Random bytes %x", binaryBytes, randomBytes)
	}
	for _, mode := range []struct {
		name string
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", decode: parent.DecodeRandom},
		{name: "Binary", decode: parent.DecodeBinary},
	} {
		t.Run(mode.name, func(t *testing.T) {
			withTrailing := append(append([]byte(nil), randomBytes...), 0xee)
			decoded, consumed, decodeErr := mode.decode(withTrailing)
			if decodeErr != nil {
				t.Fatalf("decode complete nested Variant array: %v", decodeErr)
			}
			if consumed != len(randomBytes) {
				t.Fatalf("consumed %d bytes, want %d", consumed, len(randomBytes))
			}
			gotPayload := decoded["Payload"]
			gotItems, getErr := gotPayload.Field("Items")
			if getErr != nil {
				t.Fatal(getErr)
			}
			for index, want := range []runtime.Variant{runtime.Integer(-7), runtime.String("nested"), runtime.Boolean(true)} {
				got, itemErr := gotItems.ArrayAt([]int64{int64(index - 2)})
				if itemErr != nil {
					t.Fatal(itemErr)
				}
				if equal, _ := got.Equal(want); !equal {
					t.Errorf("Items(%d) = %v, want %v", index-2, got, want)
				}
			}
			if equal, _ := decoded["Tail"].Equal(runtime.Long(0x76543210)); !equal {
				t.Errorf("Tail = %v, want 0x76543210", decoded["Tail"])
			}

			for end := 0; end < len(randomBytes); end++ {
				partial, partialConsumed, partialErr := mode.decode(randomBytes[:end])
				if partialErr == nil {
					t.Fatalf("accepted truncated prefix of %d/%d bytes", end, len(randomBytes))
				}
				if partialConsumed != 0 {
					t.Fatalf("truncated prefix %d consumed %d bytes, want 0", end, partialConsumed)
				}
				if partial != nil {
					t.Fatalf("truncated prefix %d returned partial fields: %#v", end, partial)
				}
			}
		})
	}
}


func TestVBAUDTStreamNestedVariantArrayRejectsMalformedDescriptorsAtomically(t *testing.T) {
	child := mustVBAUDTStreamLayoutForTest(t, "NestedMalformedVariantPayload", []VBAUDTStreamField{
		{Name: "Tag", Kind: runtime.ByteKind},
		{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
	})
	parent := mustVBAUDTStreamLayoutForTest(t, "NestedMalformedVariantEnvelope", []VBAUDTStreamField{
		{Name: "Prefix", Kind: runtime.IntegerKind},
		{Name: "Payload", Kind: runtime.UserDefinedKind, Nested: &child},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	// Prefix Integer, nested Tag, one-dimensional one-element array descriptor.
	prefix := []byte{0x34, 0x12, 0xa5, 0x01, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	invalid := []struct {
		name string
		wire []byte
	}{
		{name: "unassigned descriptor", wire: []byte{0x09, 0x00}},
		{name: "nonzero reserved high byte", wire: []byte{0x03, 0x01}},
		{name: "truncated Long payload", wire: []byte{0x03, 0x00, 0x11, 0x22}},
		{name: "noncanonical Boolean", wire: []byte{0x11, 0x00, 0x01, 0x00}},
		{name: "truncated String payload", wire: []byte{0x08, 0x00, 0x02, 0x00, 'x'}},
	}
	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			wire := append(append([]byte(nil), prefix...), test.wire...)
			wire = append(wire, 0x78, 0x56, 0x34, 0x12)
			for _, mode := range []struct {
				name string
				decode func([]byte) (map[string]runtime.Variant, int, error)
			}{
				{name: "Random", decode: parent.DecodeRandom},
					{name: "Binary", decode: parent.DecodeBinary},
			} {
				t.Run(mode.name, func(t *testing.T) {
					values, consumed, err := mode.decode(wire)
					if err == nil {
						t.Fatal("accepted malformed Variant array element")
					}
					if consumed != 0 {
						t.Fatalf("consumed %d bytes on failure, want 0", consumed)
					}
					if values != nil {
						t.Fatalf("returned partial nested fields on failure: %#v", values)
					}
				})
			}
		})
	}
}


func TestVBAUDTStreamNestedMultidimensionalVariantArrayPreservesDimensionOrder(t *testing.T) {
	child := mustVBAUDTStreamLayoutForTest(t, "NestedMultidimensionalVariantPayload", []VBAUDTStreamField{
		{Name: "Marker", Kind: runtime.ByteKind},
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
	})
	parent := mustVBAUDTStreamLayoutForTest(t, "NestedMultidimensionalVariantEnvelope", []VBAUDTStreamField{
		{Name: "Prefix", Kind: runtime.IntegerKind},
		{Name: "Payload", Kind: runtime.UserDefinedKind, Nested: &child},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 4}}
	wantValues := []runtime.Variant{
		runtime.Long(10), runtime.String("a"), runtime.Boolean(true),
		runtime.Double(2.5), runtime.Integer(-3), runtime.ErrorValue(-2146828283),
	}
	values, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range wantValues {
		if err := values.SetElement(i, value); err != nil {
			t.Fatalf("SetElement(%d): %v", i, err)
		}
	}
	payload := runtime.UserDefinedValue("NestedMultidimensionalVariantPayload", map[string]runtime.Variant{
		"Marker": runtime.Byte(0xa7), "Values": values,
	})
	input := map[string]runtime.Variant{
		"Prefix": runtime.Integer(-1234), "Payload": payload, "Tail": runtime.Long(0x12345678),
	}
	randomBytes, err := parent.EncodeRandom(input)
	if err != nil {
		t.Fatalf("EncodeRandom: %v", err)
	}
	binaryBytes, err := parent.EncodeBinary(input)
	if err != nil {
		t.Fatalf("EncodeBinary: %v", err)
	}
	if !bytes.Equal(binaryBytes, randomBytes) {
		t.Fatalf("Binary bytes %x differ from Random bytes %x", binaryBytes, randomBytes)
	}
	for _, mode := range []struct {
		name string
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", decode: parent.DecodeRandom},
		{name: "Binary", decode: parent.DecodeBinary},
	} {
		t.Run(mode.name, func(t *testing.T) {
			withSentinel := append(append([]byte(nil), randomBytes...), 0xfa, 0xfb)
			decoded, consumed, decodeErr := mode.decode(withSentinel)
			if decodeErr != nil {
				t.Fatalf("decode: %v", decodeErr)
			}
			if consumed != len(randomBytes) {
				t.Fatalf("consumed %d bytes, want %d", consumed, len(randomBytes))
			}
			if !bytes.Equal(withSentinel[consumed:], []byte{0xfa, 0xfb}) {
				t.Fatalf("sentinel = %x, want fa fb", withSentinel[consumed:])
			}
			gotPayload := decoded["Payload"]
			gotValues, getErr := gotPayload.Field("Values")
			if getErr != nil {
				t.Fatal(getErr)
			}
			gotBounds, boundsErr := gotValues.ArrayBounds()
			if boundsErr != nil || len(gotBounds) != 2 || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
				t.Fatalf("bounds = %#v, err=%v; want %#v", gotBounds, boundsErr, bounds)
			}
			for i, want := range wantValues {
				indices := fixedArrayIndices(i, bounds)
				got, itemErr := gotValues.ArrayAt(indices)
				if itemErr != nil {
					t.Fatalf("ArrayAt(%v): %v", indices, itemErr)
				}
				if equal, equalErr := got.Equal(want); equalErr != nil || !equal {
					t.Errorf("Values%v = %v, want %v (equal=%v, err=%v)", indices, got, want, equal, equalErr)
				}
			}
			if equal, _ := decoded["Tail"].Equal(runtime.Long(0x12345678)); !equal {
				t.Errorf("Tail = %v, want 0x12345678", decoded["Tail"])
			}
			for cut := 0; cut < len(randomBytes); cut++ {
				partial, partialConsumed, partialErr := mode.decode(randomBytes[:cut])
				if partialErr == nil {
					t.Fatalf("accepted truncated prefix %d/%d", cut, len(randomBytes))
				}
				if partialConsumed != 0 || partial != nil {
					t.Fatalf("truncated prefix %d returned consumed=%d fields=%#v", cut, partialConsumed, partial)
				}
			}
		})
	}
}


func TestVBAUDTStreamDynamicStringArrayMaximumLengthBoundary(t *testing.T) {
	layout := mustVBAUDTStreamLayoutForTest(t, "DynamicStringMaximumLength", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -3, Upper: -3}}, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	maximum := strings.Repeat("x", maxVBAFileStringLength)
	if err := values.SetArrayAt([]int64{-3}, runtime.String(maximum)); err != nil {
		t.Fatal(err)
	}
	input := map[string]runtime.Variant{
		"Values": values,
		"Tail":   runtime.Long(0x12345678),
	}

	randomBytes, err := layout.EncodeRandom(input)
	if err != nil {
		t.Fatalf("encode maximum-length Random UDT String array element: %v", err)
	}
	binaryBytes, err := layout.EncodeBinary(input)
	if err != nil {
		t.Fatalf("encode maximum-length Binary UDT String array element: %v", err)
	}
	if !bytes.Equal(binaryBytes, randomBytes) {
		t.Fatalf("Binary and Random UDT member bytes differ at maximum String length")
	}

	// The one-dimensional descriptor occupies ten bytes. UDT String array
	// elements retain their 16-bit length in both modes; 65526 is FFF6,
	// never the reserved FFFF extended-length sentinel.
	const stringLengthOffset = 10
	if len(randomBytes) != stringLengthOffset+2+maxVBAFileStringLength+4 {
		t.Fatalf("encoded record length = %d, want %d", len(randomBytes), stringLengthOffset+2+maxVBAFileStringLength+4)
	}
	if got := binary.LittleEndian.Uint16(randomBytes[stringLengthOffset : stringLengthOffset+2]); got != uint16(maxVBAFileStringLength) {
		t.Fatalf("String length descriptor = 0x%04x, want 0x%04x", got, maxVBAFileStringLength)
	}
	if got := binary.LittleEndian.Uint32(randomBytes[len(randomBytes)-4:]); got != 0x12345678 {
		t.Fatalf("following Long bytes = 0x%08x, want 0x12345678", got)
	}

	for _, mode := range []struct {
		name   string
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", decode: layout.DecodeRandom},
		{name: "Binary", decode: layout.DecodeBinary},
	} {
		t.Run(mode.name, func(t *testing.T) {
			decoded, consumed, decodeErr := mode.decode(randomBytes)
			if decodeErr != nil {
				t.Fatalf("decode maximum-length UDT String array element: %v", decodeErr)
			}
			if consumed != len(randomBytes) {
				t.Fatalf("consumed %d bytes, want %d", consumed, len(randomBytes))
			}
			got, getErr := decoded["Values"].ArrayAt([]int64{-3})
			if getErr != nil {
				t.Fatal(getErr)
			}
			if text, textErr := got.Text(); textErr != nil || text != maximum {
				t.Fatalf("decoded String length = %d, err=%v; want %d", len(text), textErr, len(maximum))
			}
			if equal, equalErr := decoded["Tail"].Equal(runtime.Long(0x12345678)); equalErr != nil || !equal {
				t.Fatalf("following Long = %v, equal=%v, err=%v", decoded["Tail"], equal, equalErr)
			}
		})
	}

	if err := values.SetArrayAt([]int64{-3}, runtime.String(maximum+"x")); err != nil {
		t.Fatal(err)
	}
	if _, err := layout.EncodeRandom(map[string]runtime.Variant{
		"Values": values, "Tail": runtime.Long(0x12345678),
	}); err == nil {
		t.Fatal("accepted UDT String array element beyond the implementation limit")
	}
}


func TestVBAUDTStreamDynamicStringArrayTruncationDoesNotPublishFields(t *testing.T) {
	layout := mustVBAUDTStreamLayoutForTest(t, "DynamicStringTruncation", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.StringKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	values, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 2, Upper: 2}}, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := values.SetArrayAt([]int64{2}, runtime.String("payload")); err != nil {
		t.Fatal(err)
	}
	wire, err := layout.EncodeRandom(map[string]runtime.Variant{
		"Values": values,
		"Tail":   runtime.Long(0x12345678),
	})
	if err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	for _, mode := range []struct {
		name   string
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", decode: layout.DecodeRandom},
		{name: "Binary", decode: layout.DecodeBinary},
	} {
		t.Run(mode.name, func(t *testing.T) {
			// Remove the final byte of the trailing Long. The complete dynamic
			// array has already decoded, but the record must not publish a
			// partial field map or report a committed byte count.
			partial := append([]byte(nil), wire[:len(wire)-1]...)
			decoded, consumed, decodeErr := mode.decode(partial)
			if decodeErr == nil {
				t.Fatal("accepted record with truncated trailing Long")
			}
			if consumed != 0 || decoded != nil {
				t.Fatalf("truncated record returned consumed=%d fields=%#v; want 0 and nil", consumed, decoded)
			}
		})
	}
}


// TestVBAUDTStreamLayoutVariantAndDynamicVariantArrayRoundTrip covers the sequential UDT stream form, where Variant fields and
// dynamic Variant-array fields carry self-describing values in declaration order.
func TestVBAUDTStreamLayoutVariantAndDynamicVariantArrayRoundTrip(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("Envelope", []VBAUDTStreamField{
		{Name: "Tag", Kind: runtime.LongKind},
		{Name: "Payload", Variant: true, Kind: runtime.EmptyKind},
		{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
	})
	if err != nil { t.Fatal(err) }
	items, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -2, Upper: 0}}, runtime.Empty())
	if err != nil { t.Fatal(err) }
	for index, value := range []runtime.Variant{runtime.Long(17), runtime.String("vba"), runtime.Boolean(true)} {
		if err := items.SetArrayAt([]int64{int64(index-2)}, value); err != nil { t.Fatal(err) }
	}
	values := map[string]runtime.Variant{
		"Tag": runtime.Long(99),
		"Payload": runtime.String("body"),
		"Items": items,
	}
	encoded, err := layout.EncodeRandom(values)
	if err != nil { t.Fatalf("EncodeRandom: %v", err) }
	decoded, consumed, err := layout.DecodeRandom(append(append([]byte(nil), encoded...), 0xaa, 0xbb))
	if err != nil { t.Fatalf("DecodeRandom: %v", err) }
	if consumed != len(encoded) { t.Fatalf("DecodeRandom consumed %d bytes, want %d", consumed, len(encoded)) }
	if got, err := decoded["Tag"].Int64(); err != nil || got != 99 { t.Fatalf("Tag = %d, %v; want 99", got, err) }
	if equal, err := decoded["Payload"].Equal(runtime.String("body")); err != nil || !equal { t.Fatalf("Payload = %v, equal=%v, err=%v", decoded["Payload"], equal, err) }
	gotItems := decoded["Items"]
	bounds, err := gotItems.ArrayBounds()
	if err != nil { t.Fatal(err) }
	wantBounds := []runtime.ArrayBound{{Lower: -2, Upper: 0}}
	if len(bounds) != len(wantBounds) || bounds[0] != wantBounds[0] { t.Fatalf("Items bounds = %#v, want %#v", bounds, wantBounds) }
	wants := []runtime.Variant{runtime.Long(17), runtime.String("vba"), runtime.Boolean(true)}
	for index, want := range wants {
		got, err := gotItems.ArrayAt([]int64{int64(index-2)})
		if err != nil { t.Fatal(err) }
		if equal, err := got.Equal(want); err != nil || !equal { t.Errorf("Items(%d) = %v (%s), want %v (%s), equal=%v err=%v", index-2, got, got.Kind(), want, want.Kind(), equal, err) }
	}
}


// TestVBAUDTStreamRandomNestedVariantArrayAndMalformedTail verifies that nested sequential UDT fields preserve Variant and
// dynamic Variant-array payloads, and that a malformed later member does not
// expose a partially decoded parent value.
func TestVBAUDTStreamRandomNestedVariantArrayAndMalformedTail(t *testing.T) {
	child, err := NewVBAUDTStreamLayout("Child", []VBAUDTStreamField{
		{Name: "Payload", Variant: true, Kind: runtime.EmptyKind},
		{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
	})
	if err != nil { t.Fatal(err) }
	parent, err := NewVBAUDTStreamLayout("Parent", []VBAUDTStreamField{
		{Name: "Prefix", Kind: runtime.IntegerKind},
		{Name: "Child", Kind: runtime.UserDefinedKind, Nested: &child},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil { t.Fatal(err) }
	items, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Empty())
	if err != nil { t.Fatal(err) }
	for i, value := range []runtime.Variant{runtime.String("nested"), runtime.Boolean(true)} {
		if err := items.SetArrayAt([]int64{int64(i-1)}, value); err != nil { t.Fatal(err) }
	}
	childValue := runtime.UserDefinedValue("Child", map[string]runtime.Variant{
		"Payload": runtime.Currency(12345),
		"Items": items,
	})
	encoded, err := parent.EncodeRandom(map[string]runtime.Variant{
		"Prefix": runtime.Integer(7), "Child": childValue, "Tail": runtime.Long(0x12345678),
	})
	if err != nil { t.Fatalf("EncodeRandom: %v", err) }
	withTrailing := append(append([]byte(nil), encoded...), 0xaa, 0xbb)
	decoded, consumed, err := parent.DecodeRandom(withTrailing)
	if err != nil { t.Fatalf("DecodeRandom: %v", err) }
	if consumed != len(encoded) { t.Fatalf("consumed = %d, want %d", consumed, len(encoded)) }
	if equal, err := decoded["Prefix"].Equal(runtime.Integer(7)); err != nil || !equal { t.Fatalf("Prefix = %v, equal=%v, err=%v", decoded["Prefix"], equal, err) }
	gotChild := decoded["Child"]
	if name, _ := gotChild.UserDefinedTypeName(); name != "Child" { t.Fatalf("nested type = %q, want Child", name) }
	payload, err := gotChild.Field("Payload")
	if err != nil { t.Fatal(err) }
	if equal, err := payload.Equal(runtime.Currency(12345)); err != nil || !equal { t.Fatalf("nested Payload = %v, equal=%v, err=%v", payload, equal, err) }
	gotItems, err := gotChild.Field("Items")
	if err != nil { t.Fatal(err) }
	bounds, err := gotItems.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 0}) { t.Fatalf("nested Items bounds = %#v", bounds) }
	for i, want := range []runtime.Variant{runtime.String("nested"), runtime.Boolean(true)} {
		got, err := gotItems.ArrayAt([]int64{int64(i-1)})
		if err != nil { t.Fatal(err) }
		if equal, err := got.Equal(want); err != nil || !equal { t.Errorf("nested Items(%d) = %v, want %v (equal=%v err=%v)", i-1, got, want, equal, err) }
	}
	if equal, err := decoded["Tail"].Equal(runtime.Long(0x12345678)); err != nil || !equal { t.Fatalf("Tail = %v, equal=%v, err=%v", decoded["Tail"], equal, err) }

	// Removing one byte from the final Long makes the later parent member
	// malformed after the nested child has already decoded successfully.
	truncated := append([]byte(nil), encoded[:len(encoded)-1]...)
	partial, partialConsumed, decodeErr := parent.DecodeRandom(truncated)
	if decodeErr == nil { t.Fatal("expected truncated trailing Long to be rejected") }
	if partialConsumed != 0 || partial != nil { t.Fatalf("truncated parent returned consumed=%d fields=%#v; want 0 and nil", partialConsumed, partial) }

	// Exercise every shorter prefix, including truncation inside the nested
	// Variant descriptor, dynamic-array bounds/elements, and the parent tail.
	for cut := 0; cut < len(encoded); cut++ {
		got, used, err := parent.DecodeRandom(encoded[:cut])
		if err == nil { t.Fatalf("prefix length %d unexpectedly decoded", cut) }
		if used != 0 || got != nil { t.Fatalf("prefix length %d returned consumed=%d fields=%#v; want 0 and nil", cut, used, got) }
	}
}


// TestVBAUDTStreamDynamicArrayTailRejectsEveryTruncatedPrefix pins the
// declaration-order boundary between a variable-width dynamic-array member
// and its following scalar. A partial descriptor or payload must never be
// mistaken for a complete UDT value in either Random or Binary mode.
func TestVBAUDTStreamDynamicArrayTailRejectsEveryTruncatedPrefix(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	values, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	for index, value := range []int32{11, 22, 33} {
		if err := values.SetElement(index, runtime.Long(value)); err != nil {
			t.Fatal(err)
		}
	}

	layout, err := NewVBAUDTStreamLayout("DynamicTailRecord", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.LongKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]runtime.Variant{
		"Values": values,
		"Tail":   runtime.Long(0x12345678),
	}

	randomBytes, err := layout.EncodeRandom(fields)
	if err != nil {
		t.Fatalf("EncodeRandom: %v", err)
	}
	binaryBytes, err := layout.EncodeBinary(fields)
	if err != nil {
		t.Fatalf("EncodeBinary: %v", err)
	}
	if !bytes.Equal(randomBytes, binaryBytes) {
		t.Fatalf("Binary encoding = %x, Random encoding = %x", binaryBytes, randomBytes)
	}
	if len(randomBytes) < 2+8+3*4+4 {
		t.Fatalf("encoded record length = %d, too short for descriptor, elements, and tail", len(randomBytes))
	}

	for _, mode := range []struct {
		name   string
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", decode: layout.DecodeRandom},
		{name: "Binary", decode: layout.DecodeBinary},
	} {
		t.Run(mode.name, func(t *testing.T) {
			for prefix := 0; prefix < len(randomBytes); prefix++ {
				decoded, consumed, decodeErr := mode.decode(randomBytes[:prefix])
				if decodeErr == nil {
					t.Fatalf("prefix %d/%d decoded successfully: %#v (consumed %d)", prefix, len(randomBytes), decoded, consumed)
				}
				if consumed != 0 {
					t.Errorf("prefix %d consumed %d bytes on failure, want 0", prefix, consumed)
				}
				if decoded != nil {
					t.Errorf("prefix %d returned partial fields on failure: %#v", prefix, decoded)
				}
			}

			withFollowing := append(append([]byte(nil), randomBytes...), 0xaa, 0xbb)
			decoded, consumed, decodeErr := mode.decode(withFollowing)
			if decodeErr != nil {
				t.Fatalf("complete record decode: %v", decodeErr)
			}
			if consumed != len(randomBytes) {
				t.Fatalf("consumed = %d, want %d", consumed, len(randomBytes))
			}
			tail, ok := decoded["Tail"]
			if !ok {
				t.Fatal("decoded record omitted following Tail member")
			}
			if equal, equalErr := tail.Equal(runtime.Long(0x12345678)); equalErr != nil || !equal {
				t.Fatalf("Tail = %v, want 0x12345678 (equal=%v, err=%v)", tail, equal, equalErr)
			}
			if !bytes.Equal(withFollowing[consumed:], []byte{0xaa, 0xbb}) {
				t.Fatalf("following bytes = %x, want aabb", withFollowing[consumed:])
			}
		})
	}
}


// TestVBAUDTStreamDynamicNestedArrayDescriptorBoundaryMatrix verifies that
// malformed dynamic nested-UDT array descriptors and truncated elements are
// rejected atomically in both Random and Binary UDT streams.
func TestVBAUDTStreamDynamicNestedArrayDescriptorBoundaryMatrix(t *testing.T) {
	type dimension struct {
		count uint32
		lower int32
	}
	child, err := NewVBAUDTStreamLayout("DynamicNestedElement", []VBAUDTStreamField{
		{Name: "Value", Kind: runtime.ByteKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := NewVBAUDTStreamLayout("DynamicNestedContainer", []VBAUDTStreamField{
		{Name: "Prefix", Kind: runtime.IntegerKind},
		{Name: "Items", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.UserDefinedKind, ElementNested: &child},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	makeDescriptor := func(rank uint16, dimensions ...dimension) []byte {
		wire := make([]byte, 2+8*len(dimensions))
		binary.LittleEndian.PutUint16(wire[:2], rank)
		for i, dimension := range dimensions {
			offset := 2 + i*8
			binary.LittleEndian.PutUint32(wire[offset:offset+4], dimension.count)
			binary.LittleEndian.PutUint32(wire[offset+4:offset+8], uint32(dimension.lower))
		}
		return wire
	}
	prefix := []byte{0x34, 0x12}
	invalid := []struct {
		name string
		wire []byte
	}{
		{name: "zero rank", wire: makeDescriptor(0)},
		{name: "rank above 60", wire: makeDescriptor(61)},
		{name: "truncated dimension descriptor", wire: []byte{1, 0, 1, 0, 0, 0}},
		{name: "zero dimension count", wire: makeDescriptor(1, dimension{count: 0, lower: -1})},
		{name: "upper bound overflows Long", wire: makeDescriptor(1, dimension{count: 2, lower: math.MaxInt32})},
		{name: "element payload truncated", wire: append(makeDescriptor(1, dimension{count: 2, lower: -1}), 0x11)},
		{name: "trailing member truncated", wire: append(makeDescriptor(1, dimension{count: 1, lower: 0}), 0x11)},
	}
	modes := []struct {
		name string
		decode func([]byte) (map[string]runtime.Variant, int, error)
	}{
		{name: "Random", decode: parent.DecodeRandom},
		{name: "Binary", decode: parent.DecodeBinary},
	}
	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			wire := append(append([]byte(nil), prefix...), test.wire...)
			for _, mode := range modes {
				t.Run(mode.name, func(t *testing.T) {
					values, consumed, err := mode.decode(wire)
					if err == nil {
						t.Fatal("accepted malformed dynamic nested-UDT array")
					}
					if consumed != 0 {
						t.Fatalf("consumed %d bytes on failure, want 0", consumed)
					}
					if values != nil {
						t.Fatalf("returned partial field map on failure: %#v", values)
					}
				})
			}
		})
	}

	descriptor := makeDescriptor(1, dimension{count: 2, lower: -2})
	wire := append(append(append([]byte(nil), prefix...), descriptor...), 0x11, 0x22)
	var tail [4]byte
	binary.LittleEndian.PutUint32(tail[:], 0x12345678)
	wire = append(wire, tail[:]...)
	for _, mode := range modes {
		t.Run("valid descriptor/"+mode.name, func(t *testing.T) {
			values, consumed, err := mode.decode(wire)
			if err != nil {
				t.Fatalf("decode valid nested array: %v", err)
			}
			if consumed != len(wire) {
				t.Fatalf("consumed %d bytes, want %d", consumed, len(wire))
			}
			items := values["Items"]
			bounds, err := items.ArrayBounds()
			if err != nil {
				t.Fatal(err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -2, Upper: -1}) {
				t.Fatalf("Items bounds = %#v", bounds)
			}
			for i, want := range []byte{0x11, 0x22} {
				item, err := items.ArrayAt([]int64{int64(i - 2)})
				if err != nil {
					t.Fatal(err)
				}
				value, err := item.Field("Value")
				if err != nil {
					t.Fatal(err)
				}
				got, err := value.Uint64()
				if err != nil || got != uint64(want) {
					t.Fatalf("Items(%d).Value = %d, err=%v; want %d", i-2, got, err, want)
				}
			}
			if equal, err := values["Tail"].Equal(runtime.Long(0x12345678)); err != nil || !equal {
				t.Fatalf("Tail = %v, equal=%v, err=%v", values["Tail"], equal, err)
			}
		})
	}
}


// TestVBAUDTStreamDynamicVariantArrayRejectsMalformedElementDescriptors checks
// that an invalid Variant element never publishes a partial UDT field map.
func TestVBAUDTStreamDynamicVariantArrayRejectsMalformedElementDescriptors(t *testing.T) {
	layout, err := NewVBAUDTStreamLayout("MalformedDynamicVariantElement", []VBAUDTStreamField{
		{Name: "Prefix", Kind: runtime.IntegerKind},
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil {
		t.Fatal(err)
	}
	descriptor := []byte{
		1, 0, // one dimension
		1, 0, 0, 0, // one element
		0, 0, 0, 0, // lower bound zero
	}
	prefix := []byte{0x34, 0x12}
	cases := []struct {
		name string
		element []byte
	}{
		{name: "unknown Variant descriptor", element: []byte{0xff, 0xff}},
		{name: "truncated Long payload", element: []byte{0x03, 0x00, 0x12, 0x34}},
		{name: "truncated Currency payload", element: []byte{0x06, 0x00, 0x01, 0x02, 0x03}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wire := append(append(append([]byte(nil), prefix...), descriptor...), tc.element...)
			for _, mode := range []struct {
				name string
				decode func([]byte) (map[string]runtime.Variant, int, error)
			}{
				{name: "Random", decode: layout.DecodeRandom},
				{name: "Binary", decode: layout.DecodeBinary},
			} {
				t.Run(mode.name, func(t *testing.T) {
					values, consumed, decodeErr := mode.decode(wire)
					if decodeErr == nil {
						t.Fatalf("accepted malformed Variant element %x: %#v", tc.element, values)
					}
					if consumed != 0 {
						t.Fatalf("consumed %d bytes on malformed Variant element, want 0", consumed)
					}
					if values != nil {
						t.Fatalf("returned partial UDT field map on malformed Variant element: %#v", values)
					}
				})
			}
		})
	}
}


// TestVBAUDTStreamDynamicVariantArrayStringUsesANSIByteLength verifies that
// Variant String elements nested in a UDT dynamic array retain the selected
// single-byte ANSI encoding and that their byte-counted framing leaves the
// following scalar member aligned in both stream entry points.
func TestVBAUDTStreamDynamicVariantArrayStringUsesANSIByteLength(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	values, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil { t.Fatal(err) }
	for index, value := range []runtime.Variant{
		runtime.String("café"),
		runtime.Long(42),
		runtime.String("€"),
	} {
		if err := values.SetArrayAt([]int64{int64(index - 1)}, value); err != nil { t.Fatal(err) }
	}
	layout, err := NewVBAUDTStreamLayout("DynamicVariantANSIRecord", []VBAUDTStreamField{
		{Name: "Values", Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.EmptyKind},
		{Name: "Tail", Kind: runtime.LongKind},
	})
	if err != nil { t.Fatal(err) }
	codec := VBAWindows1252FileTextCodec{}
	input := map[string]runtime.Variant{"Values": values, "Tail": runtime.Long(0x12345678)}

	randomBytes, err := layout.EncodeRandomWithCodec(input, codec)
	if err != nil { t.Fatalf("EncodeRandomWithCodec: %v", err) }
	wantPrefix := []byte{
		1, 0, 3, 0, 0, 0, 0xff, 0xff, 0xff, 0xff,
		0x08, 0x00, 4, 0, 'c', 'a', 'f', 0xe9,
		0x03, 0x00, 42, 0, 0, 0,
		0x08, 0x00, 1, 0, 0x80,
	}
	if len(randomBytes) != len(wantPrefix)+4 || !bytes.Equal(randomBytes[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("Random Variant-array bytes = %x, want prefix %x followed by Long tail", randomBytes, wantPrefix)
	}
	randomDecoded, randomConsumed, err := layout.DecodeRandomWithCodec(randomBytes, codec)
	if err != nil { t.Fatalf("DecodeRandomWithCodec: %v", err) }
	if randomConsumed != len(randomBytes) { t.Fatalf("Random consumed %d, want %d", randomConsumed, len(randomBytes)) }
	for index, want := range []runtime.Variant{runtime.String("café"), runtime.Long(42), runtime.String("€")} {
		got, getErr := randomDecoded["Values"].ArrayAt([]int64{int64(index - 1)})
		if getErr != nil { t.Fatal(getErr) }
		if equal, equalErr := got.Equal(want); equalErr != nil || !equal {
			t.Errorf("Random Values(%d) = %v, want %v (equal=%v err=%v)", index-1, got, want, equal, equalErr)
		}
	}
	if equal, _ := randomDecoded["Tail"].Equal(runtime.Long(0x12345678)); !equal {
		t.Fatalf("Random Tail = %v, want 0x12345678", randomDecoded["Tail"])
	}

	binaryBytes, err := layout.EncodeBinaryWithCodec(input, codec)
	if err != nil { t.Fatalf("EncodeBinaryWithCodec: %v", err) }
	if !bytes.Equal(binaryBytes, randomBytes) {
		t.Fatalf("Binary bytes = %x, Random bytes = %x", binaryBytes, randomBytes)
	}
	binaryDecoded, binaryConsumed, err := layout.DecodeBinaryWithCodec(binaryBytes, codec)
	if err != nil { t.Fatalf("DecodeBinaryWithCodec: %v", err) }
	if binaryConsumed != len(binaryBytes) { t.Fatalf("Binary consumed %d, want %d", binaryConsumed, len(binaryBytes)) }
	if equal, _ := binaryDecoded["Tail"].Equal(runtime.Long(0x12345678)); !equal {
		t.Fatalf("Binary Tail = %v, want 0x12345678", binaryDecoded["Tail"])
	}
}

type testDBCSFixedStringCodec struct{}

func (testDBCSFixedStringCodec) Encode(value string) ([]byte, error) {
	if value == "中" {
		return []byte{0x81, 0x40}, nil
	}
	return []byte(value), nil
}

func (testDBCSFixedStringCodec) Decode(data []byte) (string, error) {
	if bytes.Equal(data, []byte{0x81, 0x40}) {
		return "中", nil
	}
	return string(data), nil
}

func TestVBAUDTFixedStringCurrentlyRejectsMultibyteANSIWidth(t *testing.T) {
	codec := testDBCSFixedStringCodec{}
	if _, err := encodeVBAUDTFixedStringWithCodec("中", 1, codec); err == nil {
		t.Fatal("expected current fixed String byte-width constraint to reject a two-byte DBCS character")
	}
	if _, err := decodeVBAUDTFixedStringWithCodec([]byte{0x81, 0x40}, codec); err == nil {
		t.Fatal("expected current fixed String decoder to reject two bytes for one UTF-16 code unit")
	}
}


func TestGetFileUDTRecordPreflightsRecordLengthAndDestination(t *testing.T) {
	layout, err := NewVBAUDTLayout("Pair", []VBAUDTFieldLayout{
		{Name: "Left", Kind: runtime.LongKind, Offset: 0},
		{Name: "Right", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, fs := newFileIOContext()
	stream := &memoryVBAStream{}
	fs.files["udt-get-preflight.dat"] = stream
	if err := ctx.OpenFileNumber(33, "udt-get-preflight.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(33, layout.Size); err != nil {
		t.Fatal(err)
	}
	value := runtime.UserDefinedValue("Pair", map[string]runtime.Variant{
		"Left": runtime.Long(11), "Right": runtime.Long(22),
	})
	if err := ctx.PutFileUDTRecord(33, 1, layout, value); err != nil {
		t.Fatal(err)
	}

	wrongDestination := runtime.UserDefinedValue("Other", map[string]runtime.Variant{
		"Left": runtime.Long(0), "Right": runtime.Long(0),
	})
	if _, err := stream.Seek(3, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.GetFileUDTRecord(33, 1, layout, wrongDestination); err == nil {
		t.Fatal("expected destination type mismatch")
	}
	if position, err := stream.Seek(0, 1); err != nil || position != 3 {
		t.Fatalf("stream position after invalid destination = %d, %v; want 3", position, err)
	}

	// Reject an impossible VBA Long record number before inspecting the
	// destination or touching stream/EOF bookkeeping.
	if _, err := ctx.GetFileUDTRecord(33, math.MaxInt32+1, layout, wrongDestination); err == nil || !strings.Contains(err.Error(), "exceeds the VBA Long maximum") {
		t.Fatalf("GetFileUDTRecord invalid record error = %v, want VBA Long range error", err)
	}
	if position, err := stream.Seek(0, 1); err != nil || position != 3 {
		t.Fatalf("stream position after invalid record = %d, %v; want 3", position, err)
	}
	if got, err := ctx.Loc(33); err != nil || got != 1 {
		t.Fatalf("Random Loc after invalid record = %d, %v; want prior record 1", got, err)
	}

	extraFieldDestination := runtime.UserDefinedValue("Pair", map[string]runtime.Variant{
		"Left": runtime.Long(0), "Right": runtime.Long(0), "Unexpected": runtime.Long(99),
	})
	if _, err := ctx.GetFileUDTRecord(33, 1, layout, extraFieldDestination); err == nil {
		t.Fatal("expected destination with extra UDT field to be rejected")
	}
	if position, err := stream.Seek(0, 1); err != nil || position != 3 {
		t.Fatalf("stream position after extra-field destination = %d, %v; want 3", position, err)
	}

	destination := runtime.UserDefinedValue("Pair", map[string]runtime.Variant{
		"Left": runtime.Long(0), "Right": runtime.Long(0),
	})
	if err := ctx.SetRandomRecordLength(33, layout.Size+4); err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Seek(2, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.GetFileUDTRecord(33, 1, layout, destination); err == nil {
		t.Fatal("expected configured record length mismatch")
	}
	if position, err := stream.Seek(0, 1); err != nil || position != 2 {
		t.Fatalf("stream position after record length mismatch = %d, %v; want 2", position, err)
	}
}


func TestGetFileUDTRecordDecodeFailureRestoresCursorAndLastLoc(t *testing.T) {
	layout, err := NewVBAUDTLayout("Task", []VBAUDTFieldLayout{
		{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 4, Encoding: "ASCII"},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, fs := newFileIOContext()
	stream := &memoryVBAStream{}
	fs.files["udt-get-decode-failure.dat"] = stream
	if err := ctx.OpenFileNumber(35, "udt-get-decode-failure.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(35, layout.Size); err != nil {
		t.Fatal(err)
	}
	value := runtime.UserDefinedValue("Task", map[string]runtime.Variant{"Label": runtime.String("OK")})
	if err := ctx.PutFileUDTRecord(35, 1, layout, value); err != nil {
		t.Fatal(err)
	}
	// Record 2 is complete at the stream layer but invalid for the declared
	// ASCII UDT field, so decoding must not commit the Random Get state.
	if _, err := stream.Seek(0, io.SeekEnd); err != nil {
		t.Fatal(err)
	}
	if n, err := stream.Write([]byte{0x80, 'B', ' ', ' '}); err != nil || n != 4 {
		t.Fatalf("write invalid record: %d, %v", n, err)
	}
	destination := runtime.UserDefinedValue("Task", map[string]runtime.Variant{"Label": runtime.String("")})
	if _, err := ctx.GetFileUDTRecord(35, 1, layout, destination); err != nil {
		t.Fatal(err)
	}
	before, err := stream.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ctx.Loc(35); err != nil || got != 1 {
		t.Fatalf("prior Random Loc = %d, %v; want 1", got, err)
	}
	// Preserve an earlier incomplete-Get state as well as Loc/cursor when
	// decoding a complete record fails at the UDT layer.
	file := ctx.openFile(35, "Get")
	file.lastGetIncomplete = true
	if _, err := ctx.GetFileUDTRecord(35, 2, layout, destination); err == nil || !strings.Contains(err.Error(), "non-ASCII") {
		t.Fatalf("GetFileUDTRecord decode error = %v, want non-ASCII failure", err)
	}
	if after, err := stream.Seek(0, io.SeekCurrent); err != nil || after != before {
		t.Fatalf("stream position after failed typed Get = %d, %v; want %d", after, err, before)
	}
	if got, err := ctx.Loc(35); err != nil || got != 1 {
		t.Fatalf("Random Loc after failed typed Get = %d, %v; want prior record 1", got, err)
	}
	if !file.lastGetIncomplete {
		t.Fatal("failed typed Get cleared the prior incomplete-Get state")
	}
}

func TestGetFileUDTRecordNestedDecodeFailurePreservesDestinationAndGetState(t *testing.T) {
	child, err := NewVBAUDTLayout("NestedLabel", []VBAUDTFieldLayout{
		{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 4, Encoding: "ASCII"},
	})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := NewVBAUDTLayout("NestedRecord", []VBAUDTFieldLayout{
		{Name: "Child", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, fs := newFileIOContext()
	path := "udt-nested-decode-failure.dat"
	stream := &memoryVBAStream{data: []byte{0x80, 'B', ' ', ' '}}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(36, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(36, parent.Size); err != nil {
		t.Fatal(err)
	}

	destination := runtime.UserDefinedValue("NestedRecord", map[string]runtime.Variant{
		"Child": runtime.UserDefinedValue("NestedLabel", map[string]runtime.Variant{
			"Label": runtime.String("SAFE"),
		}),
	})
	file := ctx.openFiles[36]
	file.lastLoc = 7
	file.lastGetIncomplete = true

	if _, err := ctx.GetFileUDTRecord(36, 1, parent, destination); err == nil || !strings.Contains(err.Error(), "non-ASCII") {
		t.Fatalf("GetFileUDTRecord nested decode error = %v, want non-ASCII failure", err)
	}
	if position, err := stream.Seek(0, io.SeekCurrent); err != nil || position != 0 {
		t.Fatalf("stream position after nested decode failure = %d, %v; want 0", position, err)
	}
	if got, err := ctx.Loc(36); err != nil || got != 7 {
		t.Fatalf("Random Loc after nested decode failure = %d, %v; want 7", got, err)
	}
	if !file.lastGetIncomplete {
		t.Fatal("nested decode failure cleared prior incomplete-Get state")
	}
	childValue, err := destination.Field("Child")
	if err != nil {
		t.Fatal(err)
	}
	label, err := childValue.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := label.Text(); err != nil || got != "SAFE" {
		t.Fatalf("destination.Child.Label = %q, %v; want unchanged SAFE", got, err)
	}
}

func TestGetFileUDTRecordNestedUDTArrayDecodeFailurePreservesDestination(t *testing.T) {
	child, err := NewVBAUDTLayout("ArrayLabel", []VBAUDTFieldLayout{
		{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 4, Encoding: "ASCII"},
		{Name: "Code", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 3, Upper: 4}}
	parent, err := NewVBAUDTLayout("ArrayRecord", []VBAUDTFieldLayout{
		{Name: "Items", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.UserDefinedKind,
			ArrayElementNested: &child, ArrayBounds: bounds},
	})
	if err != nil {
		t.Fatal(err)
	}

	items, err := runtime.ArrayWithBounds(bounds, runtime.UserDefinedValue("ArrayLabel", map[string]runtime.Variant{
		"Label": runtime.String("ONE"), "Code": runtime.Long(1),
	}))
	if err != nil {
		t.Fatal(err)
	}
	inputs := []struct {
		indices []int64
		label   string
		code    int32
	}{
		{[]int64{-1, 3}, "ONE", 1},
		{[]int64{-1, 4}, "TWO", 2},
		{[]int64{0, 3}, "THREE", 3},
		{[]int64{0, 4}, "FOUR", 4},
	}
	for _, item := range inputs {
		value := runtime.UserDefinedValue("ArrayLabel", map[string]runtime.Variant{
			"Label": runtime.String(item.label), "Code": runtime.Long(item.code),
		})
		if err := items.SetArrayAt(item.indices, value); err != nil {
			t.Fatal(err)
		}
	}
	record, err := parent.Encode(map[string]runtime.Variant{"Items": items})
	if err != nil {
		t.Fatal(err)
	}
	// The first three elements decode successfully; the last element fails.
	// This catches partial publication across a multidimensional array.
	record[3*child.Size] = 0x80

	ctx, fs := newFileIOContext()
	path := "udt-nested-array-decode-failure.dat"
	stream := &memoryVBAStream{data: record}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(37, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(37, parent.Size); err != nil {
		t.Fatal(err)
	}

	destinationItems, err := runtime.ArrayWithBounds(bounds, runtime.UserDefinedValue("ArrayLabel", map[string]runtime.Variant{
		"Label": runtime.String("KEEP"), "Code": runtime.Long(10),
	}))
	if err != nil {
		t.Fatal(err)
	}
	destinations := []struct {
		indices []int64
		label   string
		code    int32
	}{
		{[]int64{-1, 3}, "KEEP", 10},
		{[]int64{-1, 4}, "SAFE", 20},
		{[]int64{0, 3}, "HOLD", 30},
		{[]int64{0, 4}, "STAY", 40},
	}
	for _, item := range destinations {
		value := runtime.UserDefinedValue("ArrayLabel", map[string]runtime.Variant{
			"Label": runtime.String(item.label), "Code": runtime.Long(item.code),
		})
		if err := destinationItems.SetArrayAt(item.indices, value); err != nil {
			t.Fatal(err)
		}
	}
	destination := runtime.UserDefinedValue("ArrayRecord", map[string]runtime.Variant{"Items": destinationItems})
	file := ctx.openFiles[37]
	file.lastLoc = 9
	file.lastGetIncomplete = true

	if _, err := ctx.GetFileUDTRecord(37, 1, parent, destination); err == nil || !strings.Contains(err.Error(), "non-ASCII") {
		t.Fatalf("GetFileUDTRecord nested array decode error = %v, want non-ASCII failure", err)
	}
	if position, err := stream.Seek(0, io.SeekCurrent); err != nil || position != 0 {
		t.Fatalf("stream position after nested array decode failure = %d, %v; want 0", position, err)
	}
	if got, err := ctx.Loc(37); err != nil || got != 9 {
		t.Fatalf("Random Loc after nested array decode failure = %d, %v; want 9", got, err)
	}
	if !file.lastGetIncomplete {
		t.Fatal("nested array decode failure cleared prior incomplete-Get state")
	}

	gotItems, err := destination.Field("Items")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range destinations {
		got, err := gotItems.ArrayAt(item.indices)
		if err != nil {
			t.Fatal(err)
		}
		label, err := got.Field("Label")
		if err != nil {
			t.Fatal(err)
		}
		labelText, err := label.Text()
		if err != nil {
			t.Fatal(err)
		}
		code, err := got.Field("Code")
		if err != nil {
			t.Fatal(err)
		}
		codeValue, err := code.Int64()
		if err != nil {
			t.Fatal(err)
		}
		if labelText != item.label || codeValue != int64(item.code) {
			t.Errorf("Items%v = (%q, %d), want (%q, %d)", item.indices, labelText, codeValue, item.label, item.code)
		}
	}
}

func TestGetFileUDTRecordAllowsUnencodableDestinationStringValue(t *testing.T) {
	layout, err := NewVBAUDTLayout("Task", []VBAUDTFieldLayout{
		{Name: "Label", Kind: runtime.StringKind, Offset: 0, Size: 4, Encoding: "ASCII"},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, fs := newFileIOContext()
	fs.files["udt-string-get.dat"] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(34, "udt-string-get.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(34, layout.Size); err != nil {
		t.Fatal(err)
	}
	value := runtime.UserDefinedValue("Task", map[string]runtime.Variant{"Label": runtime.String("OK")})
	if err := ctx.PutFileUDTRecord(34, 1, layout, value); err != nil {
		t.Fatal(err)
	}

	// The destination's old value is output-only. Its non-ASCII content must
	// not prevent Get from replacing it with the valid on-disk ASCII value.
	destination := runtime.UserDefinedValue("Task", map[string]runtime.Variant{"Label": runtime.String("é")})
	got, err := ctx.GetFileUDTRecord(34, 1, layout, destination)
	if err != nil {
		t.Fatalf("GetFileUDTRecord rejected an unencodable old destination value: %v", err)
	}
	label, err := got.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	text, err := label.Text()
	if err != nil {
		t.Fatal(err)
	}
	if text != "OK  " {
		t.Fatalf("decoded Label = %q, want fixed-width %q", text, "OK  ")
	}
}


func TestVBAUDTDestinationShapeRejectsUnexpectedEnumMetadata(t *testing.T) {
	enumValue, err := runtime.Long(7).WithEnumType("Color", "project:module:Color")
	if err != nil {
		t.Fatal(err)
	}

	scalarLayout, err := NewVBAUDTLayout("PlainScalar", []VBAUDTFieldLayout{
		{Name: "Value", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	scalarDestination := runtime.UserDefinedValue("PlainScalar", map[string]runtime.Variant{
		"Value": enumValue,
	})
	if err := validateVBAUDTDestinationShapeSnapshot(scalarLayout, scalarDestination); err == nil {
		t.Fatal("expected Enum-tagged value to be rejected for plain Long field")
	}

	arrayLayout, err := NewVBAUDTLayout("PlainArray", []VBAUDTFieldLayout{
		{Name: "Values", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.LongKind,
			ArrayBounds: []runtime.ArrayBound{{Lower: 1, Upper: 2}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	arrayDestination, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, enumValue)
	if err != nil {
		t.Fatal(err)
	}
	arrayValue := runtime.UserDefinedValue("PlainArray", map[string]runtime.Variant{
		"Values": arrayDestination,
	})
	if err := validateVBAUDTDestinationShapeSnapshot(arrayLayout, arrayValue); err == nil {
		t.Fatal("expected Enum-tagged array default to be rejected for plain Long elements")
	}

	plainArray, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := plainArray.SetElement(1, enumValue); err != nil {
		t.Fatalf("SetElement(Enum) into unconstrained Long array: %v", err)
	}
	arrayValue = runtime.UserDefinedValue("PlainArray", map[string]runtime.Variant{
		"Values": plainArray,
	})
	if err := validateVBAUDTDestinationShapeSnapshot(arrayLayout, arrayValue); err == nil {
		t.Fatal("expected Enum-tagged actual array element to be rejected for plain Long elements")
	}

	// The same declaration-shape rule must recurse through nested UDT fields
	// and arrays of nested UDT values, not only inspect the outer UDT's fields.
	nestedLayout, err := NewVBAUDTLayout("NestedPlainLong", []VBAUDTFieldLayout{
		{Name: "Value", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	nestedEnum := runtime.UserDefinedValue("NestedPlainLong", map[string]runtime.Variant{
		"Value": enumValue,
	})
	nestedFieldLayout, err := NewVBAUDTLayout("NestedFieldContainer", []VBAUDTFieldLayout{
		{Name: "Child", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &nestedLayout},
	})
	if err != nil {
		t.Fatal(err)
	}
	nestedFieldDestination := runtime.UserDefinedValue("NestedFieldContainer", map[string]runtime.Variant{
		"Child": nestedEnum,
	})
	if err := validateVBAUDTDestinationShapeSnapshot(nestedFieldLayout, nestedFieldDestination); err == nil {
		t.Fatal("expected Enum-tagged nested Long field to be rejected")
	}

	nestedArrayLayout, err := NewVBAUDTLayout("NestedArrayContainer", []VBAUDTFieldLayout{
		{Name: "Children", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.UserDefinedKind,
			ArrayElementNested: &nestedLayout, ArrayBounds: []runtime.ArrayBound{{Lower: 1, Upper: 2}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	nestedPlain := runtime.UserDefinedValue("NestedPlainLong", map[string]runtime.Variant{"Value": runtime.Long(0)})
	nestedArray, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, nestedPlain)
	if err != nil {
		t.Fatal(err)
	}
	if err := nestedArray.SetArrayAt([]int64{2}, nestedEnum); err != nil {
		t.Fatal(err)
	}
	nestedArrayDestination := runtime.UserDefinedValue("NestedArrayContainer", map[string]runtime.Variant{
		"Children": nestedArray,
	})
	if err := validateVBAUDTDestinationShapeSnapshot(nestedArrayLayout, nestedArrayDestination); err == nil {
		t.Fatal("expected Enum-tagged nested array element to be rejected")
	}
}

func TestPutFileUDTRecordPropagatesPartialRecordWrite(t *testing.T) {
	providerErr := errors.New("partial UDT record write")
	layout, err := NewVBAUDTLayout("Pair", []VBAUDTFieldLayout{
		{Name: "Left", Kind: runtime.LongKind, Offset: 0},
		{Name: "Right", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, fs := newFileIOContext()
	path := "udt-put-partial.dat"
	fs.files[path] = &memoryVBAStream{data: make([]byte, layout.Size)}
	if err := ctx.OpenFileNumber(36, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(36, layout.Size); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[36]
	file.lastLoc = 9
	file.lastGetIncomplete = true
	file.stream = prefixWriteVBAStream{VBAFileStream: file.stream, writeErr: providerErr}
	value := runtime.UserDefinedValue("Pair", map[string]runtime.Variant{
		"Left": runtime.Long(0x01020304), "Right": runtime.Long(0x05060708),
	})

	err = ctx.PutFileUDTRecord(36, 1, layout, value)
	if !errors.Is(err, providerErr) {
		t.Fatalf("PutFileUDTRecord error = %v, want provider error", err)
	}
	if !strings.Contains(err.Error(), "write record 1: wrote 7 of 8 bytes") {
		t.Fatalf("PutFileUDTRecord error = %v, want record and byte-count context", err)
	}
	if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 61 {
		t.Fatalf("PutFileUDTRecord mapped error = %#v, want VBA 61", mapped)
	}
	if got, want := fs.files[path].data, []byte{4, 3, 2, 1, 8, 7, 6, 0}; !bytes.Equal(got, want) {
		t.Fatalf("partial UDT record bytes = %v, want %v", got, want)
	}
	if position, seekErr := fs.files[path].Seek(0, io.SeekCurrent); seekErr != nil || position != 7 {
		t.Fatalf("stream position after partial UDT Put = %d, %v; want 7", position, seekErr)
	}
	if got, locErr := ctx.Loc(36); locErr != nil || got != 9 {
		t.Fatalf("Random Loc after partial UDT Put = %d, %v; want prior record 9", got, locErr)
	}
	if !file.lastGetIncomplete {
		t.Fatal("partial UDT Put cleared the prior incomplete-Get state")
	}
}

func TestGetFileUDTRecordTruncatedRecordPreservesDestination(t *testing.T) {
	layout, err := NewVBAUDTLayout("Pair", []VBAUDTFieldLayout{
		{Name: "Left", Kind: runtime.LongKind, Offset: 0},
		{Name: "Right", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, fs := newFileIOContext()
	path := "udt-get-truncated.dat"
	fs.files[path] = &memoryVBAStream{data: []byte{1, 0, 0, 0, 2, 0}}
	if err := ctx.OpenFileNumber(35, path, VBAFileRandom, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(35, layout.Size); err != nil {
		t.Fatal(err)
	}
	destination := runtime.UserDefinedValue("Pair", map[string]runtime.Variant{
		"Left": runtime.Long(101), "Right": runtime.Long(202),
	})
	got, err := ctx.GetFileUDTRecord(35, 1, layout, destination)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("GetFileUDTRecord error = %v, want io.ErrUnexpectedEOF", err)
	}
	if got.Kind() != runtime.EmptyKind {
		t.Fatalf("GetFileUDTRecord returned partial value %v on truncated record", got)
	}
	for field, want := range map[string]int64{"Left": 101, "Right": 202} {
		value, fieldErr := destination.Field(field)
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		actual, valueErr := value.Int64()
		if valueErr != nil || actual != want {
			t.Fatalf("destination.%s = %d, %v; want %d", field, actual, valueErr, want)
		}
	}
	if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 62 {
		t.Fatalf("truncated UDT Get mapped error = %#v, want VBA 62", mapped)
	}
	if position, seekErr := fs.files[path].Seek(0, io.SeekCurrent); seekErr != nil || position != 6 {
		t.Fatalf("stream position after truncated UDT Get = %d, %v; want 6", position, seekErr)
	}
}



func TestVBAUDTLayoutCodecRevalidatesMutatedFixedArrayBounds(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	values, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	if err := values.SetArrayAt([]int64{-1}, runtime.Long(11)); err != nil {
		t.Fatal(err)
	}
	if err := values.SetArrayAt([]int64{0}, runtime.Long(22)); err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTLayout("MutableFixedArray", []VBAUDTFieldLayout{{
		Name: "Values", Kind: runtime.ArrayKind, Offset: 0,
		ArrayBounds: bounds, ElementKind: runtime.LongKind,
	}})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := layout.Encode(map[string]runtime.Variant{"Values": values})
	if err != nil {
		t.Fatalf("encode valid fixed array: %v", err)
	}

	// The layout is public and mutable; malformed bounds must be rejected
	// again at both codec boundaries before they can affect byte sizing.
	layout.Fields[0].ArrayBounds[0].Upper = math.MaxInt64
	if _, err := layout.Encode(map[string]runtime.Variant{"Values": values}); err == nil {
		t.Fatal("Encode accepted mutated out-of-range fixed array bounds")
	}
	if _, err := layout.Decode(encoded); err == nil {
		t.Fatal("Decode accepted mutated out-of-range fixed array bounds")
	}
}


func TestVBAUDTLayoutCodecRevalidatesMutatedNestedFixedArrayBounds(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: 1, Upper: 2}}
	values, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := values.SetArrayAt([]int64{1}, runtime.Long(11)); err != nil {
		t.Fatal(err)
	}
	if err := values.SetArrayAt([]int64{2}, runtime.Long(22)); err != nil {
		t.Fatal(err)
	}

	child, err := NewVBAUDTLayout("MutableNestedArray", []VBAUDTFieldLayout{{
		Name: "Values", Kind: runtime.ArrayKind, Offset: 0,
		ArrayBounds: bounds, ElementKind: runtime.LongKind,
	}})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := NewVBAUDTLayout("MutableNestedParent", []VBAUDTFieldLayout{{
		Name: "Child", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &child,
	}})
	if err != nil {
		t.Fatal(err)
	}
	childValue := runtime.UserDefinedValue("MutableNestedArray", map[string]runtime.Variant{
		"Values": values,
	})
	encoded, err := parent.Encode(map[string]runtime.Variant{"Child": childValue})
	if err != nil {
		t.Fatalf("encode valid nested fixed array: %v", err)
	}

	// Nested layout metadata is exported too. Revalidate it at both public
	// codec boundaries after a caller mutates the already-constructed layout.
	parent.Fields[0].Nested.Fields[0].ArrayBounds[0].Upper = math.MaxInt64
	if _, err := parent.Encode(map[string]runtime.Variant{"Child": childValue}); err == nil {
		t.Fatal("Encode accepted mutated nested out-of-range fixed array bounds")
	}
	if _, err := parent.Decode(encoded); err == nil {
		t.Fatal("Decode accepted mutated nested out-of-range fixed array bounds")
	}
}


func TestVBAUDTLayoutCodecRevalidatesMutatedNestedArrayElementBounds(t *testing.T) {
	innerBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	innerValues, err := runtime.ArrayWithBounds(innerBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := innerValues.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := innerValues.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	child, err := NewVBAUDTLayout("NestedArrayElement", []VBAUDTFieldLayout{{
		Name: "Values", Kind: runtime.ArrayKind, Offset: 0,
		ArrayBounds: innerBounds, ElementKind: runtime.LongKind,
	}})
	if err != nil {
		t.Fatal(err)
	}
	childValue := runtime.UserDefinedValue("NestedArrayElement", map[string]runtime.Variant{"Values": innerValues})
	outerBounds := []runtime.ArrayBound{{Lower: 1, Upper: 1}}
	children, err := runtime.ArrayWithBounds(outerBounds, childValue)
	if err != nil {
		t.Fatal(err)
	}
	if err := children.SetArrayAt([]int64{1}, childValue); err != nil {
		t.Fatal(err)
	}
	parent, err := NewVBAUDTLayout("NestedArrayElementContainer", []VBAUDTFieldLayout{{
		Name: "Children", Kind: runtime.ArrayKind, Offset: 0,
		ArrayBounds: outerBounds, ElementKind: runtime.UserDefinedKind, ArrayElementNested: &child,
	}})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := parent.Encode(map[string]runtime.Variant{"Children": children})
	if err != nil {
		t.Fatalf("encode valid nested UDT array: %v", err)
	}

	// ArrayElementNested is independently exported metadata and must be
	// recursively revalidated after callers mutate the constructed layout.
	parent.Fields[0].ArrayElementNested.Fields[0].ArrayBounds[0].Upper = math.MaxInt64
	if _, err := parent.Encode(map[string]runtime.Variant{"Children": children}); err == nil {
		t.Fatal("Encode accepted mutated nested array-element bounds")
	}
	if _, err := parent.Decode(encoded); err == nil {
		t.Fatal("Decode accepted mutated nested array-element bounds")
	}
}

func TestVBAUDTLayoutCodecRejectsMutatedNestedArrayElementSize(t *testing.T) {
	child, err := NewVBAUDTLayout("NestedSize", []VBAUDTFieldLayout{
		{Name: "Left", Kind: runtime.LongKind, Offset: 0},
		{Name: "Right", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	childValue := runtime.UserDefinedValue("NestedSize", map[string]runtime.Variant{
		"Left": runtime.Long(11), "Right": runtime.Long(22),
	})
	bounds := []runtime.ArrayBound{{Lower: 1, Upper: 1}}
	children, err := runtime.ArrayWithBounds(bounds, childValue)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTLayout("NestedSizeContainer", []VBAUDTFieldLayout{{
		Name: "Children", Kind: runtime.ArrayKind, Offset: 0,
		ArrayBounds: bounds, ElementKind: runtime.UserDefinedKind,
		ArrayElementNested: &child,
	}})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := layout.Encode(map[string]runtime.Variant{"Children": children})
	if err != nil {
		t.Fatalf("encode valid nested UDT array: %v", err)
	}

	// The nested record's public Size must still cover its final field after
	// construction. Otherwise array element slicing could truncate a child.
	layout.Fields[0].ArrayElementNested.Size = 4
	if _, err := layout.Encode(map[string]runtime.Variant{"Children": children}); err == nil {
		t.Fatal("Encode accepted nested array-element size smaller than its occupied field extent")
	}
	if _, err := layout.Decode(encoded); err == nil {
		t.Fatal("Decode accepted nested array-element size smaller than its occupied field extent")
	}
}

func TestVBAUDTLayoutCodecPreservesNestedTailPadding(t *testing.T) {
	child, err := NewVBAUDTLayout("PaddedChild", []VBAUDTFieldLayout{{
		Name: "Value", Kind: runtime.LongKind, Offset: 0,
	}})
	if err != nil {
		t.Fatal(err)
	}
	// Explicit tail padding is part of the declared ABI record size even
	// though no field occupies the final bytes.
	child.Size = 8

	parent, err := NewVBAUDTLayout("PaddedParent", []VBAUDTFieldLayout{{
		Name: "Child", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &child,
	}})
	if err != nil {
		t.Fatal(err)
	}
	value := runtime.UserDefinedValue("PaddedChild", map[string]runtime.Variant{
		"Value": runtime.Long(0x12345678),
	})
	encoded, err := parent.Encode(map[string]runtime.Variant{"Child": value})
	if err != nil {
		t.Fatalf("encode nested UDT with tail padding: %v", err)
	}
	if len(encoded) != 8 {
		t.Fatalf("encoded parent size = %d, want 8", len(encoded))
	}
	if !bytes.Equal(encoded[4:], []byte{0, 0, 0, 0}) {
		t.Fatalf("nested tail padding = %v, want zero-filled bytes", encoded[4:])
	}

	decoded, err := parent.Decode(encoded)
	if err != nil {
		t.Fatalf("decode nested UDT with tail padding: %v", err)
	}
	childValue, err := decoded["Child"].Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	got, err := childValue.Int64()
	if err != nil || got != 0x12345678 {
		t.Fatalf("decoded nested value = %d, %v; want %d", got, err, int64(0x12345678))
	}
}

func TestVBAUDTLayoutCodecPreservesNestedArrayElementTailPadding(t *testing.T) {
	child, err := NewVBAUDTLayout("PaddedArrayElement", []VBAUDTFieldLayout{{
		Name: "Value", Kind: runtime.LongKind, Offset: 0,
	}})
	if err != nil {
		t.Fatal(err)
	}
	child.Size = 8 // Four bytes of explicit tail padding per element.

	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	first := runtime.UserDefinedValue("PaddedArrayElement", map[string]runtime.Variant{
		"Value": runtime.Long(0x10203040),
	})
	second := runtime.UserDefinedValue("PaddedArrayElement", map[string]runtime.Variant{
		"Value": runtime.Long(0x506070),
	})
	elements, err := runtime.ArrayWithBounds(bounds, first)
	if err != nil {
		t.Fatal(err)
	}
	if err := elements.SetArrayAt([]int64{0}, second); err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTLayout("PaddedArrayContainer", []VBAUDTFieldLayout{{
		Name: "Items", Kind: runtime.ArrayKind, Offset: 0,
		ArrayBounds: bounds, ElementKind: runtime.UserDefinedKind,
		ArrayElementNested: &child,
	}})
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := layout.Encode(map[string]runtime.Variant{"Items": elements})
	if err != nil {
		t.Fatalf("encode nested UDT array with tail padding: %v", err)
	}
	if len(encoded) != 16 {
		t.Fatalf("encoded array size = %d, want 16", len(encoded))
	}
	for _, start := range []int{4, 12} {
		if !bytes.Equal(encoded[start:start+4], []byte{0, 0, 0, 0}) {
			t.Fatalf("nested array element padding at [%d:%d] = %v, want zero-filled bytes", start, start+4, encoded[start:start+4])
		}
	}

	decoded, err := layout.Decode(encoded)
	if err != nil {
		t.Fatalf("decode nested UDT array with tail padding: %v", err)
	}
	array := decoded["Items"]
	for index, want := range map[int64]int64{-1: 0x10203040, 0: 0x506070} {
		item, itemErr := array.ArrayAt([]int64{index})
		if itemErr != nil {
			t.Fatal(itemErr)
		}
		value, fieldErr := item.Field("Value")
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		got, valueErr := value.Int64()
		if valueErr != nil || got != want {
			t.Fatalf("Items(%d).Value = %d, %v; want %d", index, got, valueErr, want)
		}
	}
}

func TestVBAUDTLayoutCodecPreservesMultidimensionalNestedArrayElementLayout(t *testing.T) {
	child, err := NewVBAUDTLayout("MatrixCell", []VBAUDTFieldLayout{{
		Name: "Value", Kind: runtime.LongKind, Offset: 0,
	}})
	if err != nil {
		t.Fatal(err)
	}
	child.Size = 8 // Each nested record includes four bytes of tail padding.

	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 3}}
	defaultCell := runtime.UserDefinedValue("MatrixCell", map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	matrix, err := runtime.ArrayWithBounds(bounds, defaultCell)
	if err != nil {
		t.Fatal(err)
	}
	want := map[[2]int64]int64{
		{-1, 2}: 101, {-1, 3}: 102,
		{0, 2}: 201, {0, 3}: 202,
	}
	for indices, number := range want {
		cell := runtime.UserDefinedValue("MatrixCell", map[string]runtime.Variant{
			"Value": runtime.Long(int32(number)),
		})
		if err := matrix.SetArrayAt([]int64{indices[0], indices[1]}, cell); err != nil {
			t.Fatalf("set matrix cell %v: %v", indices, err)
		}
	}
	layout, err := NewVBAUDTLayout("MatrixContainer", []VBAUDTFieldLayout{{
		Name: "Cells", Kind: runtime.ArrayKind, Offset: 0,
		ArrayBounds: bounds, ElementKind: runtime.UserDefinedKind,
		ArrayElementNested: &child,
	}})
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := layout.Encode(map[string]runtime.Variant{"Cells": matrix})
	if err != nil {
		t.Fatalf("encode multidimensional nested UDT array: %v", err)
	}
	if len(encoded) != 32 {
		t.Fatalf("encoded matrix size = %d, want 32", len(encoded))
	}
	for element := 0; element < 4; element++ {
		start := element * 8
		if !bytes.Equal(encoded[start+4:start+8], []byte{0, 0, 0, 0}) {
			t.Fatalf("matrix element %d padding = %v, want four zero bytes", element, encoded[start+4:start+8])
		}
	}

	decoded, err := layout.Decode(encoded)
	if err != nil {
		t.Fatalf("decode multidimensional nested UDT array: %v", err)
	}
	decodedMatrix := decoded["Cells"]
	for indices, expected := range want {
		cell, cellErr := decodedMatrix.ArrayAt([]int64{indices[0], indices[1]})
		if cellErr != nil {
			t.Fatalf("read matrix cell %v: %v", indices, cellErr)
		}
		value, fieldErr := cell.Field("Value")
		if fieldErr != nil {
			t.Fatalf("read matrix cell %v Value: %v", indices, fieldErr)
		}
		got, valueErr := value.Int64()
		if valueErr != nil || got != expected {
			t.Fatalf("matrix cell %v Value = %d, %v; want %d", indices, got, valueErr, expected)
		}
	}
}
