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
	udt := UserDefinedValueWithIdentity("Record", "record-id", map[string]Variant{"Value": Long(1)})
	if _, err := VariantToAutomationValue(udt); err == nil {
		t.Fatal("expected unsupported UDT conversion error")
	}
}


func TestAutomationValueValidateRejectsMalformedPayloads(t *testing.T) {
	tests := []struct {
		name string
		value AutomationValue
	}{
		{name: "scalar with bounds", value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7), Bounds: []ArrayBound{{Lower: 0, Upper: 0}}}},
		{name: "empty with payload", value: AutomationValue{VARTYPE: AutomationVTEmpty, Value: int32(1)}},
		{name: "wrong scalar payload", value: AutomationValue{VARTYPE: AutomationVTI4, Value: int64(7)}},
		{name: "array count mismatch", value: AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant, Value: []AutomationValue{}, Bounds: []ArrayBound{{Lower: 0, Upper: 1}}}},
		{name: "array without bounds", value: AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant, Value: []AutomationValue{{VARTYPE: AutomationVTEmpty}}}},
		{name: "unsupported typed array", value: AutomationValue{VARTYPE: AutomationVTArray | AutomationVTI4, Value: []AutomationValue{}, Bounds: []ArrayBound{{Lower: 0, Upper: -1}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.value.Validate(); err == nil {
				t.Fatal("Validate accepted malformed Automation value")
			}
			if _, err := AutomationValueToVariant(test.value); err == nil {
				t.Fatal("AutomationValueToVariant accepted malformed Automation value")
			}
		})
	}
}

func TestAutomationValueValidateBoundsNestedVariantDepth(t *testing.T) {
	value := AutomationValue{VARTYPE: AutomationVTEmpty}
	for i := 0; i < maxAutomationVariantDepth+2; i++ {
		value = AutomationValue{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Value: []AutomationValue{value},
			Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		}
	}
	if err := value.Validate(); err == nil {
		t.Fatal("Validate accepted excessive nested SAFEARRAY depth")
	}
	if _, err := AutomationValueToVariant(value); err == nil {
		t.Fatal("AutomationValueToVariant accepted excessive nested SAFEARRAY depth")
	}
}

func TestVariantToAutomationValueRejectsExcessiveNestedArrayDepth(t *testing.T) {
	value := Long(1)
	for i := 0; i < maxAutomationVariantDepth+2; i++ {
		var err error
		value, err = ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, value)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := VariantToAutomationValue(value); err == nil {
		t.Fatal("VariantToAutomationValue accepted excessive nested array depth")
	}
}


func TestUnallocatedArrayAutomationRoundTripPreservesUnallocatedState(t *testing.T) {
	value := UnallocatedArray()
	encoded, err := VariantToAutomationValue(value)
	if err != nil {
		t.Fatal(err)
	}
	if encoded.VARTYPE != AutomationVTArray|AutomationVTVariant {
		t.Fatalf("VARTYPE=%#x, want VT_ARRAY|VT_VARIANT", encoded.VARTYPE)
	}
	if encoded.Value == nil {
		t.Fatal("unallocated array payload must be an empty AutomationValue slice, not nil")
	}
	items, ok := encoded.Value.([]AutomationValue)
	if !ok || len(items) != 0 {
		t.Fatalf("unallocated array payload=%#v, want empty []AutomationValue", encoded.Value)
	}
	if len(encoded.Bounds) != 0 {
		t.Fatalf("unallocated array bounds=%v, want no dimensions", encoded.Bounds)
	}
	decoded, err := AutomationValueToVariant(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Kind() != ArrayKind || decoded.IsArrayAllocated() {
		t.Fatalf("decoded array kind=%v allocated=%v, want unallocated Array", decoded.Kind(), decoded.IsArrayAllocated())
	}
}
