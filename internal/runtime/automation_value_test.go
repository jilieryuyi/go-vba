package runtime

import (
	"math/big"
	"testing"
	"time"
)

func TestVariantAutomationValueScalarRoundTrips(t *testing.T) {
	date := time.Date(2026, 12, 5, 10, 30, 0, 0, time.UTC)
	decimal, _ := Decimal(big.NewRat(12345, 100))
	tests := []struct{name string; value Variant; want AutomationVARTYPE}{
		{"empty", Empty(), AutomationVTEmpty},
		{"null", Null(), AutomationVTNull},
		{"missing", Missing(), AutomationVTError},
		{"error", ErrorValue(2042), AutomationVTError},
		{"boolean", Boolean(true), AutomationVTBool},
		{"byte", Byte(255), AutomationVTUI1},
		{"integer", Integer(-12), AutomationVTI2},
		{"long", Long(123456), AutomationVTI4},
		{"longlong", LongLong(1<<40), AutomationVTI8},
		{"single", Single(1.25), AutomationVTR4},
		{"double", Double(2.5), AutomationVTR8},
		{"currency", Currency(123456), AutomationVTCurrency},
		{"decimal", decimal, AutomationVTDecimal},
		{"date", Date(date), AutomationVTDate},
		{"string", String("hello"), AutomationVTBSTR},
		{"nothing", Nothing(), AutomationVTDispatch},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := VariantToAutomationValue(test.value)
			if err != nil { t.Fatal(err) }
			if encoded.VARTYPE != test.want { t.Fatalf("VARTYPE=%#x want %#x", encoded.VARTYPE, test.want) }
			decoded, err := AutomationValueToVariant(encoded)
			if err != nil { t.Fatal(err) }
			if decoded.Kind() != test.value.Kind() { t.Fatalf("kind=%v want %v", decoded.Kind(), test.value.Kind()) }
		})
	}
}

func TestVariantAutomationValueArrayRoundTripPreservesBounds(t *testing.T) {
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}, {Lower: -1, Upper: 0}}, Empty())
	if err != nil { t.Fatal(err) }
	_ = array.SetArrayAt([]int64{1, -1}, String("a"))
	_ = array.SetArrayAt([]int64{1, 0}, Long(2))
	_ = array.SetArrayAt([]int64{2, -1}, Boolean(true))
	_ = array.SetArrayAt([]int64{2, 0}, Null())
	encoded, err := VariantToAutomationValue(array)
	if err != nil { t.Fatal(err) }
	decoded, err := AutomationValueToVariant(encoded)
	if err != nil { t.Fatal(err) }
	bounds, err := decoded.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 2 || bounds[0] != (ArrayBound{Lower:1, Upper:2}) || bounds[1] != (ArrayBound{Lower:-1, Upper:0}) {
		t.Fatalf("bounds = %#v", bounds)
	}
	for _, index := range [][]int64{{1,-1},{1,0},{2,-1},{2,0}} {
		if _, err := decoded.ArrayAt(index); err != nil { t.Fatalf("ArrayAt(%v): %v", index, err) }
	}
}

func TestAutomationValueRejectsByRefAndMalformedPayload(t *testing.T) {
	if _, err := AutomationValueToVariant(AutomationValue{VARTYPE: AutomationVTByRef | AutomationVTI4, Value: int32(1)}); err == nil {
		t.Fatal("expected ByRef conversion to require reference adapter")
	}
	if _, err := AutomationValueToVariant(AutomationValue{VARTYPE: AutomationVTI4, Value: "not an integer"}); err == nil {
		t.Fatal("expected malformed VT_I4 payload rejection")
	}
}

func TestVariantToAutomationValueRejectsUnsupportedVBAOnlyKind(t *testing.T) {
	udt, err := UserDefinedValueWithIdentity("Record", "record-id", map[string]Variant{"Value": Long(1)})
	if err != nil { t.Fatal(err) }
	if _, err := VariantToAutomationValue(udt); err == nil {
		t.Fatal("expected unsupported UDT conversion error")
	}
}
