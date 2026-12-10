package runtime

import "testing"

type ordinaryHostIdentityObject struct {
	name string
}

func TestCloneOwnedObjectReferencesPreservesOrdinaryHostIdentityWithoutLease(t *testing.T) {
	object := &ordinaryHostIdentityObject{name: "worksheet"}
	source := UserDefinedValueWithIdentity("HostRecord", "host:HostRecord:v1", map[string]Variant{
		"Direct": ObjectValue(object),
		"Nested": Array([]Variant{
			ObjectValue(object),
			UserDefinedValueWithIdentity("NestedRecord", "host:NestedRecord:v1", map[string]Variant{
				"Again": ObjectValue(object),
			}),
		}),
	})

	cloned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}
	direct, err := cloned.Field("Direct")
	if err != nil {
		t.Fatal(err)
	}
	directObject, err := direct.Object()
	if err != nil {
		t.Fatal(err)
	}
	if directObject != object {
		t.Fatalf("direct Host object identity = %p, want original %p", directObject, object)
	}
	nested, err := cloned.Field("Nested")
	if err != nil {
		t.Fatal(err)
	}
	first, err := nested.Element(0)
	if err != nil {
		t.Fatal(err)
	}
	firstObject, err := first.Object()
	if err != nil {
		t.Fatal(err)
	}
	if firstObject != object {
		t.Fatalf("nested array Host object identity = %p, want original %p", firstObject, object)
	}
	record, err := nested.Element(1)
	if err != nil {
		t.Fatal(err)
	}
	again, err := record.Field("Again")
	if err != nil {
		t.Fatal(err)
	}
	againObject, err := again.Object()
	if err != nil {
		t.Fatal(err)
	}
	if againObject != object {
		t.Fatalf("nested UDT Host object identity = %p, want original %p", againObject, object)
	}
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences: %v", err)
	}
	if directObject != object || object.name != "worksheet" {
		t.Fatal("closing the owned-reference clone changed the ordinary Host object")
	}
}
