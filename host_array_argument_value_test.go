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
	value, err := govba.ArrayWithBounds(nil, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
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
