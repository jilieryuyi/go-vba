package interpreter

import (
	"encoding/binary"
	"math/big"
	"testing"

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
	if _, err := encodeVBAFileVariant(runtime.ObjectValue(struct{}{}), true); err == nil {
		t.Fatal("expected object Variant to be rejected")
	}
}

func TestVBAFileVariantErrorPayloadRoundTrip(t *testing.T) {
	value := runtime.ErrorValue(int32(uint32(0x800A0005)))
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
