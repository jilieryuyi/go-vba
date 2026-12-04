package govba

import (
	"testing"
	"time"
)

func TestPublicSessionRegistersAndInvokesClassObject(t *testing.T) {
	session := NewSession()
	source := `Private mValue As Long
Public Property Get Value() As Long
    Value = mValue
End Property
Public Property Let Value(newValue As Long)
    mValue = newValue
End Property
Public Function Add(amount As Long) As Long
    Add = mValue + amount
End Function`

	if err := session.RegisterClassModule("Counter", source); err != nil {
		t.Fatalf("register class: %v", err)
	}
	object, err := session.NewObject("Counter")
	if err != nil {
		t.Fatalf("create object: %v", err)
	}
	if object.VBATypeName() != "Counter" {
		t.Fatalf("type name = %q", object.VBATypeName())
	}
	objectValue := Object(object)
	roundTrip, err := objectValue.AsHostObject()
	if err != nil {
		t.Fatalf("unwrap public HostObject value: %v", err)
	}
	if roundTrip.VBATypeName() != "Counter" {
		t.Fatalf("round-trip object type = %q", roundTrip.VBATypeName())
	}
	if err := object.LetMember("Value", Long(40)); err != nil {
		t.Fatalf("set Value: %v", err)
	}
	value, err := object.ReadMember("Value")
	if err != nil {
		t.Fatalf("read Value: %v", err)
	}
	if got, err := value.Int64(); err != nil || got != 40 {
		t.Fatalf("Value = %d, err = %v; want 40", got, err)
	}
	result, err := object.InvokeMember("Add", []Value{Long(2)})
	if err != nil {
		t.Fatalf("invoke Add: %v", err)
	}
	if got, err := result.Int64(); err != nil || got != 42 {
		t.Fatalf("Add result = %d, err = %v; want 42", got, err)
	}
}

func TestPublicSessionReportsInvalidClassSource(t *testing.T) {
	session := NewSession()
	if err := session.RegisterClassModule("Broken", "Public Sub Work(\nEnd Sub"); err == nil {
		t.Fatal("expected malformed class source to fail")
	}
}

func TestPublicAssignmentKindValidation(t *testing.T) {
	if _, err := AssignmentKind(99).internal(); err == nil {
		t.Fatal("expected invalid assignment kind error")
	}
}

func TestPublicValuePreservesArrayBoundsAndElements(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: 3, Upper: 4},
	}, Long(0))
	if err != nil {
		t.Fatalf("allocate array: %v", err)
	}
	if err := value.SetArrayAt([]int64{2, 4}, Long(99)); err != nil {
		t.Fatalf("set array element: %v", err)
	}
	got, err := value.ArrayAt([]int64{2, 4})
	if err != nil {
		t.Fatalf("read array element: %v", err)
	}
	if number, err := got.Int64(); err != nil || number != 99 {
		t.Fatalf("array value = %d, err = %v; want 99", number, err)
	}
	bounds, err := value.ArrayBounds()
	if err != nil || len(bounds) != 2 || bounds[0].Lower != 1 || bounds[1].Upper != 4 {
		t.Fatalf("array bounds = %#v, err = %v", bounds, err)
	}
}

func TestPublicValueExposesDateAndUDTFields(t *testing.T) {
	fields := UserDefinedValue("Record", map[string]Value{"Count": Long(7)})
	got, err := fields.Fields()
	if err != nil {
		t.Fatalf("read UDT fields: %v", err)
	}
	if number, err := got["Count"].Int64(); err != nil || number != 7 {
		t.Fatalf("UDT field = %d, err = %v; want 7", number, err)
	}

	date := Date(time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC))
	if value, err := date.Time(); err != nil || value.Year() != 2026 || value.Month() != time.December {
		t.Fatalf("date = %v, err = %v", value, err)
	}
}
