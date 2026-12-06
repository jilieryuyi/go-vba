package runtime

import (
	"errors"
	"testing"
)

type identityView struct {
	target Object
}

func (v *identityView) VBAObjectIdentity() Object {
	return v.target
}


type panickingIdentityView struct{ marker byte }

func (*panickingIdentityView) VBAObjectIdentity() Object {
	panic("host identity callback failed")
}

type nilIdentityView struct{ marker byte }

func (*nilIdentityView) VBAObjectIdentity() Object { return nil }

type typedNilIdentityView struct {
	target *identityTestObject
}

func (v *typedNilIdentityView) VBAObjectIdentity() Object { return v.target }

func TestObjectIsRejectsNilIdentityProviderResults(t *testing.T) {
	tests := []struct {
		name string
		left Object
		right Object
	}{
		{
			name: "nil interface",
			left: &nilIdentityView{},
			right: &nilIdentityView{},
		},
		{
			name: "typed nil pointer",
			left: &typedNilIdentityView{},
			right: &typedNilIdentityView{},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ObjectIs(ObjectValue(test.left), ObjectValue(test.right))
			if !errors.Is(err, ErrNotComparable) {
				t.Fatalf("ObjectIs error = %v, want ErrNotComparable", err)
			}
		})
	}
}

func TestObjectIsConvertsIdentityProviderPanicToComparisonError(t *testing.T) {
	left := ObjectValue(&panickingIdentityView{})
	right := ObjectValue(&identityTestObject{value: 1})

	_, err := ObjectIs(left, right)
	if !errors.Is(err, ErrNotComparable) {
		t.Fatalf("ObjectIs error = %v, want ErrNotComparable", err)
	}
}

func TestObjectIsUnwrapsNestedIdentityViews(t *testing.T) {
	concrete := &identityTestObject{value: 7}
	first := &identityView{target: concrete}
	second := &identityView{target: first}

	got, err := ObjectIs(ObjectValue(second), ObjectValue(concrete))
	if err != nil {
		t.Fatalf("ObjectIs returned error: %v", err)
	}
	equal, err := got.Bool()
	if err != nil {
		t.Fatalf("read Boolean result: %v", err)
	}
	if !equal {
		t.Fatal("nested interface view and concrete reference must identify the same object")
	}
}

func TestObjectIsRejectsCyclicIdentityViews(t *testing.T) {
	cyclic := &identityView{}
	cyclic.target = cyclic

	_, err := ObjectIs(ObjectValue(cyclic), ObjectValue(&identityTestObject{}))
	if !errors.Is(err, ErrNotComparable) {
		t.Fatalf("got %v, want ErrNotComparable for cyclic identity provider", err)
	}
}

func TestObjectIsRejectsIdentityViewChainsBeyondLimit(t *testing.T) {
	var target Object = &identityTestObject{}
	for i := 0; i < 65; i++ {
		target = &identityView{target: target}
	}
	_, err := ObjectIs(ObjectValue(target), ObjectValue(&identityTestObject{}))
	if !errors.Is(err, ErrNotComparable) {
		t.Fatalf("got %v, want ErrNotComparable for excessive identity chain", err)
	}
}
