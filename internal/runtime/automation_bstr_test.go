package runtime

import (
	"reflect"
	"testing"
)

func TestAutomationBSTRPreservesCountedUTF16Payload(t *testing.T) {
	input := "A\x00中🙂Z"
	value := NewAutomationBSTR(input)
	if got := value.String(); got != input {
		t.Fatalf("decoded=%q want %q", got, input)
	}
	if value.Len() != 6 {
		t.Fatalf("UTF-16 length=%d want 6", value.Len())
	}
	if value.Units[1] != 0 {
		t.Fatal("embedded NUL was not preserved")
	}
}

func TestAutomationBSTRCloneOwnsIndependentStorage(t *testing.T) {
	value := NewAutomationBSTR("hello")
	clone := value.Clone()
	clone.Units[0] = 'H'
	if value.String() != "hello" || clone.String() != "Hello" {
		t.Fatalf("original=%q clone=%q", value.String(), clone.String())
	}
}

func TestAutomationBSTRAutomationValueRoundTrip(t *testing.T) {
	input := "BSTR\x00内容"
	encoded, err := AutomationValueToBSTR(AutomationValue{VARTYPE: AutomationVTBSTR, Value: input})
	if err != nil {
		t.Fatal(err)
	}
	decoded := BSTRToAutomationValue(encoded)
	if decoded.VARTYPE != AutomationVTBSTR {
		t.Fatalf("decoded=%#v", decoded)
	}
	decodedBSTR, ok := decoded.Value.(AutomationBSTR)
	if !ok || decodedBSTR.String() != input {
		t.Fatalf("decoded BSTR=%#v", decoded.Value)
	}
	if _, err := AutomationValueToBSTR(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)}); err == nil {
		t.Fatal("expected non-BSTR VARTYPE rejection")
	}
	if _, err := AutomationValueToBSTR(AutomationValue{VARTYPE: AutomationVTBSTR, Value: []uint16{65}}); err == nil {
		t.Fatal("expected malformed BSTR payload rejection")
	}
}

func TestAutomationBSTRClonePreservesEmptyAndNilShape(t *testing.T) {
	var nilValue AutomationBSTR
	emptyValue := NewAutomationBSTR("")
	if nilValue.Len() != 0 || emptyValue.Len() != 0 {
		t.Fatal("empty BSTR length must be zero")
	}
	if !reflect.DeepEqual(nilValue.Clone().Units, []uint16(nil)) {
		t.Fatal("nil payload clone should remain nil")
	}
	if emptyValue.Clone().Units == nil {
		t.Fatal("constructed empty payload should preserve allocated empty slice")
	}
}

func TestVariantAutomationBSTRRoundTrip(t *testing.T) {
	input := String("Excel\x00对象🙂")
	bstr, err := VariantToAutomationBSTR(input)
	if err != nil {
		t.Fatal(err)
	}
	decoded := AutomationBSTRToVariant(bstr)
	got, err := decoded.Text()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := input.Text()
	if got != want {
		t.Fatalf("decoded=%q want %q", got, want)
	}
}


func TestVariantPreservesIsolatedSurrogatesAcrossCloneAndBSTR(t *testing.T) {
	input := []uint16{0x0041, 0xD83D, 0xDE00, 0x0042}
	value := StringFromUTF16(input)
	clone := value.Clone()
	units, err := clone.TextUTF16()
	if err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(units, input) { t.Fatalf("clone UTF-16=%#v want %#v", units, input) }

	highOnly := StringFromUTF16([]uint16{0xD83D})
	highClone := highOnly.Clone()
	highUnits, err := highClone.TextUTF16()
	if err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(highUnits, []uint16{0xD83D}) { t.Fatalf("isolated high surrogate=%#v", highUnits) }

	bstr, err := VariantToAutomationBSTR(highClone)
	if err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(bstr.Units, []uint16{0xD83D}) { t.Fatalf("BSTR units=%#v", bstr.Units) }
	roundTrip := AutomationBSTRToVariant(bstr)
	roundTripUnits, err := roundTrip.TextUTF16()
	if err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(roundTripUnits, []uint16{0xD83D}) { t.Fatalf("round-trip units=%#v", roundTripUnits) }
}


func TestAutomationValueBSTRPreservesUnpairedSurrogateUnits(t *testing.T) {
	units := []uint16{'A', 0xD800, 0, 'Z'}
	value := StringFromUTF16(units)
	encoded, err := VariantToAutomationValue(value)
	if err != nil {
		t.Fatal(err)
	}
	payload, ok := encoded.Value.(AutomationBSTR)
	if !ok {
		t.Fatalf("VT_BSTR payload type=%T, want AutomationBSTR", encoded.Value)
	}
	if !reflect.DeepEqual(payload.Units, units) {
		t.Fatalf("encoded UTF-16=%#v want %#v", payload.Units, units)
	}

	clone, err := CloneOwnedAutomationValue(encoded)
	if err != nil {
		t.Fatal(err)
	}
	clonedPayload, ok := clone.Value.(AutomationBSTR)
	if !ok {
		t.Fatalf("cloned VT_BSTR payload type=%T", clone.Value)
	}
	clonedPayload.Units[0] = 'B'
	if payload.Units[0] != 'A' {
		t.Fatal("cloning AutomationValue did not copy BSTR storage")
	}

	decoded, err := AutomationValueToVariant(encoded)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decoded.TextUTF16()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, units) {
		t.Fatalf("decoded UTF-16=%#v want %#v", got, units)
	}
}
