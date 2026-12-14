package runtime

import "testing"

func TestArrayArgumentMetadataValidateValueChecksScalarDefault(t *testing.T) {
	bounds := []ArrayBound{{Lower: 0, Upper: 1}}
	value, err := ArrayWithBounds(bounds, Long(1))
	if err != nil {
		t.Fatal(err)
	}
	metadata := ArrayArgumentMetadata{ElementDefault: Long(0), Bounds: bounds}
	if err := metadata.ValidateValue(value); err == nil {
		t.Fatal("accepted array whose scalar element default differs from metadata")
	}

	matching, err := ArrayWithBounds(bounds, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := metadata.ValidateValue(matching); err != nil {
		t.Fatalf("matching scalar element default rejected: %v", err)
	}
}

func TestArrayArgumentMetadataValidateValueChecksNestedUDTArrayShape(t *testing.T) {
	expectedChildren, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	actualChildren, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	expectedParent := UserDefinedValueWithIdentity("Parent", "project.Parent", map[string]Variant{
		"Children": expectedChildren,
	})
	actualParent := UserDefinedValueWithIdentity("Parent", "project.Parent", map[string]Variant{
		"Children": actualChildren,
	})
	outerBounds := []ArrayBound{{Lower: 0, Upper: 0}}
	value, err := ArrayWithBounds(outerBounds, actualParent)
	if err != nil {
		t.Fatal(err)
	}
	metadata := ArrayArgumentMetadata{ElementDefault: expectedParent, Bounds: outerBounds}
	if err := metadata.ValidateValue(value); err == nil {
		t.Fatal("accepted UDT array with nested array field bounds drift")
	}
}

func TestArrayArgumentMetadataValidateValueAcceptsUDTDataWithMatchingShape(t *testing.T) {
	expectedParent := UserDefinedValueWithIdentity("Parent", "project.Parent", map[string]Variant{
		"Count": Long(0),
		"Name": String(""),
	})
	actualParent := UserDefinedValueWithIdentity("Parent", "project.Parent", map[string]Variant{
		"Count": Long(42),
		"Name": String("changed"),
	})
	bounds := []ArrayBound{{Lower: -1, Upper: 0}}
	value, err := ArrayWithBounds(bounds, actualParent)
	if err != nil {
		t.Fatal(err)
	}
	metadata := ArrayArgumentMetadata{
		ElementDefault:      expectedParent,
		Bounds:              bounds,
		ElementTypeIdentity: "project.Parent",
	}
	if err := metadata.ValidateValue(value); err != nil {
		t.Fatalf("matching UDT declaration shape rejected due to field data: %v", err)
	}
}
