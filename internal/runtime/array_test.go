package runtime

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// Source: array_bounds_test.go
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

func TestMultidimensionalArrayExtremeBoundsAndDimensionLimits(t *testing.T) {
	bounds := []ArrayBound{
		{Lower: -2, Upper: 0},
		{Lower: 4, Upper: 5},
		{Lower: 10, Upper: 11},
	}
	value, err := ArrayWithBounds(bounds, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		indices []int64
		want    int64
	}{
		{indices: []int64{-2, 4, 10}, want: 1},
		{indices: []int64{-2, 5, 11}, want: 2},
		{indices: []int64{0, 4, 10}, want: 3},
		{indices: []int64{0, 5, 11}, want: 4},
	} {
		if err := value.SetArrayAt(item.indices, Long(int32(item.want))); err != nil {
			t.Fatalf("SetArrayAt(%v): %v", item.indices, err)
		}
	}
	for _, item := range []struct {
		indices []int64
		want    int64
	}{
		{indices: []int64{-2, 4, 10}, want: 1},
		{indices: []int64{-2, 5, 11}, want: 2},
		{indices: []int64{0, 4, 10}, want: 3},
		{indices: []int64{0, 5, 11}, want: 4},
	} {
		got, err := value.ArrayAt(item.indices)
		if err != nil {
			t.Fatalf("ArrayAt(%v): %v", item.indices, err)
		}
		if number, _ := got.Int64(); number != item.want {
			t.Fatalf("ArrayAt(%v) = %v, want %d", item.indices, got, item.want)
		}
	}
	if _, err := value.ArrayAt([]int64{-3, 4, 10}); !errors.Is(err, ErrArraySubscriptOutOfRange) {
		t.Fatalf("lower-bound violation error = %v, want ErrArraySubscriptOutOfRange", err)
	}
	if _, err := value.ArrayAt([]int64{0, 5, 12}); !errors.Is(err, ErrArraySubscriptOutOfRange) {
		t.Fatalf("upper-bound violation error = %v, want ErrArraySubscriptOutOfRange", err)
	}
	if _, err := value.ArrayAt([]int64{0, 5}); !errors.Is(err, ErrArrayDimensionMismatch) {
		t.Fatalf("dimension mismatch error = %v, want ErrArrayDimensionMismatch", err)
	}

	tooManyDimensions := make([]ArrayBound, maxArrayDimensions+1)
	for i := range tooManyDimensions {
		tooManyDimensions[i] = ArrayBound{Lower: -1, Upper: -1}
	}
	if _, err := ArrayWithBounds(tooManyDimensions, Empty()); err == nil {
		t.Fatal("expected array exceeding maximum dimension count to be rejected")
	}
	if _, err := ArrayWithBounds([]ArrayBound{{Lower: -1 << 63, Upper: 1<<63 - 1}}, Empty()); err == nil {
		t.Fatal("expected full int64 subscript span to be rejected as exceeding storage limit")
	}
	if _, err := ArrayWithBounds([]ArrayBound{
		{Lower: 0, Upper: maxArrayElements - 1},
		{Lower: 0, Upper: 1},
	}, Empty()); err == nil {
		t.Fatal("expected multidimensional element-count overflow to be rejected")
	}
}

func TestArrayMaximumRankAndFailedWritesPreserveStorage(t *testing.T) {
	bounds := make([]ArrayBound, maxArrayDimensions)
	indices := make([]int64, maxArrayDimensions)
	for i := range bounds {
		bounds[i] = ArrayBound{Lower: int64(i) - 30, Upper: int64(i) - 30}
		indices[i] = bounds[i].Lower
	}
	value, err := ArrayWithBounds(bounds, Long(0))
	if err != nil {
		t.Fatalf("allocate maximum-rank array: %v", err)
	}
	if err := value.SetArrayAt(indices, Long(73)); err != nil {
		t.Fatalf("write maximum-rank array: %v", err)
	}
	if err := value.SetArrayAt(indices[:len(indices)-1], Long(99)); !errors.Is(err, ErrArrayDimensionMismatch) {
		t.Fatalf("short index write error = %v, want ErrArrayDimensionMismatch", err)
	}
	outside := append([]int64(nil), indices...)
	outside[len(outside)-1]++
	if err := value.SetArrayAt(outside, Long(99)); !errors.Is(err, ErrArraySubscriptOutOfRange) {
		t.Fatalf("out-of-range write error = %v, want ErrArraySubscriptOutOfRange", err)
	}
	got, err := value.ArrayAt(indices)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 73 {
		t.Fatalf("failed writes changed array element = %v, want 73", got)
	}
	copiedBounds, err := value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	copiedBounds[0].Lower = 500
	actualBounds, err := value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if actualBounds[0].Lower != bounds[0].Lower {
		t.Fatalf("ArrayBounds exposed mutable internal bounds: got %d, want %d", actualBounds[0].Lower, bounds[0].Lower)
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

func TestMultidimensionalArrayPreserveKeepsRowMajorCoordinatesWhenGrowingAndShrinking(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: -1, Upper: 2},
	}, Long(-1))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		indices []int64
		value   int64
	}{
		{[]int64{1, -1}, 11},
		{[]int64{1, 2}, 12},
		{[]int64{2, 0}, 20},
	} {
		if err := value.SetArrayAt(item.indices, Long(int32(item.value))); err != nil {
			t.Fatal(err)
		}
	}

	grown, err := value.ReDim([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: -1, Upper: 4},
	}, true)
	if err != nil {
		t.Fatalf("grow final dimension: %v", err)
	}
	for _, item := range []struct {
		indices []int64
		want    int64
	}{
		{[]int64{1, -1}, 11},
		{[]int64{1, 2}, 12},
		{[]int64{2, 0}, 20},
	} {
		got, err := grown.ArrayAt(item.indices)
		if err != nil {
			t.Fatal(err)
		}
		if number, _ := got.Int64(); number != item.want {
			t.Fatalf("grown[%v] = %v, want %d", item.indices, got, item.want)
		}
	}

	shrunk, err := grown.ReDim([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: -1, Upper: 0},
	}, true)
	if err != nil {
		t.Fatalf("shrink final dimension: %v", err)
	}
	for _, item := range []struct {
		indices []int64
		want    int64
	}{
		{[]int64{1, -1}, 11},
		{[]int64{2, 0}, 20},
	} {
		got, err := shrunk.ArrayAt(item.indices)
		if err != nil {
			t.Fatal(err)
		}
		if number, _ := got.Int64(); number != item.want {
			t.Fatalf("shrunk[%v] = %v, want %d", item.indices, got, item.want)
		}
	}
	if _, err := shrunk.ArrayAt([]int64{1, 2}); err == nil {
		t.Fatal("shrunk array must reject an index outside the new final bound")
	}
}

func TestThreeDimensionalReDimPreserveKeepsCoordinatesAcrossResize(t *testing.T) {
	originalBounds := []ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 3, Upper: 4},
		{Lower: -2, Upper: 0},
	}
	value, err := ArrayWithBounds(originalBounds, Long(-99))
	if err != nil {
		t.Fatal(err)
	}
	for i := int64(-1); i <= 0; i++ {
		for j := int64(3); j <= 4; j++ {
			for k := int64(-2); k <= 0; k++ {
				want := i*100 + j*10 + k
				if err := value.SetArrayAt([]int64{i, j, k}, Long(int32(want))); err != nil {
					t.Fatalf("set [%d,%d,%d]: %v", i, j, k, err)
				}
			}
		}
	}

	grown, err := value.ReDim([]ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 3, Upper: 4},
		{Lower: -2, Upper: 2},
	}, true)
	if err != nil {
		t.Fatalf("grow final dimension: %v", err)
	}
	for i := int64(-1); i <= 0; i++ {
		for j := int64(3); j <= 4; j++ {
			for k := int64(-2); k <= 0; k++ {
				got, err := grown.ArrayAt([]int64{i, j, k})
				if err != nil {
					t.Fatalf("read grown [%d,%d,%d]: %v", i, j, k, err)
				}
				want := i*100 + j*10 + k
				if number, _ := got.Int64(); number != want {
					t.Fatalf("grown[%d,%d,%d] = %v, want %d", i, j, k, got, want)
				}
			}
			for k := int64(1); k <= 2; k++ {
				got, err := grown.ArrayAt([]int64{i, j, k})
				if err != nil {
					t.Fatalf("read new default [%d,%d,%d]: %v", i, j, k, err)
				}
				if number, _ := got.Int64(); number != -99 {
					t.Fatalf("new element [%d,%d,%d] = %v, want default -99", i, j, k, got)
				}
			}
		}
	}

	shrunk, err := grown.ReDim([]ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 3, Upper: 4},
		{Lower: -2, Upper: -1},
	}, true)
	if err != nil {
		t.Fatalf("shrink final dimension: %v", err)
	}
	for i := int64(-1); i <= 0; i++ {
		for j := int64(3); j <= 4; j++ {
			for k := int64(-2); k <= -1; k++ {
				got, err := shrunk.ArrayAt([]int64{i, j, k})
				if err != nil {
					t.Fatalf("read shrunk [%d,%d,%d]: %v", i, j, k, err)
				}
				want := i*100 + j*10 + k
				if number, _ := got.Int64(); number != want {
					t.Fatalf("shrunk[%d,%d,%d] = %v, want %d", i, j, k, got, want)
				}
			}
		}
	}
	if _, err := shrunk.ArrayAt([]int64{-1, 3, 0}); !errors.Is(err, ErrArraySubscriptOutOfRange) {
		t.Fatalf("removed final-dimension coordinate error = %v, want out-of-range", err)
	}
}

func TestMultidimensionalArrayPreserveRejectsNonFinalDimensionChangesAtomically(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: 0, Upper: 2},
	}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{2, 1}, Long(21)); err != nil {
		t.Fatal(err)
	}

	invalid := []struct {
		name   string
		bounds []ArrayBound
	}{
		{"first dimension upper", []ArrayBound{{Lower: 1, Upper: 3}, {Lower: 0, Upper: 2}}},
		{"first dimension lower", []ArrayBound{{Lower: 0, Upper: 2}, {Lower: 0, Upper: 2}}},
		{"final dimension lower", []ArrayBound{{Lower: 1, Upper: 2}, {Lower: -1, Upper: 2}}},
		{"dimension count", []ArrayBound{{Lower: 1, Upper: 2}}},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := value.ReDim(tc.bounds, true); err == nil {
				t.Fatal("expected ReDim Preserve boundary error")
			}
			got, err := value.ArrayAt([]int64{2, 1})
			if err != nil {
				t.Fatal(err)
			}
			if number, _ := got.Int64(); number != 21 {
				t.Fatalf("source array changed after rejected Preserve: %v", got)
			}
		})
	}
}

func TestReDimPreserveRejectsElementThatCannotBeCopied(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an invalid payload introduced by an embedding host or a prior
	// runtime defect. Preserve must report the failed typed-element copy rather
	// than silently replacing the element with its default value.
	value.array[0] = String("not a Long")
	if _, err := value.ReDim([]ArrayBound{{Lower: 1, Upper: 3}}, true); err == nil {
		t.Fatal("ReDim Preserve must reject an element that cannot be copied")
	}
}

func TestReDimPreserveRejectsInconsistentSourceStorage(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{{Lower: -1, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	value.array = value.array[:2]
	if _, err := value.ReDim([]ArrayBound{{Lower: -1, Upper: 2}}, true); err == nil {
		t.Fatal("ReDim Preserve must reject storage that does not match declared bounds")
	}
}

func TestReDimPreserveRetainsEnumElementMetadata(t *testing.T) {
	enumValue, err := Long(17).WithEnumType("Priority", "ModuleA.Priority")
	if err != nil { t.Fatal(err) }
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 4, Upper: 5}}, enumValue)
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{5}, enumValue); err != nil { t.Fatal(err) }
	resized, err := value.ReDim([]ArrayBound{{Lower: 4, Upper: 7}}, true)
	if err != nil { t.Fatal(err) }
	got, err := resized.ArrayAt([]int64{5})
	if err != nil { t.Fatal(err) }
	name, identity, ok := got.EnumType()
	if !ok || name != "Priority" || identity != "ModuleA.Priority" {
		t.Fatalf("preserved enum metadata = %q, %q, %v", name, identity, ok)
	}
}

func TestReDimPreserveRetainsNestedUDTDeclarationIdentity(t *testing.T) {
	inner := UserDefinedValueWithIdentity("Inner", "ModuleA.Inner", map[string]Variant{"Count": Long(31)})
	outer := UserDefinedValueWithIdentity("Outer", "ModuleA.Outer", map[string]Variant{"Inner": inner})
	value, err := ArrayWithBounds([]ArrayBound{{Lower: -2, Upper: -1}}, outer)
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{-1}, outer); err != nil { t.Fatal(err) }
	resized, err := value.ReDim([]ArrayBound{{Lower: -2, Upper: 1}}, true)
	if err != nil { t.Fatal(err) }
	got, err := resized.ArrayAt([]int64{-1})
	if err != nil { t.Fatal(err) }
	name, err := got.UserDefinedTypeName()
	if err != nil || name != "Outer" { t.Fatalf("outer UDT name = %q, %v", name, err) }
	identity, err := got.UserDefinedTypeIdentity()
	if err != nil || identity != "ModuleA.Outer" { t.Fatalf("outer UDT identity = %q, %v", identity, err) }
	gotInner, err := got.Field("Inner")
	if err != nil { t.Fatal(err) }
	innerIdentity, err := gotInner.UserDefinedTypeIdentity()
	if err != nil || innerIdentity != "ModuleA.Inner" { t.Fatalf("nested UDT identity = %q, %v", innerIdentity, err) }
	count, err := gotInner.Field("Count")
	if err != nil { t.Fatal(err) }
	if number, _ := count.Int64(); number != 31 { t.Fatalf("nested UDT field = %v, want 31", count) }
}

func TestUDTArraySetAndReDimPreserveRetainDeclaredIdentity(t *testing.T) {
	record := UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]Variant{
		"Value": Long(42),
	})
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 3, Upper: 4}}, record)
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{4}, record); err != nil {
		t.Fatalf("assign same declared UDT: %v", err)
	}
	resized, err := value.ReDim([]ArrayBound{{Lower: 3, Upper: 6}}, true)
	if err != nil {
		t.Fatalf("ReDim Preserve UDT array: %v", err)
	}
	got, err := resized.ArrayAt([]int64{4})
	if err != nil { t.Fatal(err) }
	identity, err := got.UserDefinedTypeIdentity()
	if err != nil || identity != "ModuleA.Record" {
		t.Fatalf("preserved UDT identity = %q, %v", identity, err)
	}
	field, err := got.Field("Value")
	if err != nil { t.Fatal(err) }
	if number, _ := field.Int64(); number != 42 {
		t.Fatalf("preserved UDT field = %v, want 42", field)
	}
}

func TestUDTArraySetRejectsSameNamedForeignDeclaration(t *testing.T) {
	local := UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]Variant{
		"Value": Long(1),
	})
	foreign := UserDefinedValueWithIdentity("Record", "ModuleB.Record", map[string]Variant{
		"Value": Long(2),
	})
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, local)
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{0}, foreign); err == nil {
		t.Fatal("array assignment must reject a same-named UDT from another declaration")
	}
	got, err := value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	identity, err := got.UserDefinedTypeIdentity()
	if err != nil || identity != "ModuleA.Record" {
		t.Fatalf("failed assignment changed array element identity to %q, %v", identity, err)
	}
}


func TestReDimPreserveCopiesMultidimensionalRowsWithoutAliasing(t *testing.T) {
	record := UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]Variant{
		"Value": Long(7),
	})
	source, err := ArrayWithBounds([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: -1, Upper: 0},
	}, record)
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetArrayAt([]int64{2, 0}, record); err != nil {
		t.Fatal(err)
	}
	preserved, err := source.ReDim([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: -1, Upper: 2},
	}, true)
	if err != nil {
		t.Fatal(err)
	}

	// Mutating the source after Preserve must not mutate the resized array.
	changed, err := source.ArrayAt([]int64{2, 0})
	if err != nil {
		t.Fatal(err)
	}
	if err := changed.SetField("Value", Long(99)); err != nil {
		t.Fatal(err)
	}
	if err := source.SetArrayAt([]int64{2, 0}, changed); err != nil {
		t.Fatal(err)
	}
	got, err := preserved.ArrayAt([]int64{2, 0})
	if err != nil {
		t.Fatal(err)
	}
	field, err := got.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := field.Int64(); number != 7 {
		t.Fatalf("preserved row value = %v, want independent value 7", field)
	}
	newDefault, err := preserved.ArrayAt([]int64{2, 2})
	if err != nil {
		t.Fatal(err)
	}
	defaultField, err := newDefault.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := defaultField.Int64(); number != 7 {
		t.Fatalf("new element default field = %v, want 7", defaultField)
	}
}


func TestParamArrayIsAlwaysZeroBasedAndUsesEmptyElementDefault(t *testing.T) {
	values := []Variant{Long(10), String("twenty")}
	packed := ParamArray(values)
	bounds, err := packed.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("ParamArray bounds = %#v, want 0 To 1", bounds)
	}
	defaultValue, err := packed.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	if defaultValue.Kind() != EmptyKind {
		t.Fatalf("ParamArray element default = %v, want Empty", defaultValue.Kind())
	}
	values[0] = Long(99)
	first, err := packed.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Int64(); got != 10 {
		t.Fatalf("ParamArray first element = %v, want defensive copy 10", first)
	}
}


func TestParamArrayDeepClonesNestedArraysAndPreservesObjectIdentity(t *testing.T) {
	nested := Array([]Variant{Long(7)})
	object := &identityTestObject{value: 42}
	packed := ParamArray([]Variant{nested, ObjectValue(object)})

	// ParamArray owns a deep copy of nested language arrays.
	if err := nested.SetArrayAt([]int64{0}, Long(99)); err != nil {
		t.Fatal(err)
	}
	packedNested, err := packed.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	packedFirst, err := packedNested.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := packedFirst.Int64(); got != 7 {
		t.Fatalf("nested ParamArray element = %d, want isolated value 7", got)
	}

	// Object Variants are references: cloning the containing Variant array
	// must preserve the underlying VBA object identity, not duplicate objects.
	packedObject, err := packed.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	same, err := ObjectIs(packedObject, ObjectValue(object))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := same.Bool(); !got {
		t.Fatal("ParamArray object element lost its original object identity")
	}
}

// Source: array_errors_test.go
func TestMapErrorClassifiesUnallocatedArray(t *testing.T) {
	mapped := MapError(ErrArrayNotAllocated)
	if mapped.Number != ErrNumberSubscriptOutOfRange {
		t.Fatalf("array allocation error number = %d", mapped.Number)
	}
	if !errors.Is(mapped, ErrArrayNotAllocated) {
		t.Fatal("array allocation cause was lost")
	}
}

func TestMapErrorClassifiesArraySubscript(t *testing.T) {
	mapped := MapError(ErrArraySubscriptOutOfRange)
	if mapped.Number != ErrNumberSubscriptOutOfRange {
		t.Fatalf("array subscript error number = %d", mapped.Number)
	}
}

func TestMapErrorClassifiesArrayDimensionMismatch(t *testing.T) {
	mapped := MapError(ErrArrayDimensionMismatch)
	if mapped.Number != ErrNumberSubscriptOutOfRange {
		t.Fatalf("array dimension error number = %d", mapped.Number)
	}
}

func TestInvalidReDimPreserveHasDistinctCause(t *testing.T) {
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}, {Lower: 0, Upper: 1}}, Empty())
	if err != nil {
		t.Fatal(err)
	}
	_, err = array.ReDim([]ArrayBound{{Lower: 0, Upper: 2}, {Lower: 0, Upper: 1}}, true)
	if !errors.Is(err, ErrInvalidArrayPreserve) {
		t.Fatalf("ReDim Preserve error = %v, want ErrInvalidArrayPreserve", err)
	}
	if got := MapError(err).Number; got != ErrNumberApplicationDefined {
		t.Fatalf("invalid Preserve maps to %d, want application-defined 5", got)
	}
}

// Source: array_nested_udt_identity_test.go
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

// Source: array_nested_udt_preserve_test.go
func nestedIdentityParent(project string, value int32) Variant {
	leafName := project + ".Types.LeafRecord"
	parentName := project + ".Types.ParentRecord"
	leaf := UserDefinedValueWithIdentity("LeafRecord", leafName, map[string]Variant{
		"Value": Long(value),
	})
	return UserDefinedValueWithIdentity("ParentRecord", parentName, map[string]Variant{
		"Leaf": leaf,
	})
}

func TestReDimPreserveRetainsNestedUDTIdentityAndValues(t *testing.T) {
	initial := nestedIdentityParent("ProjectA", 7)
	array, err := ArrayWithBounds([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: 3, Upper: 4},
	}, initial)
	if err != nil {
		t.Fatal(err)
	}

	// Change one existing element through the normal typed-array write path.
	updated := nestedIdentityParent("ProjectA", 42)
	if err := array.SetArrayAt([]int64{2, 4}, updated); err != nil {
		t.Fatal(err)
	}

	resized, err := array.ReDim([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: 3, Upper: 5},
	}, true)
	if err != nil {
		t.Fatalf("ReDim Preserve failed: %v", err)
	}
	if got, _ := resized.ArrayBounds(); len(got) != 2 || got[1].Upper != 5 {
		t.Fatalf("bounds after Preserve = %#v, want final upper bound 5", got)
	}
	for _, indices := range [][]int64{{1, 3}, {1, 4}, {2, 3}} {
		value, err := resized.ArrayAt(indices)
		if err != nil {
			t.Fatal(err)
		}
		identity, _ := value.UserDefinedTypeIdentity()
		if identity != "ProjectA.Types.ParentRecord" {
			t.Fatalf("element %v parent identity = %q", indices, identity)
		}
		leaf, err := value.Field("Leaf")
		if err != nil {
			t.Fatal(err)
		}
		leafIdentity, _ := leaf.UserDefinedTypeIdentity()
		if leafIdentity != "ProjectA.Types.LeafRecord" {
			t.Fatalf("element %v nested identity = %q", indices, leafIdentity)
		}
	}
	preserved, err := resized.ArrayAt([]int64{2, 4})
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := preserved.Field("Leaf")
	field, _ := leaf.Field("Value")
	if got, _ := field.Int64(); got != 42 {
		t.Fatalf("preserved nested value = %d, want 42", got)
	}
	expanded, err := resized.ArrayAt([]int64{2, 5})
	if err != nil {
		t.Fatal(err)
	}
	expandedIdentity, _ := expanded.UserDefinedTypeIdentity()
	if expandedIdentity != "ProjectA.Types.ParentRecord" {
		t.Fatalf("new element parent identity = %q", expandedIdentity)
	}
	expandedLeaf, _ := expanded.Field("Leaf")
	expandedLeafIdentity, _ := expandedLeaf.UserDefinedTypeIdentity()
	if expandedLeafIdentity != "ProjectA.Types.LeafRecord" {
		t.Fatalf("new element nested identity = %q", expandedLeafIdentity)
	}
}

func TestReDimPreserveRejectsForeignNestedUDTIdentityWithoutChangingSource(t *testing.T) {
	local := nestedIdentityParent("ProjectA", 1)
	foreign := UserDefinedValueWithIdentity("ParentRecord", "ProjectA.Types.ParentRecord", map[string]Variant{
		"Leaf": UserDefinedValueWithIdentity("LeafRecord", "ProjectB.Types.LeafRecord", map[string]Variant{
			"Value": Long(99),
		}),
	})
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, local)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a malformed value arriving from an unchecked legacy/host path.
	array.array[1] = foreign.Clone()

	if _, err := array.ReDim([]ArrayBound{{Lower: 0, Upper: 2}}, true); err == nil {
		t.Fatal("ReDim Preserve accepted a foreign nested UDT identity")
	}
	stored, err := array.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := stored.Field("Leaf")
	if err != nil {
		t.Fatal(err)
	}
	identity, _ := leaf.UserDefinedTypeIdentity()
	if identity != "ProjectB.Types.LeafRecord" {
		t.Fatalf("failed ReDim Preserve mutated source identity to %q", identity)
	}
}

func TestReDimPreserveRecursivelyCoercesNestedTypedArrayElements(t *testing.T) {
	innerDefault, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 1}}, innerDefault)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an unchecked host boundary that supplied a String leaf into
	// an otherwise Long-declared nested array.
	incoming, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, String("73"))
	if err != nil {
		t.Fatal(err)
	}
	outer.array[0] = incoming
	resized, err := outer.ReDim([]ArrayBound{{Lower: 1, Upper: 2}}, true)
	if err != nil {
		t.Fatalf("ReDim Preserve did not coerce nested typed array: %v", err)
	}
	stored, err := resized.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := stored.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := leaf.Int64(); err != nil || got != 73 {
		t.Fatalf("preserved nested leaf = %v, %v; want Long 73", leaf, err)
	}
}

func TestReDimPreserveRejectsInvalidNestedScalarWithoutChangingSource(t *testing.T) {
	innerDefault, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 1}}, innerDefault)
	if err != nil {
		t.Fatal(err)
	}
	incoming, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, String("not numeric"))
	if err != nil {
		t.Fatal(err)
	}
	outer.array[0] = incoming
	if _, err := outer.ReDim([]ArrayBound{{Lower: 1, Upper: 2}}, true); err == nil {
		t.Fatal("ReDim Preserve accepted a non-convertible nested scalar")
	}
	original, err := outer.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := original.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := leaf.Text(); err != nil || got != "not numeric" {
		t.Fatalf("failed ReDim Preserve mutated source leaf to %q, %v", got, err)
	}
}

// ReDim Preserve must own each retained object reference independently and
// release every partially constructed reference when a later element fails.
type reDimObjectLeaseState struct {
	retains int
	closes  int
	active  int
}

type reDimObjectLeaseOwner struct {
	state *reDimObjectLeaseState
}

type reDimObjectLease struct {
	state *reDimObjectLeaseState
	closed bool
}

func (owner *reDimObjectLeaseOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	owner.state.active++
	return &reDimObjectLease{state: owner.state}, nil
}

func (lease *reDimObjectLease) Close() error {
	if lease.closed {
		return nil
	}
	lease.closed = true
	lease.state.closes++
	lease.state.active--
	return nil
}

func TestReDimPreserveBalancesObjectReferencesOnSuccessAndFailure(t *testing.T) {
	t.Run("successful preserve owns independent references", func(t *testing.T) {
		state := &reDimObjectLeaseState{}
		owner := &reDimObjectLeaseOwner{state: state}
		source, err := ArrayWithBounds([]ArrayBound{{Lower: -1, Upper: 0}}, ObjectValue(owner))
		if err != nil {
			t.Fatal(err)
		}
		resized, err := source.ReDim([]ArrayBound{{Lower: -1, Upper: 1}}, true)
		if err != nil {
			t.Fatalf("ReDim Preserve object array: %v", err)
		}
		if state.active != 4 {
			t.Fatalf("active object leases after Preserve = %d, want 4 (default plus three elements)", state.active)
		}
		if err := CloseOwnedObjectReferences(resized); err != nil {
			t.Fatalf("close preserved array: %v", err)
		}
		if state.active != 0 || state.retains != state.closes {
			t.Fatalf("object lease accounting after close: active=%d retains=%d closes=%d", state.active, state.retains, state.closes)
		}
		// The source remains independently readable after the resized owner is closed.
		if _, err := source.ArrayAt([]int64{-1}); err != nil {
			t.Fatalf("source changed after closing preserved result: %v", err)
		}
	})

	t.Run("failed preserve releases partial result", func(t *testing.T) {
		state := &reDimObjectLeaseState{}
		owner := &reDimObjectLeaseOwner{state: state}
		source, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, ObjectValue(owner))
		if err != nil {
			t.Fatal(err)
		}
		// Force the second preserved element to fail after the first one has
		// already been retained into the new array.
		source.array[1] = String("not an object")
		if _, err := source.ReDim([]ArrayBound{{Lower: 0, Upper: 2}}, true); err == nil {
			t.Fatal("ReDim Preserve accepted an incompatible object element")
		}
		if state.active != 0 || state.retains != state.closes {
			t.Fatalf("partial ReDim result leaked object leases: active=%d retains=%d closes=%d", state.active, state.retains, state.closes)
		}
	})
}

// Source: array_object_cleanup_multiple_release_failures_test.go
var (
	errArrayLeaseOne   = errors.New("array lease one release failed")
	errArrayLeaseThree = errors.New("array lease three release failed")
)

type arrayMultiFailureState struct {
	attempts map[int]int
	order    []int
}

type arrayMultiFailureOwner struct {
	state *arrayMultiFailureState
	id    int
}

type arrayMultiFailureLease struct {
	state *arrayMultiFailureState
	id    int
}

func (owner *arrayMultiFailureOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return &arrayMultiFailureLease{state: owner.state, id: owner.id}, nil
}

func (lease *arrayMultiFailureLease) Close() error {
	lease.state.attempts[lease.id]++
	lease.state.order = append(lease.state.order, lease.id)
	if lease.state.attempts[lease.id] == 1 {
		switch lease.id {
		case 1:
			return errArrayLeaseOne
		case 3:
			return errArrayLeaseThree
		}
	}
	return nil
}

func TestCloseOwnedObjectReferencesAggregatesAndRetriesMultipleArrayReleaseFailures(t *testing.T) {
	state := &arrayMultiFailureState{attempts: make(map[int]int)}
	source := Array([]Variant{
		ObjectValue(&arrayMultiFailureOwner{state: state, id: 1}),
		ObjectValue(&arrayMultiFailureOwner{state: state, id: 2}),
		ObjectValue(&arrayMultiFailureOwner{state: state, id: 3}),
	})
	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("clone array references: %v", err)
	}

	err = CloseOwnedObjectReferences(owned)
	if !errors.Is(err, errArrayLeaseOne) || !errors.Is(err, errArrayLeaseThree) {
		t.Fatalf("close error = %v, want both independent Release failures", err)
	}
	if want := []int{3, 2, 1}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("first close order = %v, want %v", state.order, want)
	}
	if state.attempts[1] != 1 || state.attempts[2] != 1 || state.attempts[3] != 1 {
		t.Fatalf("first close attempts = %#v, want one attempt per element", state.attempts)
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry array cleanup: %v", err)
	}
	if want := []int{3, 2, 1, 3, 1}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("release order after retry = %v, want %v", state.order, want)
	}
	if state.attempts[1] != 2 || state.attempts[2] != 1 || state.attempts[3] != 2 {
		t.Fatalf("attempts after retry = %#v, want failed elements twice and successful element once", state.attempts)
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent array close: %v", err)
	}
	if want := []int{3, 2, 1, 3, 1}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("idempotent close changed release order = %v, want %v", state.order, want)
	}
}

// Source: array_object_cleanup_panic_retry_test.go
type arrayPanicRetryState struct {
	attempts map[string]int
	order    []string
}

type arrayPanicRetryObject struct {
	state *arrayPanicRetryState
	name  string
}

func (o *arrayPanicRetryObject) CloneAutomationObjectReference() (Object, error) {
	return &arrayPanicRetryObject{state: o.state, name: o.name}, nil
}

func (o *arrayPanicRetryObject) Close() error {
	o.state.attempts[o.name]++
	o.state.order = append(o.state.order, o.name)
	if o.state.attempts[o.name] == 1 && o.name == "Charlie" {
		panic(errors.New("injected array element Release panic"))
	}
	if o.state.attempts[o.name] == 1 && o.name == "Default" {
		panic(errors.New("injected array default Release panic"))
	}
	return nil
}

func TestCloseOwnedObjectReferencesRetriesArrayElementsAfterReleasePanic(t *testing.T) {
	state := &arrayPanicRetryState{attempts: make(map[string]int)}
	source := Array([]Variant{
		ObjectValue(&arrayPanicRetryObject{state: state, name: "Alpha"}),
		ObjectValue(&arrayPanicRetryObject{state: state, name: "Bravo"}),
		ObjectValue(&arrayPanicRetryObject{state: state, name: "Charlie"}),
	})
	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("clone array references: %v", err)
	}

	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = CloseOwnedObjectReferences(owned)
	}()
	if !panicked {
		t.Fatal("CloseOwnedObjectReferences did not propagate array element Release panic")
	}
	if state.attempts["Charlie"] != 1 || state.attempts["Bravo"] != 0 || state.attempts["Alpha"] != 0 {
		t.Fatalf("attempts after panic = %#v, want only Charlie attempted", state.attempts)
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry array cleanup: %v", err)
	}
	if want := []string{"Charlie", "Charlie", "Bravo", "Alpha"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("release order across retry = %v, want %v", state.order, want)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent array cleanup: %v", err)
	}
	if len(state.order) != 4 {
		t.Fatalf("release attempts after idempotent close = %v, want no additional release", state.order)
	}
}

func TestCloseOwnedObjectReferencesRetriesUnallocatedArrayDefaultAfterReleasePanic(t *testing.T) {
	state := &arrayPanicRetryState{attempts: make(map[string]int)}
	source := UnallocatedArrayWithDefault(ObjectValue(&arrayPanicRetryObject{state: state, name: "Default"}))
	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("clone array default reference: %v", err)
	}

	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = CloseOwnedObjectReferences(owned)
	}()
	if !panicked {
		t.Fatal("CloseOwnedObjectReferences did not propagate array default Release panic")
	}
	if state.attempts["Default"] != 1 {
		t.Fatalf("default Release attempts after panic = %d, want 1", state.attempts["Default"])
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry array default cleanup: %v", err)
	}
	if state.attempts["Default"] != 2 {
		t.Fatalf("default Release attempts after retry = %d, want 2", state.attempts["Default"])
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent array default cleanup: %v", err)
	}
	if state.attempts["Default"] != 2 {
		t.Fatalf("default Release attempts after idempotent close = %d, want 2", state.attempts["Default"])
	}
}

// Source: array_reference_test.go
func TestArrayArgumentMetadataValidatesAndClonesBounds(t *testing.T) {
	metadata := ArrayArgumentMetadata{
		ElementDefault: Long(0),
		Fixed: true,
		Bounds: []ArrayBound{{Lower: -2, Upper: 3}, {Lower: 1, Upper: 4}},
		ElementTypeIdentity: "project-a:module-a:Long",
	}
	if err := metadata.Validate(); err != nil {
		t.Fatalf("valid metadata rejected: %v", err)
	}
	cloned := metadata.Clone()
	cloned.Bounds[0].Lower = 99
	if metadata.Bounds[0].Lower != -2 {
		t.Fatalf("Clone shared bounds storage: original lower = %d", metadata.Bounds[0].Lower)
	}
	if cloned.ElementDefault.Kind() != LongKind {
		t.Fatalf("cloned element default kind = %v, want Long", cloned.ElementDefault.Kind())
	}
}

func TestArrayArgumentMetadataAllowsUnallocatedDynamicArray(t *testing.T) {
	metadata := ArrayArgumentMetadata{ElementDefault: String(""), Fixed: false}
	if err := metadata.Validate(); err != nil {
		t.Fatalf("unallocated dynamic metadata rejected: %v", err)
	}
}

func TestArrayArgumentMetadataRejectsInvalidDeclarationShape(t *testing.T) {
	tests := []struct {
		name string
		metadata ArrayArgumentMetadata
	}{
		{name: "fixed without bounds", metadata: ArrayArgumentMetadata{ElementDefault: Long(0), Fixed: true}},
		{name: "array element default", metadata: ArrayArgumentMetadata{ElementDefault: Array(nil)}},
		{name: "missing element default", metadata: ArrayArgumentMetadata{ElementDefault: Missing()}},
		{name: "invalid bounds", metadata: ArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 4, Upper: 2}}}},
		{name: "bounds exceed runtime limit", metadata: ArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: maxArrayElements}}}},
		{name: "object identity without type", metadata: ArrayArgumentMetadata{ElementDefault: Nothing(), ObjectTypeIdentity: "project-a:class-a"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.metadata.Validate(); err == nil {
				t.Fatal("expected invalid array metadata")
			}
		})
	}
}


func TestArrayArgumentMetadataValidatesObjectElementDeclaration(t *testing.T) {
	valid := ArrayArgumentMetadata{
		ElementDefault: Nothing(),
		Fixed: true,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		ObjectTypeName: "Range",
		ObjectTypeIdentity: "project-a:module-a:Range",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid object array metadata rejected: %v", err)
	}

	tests := []struct {
		name string
		change func(*ArrayArgumentMetadata)
	}{
		{
			name: "missing declaration identity",
			change: func(m *ArrayArgumentMetadata) { m.ObjectTypeIdentity = "" },
		},
		{
			name: "non-Nothing element default",
			change: func(m *ArrayArgumentMetadata) { m.ElementDefault = String("not Nothing") },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			metadata := valid.Clone()
			test.change(&metadata)
			if err := metadata.Validate(); err == nil {
				t.Fatal("expected invalid object array metadata")
			}
		})
	}
}


// ElementDefault may carry a project-scoped declaration identity. The
// metadata identity must not silently describe a different Enum or UDT.
func TestArrayArgumentMetadataRejectsConflictingElementDeclarationIdentity(t *testing.T) {
	enumDefault, err := Long(0).WithEnumType("Mode", "project-a:module-a:Mode")
	if err != nil {
		t.Fatal(err)
	}
	udtDefault := UserDefinedValueWithIdentity("Record", "project-a:module-a:Record", map[string]Variant{
		"Value": Long(0),
	})

	tests := []struct {
		name string
		metadata ArrayArgumentMetadata
	}{
		{
			name: "Enum identity mismatch",
			metadata: ArrayArgumentMetadata{
				ElementDefault: enumDefault,
				ElementTypeIdentity: "project-b:module-b:Mode",
			},
		},
		{
			name: "UDT identity mismatch",
			metadata: ArrayArgumentMetadata{
				ElementDefault: udtDefault,
				ElementTypeIdentity: "project-b:module-b:Record",
			},
		},
		{
			name: "Enum identity omitted",
			metadata: ArrayArgumentMetadata{ElementDefault: enumDefault},
		},
		{
			name: "UDT identity omitted",
			metadata: ArrayArgumentMetadata{ElementDefault: udtDefault},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.metadata.Validate(); err == nil {
				t.Fatal("expected conflicting declaration identity to be rejected")
			}
		})
	}
}

func TestArrayArgumentMetadataAcceptsMatchingElementDeclarationIdentity(t *testing.T) {
	enumDefault, err := Long(0).WithEnumType("Mode", "project-a:module-a:Mode")
	if err != nil {
		t.Fatal(err)
	}
	udtIdentity := "project-a:module-a:Record"
	udtDefault := UserDefinedValueWithIdentity("Record", udtIdentity, map[string]Variant{
		"Value": Long(0),
	})
	for _, metadata := range []ArrayArgumentMetadata{
		{ElementDefault: enumDefault, ElementTypeIdentity: "project-a:module-a:Mode"},
		{ElementDefault: udtDefault, ElementTypeIdentity: udtIdentity},
	} {
		if err := metadata.Validate(); err != nil {
			t.Fatalf("matching declaration identity rejected: %v", err)
		}
	}
}


// Identity-less declaration values remain available to legacy adapters. The
// interpreter performs the stronger project-scoped check when binding a
// concrete Enum/UDT parameter.
func TestArrayArgumentMetadataKeepsIdentitylessLegacyDefaultsCompatible(t *testing.T) {
	legacyUDT := UserDefinedValue("Record", map[string]Variant{
		"Value": Long(0),
	})
	for _, metadata := range []ArrayArgumentMetadata{
		{ElementDefault: Long(0)},
		{ElementDefault: legacyUDT},
	} {
		if err := metadata.Validate(); err != nil {
			t.Fatalf("identity-less legacy element default rejected: %v", err)
		}
	}
}

// Array metadata is retained across Host ByRef staging and rollback. Its
// element default can itself be a structured value, so Clone must isolate
// nested UDT fields as well as the bounds slice.
func TestArrayArgumentMetadataCloneIsolatesNestedUDTDefault(t *testing.T) {
	const identity = "project-a:module-a:Record"
	metadata := ArrayArgumentMetadata{
		ElementDefault: UserDefinedValueWithIdentity("Record", identity, map[string]Variant{
			"Count": Long(7),
			"Label": String("original"),
		}),
		Bounds: []ArrayBound{{Lower: -1, Upper: 2}},
		ElementTypeIdentity: identity,
	}

	cloned := metadata.Clone()
	if err := cloned.ElementDefault.SetField("Count", Long(99)); err != nil {
		t.Fatalf("mutate cloned UDT default: %v", err)
	}
	if err := cloned.ElementDefault.SetField("Label", String("changed")); err != nil {
		t.Fatalf("mutate cloned UDT string field: %v", err)
	}
	cloned.Bounds[0].Lower = 10

	count, err := metadata.ElementDefault.Field("Count")
	if err != nil {
		t.Fatalf("read original UDT Count: %v", err)
	}
	if got, err := count.Int64(); err != nil || got != 7 {
		t.Fatalf("original UDT Count = %v, %v; want 7", count, err)
	}
	label, err := metadata.ElementDefault.Field("Label")
	if err != nil {
		t.Fatalf("read original UDT Label: %v", err)
	}
	if got, err := label.Text(); err != nil || got != "original" {
		t.Fatalf("original UDT Label = %q, %v; want original", got, err)
	}
	if metadata.Bounds[0].Lower != -1 {
		t.Fatalf("Clone shared bounds storage: original lower = %d, want -1", metadata.Bounds[0].Lower)
	}
	if metadata.ElementTypeIdentity != identity {
		t.Fatalf("Clone changed element declaration identity: %q", metadata.ElementTypeIdentity)
	}
}

// Source: array_reference_validation_test.go
func TestArrayArgumentMetadataValidateValueChecksScalarDefault(t *testing.T) {
	bounds := []ArrayBound{{Lower: 0, Upper: 1}}
	value, err := ArrayWithBounds(bounds, Long(1))
	if err != nil {
		t.Fatal(err)
	}
	metadata := ArrayArgumentMetadata{ElementDefault: Long(0), Bounds: bounds}
	if err := metadata.ValidateValue(value); err == nil {
		t.Fatal("accepted array whose scalar element default differs from metadata")
	}

	matching, err := ArrayWithBounds(bounds, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := metadata.ValidateValue(matching); err != nil {
		t.Fatalf("matching scalar element default rejected: %v", err)
	}
}

func TestArrayArgumentMetadataValidateValueChecksNestedUDTArrayShape(t *testing.T) {
	expectedChildren, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	actualChildren, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	expectedParent := UserDefinedValueWithIdentity("Parent", "project.Parent", map[string]Variant{
		"Children": expectedChildren,
	})
	actualParent := UserDefinedValueWithIdentity("Parent", "project.Parent", map[string]Variant{
		"Children": actualChildren,
	})
	outerBounds := []ArrayBound{{Lower: 0, Upper: 0}}
	value, err := ArrayWithBounds(outerBounds, actualParent)
	if err != nil {
		t.Fatal(err)
	}
	metadata := ArrayArgumentMetadata{ElementDefault: expectedParent, Bounds: outerBounds}
	if err := metadata.ValidateValue(value); err == nil {
		t.Fatal("accepted UDT array with nested array field bounds drift")
	}
}

func TestArrayArgumentMetadataValidateValueAcceptsUDTDataWithMatchingShape(t *testing.T) {
	expectedParent := UserDefinedValueWithIdentity("Parent", "project.Parent", map[string]Variant{
		"Count": Long(0),
		"Name": String(""),
	})
	actualParent := UserDefinedValueWithIdentity("Parent", "project.Parent", map[string]Variant{
		"Count": Long(42),
		"Name": String("changed"),
	})
	bounds := []ArrayBound{{Lower: -1, Upper: 0}}
	value, err := ArrayWithBounds(bounds, actualParent)
	if err != nil {
		t.Fatal(err)
	}
	metadata := ArrayArgumentMetadata{
		ElementDefault:      expectedParent,
		Bounds:              bounds,
		ElementTypeIdentity: "project.Parent",
	}
	if err := metadata.ValidateValue(value); err != nil {
		t.Fatalf("matching UDT declaration shape rejected due to field data: %v", err)
	}
}

// Source: array_reference_versioned_test.go
type versionedArrayReferenceTestAdapter struct {
	value    Variant
	metadata ArrayArgumentMetadata
	version  string
}

func (a *versionedArrayReferenceTestAdapter) Read() (Variant, error) {
	return a.value.Clone(), nil
}

func (a *versionedArrayReferenceTestAdapter) Write(value Variant) error {
	a.value = value.Clone()
	return nil
}

func (a *versionedArrayReferenceTestAdapter) ArrayMetadata() (ArrayArgumentMetadata, error) {
	return a.metadata.Clone(), nil
}

func (a *versionedArrayReferenceTestAdapter) ReadArrayWithMetadataAndVersion() (Variant, ArrayArgumentMetadata, string, error) {
	return a.value.Clone(), a.metadata.Clone(), a.version, nil
}

func (a *versionedArrayReferenceTestAdapter) CompareAndWriteArray(expectedVersion string, value Variant, metadata ArrayArgumentMetadata) (string, error) {
	if expectedVersion != a.version {
		return a.version, ErrHostArrayVersionConflict
	}
	a.value = value.Clone()
	a.metadata = metadata.Clone()
	a.version = a.version + "-next"
	return a.version, nil
}

var _ VersionedArrayArgumentReference = (*versionedArrayReferenceTestAdapter)(nil)

func TestVersionedArrayArgumentReferenceReturnsDefensiveSnapshot(t *testing.T) {
	adapter := &versionedArrayReferenceTestAdapter{
		value: Array(nil),
		metadata: ArrayArgumentMetadata{
			ElementDefault: Long(0),
			Bounds: []ArrayBound{{Lower: -2, Upper: 3}},
			ElementTypeIdentity: "project-a:module-a:Long",
		},
		version: "v1",
	}

	value, metadata, version, err := adapter.ReadArrayWithMetadataAndVersion()
	if err != nil {
		t.Fatalf("ReadArrayWithMetadataAndVersion: %v", err)
	}
	if value.Kind() != ArrayKind {
		t.Fatalf("snapshot value kind = %v, want Array", value.Kind())
	}
	if version != "v1" {
		t.Fatalf("snapshot version = %q, want v1", version)
	}
	metadata.Bounds[0].Lower = 99
	if adapter.metadata.Bounds[0].Lower != -2 {
		t.Fatalf("snapshot metadata aliases adapter bounds: got %d", adapter.metadata.Bounds[0].Lower)
	}
}

func TestVersionedArrayArgumentReferenceCompareAndWriteIsConditional(t *testing.T) {
	adapter := &versionedArrayReferenceTestAdapter{
		value: Array(nil),
		metadata: ArrayArgumentMetadata{ElementDefault: Long(0)},
		version: "v1",
	}

	newVersion, err := adapter.CompareAndWriteArray("v1", Array(nil), ArrayArgumentMetadata{
		ElementDefault: String(""),
		Bounds: []ArrayBound{{Lower: 1, Upper: 2}},
	})
	if err != nil {
		t.Fatalf("CompareAndWriteArray: %v", err)
	}
	if newVersion != "v1-next" {
		t.Fatalf("new version = %q, want v1-next", newVersion)
	}
	if adapter.metadata.ElementDefault.Kind() != StringKind || len(adapter.metadata.Bounds) != 1 {
		t.Fatalf("value and metadata were not replaced together: %#v", adapter.metadata)
	}

	before := adapter.metadata.Clone()
	if _, err := adapter.CompareAndWriteArray("stale", Array(nil), ArrayArgumentMetadata{ElementDefault: Long(9)}); !errors.Is(err, ErrHostArrayVersionConflict) {
		t.Fatalf("stale CompareAndWriteArray error = %v, want version conflict", err)
	}
	if adapter.metadata.ElementDefault.Kind() != before.ElementDefault.Kind() ||
		len(adapter.metadata.Bounds) != len(before.Bounds) ||
		adapter.metadata.Bounds[0] != before.Bounds[0] {
		t.Fatalf("version conflict mutated metadata: got %#v, want %#v", adapter.metadata, before)
	}
}

type reDimRetryLeaseState struct {
	active int
	attempts int
	failFirst bool
}

type reDimRetryLeaseOwner struct { state *reDimRetryLeaseState }

type reDimRetryLease struct {
	state *reDimRetryLeaseState
	closed bool
}

func (owner *reDimRetryLeaseOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.active++
	return &reDimRetryLease{state: owner.state}, nil
}

func (lease *reDimRetryLease) Close() error {
	if lease.closed { return nil }
	lease.state.attempts++
	if lease.state.failFirst {
		lease.state.failFirst = false
		return errors.New("injected ReDim rollback release failure")
	}
	lease.closed = true
	lease.state.active--
	return nil
}

func TestReDimPreserveRetainsFailedRollbackCleanupForSourceRetry(t *testing.T) {
	state := &reDimRetryLeaseState{failFirst: true}
	source, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, ObjectValue(&reDimRetryLeaseOwner{state: state}))
	if err != nil { t.Fatalf("create source: %v", err) }
	// Remove one source element from the declared object shape after releasing
	// its owned lease, so the second preserved element triggers a late failure.
	if err := CloseOwnedObjectReferences(source.array[1]); err != nil { t.Fatalf("close replaced source element: %v", err) }
	source.array[1] = String("not an object")

	_, err = source.ReDim([]ArrayBound{{Lower: 0, Upper: 2}}, true)
	if err == nil || !strings.Contains(err.Error(), "release incomplete ReDim result") {
		t.Fatalf("ReDim Preserve error = %v, want primary failure plus rollback cleanup failure", err)
	}
	if state.active != 1 {
		t.Fatalf("active leases after failed ReDim = %d, want exactly one failed rollback lease retained for retry", state.active)
	}

	if err := CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("source cleanup should retry failed ReDim rollback lease: %v", err)
	}
	if state.active != 0 {
		t.Fatalf("active leases after source cleanup retry = %d, want zero", state.active)
	}
	attempts := state.attempts
	if err := CloseOwnedObjectReferences(source); err != nil { t.Fatalf("idempotent source cleanup: %v", err) }
	if state.active != 0 || state.attempts != attempts {
		t.Fatalf("idempotent cleanup changed lease state: active=%d attempts=%d (before %d)", state.active, state.attempts, attempts)
	}
}
