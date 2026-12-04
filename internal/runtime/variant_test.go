package runtime

import (
	"math/big"
	"testing"
	"time"
)

func TestSpecialValuesRemainDistinct(t *testing.T) {
	values := []Variant{Empty(), Null(), Nothing(), ErrorValue(2042)}
	want := []Kind{EmptyKind, NullKind, NothingKind, ErrorKind}
	for i, value := range values {
		if value.Kind() != want[i] {
			t.Fatalf("value %d: got %s, want %s", i, value.Kind(), want[i])
		}
	}
	if equal, err := Empty().Equal(Null()); err != nil || equal {
		t.Fatalf("Empty must differ from Null: equal=%v err=%v", equal, err)
	}
	if equal, err := Nothing().Equal(Empty()); err != nil || equal {
		t.Fatalf("Nothing must differ from Empty: equal=%v err=%v", equal, err)
	}
}

func TestScalarConstructorsAndAccessors(t *testing.T) {
	if got, err := Integer(-12).Int64(); err != nil || got != -12 {
		t.Fatalf("Integer: got %d, %v", got, err)
	}
	if got, err := Byte(255).Uint64(); err != nil || got != 255 {
		t.Fatalf("Byte: got %d, %v", got, err)
	}
	if got, err := String("VBA").Text(); err != nil || got != "VBA" {
		t.Fatalf("String: got %q, %v", got, err)
	}
	date := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if got, err := Date(date).Time(); err != nil || !got.Equal(date) {
		t.Fatalf("Date: got %v, %v", got, err)
	}
	if _, err := Boolean(true).Int64(); err != ErrKindMismatch {
		t.Fatalf("expected kind mismatch, got %v", err)
	}
}

func TestDecimalIsExactAndCopied(t *testing.T) {
	input := new(big.Rat).SetFrac64(123456789, 10000)
	value, err := Decimal(input)
	if err != nil {
		t.Fatal(err)
	}
	input.SetInt64(1)
	got, err := value.DecimalValue()
	if err != nil {
		t.Fatal(err)
	}
	if got.RatString() != "123456789/10000" {
		t.Fatalf("unexpected decimal %s", got.RatString())
	}
	if _, err := Decimal(nil); err != ErrNilDecimal {
		t.Fatalf("expected nil decimal error, got %v", err)
	}
}

func TestCloneCopiesCompositePayloads(t *testing.T) {
	original := UserDefined(map[string]Variant{"Count": Long(3), "Items": Array([]Variant{String("a")})})
	clone := original.Clone()
	original.fields["Count"] = Long(9)
	original.fields["Items"].array[0] = String("changed")
	fields, err := clone.Fields()
	if err != nil {
		t.Fatal(err)
	}
	count, _ := fields["Count"].Int64()
	items, _ := fields["Items"].Elements()
	item, _ := items[0].Text()
	if count != 3 || item != "a" {
		t.Fatalf("clone was mutated: count=%d item=%q", count, item)
	}
}

func TestScalarEqualityIsSubtypeSensitive(t *testing.T) {
	if equal, err := Long(1).Equal(Double(1)); err != nil || equal {
		t.Fatalf("different subtypes must not compare equal: %v %v", equal, err)
	}
	if equal, err := Long(7).Equal(Long(7)); err != nil || !equal {
		t.Fatalf("equal Long values expected: %v %v", equal, err)
	}
	if _, err := Array(nil).Equal(Array(nil)); err != ErrNotComparable {
		t.Fatalf("expected non-comparable error, got %v", err)
	}
}

func TestMissingIsDistinctFromEmptyNullAndNothing(t *testing.T) {
	missing := Missing()
	if missing.Kind() != MissingKind {
		t.Fatalf("Missing kind = %s, want Missing", missing.Kind())
	}
	for _, value := range []Variant{Empty(), Null(), Nothing()} {
		if equal, err := missing.Equal(value); err != nil || equal {
			t.Fatalf("Missing must differ from %s: equal=%v err=%v", value.Kind(), equal, err)
		}
	}
}

type cloneIdentityObject struct {
	value int
}

func TestCloneDeepCopiesNestedUDTAndArrayButPreservesObjectIdentity(t *testing.T) {
	hostObject := &cloneIdentityObject{value: 1}
	inner := UserDefinedValue("InnerRecord", map[string]Variant{
		"Count":  Long(7),
		"Values": Array([]Variant{Long(11), Long(12)}),
		"Host":   ObjectValue(hostObject),
	})
	matrix, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 1}, {Lower: 2, Upper: 3}}, inner)
	if err != nil {
		t.Fatal(err)
	}
	outer := UserDefinedValue("OuterRecord", map[string]Variant{
		"Inner":  inner,
		"Matrix": matrix,
	})
	clone := outer.Clone()

	// Mutate the original value's nested storage directly, as a runtime write
	// would do before the enclosing UDT is committed back to its owner.
	originalInner := outer.fields["Inner"]
	originalInner.fields["Count"] = Long(99)
	originalValues := originalInner.fields["Values"]
	originalValues.array[0] = Long(98)
	outer.fields["Inner"] = originalInner

	clonedInner, err := clone.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	clonedCount, err := clonedInner.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := clonedCount.Int64(); got != 7 {
		t.Fatalf("nested UDT scalar after source mutation = %v, want 7", clonedCount)
	}
	clonedValues, err := clonedInner.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	first, err := clonedValues.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Int64(); got != 11 {
		t.Fatalf("nested array element after source mutation = %v, want 11", first)
	}

	clonedHost, err := clonedInner.Field("Host")
	if err != nil {
		t.Fatal(err)
	}
	host, err := clonedHost.Object()
	if err != nil {
		t.Fatal(err)
	}
	if host != hostObject {
		t.Fatalf("object reference identity changed during Variant.Clone: got %p, want %p", host, hostObject)
	}

	clonedMatrix, err := clone.Field("Matrix")
	if err != nil {
		t.Fatal(err)
	}
	matrixElement, err := clonedMatrix.ArrayAt([]int64{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	matrixCount, err := matrixElement.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := matrixCount.Int64(); got != 7 {
		t.Fatalf("nested UDT in multidimensional array = %v, want 7", matrixCount)
	}
	clonedObject, ok := host.(*cloneIdentityObject)
	if !ok {
		t.Fatalf("cloned Host field has type %T, want *cloneIdentityObject", host)
	}
	clonedObject.value = 42
	if hostObject.value != 42 {
		t.Fatalf("host object mutation through clone = %d, want shared value 42", hostObject.value)
	}
}


func TestVariantEnumTypeMetadataSurvivesCloneAndIsNotPartOfNumericOperations(t *testing.T) {
	value, err := Long(12).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	cloned := value.Clone()
	name, identity, ok := cloned.EnumType()
	if !ok || name != "Mode" || identity != "project.module.mode" {
		t.Fatalf("cloned Enum metadata = %q, %q, %v", name, identity, ok)
	}
	plain, err := Convert(Integer(12), LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, tagged := plain.EnumType(); tagged {
		t.Fatal("numeric conversion unexpectedly retained Enum declaration metadata")
	}
	if _, _, tagged := Long(12).EnumType(); tagged {
		t.Fatal("ordinary Long unexpectedly has Enum declaration metadata")
	}
}


func TestEnumArrayDefaultPreservesDeclarationMetadataOnElements(t *testing.T) {
	initial, err := Long(0).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, initial)
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{1}, Long(2)); err != nil {
		t.Fatal(err)
	}
	value, err := array.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	name, identity, ok := value.EnumType()
	if !ok || name != "Mode" || identity != "project.module.mode" {
		t.Fatalf("Enum array element metadata = %q, %q, %v", name, identity, ok)
	}
}

func TestSetElementUsesDeclaredArrayElementValidation(t *testing.T) {
	initial, err := Long(0).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 5, Upper: 6}}, initial)
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetElement(1, Integer(7)); err != nil {
		t.Fatalf("SetElement should apply the declared Long conversion: %v", err)
	}
	value, err := array.ArrayAt([]int64{6})
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != LongKind {
		t.Fatalf("SetElement stored subtype %s, want Long", value.Kind())
	}
	name, identity, ok := value.EnumType()
	if !ok || name != "Mode" || identity != "project.module.mode" {
		t.Fatalf("SetElement lost Enum metadata: %q %q %v", name, identity, ok)
	}
}

func TestSetElementRejectsForeignUDTDeclarationAtomically(t *testing.T) {
	local := UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]Variant{"Value": Long(1)})
	foreign := UserDefinedValueWithIdentity("Record", "ModuleB.Record", map[string]Variant{"Value": Long(2)})
	array, err := ArrayWithBounds([]ArrayBound{{Lower: -2, Upper: -1}}, local)
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetElement(1, foreign); err == nil {
		t.Fatal("SetElement accepted a foreign UDT declaration")
	}
	stored, err := array.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatal(err)
	}
	identity, err := stored.UserDefinedTypeIdentity()
	if err != nil || identity != "ModuleA.Record" {
		t.Fatalf("failed SetElement changed element identity to %q, %v", identity, err)
	}
}
