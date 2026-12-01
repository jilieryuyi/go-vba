package runtime

import "testing"

func TestTypedUserDefinedFieldAccess(t *testing.T) {
	value := UserDefinedValue("Person", map[string]Variant{
		"FirstName": String("Ada"),
		"Age":       Long(37),
	})
	if name, err := value.UserDefinedTypeName(); err != nil || name != "Person" {
		t.Fatalf("type name = %q, err = %v", name, err)
	}
	field, err := value.Field("firstname")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := field.Text(); got != "Ada" {
		t.Fatalf("field = %q, want Ada", got)
	}
	if err := value.SetField("AGE", Long(38)); err != nil {
		t.Fatal(err)
	}
	field, err = value.Field("age")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := field.Int64(); got != 38 {
		t.Fatalf("age = %d, want 38", got)
	}
	if _, err := value.Field("Missing"); err == nil {
		t.Fatal("expected unknown-field error")
	}
}

func TestTypedUserDefinedCloneIsIndependent(t *testing.T) {
	value := UserDefinedValue("Point", map[string]Variant{"X": Long(1)})
	clone := value.Clone()
	if err := clone.SetField("x", Long(2)); err != nil {
		t.Fatal(err)
	}
	original, err := value.Field("X")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := original.Int64(); got != 1 {
		t.Fatalf("original X = %d, want 1", got)
	}
}


func TestUserDefinedDeclarationIdentitySurvivesClone(t *testing.T) {
	value := UserDefinedValueWithIdentity("Record", "project:module-a:record", map[string]Variant{
		"Value": Long(7),
	})
	identity, err := value.UserDefinedTypeIdentity()
	if err != nil || identity != "project:module-a:record" {
		t.Fatalf("identity = %q, err = %v", identity, err)
	}
	clone := value.Clone()
	cloneIdentity, err := clone.UserDefinedTypeIdentity()
	if err != nil || cloneIdentity != identity {
		t.Fatalf("cloned identity = %q, err = %v; want %q", cloneIdentity, err, identity)
	}
	other := UserDefinedValueWithIdentity("Record", "project:module-b:record", map[string]Variant{
		"Value": Long(7),
	})
	otherIdentity, err := other.UserDefinedTypeIdentity()
	if err != nil || otherIdentity == cloneIdentity {
		t.Fatalf("same-named declarations must retain distinct identities: %q and %q", cloneIdentity, otherIdentity)
	}
	legacy := UserDefinedValue("Record", map[string]Variant{"Value": Long(7)})
	legacyIdentity, err := legacy.UserDefinedTypeIdentity()
	if err != nil || legacyIdentity != "" {
		t.Fatalf("legacy constructor identity = %q, err = %v", legacyIdentity, err)
	}
}
