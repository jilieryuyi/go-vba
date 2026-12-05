package runtime

import "testing"

func TestMultidimensionalArrayBoundsAndPreserve(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}, {Lower: -1, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{2, 1}, Long(42)); err != nil {
		t.Fatal(err)
	}
	got, err := value.ArrayAt([]int64{2, 1})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 42 {
		t.Fatalf("array element = %v, want 42", got)
	}
	resized, err := value.ReDim([]ArrayBound{{Lower: 1, Upper: 2}, {Lower: -1, Upper: 3}}, true)
	if err != nil {
		t.Fatal(err)
	}
	got, err = resized.ArrayAt([]int64{2, 1})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 42 {
		t.Fatalf("preserved element = %v, want 42", got)
	}
	newValue, err := resized.ArrayAt([]int64{1, 3})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := newValue.Int64(); number != 0 {
		t.Fatalf("new element default = %v, want 0", newValue)
	}
}

func TestArrayRejectsInvalidBoundsAndSubscripts(t *testing.T) {
	if _, err := ArrayWithBounds([]ArrayBound{{Lower: 3, Upper: 2}}, Empty()); err == nil {
		t.Fatal("expected invalid bounds error")
	}
	value, err := ArrayWithBounds([]ArrayBound{{Lower: -2, Upper: 2}}, Empty())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := value.ArrayAt([]int64{3}); err == nil {
		t.Fatal("expected out-of-range subscript error")
	}
	if _, err := value.ArrayAt([]int64{0, 0}); err == nil {
		t.Fatal("expected wrong subscript count error")
	}
}

func TestDynamicArrayEraseDeallocatesAndFixedArrayClears(t *testing.T) {
	dynamic, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := dynamic.SetArrayAt([]int64{1}, Long(9)); err != nil {
		t.Fatal(err)
	}
	clearedDynamic, err := dynamic.EraseArray(false)
	if err != nil {
		t.Fatal(err)
	}
	if clearedDynamic.IsArrayAllocated() {
		t.Fatal("dynamic array should be unallocated after Erase")
	}
	clearedFixed, err := dynamic.EraseArray(true)
	if err != nil {
		t.Fatal(err)
	}
	value, err := clearedFixed.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 0 {
		t.Fatalf("fixed Erase value = %v, want 0", value)
	}
}

func TestMultidimensionalArrayPreserveKeepsRowMajorCoordinatesWhenGrowingAndShrinking(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: -1, Upper: 2},
	}, Long(-1))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		indices []int64
		value   int64
	}{
		{[]int64{1, -1}, 11},
		{[]int64{1, 2}, 12},
		{[]int64{2, 0}, 20},
	} {
		if err := value.SetArrayAt(item.indices, Long(int32(item.value))); err != nil {
			t.Fatal(err)
		}
	}

	grown, err := value.ReDim([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: -1, Upper: 4},
	}, true)
	if err != nil {
		t.Fatalf("grow final dimension: %v", err)
	}
	for _, item := range []struct {
		indices []int64
		want    int64
	}{
		{[]int64{1, -1}, 11},
		{[]int64{1, 2}, 12},
		{[]int64{2, 0}, 20},
	} {
		got, err := grown.ArrayAt(item.indices)
		if err != nil {
			t.Fatal(err)
		}
		if number, _ := got.Int64(); number != item.want {
			t.Fatalf("grown[%v] = %v, want %d", item.indices, got, item.want)
		}
	}

	shrunk, err := grown.ReDim([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: -1, Upper: 0},
	}, true)
	if err != nil {
		t.Fatalf("shrink final dimension: %v", err)
	}
	for _, item := range []struct {
		indices []int64
		want    int64
	}{
		{[]int64{1, -1}, 11},
		{[]int64{2, 0}, 20},
	} {
		got, err := shrunk.ArrayAt(item.indices)
		if err != nil {
			t.Fatal(err)
		}
		if number, _ := got.Int64(); number != item.want {
			t.Fatalf("shrunk[%v] = %v, want %d", item.indices, got, item.want)
		}
	}
	if _, err := shrunk.ArrayAt([]int64{1, 2}); err == nil {
		t.Fatal("shrunk array must reject an index outside the new final bound")
	}
}

func TestMultidimensionalArrayPreserveRejectsNonFinalDimensionChangesAtomically(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: 0, Upper: 2},
	}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{2, 1}, Long(21)); err != nil {
		t.Fatal(err)
	}

	invalid := []struct {
		name   string
		bounds []ArrayBound
	}{
		{"first dimension upper", []ArrayBound{{Lower: 1, Upper: 3}, {Lower: 0, Upper: 2}}},
		{"first dimension lower", []ArrayBound{{Lower: 0, Upper: 2}, {Lower: 0, Upper: 2}}},
		{"final dimension lower", []ArrayBound{{Lower: 1, Upper: 2}, {Lower: -1, Upper: 2}}},
		{"dimension count", []ArrayBound{{Lower: 1, Upper: 2}}},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := value.ReDim(tc.bounds, true); err == nil {
				t.Fatal("expected ReDim Preserve boundary error")
			}
			got, err := value.ArrayAt([]int64{2, 1})
			if err != nil {
				t.Fatal(err)
			}
			if number, _ := got.Int64(); number != 21 {
				t.Fatalf("source array changed after rejected Preserve: %v", got)
			}
		})
	}
}

func TestReDimPreserveRejectsElementThatCannotBeCopied(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an invalid payload introduced by an embedding host or a prior
	// runtime defect. Preserve must report the failed typed-element copy rather
	// than silently replacing the element with its default value.
	value.array[0] = String("not a Long")
	if _, err := value.ReDim([]ArrayBound{{Lower: 1, Upper: 3}}, true); err == nil {
		t.Fatal("ReDim Preserve must reject an element that cannot be copied")
	}
}

func TestReDimPreserveRejectsInconsistentSourceStorage(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{{Lower: -1, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	value.array = value.array[:2]
	if _, err := value.ReDim([]ArrayBound{{Lower: -1, Upper: 2}}, true); err == nil {
		t.Fatal("ReDim Preserve must reject storage that does not match declared bounds")
	}
}

func TestReDimPreserveRetainsEnumElementMetadata(t *testing.T) {
	enumValue, err := Long(17).WithEnumType("Priority", "ModuleA.Priority")
	if err != nil { t.Fatal(err) }
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 4, Upper: 5}}, enumValue)
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{5}, enumValue); err != nil { t.Fatal(err) }
	resized, err := value.ReDim([]ArrayBound{{Lower: 4, Upper: 7}}, true)
	if err != nil { t.Fatal(err) }
	got, err := resized.ArrayAt([]int64{5})
	if err != nil { t.Fatal(err) }
	name, identity, ok := got.EnumType()
	if !ok || name != "Priority" || identity != "ModuleA.Priority" {
		t.Fatalf("preserved enum metadata = %q, %q, %v", name, identity, ok)
	}
}

func TestReDimPreserveRetainsNestedUDTDeclarationIdentity(t *testing.T) {
	inner := UserDefinedValueWithIdentity("Inner", "ModuleA.Inner", map[string]Variant{"Count": Long(31)})
	outer := UserDefinedValueWithIdentity("Outer", "ModuleA.Outer", map[string]Variant{"Inner": inner})
	value, err := ArrayWithBounds([]ArrayBound{{Lower: -2, Upper: -1}}, outer)
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{-1}, outer); err != nil { t.Fatal(err) }
	resized, err := value.ReDim([]ArrayBound{{Lower: -2, Upper: 1}}, true)
	if err != nil { t.Fatal(err) }
	got, err := resized.ArrayAt([]int64{-1})
	if err != nil { t.Fatal(err) }
	name, err := got.UserDefinedTypeName()
	if err != nil || name != "Outer" { t.Fatalf("outer UDT name = %q, %v", name, err) }
	identity, err := got.UserDefinedTypeIdentity()
	if err != nil || identity != "ModuleA.Outer" { t.Fatalf("outer UDT identity = %q, %v", identity, err) }
	gotInner, err := got.Field("Inner")
	if err != nil { t.Fatal(err) }
	innerIdentity, err := gotInner.UserDefinedTypeIdentity()
	if err != nil || innerIdentity != "ModuleA.Inner" { t.Fatalf("nested UDT identity = %q, %v", innerIdentity, err) }
	count, err := gotInner.Field("Count")
	if err != nil { t.Fatal(err) }
	if number, _ := count.Int64(); number != 31 { t.Fatalf("nested UDT field = %v, want 31", count) }
}

func TestUDTArraySetAndReDimPreserveRetainDeclaredIdentity(t *testing.T) {
	record := UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]Variant{
		"Value": Long(42),
	})
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 3, Upper: 4}}, record)
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{4}, record); err != nil {
		t.Fatalf("assign same declared UDT: %v", err)
	}
	resized, err := value.ReDim([]ArrayBound{{Lower: 3, Upper: 6}}, true)
	if err != nil {
		t.Fatalf("ReDim Preserve UDT array: %v", err)
	}
	got, err := resized.ArrayAt([]int64{4})
	if err != nil { t.Fatal(err) }
	identity, err := got.UserDefinedTypeIdentity()
	if err != nil || identity != "ModuleA.Record" {
		t.Fatalf("preserved UDT identity = %q, %v", identity, err)
	}
	field, err := got.Field("Value")
	if err != nil { t.Fatal(err) }
	if number, _ := field.Int64(); number != 42 {
		t.Fatalf("preserved UDT field = %v, want 42", field)
	}
}

func TestUDTArraySetRejectsSameNamedForeignDeclaration(t *testing.T) {
	local := UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]Variant{
		"Value": Long(1),
	})
	foreign := UserDefinedValueWithIdentity("Record", "ModuleB.Record", map[string]Variant{
		"Value": Long(2),
	})
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, local)
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{0}, foreign); err == nil {
		t.Fatal("array assignment must reject a same-named UDT from another declaration")
	}
	got, err := value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	identity, err := got.UserDefinedTypeIdentity()
	if err != nil || identity != "ModuleA.Record" {
		t.Fatalf("failed assignment changed array element identity to %q, %v", identity, err)
	}
}


func TestReDimPreserveCopiesMultidimensionalRowsWithoutAliasing(t *testing.T) {
	record := UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]Variant{
		"Value": Long(7),
	})
	source, err := ArrayWithBounds([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: -1, Upper: 0},
	}, record)
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetArrayAt([]int64{2, 0}, record); err != nil {
		t.Fatal(err)
	}
	preserved, err := source.ReDim([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: -1, Upper: 2},
	}, true)
	if err != nil {
		t.Fatal(err)
	}

	// Mutating the source after Preserve must not mutate the resized array.
	changed, err := source.ArrayAt([]int64{2, 0})
	if err != nil {
		t.Fatal(err)
	}
	if err := changed.SetField("Value", Long(99)); err != nil {
		t.Fatal(err)
	}
	if err := source.SetArrayAt([]int64{2, 0}, changed); err != nil {
		t.Fatal(err)
	}
	got, err := preserved.ArrayAt([]int64{2, 0})
	if err != nil {
		t.Fatal(err)
	}
	field, err := got.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := field.Int64(); number != 7 {
		t.Fatalf("preserved row value = %v, want independent value 7", field)
	}
	newDefault, err := preserved.ArrayAt([]int64{2, 2})
	if err != nil {
		t.Fatal(err)
	}
	defaultField, err := newDefault.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := defaultField.Int64(); number != 7 {
		t.Fatalf("new element default field = %v, want 7", defaultField)
	}
}


func TestParamArrayIsAlwaysZeroBasedAndUsesEmptyElementDefault(t *testing.T) {
	values := []Variant{Long(10), String("twenty")}
	packed := ParamArray(values)
	bounds, err := packed.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("ParamArray bounds = %#v, want 0 To 1", bounds)
	}
	defaultValue, err := packed.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	if defaultValue.Kind() != EmptyKind {
		t.Fatalf("ParamArray element default = %v, want Empty", defaultValue.Kind())
	}
	values[0] = Long(99)
	first, err := packed.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Int64(); got != 10 {
		t.Fatalf("ParamArray first element = %v, want defensive copy 10", first)
	}
}


func TestParamArrayDeepClonesNestedArraysAndPreservesObjectIdentity(t *testing.T) {
	nested := Array([]Variant{Long(7)})
	object := &identityTestObject{value: 42}
	packed := ParamArray([]Variant{nested, ObjectValue(object)})

	// ParamArray owns a deep copy of nested language arrays.
	if err := nested.SetArrayAt([]int64{0}, Long(99)); err != nil {
		t.Fatal(err)
	}
	packedNested, err := packed.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	packedFirst, err := packedNested.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := packedFirst.Int64(); got != 7 {
		t.Fatalf("nested ParamArray element = %d, want isolated value 7", got)
	}

	// Object Variants are references: cloning the containing Variant array
	// must preserve the underlying VBA object identity, not duplicate objects.
	packedObject, err := packed.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	same, err := ObjectIs(packedObject, ObjectValue(object))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := same.Bool(); !got {
		t.Fatal("ParamArray object element lost its original object identity")
	}
}
