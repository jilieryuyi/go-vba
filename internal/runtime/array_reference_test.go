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


func TestArrayArgumentMetadataValidatesObjectElementDeclaration(t *testing.T) {
	valid := ArrayArgumentMetadata{
		ElementDefault: Nothing(),
		Fixed: true,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		ObjectTypeName: "Range",
		ObjectTypeIdentity: "project-a:module-a:Range",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid object array metadata rejected: %v", err)
	}

	tests := []struct {
		name string
		change func(*ArrayArgumentMetadata)
	}{
		{
			name: "missing declaration identity",
			change: func(m *ArrayArgumentMetadata) { m.ObjectTypeIdentity = "" },
		},
		{
			name: "non-Nothing element default",
			change: func(m *ArrayArgumentMetadata) { m.ElementDefault = String("not Nothing") },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			metadata := valid.Clone()
			test.change(&metadata)
			if err := metadata.Validate(); err == nil {
				t.Fatal("expected invalid object array metadata")
			}
		})
	}
}


// ElementDefault may carry a project-scoped declaration identity. The
// metadata identity must not silently describe a different Enum or UDT.
func TestArrayArgumentMetadataRejectsConflictingElementDeclarationIdentity(t *testing.T) {
	enumDefault, err := Long(0).WithEnumType("Mode", "project-a:module-a:Mode")
	if err != nil {
		t.Fatal(err)
	}
	udtDefault := UserDefinedValueWithIdentity("Record", "project-a:module-a:Record", map[string]Variant{
		"Value": Long(0),
	})

	tests := []struct {
		name string
		metadata ArrayArgumentMetadata
	}{
		{
			name: "Enum identity mismatch",
			metadata: ArrayArgumentMetadata{
				ElementDefault: enumDefault,
				ElementTypeIdentity: "project-b:module-b:Mode",
			},
		},
		{
			name: "UDT identity mismatch",
			metadata: ArrayArgumentMetadata{
				ElementDefault: udtDefault,
				ElementTypeIdentity: "project-b:module-b:Record",
			},
		},
		{
			name: "Enum identity omitted",
			metadata: ArrayArgumentMetadata{ElementDefault: enumDefault},
		},
		{
			name: "UDT identity omitted",
			metadata: ArrayArgumentMetadata{ElementDefault: udtDefault},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.metadata.Validate(); err == nil {
				t.Fatal("expected conflicting declaration identity to be rejected")
			}
		})
	}
}

func TestArrayArgumentMetadataAcceptsMatchingElementDeclarationIdentity(t *testing.T) {
	enumDefault, err := Long(0).WithEnumType("Mode", "project-a:module-a:Mode")
	if err != nil {
		t.Fatal(err)
	}
	udtIdentity := "project-a:module-a:Record"
	udtDefault := UserDefinedValueWithIdentity("Record", udtIdentity, map[string]Variant{
		"Value": Long(0),
	})
	for _, metadata := range []ArrayArgumentMetadata{
		{ElementDefault: enumDefault, ElementTypeIdentity: "project-a:module-a:Mode"},
		{ElementDefault: udtDefault, ElementTypeIdentity: udtIdentity},
	} {
		if err := metadata.Validate(); err != nil {
			t.Fatalf("matching declaration identity rejected: %v", err)
		}
	}
}


// Identity-less declaration values remain available to legacy adapters. The
// interpreter performs the stronger project-scoped check when binding a
// concrete Enum/UDT parameter.
func TestArrayArgumentMetadataKeepsIdentitylessLegacyDefaultsCompatible(t *testing.T) {
	legacyUDT := UserDefinedValue("Record", map[string]Variant{
		"Value": Long(0),
	})
	for _, metadata := range []ArrayArgumentMetadata{
		{ElementDefault: Long(0)},
		{ElementDefault: legacyUDT},
	} {
		if err := metadata.Validate(); err != nil {
			t.Fatalf("identity-less legacy element default rejected: %v", err)
		}
	}
}

// Array metadata is retained across Host ByRef staging and rollback. Its
// element default can itself be a structured value, so Clone must isolate
// nested UDT fields as well as the bounds slice.
func TestArrayArgumentMetadataCloneIsolatesNestedUDTDefault(t *testing.T) {
	const identity = "project-a:module-a:Record"
	metadata := ArrayArgumentMetadata{
		ElementDefault: UserDefinedValueWithIdentity("Record", identity, map[string]Variant{
			"Count": Long(7),
			"Label": String("original"),
		}),
		Bounds: []ArrayBound{{Lower: -1, Upper: 2}},
		ElementTypeIdentity: identity,
	}

	cloned := metadata.Clone()
	if err := cloned.ElementDefault.SetField("Count", Long(99)); err != nil {
		t.Fatalf("mutate cloned UDT default: %v", err)
	}
	if err := cloned.ElementDefault.SetField("Label", String("changed")); err != nil {
		t.Fatalf("mutate cloned UDT string field: %v", err)
	}
	cloned.Bounds[0].Lower = 10

	count, err := metadata.ElementDefault.Field("Count")
	if err != nil {
		t.Fatalf("read original UDT Count: %v", err)
	}
	if got, err := count.Int64(); err != nil || got != 7 {
		t.Fatalf("original UDT Count = %v, %v; want 7", count, err)
	}
	label, err := metadata.ElementDefault.Field("Label")
	if err != nil {
		t.Fatalf("read original UDT Label: %v", err)
	}
	if got, err := label.StringValue(); err != nil || got != "original" {
		t.Fatalf("original UDT Label = %q, %v; want original", got, err)
	}
	if metadata.Bounds[0].Lower != -1 {
		t.Fatalf("Clone shared bounds storage: original lower = %d, want -1", metadata.Bounds[0].Lower)
	}
	if metadata.ElementTypeIdentity != identity {
		t.Fatalf("Clone changed element declaration identity: %q", metadata.ElementTypeIdentity)
	}
}
