package runtime

import "testing"

type paramArrayIdentityObject struct{ value int }

func TestParamArrayClonesNestedArrayStorageAndPreservesObjectIdentity(t *testing.T) {
	nested, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := nested.SetArrayAt([]int64{0}, Long(11)); err != nil {
		t.Fatal(err)
	}

	hostObject := &paramArrayIdentityObject{value: 7}
	packed := ParamArray([]Variant{nested, ObjectValue(hostObject)})

	packedNested, err := packed.Element(0)
	if err != nil {
		t.Fatal(err)
	}
	if err := packedNested.SetArrayAt([]int64{0}, Long(99)); err != nil {
		t.Fatal(err)
	}

	originalNested, err := nested.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := originalNested.Int64(); got != 11 {
		t.Fatalf("source nested array element = %d, want 11; ParamArray must isolate language-owned nested storage", got)
	}

	packedObject, err := packed.Element(1)
	if err != nil {
		t.Fatal(err)
	}
	gotObject, err := packedObject.Object()
	if err != nil {
		t.Fatal(err)
	}
	if gotObject != hostObject {
		t.Fatal("ParamArray must preserve host object identity while cloning language-owned array storage")
	}
}

func TestParamArrayUsesZeroLowerBoundForEmptyAndNonEmptyValues(t *testing.T) {
	for _, values := range [][]Variant{nil, {Long(1), Long(2)}} {
		packed := ParamArray(values)
		bounds, err := packed.ArrayBounds()
		if err != nil {
			t.Fatal(err)
		}
		if len(bounds) != 1 || bounds[0].Lower != 0 {
			t.Fatalf("ParamArray lower bounds = %#v, want one zero-based dimension", bounds)
		}
		if len(values) == 0 {
			if bounds[0].Upper != -1 {
				t.Fatalf("empty ParamArray upper bound = %d, want -1", bounds[0].Upper)
			}
		} else if bounds[0].Upper != int64(len(values)-1) {
			t.Fatalf("ParamArray upper bound = %d, want %d", bounds[0].Upper, len(values)-1)
		}
	}
}
