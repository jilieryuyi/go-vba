package govba_test

import (
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

func TestHostArrayArgumentMetadataValidate(t *testing.T) {
	tests := []struct {
		name    string
		metadata govba.HostArrayArgumentMetadata
		wantErr bool
	}{
		{
			name: "allocated dynamic array",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Bounds: []govba.ArrayBound{{Lower: -2, Upper: 4}},
			},
		},
		{
			name: "unallocated dynamic array",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
			},
		},
		{
			name: "fixed array without bounds",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Fixed: true,
			},
			wantErr: true,
		},
		{
			name: "invalid inclusive bounds",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Bounds: []govba.ArrayBound{{Lower: 3, Upper: 2}},
			},
			wantErr: true,
		},
		{
			name: "object identity without type name",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Nothing(),
				ObjectTypeIdentity: "project.range",
			},
			wantErr: true,
		},
		{
			name: "object type without declaration identity",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Nothing(),
				ObjectTypeName: "Range",
			},
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.metadata.Validate()
			if (err != nil) != test.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestHostArrayArgumentMetadataCloneOwnsBounds(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{
		ElementDefault: govba.Long(0),
		Bounds: []govba.ArrayBound{{Lower: -1, Upper: 3}},
	}
	cloned := metadata.Clone()
	cloned.Bounds[0].Lower = 100
	if metadata.Bounds[0].Lower != -1 {
		t.Fatalf("mutating cloned metadata changed source lower bound to %d", metadata.Bounds[0].Lower)
	}
}
