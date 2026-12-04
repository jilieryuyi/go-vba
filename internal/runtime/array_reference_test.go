package runtime

import "testing"

func TestArrayArgumentMetadataValidatesAndClonesBounds(t *testing.T) {
	metadata := ArrayArgumentMetadata{
		ElementDefault: Long(0),
		Fixed: true,
		Bounds: []ArrayBound{{Lower: -2, Upper: 3}, {Lower: 1, Upper: 4}},
		ElementTypeIdentity: "project-a:module-a:Long",
	}
	if err := metadata.Validate(); err != nil {
		t.Fatalf("valid metadata rejected: %v", err)
	}
	cloned := metadata.Clone()
	cloned.Bounds[0].Lower = 99
	if metadata.Bounds[0].Lower != -2 {
		t.Fatalf("Clone shared bounds storage: original lower = %d", metadata.Bounds[0].Lower)
	}
	if cloned.ElementDefault.Kind() != LongKind {
		t.Fatalf("cloned element default kind = %v, want Long", cloned.ElementDefault.Kind())
	}
}

func TestArrayArgumentMetadataAllowsUnallocatedDynamicArray(t *testing.T) {
	metadata := ArrayArgumentMetadata{ElementDefault: String(""), Fixed: false}
	if err := metadata.Validate(); err != nil {
		t.Fatalf("unallocated dynamic metadata rejected: %v", err)
	}
}

func TestArrayArgumentMetadataRejectsInvalidDeclarationShape(t *testing.T) {
	tests := []struct {
		name string
		metadata ArrayArgumentMetadata
	}{
		{name: "fixed without bounds", metadata: ArrayArgumentMetadata{ElementDefault: Long(0), Fixed: true}},
		{name: "array element default", metadata: ArrayArgumentMetadata{ElementDefault: Array(nil)}},
		{name: "missing element default", metadata: ArrayArgumentMetadata{ElementDefault: Missing()}},
		{name: "invalid bounds", metadata: ArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 4, Upper: 2}}}},
		{name: "bounds exceed runtime limit", metadata: ArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: maxArrayElements}}}},
		{name: "object identity without type", metadata: ArrayArgumentMetadata{ElementDefault: Nothing(), ObjectTypeIdentity: "project-a:class-a"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.metadata.Validate(); err == nil {
				t.Fatal("expected invalid array metadata")
			}
		})
	}
}

