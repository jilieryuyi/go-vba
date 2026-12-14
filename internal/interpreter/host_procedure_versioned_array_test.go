package interpreter

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type versionedHostArrayTestReference struct {
	identity                string
	value                   runtime.Variant
	metadata                runtime.ArrayArgumentMetadata
	version                 string
	snapshotCalls           int
	metadataCalls           int
	compareCalls            int
	emptyCommitToken        bool
	emptyTokenOnCompareCall int
	legacyReads             int
	legacyWrites            int
	conflictOnFirstCompare  bool
	conflictOnCompareCall   int
	compareErrorOnCall      int
	compareError             error
	panicOnCompareCall       int
	comparePanicValue        any
	externalValue           runtime.Variant
	externalMetadata        runtime.ArrayArgumentMetadata
}

func (r *versionedHostArrayTestReference) ArgumentReferenceIdentity() string { return r.identity }
func (r *versionedHostArrayTestReference) Read() (runtime.Variant, error) {
	r.legacyReads++
	return r.value.Clone(), nil
}
func (r *versionedHostArrayTestReference) Write(value runtime.Variant) error {
	r.legacyWrites++
	r.value = value.Clone()
	return nil
}
func (r *versionedHostArrayTestReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	r.metadataCalls++
	return r.metadata.Clone(), nil
}
func (r *versionedHostArrayTestReference) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.snapshotCalls++
	return r.value.Clone(), r.metadata.Clone(), r.version, nil
}
func (r *versionedHostArrayTestReference) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.compareCalls++
	if r.panicOnCompareCall > 0 && r.compareCalls == r.panicOnCompareCall {
		// Simulate an adapter whose mutation outcome becomes unknown because it
		// panics after the backing store accepted the replacement.
		r.value = value.Clone()
		r.metadata = metadata.Clone()
		r.version = r.version + "-panic-committed"
		panic(r.comparePanicValue)
	}
	if r.compareErrorOnCall > 0 && r.compareCalls == r.compareErrorOnCall {
		return r.version, r.compareError
	}
	if (r.conflictOnFirstCompare && r.compareCalls == 1) || (r.conflictOnCompareCall > 0 && r.compareCalls == r.conflictOnCompareCall) {
		r.value = r.externalValue.Clone()
		r.metadata = r.externalMetadata.Clone()
		r.version = r.version + "-external"
		return r.version, runtime.ErrHostArrayVersionConflict
	}
	if expected != r.version {
		return r.version, runtime.ErrHostArrayVersionConflict
	}
	r.value = value.Clone()
	r.metadata = metadata.Clone()
	r.version = r.version + "-next"
	if (r.emptyCommitToken && r.compareCalls == 1) || (r.emptyTokenOnCompareCall > 0 && r.compareCalls == r.emptyTokenOnCompareCall) {
		return "", nil
	}
	return r.version, nil
}

var _ runtime.VersionedArrayArgumentReference = (*versionedHostArrayTestReference)(nil)

func newVersionedArrayTestFixture(t *testing.T, moduleName, body string, withMarker bool) (*EvaluationContext, *versionedHostArrayTestReference, *transactionalHostScalarReference) {
	t.Helper()
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	params := []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}}}
	if withMarker {
		params = append(params, &ast.Parameter{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef})
	}
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, params, nil, body)},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = value.SetArrayAt([]int64{-1}, runtime.Long(10))
	_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
	array := &versionedHostArrayTestReference{
		identity: "versioned-" + moduleName,
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	events := []string{}
	marker := &transactionalHostScalarReference{
		identity: "marker-" + moduleName,
		value: runtime.Long(5),
		failAt: map[int]error{},
		events: &events,
		name: "marker",
	}
	return ctx, array, marker
}

func TestHostProcedureVersionedArrayUsesAtomicSnapshotAndCASForReDim(t *testing.T) {
	const moduleName = "HostVersionedArrayReDim"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44", false)
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if err != nil { t.Fatalf("invoke: %v", err) }
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	gotBounds, err := array.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) { t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds) }
	if !reflect.DeepEqual(array.metadata.Bounds, wantBounds) { t.Fatalf("Host metadata bounds = %#v, want %#v", array.metadata.Bounds, wantBounds) }
	if array.snapshotCalls != 1 || array.compareCalls != 1 || array.legacyReads != 0 || array.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy read/write = %d/%d/%d/%d, want 1/1/0/0", array.snapshotCalls, array.compareCalls, array.legacyReads, array.legacyWrites)
	}
	if array.version != "v1-next" { t.Fatalf("version = %q, want v1-next", array.version) }
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind { t.Fatalf("updated args = %#v", updated) }
}

func TestHostProcedureCommitsVersionedArrayAndScalarTogether(t *testing.T) {
	const moduleName = "HostMixedVersionedArrayScalarCommit"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	scalar := &versionedHostArgumentReference{value: runtime.Long(5)}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: scalar},
	})
	if err != nil {
		t.Fatalf("invoke mixed versioned arguments: %v", err)
	}
	if array.snapshotCalls != 1 || array.compareCalls != 1 {
		t.Fatalf("array snapshot/CAS = %d/%d, want 1/1", array.snapshotCalls, array.compareCalls)
	}
	if scalar.compareCalls != 1 || scalar.writes != 1 {
		t.Fatalf("scalar CAS/writes = %d/%d, want 1/1", scalar.compareCalls, scalar.writes)
	}
	if got, _ := scalar.value.Int64(); got != 6 {
		t.Fatalf("scalar Host value = %d, want 6", got)
	}
	value, getErr := array.value.ArrayAt([]int64{3})
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got, _ := value.Int64(); got != 44 {
		t.Fatalf("array(3) = %d, want 44", got)
	}
	if len(updated) != 2 {
		t.Fatalf("updated arguments = %d, want 2", len(updated))
	}
}


func TestHostProcedureRollsBackVersionedArrayWhenLaterScalarCASConflicts(t *testing.T) {
	const moduleName = "HostMixedVersionedArrayScalarRollback"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	scalar := &versionedHostArgumentReference{value: runtime.Long(5)}
	scalar.externalUpdateOnCall = 1

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: scalar},
	})
	if !errors.Is(err, ErrHostArgumentVersionConflict) {
		t.Fatalf("invoke error = %v, want scalar CAS conflict", err)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 2 {
		t.Fatalf("write error = %#v (%v), want scalar failure at input 2", writeErr, err)
	}
	if writeErr.StorageMayBeInconsistent() || len(writeErr.RollbackErrors) != 0 {
		t.Fatalf("array compensation should succeed: %#v", writeErr.RollbackErrors)
	}
	if array.compareCalls != 2 || array.version != "v1-next-next" {
		t.Fatalf("array CAS/version = %d/%q, want commit plus rollback", array.compareCalls, array.version)
	}
	if !reflect.DeepEqual(array.metadata.Bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array metadata after compensation = %#v, want original bounds", array.metadata.Bounds)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array bounds after compensation = %#v, %v", bounds, boundsErr)
	}
	if scalar.compareCalls != 1 || scalar.writes != 0 {
		t.Fatalf("scalar CAS/writes = %d/%d, want one conflicting CAS and no write", scalar.compareCalls, scalar.writes)
	}
	if got, _ := scalar.value.Int64(); got != 99 {
		t.Fatalf("external scalar update = %d, want preserved value 99", got)
	}
}


func TestHostProcedureVersionedArrayConflictPreservesExternalMutation(t *testing.T) {
	const moduleName = "HostVersionedArrayConflict"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44", false)
	externalBounds := []runtime.ArrayBound{{Lower: 10, Upper: 11}}
	external, err := runtime.ArrayWithBounds(externalBounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = external.SetArrayAt([]int64{10}, runtime.Long(777))
	array.conflictOnFirstCompare = true
	array.externalValue = external
	array.externalMetadata = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: externalBounds}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if !errors.Is(err, runtime.ErrHostArrayVersionConflict) { t.Fatalf("error = %v, want array version conflict", err) }
	gotBounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, externalBounds) { t.Fatalf("external bounds overwritten: %#v, %v", gotBounds, boundsErr) }
	value, getErr := array.value.ArrayAt([]int64{10})
	if getErr != nil { t.Fatal(getErr) }
	if got, _ := value.Int64(); got != 777 { t.Fatalf("external value = %v, want 777", value) }
	if array.compareCalls != 1 || array.version != "v1-external" { t.Fatalf("compare calls/version = %d/%q", array.compareCalls, array.version) }
}

func TestHostProcedureVersionedArrayRollbackUsesPostCommitToken(t *testing.T) {
	const moduleName = "HostVersionedArrayRollback"
	ctx, array, marker := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	marker.failAt[1] = errors.New("marker commit failed")
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	if err == nil { t.Fatal("expected marker commit failure") }
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 2 { t.Fatalf("write error = %#v, %v", writeErr, err) }
	if writeErr.StorageMayBeInconsistent() { t.Fatalf("successful array rollback marked inconsistent: %#v", writeErr.RollbackErrors) }
	if array.compareCalls != 2 { t.Fatalf("array CAS calls = %d, want commit + rollback", array.compareCalls) }
	if array.version != "v1-next-next" { t.Fatalf("version after rollback = %q", array.version) }
	if !reflect.DeepEqual(array.metadata.Bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) { t.Fatalf("array metadata not restored: %#v", array.metadata) }
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) { t.Fatalf("array value not restored: %#v, %v", bounds, boundsErr) }
}


func TestHostProcedureVersionedArrayRejectsEmptySnapshotTokenBeforeVBA(t *testing.T) {
	const moduleName = "HostVersionedArrayEmptySnapshotToken"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44", false)
	array.version = ""
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if !errors.Is(err, runtime.ErrHostArrayVersionTokenInvalid) {
		t.Fatalf("error = %v, want invalid array version token", err)
	}
	if array.snapshotCalls != 1 || array.compareCalls != 0 || array.legacyReads != 0 || array.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy read/write = %d/%d/%d/%d; VBA staging must not proceed", array.snapshotCalls, array.compareCalls, array.legacyReads, array.legacyWrites)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("Host value changed before VBA invocation: %#v, %v", bounds, boundsErr)
	}
}

func TestHostProcedureVersionedArrayEmptyCommitTokenReportsUncertainty(t *testing.T) {
	const moduleName = "HostVersionedArrayEmptyCommitToken"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44", false)
	array.emptyCommitToken = true
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if !errors.Is(err, runtime.ErrHostArrayVersionTokenInvalid) {
		t.Fatalf("error = %v, want invalid array version token", err)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || !writeErr.StorageMayBeInconsistent() {
		t.Fatalf("write error must report unknown storage state: %#v (%v)", writeErr, err)
	}
	if array.compareCalls != 1 {
		t.Fatalf("CAS calls = %d, want one; unsafe blind rollback must not occur", array.compareCalls)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	if boundsErr != nil || !reflect.DeepEqual(bounds, wantBounds) {
		t.Fatalf("successful but un-tokened commit value bounds = %#v, %v; want %#v", bounds, boundsErr, wantBounds)
	}
}


type legacyHostArrayAliasWrapper struct {
	storage *versionedHostArrayTestReference
	identity string
	metadataCalls int
}
func (r *legacyHostArrayAliasWrapper) ArgumentReferenceIdentity() string { return r.identity }
func (r *legacyHostArrayAliasWrapper) ArrayStorageIdentity() string { return r.identity }
func (r *legacyHostArrayAliasWrapper) Read() (runtime.Variant, error) { return r.storage.Read() }
func (r *legacyHostArrayAliasWrapper) Write(v runtime.Variant) error { return r.storage.Write(v) }
func (r *legacyHostArrayAliasWrapper) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	r.metadataCalls++
	return r.storage.ArrayMetadata()
}

type versionedHostArrayAliasWrapper struct {
	*legacyHostArrayAliasWrapper
}
func (r *versionedHostArrayAliasWrapper) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	return r.storage.ReadArrayWithMetadataAndVersion()
}
func (r *versionedHostArrayAliasWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	return r.storage.CompareAndWriteArray(expected, value, metadata)
}
var _ runtime.ArrayArgumentReferenceIdentity = (*legacyHostArrayAliasWrapper)(nil)
var _ runtime.VersionedArrayArgumentReference = (*versionedHostArrayAliasWrapper)(nil)

func TestHostProcedureVersionedArrayCapabilityNegotiatesAcrossAliasWrappers(t *testing.T) {
	const moduleName = "HostVersionedArrayAliasNegotiation"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): second(3) = second(3) + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = value.SetArrayAt([]int64{-1}, runtime.Long(10))
	_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
	storage := &versionedHostArrayTestReference{
		identity: "versioned-alias-shared",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	firstBase := &legacyHostArrayAliasWrapper{storage: storage, identity: storage.identity}
	secondBase := &legacyHostArrayAliasWrapper{storage: storage, identity: storage.identity}
	first := firstBase
	second := &versionedHostArrayAliasWrapper{legacyHostArrayAliasWrapper: secondBase}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "MutateAlias", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil { t.Fatalf("invoke aliased versioned wrappers: %v", err) }
	if storage.snapshotCalls != 1 || storage.compareCalls != 1 || storage.legacyReads != 0 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy read/write = %d/%d/%d/%d, want 1/1/0/0", storage.snapshotCalls, storage.compareCalls, storage.legacyReads, storage.legacyWrites)
	}
	if first.metadataCalls != 1 || second.metadataCalls != 0 {
		t.Fatalf("metadata calls first/second = %d/%d, want 1/0", first.metadataCalls, second.metadataCalls)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	if !reflect.DeepEqual(storage.metadata.Bounds, wantBounds) { t.Fatalf("metadata bounds = %#v, want %#v", storage.metadata.Bounds, wantBounds) }
	valueAtThree, err := storage.value.ArrayAt([]int64{3})
	if err != nil { t.Fatal(err) }
	if got, _ := valueAtThree.Int64(); got != 1 { t.Fatalf("array(3) = %v, want 1", valueAtThree) }
	if len(updated) != 2 { t.Fatalf("updated args = %d, want 2", len(updated)) }
	for i := range updated {
		b, err := updated[i].Value.ArrayBounds()
		if err != nil || !reflect.DeepEqual(b, wantBounds) { t.Fatalf("updated alias %d bounds = %#v, %v", i, b, err) }
	}
}



func TestHostProcedureVersionedArrayRollbackConflictPreservesExternalMutation(t *testing.T) {
	const moduleName = "HostVersionedArrayRollbackConflict"
	ctx, array, marker := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	marker.failAt[1] = errors.New("marker commit failed")
	externalBounds := []runtime.ArrayBound{{Lower: 20, Upper: 21}}
	external, err := runtime.ArrayWithBounds(externalBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := external.SetArrayAt([]int64{20}, runtime.Long(909)); err != nil {
		t.Fatal(err)
	}
	array.conflictOnCompareCall = 2
	array.externalValue = external
	array.externalMetadata = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: externalBounds}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 2 {
		t.Fatalf("write error = %#v (%v), want marker failure at input 2", writeErr, err)
	}
	if !writeErr.StorageMayBeInconsistent() || len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("rollback conflict must report uncertain storage: %#v", writeErr.RollbackErrors)
	}
	if writeErr.RollbackErrors[0].InputIndex != 1 || !errors.Is(writeErr.RollbackErrors[0].Err, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("rollback error = %#v, want array CAS conflict at input 1", writeErr.RollbackErrors[0])
	}
	if array.compareCalls != 2 || array.version != "v1-next-external" {
		t.Fatalf("CAS calls/version = %d/%q, want 2/v1-next-external", array.compareCalls, array.version)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, externalBounds) {
		t.Fatalf("external bounds overwritten by rollback: %#v, %v", bounds, boundsErr)
	}
	value, getErr := array.value.ArrayAt([]int64{20})
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got, _ := value.Int64(); got != 909 {
		t.Fatalf("external value = %v, want 909", value)
	}
}

func TestHostProcedureVersionedArrayPreserveRetainsAllDimensionBounds(t *testing.T) {
	const moduleName = "HostVersionedArrayMultiDimensional"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: -1, Upper: 1}}
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
				Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef,
				Dimensions: []*ast.ArrayBound{{}, {}},
			}}, nil, "ReDim Preserve values(0 To 1, -1 To 3): values(1, 3) = 88"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1, 1}, runtime.Long(22)); err != nil {
		t.Fatal(err)
	}
	array := &versionedHostArrayTestReference{
		identity: "versioned-" + moduleName,
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if err != nil {
		t.Fatalf("invoke multidimensional array: %v", err)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: -1, Upper: 3}}
	gotBounds, err := array.value.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	if !reflect.DeepEqual(array.metadata.Bounds, wantBounds) {
		t.Fatalf("metadata bounds = %#v, want %#v", array.metadata.Bounds, wantBounds)
	}
	cell, err := array.value.ArrayAt([]int64{1, 3})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := cell.Int64(); got != 88 {
		t.Fatalf("values(1, 3) = %v, want 88", cell)
	}
	if array.snapshotCalls != 1 || array.compareCalls != 1 {
		t.Fatalf("snapshot/CAS calls = %d/%d, want 1/1", array.snapshotCalls, array.compareCalls)
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind {
		t.Fatalf("updated args = %#v", updated)
	}
}

func TestHostProcedureVersionedArrayEmptyRollbackTokenReportsUncertainty(t *testing.T) {
	const moduleName = "HostVersionedArrayEmptyRollbackToken"
	ctx, array, marker := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	marker.failAt[1] = errors.New("marker commit failed")
	array.emptyTokenOnCompareCall = 2
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 2 {
		t.Fatalf("write error = %#v (%v), want marker failure at input 2", writeErr, err)
	}
	if !writeErr.StorageMayBeInconsistent() || len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("empty rollback token must report uncertain storage: %#v", writeErr.RollbackErrors)
	}
	if writeErr.RollbackErrors[0].InputIndex != 1 || !errors.Is(writeErr.RollbackErrors[0].Err, runtime.ErrHostArrayVersionTokenInvalid) {
		t.Fatalf("rollback error = %#v, want invalid array token at input 1", writeErr.RollbackErrors[0])
	}
	if array.compareCalls != 2 {
		t.Fatalf("CAS calls = %d, want commit + rollback only", array.compareCalls)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("rollback value was not restored: %#v, %v", bounds, boundsErr)
	}
}

func TestHostProcedureVersionedArrayPreserveRetainsEnumAndUDTIdentity(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			moduleName := "HostVersionedArrayTyped" + kind
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			var elementType *ast.TypeReference
			var elementDefault runtime.Variant
			var identity string
			body := "ReDim Preserve values(-1 To 2): values(2) = 2"
			module := &ast.Module{Name: moduleName, Kind: ast.StandardModule}
			if kind == "Enum" {
				elementType = &ast.TypeReference{Name: "Mode"}
				module.Declarations = append(module.Declarations,
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}})
			} else {
				elementType = udtType("Record")
				body = "ReDim Preserve values(-1 To 2): values(2).Value = 77"
				module.Declarations = append(module.Declarations,
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}})
			}
			module.Declarations = append(module.Declarations, procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
				Name: "values", Type: elementType, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}},
			}}, nil, body))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(moduleName)]
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(elementType)
				var err error
				elementDefault, err = runtime.Long(0).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
					"Value": runtime.Long(0),
				})
			}
			if identity == "" {
				t.Fatal("typed declaration identity is empty")
			}
			bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			array := &versionedHostArrayTestReference{
				identity: "versioned-" + moduleName,
				value: value,
				metadata: runtime.ArrayArgumentMetadata{
					ElementDefault: elementDefault, ElementTypeIdentity: identity, Bounds: bounds,
				},
				version: "v1",
			}
			_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: array},
			})
			if err != nil {
				t.Fatalf("invoke typed %s array: %v", kind, err)
			}
			if array.snapshotCalls != 1 || array.compareCalls != 1 {
				t.Fatalf("snapshot/CAS calls = %d/%d, want 1/1", array.snapshotCalls, array.compareCalls)
			}
			if array.metadata.ElementTypeIdentity != identity {
				t.Fatalf("metadata type identity = %q, want %q", array.metadata.ElementTypeIdentity, identity)
			}
			if array.metadata.ElementDefault.Kind() != elementDefault.Kind() {
				t.Fatalf("metadata element default kind = %s, want %s", array.metadata.ElementDefault.Kind(), elementDefault.Kind())
			}
			got, err := array.value.ArrayAt([]int64{2})
			if err != nil {
				t.Fatal(err)
			}
			if kind == "Enum" {
				name, gotIdentity, tagged := got.EnumType()
				number, numberErr := got.Int64()
				if !tagged || !strings.EqualFold(name, "Mode") || gotIdentity != identity || numberErr != nil || number != 2 {
					t.Fatalf("Enum element = %v (%q/%q/%v), %v", got, name, gotIdentity, tagged, numberErr)
				}
			} else {
				name, nameErr := got.UserDefinedTypeName()
				gotIdentity, identityErr := got.UserDefinedTypeIdentity()
				field, fieldErr := got.Field("Value")
				number, numberErr := field.Int64()
				if nameErr != nil || !strings.EqualFold(name, "Record") || identityErr != nil || gotIdentity != identity || fieldErr != nil || numberErr != nil || number != 77 {
					t.Fatalf("UDT element = %v identity=%q/%v field=%v/%v", got, gotIdentity, identityErr, field, numberErr)
				}
			}
		})
	}
}

func TestHostProcedureVersionedArrayRejectsInconsistentAtomicSnapshotBeforeExecution(t *testing.T) {
	const moduleName = "HostVersionedArrayInconsistentSnapshot"
	ctx, array, marker := newVersionedArrayTestFixture(t, moduleName, "values(0) = 777: marker = marker + 1", true)
	array.metadata.Bounds = []runtime.ArrayBound{{Lower: 0, Upper: 2}}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	if err == nil {
		t.Fatal("expected inconsistent Host array snapshot to be rejected")
	}
	if array.snapshotCalls != 1 || array.compareCalls != 0 || array.legacyReads != 0 || array.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy calls = %d/%d/%d/%d, want 1/0/0/0", array.snapshotCalls, array.compareCalls, array.legacyReads, array.legacyWrites)
	}
	if marker.writes != 0 {
		t.Fatalf("later Host argument was written before array snapshot validation: writes=%d", marker.writes)
	}
	if got, _ := marker.value.Int64(); got != 5 {
		t.Fatalf("marker = %d, want unchanged 5", got)
	}
}


type orderedVersionedHostArrayAliasWrapper struct {
	*legacyHostArrayAliasWrapper
	name string
	operations *[]string
}

func (r *orderedVersionedHostArrayAliasWrapper) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	*r.operations = append(*r.operations, "snapshot:"+r.name)
	return r.storage.ReadArrayWithMetadataAndVersion()
}

func (r *orderedVersionedHostArrayAliasWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	*r.operations = append(*r.operations, "cas:"+r.name)
	return r.storage.CompareAndWriteArray(expected, value, metadata)
}

func TestHostProcedureVersionedArraySelectsFirstCapableAliasInArgumentOrder(t *testing.T) {
	const moduleName = "HostVersionedArrayOrderedAliasNegotiation"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): second(3) = second(3) + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{-1}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	storage := &versionedHostArrayTestReference{
		identity: "versioned-array-ordered-alias",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	operations := []string{}
	first := &orderedVersionedHostArrayAliasWrapper{
		legacyHostArrayAliasWrapper: &legacyHostArrayAliasWrapper{storage: storage, identity: storage.identity},
		name: "first", operations: &operations,
	}
	second := &orderedVersionedHostArrayAliasWrapper{
		legacyHostArrayAliasWrapper: &legacyHostArrayAliasWrapper{storage: storage, identity: storage.identity},
		name: "second", operations: &operations,
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "MutateAlias", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke aliased versioned arrays: %v", err)
	}
	wantOperations := []string{"snapshot:first", "cas:first"}
	if !reflect.DeepEqual(operations, wantOperations) {
		t.Fatalf("selected array provider operations = %#v, want %#v", operations, wantOperations)
	}
	if storage.snapshotCalls != 1 || storage.compareCalls != 1 || storage.legacyReads != 0 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy read/write = %d/%d/%d/%d, want 1/1/0/0",
			storage.snapshotCalls, storage.compareCalls, storage.legacyReads, storage.legacyWrites)
	}
	if storage.version != "v1-next" {
		t.Fatalf("version = %q, want v1-next", storage.version)
	}
}


// changingSnapshotMetadataArrayReference simulates an Adapter whose declaration
// metadata changes between preflight and its atomic value/metadata/version read.
type changingSnapshotMetadataArrayReference struct {
	*versionedHostArrayTestReference
	snapshotMetadata runtime.ArrayArgumentMetadata
}

func (r *changingSnapshotMetadataArrayReference) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.snapshotCalls++
	return r.value.Clone(), r.snapshotMetadata.Clone(), r.version, nil
}

func TestHostProcedureVersionedArrayRejectsMetadataChangedAfterPreflight(t *testing.T) {
	const moduleName = "HostVersionedArrayMetadataChangedDuringSnapshot"
	ctx, storage, marker := newVersionedArrayTestFixture(t, moduleName, "values(0) = 777: marker = marker + 1", true)
	changedBounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
	reference := &changingSnapshotMetadataArrayReference{
		versionedHostArrayTestReference: storage,
		snapshotMetadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: changedBounds,
		},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
		{Value: runtime.Empty(), Reference: marker},
	})
	if err == nil {
		t.Fatal("expected atomic snapshot metadata differing from preflight to be rejected")
	}
	if !strings.Contains(err.Error(), "metadata changed after declaration preflight") {
		t.Fatalf("error = %v, want metadata-change diagnostic", err)
	}
	if storage.metadataCalls != 1 || storage.snapshotCalls != 1 || storage.compareCalls != 0 {
		t.Fatalf("metadata/snapshot/CAS calls = %d/%d/%d, want 1/1/0",
			storage.metadataCalls, storage.snapshotCalls, storage.compareCalls)
	}
	if marker.writes != 0 {
		t.Fatalf("later Host argument was written despite rejected snapshot: writes=%d", marker.writes)
	}
	if got, _ := marker.value.Int64(); got != 5 {
		t.Fatalf("marker = %d, want unchanged 5", got)
	}
	bounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("Host array changed before snapshot validation: %#v, %v", bounds, boundsErr)
	}
}

// TestHostProcedureVersionedArrayRejectsEverySnapshotMetadataDrift guards the
// complete metadata contract, not only bounds. Each snapshot remains internally
// valid so rejection specifically exercises preflight/snapshot equality.
func TestHostProcedureVersionedArrayRejectsEverySnapshotMetadataDrift(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*runtime.ArrayArgumentMetadata)
	}{
		{name: "fixed", mutate: func(m *runtime.ArrayArgumentMetadata) { m.Fixed = true }},
		{name: "element type identity", mutate: func(m *runtime.ArrayArgumentMetadata) { m.ElementTypeIdentity = "host:Long:foreign" }},
		{name: "element default value", mutate: func(m *runtime.ArrayArgumentMetadata) { m.ElementDefault = runtime.Long(1) }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			moduleName := "HostVersionedArrayMetadataDrift" + strings.NewReplacer(" ", "", "-", "").Replace(test.name)
			ctx, storage, marker := newVersionedArrayTestFixture(t, moduleName, "values(0) = 777: marker = marker + 1", true)
			snapshotMetadata := storage.metadata.Clone()
			test.mutate(&snapshotMetadata)
			reference := &changingSnapshotMetadataArrayReference{
				versionedHostArrayTestReference: storage,
				snapshotMetadata:                snapshotMetadata,
			}

			_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: reference},
				{Value: runtime.Empty(), Reference: marker},
			})
			assertVersionedArrayMetadataDriftRejected(t, err, storage, marker)
		})
	}
}

func TestHostProcedureVersionedArrayRejectsObjectTypeMetadataDrift(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*runtime.ArrayArgumentMetadata)
	}{
		{name: "object type name", mutate: func(m *runtime.ArrayArgumentMetadata) { m.ObjectTypeName = "Gadget" }},
		{name: "object type identity", mutate: func(m *runtime.ArrayArgumentMetadata) { m.ObjectTypeIdentity = "project:Gadget" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			moduleName := "HostVersionedArrayObjectMetadataDrift" + strings.NewReplacer(" ", "", "-", "").Replace(test.name)
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: moduleName,
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
						Name: "values", Type: &ast.TypeReference{Name: "Variant"},
						Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}},
					}}, nil, "values(0) = values(0)"),
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
			if err != nil {
				t.Fatal(err)
			}
			storage := &versionedHostArrayTestReference{
				identity: "object-metadata-" + moduleName,
				value: value,
				metadata: runtime.ArrayArgumentMetadata{
					ElementDefault: runtime.Nothing(), Bounds: bounds,
					ObjectTypeName: "Widget", ObjectTypeIdentity: "project:Widget",
				},
				version: "v1",
			}
			snapshotMetadata := storage.metadata.Clone()
			test.mutate(&snapshotMetadata)
			reference := &changingSnapshotMetadataArrayReference{
				versionedHostArrayTestReference: storage,
				snapshotMetadata: snapshotMetadata,
			}
			_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: reference},
			})
			assertVersionedArrayMetadataDriftRejected(t, invokeErr, storage, nil)
		})
	}
}

func assertVersionedArrayMetadataDriftRejected(
	t *testing.T,
	err error,
	storage *versionedHostArrayTestReference,
	marker *transactionalHostScalarReference,
) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "metadata changed after declaration preflight") {
		t.Fatalf("error = %v, want metadata drift rejection", err)
	}
	if storage.metadataCalls != 1 || storage.snapshotCalls != 1 || storage.compareCalls != 0 {
		t.Fatalf("metadata/snapshot/CAS calls = %d/%d/%d, want 1/1/0",
			storage.metadataCalls, storage.snapshotCalls, storage.compareCalls)
	}
	if marker != nil {
		if marker.writes != 0 {
			t.Fatalf("later Host argument was written: writes=%d", marker.writes)
		}
		if got, _ := marker.value.Int64(); got != 5 {
			t.Fatalf("marker = %d, want unchanged 5", got)
		}
	}
	bounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || len(bounds) == 0 {
		t.Fatalf("Host array became invalid before snapshot validation: %#v, %v", bounds, boundsErr)
	}
}

type leaseArrayAliasWrapper struct {
	storage *versionedHostArrayTestReference
	transaction string
	held int
}

func (r *leaseArrayAliasWrapper) ArgumentReferenceIdentity() string { return r.storage.identity }
func (r *leaseArrayAliasWrapper) HostArgumentTransactionIdentity() string { return r.transaction }
func (r *leaseArrayAliasWrapper) Read() (runtime.Variant, error) { return r.storage.Read() }
func (r *leaseArrayAliasWrapper) Write(value runtime.Variant) error { return r.storage.Write(value) }
func (r *leaseArrayAliasWrapper) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.ArrayMetadata()
}
func (r *leaseArrayAliasWrapper) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error { r.held--; return nil }, nil
}

type versionedArrayAliasWrapper struct {
	storage *versionedHostArrayTestReference
	transaction string
}

func (r *versionedArrayAliasWrapper) ArgumentReferenceIdentity() string { return r.storage.identity }
func (r *versionedArrayAliasWrapper) HostArgumentTransactionIdentity() string { return r.transaction }
func (r *versionedArrayAliasWrapper) Read() (runtime.Variant, error) { return r.storage.Read() }
func (r *versionedArrayAliasWrapper) Write(value runtime.Variant) error { return r.storage.Write(value) }
func (r *versionedArrayAliasWrapper) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.ArrayMetadata()
}
func (r *versionedArrayAliasWrapper) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	return r.storage.ReadArrayWithMetadataAndVersion()
}
func (r *versionedArrayAliasWrapper) CompareAndWriteArray(version string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	return r.storage.CompareAndWriteArray(version, value, metadata)
}


type leaseArrayAliasWithoutTransactionIdentity struct {
	storage *versionedHostArrayTestReference
	held int
}

func (r *leaseArrayAliasWithoutTransactionIdentity) ArgumentReferenceIdentity() string { return r.storage.identity }
func (r *leaseArrayAliasWithoutTransactionIdentity) Read() (runtime.Variant, error) { return r.storage.Read() }
func (r *leaseArrayAliasWithoutTransactionIdentity) Write(value runtime.Variant) error { return r.storage.Write(value) }
func (r *leaseArrayAliasWithoutTransactionIdentity) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.ArrayMetadata()
}
func (r *leaseArrayAliasWithoutTransactionIdentity) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error { r.held--; return nil }, nil
}

func TestHostProcedureRejectsArrayLeaseWithoutTransactionIdentityCapability(t *testing.T) {
	const moduleName = "HostArrayLeaseMissingTransactionIdentity"
	ctx, storage, _ := newVersionedArrayTestFixture(t, moduleName, "values(0) = values(0) + 1", false)
	lease := &leaseArrayAliasWithoutTransactionIdentity{storage: storage}
	versioned := &versionedArrayAliasWrapper{storage: storage, transaction: "host-array-tx"}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: lease},
		{Value: runtime.Empty(), Reference: versioned},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke error = %v, want unsupported argument for missing lease transaction identity", err)
	}
	if storage.snapshotCalls != 0 || storage.compareCalls != 0 {
		t.Fatalf("array snapshot/CAS = %d/%d, want 0/0 before rejection", storage.snapshotCalls, storage.compareCalls)
	}
	if lease.held != 0 {
		t.Fatalf("lease held after rejection = %d, want 0", lease.held)
	}
}

func TestHostProcedureRequiresSharedTransactionIdentityForLeaseAndVersionedArrayAliases(t *testing.T) {
	for _, test := range []struct {
		name string
		leaseTransaction string
		arrayTransaction string
		wantError bool
	}{
		{name: "matching transaction", leaseTransaction: "host-tx-1", arrayTransaction: "host-tx-1"},
		{name: "different transaction", leaseTransaction: "host-tx-1", arrayTransaction: "host-tx-2", wantError: true},
		{name: "missing lease transaction", leaseTransaction: "", arrayTransaction: "host-tx-1", wantError: true},
		{name: "missing array transaction", leaseTransaction: "host-tx-1", arrayTransaction: "", wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			const moduleName = "HostArrayLeaseTransactionIdentity"
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: moduleName,
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
						{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
						{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					}, nil, "first(0) = first(0) + 1: second(1) = second(1) + 1"),
				},
			}
			if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
			bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
			if err != nil { t.Fatal(err) }
			_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
			_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
			storage := &versionedHostArrayTestReference{
				identity: "shared-array-" + test.name,
				value: value,
				metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
				version: "v1",
			}
			lease := &leaseArrayAliasWrapper{storage: storage, transaction: test.leaseTransaction}
			versioned := &versionedArrayAliasWrapper{storage: storage, transaction: test.arrayTransaction}
			_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: lease},
				{Value: runtime.Empty(), Reference: versioned},
			})
			if test.wantError {
				if invokeErr == nil || !strings.Contains(invokeErr.Error(), "same non-empty transaction identity") {
					t.Fatalf("error = %v, want shared transaction identity rejection", invokeErr)
				}
				if storage.snapshotCalls != 0 || storage.compareCalls != 0 {
					t.Fatalf("snapshot/CAS = %d/%d, want 0/0", storage.snapshotCalls, storage.compareCalls)
				}
				if lease.held != 0 { t.Fatalf("lease held after rejection = %d, want 0", lease.held) }
				return
			}
			if invokeErr != nil { t.Fatalf("invoke: %v", invokeErr) }
			if storage.snapshotCalls != 1 || storage.compareCalls != 1 {
				t.Fatalf("snapshot/CAS = %d/%d, want 1/1", storage.snapshotCalls, storage.compareCalls)
			}
			if lease.held != 0 { t.Fatalf("lease held after success = %d, want 0", lease.held) }
			first, _ := storage.value.ArrayAt([]int64{0})
			second, _ := storage.value.ArrayAt([]int64{1})
			if got, _ := first.Int64(); got != 11 { t.Fatalf("first element = %v, want 11", first) }
			if got, _ := second.Int64(); got != 21 { t.Fatalf("second element = %v, want 21", second) }
		})
	}
}

var _ runtime.ArgumentReferenceLease = (*leaseArrayAliasWrapper)(nil)
var _ runtime.ArrayArgumentReference = (*leaseArrayAliasWrapper)(nil)
var _ runtime.VersionedArrayArgumentReference = (*versionedArrayAliasWrapper)(nil)
var _ runtime.HostArgumentTransactionIdentity = (*leaseArrayAliasWrapper)(nil)
var _ runtime.HostArgumentTransactionIdentity = (*versionedArrayAliasWrapper)(nil)

type leasedVersionedArrayTestReference struct {
	*versionedHostArrayTestReference
	mu sync.Mutex
}

func (r *leasedVersionedArrayTestReference) AcquireArgumentLease() (func() error, error) {
	r.mu.Lock()
	return func() error {
		r.mu.Unlock()
		return nil
	}, nil
}

func (r *leasedVersionedArrayTestReference) HostArgumentTransactionIdentity() string {
	return "transaction:" + r.identity
}


func TestHostProcedureCombinesArrayAndScalarLeasesInOneTransaction(t *testing.T) {
	const moduleName = "HostMixedArrayScalarLeaseTransaction"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "arrayLease", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "arrayVersioned", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "scalarVersioned", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "scalarLease", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "arrayLease(0) = arrayLease(0) + 1: arrayVersioned(1) = arrayVersioned(1) + 2: scalarVersioned = scalarVersioned + 3: scalarLease = scalarLease + 4"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	arrayValue, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	_ = arrayValue.SetArrayAt([]int64{0}, runtime.Long(10))
	_ = arrayValue.SetArrayAt([]int64{1}, runtime.Long(20))
	arrayStorage := &versionedHostArrayTestReference{
		identity: "mixed-array-location",
		value: arrayValue,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "array-v1",
	}
	const transaction = "shared-office-host-transaction"
	arrayLease := &leaseArrayAliasWrapper{storage: arrayStorage, transaction: transaction}
	arrayVersioned := &versionedArrayAliasWrapper{storage: arrayStorage, transaction: transaction}

	scalarStorage := &versionedHostArgumentReference{value: runtime.Long(30)}
	scalarSelected := []string{}
	scalarEvents := []string{}
	scalarVersioned := &orderedVersionedScalarAlias{
		identity: "mixed-scalar-location", transaction: transaction,
		name: "scalar", target: scalarStorage, selected: &scalarSelected,
	}
	scalarLease := &leaseOnlyScalarAlias{
		legacyAliasedScalarReference: &legacyAliasedScalarReference{identity: "mixed-scalar-location", target: scalarStorage},
		target: scalarStorage, transaction: transaction, events: &scalarEvents,
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: arrayLease},
		{Value: runtime.Empty(), Reference: arrayVersioned},
		{Value: runtime.Empty(), Reference: scalarVersioned},
		{Value: runtime.Empty(), Reference: scalarLease},
	})
	if err != nil {
		t.Fatalf("invoke mixed array/scalar transaction: %v", err)
	}
	if arrayLease.held != 0 {
		t.Fatalf("array lease held after invoke = %d, want 0", arrayLease.held)
	}
	if !reflect.DeepEqual(scalarEvents, []string{"lease:acquire", "lease:release:cas=1"}) {
		t.Fatalf("scalar lease events = %#v, want acquire and release after scalar CAS", scalarEvents)
	}
	if arrayStorage.snapshotCalls != 1 || arrayStorage.compareCalls != 1 {
		t.Fatalf("array snapshot/CAS = %d/%d, want 1/1", arrayStorage.snapshotCalls, arrayStorage.compareCalls)
	}
	if !reflect.DeepEqual(scalarSelected, []string{"read:scalar", "write:scalar"}) {
		t.Fatalf("scalar versioned operations = %#v", scalarSelected)
	}
	if scalarStorage.compareCalls != 1 || scalarStorage.writes != 1 {
		t.Fatalf("scalar CAS/writes = %d/%d, want 1/1", scalarStorage.compareCalls, scalarStorage.writes)
	}
	for index, want := range map[int64]int64{0: 11, 1: 22} {
		got, getErr := arrayStorage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatal(getErr)
		}
		if actual, _ := got.Int64(); actual != want {
			t.Errorf("array(%d) = %d, want %d", index, actual, want)
		}
	}
	if got, _ := scalarStorage.value.Int64(); got != 37 {
		t.Fatalf("scalar Host value = %d, want 37", got)
	}
}

func TestHostProcedureVersionedArrayLeasePreventsLostUpdatesAcrossContexts(t *testing.T) {
	const (
		moduleName = "HostVersionedArrayLeaseConcurrency"
		workers    = 8
		iterations = 25
	)
	ctxs := make([]*EvaluationContext, workers)
	for i := range ctxs {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		module := &ast.Module{
			Name: moduleName,
			Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				procedure("Increment", ast.SubProcedure, []*ast.Parameter{{
					Name: "values", Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}},
				}}, nil, "values(0) = values(0) + 1"),
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register module for worker %d: %v", i, err)
		}
		ctxs[i] = ctx
	}

	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	storage := &leasedVersionedArrayTestReference{
		versionedHostArrayTestReference: &versionedHostArrayTestReference{
			identity: "concurrent-versioned-array",
			value:    value,
			metadata: runtime.ArrayArgumentMetadata{
				ElementDefault: runtime.Long(0),
				Bounds:         bounds,
			},
			version: "v1",
		},
	}

	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for worker, ctx := range ctxs {
		wg.Add(1)
		go func(worker int, ctx *EvaluationContext) {
			defer wg.Done()
			for iteration := 0; iteration < iterations; iteration++ {
				_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{{
					Value: runtime.Empty(), Reference: storage,
				}})
				if invokeErr != nil {
					errs <- fmt.Errorf("worker %d iteration %d: %w", worker, iteration, invokeErr)
					return
				}
			}
		}(worker, ctx)
	}
	wg.Wait()
	close(errs)
	for invokeErr := range errs {
		t.Error(invokeErr)
	}

	got, err := storage.value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if actual, _ := got.Int64(); actual != workers*iterations {
		t.Fatalf("array value = %v, want %d (lost update)", got, workers*iterations)
	}
	if storage.snapshotCalls != workers*iterations || storage.compareCalls != workers*iterations {
		t.Fatalf("snapshot/CAS = %d/%d, want %d/%d",
			storage.snapshotCalls, storage.compareCalls, workers*iterations, workers*iterations)
	}
	wantVersion := "v1" + strings.Repeat("-next", workers*iterations)
	if storage.version != wantVersion {
		t.Fatalf("version token = %q, want %q", storage.version, wantVersion)
	}
	if !reflect.DeepEqual(storage.metadata.Bounds, bounds) {
		t.Fatalf("array metadata bounds = %#v, want %#v", storage.metadata.Bounds, bounds)
	}
}

var _ runtime.ArgumentReferenceLease = (*leasedVersionedArrayTestReference)(nil)
var _ runtime.HostArgumentTransactionIdentity = (*leasedVersionedArrayTestReference)(nil)

func TestHostProcedureMixedVersionedArraysAndScalarRollbackTogether(t *testing.T) {
	const moduleName = "HostMixedVersionedArraysAndScalarRollback"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	params := []*ast.Parameter{
		{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
		{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
		{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
	}
	body := "ReDim Preserve first(0 To 3): first(3) = 44: ReDim Preserve second(0 To 4): second(4) = 55: marker = marker + 1"
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, params, nil, body)},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	newArray := func(identity string) *versionedHostArrayTestReference {
		value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
		_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
		return &versionedHostArrayTestReference{
			identity: identity,
			value: value,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
			version: "v1",
		}
	}
	first := newArray("mixed-first")
	second := newArray("mixed-second")
	events := []string{}
	markerFailure := errors.New("mixed scalar commit failed")
	marker := &transactionalHostScalarReference{
		identity: "mixed-marker",
		value: runtime.Long(5),
		failAt: map[int]error{1: markerFailure},
		events: &events,
		name: "marker",
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
		{Value: runtime.Empty(), Reference: marker},
	})
	if err == nil || !errors.Is(err, markerFailure) {
		t.Fatalf("invoke error = %v, want scalar commit failure", err)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 3 {
		t.Fatalf("write error = %#v, want failure at argument 3", writeErr)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatalf("successful mixed rollback marked inconsistent: %#v", writeErr.RollbackErrors)
	}

	for name, array := range map[string]*versionedHostArrayTestReference{"first": first, "second": second} {
		if array.snapshotCalls != 1 || array.compareCalls != 2 {
			t.Errorf("%s snapshot/CAS = %d/%d, want 1/2", name, array.snapshotCalls, array.compareCalls)
		}
		if array.version != "v1-next-next" {
			t.Errorf("%s version = %q, want v1-next-next", name, array.version)
		}
		if !reflect.DeepEqual(array.metadata.Bounds, bounds) {
			t.Errorf("%s metadata bounds = %#v, want %#v", name, array.metadata.Bounds, bounds)
		}
		gotBounds, boundsErr := array.value.ArrayBounds()
		if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) {
			t.Errorf("%s value bounds = %#v, %v; want %#v", name, gotBounds, boundsErr, bounds)
		}
		for index, want := range map[int64]int64{0: 10, 1: 20} {
			got, getErr := array.value.ArrayAt([]int64{index})
			if getErr != nil {
				t.Errorf("%s[%d] read: %v", name, index, getErr)
				continue
			}
			actual, _ := got.Int64()
			if actual != want {
				t.Errorf("%s[%d] = %d, want restored value %d", name, index, actual, want)
			}
		}
	}
	if marker.writes != 2 {
		t.Errorf("marker writes = %d, want failed commit + rollback", marker.writes)
	}
	if actual, _ := marker.value.Int64(); actual != 5 {
		t.Errorf("marker = %d, want restored value 5", actual)
	}
}

func TestHostProcedureMultiArrayCommitConflictPreservesExternalRollbackConflict(t *testing.T) {
	const moduleName = "HostMultiArrayRollbackConflict"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	params := []*ast.Parameter{
		{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
		{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
	}
	body := "ReDim Preserve first(0 To 3): first(3) = 44: ReDim Preserve second(0 To 4): second(4) = 55"
	module := &ast.Module{Name: moduleName, Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, params, nil, body)}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	newArray := func(identity string) *versionedHostArrayTestReference {
		value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
		_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
		return &versionedHostArrayTestReference{
			identity: identity, value: value,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
			version: "v1",
		}
	}
	first := newArray("rollback-conflict-first")
	second := newArray("rollback-conflict-second")
	externalBounds := []runtime.ArrayBound{{Lower: 10, Upper: 11}}
	external, err := runtime.ArrayWithBounds(externalBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	_ = external.SetArrayAt([]int64{10}, runtime.Long(777))
	first.conflictOnCompareCall = 2 // first commit succeeds; its compensation conflicts
	first.externalValue = external
	first.externalMetadata = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: externalBounds}
	second.conflictOnFirstCompare = true // second location's initial commit fails
	second.externalValue = external.Clone()
	second.externalMetadata = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: externalBounds}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if !errors.Is(err, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("invoke error = %v, want array version conflict", err)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || !writeErr.StorageMayBeInconsistent() {
		t.Fatalf("write error must report failed compensation: %#v (%v)", writeErr, err)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one failure for argument 1", writeErr.RollbackErrors)
	}
	if first.compareCalls != 2 || second.compareCalls != 1 {
		t.Fatalf("first/second CAS calls = %d/%d, want 2/1", first.compareCalls, second.compareCalls)
	}
	for name, array := range map[string]*versionedHostArrayTestReference{"first": first, "second": second} {
		gotBounds, boundsErr := array.value.ArrayBounds()
		if boundsErr != nil || !reflect.DeepEqual(gotBounds, externalBounds) {
			t.Errorf("%s external bounds = %#v, %v; want %#v", name, gotBounds, boundsErr, externalBounds)
		}
		got, getErr := array.value.ArrayAt([]int64{10})
		if getErr != nil {
			t.Errorf("%s external value read: %v", name, getErr)
			continue
		}
		if actual, _ := got.Int64(); actual != 777 {
			t.Errorf("%s external value = %v, want 777", name, got)
		}
	}
}



// malformedVersionedArraySnapshotReference deliberately returns a value whose
// embedded array shape disagrees with the metadata returned in the same
// versioned snapshot. The interpreter must reject the pair before VBA runs.
type malformedVersionedArraySnapshotReference struct {
	*versionedHostArrayTestReference
	snapshotValue runtime.Variant
}

func (r *malformedVersionedArraySnapshotReference) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.snapshotCalls++
	return r.snapshotValue.Clone(), r.metadata.Clone(), r.version, nil
}

func TestHostProcedureVersionedArrayRejectsMalformedSnapshotValueBeforeExecution(t *testing.T) {
	for _, test := range []struct {
		name  string
		value func(*testing.T) runtime.Variant
	}{
		{
			name: "bounds disagree with metadata",
			value: func(t *testing.T) runtime.Variant {
				t.Helper()
				value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, runtime.Long(0))
				if err != nil {
					t.Fatal(err)
				}
				return value
			},
		},
		{
			name: "array rank disagrees with metadata",
			value: func(t *testing.T) runtime.Variant {
				t.Helper()
				value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}, {Lower: 0, Upper: 1}}, runtime.Long(0))
				if err != nil {
					t.Fatal(err)
				}
				return value
			},
		},
		{
			name: "element default disagrees with metadata",
			value: func(t *testing.T) runtime.Variant {
				t.Helper()
				value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(1))
				if err != nil {
					t.Fatal(err)
				}
				return value
			},
			},
		{
			name: "snapshot is not an array",
			value: func(*testing.T) runtime.Variant { return runtime.Long(99) },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			moduleName := "HostMalformedArraySnapshot" + strings.NewReplacer(" ", "", "-", "").Replace(test.name)
			ctx, storage, marker := newVersionedArrayTestFixture(
				t, moduleName, "values(0) = 777: marker = marker + 1", true,
			)
			reference := &malformedVersionedArraySnapshotReference{
				versionedHostArrayTestReference: storage,
				snapshotValue: test.value(t),
			}
			_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: reference},
				{Value: runtime.Empty(), Reference: marker},
			})
			if invokeErr == nil || !errors.Is(invokeErr, ErrUnsupportedArgument) {
				t.Fatalf("invoke error = %v, want malformed Host array snapshot rejection", invokeErr)
			}
			if storage.metadataCalls != 1 || storage.snapshotCalls != 1 || storage.compareCalls != 0 ||
				storage.legacyReads != 0 || storage.legacyWrites != 0 {
				t.Fatalf("metadata/snapshot/CAS/legacy read/write = %d/%d/%d/%d/%d, want 1/1/0/0/0",
					storage.metadataCalls, storage.snapshotCalls, storage.compareCalls, storage.legacyReads, storage.legacyWrites)
			}
			if marker.writes != 0 {
				t.Fatalf("later Host argument writes = %d, want 0 before VBA execution", marker.writes)
			}
			if got, _ := marker.value.Int64(); got != 5 {
				t.Fatalf("marker = %d, want unchanged 5", got)
			}
			if storage.version != "v1" {
				t.Fatalf("Host version = %q, want unchanged v1", storage.version)
			}
		})
	}
}


// sharedTransactionLeaseAlias and sharedTransactionVersionedArrayAlias model
// separate Adapter wrappers backed by one concrete transaction handle. The
// versioned wrapper checks that the lease acquired through the other wrapper
// is still held while snapshot and CAS execute.
type sharedTransactionLeaseAlias struct {
	storage     *versionedHostArrayTestReference
	mu          *sync.Mutex
	transaction string
	held        int
}

func (r *sharedTransactionLeaseAlias) ArgumentReferenceIdentity() string { return r.storage.identity }
func (r *sharedTransactionLeaseAlias) HostArgumentTransactionIdentity() string { return r.transaction }
func (r *sharedTransactionLeaseAlias) Read() (runtime.Variant, error) { return r.storage.Read() }
func (r *sharedTransactionLeaseAlias) Write(value runtime.Variant) error { return r.storage.Write(value) }
func (r *sharedTransactionLeaseAlias) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.ArrayMetadata()
}
func (r *sharedTransactionLeaseAlias) AcquireArgumentLease() (func() error, error) {
	r.mu.Lock()
	r.held++
	return func() error {
		r.held--
		r.mu.Unlock()
		return nil
	}, nil
}

type sharedTransactionVersionedArrayAlias struct {
	storage          *versionedHostArrayTestReference
	mu               *sync.Mutex
	transaction      string
	snapshotHeldLock bool
	compareHeldLock  bool
}

func (r *sharedTransactionVersionedArrayAlias) ArgumentReferenceIdentity() string {
	return r.storage.identity
}
func (r *sharedTransactionVersionedArrayAlias) HostArgumentTransactionIdentity() string {
	return r.transaction
}
func (r *sharedTransactionVersionedArrayAlias) Read() (runtime.Variant, error) {
	return r.storage.Read()
}
func (r *sharedTransactionVersionedArrayAlias) Write(value runtime.Variant) error {
	return r.storage.Write(value)
}
func (r *sharedTransactionVersionedArrayAlias) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.ArrayMetadata()
}
func (r *sharedTransactionVersionedArrayAlias) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.snapshotHeldLock = !r.mu.TryLock()
	if !r.snapshotHeldLock {
		r.mu.Unlock()
	}
	return r.storage.ReadArrayWithMetadataAndVersion()
}
func (r *sharedTransactionVersionedArrayAlias) CompareAndWriteArray(version string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.compareHeldLock = !r.mu.TryLock()
	if !r.compareHeldLock {
		r.mu.Unlock()
	}
	return r.storage.CompareAndWriteArray(version, value, metadata)
}

func TestHostProcedureLeaseAndVersionedArrayAliasesShareConcreteTransactionHandle(t *testing.T) {
	const moduleName = "HostArrayAliasesSharedTransactionHandle"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "first(0) = first(0) + 1: second(1) = second(1) + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
	_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
	storage := &versionedHostArrayTestReference{
		identity: "shared-concrete-transaction-array",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	mu := &sync.Mutex{}
	const transaction = "concrete-host-transaction-1"
	lease := &sharedTransactionLeaseAlias{storage: storage, mu: mu, transaction: transaction}
	versioned := &sharedTransactionVersionedArrayAlias{storage: storage, mu: mu, transaction: transaction}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: lease},
		{Value: runtime.Empty(), Reference: versioned},
	})
	if invokeErr != nil {
		t.Fatalf("invoke with shared transaction handle: %v", invokeErr)
	}
	if !versioned.snapshotHeldLock || !versioned.compareHeldLock {
		t.Fatalf("lease held during snapshot/CAS = %v/%v, want true/true",
			versioned.snapshotHeldLock, versioned.compareHeldLock)
	}
	if lease.held != 0 {
		t.Fatalf("lease count after invocation = %d, want 0", lease.held)
	}
	if storage.snapshotCalls != 1 || storage.compareCalls != 1 {
		t.Fatalf("snapshot/CAS calls = %d/%d, want 1/1", storage.snapshotCalls, storage.compareCalls)
	}
	for index, want := range map[int64]int64{0: 11, 1: 21} {
		got, readErr := storage.value.ArrayAt([]int64{index})
		if readErr != nil {
			t.Errorf("read array[%d]: %v", index, readErr)
			continue
		}
		if actual, _ := got.Int64(); actual != want {
			t.Errorf("array[%d] = %d, want %d", index, actual, want)
		}
	}
}

var _ runtime.ArgumentReferenceLease = (*sharedTransactionLeaseAlias)(nil)
var _ runtime.ArrayArgumentReference = (*sharedTransactionLeaseAlias)(nil)
var _ runtime.VersionedArrayArgumentReference = (*sharedTransactionVersionedArrayAlias)(nil)
var _ runtime.HostArgumentTransactionIdentity = (*sharedTransactionLeaseAlias)(nil)
var _ runtime.HostArgumentTransactionIdentity = (*sharedTransactionVersionedArrayAlias)(nil)


type panicAfterVersionedArrayWriteReference struct {
	*versionedHostArrayTestReference
	panicOnCompareCall int
	panicValue         error
}

func (r *panicAfterVersionedArrayWriteReference) CompareAndWriteArray(
	expected string,
	value runtime.Variant,
	metadata runtime.ArrayArgumentMetadata,
) (string, error) {
	version, err := r.versionedHostArrayTestReference.CompareAndWriteArray(expected, value, metadata)
	if err == nil && r.compareCalls == r.panicOnCompareCall {
		panic(r.panicValue)
	}
	return version, err
}

func TestHostProcedureVersionedArrayRollbackPanicReportsUncertainStorage(t *testing.T) {
	const moduleName = "HostVersionedArrayRollbackPanic"
	ctx, storage, marker := newVersionedArrayTestFixture(
		t,
		moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1",
		true,
	)
	markerFailure := errors.New("marker commit failed after array CAS")
	rollbackPanic := errors.New("array rollback adapter panic after applying compensation")
	marker.failAt[1] = markerFailure
	array := &panicAfterVersionedArrayWriteReference{
		versionedHostArrayTestReference: storage,
		panicOnCompareCall: 2,
		panicValue: rollbackPanic,
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	if invokeErr == nil {
		t.Fatal("expected marker commit failure and array rollback panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) {
		t.Fatalf("invoke error = %T %v, want HostArgumentWriteError", invokeErr, invokeErr)
	}
	if writeErr.InputIndex != 2 {
		t.Fatalf("primary write input index = %d, want 2", writeErr.InputIndex)
	}
	if !errors.Is(invokeErr, markerFailure) {
		t.Fatalf("error chain does not preserve primary marker failure: %v", invokeErr)
	}
	if !errors.Is(invokeErr, rollbackPanic) {
		t.Fatalf("error chain does not preserve rollback panic payload: %v", invokeErr)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one rollback failure for input 1", writeErr.RollbackErrors)
	}
	var panicErr *HostArgumentAdapterPanicError
	if !errors.As(writeErr.RollbackErrors[0].Err, &panicErr) {
		t.Fatalf("rollback error = %T %v, want HostArgumentAdapterPanicError", writeErr.RollbackErrors[0].Err, writeErr.RollbackErrors[0].Err)
	}
	if panicErr.Operation != "CompareAndWriteArray rollback" || !errors.Is(panicErr, rollbackPanic) {
		t.Fatalf("rollback panic details = %#v, want CompareAndWriteArray and original payload", panicErr)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("rollback panic must mark Host storage as potentially inconsistent even if adapter applied compensation")
	}
	if storage.compareCalls != 2 {
		t.Fatalf("array CAS calls = %d, want initial commit + one rollback attempt", storage.compareCalls)
	}
	if storage.version != "v1-next-next" {
		t.Fatalf("version after panic-after-compensation = %q, want v1-next-next", storage.version)
	}
	if !reflect.DeepEqual(storage.metadata.Bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array metadata after compensation = %#v, want original bounds", storage.metadata.Bounds)
	}
	bounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array value after compensation = %#v, %v; want original bounds", bounds, boundsErr)
	}
	wantMetadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 1}}}
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("array metadata after compensation = %#v, want %#v", storage.metadata, wantMetadata)
	}
	for index, want := range map[int64]int64{-1: 10, 1: 20} {
		got, readErr := storage.value.ArrayAt([]int64{index})
		if readErr != nil {
			t.Errorf("read restored array[%d]: %v", index, readErr)
			continue
		}
		if actual, _ := got.Int64(); actual != want {
			t.Errorf("restored array[%d] = %d, want %d", index, actual, want)
		}
	}
	if got, _ := marker.value.Int64(); got != 5 {
		t.Fatalf("marker after failed commit = %d, want unchanged 5", got)
	}
}


func TestHostProcedureVersionedArrayInitialCASPanicReportsUnknownCommitOutcome(t *testing.T) {
	const moduleName = "HostVersionedArrayInitialCASPanic"
	ctx, storage, marker := newVersionedArrayTestFixture(
		t,
		moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1",
		true,
	)
	commitPanic := errors.New("initial array CAS applied then adapter panicked")
	array := &panicAfterVersionedArrayWriteReference{
		versionedHostArrayTestReference: storage,
		panicOnCompareCall: 1,
		panicValue: commitPanic,
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: marker},
	})
	if invokeErr == nil {
		t.Fatal("expected initial VersionedArray CAS panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) {
		t.Fatalf("invoke error = %T %v, want HostArgumentWriteError", invokeErr, invokeErr)
	}
	if writeErr.InputIndex != 1 {
		t.Fatalf("failed write input index = %d, want 1", writeErr.InputIndex)
	}
	if !errors.Is(invokeErr, commitPanic) {
		t.Fatalf("error chain does not preserve CAS panic payload: %v", invokeErr)
	}
	var panicErr *HostArgumentAdapterPanicError
	if !errors.As(writeErr.Cause, &panicErr) {
		t.Fatalf("primary cause = %T %v, want HostArgumentAdapterPanicError", writeErr.Cause, writeErr.Cause)
	}
	if panicErr.Operation != "CompareAndWriteArray" || !errors.Is(panicErr, commitPanic) {
		t.Fatalf("panic details = %#v, want initial CompareAndWriteArray panic", panicErr)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one uncertain array commit for input 1", writeErr.RollbackErrors)
	}
	if !errors.Is(writeErr.RollbackErrors[0].Err, commitPanic) {
		t.Fatalf("uncertain commit error chain lost panic payload: %v", writeErr.RollbackErrors[0].Err)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("panic after an unknown CAS outcome must mark Host storage potentially inconsistent")
	}
	if storage.compareCalls != 1 {
		t.Fatalf("CAS calls = %d, want 1; stale-token compensation must not be attempted", storage.compareCalls)
	}
	if storage.version != "v1-next" {
		t.Fatalf("Host version = %q, want applied commit token v1-next", storage.version)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	if !reflect.DeepEqual(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("Host metadata bounds = %#v, want committed bounds %#v", storage.metadata.Bounds, wantBounds)
	}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host array bounds = %#v, %v; want committed bounds %#v", gotBounds, boundsErr, wantBounds)
	}
	newValue, readErr := storage.value.ArrayAt([]int64{3})
	if readErr != nil {
		t.Fatalf("read committed array[3]: %v", readErr)
	}
	if got, _ := newValue.Int64(); got != 44 {
		t.Fatalf("Host array[3] = %d, want committed value 44", got)
	}
	if marker.writes != 0 {
		t.Fatalf("later scalar Host writes = %d, want 0 after uncertain array commit", marker.writes)
	}
	if got, _ := marker.value.Int64(); got != 5 {
		t.Fatalf("marker = %d, want unchanged 5", got)
	}
}


func TestHostProcedureSecondVersionedArrayCASPanicRollsBackEarlierArray(t *testing.T) {
	const moduleName = "HostSecondVersionedArrayCASPanic"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first(0) = first(0) + 1: second(0) = second(0) + 1: marker = marker + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	newArray := func(identity string, initial int64) *versionedHostArrayTestReference {
		bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
		value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		if err := value.SetArrayAt([]int64{0}, runtime.Long(int32(initial))); err != nil {
			t.Fatal(err)
		}
		return &versionedHostArrayTestReference{
			identity: identity,
			value: value,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
			version: "v1",
		}
	}
	first := newArray("first-versioned-array", 10)
	secondStorage := newArray("second-versioned-array", 20)
	commitPanic := errors.New("second array CAS applied then adapter panicked")
	second := &panicAfterVersionedArrayWriteReference{
		versionedHostArrayTestReference: secondStorage,
		panicOnCompareCall: 1,
		panicValue: commitPanic,
	}
	marker := &transactionalHostScalarReference{
		identity: "second-array-panic-marker",
		value: runtime.Long(5),
		failAt: map[int]error{},
		events: &[]string{},
		name: "marker",
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
		{Value: runtime.Long(5), Reference: marker},
	})
	if invokeErr == nil {
		t.Fatal("expected second VersionedArray CAS panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) {
		t.Fatalf("invoke error = %T %v, want HostArgumentWriteError", invokeErr, invokeErr)
	}
	if writeErr.InputIndex != 2 || !errors.Is(invokeErr, commitPanic) {
		t.Fatalf("write error = %#v, want second array input and original panic", writeErr)
	}
	var panicErr *HostArgumentAdapterPanicError
	if !errors.As(writeErr.Cause, &panicErr) || panicErr.Operation != "CompareAndWriteArray" {
		t.Fatalf("primary cause = %#v, want initial CompareAndWriteArray adapter panic", writeErr.Cause)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 2 ||
		!errors.Is(writeErr.RollbackErrors[0].Err, commitPanic) {
		t.Fatalf("rollback errors = %#v, want only uncertain second array commit", writeErr.RollbackErrors)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("unknown second array commit outcome must mark storage potentially inconsistent")
	}
	if first.compareCalls != 2 || first.version != "v1-next-next" {
		t.Fatalf("first array CAS calls/version = %d/%q, want commit + compensation and v1-next-next", first.compareCalls, first.version)
	}
	if secondStorage.compareCalls != 1 || secondStorage.version != "v1-next" {
		t.Fatalf("second array CAS calls/version = %d/%q, want one applied but uncertain commit", secondStorage.compareCalls, secondStorage.version)
	}
	firstValue, err := first.value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := firstValue.Int64(); got != 10 {
		t.Fatalf("first array after compensation = %d, want restored value 10", got)
	}
	secondValue, err := secondStorage.value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := secondValue.Int64(); got != 21 {
		t.Fatalf("second array after unknown commit = %d, want applied value 21", got)
	}
	if got, _ := marker.value.Int64(); got != 5 || marker.writes != 0 {
		t.Fatalf("marker value/writes = %v/%d, want unchanged 5/0", got, marker.writes)
	}
}


func TestHostProcedureThreeVersionedArraysAggregateReverseRollbackConflicts(t *testing.T) {
	const moduleName = "HostThreeVersionedArrayRollbackConflicts"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	params := []*ast.Parameter{
		{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
		{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
		{Name: "third", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
	}
	body := "first(0) = 101: second(0) = 202: third(0) = 303"
	module := &ast.Module{Name: moduleName, Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure("Mutate", ast.SubProcedure, params, nil, body)}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	newArray := func(identity string, externalValue int64) *versionedHostArrayTestReference {
		value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
			t.Fatal(err)
		}
		if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
			t.Fatal(err)
		}
		external, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		if err := external.SetArrayAt([]int64{0}, runtime.Long(int32(externalValue))); err != nil {
			t.Fatal(err)
		}
		return &versionedHostArrayTestReference{
			identity: identity,
			value: value,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
			version: "v1",
			conflictOnCompareCall: 2,
			externalValue: external,
			externalMetadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		}
	}
	first := newArray("three-array-first", 901)
	second := newArray("three-array-second", 902)
	third := newArray("three-array-third", 903)
	third.conflictOnCompareCall = 1 // third's initial commit conflicts before any third-array write.
	third.conflictOnFirstCompare = true

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
		{Value: runtime.Empty(), Reference: third},
	})
	if !errors.Is(invokeErr, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("invoke error = %v, want initial third-array version conflict", invokeErr)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) || writeErr.InputIndex != 3 {
		t.Fatalf("write error = %#v, want primary failure at third argument", writeErr)
	}
	if len(writeErr.RollbackErrors) != 2 {
		t.Fatalf("rollback errors = %#v, want both earlier array compensation conflicts", writeErr.RollbackErrors)
	}
	if got := []int{writeErr.RollbackErrors[0].InputIndex, writeErr.RollbackErrors[1].InputIndex}; !reflect.DeepEqual(got, []int{2, 1}) {
		t.Fatalf("rollback input order = %v, want reverse commit order [2 1]", got)
	}
	for _, rollbackErr := range writeErr.RollbackErrors {
		if !errors.Is(rollbackErr, runtime.ErrHostArrayVersionConflict) {
			t.Errorf("rollback error for input %d lost version conflict: %v", rollbackErr.InputIndex, rollbackErr)
		}
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("two failed compensations must report potentially inconsistent Host storage")
	}
	if first.compareCalls != 2 || second.compareCalls != 2 || third.compareCalls != 1 {
		t.Fatalf("CAS calls first/second/third = %d/%d/%d, want 2/2/1", first.compareCalls, second.compareCalls, third.compareCalls)
	}
	for _, item := range []struct {
		name string
		ref *versionedHostArrayTestReference
		want int64
	}{
		{name: "first", ref: first, want: 901},
		{name: "second", ref: second, want: 902},
		{name: "third", ref: third, want: 903},
	} {
		got, readErr := item.ref.value.ArrayAt([]int64{0})
		if readErr != nil {
			t.Errorf("%s read: %v", item.name, readErr)
			continue
		}
		if actual, _ := got.Int64(); actual != item.want {
			t.Errorf("%s external value = %d, want %d", item.name, actual, item.want)
		}
		gotBounds, boundsErr := item.ref.value.ArrayBounds()
		if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) {
			t.Errorf("%s bounds = %#v, %v; want original bounds %#v", item.name, gotBounds, boundsErr, bounds)
		}
	}
}


func TestHostProcedureVersionedArrayCASReturnedErrorDoesNotMutateLocation(t *testing.T) {
	const moduleName = "HostVersionedArrayCASReturnedErrorAtomicity"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName, "ReDim Preserve values(-1 To 3): values(3) = 44", false)
	original := array.value.Clone()
	originalMetadata := array.metadata.Clone()
	originalVersion := array.version
	adapterErr := errors.New("host storage unavailable")
	array.compareErrorOnCall = 1
	array.compareError = adapterErr

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if !errors.Is(err, adapterErr) {
		t.Fatalf("invoke error = %v, want adapter error", err)
	}
	if array.compareCalls != 1 {
		t.Fatalf("CAS calls = %d, want 1", array.compareCalls)
	}
	if !reflect.DeepEqual(array.value, original) {
		t.Fatalf("CAS error mutated Host array value: got %#v, want original %#v", array.value, original)
	}
	if !reflect.DeepEqual(array.metadata, originalMetadata) {
		t.Fatalf("CAS error mutated Host metadata: got %#v, want original %#v", array.metadata, originalMetadata)
	}
	if array.version != originalVersion {
		t.Fatalf("CAS error changed version = %q, want %q", array.version, originalVersion)
	}
}

func TestHostProcedureReportsInconsistentStorageWhenArrayCompensationConflicts(t *testing.T) {
	const moduleName = "HostMixedVersionedArrayCompensationConflict"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1", true)
	scalar := &versionedHostArgumentReference{value: runtime.Long(5)}
	scalar.externalUpdateOnCall = 1

	externalBounds := []runtime.ArrayBound{{Lower: 20, Upper: 21}}
	external, err := runtime.ArrayWithBounds(externalBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := external.SetArrayAt([]int64{20}, runtime.Long(909)); err != nil {
		t.Fatal(err)
	}
	array.conflictOnCompareCall = 2
	array.externalValue = external
	array.externalMetadata = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: externalBounds}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: scalar},
	})
	if !errors.Is(err, ErrHostArgumentVersionConflict) {
		t.Fatalf("invoke error = %v, want scalar version conflict", err)
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("invoke error %T does not expose HostArgumentWriteError: %v", err, err)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatalf("failed array compensation must report potentially inconsistent storage: %#v", writeErr.RollbackErrors)
	}
	if len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("rollback errors = %d, want one failed array compensation: %#v", len(writeErr.RollbackErrors), writeErr.RollbackErrors)
	}
	if array.compareCalls != 2 {
		t.Fatalf("array CAS calls = %d, want initial commit + failed compensation", array.compareCalls)
	}
	if array.version != "v1-next-external" {
		t.Fatalf("array version = %q, want external conflict version", array.version)
	}
	gotBounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, externalBounds) {
		t.Fatalf("external array bounds overwritten: %#v, %v; want %#v", gotBounds, boundsErr, externalBounds)
	}
	value, valueErr := array.value.ArrayAt([]int64{20})
	if valueErr != nil {
		t.Fatal(valueErr)
	}
	if got, _ := value.Int64(); got != 909 {
		t.Fatalf("external array value = %v, want 909", value)
	}
	if scalar.compareCalls != 1 || scalar.writes != 0 {
		t.Fatalf("scalar CAS/writes = %d/%d, want one conflict and no committed write", scalar.compareCalls, scalar.writes)
	}
	if got, _ := scalar.value.Int64(); got != 99 {
		t.Fatalf("external scalar value = %d, want preserved 99", got)
	}
}


func TestHostProcedureVersionedArrayPanicWithUnknownCommitOutcomeIsNotCompensated(t *testing.T) {
	const moduleName = "HostVersionedArrayPanicUnknownOutcome"
	ctx, array, _ := newVersionedArrayTestFixture(t, moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44", false)
	panicCause := errors.New("adapter panicked after backing-store mutation")
	array.panicOnCompareCall = 1
	array.comparePanicValue = panicCause

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
	})
	if err == nil {
		t.Fatal("expected Host adapter panic to become a write error")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("invoke error %T, want *HostArgumentWriteError: %v", err, err)
	}
	var panicErr *HostArgumentAdapterPanicError
	if !errors.As(err, &panicErr) || !errors.Is(err, panicCause) {
		t.Fatalf("error chain does not preserve adapter panic: %v", err)
	}
	if !writeErr.StorageMayBeInconsistent() || len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("unknown versioned commit outcome must be marked inconsistent: %#v", writeErr)
	}
	if !errors.As(writeErr.RollbackErrors[0], &panicErr) {
		t.Fatalf("rollback diagnostic should retain panic context: %#v", writeErr.RollbackErrors)
	}
	if array.compareCalls != 1 {
		t.Fatalf("CAS calls = %d, want one; stale-token compensation must not run", array.compareCalls)
	}
	if array.version != "v1-panic-committed" {
		t.Fatalf("version = %q, want the simulated post-panic committed version", array.version)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	if boundsErr != nil || !reflect.DeepEqual(bounds, wantBounds) {
		t.Fatalf("array bounds = %#v, %v; want staged bounds %#v", bounds, boundsErr, wantBounds)
	}
	value, valueErr := array.value.ArrayAt([]int64{3})
	if valueErr != nil {
		t.Fatal(valueErr)
	}
	if got, _ := value.Int64(); got != 44 {
		t.Fatalf("array value after unknown commit outcome = %v, want 44", value)
	}
}


type aliasPreflightScalarReference struct {
	identity string
	value runtime.Variant
	reads int
	writes int
}

func (r *aliasPreflightScalarReference) ArgumentReferenceIdentity() string { return r.identity }
func (r *aliasPreflightScalarReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}
func (r *aliasPreflightScalarReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestHostProcedureRejectsScalarArrayAliasBeforeHostReadsOrMetadata(t *testing.T) {
	const moduleName = "HostScalarArrayAliasPreflight"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "scalar", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "scalar = scalar + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	array := &versionedHostArrayTestReference{
		identity: "shared-scalar-array-location",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	scalar := &aliasPreflightScalarReference{
		identity: "shared-scalar-array-location",
		value: runtime.Long(7),
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: scalar},
		{Value: runtime.Empty(), Reference: array},
	})
	if err == nil {
		t.Fatal("expected scalar/array alias collision to be rejected")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
	if scalar.reads != 0 || scalar.writes != 0 {
		t.Fatalf("scalar Host reads/writes = %d/%d, want 0/0 before preflight rejection", scalar.reads, scalar.writes)
	}
	if array.metadataCalls != 0 || array.snapshotCalls != 0 || array.legacyReads != 0 || array.compareCalls != 0 {
		t.Fatalf("array metadata/snapshot/read/CAS = %d/%d/%d/%d, want all zero before rejection",
			array.metadataCalls, array.snapshotCalls, array.legacyReads, array.compareCalls)
	}
}


type typedAliasHostScalarReference struct {
	identity string
	value runtime.Variant
	reads int
	writes int
}

func (r *typedAliasHostScalarReference) ArgumentReferenceIdentity() string { return r.identity }
func (r *typedAliasHostScalarReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}
func (r *typedAliasHostScalarReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestHostProcedureScalarAliasesRequireMatchingDeclarations(t *testing.T) {
	for _, tc := range []struct {
		name string
		firstType string
		secondType string
		wantErr bool
	}{
		{name: "same Long declaration", firstType: "Long", secondType: "Long"},
		{name: "case-insensitive Long declaration", firstType: "Long", secondType: "long"},
		{name: "Integer versus Long", firstType: "Integer", secondType: "Long", wantErr: true},
		{name: "Variant versus Long", firstType: "Variant", secondType: "Long", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const moduleName = "HostScalarAliasDeclarations"
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: moduleName,
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Touch", ast.SubProcedure, []*ast.Parameter{
						{Name: "first", Type: &ast.TypeReference{Name: tc.firstType}, Passing: ast.ByRef},
						{Name: "second", Type: &ast.TypeReference{Name: tc.secondType}, Passing: ast.ByRef},
					}, nil, "first = first"),
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			firstReference := &typedAliasHostScalarReference{identity: "one-host-scalar", value: runtime.Long(7)}
			secondReference := &typedAliasHostScalarReference{identity: "one-host-scalar", value: runtime.Long(99)}
			_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Touch", []HostCallArgument{
				{Value: runtime.Empty(), Reference: firstReference},
				{Value: runtime.Empty(), Reference: secondReference},
			})
			if tc.wantErr {
				if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
					t.Fatalf("invocation error = %v, want ErrUnsupportedArgument", err)
				}
				if firstReference.reads != 0 || firstReference.writes != 0 || secondReference.reads != 0 || secondReference.writes != 0 {
					t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want all zero for incompatible aliases", firstReference.reads, firstReference.writes, secondReference.reads, secondReference.writes)
				}
				return
			}
			if err != nil {
				t.Fatalf("matching scalar aliases rejected: %v", err)
			}
			if firstReference.reads != 1 || firstReference.writes != 1 || secondReference.reads != 0 || secondReference.writes != 0 {
				t.Fatalf("canonical Host read/write = %d/%d, alias read/write = %d/%d; want 1/1 and 0/0", firstReference.reads, firstReference.writes, secondReference.reads, secondReference.writes)
			}
		})
	}
}


func TestHostProcedureEnumAliasesRequireMatchingDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostEnumAliasDeclarationIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "FirstState"},
			&ast.EnumDeclaration{Name: "SecondState"},
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "FirstState"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "SecondState"}, Passing: ast.ByRef},
			}, nil, "first = first"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	firstReference := &typedAliasHostScalarReference{identity: "one-enum-storage-location", value: runtime.Long(1)}
	secondReference := &typedAliasHostScalarReference{identity: "one-enum-storage-location", value: runtime.Long(2)}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: firstReference},
		{Value: runtime.Empty(), Reference: secondReference},
	})
	if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for distinct Enum declarations", err)
	}
	if firstReference.reads != 0 || firstReference.writes != 0 ||
		secondReference.reads != 0 || secondReference.writes != 0 {
		t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want all zero before rejecting identity mismatch",
			firstReference.reads, firstReference.writes, secondReference.reads, secondReference.writes)
	}
}


func TestHostProcedureFixedStringAliasesRequireMatchingWidthBeforeRead(t *testing.T) {
	const moduleName = "HostFixedStringAliasWidths"
	source := "Public Sub Touch(ByRef first As String * 4, ByRef second As String * 5)\nfirst = first\nEnd Sub"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule(moduleName, ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	first := &typedAliasHostScalarReference{identity: "one-fixed-string-location", value: runtime.String("a   ")}
	second := &typedAliasHostScalarReference{identity: "one-fixed-string-location", value: runtime.String("b    ")}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for aliased fixed Strings with different widths", err)
	}
	if first.reads != 0 || first.writes != 0 || second.reads != 0 || second.writes != 0 {
		t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want zero before rejecting width mismatch",
			first.reads, first.writes, second.reads, second.writes)
	}
}


func TestHostProcedureEquivalentFixedStringAliasesAcceptMatchingWidth(t *testing.T) {
	const moduleName = "HostFixedStringAliasMatchingWidths"
	source := "Public Sub Touch(ByRef first As String * 5, ByRef second As String * 5)\nfirst = first\nEnd Sub"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule(moduleName, ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	first := &typedAliasHostScalarReference{identity: "one-fixed-string-location", value: runtime.String("first")}
	second := &typedAliasHostScalarReference{identity: "one-fixed-string-location", value: runtime.String("other")}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("equivalent fixed-length String declarations were rejected: %v", err)
	}
	if first.reads != 1 || second.reads != 0 {
		t.Fatalf("Host reads = first %d, second %d; want canonical first wrapper only", first.reads, second.reads)
	}
}


func TestHostProcedureUDTAliasesRequireMatchingDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostUDTAliasDeclarationIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "FirstRecord", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.UserTypeDeclaration{Name: "SecondRecord", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "FirstRecord"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "SecondRecord"}, Passing: ast.ByRef},
			}, nil, "first = first"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	first := &typedAliasHostScalarReference{identity: "one-udt-storage-location", value: runtime.Empty()}
	second := &typedAliasHostScalarReference{identity: "one-udt-storage-location", value: runtime.Empty()}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for distinct UDT declarations", err)
	}
	if first.reads != 0 || first.writes != 0 || second.reads != 0 || second.writes != 0 {
		t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want zero before rejecting declaration identity mismatch",
			first.reads, first.writes, second.reads, second.writes)
	}
}


func TestHostProcedureEquivalentArrayAliasesUseSemanticRank(t *testing.T) {
	const moduleName = "HostEquivalentArrayAliasRank"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatalf("create array: %v", err)
	}
	first := &versionedHostArrayTestReference{
		identity: "one-equivalent-array-location", value: value.Clone(),
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds}, version: "v1",
	}
	second := &versionedHostArrayTestReference{
		identity: "one-equivalent-array-location", value: value.Clone(),
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds}, version: "v1",
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("equivalent array declarations with independent bound nodes were rejected: %v", err)
	}
	if first.snapshotCalls != 1 || second.snapshotCalls != 0 {
		t.Fatalf("Host snapshots = first %d, second %d; want canonical first wrapper only", first.snapshotCalls, second.snapshotCalls)
	}
}


func TestHostProcedureUDTAliasesAcceptSameDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostUDTSameDeclarationIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "RecordValue", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "RecordValue"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "RecordValue"}, Passing: ast.ByRef},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	first := &typedAliasHostScalarReference{identity: "one-udt-storage-location", value: runtime.UserDefinedValueWithIdentity("RecordValue", "hostudtsamedeclarationidentity.recordvalue", map[string]runtime.Variant{"Value": runtime.Long(1)})}
	second := &typedAliasHostScalarReference{identity: "one-udt-storage-location", value: runtime.UserDefinedValueWithIdentity("RecordValue", "hostudtsamedeclarationidentity.recordvalue", map[string]runtime.Variant{"Value": runtime.Long(2)})}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("same UDT declaration aliases were rejected: %v", err)
	}
	if first.reads != 1 || second.reads != 0 {
		t.Fatalf("Host reads = first %d, second %d; want canonical first wrapper only", first.reads, second.reads)
	}
}


func TestHostProcedureEnumAliasesAcceptMatchingDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostEnumAliasMatchingDeclaration",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "RunState"},
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "RunState"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "RunState"}, Passing: ast.ByRef},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	first := &typedAliasHostScalarReference{identity: "one-enum-storage-location", value: runtime.Long(1)}
	second := &typedAliasHostScalarReference{identity: "one-enum-storage-location", value: runtime.Long(2)}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("same Enum declaration aliases were rejected: %v", err)
	}
	// The canonical wrapper owns the only stage for the shared identity, so it
	// performs the single read and single write of `first = first`; the alias
	// wrapper is never consulted. This matches the equivalent scalar case in
	// TestHostProcedureScalarAliasesRequireMatchingDeclarations.
	if first.reads != 1 || first.writes != 1 || second.reads != 0 || second.writes != 0 {
		t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want canonical 1/1 and alias 0/0", first.reads, first.writes, second.reads, second.writes)
	}
}


func TestHostProcedureClassAliasesRequireMatchingDeclarationIdentity(t *testing.T) {
	for _, tc := range []struct {
		name string
		firstType string
		secondType string
		wantErr bool
	}{
		{name: "same class declaration"},
		{name: "different class declarations", firstType: "FirstHostAliasClass", secondType: "SecondHostAliasClass", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			firstType, secondType := tc.firstType, tc.secondType
			if firstType == "" {
				firstType, secondType = "FirstHostAliasClass", "FirstHostAliasClass"
			}
			firstClass := &ast.Module{Name: "FirstHostAliasClass", Kind: ast.ClassModule}
			secondClass := &ast.Module{Name: "SecondHostAliasClass", Kind: ast.ClassModule}
			if err := ctx.RegisterClassModules([]*ast.Module{firstClass, secondClass}); err != nil {
				t.Fatalf("register class modules: %v", err)
			}
			module := &ast.Module{
				Name: "HostClassAliasDeclarations",
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Touch", ast.SubProcedure, []*ast.Parameter{
						{Name: "first", Type: &ast.TypeReference{Name: firstType}, Passing: ast.ByRef},
						{Name: "second", Type: &ast.TypeReference{Name: secondType}, Passing: ast.ByRef},
					}, nil, ""),
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext("Dim seed As FirstHostAliasClass\nSet seed = New FirstHostAliasClass")); err != nil {
				t.Fatalf("create Host argument object: %v", err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("seed"))
			if err != nil {
				t.Fatalf("read Host argument object: %v", err)
			}
			firstReference := &typedAliasHostScalarReference{identity: "one-class-object-storage", value: value}
			secondReference := &typedAliasHostScalarReference{identity: "one-class-object-storage", value: value}
			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
				{Value: runtime.Empty(), Reference: firstReference},
				{Value: runtime.Empty(), Reference: secondReference},
			})
			if tc.wantErr {
				if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
					t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for different class declarations", err)
				}
				if firstReference.reads != 0 || firstReference.writes != 0 || secondReference.reads != 0 || secondReference.writes != 0 {
					t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want zero before rejecting class identity mismatch",
						firstReference.reads, firstReference.writes, secondReference.reads, secondReference.writes)
				}
				return
			}
			if err != nil {
				t.Fatalf("same class declaration aliases rejected: %v", err)
			}
			if firstReference.reads != 1 || secondReference.reads != 0 {
				t.Fatalf("Host reads = first %d, second %d; want canonical first wrapper only", firstReference.reads, secondReference.reads)
			}
		})
	}
}


func TestHostProcedureObjectAndConcreteClassAliasesAreRejectedBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{Name: "ConcreteHostAliasClass", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModules([]*ast.Module{classModule}); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	module := &ast.Module{
		Name: "HostObjectClassAliasDeclarations",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "generic", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByRef},
				{Name: "concrete", Type: &ast.TypeReference{Name: "ConcreteHostAliasClass"}, Passing: ast.ByRef},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim seed As ConcreteHostAliasClass\nSet seed = New ConcreteHostAliasClass")); err != nil {
		t.Fatalf("create Host argument object: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("seed"))
	if err != nil {
		t.Fatalf("read Host argument object: %v", err)
	}
	first := &typedAliasHostScalarReference{identity: "one-object-class-slot", value: value}
	second := &typedAliasHostScalarReference{identity: "one-object-class-slot", value: value}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for Object/concrete-Class aliases", err)
	}
	if first.reads != 0 || first.writes != 0 || second.reads != 0 || second.writes != 0 {
		t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want zero before rejecting declaration mismatch",
			first.reads, first.writes, second.reads, second.writes)
	}
}


func TestHostProcedureInterfaceAliasesRequireMatchingDeclarationIdentity(t *testing.T) {
	for _, tc := range []struct {
		name string
		firstType string
		secondType string
		wantErr bool
	}{
		{name: "same interface declaration", firstType: "IHostAliasViewA", secondType: "IHostAliasViewA"},
		{name: "different interface declarations over same object", firstType: "IHostAliasViewA", secondType: "IHostAliasViewB", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			left := &ast.Module{Name: "IHostAliasViewA", Kind: ast.ClassModule}
			right := &ast.Module{Name: "IHostAliasViewB", Kind: ast.ClassModule}
			implementation := &ast.Module{
				Name: "HostAliasViewImplementation", Kind: ast.ClassModule,
				Implements: []string{"IHostAliasViewA", "IHostAliasViewB"},
			}
			if err := ctx.RegisterClassModules([]*ast.Module{left, right, implementation}); err != nil {
				t.Fatalf("register interface declarations: %v", err)
			}
			module := &ast.Module{
				Name: "HostInterfaceAliasDeclarations", Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Touch", ast.SubProcedure, []*ast.Parameter{
						{Name: "first", Type: &ast.TypeReference{Name: tc.firstType, IsObject: true}, Passing: ast.ByRef},
						{Name: "second", Type: &ast.TypeReference{Name: tc.secondType, IsObject: true}, Passing: ast.ByRef},
					}, nil, ""),
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register helper module: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext("Dim seed As HostAliasViewImplementation\nSet seed = New HostAliasViewImplementation")); err != nil {
				t.Fatalf("create shared object: %v", err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("seed"))
			if err != nil {
				t.Fatalf("read shared object: %v", err)
			}
			first := &typedAliasHostScalarReference{identity: "one-interface-object-slot", value: value}
			second := &typedAliasHostScalarReference{identity: "one-interface-object-slot", value: value}
			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
			})
			if tc.wantErr {
				if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
					t.Fatalf("invocation error = %v, want ErrUnsupportedArgument for distinct interface declarations", err)
				}
				if first.reads != 0 || first.writes != 0 || second.reads != 0 || second.writes != 0 {
					t.Fatalf("Host reads/writes = first %d/%d, second %d/%d; want zero before rejecting interface declaration mismatch",
						first.reads, first.writes, second.reads, second.writes)
				}
				return
			}
			if err != nil {
				t.Fatalf("same interface declaration aliases rejected: %v", err)
			}
			if first.reads != 1 || second.reads != 0 {
				t.Fatalf("Host reads = first %d, second %d; want canonical first wrapper only", first.reads, second.reads)
			}
		})
	}
}


func TestHostByRefInterfaceTypeKeyIsProjectQualified(t *testing.T) {
	makeKey := func(projectIdentity string) string {
		t.Helper()
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(projectIdentity); err != nil {
			t.Fatalf("set project identity %q: %v", projectIdentity, err)
		}
		contract := &ast.Module{Name: "ISharedProjectContract", Kind: ast.ClassModule}
		if err := ctx.RegisterClassModules([]*ast.Module{contract}); err != nil {
			t.Fatalf("register interface in project %q: %v", projectIdentity, err)
		}
		parameter := &ast.Parameter{
			Name: "value",
			Type: &ast.TypeReference{Name: "ISharedProjectContract", IsObject: true},
			Passing: ast.ByRef,
		}
		return hostByRefParameterTypeKey(ctx, parameter)
	}
	first := makeKey("ProjectAlpha")
	sameProject := makeKey("ProjectAlpha")
	otherProject := makeKey("ProjectBeta")
	if first != sameProject {
		t.Fatalf("same project interface keys differ: %q != %q", first, sameProject)
	}
	if first == otherProject {
		t.Fatalf("same-named interface declarations in different projects share Host ByRef key %q", first)
	}
}


type panicAfterVersionedScalarWriteReference struct {
	*versionedHostArgumentReference
	panicValue any
}

func (r *panicAfterVersionedScalarWriteReference) CompareAndWrite(expected string, value runtime.Variant) (string, error) {
	r.compareCalls++
	if expected != fmt.Sprintf("%d", r.version) {
		return "", ErrHostArgumentVersionConflict
	}
	// Simulate a Host adapter that publishes the scalar value and then loses
	// control before it can return the new version token.
	r.value = value.Clone()
	r.version++
	r.writes++
	panic(r.panicValue)
}

func TestHostProcedureScalarCASPanicPreservesEarlierArrayCompensation(t *testing.T) {
	const moduleName = "HostScalarCASPanicAfterArrayCommit"
	ctx, array, _ := newVersionedArrayTestFixture(
		t,
		moduleName,
		"ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1",
		true,
	)
	panicCause := errors.New("scalar CAS published then panicked")
	scalar := &panicAfterVersionedScalarWriteReference{
		versionedHostArgumentReference: &versionedHostArgumentReference{value: runtime.Long(5)},
		panicValue: panicCause,
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Empty(), Reference: scalar},
	})
	if invokeErr == nil {
		t.Fatal("expected scalar CAS panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) {
		t.Fatalf("invoke error = %T %v, want HostArgumentWriteError", invokeErr, invokeErr)
	}
	if writeErr.InputIndex != 2 || !errors.Is(invokeErr, panicCause) {
		t.Fatalf("write error = %#v, want scalar input 2 and original panic cause", writeErr)
	}
	var adapterPanic *HostArgumentAdapterPanicError
	if !errors.As(writeErr.Cause, &adapterPanic) || adapterPanic.Operation != "CompareAndWrite" {
		t.Fatalf("primary cause = %#v, want CompareAndWrite adapter panic", writeErr.Cause)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 2 {
		t.Fatalf("rollback errors = %#v, want only uncertain scalar input 2", writeErr.RollbackErrors)
	}
	if !errors.Is(writeErr.RollbackErrors[0].Err, panicCause) || !writeErr.StorageMayBeInconsistent() {
		t.Fatalf("uncertain scalar commit not represented in rollback outcome: %#v", writeErr.RollbackErrors)
	}

	// The first array commit must be compensated with its post-commit token.
	// The scalar's own outcome is unknown, so it must not be blindly retried.
	if array.compareCalls != 2 || array.version != "v1-next-next" {
		t.Fatalf("array CAS/version = %d/%q, want commit and compensation", array.compareCalls, array.version)
	}
	if !reflect.DeepEqual(array.metadata.Bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array metadata after compensation = %#v, want original bounds", array.metadata.Bounds)
	}
	bounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(bounds, []runtime.ArrayBound{{Lower: -1, Upper: 1}}) {
		t.Fatalf("array bounds after compensation = %#v, %v", bounds, boundsErr)
	}
	if scalar.compareCalls != 1 || scalar.writes != 1 {
		t.Fatalf("scalar CAS/writes = %d/%d, want one uncertain publication", scalar.compareCalls, scalar.writes)
	}
	if got, _ := scalar.value.Int64(); got != 6 {
		t.Fatalf("scalar value = %d, want adapter-published value 6", got)
	}
}


type failOnVersionedScalarCompareCallReference struct {
	*versionedHostArgumentReference
	failOnCall int
	failErr error
}

func (r *failOnVersionedScalarCompareCallReference) CompareAndWrite(expected string, value runtime.Variant) (string, error) {
	if r.compareCalls+1 == r.failOnCall {
		r.compareCalls++
		return "", r.failErr
	}
	return r.versionedHostArgumentReference.CompareAndWrite(expected, value)
}

func TestHostProcedureMixedArrayScalarRollbackContinuesAfterScalarCompensationFailure(t *testing.T) {
	const moduleName = "HostMixedArrayScalarRollbackFailure"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	array := &versionedHostArrayTestReference{
		identity: "mixed-rollback-array",
		value: arrayValue,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		version: "v1",
	}
	rollbackFailure := errors.New("scalar compensation conflict")
	second := &failOnVersionedScalarCompareCallReference{
		versionedHostArgumentReference: &versionedHostArgumentReference{value: runtime.Long(20)},
		failOnCall: 2,
		failErr: errors.Join(ErrHostArgumentVersionConflict, rollbackFailure),
	}
	thirdPanic := errors.New("third scalar published then panicked")
	third := &panicAfterVersionedScalarWriteReference{
		versionedHostArgumentReference: &versionedHostArgumentReference{value: runtime.Long(30)},
		panicValue: thirdPanic,
	}
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "third", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "values(0) = values(0) + 1: second = second + 1: third = third + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: array},
		{Value: runtime.Long(20), Reference: second},
		{Value: runtime.Long(30), Reference: third},
	})
	if invokeErr == nil {
		t.Fatal("expected third scalar CAS panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(invokeErr, &writeErr) || writeErr.InputIndex != 3 {
		t.Fatalf("write error = %#v, want primary failure at third argument", writeErr)
	}
	if !errors.Is(invokeErr, thirdPanic) || !errors.Is(invokeErr, rollbackFailure) {
		t.Fatalf("aggregate error lost primary panic or scalar compensation failure: %v", invokeErr)
	}
	if len(writeErr.RollbackErrors) != 2 {
		t.Fatalf("rollback errors = %#v, want uncertain third scalar plus failed second scalar compensation", writeErr.RollbackErrors)
	}
	if got := []int{writeErr.RollbackErrors[0].InputIndex, writeErr.RollbackErrors[1].InputIndex}; !reflect.DeepEqual(got, []int{3, 2}) {
		t.Fatalf("rollback error order = %v, want reverse commit order [3 2]", got)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("unknown third scalar and failed second scalar compensation must mark storage inconsistent")
	}

	// A failed scalar compensation must not short-circuit restoration of the
	// earlier array. The array must use its post-commit version token.
	if array.compareCalls != 2 || array.version != "v1-next-next" {
		t.Fatalf("array CAS/version = %d/%q, want commit plus compensation", array.compareCalls, array.version)
	}
	arrayBounds, boundsErr := array.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(arrayBounds, bounds) {
		t.Fatalf("array bounds after compensation = %#v, %v; want original %#v", arrayBounds, boundsErr, bounds)
	}
	arrayElement, readErr := array.value.ArrayAt([]int64{0})
	if readErr != nil {
		t.Fatalf("read compensated array: %v", readErr)
	}
	if got, _ := arrayElement.Int64(); got != 10 {
		t.Fatalf("array value after compensation = %d, want 10", got)
	}
	if second.compareCalls != 2 || second.writes != 1 {
		t.Fatalf("second scalar CAS/writes = %d/%d, want successful commit and failed compensation", second.compareCalls, second.writes)
	}
	if got, _ := second.value.Int64(); got != 21 {
		t.Fatalf("second scalar after failed compensation = %d, want committed value 21", got)
	}
	if third.compareCalls != 1 || third.writes != 1 {
		t.Fatalf("third scalar CAS/writes = %d/%d, want one unknown publication", third.compareCalls, third.writes)
	}
	if got, _ := third.value.Int64(); got != 31 {
		t.Fatalf("third scalar after unknown commit = %d, want published value 31", got)
	}
}
