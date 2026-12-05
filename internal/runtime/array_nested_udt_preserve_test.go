package runtime

import "testing"

func nestedIdentityParent(project string, value int32) Variant {
	leafName := project + ".Types.LeafRecord"
	parentName := project + ".Types.ParentRecord"
	leaf := UserDefinedValueWithIdentity("LeafRecord", leafName, map[string]Variant{
		"Value": Long(value),
	})
	return UserDefinedValueWithIdentity("ParentRecord", parentName, map[string]Variant{
		"Leaf": leaf,
	})
}

func TestReDimPreserveRetainsNestedUDTIdentityAndValues(t *testing.T) {
	initial := nestedIdentityParent("ProjectA", 7)
	array, err := ArrayWithBounds([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: 3, Upper: 4},
	}, initial)
	if err != nil {
		t.Fatal(err)
	}

	// Change one existing element through the normal typed-array write path.
	updated := nestedIdentityParent("ProjectA", 42)
	if err := array.SetArrayAt([]int64{2, 4}, updated); err != nil {
		t.Fatal(err)
	}

	resized, err := array.ReDim([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: 3, Upper: 5},
	}, true)
	if err != nil {
		t.Fatalf("ReDim Preserve failed: %v", err)
	}
	if got, _ := resized.ArrayBounds(); len(got) != 2 || got[1].Upper != 5 {
		t.Fatalf("bounds after Preserve = %#v, want final upper bound 5", got)
	}
	for _, indices := range [][]int64{{1, 3}, {1, 4}, {2, 3}} {
		value, err := resized.ArrayAt(indices)
		if err != nil {
			t.Fatal(err)
		}
		identity, _ := value.UserDefinedTypeIdentity()
		if identity != "ProjectA.Types.ParentRecord" {
			t.Fatalf("element %v parent identity = %q", indices, identity)
		}
		leaf, err := value.Field("Leaf")
		if err != nil {
			t.Fatal(err)
		}
		leafIdentity, _ := leaf.UserDefinedTypeIdentity()
		if leafIdentity != "ProjectA.Types.LeafRecord" {
			t.Fatalf("element %v nested identity = %q", indices, leafIdentity)
		}
	}
	preserved, err := resized.ArrayAt([]int64{2, 4})
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := preserved.Field("Leaf")
	field, _ := leaf.Field("Value")
	if got, _ := field.Int64(); got != 42 {
		t.Fatalf("preserved nested value = %d, want 42", got)
	}
	expanded, err := resized.ArrayAt([]int64{2, 5})
	if err != nil {
		t.Fatal(err)
	}
	expandedIdentity, _ := expanded.UserDefinedTypeIdentity()
	if expandedIdentity != "ProjectA.Types.ParentRecord" {
		t.Fatalf("new element parent identity = %q", expandedIdentity)
	}
	expandedLeaf, _ := expanded.Field("Leaf")
	expandedLeafIdentity, _ := expandedLeaf.UserDefinedTypeIdentity()
	if expandedLeafIdentity != "ProjectA.Types.LeafRecord" {
		t.Fatalf("new element nested identity = %q", expandedLeafIdentity)
	}
}

func TestReDimPreserveRejectsForeignNestedUDTIdentityWithoutChangingSource(t *testing.T) {
	local := nestedIdentityParent("ProjectA", 1)
	foreign := UserDefinedValueWithIdentity("ParentRecord", "ProjectA.Types.ParentRecord", map[string]Variant{
		"Leaf": UserDefinedValueWithIdentity("LeafRecord", "ProjectB.Types.LeafRecord", map[string]Variant{
			"Value": Long(99),
		}),
	})
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, local)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a malformed value arriving from an unchecked legacy/host path.
	array.array[1] = foreign.Clone()

	if _, err := array.ReDim([]ArrayBound{{Lower: 0, Upper: 2}}, true); err == nil {
		t.Fatal("ReDim Preserve accepted a foreign nested UDT identity")
	}
	stored, err := array.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := stored.Field("Leaf")
	if err != nil {
		t.Fatal(err)
	}
	identity, _ := leaf.UserDefinedTypeIdentity()
	if identity != "ProjectB.Types.LeafRecord" {
		t.Fatalf("failed ReDim Preserve mutated source identity to %q", identity)
	}
}

func TestReDimPreserveRecursivelyCoercesNestedTypedArrayElements(t *testing.T) {
	innerDefault, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 1}}, innerDefault)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an unchecked host boundary that supplied a String leaf into
	// an otherwise Long-declared nested array.
	incoming, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, String("73"))
	if err != nil {
		t.Fatal(err)
	}
	outer.array[0] = incoming
	resized, err := outer.ReDim([]ArrayBound{{Lower: 1, Upper: 2}}, true)
	if err != nil {
		t.Fatalf("ReDim Preserve did not coerce nested typed array: %v", err)
	}
	stored, err := resized.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := stored.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := leaf.Int64(); err != nil || got != 73 {
		t.Fatalf("preserved nested leaf = %v, %v; want Long 73", leaf, err)
	}
}

func TestReDimPreserveRejectsInvalidNestedScalarWithoutChangingSource(t *testing.T) {
	innerDefault, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 1}}, innerDefault)
	if err != nil {
		t.Fatal(err)
	}
	incoming, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, String("not numeric"))
	if err != nil {
		t.Fatal(err)
	}
	outer.array[0] = incoming
	if _, err := outer.ReDim([]ArrayBound{{Lower: 1, Upper: 2}}, true); err == nil {
		t.Fatal("ReDim Preserve accepted a non-convertible nested scalar")
	}
	original, err := outer.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := original.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := leaf.StringValue(); err != nil || got != "not numeric" {
		t.Fatalf("failed ReDim Preserve mutated source leaf to %q, %v", got, err)
	}
}
