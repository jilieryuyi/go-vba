package runtime

import "testing"

func TestSetArrayAtRejectsForeignNestedUDTIdentityAtomically(t *testing.T) {
	localLeaf := UserDefinedValueWithIdentity("LeafRecord", "ProjectA.Types.LeafRecord", map[string]Variant{
		"Value": Long(1),
	})
	foreignLeaf := UserDefinedValueWithIdentity("LeafRecord", "ProjectB.Types.LeafRecord", map[string]Variant{
		"Value": Long(2),
	})
	localParent := UserDefinedValueWithIdentity("ParentRecord", "ProjectA.Types.ParentRecord", map[string]Variant{
		"Leaf": localLeaf,
	})
	foreignNestedParent := UserDefinedValueWithIdentity("ParentRecord", "ProjectA.Types.ParentRecord", map[string]Variant{
		"Leaf": foreignLeaf,
	})
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 4, Upper: 4}}, localParent)
	if err != nil {
		t.Fatal(err)
	}

	if err := array.SetArrayAt([]int64{4}, foreignNestedParent); err == nil {
		t.Fatal("SetArrayAt accepted a foreign nested UDT declaration")
	}
	stored, err := array.ArrayAt([]int64{4})
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := stored.Field("Leaf")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := leaf.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if identity != "ProjectA.Types.LeafRecord" {
		t.Fatalf("failed assignment changed nested identity to %q", identity)
	}
}

func TestSetArrayAtRejectsForeignUDTIdentityInsideNestedArrayField(t *testing.T) {
	localLeaf := UserDefinedValueWithIdentity("LeafRecord", "ProjectA.Types.LeafRecord", map[string]Variant{
		"Value": Long(1),
	})
	foreignLeaf := UserDefinedValueWithIdentity("LeafRecord", "ProjectB.Types.LeafRecord", map[string]Variant{
		"Value": Long(2),
	})
	localChildren, err := ArrayWithBounds([]ArrayBound{{Lower: 2, Upper: 2}}, localLeaf)
	if err != nil {
		t.Fatal(err)
	}
	foreignChildren, err := ArrayWithBounds([]ArrayBound{{Lower: 2, Upper: 2}}, foreignLeaf)
	if err != nil {
		t.Fatal(err)
	}
	localParent := UserDefinedValueWithIdentity("ParentRecord", "ProjectA.Types.ParentRecord", map[string]Variant{
		"Children": localChildren,
	})
	foreignNestedParent := UserDefinedValueWithIdentity("ParentRecord", "ProjectA.Types.ParentRecord", map[string]Variant{
		"Children": foreignChildren,
	})
	array, err := ArrayWithBounds([]ArrayBound{{Lower: -1, Upper: -1}}, localParent)
	if err != nil {
		t.Fatal(err)
	}

	if err := array.SetArrayAt([]int64{-1}, foreignNestedParent); err == nil {
		t.Fatal("SetArrayAt accepted a foreign UDT declaration in a nested array field")
	}
	stored, err := array.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatal(err)
	}
	children, err := stored.Field("Children")
	if err != nil {
		t.Fatal(err)
	}
	child, err := children.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	identity, err := child.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if identity != "ProjectA.Types.LeafRecord" {
		t.Fatalf("failed nested-array assignment changed element identity to %q", identity)
	}
}
