package semantic

import "testing"

func TestTypeRegistryOwnsUDTArrayDescriptorSnapshots(t *testing.T) {
	variant := ResolvedType{Name: "Variant", Kind: VariantType}
	resolved := ResolvedType{
		Name: "Record", Kind: UserDefinedType,
		ProjectIdentity: "project-a", ModuleName: "Types",
	}
	array := &ArrayTypeDescriptor{
		Element: variant, Rank: 1,
		Bounds: []ArrayDimension{{Lower: 1, Upper: 4}},
		Dynamic: true,
	}
	input := TypeDescriptor{
		Resolved: resolved,
		Fields: []UDTFieldDescriptor{{
			Name: "Items", Index: 0, Type: variant, TypeResolved: true,
			StorageKind: UDTFieldStorageDynamicArray, Array: array,
		}},
	}
	registry := NewTypeRegistry()
	if err := registry.Register(input); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	// Mutating the caller's original descriptor must not mutate registry state.
	input.Fields[0].Name = "Corrupted"
	input.Fields[0].Array.Bounds[0].Upper = 99
	array.Bounds[0].Lower = -10

	got, ok := registry.Lookup(resolved.Identity())
	if !ok {
		t.Fatal("Lookup() did not find registered type")
	}
	if got.Fields[0].Name != "Items" || got.Fields[0].Array.Bounds[0] != (ArrayDimension{Lower: 1, Upper: 4}) {
		t.Fatalf("registry retained caller-owned metadata: %+v", got.Fields[0])
	}

	// Mutating a Lookup result must not mutate the next Lookup result.
	got.Fields[0].Name = "Changed"
	got.Fields[0].Array.Bounds[0].Upper = 200
	again, ok := registry.Lookup(resolved.Identity())
	if !ok {
		t.Fatal("second Lookup() did not find registered type")
	}
	if again.Fields[0].Name != "Items" || again.Fields[0].Array.Bounds[0].Upper != 4 {
		t.Fatalf("Lookup() exposed registry-owned metadata: %+v", again.Fields[0])
	}

	// Name-based lookup and field accessors must return the same isolation.
	byName := registry.LookupByName("record")
	byName[0].Fields[0].Array.Bounds[0].Upper = 300
	field, ok := again.LookupField("items")
	if !ok {
		t.Fatal("LookupField() did not find field")
	}
	field.Array.Bounds[0].Upper = 400
	fieldAt, ok := again.FieldAt(0)
	if !ok {
		t.Fatal("FieldAt() did not find field")
	}
	fieldAt.Array.Bounds[0].Upper = 500

	final, _ := registry.Lookup(resolved.Identity())
	if final.Fields[0].Array.Bounds[0].Upper != 4 {
		t.Fatalf("a lookup accessor mutated registry state: %+v", final.Fields[0].Array.Bounds)
	}
}

func TestTypeRegistryReRegistrationChecksDescriptorContent(t *testing.T) {
	variant := ResolvedType{Name: "Variant", Kind: VariantType}
	resolved := ResolvedType{
		Name: "Record", Kind: UserDefinedType,
		ProjectIdentity: "project-a", ModuleName: "Types",
	}
	registry := NewTypeRegistry()
	descriptor := TypeDescriptor{
		Resolved: resolved,
		Fields: []UDTFieldDescriptor{{
			Name: "Value", Index: 0, Type: variant, TypeResolved: true,
			StorageKind: UDTFieldStorageInline,
		}},
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatalf("first Register() error = %v", err)
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatalf("idempotent Register() error = %v", err)
	}
	conflict := descriptor
	conflict.Fields = append([]UDTFieldDescriptor(nil), descriptor.Fields...)
	conflict.Fields[0].Name = "Changed"
	if err := registry.Register(conflict); err == nil {
		t.Fatal("Register() accepted conflicting fields for the same type identity")
	}
	if registry.Len() != 1 {
		t.Fatalf("Len() = %d, want 1", registry.Len())
	}
	got, ok := registry.Lookup(resolved.Identity())
	if !ok || got.Fields[0].Name != "Value" {
		t.Fatalf("conflicting registration changed stored descriptor: %+v", got)
	}
}

func TestTypeRegistryRejectsSemanticFieldShapeChanges(t *testing.T) {
	variant := ResolvedType{Name: "Variant", Kind: VariantType}
	resolved := ResolvedType{
		Name: "Record", Kind: UserDefinedType,
		ProjectIdentity: "project-shape", ModuleName: "Types",
	}
	base := TypeDescriptor{
		Resolved: resolved,
		Fields: []UDTFieldDescriptor{{
			Name: "Items", Index: 0, Type: variant, TypeResolved: true,
			StorageKind: UDTFieldStorageFixedArray,
			Array: &ArrayTypeDescriptor{
				Element: variant, Rank: 1,
				Bounds: []ArrayDimension{{Lower: 0, Upper: 3}},
			},
		}},
	}
	mutations := map[string]func(*TypeDescriptor){
		"field type": func(d *TypeDescriptor) {
			d.Fields[0].Type = ResolvedType{Name: "String", Kind: IntrinsicType}
			d.Fields[0].Array.Element = d.Fields[0].Type
		},
		"array bounds": func(d *TypeDescriptor) {
			d.Fields[0].Array.Bounds[0].Upper++
		},
		"storage kind": func(d *TypeDescriptor) {
			d.Fields[0].StorageKind = UDTFieldStorageDynamicArray
			d.Fields[0].Array.Dynamic = true
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			registry := NewTypeRegistry()
			if err := registry.Register(base); err != nil {
				t.Fatalf("Register(base) error = %v", err)
			}
			conflict := cloneTypeDescriptor(base)
			mutate(&conflict)
			if err := registry.Register(conflict); err == nil {
				t.Fatal("Register() accepted changed semantic field metadata")
			}
			stored, ok := registry.Lookup(resolved.Identity())
			if !ok {
				t.Fatal("registered descriptor disappeared after conflict")
			}
			if stored.Fields[0].Array.Bounds[0].Upper != 3 {
				t.Fatalf("conflicting descriptor mutated registry state: %+v", stored.Fields[0])
			}
		})
	}
}
