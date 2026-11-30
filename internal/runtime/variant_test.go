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
