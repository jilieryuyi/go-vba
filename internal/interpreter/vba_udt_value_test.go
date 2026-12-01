package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestVBAUDTValueLayoutRoundTrip(t *testing.T) {
	layout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
		{Name: "Y", Kind: runtime.DoubleKind, Offset: 8},
	})
	if err != nil {
		t.Fatal(err)
	}
	value := runtime.UserDefinedValue("Point", map[string]runtime.Variant{
		"X": runtime.Long(12),
		"Y": runtime.Double(3.5),
	})
	data, err := EncodeVBAUDTValue(layout, value)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeVBAUDTValue(layout, data)
	if err != nil {
		t.Fatal(err)
	}
	name, _ := decoded.UserDefinedTypeName()
	if name != "Point" {
		t.Fatalf("decoded type = %q, want Point", name)
	}
	x, err := decoded.Field("x")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := x.Int64(); got != 12 {
		t.Fatalf("decoded X = %d, want 12", got)
	}
	y, err := decoded.Field("Y")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := y.Float64(); got != 3.5 {
		t.Fatalf("decoded Y = %v, want 3.5", got)
	}
}

func TestVBAUDTValueLayoutRejectsMismatchedTypeAndFields(t *testing.T) {
	layout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EncodeVBAUDTValue(layout, runtime.UserDefinedValue("Other", map[string]runtime.Variant{"X": runtime.Long(1)})); err == nil {
		t.Fatal("expected mismatched UDT type error")
	}
	if _, err := EncodeVBAUDTValue(layout, runtime.UserDefinedValue("Point", map[string]runtime.Variant{"Y": runtime.Long(1)})); err == nil {
		t.Fatal("expected missing field error")
	}
}
