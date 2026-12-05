package govba_test

import (
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

func TestHostArrayArgumentMetadataValidateValue(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{
		ElementDefault: govba.Long(0),
		Bounds: []govba.ArrayBound{{Lower: -2, Upper: 2}},
	}
	value, err := govba.ArrayWithBounds(metadata.Bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := metadata.ValidateValue(value); err != nil {
		t.Fatalf("matching array value rejected: %v", err)
	}

	tests := []struct {
		name  string
		value govba.Value
	}{
		{
			name: "non-array value",
			value: govba.Empty(),
		},
		{
			name: "different bounds",
			value: mustPublicHostArray(t, []govba.ArrayBound{{Lower: 0, Upper: 4}}, govba.Long(0)),
		},
		{
			name: "different element subtype",
			value: mustPublicHostArray(t, metadata.Bounds, govba.String("")),
		},
		{
			name: "different scalar element default",
			value: mustPublicHostArray(t, metadata.Bounds, govba.Long(1)),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := metadata.ValidateValue(test.value); err == nil {
				t.Fatal("accepted value inconsistent with Host array metadata")
			}
		})
	}
}

func TestHostArrayArgumentMetadataValidateUnallocatedArrayValue(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0)}
	value := govba.UnallocatedArrayWithDefault(govba.Long(0))
	if err := metadata.ValidateValue(value); err != nil {
		t.Fatalf("matching unallocated dynamic array rejected: %v", err)
	}
}

func mustPublicHostArray(t *testing.T, bounds []govba.ArrayBound, initial govba.Value) govba.Value {
	t.Helper()
	value, err := govba.ArrayWithBounds(bounds, initial)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestHostArrayArgumentMetadataValidateValueRejectsInvalidMetadata(t *testing.T) {
	value := mustPublicHostArray(t, []govba.ArrayBound{{Lower: 0, Upper: 1}}, govba.Long(0))
	tests := []struct {
		name     string
		metadata govba.HostArrayArgumentMetadata
	}{
		{
			name: "fixed array without bounds",
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Fixed: true},
		},
		{
			name: "invalid bounds",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Bounds: []govba.ArrayBound{{Lower: 2, Upper: 1}},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.metadata.ValidateValue(value); err == nil {
				t.Fatal("accepted invalid metadata while validating an array value")
			}
		})
	}
}

func TestHostArrayArgumentMetadataValidateValueIsReadOnly(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{
		ElementDefault: govba.Long(0),
		Bounds: []govba.ArrayBound{{Lower: -1, Upper: 1}},
	}
	value := mustPublicHostArray(t, metadata.Bounds, govba.Long(0))
	beforeValue := value.Clone()
	beforeMetadata := metadata.Clone()
	if err := metadata.ValidateValue(value); err != nil {
		t.Fatal(err)
	}
	beforeBounds, _ := beforeValue.ArrayBounds()
	afterBounds, _ := value.ArrayBounds()
	beforeElements, _ := beforeValue.Elements()
	afterElements, _ := value.Elements()
	if len(beforeBounds) != len(afterBounds) || len(beforeElements) != len(afterElements) {
		t.Fatal("ValidateValue changed array shape")
	}
	for i := range beforeBounds {
		if beforeBounds[i] != afterBounds[i] {
			t.Fatal("ValidateValue changed array bounds")
		}
	}
	for i := range beforeElements {
		beforeNumber, beforeErr := beforeElements[i].Int64()
		afterNumber, afterErr := afterElements[i].Int64()
		if beforeErr != nil || afterErr != nil || beforeNumber != afterNumber {
			t.Fatal("ValidateValue changed array contents")
		}
	}
	if len(metadata.Bounds) != len(beforeMetadata.Bounds) ||
		metadata.Bounds[0] != beforeMetadata.Bounds[0] ||
		metadata.ElementDefault.Kind() != beforeMetadata.ElementDefault.Kind() {
		t.Fatal("ValidateValue mutated the supplied metadata")
	}
}
