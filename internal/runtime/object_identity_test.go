package runtime

import (
	"errors"
	"testing"
)

type identityTestObject struct {
	value int
}

type zeroSizeIdentityObject struct{}

func TestObjectIsRejectsZeroSizedHostObjects(t *testing.T) {
	left := ObjectValue(&zeroSizeIdentityObject{})
	right := ObjectValue(&zeroSizeIdentityObject{})

	_, err := ObjectIs(left, right)
	if !errors.Is(err, ErrNotComparable) {
		t.Fatalf("ObjectIs error = %v, want ErrNotComparable for zero-sized object identity", err)
	}
}

func TestObjectIsDistinguishesDifferentPointerTypes(t *testing.T) {
	type firstObject struct{ value byte }
	type secondObject struct{ value byte }

	first := ObjectValue(&firstObject{value: 1})
	second := ObjectValue(&secondObject{value: 1})
	got, err := ObjectIs(first, second)
	if err != nil {
		t.Fatalf("ObjectIs returned error: %v", err)
	}
	equal, err := got.Bool()
	if err != nil {
		t.Fatalf("read Boolean result: %v", err)
	}
	if equal {
		t.Fatal("different Go pointer types must not share VBA object identity")
	}
}

func TestObjectIsIdentity(t *testing.T) {
	first := &identityTestObject{value: 1}
	alias := first
	other := &identityTestObject{value: 1}

	tests := []struct {
		name  string
		left  Variant
		right Variant
		want  bool
	}{
		{"same reference", ObjectValue(first), ObjectValue(alias), true},
		{"different references with equal contents", ObjectValue(first), ObjectValue(other), false},
		{"nothing with nothing", Nothing(), Nothing(), true},
		{"nothing with object", Nothing(), ObjectValue(first), false},
		{"object with nothing", ObjectValue(first), Nothing(), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ObjectIs(test.left, test.right)
			if err != nil {
				t.Fatalf("ObjectIs returned error: %v", err)
			}
			value, err := got.Bool()
			if err != nil {
				t.Fatalf("result is not Boolean: %v", err)
			}
			if value != test.want {
				t.Fatalf("got %v, want %v", value, test.want)
			}
		})
	}
}

func TestObjectIsRejectsNonObjects(t *testing.T) {
	_, err := ObjectIs(Long(1), Long(1))
	if !errors.Is(err, ErrTypeMismatch) {
		t.Fatalf("got %v, want ErrTypeMismatch", err)
	}
}

func TestObjectIsRejectsValueBackedHostObjects(t *testing.T) {
	_, err := ObjectIs(ObjectValue(identityTestObject{value: 1}), ObjectValue(identityTestObject{value: 1}))
	if !errors.Is(err, ErrNotComparable) {
		t.Fatalf("got %v, want ErrNotComparable", err)
	}
}

func TestObjectValueNormalizesTypedNilPointer(t *testing.T) {
	var object *identityTestObject
	if got := ObjectValue(object); got.Kind() != NothingKind {
		t.Fatalf("got %s, want Nothing", got.Kind())
	}
}

func TestEvalBinaryIs(t *testing.T) {
	object := &identityTestObject{}
	got, err := EvalBinary(BinaryIs, ObjectValue(object), ObjectValue(object), CompareBinary)
	if err != nil {
		t.Fatalf("EvalBinary returned error: %v", err)
	}
	value, err := got.Bool()
	if err != nil || !value {
		t.Fatalf("got %v, %v; want True", value, err)
	}
}
