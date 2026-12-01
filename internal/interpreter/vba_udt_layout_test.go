package interpreter

import (
	"bytes"
	"testing"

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
