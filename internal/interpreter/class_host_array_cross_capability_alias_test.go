package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type classHostArrayLeaseStorage struct {
	value runtime.Variant
	metadata runtime.ArrayArgumentMetadata
	version string
	leaseAcquires int
	leaseReleases int
	snapshots int
	compares int
	legacyWrites int
	reads int
}

type classHostArrayLeaseWrapper struct { storage *classHostArrayLeaseStorage }

func (r *classHostArrayLeaseWrapper) ArgumentReferenceIdentity() string { return "class-host-array-location" }
func (r *classHostArrayLeaseWrapper) ArrayStorageIdentity() string { return "class-host-array-location" }
func (r *classHostArrayLeaseWrapper) HostArgumentTransactionIdentity() string { return "class-host-array-transaction" }
func (r *classHostArrayLeaseWrapper) Read() (runtime.Variant, error) { r.storage.reads++; return r.storage.value.Clone(), nil }
func (r *classHostArrayLeaseWrapper) Write(value runtime.Variant) error {
	r.storage.legacyWrites++
	r.storage.value = value.Clone()
	return nil
}
func (r *classHostArrayLeaseWrapper) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.metadata.Clone(), nil
}
func (r *classHostArrayLeaseWrapper) AcquireArgumentLease() (func() error, error) {
	r.storage.leaseAcquires++
	return func() error {
		r.storage.leaseReleases++
		return nil
	}, nil
}

type classHostVersionedArrayWrapper struct { storage *classHostArrayLeaseStorage }

func (r *classHostVersionedArrayWrapper) ArgumentReferenceIdentity() string { return "class-host-array-location" }
func (r *classHostVersionedArrayWrapper) ArrayStorageIdentity() string { return "class-host-array-location" }
func (r *classHostVersionedArrayWrapper) HostArgumentTransactionIdentity() string { return "class-host-array-transaction" }
func (r *classHostVersionedArrayWrapper) Read() (runtime.Variant, error) { r.storage.reads++; return r.storage.value.Clone(), nil }
func (r *classHostVersionedArrayWrapper) Write(value runtime.Variant) error {
	r.storage.legacyWrites++
	r.storage.value = value.Clone()
	return nil
}
func (r *classHostVersionedArrayWrapper) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.metadata.Clone(), nil
}
func (r *classHostVersionedArrayWrapper) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.storage.snapshots++
	return r.storage.value.Clone(), r.storage.metadata.Clone(), r.storage.version, nil
}
func (r *classHostVersionedArrayWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.storage.compares++
	if expected != r.storage.version {
		return r.storage.version, runtime.ErrHostArrayVersionConflict
	}
	r.storage.value = value.Clone()
	r.storage.metadata = metadata.Clone()
	r.storage.version += "-next"
	return r.storage.version, nil
}

var (
	_ runtime.ArrayArgumentReferenceIdentity = (*classHostArrayLeaseWrapper)(nil)
	_ runtime.ArgumentReferenceLease = (*classHostArrayLeaseWrapper)(nil)
	_ runtime.HostArgumentTransactionIdentity = (*classHostArrayLeaseWrapper)(nil)
	_ runtime.VersionedArrayArgumentReference = (*classHostVersionedArrayWrapper)(nil)
	_ runtime.ArrayArgumentReferenceIdentity = (*classHostVersionedArrayWrapper)(nil)
	_ runtime.HostArgumentTransactionIdentity = (*classHostVersionedArrayWrapper)(nil)
)

func TestClassHostArrayLeaseAndVersionedCASCanComeFromSeparateAliases(t *testing.T) {
	initialBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil { t.Fatal(err) }
	storage := &classHostArrayLeaseStorage{
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: initialBounds,
			ElementTypeIdentity: "class-host-array-long-v1",
		},
		version: "v1",
	}
	leaseWrapper := &classHostArrayLeaseWrapper{storage: storage}
	versionedWrapper := &classHostVersionedArrayWrapper{storage: storage}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateCrossCapabilityAliases",
		Parameters: []*ast.Parameter{arrayParameter("first"), arrayParameter("second")},
		Body: parseStatementsForContext("ReDim Preserve first(-1 To 2): first(2) = 40: second(2) = second(2) + 2"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostArrayCrossCapability"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, updated, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: leaseWrapper},
		{Name: "second", Value: runtime.Empty(), Reference: versionedWrapper},
	})
	if err != nil {
		t.Fatalf("invoke Class Host array aliases with split capabilities: %v", err)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("versioned snapshots/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "v1-next" {
		t.Fatalf("Host array version = %q; want v1-next", storage.version)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || len(gotBounds) != 1 || gotBounds[0] != wantBounds[0] {
		t.Fatalf("Host array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	got, err := storage.value.ArrayAt([]int64{2})
	if err != nil { t.Fatal(err) }
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("Host array element 2 = %v, %v; want 42", got, numberErr)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d; want 2", len(updated))
	}
	for index, argument := range updated {
		if argument.Value.Kind() != runtime.ArrayKind {
			t.Fatalf("updated argument %d kind = %s; want Array", index+1, argument.Value.Kind())
		}
		updatedValue, readErr := argument.Value.ArrayAt([]int64{2})
		if readErr != nil {
			t.Fatalf("read updated argument %d element: %v", index+1, readErr)
		}
		if number, numberErr := updatedValue.Int64(); numberErr != nil || number != 42 {
			t.Fatalf("updated argument %d element 2 = %v, %v; want 42", index+1, number, numberErr)
		}
	}
	if err := instance.dispose(); err != nil { t.Fatalf("dispose class instance: %v", err) }
	if err := ctx.Close(); err != nil { t.Fatalf("close EvaluationContext: %v", err) }
}


type classHostMismatchedVersionedArrayWrapper struct {
	*classHostVersionedArrayWrapper
}

func (r *classHostMismatchedVersionedArrayWrapper) HostArgumentTransactionIdentity() string {
	return "different-class-host-transaction"
}

func TestClassHostArraySplitCapabilitiesRejectDifferentTransactionDomainsBeforeAccess(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	storage := &classHostArrayLeaseStorage{
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
			ElementTypeIdentity: "class-host-array-long-v1",
		},
		version: "v1",
	}
	leaseWrapper := &classHostArrayLeaseWrapper{storage: storage}
	versionedWrapper := &classHostMismatchedVersionedArrayWrapper{
		classHostVersionedArrayWrapper: &classHostVersionedArrayWrapper{storage: storage},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "RejectMismatchedArrayTransactions",
		Parameters: []*ast.Parameter{arrayParameter("first"), arrayParameter("second")},
		Body: parseStatementsForContext("first(0) = second(0)"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostArrayMismatchedTransactionIdentity"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, _, err = instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: leaseWrapper},
		{Name: "second", Value: runtime.Empty(), Reference: versionedWrapper},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("mismatched Host transaction identities error = %v; want ErrUnsupportedArgument", err)
	}
	if storage.leaseAcquires != 0 || storage.leaseReleases != 0 {
		t.Fatalf("Lease acquire/release before transaction identity rejection = %d/%d; want 0/0",
			storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 0 || storage.compares != 0 || storage.reads != 0 || storage.legacyWrites != 0 {
		t.Fatalf("Host access before transaction identity rejection: snapshots=%d CAS=%d reads=%d writes=%d; want all zero",
			storage.snapshots, storage.compares, storage.reads, storage.legacyWrites)
	}
	if err := instance.dispose(); err != nil { t.Fatalf("dispose class instance: %v", err) }
	if err := ctx.Close(); err != nil { t.Fatalf("close EvaluationContext: %v", err) }
}
