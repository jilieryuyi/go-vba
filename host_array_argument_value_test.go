package govba_test

// ---- Consolidated from host_array_argument_value_test.go ----
import (
	"errors"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

func TestHostArrayArgumentMetadataValidateValue(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{
		ElementDefault: govba.Long(0),
		Bounds: []govba.ArrayBound{{Lower: -2, Upper: 2}},
	}
	value, err := govba.ArrayWithBounds(metadata.Bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := metadata.ValidateValue(value); err != nil {
		t.Fatalf("matching array value rejected: %v", err)
	}

	tests := []struct {
		name  string
		value govba.Value
	}{
		{
			name: "non-array value",
			value: govba.Empty(),
		},
		{
			name: "different bounds",
			value: mustPublicHostArray(t, []govba.ArrayBound{{Lower: 0, Upper: 4}}, govba.Long(0)),
		},
		{
			name: "different element subtype",
			value: mustPublicHostArray(t, metadata.Bounds, govba.String("")),
		},
		{
			name: "different scalar element default",
			value: mustPublicHostArray(t, metadata.Bounds, govba.Long(1)),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := metadata.ValidateValue(test.value); err == nil {
				t.Fatal("accepted value inconsistent with Host array metadata")
			}
		})
	}
}

func TestHostArrayArgumentMetadataValidateUnallocatedArrayValue(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0)}
	value := govba.UnallocatedArrayWithDefault(govba.Long(0))
	if err := metadata.ValidateValue(value); err != nil {
		t.Fatalf("matching unallocated dynamic array rejected: %v", err)
	}
}

func mustPublicHostArray(t *testing.T, bounds []govba.ArrayBound, initial govba.Value) govba.Value {
	t.Helper()
	value, err := govba.ArrayWithBounds(bounds, initial)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestHostArrayArgumentMetadataValidateValueRejectsInvalidMetadata(t *testing.T) {
	value := mustPublicHostArray(t, []govba.ArrayBound{{Lower: 0, Upper: 1}}, govba.Long(0))
	tests := []struct {
		name     string
		metadata govba.HostArrayArgumentMetadata
	}{
		{
			name: "fixed array without bounds",
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Fixed: true},
		},
		{
			name: "invalid bounds",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Bounds: []govba.ArrayBound{{Lower: 2, Upper: 1}},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.metadata.ValidateValue(value); err == nil {
				t.Fatal("accepted invalid metadata while validating an array value")
			}
		})
	}
}

func TestHostArrayArgumentMetadataValidateValueIsReadOnly(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{
		ElementDefault: govba.Long(0),
		Bounds: []govba.ArrayBound{{Lower: -1, Upper: 1}},
	}
	value := mustPublicHostArray(t, metadata.Bounds, govba.Long(0))
	beforeValue := value.Clone()
	beforeMetadata := metadata.Clone()
	if err := metadata.ValidateValue(value); err != nil {
		t.Fatal(err)
	}
	beforeBounds, _ := beforeValue.ArrayBounds()
	afterBounds, _ := value.ArrayBounds()
	beforeElements, _ := beforeValue.Elements()
	afterElements, _ := value.Elements()
	if len(beforeBounds) != len(afterBounds) || len(beforeElements) != len(afterElements) {
		t.Fatal("ValidateValue changed array shape")
	}
	for i := range beforeBounds {
		if beforeBounds[i] != afterBounds[i] {
			t.Fatal("ValidateValue changed array bounds")
		}
	}
	for i := range beforeElements {
		beforeNumber, beforeErr := beforeElements[i].Int64()
		afterNumber, afterErr := afterElements[i].Int64()
		if beforeErr != nil || afterErr != nil || beforeNumber != afterNumber {
			t.Fatal("ValidateValue changed array contents")
		}
	}
	if len(metadata.Bounds) != len(beforeMetadata.Bounds) ||
		metadata.Bounds[0] != beforeMetadata.Bounds[0] ||
		metadata.ElementDefault.Kind() != beforeMetadata.ElementDefault.Kind() {
		t.Fatal("ValidateValue mutated the supplied metadata")
	}
}


type publicSessionArrayReference struct {
	value    govba.Value
	metadata govba.HostArrayArgumentMetadata
	reads    int
	writes   int
}

func (r *publicSessionArrayReference) Read() (govba.Value, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *publicSessionArrayReference) Write(value govba.Value) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *publicSessionArrayReference) ArrayMetadata() (govba.HostArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}

var _ govba.HostArrayArgumentReference = (*publicSessionArrayReference)(nil)

type publicSessionVersionedArrayReference struct {
 value govba.Value
 metadata govba.HostArrayArgumentMetadata
 version string
 reads int
 writes int
}
func (r *publicSessionVersionedArrayReference) Read() (govba.Value, error) { r.reads++; return r.value.Clone(), nil }
func (r *publicSessionVersionedArrayReference) Write(value govba.Value) error { r.writes++; r.value = value.Clone(); return nil }
func (r *publicSessionVersionedArrayReference) ArrayMetadata() (govba.HostArrayArgumentMetadata, error) { return r.metadata.Clone(), nil }
func (r *publicSessionVersionedArrayReference) ArgumentReferenceIdentity() string { return "public-session-versioned-array" }
func (r *publicSessionVersionedArrayReference) ArrayStorageIdentity() string { return "public-session-versioned-array" }
func (r *publicSessionVersionedArrayReference) ReadArrayWithMetadataAndVersion() (govba.Value, govba.HostArrayArgumentMetadata, string, error) { r.reads++; return r.value.Clone(), r.metadata.Clone(), r.version, nil }
func (r *publicSessionVersionedArrayReference) CompareAndWriteArray(expected string, value govba.Value, metadata govba.HostArrayArgumentMetadata) (string, error) {
 if expected != r.version { return r.version, govba.ErrHostArrayVersionConflict }
 if err := metadata.ValidateValue(value); err != nil { return r.version, err }
 r.value = value.Clone(); r.metadata = metadata.Clone(); r.version = "v2"; r.writes++; return r.version, nil
}
var _ govba.VersionedHostArrayArgumentReference = (*publicSessionVersionedArrayReference)(nil)

type publicSessionConflictingArrayReference struct {
	publicSessionVersionedArrayReference
	conflictOnce bool
}

func (r *publicSessionConflictingArrayReference) CompareAndWriteArray(expected string, value govba.Value, metadata govba.HostArrayArgumentMetadata) (string, error) {
	if r.conflictOnce {
		r.conflictOnce = false
		// Simulate a concurrent Host writer winning after the VBA snapshot.
		concurrent, err := govba.ArrayWithBounds([]govba.ArrayBound{{Lower: -2, Upper: 0}}, govba.Long(0))
		if err != nil {
			return r.version, err
		}
		for index, number := range map[int64]int32{-2: 101, -1: 202, 0: 303} {
			if err := concurrent.SetArrayAt([]int64{index}, govba.Long(number)); err != nil {
				return r.version, err
			}
		}
		r.value = concurrent
		r.metadata = govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
			Bounds: []govba.ArrayBound{{Lower: -2, Upper: 0}},
		}
		r.version = "v2"
		return r.version, govba.ErrHostArrayVersionConflict
	}
	return r.publicSessionVersionedArrayReference.CompareAndWriteArray(expected, value, metadata)
}

var _ govba.VersionedHostArrayArgumentReference = (*publicSessionConflictingArrayReference)(nil)



// This exercises the exported Session entry point, not just the internal
// array evaluator: declaration metadata, array value, VBA mutation and
// Host write-back must all describe the same allocated array.
func TestExternalSessionByRefArrayMutationWritesBackValueAndMetadataShape(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatalf("create Host array: %v", err)
	}
	if err := value.SetArrayAt([]int64{-1}, govba.Long(4)); err != nil {
		t.Fatalf("set first element: %v", err)
	}
	if err := value.SetArrayAt([]int64{0}, govba.Long(8)); err != nil {
		t.Fatalf("set second element: %v", err)
	}
	if err := value.SetArrayAt([]int64{1}, govba.Long(12)); err != nil {
		t.Fatalf("set third element: %v", err)
	}
	reference := &publicSessionArrayReference{
		value: value,
		metadata: govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
			Bounds: bounds,
		},
	}

	session := govba.NewSession()
	source := `Public Sub UpdateValues(ByRef values() As Long)
    values(-1) = values(-1) + 10
    values(0) = values(0) + 20
    values(1) = values(1) + 30
End Sub`
	if err := session.RegisterModule("PublicArrayByRef", source); err != nil {
		t.Fatalf("register array procedure: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"PublicArrayByRef", "UpdateValues",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke public array ByRef procedure: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host Read/Write calls = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read written array bounds: %v", err)
	}
	if len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("written array bounds = %#v, want %#v", gotBounds, bounds)
	}
	for index, want := range map[int64]int64{-1: 14, 0: 28, 1: 42} {
		got, err := reference.value.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read written element %d: %v", index, err)
		}
		if number, err := got.Int64(); err != nil || number != want {
			t.Fatalf("written element %d = %d, err=%v; want %d", index, number, err, want)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// An unallocated dynamic Host array must remain a valid ByRef argument. VBA
// may allocate it with ReDim during the call; the public Session bridge must
// publish the new allocation and preserve its non-zero lower bound.
func TestExternalSessionByRefUnallocatedArrayReDimWritesBackAllocation(t *testing.T) {
	reference := &publicSessionArrayReference{
		value: govba.UnallocatedArrayWithDefault(govba.Long(0)),
		metadata: govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
		},
	}
	session := govba.NewSession()
	source := `Public Sub AllocateValues(ByRef values() As Long)
    ReDim values(2 To 3)
    values(2) = 21
    values(3) = 34
End Sub`
	if err := session.RegisterModule("PublicArrayReDim", source); err != nil {
		t.Fatalf("register ReDim procedure: %v", err)
	}
	_, _, err := session.InvokePublicProcedureWithHostArguments(
		"PublicArrayReDim", "AllocateValues",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke public ReDim procedure: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host Read/Write calls = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if !reference.value.IsArrayAllocated() {
		t.Fatal("Host array remained unallocated after VBA ReDim")
	}
	bounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read ReDim bounds: %v", err)
	}
	wantBounds := []govba.ArrayBound{{Lower: 2, Upper: 3}}
	if len(bounds) != len(wantBounds) || bounds[0] != wantBounds[0] {
		t.Fatalf("ReDim bounds = %#v, want %#v", bounds, wantBounds)
	}
	for index, want := range map[int64]int64{2: 21, 3: 34} {
		got, err := reference.value.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read ReDim element %d: %v", index, err)
		}
		if number, err := got.Int64(); err != nil || number != want {
			t.Fatalf("ReDim element %d = %d, err=%v; want %d", index, number, err, want)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// Public Session coverage for rank-two arrays ensures ByRef mutation does not
// flatten dimensions or lose either dimension's lower/upper bounds.
func TestExternalSessionByRefMultidimensionalArrayMutationPreservesShape(t *testing.T) {
	bounds := []govba.ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 2, Upper: 3},
	}
	value, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatalf("create rank-two Host array: %v", err)
	}
	initial := []struct {
		indices []int64
		value   int32
	}{
		{[]int64{-1, 2}, 5},
		{[]int64{-1, 3}, 7},
		{[]int64{0, 2}, 11},
		{[]int64{0, 3}, 13},
	}
	for _, item := range initial {
		if err := value.SetArrayAt(item.indices, govba.Long(item.value)); err != nil {
			t.Fatalf("set element %v: %v", item.indices, err)
		}
	}
	reference := &publicSessionArrayReference{
		value: value,
		metadata: govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
			Bounds: bounds,
		},
	}
	session := govba.NewSession()
	source := `Public Sub UpdateMatrix(ByRef values() As Long)
    values(-1, 2) = values(-1, 2) + 100
    values(-1, 3) = values(-1, 3) + 200
    values(0, 2) = values(0, 2) + 300
    values(0, 3) = values(0, 3) + 400
End Sub`
	if err := session.RegisterModule("PublicMatrixByRef", source); err != nil {
		t.Fatalf("register rank-two procedure: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"PublicMatrixByRef", "UpdateMatrix",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke rank-two ByRef procedure: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host Read/Write calls = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read rank-two written bounds: %v", err)
	}
	if len(gotBounds) != len(bounds) {
		t.Fatalf("written rank = %d, want %d", len(gotBounds), len(bounds))
	}
	for dimension := range bounds {
		if gotBounds[dimension] != bounds[dimension] {
			t.Fatalf("dimension %d bounds = %#v, want %#v", dimension, gotBounds[dimension], bounds[dimension])
		}
	}
	want := []int64{105, 207, 311, 413}
	for i, item := range initial {
		got, err := reference.value.ArrayAt(item.indices)
		if err != nil {
			t.Fatalf("read written element %v: %v", item.indices, err)
		}
		if number, err := got.Int64(); err != nil || number != want[i] {
			t.Fatalf("written element %v = %d, err=%v; want %d", item.indices, number, err, want[i])
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// ReDim Preserve through the exported Session API must publish both the
// resized value and matching Host metadata while retaining existing elements.
func TestExternalSessionByRefReDimPreserveWritesBackExpandedBoundsAndValues(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: -2, Upper: 0}}
	value, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatalf("create initial Host array: %v", err)
	}
	for index, number := range map[int64]int32{-2: 17, -1: 23, 0: 31} {
		if err := value.SetArrayAt([]int64{index}, govba.Long(number)); err != nil {
			t.Fatalf("initialize element %d: %v", index, err)
		}
	}
	reference := &publicSessionVersionedArrayReference{
		value: value,
		metadata: govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
			Bounds: bounds,
		},
		version: "v1",
	}
	session := govba.NewSession()
	source := `Public Sub GrowValues(ByRef values() As Long)
    ReDim Preserve values(-2 To 2)
    values(2) = 47
End Sub`
	if err := session.RegisterModule("PublicArrayPreserve", source); err != nil {
		t.Fatalf("register Preserve procedure: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"PublicArrayPreserve", "GrowValues",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke public ReDim Preserve procedure: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host snapshot/compare-write calls = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if reference.version != "v2" {
		t.Fatalf("Host array version = %q, want v2", reference.version)
	}
	wantBounds := []govba.ArrayBound{{Lower: -2, Upper: 2}}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read written Preserve bounds: %v", err)
	}
	if len(gotBounds) != len(wantBounds) || gotBounds[0] != wantBounds[0] {
		t.Fatalf("written bounds = %#v, want %#v", gotBounds, wantBounds)
	}
	if len(reference.metadata.Bounds) != 1 || reference.metadata.Bounds[0] != wantBounds[0] {
		t.Fatalf("Host metadata bounds = %#v, want %#v", reference.metadata.Bounds, wantBounds)
	}
	for index, want := range map[int64]int64{-2: 17, -1: 23, 0: 31, 1: 0, 2: 47} {
		got, err := reference.value.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read preserved element %d: %v", index, err)
		}
		if number, err := got.Int64(); err != nil || number != want {
			t.Fatalf("preserved element %d = %d, err=%v; want %d", index, number, err, want)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// A stale version must reject the entire VBA array write-back. The competing
// Host update remains intact; GoVBA must not fall back to an unconditional Write.
func TestExternalSessionByRefReDimPreserveVersionConflictDoesNotOverwriteConcurrentArray(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: -2, Upper: 0}}
	value, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatalf("create initial array: %v", err)
	}
	for index, number := range map[int64]int32{-2: 17, -1: 23, 0: 31} {
		if err := value.SetArrayAt([]int64{index}, govba.Long(number)); err != nil {
			t.Fatalf("initialize element %d: %v", index, err)
		}
	}
	reference := &publicSessionConflictingArrayReference{
		publicSessionVersionedArrayReference: publicSessionVersionedArrayReference{
			value: value,
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Bounds: bounds,
			},
			version: "v1",
		},
		conflictOnce: true,
	}
	session := govba.NewSession()
	source := `Public Sub CompetingResize(ByRef values() As Long)
    ReDim Preserve values(-2 To 2)
    values(-2) = 999
    values(2) = 47
End Sub`
	if err := session.RegisterModule("PublicArrayConflict", source); err != nil {
		t.Fatalf("register conflict procedure: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"PublicArrayConflict", "CompetingResize",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if !errors.Is(err, govba.ErrHostArrayVersionConflict) {
		t.Fatalf("invoke error = %v, want ErrHostArrayVersionConflict", err)
	}
	if reference.reads != 1 {
		t.Fatalf("atomic Host snapshots = %d, want 1", reference.reads)
	}
	if reference.writes != 0 {
		t.Fatalf("unconditional Host writes = %d, want 0", reference.writes)
	}
	if reference.version != "v2" {
		t.Fatalf("Host version = %q, want concurrent version v2", reference.version)
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read concurrent bounds: %v", err)
	}
	if len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("concurrent bounds overwritten: %#v, want %#v", gotBounds, bounds)
	}
	for index, want := range map[int64]int64{-2: 101, -1: 202, 0: 303} {
		got, err := reference.value.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read concurrent element %d: %v", index, err)
		}
		if number, err := got.Int64(); err != nil || number != want {
			t.Fatalf("concurrent element %d = %d, err=%v; want %d", index, number, err, want)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// Public Session multidimensional Preserve must retain every dimension's
// lower bound and existing cells while extending only the final dimension.
func TestExternalSessionByRefMultidimensionalReDimPreserveExtendsLastDimension(t *testing.T) {
	bounds := []govba.ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 2, Upper: 2},
	}
	value, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatalf("create rank-two Host array: %v", err)
	}
	for _, item := range []struct {
		indices []int64
		value int32
	}{
		{[]int64{-1, 2}, 12},
		{[]int64{0, 2}, 34},
	} {
		if err := value.SetArrayAt(item.indices, govba.Long(item.value)); err != nil {
			t.Fatalf("initialize element %v: %v", item.indices, err)
		}
	}
	reference := &publicSessionVersionedArrayReference{
		value: value,
		metadata: govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
			Bounds: bounds,
		},
		version: "v1",
	}
	session := govba.NewSession()
	source := `Public Sub GrowMatrix(ByRef values() As Long)
    ReDim Preserve values(-1 To 0, 2 To 3)
    values(-1, 3) = 56
    values(0, 3) = 78
End Sub`
	if err := session.RegisterModule("PublicMatrixPreserve", source); err != nil {
		t.Fatalf("register matrix Preserve procedure: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"PublicMatrixPreserve", "GrowMatrix",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke public multidimensional Preserve: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 || reference.version != "v2" {
		t.Fatalf("Host snapshot/commit/version = %d/%d/%q, want 1/1/v2", reference.reads, reference.writes, reference.version)
	}
	wantBounds := []govba.ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 2, Upper: 3},
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read matrix bounds: %v", err)
	}
	if len(gotBounds) != len(wantBounds) {
		t.Fatalf("matrix rank = %d, want %d", len(gotBounds), len(wantBounds))
	}
	for dimension := range wantBounds {
		if gotBounds[dimension] != wantBounds[dimension] {
			t.Fatalf("dimension %d bounds = %#v, want %#v", dimension, gotBounds[dimension], wantBounds[dimension])
		}
	}
	if len(reference.metadata.Bounds) != len(wantBounds) {
		t.Fatalf("metadata rank = %d, want %d", len(reference.metadata.Bounds), len(wantBounds))
	}
	for dimension := range wantBounds {
		if reference.metadata.Bounds[dimension] != wantBounds[dimension] {
			t.Fatalf("metadata dimension %d = %#v, want %#v", dimension, reference.metadata.Bounds[dimension], wantBounds[dimension])
		}
	}
	for _, item := range []struct {
		indices []int64
		want int64
	}{
		{[]int64{-1, 2}, 12},
		{[]int64{0, 2}, 34},
		{[]int64{-1, 3}, 56},
		{[]int64{0, 3}, 78},
	} {
		got, err := reference.value.ArrayAt(item.indices)
		if err != nil {
			t.Fatalf("read matrix element %v: %v", item.indices, err)
		}
		if number, err := got.Int64(); err != nil || number != item.want {
			t.Fatalf("matrix element %v = %d, err=%v; want %d", item.indices, number, err, item.want)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// ---- Consolidated from host_array_argument_lease_panic_test.go ----
import (
	"context"
	"errors"
	"reflect"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

type metadataPanicArrayReference struct {
	value   govba.Value
	panic   error
	events  []string
	held    int
	writes  int
}

func (r *metadataPanicArrayReference) Read() (govba.Value, error) {
	r.events = append(r.events, "read")
	return r.value.Clone(), nil
}

func (r *metadataPanicArrayReference) Write(value govba.Value) error {
	r.events = append(r.events, "write")
	if r.held != 1 {
		return errors.New("array write without lease")
	}
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *metadataPanicArrayReference) ArrayMetadata() (govba.HostArrayArgumentMetadata, error) {
	r.events = append(r.events, "metadata")
	panic(r.panic)
}

func (r *metadataPanicArrayReference) ArgumentReferenceIdentity() string {
	return "metadata-panic-array"
}

func (r *metadataPanicArrayReference) ArrayStorageIdentity() string {
	return "metadata-panic-array"
}

func (r *metadataPanicArrayReference) AcquireArgumentLease() (func() error, error) {
	r.events = append(r.events, "acquire")
	r.held++
	return func() error {
		r.events = append(r.events, "release")
		r.held--
		return nil
	}, nil
}

var _ govba.HostArrayArgumentReference = (*metadataPanicArrayReference)(nil)
var _ govba.HostArrayArgumentReferenceIdentity = (*metadataPanicArrayReference)(nil)
var _ govba.HostArgumentLease = (*metadataPanicArrayReference)(nil)

func TestExternalSessionReleasesArrayLeaseWhenMetadataCallbackPanics(t *testing.T) {
	value, err := govba.ArrayWithBounds([]govba.ArrayBound{{Lower: 0, Upper: 0}}, govba.Long(7))
	if err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("Host array metadata panic")
	reference := &metadataPanicArrayReference{value: value, panic: panicCause}

	session := govba.NewSession()
	source := `Public Sub Touch(ByRef values() As Long)
    values(0) = values(0) + 1
End Sub`
	if err := session.RegisterModule("MetadataPanicLease", source); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(),
		"MetadataPanicLease",
		"Touch",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if !errors.Is(err, panicCause) {
		t.Fatalf("invocation error = %v, want original metadata panic cause", err)
	}
	var capabilityPanic *govba.HostArgumentCapabilityPanicError
	if !errors.As(err, &capabilityPanic) {
		t.Fatalf("invocation error type = %T, want *HostArgumentCapabilityPanicError", err)
	}
	if capabilityPanic.Capability != "array metadata" {
		t.Fatalf("panic capability = %q, want array metadata", capabilityPanic.Capability)
	}
	wantEvents := []string{"acquire", "metadata", "release"}
	if !reflect.DeepEqual(reference.events, wantEvents) {
		t.Fatalf("Host callback order = %#v, want %#v", reference.events, wantEvents)
	}
	if reference.held != 0 {
		t.Fatalf("remaining Host leases = %d, want 0", reference.held)
	}
	if reference.writes != 0 {
		t.Fatalf("Host writes = %d, want 0", reference.writes)
	}
}


// ---- Consolidated from host_array_argument_metadata_test.go ----
import (
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

func TestHostArrayArgumentMetadataValidate(t *testing.T) {
	tests := []struct {
		name    string
		metadata govba.HostArrayArgumentMetadata
		wantErr bool
	}{
		{
			name: "allocated dynamic array",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Bounds: []govba.ArrayBound{{Lower: -2, Upper: 4}},
			},
		},
		{
			name: "unallocated dynamic array",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
			},
		},
		{
			name: "fixed array without bounds",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Fixed: true,
			},
			wantErr: true,
		},
		{
			name: "invalid inclusive bounds",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Bounds: []govba.ArrayBound{{Lower: 3, Upper: 2}},
			},
			wantErr: true,
		},
		{
			name: "object identity without type name",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Nothing(),
				ObjectTypeIdentity: "project.range",
			},
			wantErr: true,
		},
		{
			name: "object type without declaration identity",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Nothing(),
				ObjectTypeName: "Range",
			},
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.metadata.Validate()
			if (err != nil) != test.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestHostArrayArgumentMetadataCloneOwnsBounds(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{
		ElementDefault: govba.Long(0),
		Bounds: []govba.ArrayBound{{Lower: -1, Upper: 3}},
	}
	cloned := metadata.Clone()
	cloned.Bounds[0].Lower = 100
	if metadata.Bounds[0].Lower != -1 {
		t.Fatalf("mutating cloned metadata changed source lower bound to %d", metadata.Bounds[0].Lower)
	}
}
