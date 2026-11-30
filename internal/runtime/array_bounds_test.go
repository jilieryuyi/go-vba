package runtime

import "testing"

func TestMultidimensionalArrayBoundsAndPreserve(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}, {Lower: -1, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{2, 1}, Long(42)); err != nil {
		t.Fatal(err)
	}
	got, err := value.ArrayAt([]int64{2, 1})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 42 {
		t.Fatalf("array element = %v, want 42", got)
	}
	resized, err := value.ReDim([]ArrayBound{{Lower: 1, Upper: 2}, {Lower: -1, Upper: 3}}, true)
	if err != nil {
		t.Fatal(err)
	}
	got, err = resized.ArrayAt([]int64{2, 1})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 42 {
		t.Fatalf("preserved element = %v, want 42", got)
	}
	newValue, err := resized.ArrayAt([]int64{1, 3})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := newValue.Int64(); number != 0 {
		t.Fatalf("new element default = %v, want 0", newValue)
	}
}

func TestArrayRejectsInvalidBoundsAndSubscripts(t *testing.T) {
	if _, err := ArrayWithBounds([]ArrayBound{{Lower: 3, Upper: 2}}, Empty()); err == nil {
		t.Fatal("expected invalid bounds error")
	}
	value, err := ArrayWithBounds([]ArrayBound{{Lower: -2, Upper: 2}}, Empty())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := value.ArrayAt([]int64{3}); err == nil {
		t.Fatal("expected out-of-range subscript error")
	}
	if _, err := value.ArrayAt([]int64{0, 0}); err == nil {
		t.Fatal("expected wrong subscript count error")
	}
}

func TestDynamicArrayEraseDeallocatesAndFixedArrayClears(t *testing.T) {
	dynamic, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := dynamic.SetArrayAt([]int64{1}, Long(9)); err != nil {
		t.Fatal(err)
	}
	clearedDynamic, err := dynamic.EraseArray(false)
	if err != nil {
		t.Fatal(err)
	}
	if clearedDynamic.IsArrayAllocated() {
		t.Fatal("dynamic array should be unallocated after Erase")
	}
	clearedFixed, err := dynamic.EraseArray(true)
	if err != nil {
		t.Fatal(err)
	}
	value, err := clearedFixed.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 0 {
		t.Fatalf("fixed Erase value = %v, want 0", value)
	}
}
