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
