package interpreter

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type transactionalHostScalarReference struct {
	identity string
	value runtime.Variant
	reads int
	writes int
	failAt map[int]error
	panicAt map[int]any
	events *[]string
	name string
}

func (r *transactionalHostScalarReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *transactionalHostScalarReference) Write(value runtime.Variant) error {
	r.writes++
	*r.events = append(*r.events, fmt.Sprintf("%s:%d", r.name, r.writes))
	if err := r.failAt[r.writes]; err != nil {
		return err
	}
	r.value = value.Clone()
	if panicValue, ok := r.panicAt[r.writes]; ok {
		panic(panicValue)
	}
	return nil
}

func (r *transactionalHostScalarReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func TestHostProcedureWriteFailureRollsBackInReverseOrderAndAggregatesFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostWriteRollbackOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: second = second + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	writeFailure := errors.New("second commit failed")
	firstRollbackFailure := errors.New("first rollback failed")
	secondRollbackFailure := errors.New("second rollback failed")
	events := make([]string, 0, 4)
	first := &transactionalHostScalarReference{
		identity: "first-location", name: "first", events: &events,
		value: runtime.Long(1),
		failAt: map[int]error{2: firstRollbackFailure},
	}
	second := &transactionalHostScalarReference{
		identity: "second-location", name: "second", events: &events,
		value: runtime.Long(2),
		failAt: map[int]error{1: writeFailure, 2: secondRollbackFailure},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostWriteRollbackOrder", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected second Host write to fail")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 2 || !errors.Is(err, writeFailure) {
		t.Fatalf("write error = %#v; want primary failure at argument 2", writeErr)
	}
	if len(writeErr.RollbackErrors) != 2 {
		t.Fatalf("rollback failures = %d, want 2: %#v", len(writeErr.RollbackErrors), writeErr.RollbackErrors)
	}
	if !errors.Is(err, firstRollbackFailure) || !errors.Is(err, secondRollbackFailure) {
		t.Fatal("aggregate error chain does not expose both rollback failures")
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("failed compensating writes must report potentially inconsistent Host storage")
	}
	wantEvents := []string{"first:1", "second:1", "second:2", "first:2"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("Host write order = %#v, want %#v", events, wantEvents)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first Host value = %d; failed rollback should leave committed value 11", got)
	}
	if got, _ := second.value.Int64(); got != 2 {
		t.Fatalf("second Host value = %d; failed write did not mutate storage", got)
	}
	if first.writes != 2 || second.writes != 2 {
		t.Fatalf("Host writes first/second = %d/%d, want 2/2", first.writes, second.writes)
	}
}


func newHostArrayRollbackFixture(t *testing.T, moduleName string) (*EvaluationContext, *hostArrayLifecycleTestReference, *transactionalHostScalarReference) {
	t.Helper()
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeThenTouch", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{-1}, runtime.Long(11)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(22)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(33)); err != nil {
		t.Fatal(err)
	}
	arrayRef := &hostArrayLifecycleTestReference{
		identity: "transaction-array-" + moduleName,
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	events := make([]string, 0, 4)
	markerRef := &transactionalHostScalarReference{
		identity: "transaction-marker-" + moduleName,
		value: runtime.Long(5),
		failAt: map[int]error{},
		events: &events,
		name: "marker",
	}
	return ctx, arrayRef, markerRef
}

func assertHostArrayRestored(t *testing.T, reference *hostArrayLifecycleTestReference) {
	t.Helper()
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	bounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read restored array bounds: %v", err)
	}
	if !reflect.DeepEqual(bounds, wantBounds) {
		t.Fatalf("restored array bounds = %#v, want %#v", bounds, wantBounds)
	}
	if !reflect.DeepEqual(reference.metadata.Bounds, wantBounds) {
		t.Fatalf("restored metadata bounds = %#v, want %#v", reference.metadata.Bounds, wantBounds)
	}
	for index, want := range map[int64]int64{-1: 11, 0: 22, 1: 33} {
		value, getErr := reference.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read restored element %d: %v", index, getErr)
		}
		got, numberErr := value.Int64()
		if numberErr != nil || got != want {
			t.Fatalf("restored element %d = %v, %v; want %d", index, value, numberErr, want)
		}
	}
}

func TestHostProcedureArrayReDimMetadataRollsBackAfterLaterArgumentWriteFailure(t *testing.T) {
	ctx, arrayRef, markerRef := newHostArrayRollbackFixture(t, "HostArrayRollbackAfterLaterFailure")
	markerRef.failAt[1] = errors.New("marker write failed")
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayRollbackAfterLaterFailure", "ResizeThenTouch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: arrayRef},
		{Value: runtime.Empty(), Reference: markerRef},
	})
	if err == nil {
		t.Fatal("expected later scalar Host write to fail")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 2 {
		t.Fatalf("write error = %#v, want failure at argument 2: %v", writeErr, err)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatalf("successful rollback reported inconsistent storage: %#v", writeErr.RollbackErrors)
	}
	if arrayRef.reads != 1 || arrayRef.writes != 2 {
		t.Fatalf("array reads/writes = %d/%d, want 1/2 (commit and rollback)", arrayRef.reads, arrayRef.writes)
	}
	assertHostArrayRestored(t, arrayRef)
	if got, _ := markerRef.value.Int64(); got != 5 {
		t.Fatalf("marker after failed commit = %d, want original 5", got)
	}
	if markerRef.writes != 2 {
		t.Fatalf("marker writes = %d, want failed write plus compensating write", markerRef.writes)
	}
}

func TestHostProcedureArrayPartialWriteFailureRestoresValueAndMetadata(t *testing.T) {
	ctx, arrayRef, markerRef := newHostArrayRollbackFixture(t, "HostArrayPartialWriteFailure")
	arrayRef.failAfterWrites = map[int]bool{1: true}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayPartialWriteFailure", "ResizeThenTouch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: arrayRef},
		{Value: runtime.Empty(), Reference: markerRef},
	})
	if err == nil {
		t.Fatal("expected Host array write to fail after mutation")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 1 {
		t.Fatalf("write error = %#v, want failure at argument 1: %v", writeErr, err)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatalf("successful array compensation reported inconsistent storage: %#v", writeErr.RollbackErrors)
	}
	if arrayRef.reads != 1 || arrayRef.writes != 2 {
		t.Fatalf("array reads/writes = %d/%d, want 1/2", arrayRef.reads, arrayRef.writes)
	}
	assertHostArrayRestored(t, arrayRef)
	if markerRef.writes != 0 {
		t.Fatalf("later marker was written %d times after first-stage failure; want 0", markerRef.writes)
	}
}


type transactionalHostArrayAliasReference struct {
	storage *hostArrayLifecycleTestReference
	identity string
	arrayIdentity string
	identityCalls int
	metadataCalls int
	readCalls int
	writeCalls int
}

func (r *transactionalHostArrayAliasReference) Read() (runtime.Variant, error) {
	r.readCalls++
	return r.storage.Read()
}

func (r *transactionalHostArrayAliasReference) Write(value runtime.Variant) error {
	r.writeCalls++
	return r.storage.Write(value)
}

func (r *transactionalHostArrayAliasReference) ArgumentReferenceIdentity() string {
	r.identityCalls++
	return r.identity
}

func (r *transactionalHostArrayAliasReference) ArrayStorageIdentity() string {
	return r.arrayIdentity
}

func (r *transactionalHostArrayAliasReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	r.metadataCalls++
	return r.storage.ArrayMetadata()
}

func TestHostProcedureDistinctArrayAliasWrappersReDimAndWriteBackOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayDistinctAliasWrappers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeThroughAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): second(3) = second(3) + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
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
	storage := &hostArrayLifecycleTestReference{
		identity: "distinct-wrapper-array-storage",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	first := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}
	second := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayDistinctAliasWrappers", "ResizeThroughAlias", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke with distinct wrappers for one Host array: %v", err)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("shared Host array reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	if first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("ByRef identity calls = %d/%d, want 1/1", first.identityCalls, second.identityCalls)
	}
	if first.metadataCalls+second.metadataCalls != 1 {
		t.Fatalf("opt-in metadata calls = %d/%d, want exactly one shared snapshot", first.metadataCalls, second.metadataCalls)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotBounds, wantBounds) || !reflect.DeepEqual(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("Host bounds/value metadata = %#v/%#v, want %#v", gotBounds, storage.metadata.Bounds, wantBounds)
	}
	for index, want := range map[int64]int64{0: 10, 1: 20, 3: 1} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read Host array(%d): %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host array(%d) = %v, %v; want %d", index, got, numberErr, want)
		}
	}
	if len(updated) != 2 {
		t.Fatalf("updated arguments = %d, want 2", len(updated))
	}
	for i := range updated {
		if updated[i].Value.Kind() != runtime.ArrayKind {
			t.Fatalf("updated alias %d kind = %s, want Array", i, updated[i].Value.Kind())
		}
		bounds, boundsErr := updated[i].Value.ArrayBounds()
		if boundsErr != nil || !reflect.DeepEqual(bounds, wantBounds) {
			t.Fatalf("updated alias %d bounds = %#v, %v; want %#v", i, bounds, boundsErr, wantBounds)
		}
		value, valueErr := updated[i].Value.ArrayAt([]int64{3})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		if number, numberErr := value.Int64(); numberErr != nil || number != 1 {
			t.Fatalf("updated alias %d element 3 = %v, %v; want 1", i, value, numberErr)
		}
	}
}


func TestHostProcedureDistinctArrayAliasWrappersPartialWriteAndRollbackFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayDistinctAliasRollbackFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeThroughAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): second(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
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
	storage := &hostArrayLifecycleTestReference{
		identity: "distinct-wrapper-rollback-storage",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
		// The first write mutates the Host value and metadata before returning
		// an error. The compensating write then fails before restoring storage.
		failAfterWrites: map[int]bool{1: true},
		failWrites: map[int]bool{2: true},
	}
	first := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}
	second := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayDistinctAliasRollbackFailure", "ResizeThroughAlias", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected partial Host write and compensating rollback to fail")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 1 {
		t.Fatalf("primary failure input index = %d, want 1", writeErr.InputIndex)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one failure for shared input 1", writeErr.RollbackErrors)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("failed compensating write must report potentially inconsistent Host storage")
	}
	if !strings.Contains(err.Error(), "injected Host array write failure after mutation") ||
		!strings.Contains(err.Error(), "injected Host array write failure") {
		t.Fatalf("aggregate error does not expose both write and rollback failures: %v", err)
	}
	if storage.reads != 1 || storage.writes != 2 {
		t.Fatalf("physical Host storage reads/writes = %d/%d, want 1/2 (commit + one compensation)", storage.reads, storage.writes)
	}
	if first.readCalls != 1 || first.writeCalls != 2 || second.readCalls != 0 || second.writeCalls != 0 {
		t.Fatalf("wrapper calls first read/write=%d/%d second=%d/%d; want first 1/2 and second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
	}
	if first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("ByRef identity calls = %d/%d, want 1/1", first.identityCalls, second.identityCalls)
	}
	if first.metadataCalls+second.metadataCalls != 1 {
		t.Fatalf("metadata calls = %d/%d, want one shared metadata snapshot", first.metadataCalls, second.metadataCalls)
	}
	// The failed rollback is deliberately non-mutating: the partial commit and
	// its updated metadata remain visible, and the error reports that risk.
	gotBounds, boundsErr := storage.value.ArrayBounds()
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, wantBounds) ||
		!reflect.DeepEqual(storage.metadata.Bounds, wantBounds) {
		t.Fatalf("Host bounds after failed rollback = %#v / %#v, %v; want %#v", gotBounds, storage.metadata.Bounds, boundsErr, wantBounds)
	}
	for index, want := range map[int64]int64{0: 10, 1: 20, 3: 44} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read partially committed Host element %d: %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host element %d after failed rollback = %v, %v; want %d", index, got, numberErr, want)
		}
	}
}


func TestHostProcedureDistinctArrayAliasWrappersPartialWriteAndRollbackSuccess(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayDistinctAliasRollbackSuccess",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeThroughAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve first(-1 To 3): second(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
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
	storage := &hostArrayLifecycleTestReference{
		identity: "distinct-wrapper-rollback-success-storage",
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
			ElementTypeIdentity: "host-long-declaration-v1",
		},
		// The initial commit mutates both the value and every declaration
		// metadata field before failing. The compensating write restores them.
		failAfterWrites: map[int]bool{1: true},
		metadataAfterWrite: map[int]runtime.ArrayArgumentMetadata{
			1: {
				ElementDefault: runtime.Long(99),
				Fixed: true,
				Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 3}},
				ElementTypeIdentity: "mutated-element-type",
				ObjectTypeName: "MutatedObject",
				ObjectTypeIdentity: "mutated-object-identity",
			},
			2: {
				ElementDefault: runtime.Long(0),
				Bounds: bounds,
				ElementTypeIdentity: "host-long-declaration-v1",
			},
		},
	}
	first := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}
	second := &transactionalHostArrayAliasReference{
		storage: storage,
		identity: storage.identity,
		arrayIdentity: storage.identity,
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayDistinctAliasRollbackSuccess", "ResizeThroughAlias", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected initial Host write to fail after partial mutation")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 1 {
		t.Fatalf("primary failure input index = %d, want 1", writeErr.InputIndex)
	}
	if len(writeErr.RollbackErrors) != 0 {
		t.Fatalf("rollback errors = %#v, want none after successful compensation", writeErr.RollbackErrors)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatal("successful compensating write must report consistent Host storage")
	}
	if !strings.Contains(err.Error(), "injected Host array write failure after mutation") {
		t.Fatalf("primary partial-write failure missing from error: %v", err)
	}
	if storage.reads != 1 || storage.writes != 2 {
		t.Fatalf("physical Host storage reads/writes = %d/%d, want 1/2", storage.reads, storage.writes)
	}
	if first.readCalls != 1 || first.writeCalls != 2 || second.readCalls != 0 || second.writeCalls != 0 {
		t.Fatalf("wrapper calls first read/write=%d/%d second=%d/%d; want first 1/2 and second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
	}
	if first.identityCalls != 1 || second.identityCalls != 1 {
		t.Fatalf("ByRef identity calls = %d/%d, want 1/1", first.identityCalls, second.identityCalls)
	}
	if first.metadataCalls+second.metadataCalls != 1 {
		t.Fatalf("metadata calls = %d/%d, want one shared metadata snapshot", first.metadataCalls, second.metadataCalls)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("restored Host array bounds = %#v, %v; want %#v", gotBounds, boundsErr, wantBounds)
	}
	for index, want := range map[int64]int64{0: 10, 1: 20} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read restored Host array element %d: %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("restored Host array element %d = %v, %v; want %d", index, got, numberErr, want)
		}
	}
	wantMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: wantBounds,
		ElementTypeIdentity: "host-long-declaration-v1",
	}
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("restored Host array metadata = %#v, want %#v", storage.metadata, wantMetadata)
	}

}


func TestHostProcedureSuccessfulReDimPreserveKeepsArrayDeclarationMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayMetadataAfterSuccessfulReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: initialBounds,
		ElementTypeIdentity: "host-long-declaration-v1",
	}
	storage := &hostArrayLifecycleTestReference{
		identity: "successful-redim-metadata-storage",
		value: value,
		metadata: initialMetadata.Clone(),
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostArrayMetadataAfterSuccessfulReDim", "Resize", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("invoke procedure with successful ReDim Preserve: %v", err)
	}
	if storage.reads != 1 || storage.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
	}
	wantBounds := []runtime.ArrayBound{{Lower: -1, Upper: 3}}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, wantBounds) {
		t.Fatalf("Host value bounds = %#v, %v; want %#v", gotBounds, boundsErr, wantBounds)
	}
	wantMetadata := initialMetadata.Clone()
	wantMetadata.Bounds = wantBounds
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata after successful ReDim = %#v, want %#v", storage.metadata, wantMetadata)
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind {
		t.Fatalf("updated Host arguments = %#v, want one array value", updated)
	}
	updatedBounds, updatedBoundsErr := updated[0].Value.ArrayBounds()
	if updatedBoundsErr != nil || !reflect.DeepEqual(updatedBounds, wantBounds) {
		t.Fatalf("updated argument bounds = %#v, %v; want %#v", updatedBounds, updatedBoundsErr, wantBounds)
	}
	for index, want := range map[int64]int64{0: 10, 1: 20, 3: 44} {
		got, getErr := storage.value.ArrayAt([]int64{index})
		if getErr != nil {
			t.Fatalf("read Host array element %d: %v", index, getErr)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("Host array element %d = %v, %v; want %d", index, got, numberErr, want)
		}
	}

	// A second call must be able to preflight the newly written declaration
	// metadata without observing a stale pre-ReDim snapshot.
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayMetadataAfterSuccessfulReDim", "Resize", []HostCallArgument{
		{Value: runtime.Empty(), Reference: storage},
	})
	if err != nil {
		t.Fatalf("second invocation with resized Host array metadata: %v", err)
	}
	if storage.reads != 2 || storage.writes != 2 {
		t.Fatalf("Host reads/writes after second invocation = %d/%d, want 2/2", storage.reads, storage.writes)
	}
	if !reflect.DeepEqual(storage.metadata, wantMetadata) {
		t.Fatalf("Host metadata after second invocation = %#v, want %#v", storage.metadata, wantMetadata)
	}
}


func TestHostProcedureTypedArrayAliasesInvokeAndWriteBackOnce(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "HostTypedAlias" + kind,
				Kind: ast.StandardModule,
			}
			var typeRef *ast.TypeReference
			var body string
			if kind == "Enum" {
				module.Declarations = []ast.Declaration{
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				}
				typeRef = &ast.TypeReference{Name: "Mode"}
				body = "second(1) = 2"
			} else {
				module.Declarations = []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				}
				typeRef = udtType("Record")
				body = "second(1).Value = 77"
			}
			module.Declarations = append(module.Declarations, procedure("MutateAlias", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: typeRef, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: typeRef, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, body))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(module.Name)]
			var identity string
			var elementDefault runtime.Variant
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(typeRef)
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
				t.Fatal("typed array declaration identity is empty")
			}
			bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "Enum" {
				initial, tagErr := runtime.Long(1).WithEnumType("Mode", identity)
				if tagErr != nil {
					t.Fatal(tagErr)
				}
				if err := value.SetArrayAt([]int64{0}, initial); err != nil {
					t.Fatal(err)
				}
			} else {
				initial := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(11)})
				if err := value.SetArrayAt([]int64{0}, initial); err != nil {
					t.Fatal(err)
				}
			}
			storage := &hostArrayLifecycleTestReference{
				identity: "typed-alias-" + strings.ToLower(kind),
				value: value,
				metadata: runtime.ArrayArgumentMetadata{
					ElementDefault: elementDefault,
					Bounds: bounds,
					ElementTypeIdentity: identity,
				},
			}
			first := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			second := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}

			_, updated, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "MutateAlias", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
			})
			if err != nil {
				t.Fatalf("invoke aliased %s array parameters: %v", kind, err)
			}
			if storage.reads != 1 || storage.writes != 1 {
				t.Fatalf("physical Host reads/writes = %d/%d, want 1/1", storage.reads, storage.writes)
			}
			if first.readCalls != 1 || first.writeCalls != 1 || second.readCalls != 0 || second.writeCalls != 0 {
				t.Fatalf("wrapper reads/writes first=%d/%d second=%d/%d; want first 1/1 and second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
			}
			if first.metadataCalls+second.metadataCalls != 1 || first.identityCalls != 1 || second.identityCalls != 1 {
				t.Fatalf("metadata/identity sampling = %d; identities=%d/%d, want 1 and 1/1", first.metadataCalls+second.metadataCalls, first.identityCalls, second.identityCalls)
			}
			if len(updated) != 2 {
				t.Fatalf("updated argument count = %d, want 2", len(updated))
			}
			updatedElement, err := updated[0].Value.ArrayAt([]int64{1})
			if err != nil {
				t.Fatal(err)
			}
			if kind == "Enum" {
				name, gotIdentity, tagged := updatedElement.EnumType()
				number, numberErr := updatedElement.Int64()
				if !tagged || !strings.EqualFold(name, "Mode") || gotIdentity != identity || numberErr != nil || number != 2 {
					t.Fatalf("updated Enum element = %v (%q/%q/%v), %v; want Mode identity %q value 2", updatedElement, name, gotIdentity, tagged, numberErr, identity)
				}
			} else {
				name, nameErr := updatedElement.UserDefinedTypeName()
				gotIdentity, identityErr := updatedElement.UserDefinedTypeIdentity()
				field, fieldErr := updatedElement.Field("Value")
				number, numberErr := field.Int64()
				if nameErr != nil || !strings.EqualFold(name, "Record") || identityErr != nil || gotIdentity != identity || fieldErr != nil || numberErr != nil || number != 77 {
					t.Fatalf("updated UDT element = %v, identity=%q/%v, field=%v/%v; want Record identity %q Value=77", updatedElement, gotIdentity, identityErr, field, numberErr, identity)
				}
			}
			if !reflect.DeepEqual(storage.metadata.Bounds, bounds) || storage.metadata.ElementTypeIdentity != identity {
				t.Fatalf("Host metadata changed unexpectedly: %#v", storage.metadata)
			}
		})
	}
}

func TestHostProcedureRejectsVariantAndTypedArrayAliasesBeforeRead(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "HostMixedAlias" + kind, Kind: ast.StandardModule}
			var typed *ast.TypeReference
			var elementDefault runtime.Variant
			var identity string
			if kind == "Enum" {
				module.Declarations = []ast.Declaration{
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				}
				typed = &ast.TypeReference{Name: "Mode"}
			} else {
				module.Declarations = []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				}
				typed = udtType("Record")
			}
			module.Declarations = append(module.Declarations, procedure("RejectMixedAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "untyped", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByRef, IsArray: true},
				{Name: "typed", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "typed(0) = typed(0)"))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(module.Name)]
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(typed)
				var err error
				elementDefault, err = runtime.Long(0).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
			}
			bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			storage := &hostArrayLifecycleTestReference{
				identity: "mixed-alias-" + strings.ToLower(kind),
				value: value,
				metadata: runtime.ArrayArgumentMetadata{ElementDefault: elementDefault, Bounds: bounds, ElementTypeIdentity: identity},
			}
			first := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			second := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "RejectMixedAliases", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
			})
			if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("mixed Variant/%s aliases error = %v, want ErrUnsupportedArgument", kind, err)
			}
			if storage.reads != 0 || storage.writes != 0 || first.readCalls+second.readCalls+first.writeCalls+second.writeCalls != 0 {
				t.Fatalf("mixed aliases reached Host storage: physical reads/writes=%d/%d wrappers=%d/%d/%d/%d", storage.reads, storage.writes, first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
			}
			if first.metadataCalls+second.metadataCalls != 1 {
				t.Fatalf("metadata samples = %d, want one shared preflight snapshot", first.metadataCalls+second.metadataCalls)
			}
		})
	}
}


func TestHostProcedureTypedArrayAliasRollsBackOnceAfterLaterScalarFailure(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "TypedAliasRollback" + kind, Kind: ast.StandardModule}
			var typed *ast.TypeReference
			var body string
			if kind == "Enum" {
				module.Declarations = []ast.Declaration{
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				}
				typed = &ast.TypeReference{Name: "Mode"}
				body = "second(1) = 2: marker = marker + 1"
			} else {
				module.Declarations = []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				}
				typed = udtType("Record")
				body = "second(1).Value = 77: marker = marker + 1"
			}
			module.Declarations = append(module.Declarations, procedure("MutateThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, body))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(module.Name)]
			var identity string
			var elementDefault runtime.Variant
			var originalElement runtime.Variant
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(typed)
				var err error
				elementDefault, err = runtime.Long(0).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
				originalElement, err = runtime.Long(1).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
				originalElement = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(11)})
			}
			bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
			value, err := runtime.ArrayWithBounds(bounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			if err := value.SetArrayAt([]int64{0}, originalElement); err != nil {
				t.Fatal(err)
			}
			if err := value.SetArrayAt([]int64{1}, originalElement); err != nil {
				t.Fatal(err)
			}
			initialMetadata := runtime.ArrayArgumentMetadata{
				ElementDefault: elementDefault.Clone(),
				Bounds: append([]runtime.ArrayBound(nil), bounds...),
				ElementTypeIdentity: identity,
			}
			storage := &hostArrayLifecycleTestReference{
				identity: "typed-alias-rollback-" + strings.ToLower(kind),
				value: value,
				metadata: initialMetadata.Clone(),
			}
			first := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			second := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			markerFailure := errors.New("typed alias later marker write failed")
			events := make([]string, 0, 2)
			marker := &transactionalHostScalarReference{
				identity: "typed-alias-rollback-marker-" + strings.ToLower(kind),
				value: runtime.Long(5),
				failAt: map[int]error{1: markerFailure},
				events: &events,
				name: "marker",
			}

			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "MutateThenFail", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
				{Value: runtime.Empty(), Reference: marker},
			})
			if err == nil {
				t.Fatal("expected later scalar write failure")
			}
			var writeErr *HostArgumentWriteError
			if !errors.As(err, &writeErr) || writeErr.InputIndex != 3 || !errors.Is(err, markerFailure) {
				t.Fatalf("write error = %#v, want marker failure at input 3: %v", writeErr, err)
			}
			if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
				t.Fatalf("successful alias rollback reported inconsistent storage: %#v", writeErr.RollbackErrors)
			}
			if storage.reads != 1 || storage.writes != 2 {
				t.Fatalf("physical array reads/writes = %d/%d, want 1/2 (one commit and one rollback)", storage.reads, storage.writes)
			}
			if first.readCalls != 1 || first.writeCalls != 2 || second.readCalls != 0 || second.writeCalls != 0 {
				t.Fatalf("alias wrapper calls first=%d/%d second=%d/%d, want first 1/2 second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
			}
			if first.metadataCalls+second.metadataCalls != 1 || first.identityCalls != 1 || second.identityCalls != 1 {
				t.Fatalf("metadata/identity calls = %d; identity=%d/%d, want 1 and 1/1", first.metadataCalls+second.metadataCalls, first.identityCalls, second.identityCalls)
			}
			if !reflect.DeepEqual(storage.metadata, initialMetadata) {
				t.Fatalf("array declaration metadata after rollback = %#v, want %#v", storage.metadata, initialMetadata)
			}
			for index := int64(0); index <= 1; index++ {
				got, getErr := storage.value.ArrayAt([]int64{index})
				if getErr != nil {
					t.Fatal(getErr)
				}
				if kind == "Enum" {
					name, gotIdentity, tagged := got.EnumType()
					number, numberErr := got.Int64()
					if !tagged || !strings.EqualFold(name, "Mode") || gotIdentity != identity || numberErr != nil || number != 1 {
						t.Fatalf("restored Enum element %d = %v (%q/%q/%v), %v; want original tagged value", index, got, name, gotIdentity, tagged, numberErr)
					}
				} else {
					name, nameErr := got.UserDefinedTypeName()
					gotIdentity, identityErr := got.UserDefinedTypeIdentity()
					field, fieldErr := got.Field("Value")
					number, numberErr := field.Int64()
					if nameErr != nil || !strings.EqualFold(name, "Record") || identityErr != nil || gotIdentity != identity || fieldErr != nil || numberErr != nil || number != 11 {
						t.Fatalf("restored UDT element %d = %v identity=%q/%v field=%v/%v; want original Value=11", index, got, gotIdentity, identityErr, field, numberErr)
					}
				}
			}
			if got, _ := marker.value.Int64(); got != 5 || marker.writes != 2 {
				t.Fatalf("marker after rollback = %d, writes=%d; want original 5 and failed+compensating writes", got, marker.writes)
			}
		})
	}
}


func TestHostProcedureTypedArrayAliasReDimPreserveRollsBackAfterLaterFailure(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "TypedAliasReDimRollback" + kind, Kind: ast.StandardModule}
			var typed *ast.TypeReference
			var body string
			if kind == "Enum" {
				module.Declarations = []ast.Declaration{
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				}
				typed = &ast.TypeReference{Name: "Mode"}
				body = "ReDim Preserve second(-1 To 2): second(2) = 2: marker = marker + 1"
			} else {
				module.Declarations = []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				}
				typed = udtType("Record")
				body = "ReDim Preserve second(-1 To 2): second(2).Value = 77: marker = marker + 1"
			}
			module.Declarations = append(module.Declarations, procedure("GrowThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, body))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(module.Name)]
			var identity string
			var elementDefault runtime.Variant
			var originalElement runtime.Variant
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(typed)
				var err error
				elementDefault, err = runtime.Long(0).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
				originalElement, err = runtime.Long(1).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
				originalElement = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(11)})
			}
			initialBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
			value, err := runtime.ArrayWithBounds(initialBounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			if err := value.SetArrayAt([]int64{-1}, originalElement); err != nil {
				t.Fatal(err)
			}
			if err := value.SetArrayAt([]int64{0}, originalElement); err != nil {
				t.Fatal(err)
			}
			initialMetadata := runtime.ArrayArgumentMetadata{
				ElementDefault: elementDefault.Clone(),
				Bounds: append([]runtime.ArrayBound(nil), initialBounds...),
				ElementTypeIdentity: identity,
			}
			storage := &hostArrayLifecycleTestReference{
				identity: "typed-alias-redim-rollback-" + strings.ToLower(kind),
				value: value,
				metadata: initialMetadata.Clone(),
			}
			first := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			second := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			markerFailure := errors.New("typed alias ReDim marker write failed")
			events := make([]string, 0, 2)
			marker := &transactionalHostScalarReference{
				identity: "typed-alias-redim-marker-" + strings.ToLower(kind),
				value: runtime.Long(5),
				failAt: map[int]error{1: markerFailure},
				events: &events,
				name: "marker",
			}

			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "GrowThenFail", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
				{Value: runtime.Empty(), Reference: marker},
			})
			if err == nil {
				t.Fatal("expected later scalar write failure after ReDim Preserve")
			}
			var writeErr *HostArgumentWriteError
			if !errors.As(err, &writeErr) || writeErr.InputIndex != 3 || !errors.Is(err, markerFailure) {
				t.Fatalf("write error = %#v, want marker failure at input 3: %v", writeErr, err)
			}
			if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
				t.Fatalf("successful ReDim alias rollback reported inconsistent storage: %#v", writeErr.RollbackErrors)
			}
			if storage.reads != 1 || storage.writes != 2 {
				t.Fatalf("physical array reads/writes = %d/%d, want 1/2", storage.reads, storage.writes)
			}
			if first.readCalls != 1 || first.writeCalls != 2 || second.readCalls != 0 || second.writeCalls != 0 {
				t.Fatalf("alias wrapper calls first=%d/%d second=%d/%d, want first 1/2 second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
			}
			if !reflect.DeepEqual(storage.metadata, initialMetadata) {
				t.Fatalf("metadata after ReDim rollback = %#v, want %#v", storage.metadata, initialMetadata)
			}
			gotBounds, boundsErr := storage.value.ArrayBounds()
			if boundsErr != nil || !reflect.DeepEqual(gotBounds, initialBounds) {
				t.Fatalf("bounds after ReDim rollback = %#v, %v; want %#v", gotBounds, boundsErr, initialBounds)
			}
			for _, index := range []int64{-1, 0} {
				got, getErr := storage.value.ArrayAt([]int64{index})
				if getErr != nil {
					t.Fatal(getErr)
				}
				if kind == "Enum" {
					name, gotIdentity, tagged := got.EnumType()
					number, numberErr := got.Int64()
					if !tagged || !strings.EqualFold(name, "Mode") || gotIdentity != identity || numberErr != nil || number != 1 {
						t.Fatalf("restored Enum element %d = %v (%q/%q/%v), %v", index, got, name, gotIdentity, tagged, numberErr)
					}
				} else {
					name, nameErr := got.UserDefinedTypeName()
					gotIdentity, identityErr := got.UserDefinedTypeIdentity()
					field, fieldErr := got.Field("Value")
					number, numberErr := field.Int64()
					if nameErr != nil || !strings.EqualFold(name, "Record") || identityErr != nil || gotIdentity != identity || fieldErr != nil || numberErr != nil || number != 11 {
						t.Fatalf("restored UDT element %d = %v identity=%q/%v field=%v/%v", index, got, gotIdentity, identityErr, field, numberErr)
					}
				}
			}
			if got, _ := marker.value.Int64(); got != 5 || marker.writes != 2 {
				t.Fatalf("marker after rollback = %d, writes=%d; want original 5 and failed+compensating writes", got, marker.writes)
			}
		})
	}
}


func TestHostProcedureLegacyWritePanicAttemptsCurrentLocationCompensation(t *testing.T) {
	const moduleName = "HostLegacyWritePanicCompensation"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 10"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("legacy Host write panicked after mutation")
	events := []string{}
	reference := &transactionalHostScalarReference{
		identity: "legacy-panic-location",
		name: "legacy",
		events: &events,
		value: runtime.Long(7),
		panicAt: map[int]any{1: panicCause},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("expected legacy Host Write panic to be converted to an error")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("invoke error %T, want *HostArgumentWriteError: %v", err, err)
	}
	var panicErr *HostArgumentAdapterPanicError
	if !errors.As(err, &panicErr) || !errors.Is(err, panicCause) {
		t.Fatalf("error chain does not preserve legacy Write panic: %v", err)
	}
	if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
		t.Fatalf("successful best-effort compensation should leave no rollback errors: %#v", writeErr)
	}
	if reference.writes != 2 {
		t.Fatalf("Host Write calls = %d, want failed/panicking write plus compensation", reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 7 {
		t.Fatalf("Host value after compensation = %d, want original 7", got)
	}
}


func TestHostProcedureHandledNestedVBARuntimeErrorCommitsFinalByRefValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostHandledNestedError",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateThenRaise", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1\nErr.Raise 731, \"inner\", \"handled inner failure\""),
			procedure("HandleInnerFailure", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "On Error Resume Next\nMutateThenRaise value\nvalue = value + 10"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 1)
	reference := &transactionalHostScalarReference{
		identity: "handled-nested-error-value",
		name: "value",
		events: &events,
		value: runtime.Long(1),
		failAt: map[int]error{},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "HandleInnerFailure", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("outer VBA procedure handled the inner error; Host invocation should succeed: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 12 {
		t.Fatalf("Host ByRef value = %d, want 12 (inner mutation plus outer continuation)", got)
	}
	if reference.writes != 1 {
		t.Fatalf("Host write count = %d, want one outer-boundary write", reference.writes)
	}
}

func TestHostProcedureUnhandledNestedVBARuntimeErrorDoesNotWriteBackByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostUnhandledNestedError",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateThenRaise", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1\nErr.Raise 732, \"inner\", \"unhandled inner failure\""),
			procedure("ForwardFailure", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "MutateThenRaise value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 1)
	reference := &transactionalHostScalarReference{
		identity: "unhandled-nested-error-value",
		name: "value",
		events: &events,
		value: runtime.Long(5),
		failAt: map[int]error{},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "ForwardFailure", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("unhandled nested VBA error unexpectedly succeeded")
	}
	var writeErr *HostArgumentWriteError
	if errors.As(err, &writeErr) {
		t.Fatalf("VBA execution error was misclassified as Host write-back failure: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 5 {
		t.Fatalf("Host ByRef value = %d, want original 5 because outer Host call failed", got)
	}
	if reference.writes != 0 {
		t.Fatalf("Host write count = %d, want 0 when outer VBA invocation fails", reference.writes)
	}
}


type reentrantHostArgumentReference struct {
	value runtime.Variant
	onRead func() error
	writes int
}

func (r *reentrantHostArgumentReference) Read() (runtime.Variant, error) {
	if r.onRead != nil {
		if err := r.onRead(); err != nil {
			return runtime.Variant{}, err
		}
	}
	return r.value.Clone(), nil
}

func (r *reentrantHostArgumentReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestHostArgumentCallbackCannotReenterSameEvaluationContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostReentrancyGuard",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("NoOp", ast.SubProcedure, nil, nil, ""),
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	var nestedErr error
	reference := &reentrantHostArgumentReference{value: runtime.Long(4)}
	reference.onRead = func() error {
		_, _, nestedErr = ctx.InvokePublicProcedureWithHostArguments(module.Name, "NoOp", nil)
		return nil
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("outer Host invocation failed: %v", err)
	}
	if !errors.Is(nestedErr, ErrHostArgumentInvocationReentrant) {
		t.Fatalf("nested Host invocation error = %v, want ErrHostArgumentInvocationReentrant", nestedErr)
	}
	if got, _ := reference.value.Int64(); got != 5 {
		t.Fatalf("outer Host value = %d, want 5", got)
	}
	if reference.writes != 1 {
		t.Fatalf("outer Host writes = %d, want 1", reference.writes)
	}
	if ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation guard remained active after outer call returned")
	}
}


type panicOnceOnReadHostArgumentReference struct {
	value runtime.Variant
	panicked bool
}

func (r *panicOnceOnReadHostArgumentReference) Read() (runtime.Variant, error) {
	if !r.panicked {
		r.panicked = true
		panic("one-shot Host Read panic")
	}
	return r.value.Clone(), nil
}

func (r *panicOnceOnReadHostArgumentReference) Write(value runtime.Variant) error {
	r.value = value.Clone()
	return nil
}

func TestHostInvocationReentrancyGuardResetsAfterHostCallbackPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostReentrancyPanicReset",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("NoOp", ast.SubProcedure, nil, nil, ""),
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	reference := &panicOnceOnReadHostArgumentReference{value: runtime.Long(8)}
	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Fatal("expected Host Read callback panic")
			}
		}()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments(module.Name, "Mutate", []HostCallArgument{
			{Value: runtime.Empty(), Reference: reference},
		})
	}()
	if ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation guard remained active after callback panic")
	}
	if _, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "NoOp", nil); err != nil {
		t.Fatalf("subsequent Host invocation after panic failed: %v", err)
	}
}


func TestHostArgumentLocationRegistryCanonicalizesAliasesPerInvocation(t *testing.T) {
	registry := newHostArgumentLocationRegistry(4)
	first := &transactionalHostScalarReference{identity: "shared-location"}
	second := &transactionalHostScalarReference{identity: "shared-location"}
	unidentifiedA := &transactionalHostScalarReference{}
	unidentifiedB := &transactionalHostScalarReference{}

	firstLocation := registry.register(0, "shared-location", first)
	aliasLocation := registry.register(1, "shared-location", second)
	unidentifiedLocationA := registry.register(2, "", unidentifiedA)
	unidentifiedLocationB := registry.register(3, "", unidentifiedB)

	if firstLocation != aliasLocation {
		t.Fatal("wrappers with the same non-empty identity did not resolve to one canonical location")
	}
	if firstLocation.key != "identity:shared-location" || firstLocation.reference != first {
		t.Fatalf("canonical location = %#v; want first wrapper and stable identity key", firstLocation)
	}
	if !reflect.DeepEqual(firstLocation.inputIndexes, []int{0, 1}) {
		t.Fatalf("canonical location input indexes = %#v, want [0 1]", firstLocation.inputIndexes)
	}
	if unidentifiedLocationA == unidentifiedLocationB {
		t.Fatal("references without an identity must not be assumed to alias")
	}
	if unidentifiedLocationA.key == unidentifiedLocationB.key {
		t.Fatalf("unidentified location keys collided: %q", unidentifiedLocationA.key)
	}
	if registry.forInput(1) != firstLocation || registry.forInput(3) != unidentifiedLocationB {
		t.Fatal("input-to-location lookup did not preserve canonical grouping")
	}
	if len(registry.locations) != 3 {
		t.Fatalf("unique location count = %d, want 3", len(registry.locations))
	}
}

func TestHostArgumentLocationRegistryDoesNotLeakIdentityAcrossInvocations(t *testing.T) {
	firstInvocation := newHostArgumentLocationRegistry(1)
	secondInvocation := newHostArgumentLocationRegistry(1)
	first := &transactionalHostScalarReference{identity: "reused-token"}
	second := &transactionalHostScalarReference{identity: "reused-token"}

	firstLocation := firstInvocation.register(0, "reused-token", first)
	secondLocation := secondInvocation.register(0, "reused-token", second)
	if firstLocation == secondLocation {
		t.Fatal("separate invocations unexpectedly share a location registry entry")
	}
	if firstLocation.reference != first || secondLocation.reference != second {
		t.Fatal("invocation-local canonical references were mixed")
	}
}

type snapshotIdentityReference struct {
	identity string
	calls int
}

func (r *snapshotIdentityReference) Read() (runtime.Variant, error) { return runtime.Long(1), nil }
func (r *snapshotIdentityReference) Write(runtime.Variant) error { return nil }
func (r *snapshotIdentityReference) ArgumentReferenceIdentity() string {
	r.calls++
	return r.identity
}

func TestSnapshotHostArgumentLocationsSamplesEachByRefIdentityOnce(t *testing.T) {
	first := &snapshotIdentityReference{identity: "shared"}
	second := &snapshotIdentityReference{identity: "shared"}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	supplied := []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	}
	identities, registry, err := snapshotHostArgumentLocations(parameters, supplied, []int{0, 1})
	if err != nil {
		t.Fatalf("snapshot locations: %v", err)
	}
	if identities[0] != "shared" || identities[1] != "shared" {
		t.Fatalf("identities = %#v, want both shared", identities)
	}
	if first.calls != 1 || second.calls != 1 {
		t.Fatalf("identity callback counts = %d/%d, want 1/1", first.calls, second.calls)
	}
	if registry.forInput(0) != registry.forInput(1) {
		t.Fatal("equal stable identities did not resolve to one invocation location")
	}
	if len(registry.locations) != 1 {
		t.Fatalf("unique location count = %d, want 1", len(registry.locations))
	}
}

func TestSnapshotHostArgumentLocationsRejectsNilByRefReference(t *testing.T) {
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByRef}}
	_, _, err := snapshotHostArgumentLocations(parameters, []HostCallArgument{{Value: runtime.Empty()}}, []int{0})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
}


type atomicHostTransactionReference struct {
	coordinator runtime.HostArgumentTransactionCoordinator
	domain string
	location runtime.HostArgumentTransactionLocation
}

func (r *atomicHostTransactionReference) Read() (runtime.Variant, error) {
	return runtime.Empty(), errors.New("legacy Read must not be used by transactional invocation")
}
func (r *atomicHostTransactionReference) Write(runtime.Variant) error {
	return errors.New("legacy Write must not be used by transactional invocation")
}
func (r *atomicHostTransactionReference) ArgumentReferenceIdentity() string {
	return r.location.Identity
}
func (r *atomicHostTransactionReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return runtime.HostArgumentTransactionDescriptor{
		Coordinator: r.coordinator,
		CoordinatorID: r.coordinator.Identity(),
		DomainIdentity: r.domain,
		Location: r.location,
	}, nil
}

type atomicHostTransactionCoordinator struct {
	commitMu sync.Mutex
	values map[string]runtime.Variant
	versions map[string]uint64
	beforeCommit func()
	arrayValues map[string]runtime.Variant
	arrayMetadata map[string]runtime.ArrayArgumentMetadata
	commitErr error
	beginErr error
	panicBeginAfterAllocation bool
	orphanedBeginResources int
	returnTransactionOnBeginError bool
	panicCommit bool
	panicReadCause error
	panicStageCause error
	panicReadArrayCause error
	panicStageArrayCause error
	panicCommitCause error
	panicRollbackCause error
	panicCloseCause error
	readErr error
	stageErr error
	stageErrAt int
	stageCalls int
	stageArrayCalls int
	stagePanicAt int
	stageMutateBeforeFailure bool
	stageArrayMutateBeforeFailure bool
	lastTransaction *atomicHostTransaction
	rollbackErr error
	rollbackPreserveStagingOnFailure bool
	closeErr error
	closeErrs []error
	readArrayErr error
	stageArrayErr error
	panicReadArray bool
	panicStageArray bool
	panicRollback bool
	panicClose bool
	contextValues []any
	cancelAfterStage context.CancelFunc
	rollbackContextErr error
	beginCalls int
	commitCalls int
	rollbackCalls int
	closeCalls int
	lastLocations []string
	lastHandles []any
	operationCalls int
	lastOperation runtime.HostArgumentTransactionOperation
}

type hostTransactionContextKey struct{}

func (c *atomicHostTransactionCoordinator) Identity() string { return "atomic-host-coordinator" }
func (c *atomicHostTransactionCoordinator) BeginOperation(ctx context.Context, domain string, operation runtime.HostArgumentTransactionOperation, locations []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.operationCalls++
	operation.Metadata = append([]byte(nil), operation.Metadata...)
	c.lastOperation = operation
	return c.Begin(ctx, domain, locations)
}

func (c *atomicHostTransactionCoordinator) Begin(ctx context.Context, domain string, locations []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	if domain != "workbook-1" { return nil, fmt.Errorf("unexpected domain %q", domain) }
	c.contextValues = append(c.contextValues, ctx.Value(hostTransactionContextKey{}))
	c.beginCalls++
	if c.versions == nil { c.versions = make(map[string]uint64) }
	staged := make(map[string]runtime.Variant)
	allowed := make(map[string]bool)
	c.lastLocations = c.lastLocations[:0]
	c.lastHandles = c.lastHandles[:0]
	for _, location := range locations {
		allowed[location.Identity] = true
		c.lastLocations = append(c.lastLocations, location.Identity)
		c.lastHandles = append(c.lastHandles, location.Handle)
	}
	snapshotVersions := make(map[string]uint64, len(allowed))
	snapshotValues := make(map[string]runtime.Variant, len(allowed))
	snapshotArrays := make(map[string]runtime.Variant, len(allowed))
	snapshotMetadata := make(map[string]runtime.ArrayArgumentMetadata, len(allowed))
	for identity := range allowed {
		snapshotVersions[identity] = c.versions[identity]
		if value, ok := c.values[identity]; ok { snapshotValues[identity] = value.Clone() }
		if value, ok := c.arrayValues[identity]; ok { snapshotArrays[identity] = value.Clone() }
		if metadata, ok := c.arrayMetadata[identity]; ok { snapshotMetadata[identity] = metadata.Clone() }
	}
	tx := &atomicHostTransaction{owner:c, allowed:allowed, staged:staged, stagedArrays:make(map[string]runtime.Variant), stagedArrayMetadata:make(map[string]runtime.ArrayArgumentMetadata), snapshotVersions:snapshotVersions, snapshotValues:snapshotValues, snapshotArrays:snapshotArrays, snapshotMetadata:snapshotMetadata}
	c.lastTransaction = tx
	if c.panicBeginAfterAllocation {
		// Simulate adapter-owned partial resources whose transaction handle
		// cannot be returned because Begin panics.
		c.orphanedBeginResources++
		panic("Begin panicked after allocating resources")
	}
	if c.beginErr != nil {
		if c.returnTransactionOnBeginError {
			return tx, c.beginErr
		}
		return nil, c.beginErr
	}
	return tx, nil
}

type atomicHostTransaction struct {
	owner *atomicHostTransactionCoordinator
	snapshotVersions map[string]uint64
	snapshotValues map[string]runtime.Variant
	snapshotArrays map[string]runtime.Variant
	snapshotMetadata map[string]runtime.ArrayArgumentMetadata
	allowed map[string]bool
	staged map[string]runtime.Variant
	stagedArrays map[string]runtime.Variant
	stagedArrayMetadata map[string]runtime.ArrayArgumentMetadata
}

func (tx *atomicHostTransaction) Read(ctx context.Context, location runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	tx.owner.contextValues = append(tx.owner.contextValues, ctx.Value(hostTransactionContextKey{}))
	if tx.owner.panicReadCause != nil { panic(tx.owner.panicReadCause) }
	if tx.owner.readErr != nil { return runtime.Variant{}, tx.owner.readErr }
	if !tx.allowed[location.Identity] { return runtime.Variant{}, fmt.Errorf("undeclared location %q", location.Identity) }
	if value, ok := tx.staged[location.Identity]; ok { return value.Clone(), nil }
	if value, ok := tx.snapshotValues[location.Identity]; ok { return value.Clone(), nil }
	return runtime.Variant{}, nil
}
func (tx *atomicHostTransaction) Stage(ctx context.Context, location runtime.HostArgumentTransactionLocation, value runtime.Variant) error {
	tx.owner.contextValues = append(tx.owner.contextValues, ctx.Value(hostTransactionContextKey{}))
	tx.owner.stageCalls++
	if !tx.allowed[location.Identity] { return fmt.Errorf("undeclared location %q", location.Identity) }
	failAt := tx.owner.stageErr != nil && (tx.owner.stageErrAt == 0 || tx.owner.stageCalls == tx.owner.stageErrAt)
	panicAt := tx.owner.panicStageCause != nil && (tx.owner.stagePanicAt == 0 || tx.owner.stageCalls == tx.owner.stagePanicAt)
	if tx.owner.stageMutateBeforeFailure && (failAt || panicAt) {
		tx.staged[location.Identity] = value.Clone()
	}
	if panicAt { panic(tx.owner.panicStageCause) }
	if failAt { return tx.owner.stageErr }
	tx.staged[location.Identity] = value.Clone()
	if tx.owner.cancelAfterStage != nil { tx.owner.cancelAfterStage(); tx.owner.cancelAfterStage = nil }
	return nil
}
func (tx *atomicHostTransaction) ReadArray(_ context.Context, location runtime.HostArgumentTransactionLocation) (runtime.Variant, runtime.ArrayArgumentMetadata, error) {
	if tx.owner.panicReadArrayCause != nil { panic(tx.owner.panicReadArrayCause) }
	if tx.owner.panicReadArray { panic("read array exploded") }
	if !tx.allowed[location.Identity] { return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, fmt.Errorf("undeclared location %q", location.Identity) }
	if tx.owner.readArrayErr != nil { return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, tx.owner.readArrayErr }
	if value, ok := tx.stagedArrays[location.Identity]; ok {
		return value.Clone(), tx.stagedArrayMetadata[location.Identity].Clone(), nil
	}
	value, valueOK := tx.snapshotArrays[location.Identity]
	metadata, metadataOK := tx.snapshotMetadata[location.Identity]
	if !valueOK { value = runtime.Empty() }
	if !metadataOK { metadata = runtime.ArrayArgumentMetadata{} }
	return value.Clone(), metadata.Clone(), nil
}
func (tx *atomicHostTransaction) StageArray(_ context.Context, location runtime.HostArgumentTransactionLocation, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) error {
	tx.owner.stageArrayCalls++
	if !tx.allowed[location.Identity] { return fmt.Errorf("undeclared location %q", location.Identity) }
	if tx.owner.stageArrayMutateBeforeFailure &&
		(tx.owner.stageArrayErr != nil || tx.owner.panicStageArrayCause != nil || tx.owner.panicStageArray) {
		tx.stagedArrays[location.Identity] = value.Clone()
		tx.stagedArrayMetadata[location.Identity] = metadata.Clone()
	}
	if tx.owner.panicStageArrayCause != nil { panic(tx.owner.panicStageArrayCause) }
	if tx.owner.panicStageArray { panic("stage array exploded") }
	if tx.owner.stageArrayErr != nil { return tx.owner.stageArrayErr }
	tx.stagedArrays[location.Identity] = value.Clone()
	tx.stagedArrayMetadata[location.Identity] = metadata.Clone()
	return nil
}
func (tx *atomicHostTransaction) Commit(ctx context.Context) error {
	tx.owner.commitMu.Lock()
	defer tx.owner.commitMu.Unlock()
	tx.owner.contextValues = append(tx.owner.contextValues, ctx.Value(hostTransactionContextKey{}))
	tx.owner.commitCalls++
	if tx.owner.panicCommitCause != nil { panic(tx.owner.panicCommitCause) }
	if tx.owner.panicCommit { panic("commit exploded") }
	if tx.owner.beforeCommit != nil { tx.owner.beforeCommit(); tx.owner.beforeCommit = nil }
	if err := ctx.Err(); err != nil { return err }
	if tx.owner.commitErr != nil { return tx.owner.commitErr }
	for identity := range tx.allowed {
		if tx.owner.versions[identity] != tx.snapshotVersions[identity] {
			return fmt.Errorf("%w at %q: snapshot version %d, current version %d", runtime.ErrHostArgumentTransactionConflict, identity, tx.snapshotVersions[identity], tx.owner.versions[identity])
		}
	}
	for identity, value := range tx.staged { tx.owner.values[identity] = value.Clone(); tx.owner.versions[identity]++ }
	for identity, value := range tx.stagedArrays { tx.owner.arrayValues[identity] = value.Clone(); tx.owner.arrayMetadata[identity] = tx.stagedArrayMetadata[identity].Clone(); tx.owner.versions[identity]++ }
	return nil
}
func (tx *atomicHostTransaction) Rollback(ctx context.Context) error {
	tx.owner.rollbackCalls++
	if tx.owner.panicRollbackCause != nil { panic(tx.owner.panicRollbackCause) }
	if tx.owner.panicRollback { panic("rollback exploded") }
	tx.owner.rollbackContextErr = ctx.Err()
	if tx.owner.rollbackErr != nil && tx.owner.rollbackPreserveStagingOnFailure {
		return tx.owner.rollbackErr
	}
	tx.staged = make(map[string]runtime.Variant)
	tx.stagedArrays = make(map[string]runtime.Variant)
	tx.stagedArrayMetadata = make(map[string]runtime.ArrayArgumentMetadata)
	return tx.owner.rollbackErr
}
func (tx *atomicHostTransaction) Close() error {
	tx.owner.closeCalls++
	if tx.owner.panicCloseCause != nil { panic(tx.owner.panicCloseCause) }
	if tx.owner.panicClose { panic("close exploded") }
	if tx.owner.closeCalls <= len(tx.owner.closeErrs) {
		return tx.owner.closeErrs[tx.owner.closeCalls-1]
	}
	return tx.owner.closeErr
}

type atomicHostTransactionLeaseReference struct {
	*atomicHostTransactionReference
	acquireCalls int
	releaseCalls int
}

func (r *atomicHostTransactionLeaseReference) AcquireArgumentLease() (func() error, error) {
	r.acquireCalls++
	return func() error {
		r.releaseCalls++
		return nil
	}, nil
}

func TestHostProcedureCoordinatorTransactionDoesNotAcquireDuplicateHostLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostAtomicTransactionOwnsIsolation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionLeaseReference{
		atomicHostTransactionReference: &atomicHostTransactionReference{
			coordinator: coordinator,
			domain: "workbook-1",
			location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
		},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostAtomicTransactionOwnsIsolation", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke transaction: %v", err)
	}
	if reference.acquireCalls != 0 || reference.releaseCalls != 0 {
		t.Fatalf("independent lease lifecycle = %d/%d, want 0/0 when coordinator transaction owns isolation", reference.acquireCalls, reference.releaseCalls)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("coordinator lifecycle begin/commit/close = %d/%d/%d, want 1/1/1", coordinator.beginCalls, coordinator.commitCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("committed Host value = %d, want 11", got)
	}
}

func TestAtomicHostTransactionsWithOverlappingLocationsRejectStaleCommit(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
		versions: map[string]uint64{"cell-A1": 1},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}
	firstRaw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
	if err != nil { t.Fatal(err) }
	secondRaw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
	if err != nil { t.Fatal(err) }
	first, second := firstRaw.(*atomicHostTransaction), secondRaw.(*atomicHostTransaction)
	if err := first.Stage(context.Background(), location, runtime.Long(11)); err != nil { t.Fatal(err) }
	if err := second.Stage(context.Background(), location, runtime.Long(12)); err != nil { t.Fatal(err) }
	if err := first.Commit(context.Background()); err != nil { t.Fatalf("first Commit: %v", err) }
	if err := second.Commit(context.Background()); err == nil || !errors.Is(err, runtime.ErrHostArgumentTransactionConflict) {
		t.Fatalf("second Commit error = %v, want stale snapshot conflict", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("final Host value = %d, want first committed value 11", got)
	}
	if coordinator.versions["cell-A1"] != 2 {
		t.Fatalf("final version = %d, want 2", coordinator.versions["cell-A1"])
	}
}

func TestAtomicHostTransactionsWithDisjointLocationsCanBothCommit(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10), "cell-B2": runtime.Long(20)},
		versions: map[string]uint64{"cell-A1": 1, "cell-B2": 4},
	}
	firstLocation := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}
	secondLocation := runtime.HostArgumentTransactionLocation{Identity: "cell-B2", Handle: "opaque:cell-B2"}
	firstRaw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{firstLocation})
	if err != nil { t.Fatal(err) }
	secondRaw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{secondLocation})
	if err != nil { t.Fatal(err) }
	first, second := firstRaw.(*atomicHostTransaction), secondRaw.(*atomicHostTransaction)
	if err := first.Stage(context.Background(), firstLocation, runtime.Long(11)); err != nil { t.Fatal(err) }
	if err := second.Stage(context.Background(), secondLocation, runtime.Long(21)); err != nil { t.Fatal(err) }
	if err := first.Commit(context.Background()); err != nil { t.Fatalf("first Commit: %v", err) }
	if err := second.Commit(context.Background()); err != nil { t.Fatalf("second Commit should not conflict on disjoint location: %v", err) }
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 { t.Fatalf("cell-A1 = %d, want 11", got) }
	if got, _ := coordinator.values["cell-B2"].Int64(); got != 21 { t.Fatalf("cell-B2 = %d, want 21", got) }
	if coordinator.versions["cell-A1"] != 2 || coordinator.versions["cell-B2"] != 5 {
		t.Fatalf("versions = A1:%d B2:%d, want A1:2 B2:5", coordinator.versions["cell-A1"], coordinator.versions["cell-B2"])
	}
}

func TestAtomicHostTransactionUsesBeginSnapshotAndReadYourWrites(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
		versions: map[string]uint64{"cell-A1": 1},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}
	raw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
	if err != nil { t.Fatal(err) }
	tx := raw.(*atomicHostTransaction)
	coordinator.values["cell-A1"] = runtime.Long(99)
	coordinator.versions["cell-A1"]++
	got, err := tx.Read(context.Background(), location)
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 10 { t.Fatalf("snapshot Read = %v, want 10", got) }
	if err := tx.Stage(context.Background(), location, runtime.Long(11)); err != nil { t.Fatal(err) }
	got, err = tx.Read(context.Background(), location)
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 11 { t.Fatalf("read-your-writes = %v, want 11", got) }
}

func TestAtomicHostTransactionConflictDoesNotPartiallyPublishScalarAndArray(t *testing.T) {
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(7)); err != nil { t.Fatal(err) }
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"scalar": runtime.Long(1)},
		arrayValues: map[string]runtime.Variant{"array": array.Clone()},
		arrayMetadata: map[string]runtime.ArrayArgumentMetadata{"array": metadata.Clone()},
		versions: map[string]uint64{"scalar": 1, "array": 1},
	}
	locations := []runtime.HostArgumentTransactionLocation{
		{Identity: "scalar", Handle: "scalar-handle"},
		{Identity: "array", Handle: "array-handle"},
	}
	raw, err := coordinator.Begin(context.Background(), "workbook-1", locations)
	if err != nil { t.Fatal(err) }
	tx := raw.(*atomicHostTransaction)
	if err := tx.Stage(context.Background(), locations[0], runtime.Long(2)); err != nil { t.Fatal(err) }
	changedArray, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 2}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := changedArray.SetArrayAt([]int64{-1}, runtime.Long(88)); err != nil { t.Fatal(err) }
	changedMetadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 2}}}
	if err := tx.StageArray(context.Background(), locations[1], changedArray, changedMetadata); err != nil { t.Fatal(err) }
	coordinator.values["scalar"] = runtime.Long(50)
	coordinator.versions["scalar"]++
	if err := tx.Commit(context.Background()); err == nil || !strings.Contains(err.Error(), "transaction conflict") {
		t.Fatalf("Commit error = %v, want conflict", err)
	}
	if got, _ := coordinator.values["scalar"].Int64(); got != 50 { t.Fatalf("scalar = %d, want competing value 50", got) }
	gotBounds, err := coordinator.arrayValues["array"].ArrayBounds()
	if err != nil { t.Fatal(err) }
	wantBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	if !reflect.DeepEqual(gotBounds, wantBounds) { t.Fatalf("array bounds = %#v, want original %#v", gotBounds, wantBounds) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array"].Bounds, wantBounds) {
		t.Fatalf("array metadata bounds = %#v, want original %#v", coordinator.arrayMetadata["array"].Bounds, wantBounds)
	}
	value, err := coordinator.arrayValues["array"].ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if number, _ := value.Int64(); number != 7 { t.Fatalf("array value = %v, want original 7", value) }
}

func TestHostProcedureRejectsCommitWhenHostLocationChangesAfterSnapshot(t *testing.T) {
	const moduleName = "HostAtomicTransactionVersionConflict"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("IncrementBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1: second = second + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10), "cell-B2": runtime.Long(20)},
		versions: map[string]uint64{"cell-A1": 1, "cell-B2": 1},
	}
	coordinator.beforeCommit = func() {
		// Simulate a competing Host writer after Begin captured its snapshot.
		coordinator.values["cell-B2"] = runtime.Long(99)
		coordinator.versions["cell-B2"]++
	}
	first := &atomicHostTransactionReference{
		coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	second := &atomicHostTransactionReference{
		coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B2", Handle: "opaque:cell-B2"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "IncrementBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "transaction conflict") {
		t.Fatalf("invoke error = %v, want transaction conflict", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitFailed || !outcome.CommitAttempted ||
		outcome.CommitSucceeded || outcome.CommitOutcomeUnknown || outcome.CommitError == nil ||
		!errors.Is(outcome.CommitError, runtime.ErrHostArgumentTransactionConflict) {
		t.Fatalf("conflict outcome = %#v, want definite CommitFailed conflict", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil ||
		!outcome.CloseAttempted || !outcome.CloseSucceeded || outcome.CloseError != nil {
		t.Fatalf("conflict cleanup outcome = %#v, want no rollback after Commit attempt and successful Close", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("unconflicted Host value = %d, want unchanged 10 (no partial commit)", got)
	}
	if got, _ := coordinator.values["cell-B2"].Int64(); got != 99 {
		t.Fatalf("conflicting Host value = %d, want competing writer value 99", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1 (no rollback after a Commit attempt)",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostProcedurePreservesCommittedHostValuesWhenCloseFails(t *testing.T) {
	const moduleName = "HostTransactionCloseAfterCommitFailure"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	closeErr := errors.New("transaction close failed after commit")
	retryErr := errors.New("transaction close retry still busy")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		closeErrs: []error{closeErr, retryErr},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, closeErr) { t.Fatalf("invoke error = %v, want Close error", err) }
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitted || !outcome.CommitAttempted || !outcome.CommitSucceeded || outcome.CommitOutcomeUnknown {
		t.Fatalf("transaction outcome = %#v, want committed state despite Close failure", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil ||
		!outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closeErr) {
		t.Fatalf("cleanup outcome = %#v, want no Rollback and recorded Close failure", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 41 {
		t.Fatalf("Host value = %d, want committed value 41 despite Close failure", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}

	// The failed Close is transferred to EvaluationContext. Repeated retries
	// must eventually release the same handle without changing the committed
	// publication outcome or attempting Commit/Rollback again.
	if err := evaluation.Close(); !errors.Is(err, retryErr) {
		t.Fatalf("first EvaluationContext.Close retry = %v, want retained cleanup failure", err)
	}
	if evaluation.closed || len(evaluation.pendingTransactionCleanup) != 1 {
		t.Fatalf("failed cleanup retry state: closed=%v pending transactions=%d, want false/1", evaluation.closed, len(evaluation.pendingTransactionCleanup))
	}
	if coordinator.closeCalls != 2 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 {
		t.Fatalf("lifecycle after failed cleanup retry = Close/Commit/Rollback %d/%d/%d, want 2/1/0", coordinator.closeCalls, coordinator.commitCalls, coordinator.rollbackCalls)
	}

	if err := evaluation.Close(); err != nil {
		t.Fatalf("second EvaluationContext.Close retry should release retained handle: %v", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 3 {
		t.Fatalf("lifecycle after successful retry = %d/%d/%d/%d, want 1/1/0/3", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 41 {
		t.Fatalf("Host value after cleanup retry = %d, want committed value 41", got)
	}
	if !evaluation.closed || len(evaluation.pendingTransactionCleanup) != 0 {
		t.Fatalf("context cleanup state: closed=%v pending transactions=%d, want true/0", evaluation.closed, len(evaluation.pendingTransactionCleanup))
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateCommitted || transactionErr.Outcome.CloseSucceeded || !errors.Is(transactionErr.Outcome.CloseError, closeErr) {
		t.Fatalf("original invocation outcome changed after cleanup retries: %#v", transactionErr.Outcome)
	}
}

func TestHostArgumentTransactionScopeRejectsAccessAfterClose(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(1)},
		arrayValues: make(map[string]runtime.Variant),
		arrayMetadata: make(map[string]runtime.ArrayArgumentMetadata),
	}
	tx := &atomicHostTransaction{
		owner: coordinator,
		allowed: map[string]bool{"cell-A1": true},
		staged: make(map[string]runtime.Variant),
		stagedArrays: make(map[string]runtime.Variant),
		stagedArrayMetadata: make(map[string]runtime.ArrayArgumentMetadata),
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		locations: map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "cell-A1", Handle: "opaque:cell-A1"}},
	}
	if err := scope.close(); err != nil { t.Fatalf("close: %v", err) }
	if _, err := scope.read(0); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("Read after Close error = %v, want invalid-state error", err)
	}
	if _, _, err := scope.readArray(0); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("ReadArray after Close error = %v, want invalid-state error", err)
	}
	if err := scope.stage(0, runtime.Long(2)); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("Stage after Close error = %v, want invalid-state error", err)
	}
	if err := scope.stageArray(0, runtime.Long(2), runtime.ArrayArgumentMetadata{}); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("StageArray after Close error = %v, want invalid-state error", err)
	}
	if len(tx.staged) != 0 || len(tx.stagedArrays) != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("post-close adapter mutation: staged=%v stagedArrays=%v closeCalls=%d", tx.staged, tx.stagedArrays, coordinator.closeCalls)
	}
}

func TestHostArgumentTransactionScopeEnforcesTerminalStateTransitions(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{values: map[string]runtime.Variant{"cell-A1": runtime.Long(1)}}
	tx := &atomicHostTransaction{owner: coordinator, allowed: map[string]bool{"cell-A1": true}, staged: make(map[string]runtime.Variant), stagedArrays: make(map[string]runtime.Variant), stagedArrayMetadata: make(map[string]runtime.ArrayArgumentMetadata)}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		locations: map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "cell-A1", Handle: "opaque:cell-A1"}},
	}
	if err := scope.rollback(); err != nil { t.Fatalf("first rollback: %v", err) }
	if err := scope.rollback(); err != nil { t.Fatalf("repeated rollback should be idempotent: %v", err) }
	if coordinator.rollbackCalls != 1 { t.Fatalf("rollback calls = %d, want 1", coordinator.rollbackCalls) }
	if err := scope.commit(); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("Commit after Rollback error = %v, want invalid-state error", err)
	}
	if err := scope.close(); err != nil { t.Fatalf("first Close: %v", err) }
	if err := scope.close(); err != nil { t.Fatalf("repeated Close should be idempotent: %v", err) }
	if coordinator.closeCalls != 1 { t.Fatalf("Close calls = %d, want 1", coordinator.closeCalls) }

	closedScope := &hostArgumentTransactionScope{ctx: context.Background(), transaction: tx}
	if err := closedScope.close(); err != nil { t.Fatalf("close active scope: %v", err) }
	if err := closedScope.commit(); err == nil || !strings.Contains(err.Error(), "invalid in state") {
		t.Fatalf("Commit after Close error = %v, want invalid-state error", err)
	}
}

func TestHostProcedureClosesPartiallyInitializedTransactionWhenBeginReturnsError(t *testing.T) {
	const moduleName = "HostAtomicBeginPartialFailure"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	beginErr := errors.New("begin initialization failed")
	partialCloseErr := errors.New("partial transaction Close failed")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(12)},
		beginErr: beginErr,
		returnTransactionOnBeginError: true,
		closeErrs: []error{partialCloseErr, nil},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, beginErr) {
		t.Fatalf("Begin error = %v, want wrapped original error", err)
	}
	if coordinator.beginCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("partial Begin lifecycle begin/rollback/close = %d/%d/%d, want 1/0/1", coordinator.beginCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if !errors.Is(err, partialCloseErr) {
		t.Fatalf("Begin error chain = %v, want partial-handle Close failure", err)
	}
	if len(evaluation.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want 1", len(evaluation.pendingTransactionCleanup))
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 12 {
		t.Fatalf("Host value = %d, want unchanged 12", got)
	}
	if closeErr := evaluation.Close(); closeErr != nil {
		t.Fatalf("context Close should retry partial Begin handle cleanup: %v", closeErr)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("partial transaction Close calls = %d, want failed initial Close plus successful context retry", coordinator.closeCalls)
	}
}

type panicOnceCloseHostTransaction struct {
	runtime.HostArgumentTransaction
	panicCause error
	panicked   bool
}

func (tx *panicOnceCloseHostTransaction) Close() error {
	if !tx.panicked {
		tx.panicked = true
		panic(tx.panicCause)
	}
	return tx.HostArgumentTransaction.Close()
}

type partialBeginPanicCloseCoordinator struct {
	*atomicHostTransactionCoordinator
	panicCause error
}

func (c *partialBeginPanicCloseCoordinator) Begin(ctx context.Context, domain string, locations []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	tx, err := c.atomicHostTransactionCoordinator.Begin(ctx, domain, locations)
	if tx == nil {
		return nil, err
	}
	return &panicOnceCloseHostTransaction{
		HostArgumentTransaction: tx,
		panicCause:              c.panicCause,
	}, err
}

func TestHostProcedureRetainsPartiallyInitializedTransactionWhenClosePanics(t *testing.T) {
	const moduleName = "HostAtomicBeginPartialClosePanic"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	beginErr := errors.New("partial Begin initialization failed")
	closePanic := errors.New("partial Begin Close panic")
	retryCloseErr := errors.New("partial Begin Close retry failed")
	base := &atomicHostTransactionCoordinator{
		values:                        map[string]runtime.Variant{"cell-A1": runtime.Long(41)},
		beginErr:                      beginErr,
		returnTransactionOnBeginError: true,
		// The wrapper panics on its first Close attempt without delegating, so
		// the underlying coordinator only observes the teardown retries.
		closeErrs: []error{retryCloseErr, nil},
	}
	coordinator := &partialBeginPanicCloseCoordinator{
		atomicHostTransactionCoordinator: base,
		panicCause:                       closePanic,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain:      "workbook-1",
		location: runtime.HostArgumentTransactionLocation{
			Identity: "cell-A1",
			Handle:   "opaque:cell-A1",
		},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, beginErr) {
		t.Fatalf("invocation error = %v, want original Begin error", err)
	}
	if !errors.Is(err, closePanic) {
		t.Fatalf("invocation error = %v, want Close panic cause", err)
	}
	if base.beginCalls != 1 || base.rollbackCalls != 0 || base.closeCalls != 0 {
		t.Fatalf("Begin/Rollback/Close = %d/%d/%d, want 1/0/0 because the wrapper panics before delegating Close",
			base.beginCalls, base.rollbackCalls, base.closeCalls)
	}
	if len(evaluation.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want 1", len(evaluation.pendingTransactionCleanup))
	}
	if got, _ := base.values["cell-A1"].Int64(); got != 41 {
		t.Fatalf("Host value = %d, want unchanged 41", got)
	}
	if err := evaluation.Close(); !errors.Is(err, retryCloseErr) {
		t.Fatalf("first context teardown retry = %v, want retained-handle Close error", err)
	}
	if len(evaluation.pendingTransactionCleanup) != 1 || evaluation.closed {
		t.Fatalf("failed retry must retain the partial handle: pending=%d closed=%v", len(evaluation.pendingTransactionCleanup), evaluation.closed)
	}
	if base.closeCalls != 1 {
		t.Fatalf("Close calls after failed teardown retry = %d, want 1", base.closeCalls)
	}
	if err := evaluation.Close(); err != nil {
		t.Fatalf("second context teardown retry: %v", err)
	}
	if base.closeCalls != 2 {
		t.Fatalf("Close calls after successful teardown retry = %d, want 2", base.closeCalls)
	}
	if len(evaluation.pendingTransactionCleanup) != 0 || !evaluation.closed {
		t.Fatalf("successful retry did not discharge cleanup: pending=%d closed=%v", len(evaluation.pendingTransactionCleanup), evaluation.closed)
	}
	if base.beginCalls != 1 || base.rollbackCalls != 0 {
		t.Fatalf("cleanup retries repeated Begin/Rollback: %d/%d, want 1/0", base.beginCalls, base.rollbackCalls)
	}
}

func TestHostProcedureUsesOneAtomicTransactionForAllScalarByRefArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostAtomicScalarTransaction",
		Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name:"first", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
				{Name:"second", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "first = first + 10: second = second + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	coordinator := &atomicHostTransactionCoordinator{values:map[string]runtime.Variant{
		"cell-A1":runtime.Long(1), "cell-B1":runtime.Long(2),
	}}
	makeReference := func(identity string) *atomicHostTransactionReference {
		return &atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:identity, Handle:"opaque:"+identity},
		}
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostAtomicScalarTransaction", "Mutate", []HostCallArgument{
		{Value:runtime.Empty(), Reference:makeReference("cell-A1")},
		{Value:runtime.Empty(), Reference:makeReference("cell-B1")},
	})
	if err != nil { t.Fatalf("invoke transaction: %v", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/rollback/close = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if !reflect.DeepEqual(coordinator.lastLocations, []string{"cell-A1","cell-B1"}) {
		t.Fatalf("transaction locations = %#v", coordinator.lastLocations)
	}
	if got,_ := coordinator.values["cell-A1"].Int64(); got != 11 { t.Fatalf("A1 = %d, want 11", got) }
	if got,_ := coordinator.values["cell-B1"].Int64(); got != 22 { t.Fatalf("B1 = %d, want 22", got) }
	if got,_ := updated[0].Value.Int64(); got != 11 { t.Fatalf("updated first = %d, want 11", got) }
	if got,_ := updated[1].Value.Int64(); got != 22 { t.Fatalf("updated second = %d, want 22", got) }
}

func TestHostProcedureRollsBackAtomicTransactionWhenVBAExecutionFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostAtomicTransactionRollback",
		Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("MutateThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1: value = value / 0"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	coordinator := &atomicHostTransactionCoordinator{values:map[string]runtime.Variant{"cell-A1":runtime.Long(7)}}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostAtomicTransactionRollback", "MutateThenFail", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err == nil { t.Fatal("expected VBA execution failure") }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/rollback/close = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got,_ := coordinator.values["cell-A1"].Int64(); got != 7 { t.Fatalf("Host value after rollback = %d, want 7", got) }
}


func TestHostProcedureClosesAtomicTransactionAfterFailedCommitWithoutRollback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostAtomicCommitFailure",
		Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 10"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	commitFailure := errors.New("atomic commit rejected")
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-A1":runtime.Long(9)},
		commitErr:commitFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostAtomicCommitFailure", "Mutate", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, commitFailure) { t.Fatalf("commit error = %v, want %v", err, commitFailure) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/rollback/close = %d/%d/%d/%d; failed Commit is terminal and must not be followed by Rollback", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got,_ := coordinator.values["cell-A1"].Int64(); got != 9 { t.Fatalf("Host value after failed commit = %d, want 9", got) }
}


var _ runtime.HostArgumentArrayTransaction = (*atomicHostTransaction)(nil)

type atomicHostArrayTransactionReference struct {
	*atomicHostTransactionReference
	metadata runtime.ArrayArgumentMetadata
}
func (r *atomicHostArrayTransactionReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}
func (r *atomicHostArrayTransactionReference) ArrayStorageIdentity() string {
	return r.location.Identity
}
var _ runtime.ArrayArgumentReferenceIdentity = (*atomicHostArrayTransactionReference)(nil)

func TestHostProcedureCommitPanicDoesNotRollbackAndClosesTransaction(t *testing.T) {
	const moduleName = "HostAtomicCommitPanic"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 10"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(9)},
		panicCommit: true,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "Commit panicked; outcome is unknown") {
		t.Fatalf("commit panic error = %v, want unknown-outcome diagnostic", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/rollback/close = %d/%d/%d/%d; panic during Commit must not trigger Rollback and must still Close", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 9 {
		t.Fatalf("fake adapter published value despite panic-before-publication = %d, want 9", got)
	}
}

func TestHostProcedureUsesAtomicTransactionForArrayValueAndMetadata(t *testing.T) {
	const moduleName = "HostAtomicArrayTransaction"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
	_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("invoke array transaction: %v", err) }
	wantBounds := []runtime.ArrayBound{{Lower:-1, Upper:3}}
	gotBounds, err := coordinator.arrayValues["array-A1"].ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) { t.Fatalf("committed array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, wantBounds) { t.Fatalf("committed metadata bounds = %#v, want %#v", coordinator.arrayMetadata["array-A1"].Bounds, wantBounds) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	valueAtThree, err := coordinator.arrayValues["array-A1"].ArrayAt([]int64{3})
	if err != nil { t.Fatal(err) }
	if got, _ := valueAtThree.Int64(); got != 44 { t.Fatalf("array(3) = %v, want 44", valueAtThree) }
	if len(updated) != 1 { t.Fatalf("updated args = %d, want 1", len(updated)) }
}


func TestHostProcedureArrayTransactionCommitFailureKeepsValueAndMetadataTogether(t *testing.T) {
	const moduleName = "HostAtomicArrayTransactionCommitFailure"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = value.SetArrayAt([]int64{0}, runtime.Long(10))
	_ = value.SetArrayAt([]int64{1}, runtime.Long(20))
	commitFailure := errors.New("array transaction commit rejected")
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
		commitErr:commitFailure,
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, commitFailure) { t.Fatalf("invoke error = %v, want %v", err, commitFailure) }
	// A failed Commit is terminal: the adapter may have partially published,
	// so no compensating Rollback is issued.
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d, want 1/1/0/1", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	gotBounds, boundsErr := coordinator.arrayValues["array-A1"].ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) { t.Fatalf("array value bounds after rollback = %#v, %v; want %#v", gotBounds, boundsErr, bounds) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, bounds) {
		t.Fatalf("array metadata after rollback = %#v, want %#v", coordinator.arrayMetadata["array-A1"].Bounds, bounds)
	}
}


func TestHostProcedureCommitsScalarAndArrayInOneTransaction(t *testing.T) {
	const moduleName = "HostAtomicMixedScalarArrayTransaction"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
				{Name:"marker", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	arrayValue, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = arrayValue.SetArrayAt([]int64{0}, runtime.Long(10))
	_ = arrayValue.SetArrayAt([]int64{1}, runtime.Long(20))
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-B1":runtime.Long(5)},
		arrayValues:map[string]runtime.Variant{"array-A1":arrayValue},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
	}
	arrayReference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	scalarReference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-B1", Handle:"opaque:cell-B1"},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
		{Value:runtime.Empty(), Reference:arrayReference},
		{Value:runtime.Empty(), Reference:scalarReference},
	})
	if err != nil { t.Fatalf("invoke mixed transaction: %v", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-B1"].Int64(); got != 6 { t.Fatalf("committed scalar = %d, want 6", got) }
	wantBounds := []runtime.ArrayBound{{Lower:-1, Upper:3}}
	gotBounds, err := coordinator.arrayValues["array-A1"].ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, wantBounds) { t.Fatalf("committed array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, wantBounds) {
		t.Fatalf("committed array metadata bounds = %#v, want %#v", coordinator.arrayMetadata["array-A1"].Bounds, wantBounds)
	}
}


func TestHostProcedureRollsBackWhenTransactionalArrayStageFails(t *testing.T) {
	const moduleName = "HostAtomicArrayTransactionStageFailure"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	stageFailure := errors.New("array staging rejected")
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
		stageArrayErr:stageFailure,
		stageArrayMutateBeforeFailure:true,
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, stageFailure) { t.Fatalf("invoke error = %v, want %v", err, stageFailure) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if coordinator.lastTransaction == nil {
		t.Fatal("coordinator did not retain transaction handle")
	}
	if len(coordinator.lastTransaction.stagedArrays) != 0 || len(coordinator.lastTransaction.stagedArrayMetadata) != 0 {
		t.Errorf("private staged array value/metadata after Rollback = %d/%d, want 0/0",
			len(coordinator.lastTransaction.stagedArrays), len(coordinator.lastTransaction.stagedArrayMetadata))
	}
	gotBounds, boundsErr := coordinator.arrayValues["array-A1"].ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) { t.Fatalf("array value changed after StageArray failure: %#v, %v", gotBounds, boundsErr) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, bounds) { t.Fatalf("array metadata changed after StageArray failure: %#v", coordinator.arrayMetadata["array-A1"].Bounds) }
}


func TestHostProcedureTransactionReceivesCallerContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostTransactionContext", Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{values:map[string]runtime.Variant{"cell-A1":runtime.Long(10)}}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	marker := &struct{ value string }{value:"request-42"}
	callContext := context.WithValue(context.Background(), hostTransactionContextKey{}, marker)
	_, _, err := ctx.InvokePublicProcedureWithHostArgumentsContext(callContext, "HostTransactionContext", "Increment", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("context-aware invocation: %v", err) }
	if len(coordinator.contextValues) != 4 {
		t.Fatalf("context observed by Begin/Read/Stage/Commit = %d, want 4", len(coordinator.contextValues))
	}
	for i, got := range coordinator.contextValues {
		if got != marker { t.Fatalf("transaction operation %d received context value %#v, want marker", i, got) }
	}
}

func TestHostProcedureContextCanceledBeforeBeginDoesNotOpenTransaction(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostTransactionCanceledContext", Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{values:map[string]runtime.Variant{"cell-A1":runtime.Long(10)}}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	callContext, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := ctx.InvokePublicProcedureWithHostArgumentsContext(callContext, "HostTransactionCanceledContext", "Increment", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, context.Canceled) { t.Fatalf("error = %v, want context.Canceled", err) }
	if coordinator.beginCalls != 0 || coordinator.commitCalls != 0 {
		t.Fatalf("canceled invocation opened transaction: Begin=%d Commit=%d", coordinator.beginCalls, coordinator.commitCalls)
	}
}


func TestHostProcedureCancellationAfterStageUsesDetachedRollbackContext(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostTransactionCancelDuringCommit", Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	callContext, cancel := context.WithCancel(context.WithValue(context.Background(), hostTransactionContextKey{}, "request-context"))
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-A1":runtime.Long(10)},
		cancelAfterStage:cancel,
	}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArgumentsContext(callContext, "HostTransactionCancelDuringCommit", "Increment", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, context.Canceled) { t.Fatalf("invocation error = %v, want context.Canceled", err) }
	// Cancellation is observed before Commit is issued, so the transaction is
	// still Active and can be rolled back safely.
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = Begin %d, Commit %d, Rollback %d, Close %d, want 1/0/1/1", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if coordinator.rollbackContextErr != nil {
		t.Fatalf("rollback received canceled context %v; cleanup must be cancellation-detached", coordinator.rollbackContextErr)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("canceled transaction published value %d, want original 10", got)
	}
}


func TestHostProcedureReadFailureStillClosesTransaction(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostTransactionReadFailure", Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	readFailure := errors.New("transaction read failed")
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-A1":runtime.Long(10)},
		readErr:readFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostTransactionReadFailure", "Increment", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, readFailure) { t.Fatalf("invoke error = %v, want read failure", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = Begin %d, Commit %d, Rollback %d, Close %d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostProcedureJoinsStageRollbackAndCloseFailures(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:"HostTransactionCleanupFailures", Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	stageFailure := errors.New("stage failed")
	rollbackFailure := errors.New("rollback failed")
	closeFailure := errors.New("close failed")
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-A1":runtime.Long(10)},
		stageErr:stageFailure, rollbackErr:rollbackFailure, closeErr:closeFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostTransactionCleanupFailures", "Increment", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	for _, want := range []error{stageFailure, rollbackFailure, closeFailure} {
		if !errors.Is(err, want) { t.Errorf("invoke error %v does not preserve %v", err, want) }
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = Begin %d, Commit %d, Rollback %d, Close %d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostProcedureReadArrayFailureRollsBackAndCloses(t *testing.T) {
	const moduleName = "HostAtomicArrayTransactionReadFailure"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	readFailure := errors.New("array snapshot rejected")
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
		readArrayErr:readFailure,
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if !errors.Is(err, readFailure) { t.Fatalf("invoke error = %v, want %v", err, readFailure) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	gotBounds, boundsErr := coordinator.arrayValues["array-A1"].ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) { t.Fatalf("array value changed after ReadArray failure: %#v, %v", gotBounds, boundsErr) }
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, bounds) { t.Fatalf("array metadata changed after ReadArray failure: %#v", coordinator.arrayMetadata["array-A1"].Bounds) }
}




func TestBeginHostArgumentTransactionUsesFirstArgumentAliasHandle(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(7)},
	}
	descriptors := map[int]runtime.HostArgumentTransactionDescriptor{
		3: {
			Coordinator: coordinator, CoordinatorID: "atomic-host-coordinator",
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque-from-argument-4"},
		},
		0: {
			Coordinator: coordinator, CoordinatorID: "atomic-host-coordinator",
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque-from-argument-1"},
		},
		2: {
			Coordinator: coordinator, CoordinatorID: "atomic-host-coordinator",
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity:"cell-B2", Handle:"opaque-from-argument-3"},
		},
	}
	scope, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), descriptors, nil)
	if err != nil { t.Fatalf("begin transaction: %v", err) }
	if scope == nil { t.Fatal("expected transaction scope") }
	defer scope.close()
	if !reflect.DeepEqual(coordinator.lastLocations, []string{"cell-A1", "cell-B2"}) {
		t.Fatalf("transaction locations = %#v, want sorted unique identities", coordinator.lastLocations)
	}
	if !reflect.DeepEqual(coordinator.lastHandles, []any{"opaque-from-argument-1", "opaque-from-argument-3"}) {
		t.Fatalf("canonical handles = %#v, want handles from lowest input indexes", coordinator.lastHandles)
	}
	if got := scope.locations[3].Handle; got != "opaque-from-argument-1" {
		t.Fatalf("aliased argument did not use canonical transaction handle: %v", got)
	}
}


func TestHostProcedureConvertsArrayTransactionPanicsAndStillCleansUp(t *testing.T) {
	const moduleName = "HostAtomicArrayTransactionPanics"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	bounds := []runtime.ArrayBound{{Lower:-1, Upper:1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
		panicStageArray:true, panicRollback:true, panicClose:true,
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, _, err = evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err == nil || !strings.Contains(err.Error(), "StageArray panicked") ||
		!strings.Contains(err.Error(), "Rollback panicked") || !strings.Contains(err.Error(), "Close panicked") {
		t.Fatalf("panic errors were not all preserved: %v", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	gotBounds, boundsErr := coordinator.arrayValues["array-A1"].ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) {
		t.Fatalf("Host array changed despite StageArray panic: %#v, %v", gotBounds, boundsErr)
	}
}


func TestBeginHostArgumentTransactionSortsAndDeduplicatesLocations(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{values: map[string]runtime.Variant{}}
	descriptors := map[int]runtime.HostArgumentTransactionDescriptor{
		9: {Coordinator: coordinator, CoordinatorID: coordinator.Identity(), DomainIdentity: "workbook-1", Location: runtime.HostArgumentTransactionLocation{Identity: "cell-Z9", Handle: "handle-z"}},
		5: {Coordinator: coordinator, CoordinatorID: coordinator.Identity(), DomainIdentity: "workbook-1", Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "alias-handle-later"}},
		2: {Coordinator: coordinator, CoordinatorID: coordinator.Identity(), DomainIdentity: "workbook-1", Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "alias-handle-first"}},
	}
	scope, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), descriptors, nil)
	if err != nil { t.Fatalf("begin transaction: %v", err) }
	defer scope.finish(nil)
	if !reflect.DeepEqual(coordinator.lastLocations, []string{"cell-A1", "cell-Z9"}) {
		t.Fatalf("Begin locations = %#v, want sorted unique identities [cell-A1 cell-Z9]", coordinator.lastLocations)
	}
	if !reflect.DeepEqual(coordinator.lastHandles, []any{"alias-handle-first", "handle-z"}) {
		t.Fatalf("Begin handles = %#v, want handles selected by lowest input index", coordinator.lastHandles)
	}
	for _, index := range []int{2, 5} {
		if got := scope.locations[index].Handle; got != "alias-handle-first" {
			t.Errorf("scope location for alias input %d uses handle %v, want canonical first handle", index, got)
		}
	}
}

func TestHostProcedureCanonicalizesDifferentHandlesForAliasedTransactionArguments(t *testing.T) {
	const moduleName = "HostAtomicAliasedDifferentHandles"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("IncrementAliases", ast.SubProcedure, []*ast.Parameter{
				{Name:"first", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
				{Name:"second", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "first = first + 1: second = second + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{
		values:map[string]runtime.Variant{"cell-A1":runtime.Long(7)},
	}
	first := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"wrapper-handle-first"},
	}
	second := &atomicHostTransactionReference{
		coordinator:coordinator, domain:"workbook-1",
		location:runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"wrapper-handle-second"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "IncrementAliases", []HostCallArgument{
		{Value:runtime.Empty(), Reference:first},
		{Value:runtime.Empty(), Reference:second},
	})
	if err != nil { t.Fatalf("invoke aliased transaction arguments: %v", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if !reflect.DeepEqual(coordinator.lastHandles, []any{"wrapper-handle-first"}) {
		t.Fatalf("Begin handles = %#v, want canonical first wrapper handle", coordinator.lastHandles)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 9 {
		t.Fatalf("aliased Host value = %d, want 9", got)
	}
}


func TestHostProcedureErasesDynamicArrayValueAndMetadataAtomically(t *testing.T) {
	const moduleName = "HostAtomicArrayErase"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("ClearValues", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{},{}}},
			}, nil, "Erase values"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-2, Upper:1}, {Lower:3, Upper:4}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	_ = value.SetArrayAt([]int64{-2, 3}, runtime.Long(12))
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-A1":{ElementDefault:runtime.Long(0), Bounds:bounds},
		},
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-A1", Handle:"opaque:array-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Bounds:bounds},
	}
	_, updated, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "ClearValues", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("invoke Erase transaction: %v", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	stored := coordinator.arrayValues["array-A1"]
	if stored.Kind() != runtime.ArrayKind || stored.IsArrayAllocated() {
		t.Fatalf("Host array after Erase = kind %v allocated %v; want unallocated dynamic array", stored.Kind(), stored.IsArrayAllocated())
	}
	metadata := coordinator.arrayMetadata["array-A1"]
	if len(metadata.Bounds) != 0 || metadata.Fixed {
		t.Fatalf("Host array metadata after Erase = %#v; want unallocated dynamic metadata", metadata)
	}
	if metadata.ElementDefault.Kind() != runtime.LongKind {
		t.Fatalf("Host array element default after Erase = %v, want Long", metadata.ElementDefault.Kind())
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.ArrayKind || updated[0].Value.IsArrayAllocated() {
		t.Fatalf("returned ByRef array after Erase = %#v; want unallocated array", updated)
	}
}


func TestHostProcedureErasesFixedArrayWithoutDroppingBounds(t *testing.T) {
	const moduleName = "HostAtomicFixedArrayErase"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name:moduleName, Kind:ast.StandardModule,
		Declarations:[]ast.Declaration{
			procedure("ClearValues", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{},{}}},
			}, nil, "Erase values"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	bounds := []runtime.ArrayBound{{Lower:-2, Upper:1}, {Lower:3, Upper:4}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{-2, 3}, runtime.Long(12)); err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{1, 4}, runtime.Long(99)); err != nil { t.Fatal(err) }
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues:map[string]runtime.Variant{"array-fixed-A1":value},
		arrayMetadata:map[string]runtime.ArrayArgumentMetadata{
			"array-fixed-A1":{ElementDefault:runtime.Long(0), Fixed:true, Bounds:bounds},
		},
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-fixed-A1", Handle:"opaque:array-fixed-A1"},
		},
		metadata:runtime.ArrayArgumentMetadata{ElementDefault:runtime.Long(0), Fixed:true, Bounds:bounds},
	}
	_, updated, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "ClearValues", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("invoke fixed-array Erase transaction: %v", err) }
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = %d/%d/%d/%d", coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	stored := coordinator.arrayValues["array-fixed-A1"]
	gotBounds, err := stored.ArrayBounds()
	if err != nil || !reflect.DeepEqual(gotBounds, bounds) {
		t.Fatalf("fixed Host array bounds after Erase = %#v, %v; want %#v", gotBounds, err, bounds)
	}
	for _, index := range [][]int64{{-2, 3}, {1, 4}} {
		got, getErr := stored.ArrayAt(index)
		if getErr != nil { t.Fatalf("read reset element %v: %v", index, getErr) }
		number, numberErr := got.Int64()
		if numberErr != nil || number != 0 { t.Fatalf("element %v after Erase = %v, %v; want 0", index, number, numberErr) }
	}
	metadata := coordinator.arrayMetadata["array-fixed-A1"]
	if !metadata.Fixed || !reflect.DeepEqual(metadata.Bounds, bounds) {
		t.Fatalf("fixed Host metadata after Erase = %#v; want fixed bounds %#v", metadata, bounds)
	}
	if len(updated) != 1 || !updated[0].Value.IsArrayAllocated() {
		t.Fatalf("returned fixed ByRef array after Erase = %#v; want allocated array", updated)
	}
}


func TestHostProcedureTypedArrayAliasesPartialPreserveWriteFailureRollsBackOnce(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "TypedAliasPartialWrite" + kind, Kind: ast.StandardModule}
			var typed *ast.TypeReference
			var elementDefault, original runtime.Variant
			var identity string
			var body string
			if kind == "Enum" {
				module.Declarations = []ast.Declaration{
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				}
				typed = &ast.TypeReference{Name: "Mode"}
				body = "ReDim Preserve second(-1 To 2): second(2) = 2"
			} else {
				module.Declarations = []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				}
				typed = udtType("Record")
				body = "ReDim Preserve second(-1 To 2): second(2).Value = 77"
			}
			module.Declarations = append(module.Declarations, procedure("ResizeAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: typed, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, body))
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			ctx.currentModule = ctx.modules[normalizeIdentifier(module.Name)]
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(typed)
				elementDefault, _ = runtime.Long(0).WithEnumType("Mode", identity)
				original, _ = runtime.Long(1).WithEnumType("Mode", identity)
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
				original = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(11)})
			}
			if identity == "" {
				t.Fatal("typed array identity is empty")
			}
			oldBounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
			value, err := runtime.ArrayWithBounds(oldBounds, elementDefault)
			if err != nil {
				t.Fatal(err)
			}
			for _, index := range []int64{-1, 0} {
				if err := value.SetArrayAt([]int64{index}, original); err != nil {
					t.Fatal(err)
				}
			}
			oldMetadata := runtime.ArrayArgumentMetadata{
				ElementDefault: elementDefault.Clone(),
				Bounds: append([]runtime.ArrayBound(nil), oldBounds...),
				ElementTypeIdentity: identity,
			}
			newBounds := []runtime.ArrayBound{{Lower: -1, Upper: 2}}
			newMetadata := oldMetadata.Clone()
			newMetadata.Bounds = newBounds
			storage := &hostArrayLifecycleTestReference{
				identity: "typed-alias-partial-" + strings.ToLower(kind),
				value: value,
				metadata: oldMetadata.Clone(),
				failAfterWrites: map[int]bool{1: true},
				metadataAfterWrite: map[int]runtime.ArrayArgumentMetadata{
					1: newMetadata,
					2: oldMetadata,
				},
			}
			first := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}
			second := &transactionalHostArrayAliasReference{storage: storage, identity: storage.identity, arrayIdentity: storage.identity}

			_, _, err = ctx.InvokePublicProcedureWithHostArguments(module.Name, "ResizeAliases", []HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
			})
			if err == nil {
				t.Fatal("expected Host array write to fail after partial mutation")
			}
			var writeErr *HostArgumentWriteError
			if !errors.As(err, &writeErr) || writeErr.InputIndex != 1 {
				t.Fatalf("write error = %#v, want partial write failure at first shared location: %v", writeErr, err)
			}
			if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
				t.Fatalf("successful shared-array compensation reported inconsistent storage: %#v", writeErr.RollbackErrors)
			}
			if storage.reads != 1 || storage.writes != 2 {
				t.Fatalf("physical Host reads/writes = %d/%d, want 1/2 (one commit attempt and one compensation)", storage.reads, storage.writes)
			}
			if first.readCalls != 1 || first.writeCalls != 2 || second.readCalls != 0 || second.writeCalls != 0 {
				t.Fatalf("wrapper reads/writes first=%d/%d second=%d/%d; want first 1/2 and second 0/0", first.readCalls, first.writeCalls, second.readCalls, second.writeCalls)
			}
			if first.identityCalls != 1 || second.identityCalls != 1 || first.metadataCalls+second.metadataCalls != 1 {
				t.Fatalf("identity/metadata sampling = %d/%d and %d; want identity 1/1 and one metadata snapshot", first.identityCalls, second.identityCalls, first.metadataCalls+second.metadataCalls)
			}
			if !reflect.DeepEqual(storage.metadata, oldMetadata) {
				t.Fatalf("Host declaration metadata after compensation = %#v, want %#v", storage.metadata, oldMetadata)
			}
			gotBounds, boundsErr := storage.value.ArrayBounds()
			if boundsErr != nil || !reflect.DeepEqual(gotBounds, oldBounds) {
				t.Fatalf("Host value bounds after compensation = %#v, %v; want %#v", gotBounds, boundsErr, oldBounds)
			}
			for _, index := range []int64{-1, 0} {
				got, getErr := storage.value.ArrayAt([]int64{index})
				if getErr != nil {
					t.Fatal(getErr)
				}
				if kind == "Enum" {
					name, gotIdentity, tagged := got.EnumType()
					number, numberErr := got.Int64()
					if !tagged || !strings.EqualFold(name, "Mode") || gotIdentity != identity || numberErr != nil || number != 1 {
						t.Fatalf("restored Enum element %d = %v (%q/%q/%v), %v; want original declaration-tagged value", index, got, name, gotIdentity, tagged, numberErr)
					}
				} else {
					name, nameErr := got.UserDefinedTypeName()
					gotIdentity, identityErr := got.UserDefinedTypeIdentity()
					field, fieldErr := got.Field("Value")
					number, numberErr := field.Int64()
					if nameErr != nil || !strings.EqualFold(name, "Record") || identityErr != nil || gotIdentity != identity || fieldErr != nil || numberErr != nil || number != 11 {
						t.Fatalf("restored UDT element %d = %v identity=%q/%v field=%v/%v; want original Record identity and Value=11", index, got, gotIdentity, identityErr, field, numberErr)
					}
				}
			}
		})
	}
}

func TestHostParamArrayRejectsReferenceBeforeHostCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostParamArrayReferenceRejected",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Consume", ast.SubProcedure, []*ast.Parameter{
				{Name: "items", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	events := make([]string, 0)
	reference := &transactionalHostScalarReference{
		identity: "paramarray-source",
		name: "paramarray",
		events: &events,
		value: runtime.Long(42),
		failAt: map[int]error{},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Consume", []HostCallArgument{
		{Value: runtime.Long(42), Reference: reference},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke ParamArray procedure = %v, want ErrUnsupportedArgument", err)
	}
	if reference.writes != 0 || len(events) != 0 {
		t.Fatalf("ParamArray reference triggered Host callbacks: writes=%d events=%#v", reference.writes, events)
	}
}

func TestHostByValArgumentRejectsReferenceBeforeHostCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostByValReferenceRejected",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Consume", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	events := make([]string, 0)
	reference := &transactionalHostScalarReference{
		identity: "byval-source",
		name: "byval",
		events: &events,
		value: runtime.Long(42),
		failAt: map[int]error{},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Consume", []HostCallArgument{
		{Value: runtime.Long(7), Reference: reference},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke ByVal procedure = %v, want ErrUnsupportedArgument", err)
	}
	if reference.writes != 0 || len(events) != 0 {
		t.Fatalf("ByVal reference triggered Host callbacks: writes=%d events=%#v", reference.writes, events)
	}
}

func TestHostMissingOptionalArgumentRejectsReferenceBeforeHostCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostMissingOptionalReference",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Consume", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, Optional: true},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	events := make([]string, 0)
	reference := &transactionalHostScalarReference{
		identity: "must-not-be-sampled",
		name: "missing",
		events: &events,
		value: runtime.Long(7),
		failAt: map[int]error{},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(module.Name, "Consume", []HostCallArgument{
		{Value: runtime.Missing(), Reference: reference},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke error = %v, want ErrUnsupportedArgument", err)
	}
	if reference.writes != 0 || len(events) != 0 {
		t.Fatalf("omitted Optional argument touched Host storage: writes=%d events=%#v", reference.writes, events)
	}
}


type failingReadHostArgumentReference struct {
	identity string
	readErr error
	identityCalls int
	readCalls int
	writeCalls int
}

func (r *failingReadHostArgumentReference) Read() (runtime.Variant, error) {
	r.readCalls++
	return runtime.Variant{}, r.readErr
}

func (r *failingReadHostArgumentReference) Write(runtime.Variant) error {
	r.writeCalls++
	return nil
}

func (r *failingReadHostArgumentReference) ArgumentReferenceIdentity() string {
	r.identityCalls++
	return r.identity
}

func TestHostProcedureRestoresModuleAndInvocationStateAfterReadFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostContextRestore",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := ctx.currentModule
	readFailure := errors.New("Host read failed")
	reference := &failingReadHostArgumentReference{identity: "read-failure-location", readErr: readFailure}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostContextRestore", "Touch", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, readFailure) {
		t.Fatalf("invoke error = %v, want Host read failure", err)
	}
	if ctx.currentModule != previousModule {
		t.Fatal("current module was not restored after Host read failure")
	}
	if ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after Host read failure")
	}
	if reference.identityCalls != 1 || reference.readCalls != 1 || reference.writeCalls != 0 {
		t.Fatalf("Host callback counts identity/read/write = %d/%d/%d, want 1/1/0",
			reference.identityCalls, reference.readCalls, reference.writeCalls)
	}
}


type panickingReadLeaseHostReference struct {
	identity string
	held int
	releaseCalls int
}

func (r *panickingReadLeaseHostReference) Read() (runtime.Variant, error) {
	panic("Host Read panic")
}

func (r *panickingReadLeaseHostReference) Write(runtime.Variant) error {
	return nil
}

func (r *panickingReadLeaseHostReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *panickingReadLeaseHostReference) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.releaseCalls++
		r.held--
		return nil
	}, nil
}

func TestHostProcedurePanicRestoresContextAndReleasesLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostContextPanicRestore",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := ctx.currentModule
	reference := &panickingReadLeaseHostReference{identity: "panic-read-location"}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments(module.Name, "Touch", []HostCallArgument{
			{Value: runtime.Empty(), Reference: reference},
		})
	}()
	if recovered != "Host Read panic" {
		t.Fatalf("recovered panic = %#v, want original Host Read panic", recovered)
	}
	if ctx.currentModule != previousModule {
		t.Fatal("current module was not restored after Host Read panic")
	}
	if ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after Host Read panic")
	}
	if reference.held != 0 || reference.releaseCalls != 1 {
		t.Fatalf("lease held/release calls = %d/%d, want 0/1", reference.held, reference.releaseCalls)
	}
}


func TestHostProcedureClosePanicPreservesCommittedValuesAndRestoresContext(t *testing.T) {
	const moduleName = "HostTransactionClosePanicContext"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := evaluation.currentModule
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		panicClose: true,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "Close panicked") {
		t.Fatalf("invoke error = %v, want structured transaction Close panic", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 41 {
		t.Fatalf("Host value = %d, want committed value 41 despite Close panic", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if evaluation.currentModule != previousModule {
		t.Fatal("current module was not restored after transaction Close panic")
	}
	if evaluation.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after transaction Close panic")
	}
}


func TestHostProcedureRollbackPanicStillClosesAndPreservesExecutionError(t *testing.T) {
	const moduleName = "HostTransactionRollbackPanicCleanup"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1: value = value / 0"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := evaluation.currentModule
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(7)},
		panicRollback: true,
		panicClose: true,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "MutateThenFail", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("expected VBA execution and cleanup failures")
	}
	for _, want := range []string{"division by zero", "Rollback panicked", "Close panicked"} {
		if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(want)) {
			t.Errorf("invoke error %q does not preserve %q", err, want)
		}
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 7 {
		t.Fatalf("Host value = %d, want unchanged snapshot 7", got)
	}
	if evaluation.currentModule != previousModule {
		t.Fatal("current module was not restored after Rollback and Close panics")
	}
	if evaluation.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after Rollback and Close panics")
	}
}


func TestHostProcedureCommitFailureClosesWithoutRollbackAndRestoresContext(t *testing.T) {
	const moduleName = "HostTransactionCommitFailureCleanup"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := evaluation.currentModule
	commitFailure := errors.New("Host commit outcome rejected")
	closeFailure := errors.New("Host transaction close failed")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		commitErr: commitFailure,
		closeErr: closeFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, commitFailure) {
		t.Fatalf("invoke error = %v, want primary Commit failure", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitFailed || !outcome.CommitAttempted ||
		outcome.CommitSucceeded || outcome.CommitOutcomeUnknown || !errors.Is(outcome.CommitError, commitFailure) {
		t.Fatalf("Commit outcome = %#v, want definite CommitFailed with original Commit error", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil ||
		!outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closeFailure) {
		t.Fatalf("cleanup outcome = %#v, want no Rollback and failed Close", outcome)
	}
	if !errors.Is(err, closeFailure) {
		t.Fatalf("invoke error = %v, want aggregated Close failure", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 40 {
		t.Fatalf("Host value = %d, want unchanged value 40 after rejected Commit", got)
	}
	if evaluation.currentModule != previousModule {
		t.Fatal("current module was not restored after Commit and Close failures")
	}
	if evaluation.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after Commit and Close failures")
	}
}


func TestHostProcedureCommitPanicMarksOutcomeUnknownAndClosesWithoutRollback(t *testing.T) {
	const moduleName = "HostTransactionCommitPanicCleanup"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previousModule := evaluation.currentModule
	closeFailure := errors.New("Host transaction close failed after Commit panic")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		panicCommit: true,
		closeErr: closeFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("invoke error = %v, want ErrHostArgumentCommitOutcomeUnknown", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown || !outcome.CommitAttempted ||
		outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown ||
		!errors.Is(outcome.CommitError, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("Commit outcome = %#v, want unknown publication outcome", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil ||
		!outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closeFailure) {
		t.Fatalf("cleanup outcome = %#v, want no Rollback and successful Close", outcome)
	}
	if !errors.Is(err, closeFailure) {
		t.Fatalf("invoke error = %v, want aggregated Close failure", err)
	}
	if !strings.Contains(err.Error(), "Commit panicked") {
		t.Fatalf("invoke error = %v, want Commit panic diagnostic", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 40 {
		t.Fatalf("Host value = %d, want unchanged test-coordinator value 40", got)
	}
	if evaluation.currentModule != previousModule {
		t.Fatal("current module was not restored after Commit panic and Close failure")
	}
	if evaluation.hostArgumentInvocationActive.Load() {
		t.Fatal("Host invocation reentrancy guard remained active after Commit panic and Close failure")
	}
}


func TestHostProcedureAmbiguousCommitErrorIsPreservedWithoutRollback(t *testing.T) {
	const moduleName = "HostTransactionAmbiguousCommitError"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	ambiguousFailure := fmt.Errorf("%w: transport disconnected after dispatch", runtime.ErrHostArgumentCommitOutcomeUnknown)
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		commitErr: ambiguousFailure,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("invoke error = %v, want ambiguous Commit outcome sentinel", err)
	}
	if !errors.Is(err, ambiguousFailure) {
		t.Fatalf("invoke error = %v, want original adapter Commit error", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


type mismatchedIdentityHostTransactionCoordinator struct {
	*atomicHostTransactionCoordinator
	identity string
}

func (c *mismatchedIdentityHostTransactionCoordinator) Identity() string {
	return c.identity
}

type fixedHostTransactionDescriptorReference struct {
	*atomicHostTransactionReference
	descriptor runtime.HostArgumentTransactionDescriptor
}

func (r *fixedHostTransactionDescriptorReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return r.descriptor, nil
}

func TestSnapshotHostArgumentTransactionsValidatesEveryCoordinatorIdentity(t *testing.T) {
	firstCoordinator := &atomicHostTransactionCoordinator{}
	secondCoordinator := &mismatchedIdentityHostTransactionCoordinator{
		atomicHostTransactionCoordinator: &atomicHostTransactionCoordinator{},
		identity: "coordinator-that-does-not-match-declared-id",
	}
	first := &atomicHostTransactionReference{
		coordinator: firstCoordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "handle-A1"},
	}
	secondBase := &atomicHostTransactionReference{
		coordinator: secondCoordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B2", Handle: "handle-B2"},
	}
	second := &fixedHostTransactionDescriptorReference{
		atomicHostTransactionReference: secondBase,
		descriptor: runtime.HostArgumentTransactionDescriptor{
			Coordinator: secondCoordinator,
			CoordinatorID: "atomic-host-coordinator",
			DomainIdentity: "workbook-1",
			Location: secondBase.location,
		},
	}
	parameters := []*ast.Parameter{
		{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
	}
	supplied := []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	}

	_, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0, 1}, map[int]string{
		0: "cell-A1",
		1: "cell-B2",
	})
	if err == nil || !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("snapshot error = %v, want ErrUnsupportedArgument for second coordinator identity mismatch", err)
	}
	if !strings.Contains(err.Error(), "argument 2") {
		t.Fatalf("snapshot error = %v, want mismatch attributed to argument 2", err)
	}
}


type panickingIdentityHostTransactionCoordinator struct {
	*atomicHostTransactionCoordinator
}

func (c *panickingIdentityHostTransactionCoordinator) Identity() string {
	panic("coordinator identity unavailable")
}

func TestSnapshotHostArgumentTransactionsRejectsPanickingSecondaryCoordinatorIdentity(t *testing.T) {
	firstCoordinator := &atomicHostTransactionCoordinator{}
	secondCoordinator := &panickingIdentityHostTransactionCoordinator{
		atomicHostTransactionCoordinator: &atomicHostTransactionCoordinator{},
	}
	first := &atomicHostTransactionReference{
		coordinator: firstCoordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "handle-A1"},
	}
	secondBase := &atomicHostTransactionReference{
		coordinator: secondCoordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B2", Handle: "handle-B2"},
	}
	second := &fixedHostTransactionDescriptorReference{
		atomicHostTransactionReference: secondBase,
		descriptor: runtime.HostArgumentTransactionDescriptor{
			Coordinator: secondCoordinator,
			CoordinatorID: "atomic-host-coordinator",
			DomainIdentity: "workbook-1",
			Location: secondBase.location,
		},
	}
	parameters := []*ast.Parameter{
		{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
	}
	supplied := []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	}

	_, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0, 1}, map[int]string{
		0: "cell-A1",
		1: "cell-B2",
	})
	if err == nil {
		t.Fatal("snapshot succeeded; want secondary Coordinator.Identity panic to be converted to an error")
	}
	if !strings.Contains(err.Error(), "argument 2") {
		t.Fatalf("snapshot error = %v, want failure attributed to argument 2", err)
	}
}


func TestBeginHostArgumentTransactionUsesFirstDescriptorHandleForAllAliases(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(7)},
	}
	firstHandle := &struct{ name string }{name: "first-wrapper"}
	secondHandle := &struct{ name string }{name: "second-wrapper"}
	firstLocation := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: firstHandle}
	secondLocation := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: secondHandle}
	scope, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), map[int]runtime.HostArgumentTransactionDescriptor{
		0: {
			Coordinator: coordinator,
			CoordinatorID: coordinator.Identity(),
			DomainIdentity: "workbook-1",
			Location: firstLocation,
		},
		1: {
			Coordinator: coordinator,
			CoordinatorID: coordinator.Identity(),
			DomainIdentity: "workbook-1",
			Location: secondLocation,
		},
	}, nil)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	if coordinator.beginCalls != 1 {
		t.Fatalf("Begin calls = %d, want 1", coordinator.beginCalls)
	}
	if len(coordinator.lastLocations) != 1 || coordinator.lastLocations[0] != "cell-A1" {
		t.Fatalf("Begin locations = %v, want one deduplicated cell-A1", coordinator.lastLocations)
	}
	if len(coordinator.lastHandles) != 1 || coordinator.lastHandles[0] != firstHandle {
		t.Fatalf("Begin handles = %#v, want first descriptor handle %#v", coordinator.lastHandles, firstHandle)
	}
	if scope.locations[0].Handle != firstHandle || scope.locations[1].Handle != firstHandle {
		t.Fatalf("alias handles = %#v / %#v, want canonical first handle %#v", scope.locations[0].Handle, scope.locations[1].Handle, firstHandle)
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("finish transaction: %v", err)
	}
	if coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("cleanup Rollback/Close = %d/%d, want 1/1", coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostArgumentTransactionDescriptorIsCapturedBeforeProviderMutation(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(9)},
	}
	originalHandle := &struct{ name string }{name: "captured"}
	replacementHandle := &struct{ name string }{name: "replacement"}
	base := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: originalHandle},
	}
	reference := &fixedHostTransactionDescriptorReference{
		atomicHostTransactionReference: base,
		descriptor: runtime.HostArgumentTransactionDescriptor{
			Coordinator: coordinator,
			CoordinatorID: coordinator.Identity(),
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: originalHandle},
		},
	}
	parameters := []*ast.Parameter{
		{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
	}
	supplied := []HostCallArgument{{Value: runtime.Empty(), Reference: reference}}
	snapshot, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0}, map[int]string{0: "cell-A1"})
	if err != nil {
		t.Fatalf("snapshot descriptor: %v", err)
	}

	// A provider may reuse and mutate its descriptor storage after sampling.
	// The invocation must retain the sampled descriptor values, not re-query it.
	reference.descriptor.CoordinatorID = "changed-after-snapshot"
	reference.descriptor.DomainIdentity = "other-workbook"
	reference.descriptor.Location.Identity = "cell-B2"
	reference.descriptor.Location.Handle = replacementHandle

	scope, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), snapshot, nil)
	if err != nil {
		t.Fatalf("begin from captured descriptor: %v", err)
	}
	if len(coordinator.lastLocations) != 1 || coordinator.lastLocations[0] != "cell-A1" {
		t.Fatalf("Begin locations = %v, want captured cell-A1", coordinator.lastLocations)
	}
	if len(coordinator.lastHandles) != 1 || coordinator.lastHandles[0] != originalHandle {
		t.Fatalf("Begin handles = %#v, want captured handle %#v", coordinator.lastHandles, originalHandle)
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("finish transaction: %v", err)
	}
}


func TestBeginHostArgumentTransactionPanicRequiresAdapterOwnedCleanup(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{panicBeginAfterAllocation: true}
	_, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), map[int]runtime.HostArgumentTransactionDescriptor{
		0: {
			Coordinator: coordinator,
			CoordinatorID: coordinator.Identity(),
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
		},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "Begin panicked") {
		t.Fatalf("Begin error = %v, want converted Begin panic", err)
	}
	if coordinator.beginCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 0 {
		t.Fatalf("Begin/Rollback/Close calls = %d/%d/%d, want 1/0/0 when no handle was returned", coordinator.beginCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if coordinator.orphanedBeginResources != 1 {
		t.Fatalf("simulated adapter-owned partial resources = %d, want 1", coordinator.orphanedBeginResources)
	}
}


type errorPanickingBeginCoordinator struct {
	*atomicHostTransactionCoordinator
	panicErr error
}

func (c *errorPanickingBeginCoordinator) Begin(context.Context, string, []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	panic(c.panicErr)
}

func TestBeginHostArgumentTransactionPreservesErrorPanicCause(t *testing.T) {
	panicCause := errors.New("adapter begin panic cause")
	coordinator := &errorPanickingBeginCoordinator{
		atomicHostTransactionCoordinator: &atomicHostTransactionCoordinator{},
		panicErr: panicCause,
	}
	_, err := beginHostArgumentTransaction(NewEvaluationContext(semantic.ModuleOptions{}), context.Background(), map[int]runtime.HostArgumentTransactionDescriptor{
		0: {
			Coordinator: coordinator,
			CoordinatorID: coordinator.Identity(),
			DomainIdentity: "workbook-1",
			Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
		},
	}, nil)
	if !errors.Is(err, panicCause) {
		t.Fatalf("Begin panic error = %v, want errors.Is to preserve panic cause", err)
	}
	if err == nil || !strings.Contains(err.Error(), "Host transaction Begin panicked") {
		t.Fatalf("Begin error = %v, want contextual panic error", err)
	}
	if coordinator.beginCalls != 0 {
		t.Fatalf("embedded coordinator Begin calls = %d, want 0", coordinator.beginCalls)
	}
}


type errorPanickingIdentityCoordinator struct {
	*atomicHostTransactionCoordinator
	panicErr error
}

func (c *errorPanickingIdentityCoordinator) Identity() string {
	panic(c.panicErr)
}

func TestSnapshotHostArgumentTransactionsPreservesCoordinatorIdentityPanicCause(t *testing.T) {
	panicCause := errors.New("coordinator identity panic cause")
	coordinator := &errorPanickingIdentityCoordinator{
		atomicHostTransactionCoordinator: &atomicHostTransactionCoordinator{},
		panicErr: panicCause,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "handle-A1"},
	}
	parameters := []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}}
	supplied := []HostCallArgument{{Value: runtime.Empty(), Reference: reference}}
	_, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0}, map[int]string{0: "cell-A1"})
	if !errors.Is(err, panicCause) {
		t.Fatalf("snapshot error = %v, want errors.Is to preserve Identity panic cause", err)
	}
	if err == nil || !strings.Contains(err.Error(), "Coordinator.Identity panicked") {
		t.Fatalf("snapshot error = %v, want contextual Identity panic error", err)
	}
}


type errorPanickingDescriptorReference struct {
	*atomicHostTransactionReference
	panicErr error
}

func (r *errorPanickingDescriptorReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	panic(r.panicErr)
}

func TestSnapshotHostArgumentTransactionsPreservesDescriptorPanicCause(t *testing.T) {
	panicCause := errors.New("descriptor provider panic cause")
	coordinator := &atomicHostTransactionCoordinator{}
	reference := &errorPanickingDescriptorReference{
		atomicHostTransactionReference: &atomicHostTransactionReference{
			coordinator: coordinator,
			domain: "workbook-1",
			location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "handle-A1"},
		},
		panicErr: panicCause,
	}
	parameters := []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}}
	supplied := []HostCallArgument{{Value: runtime.Empty(), Reference: reference}}
	_, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0}, map[int]string{0: "cell-A1"})
	if !errors.Is(err, panicCause) {
		t.Fatalf("snapshot error = %v, want errors.Is to preserve descriptor panic cause", err)
	}
	var capabilityPanic *HostArgumentCapabilityPanicError
	if !errors.As(err, &capabilityPanic) {
		t.Fatalf("snapshot error type chain = %T, want HostArgumentCapabilityPanicError", err)
	}
	if capabilityPanic.Capability != "transaction descriptor" {
		t.Fatalf("capability = %q, want transaction descriptor", capabilityPanic.Capability)
	}
}


func TestHostArgumentTransactionOperationsPreserveErrorPanicCauses(t *testing.T) {
	panicCause := errors.New("adapter operation panic cause")
	t.Run("Read", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicReadCause: panicCause}
		scope := &hostArgumentTransactionScope{
			ctx: context.Background(),
			transaction: &atomicHostTransaction{owner: owner},
			locations: map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "cell-A1"}},
			state: hostArgumentTransactionActive,
		}
		_, err := scope.read(0)
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "Read panicked") {
			t.Fatalf("Read error = %v, want contextual panic preserving cause", err)
		}
	})
	t.Run("Stage", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicStageCause: panicCause}
		scope := &hostArgumentTransactionScope{
			ctx: context.Background(),
			transaction: &atomicHostTransaction{owner: owner, allowed: map[string]bool{"cell-A1": true}},
			locations: map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "cell-A1"}},
			state: hostArgumentTransactionActive,
		}
		err := scope.stage(0, runtime.Long(2))
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "Stage panicked") {
			t.Fatalf("Stage error = %v, want contextual panic preserving cause", err)
		}
	})
	t.Run("ReadArray", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicReadArrayCause: panicCause}
		scope := &hostArgumentTransactionScope{
			ctx: context.Background(),
			transaction: &atomicHostTransaction{owner: owner},
			locations: map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "array-A1"}},
			state: hostArgumentTransactionActive,
		}
		_, _, err := scope.readArray(0)
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "ReadArray panicked") {
			t.Fatalf("ReadArray error = %v, want contextual panic preserving cause", err)
		}
	})
	t.Run("StageArray", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicStageArrayCause: panicCause}
		metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}
		value, err := runtime.ArrayWithBounds(metadata.Bounds, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		scope := &hostArgumentTransactionScope{
			ctx:         context.Background(),
			transaction: &atomicHostTransaction{owner: owner, allowed: map[string]bool{"array-A1": true}},
			locations:   map[int]runtime.HostArgumentTransactionLocation{0: {Identity: "array-A1"}},
			state:       hostArgumentTransactionActive,
		}
		err = scope.stageArray(0, value, metadata)
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "StageArray panicked") {
			t.Fatalf("StageArray error = %v, want contextual panic preserving cause", err)
		}
	})
	t.Run("Commit", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicCommitCause: panicCause}
		scope := &hostArgumentTransactionScope{ctx: context.Background(), transaction: &atomicHostTransaction{owner: owner}, state: hostArgumentTransactionActive}
		err := scope.commit()
		if !errors.Is(err, panicCause) || !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
			t.Fatalf("Commit error = %v, want original cause and unknown-outcome sentinel", err)
		}
		if scope.state != hostArgumentTransactionCommitOutcomeUnknown || !scope.commitOutcomeUnknown {
			t.Fatalf("Commit state = %d, outcome unknown = %t", scope.state, scope.commitOutcomeUnknown)
		}
	})
	t.Run("Rollback", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicRollbackCause: panicCause}
		scope := &hostArgumentTransactionScope{ctx: context.Background(), transaction: &atomicHostTransaction{owner: owner}, state: hostArgumentTransactionActive}
		err := scope.rollback()
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "Rollback panicked") {
			t.Fatalf("Rollback error = %v, want contextual panic preserving cause", err)
		}
		if scope.state != hostArgumentTransactionRollbackFailed {
			t.Fatalf("Rollback state = %d, want rollback-failed", scope.state)
		}
	})
	t.Run("Close", func(t *testing.T) {
		owner := &atomicHostTransactionCoordinator{panicCloseCause: panicCause}
		scope := &hostArgumentTransactionScope{ctx: context.Background(), transaction: &atomicHostTransaction{owner: owner}, state: hostArgumentTransactionActive}
		err := scope.close()
		if !errors.Is(err, panicCause) || !strings.Contains(err.Error(), "Close panicked") {
			t.Fatalf("Close error = %v, want contextual panic preserving cause", err)
		}
		if !scope.closeAttempted || scope.closeSucceeded {
			t.Fatalf("Close flags attempted/succeeded = %t/%t", scope.closeAttempted, scope.closeSucceeded)
		}
	})
}


func TestHostArgumentTransactionFinishRespectsTerminalStatesAndIsIdempotent(t *testing.T) {
	terminalStates := []hostArgumentTransactionState{
		hostArgumentTransactionCommitAttempted,
		hostArgumentTransactionCommitted,
		hostArgumentTransactionRolledBack,
		hostArgumentTransactionBeginFailed,
		hostArgumentTransactionRollbackFailed,
		hostArgumentTransactionCommitFailed,
		hostArgumentTransactionCommitOutcomeUnknown,
	}
	for _, state := range terminalStates {
		t.Run(string(hostArgumentTransactionStateName(state)), func(t *testing.T) {
			owner := &atomicHostTransactionCoordinator{}
			scope := &hostArgumentTransactionScope{
				ctx: context.Background(),
				transaction: &atomicHostTransaction{owner: owner},
				state: state,
			}
			if err := scope.finish(nil); err != nil {
				t.Fatalf("finish terminal transaction: %v", err)
			}
			if owner.rollbackCalls != 0 || owner.closeCalls != 1 {
				t.Fatalf("Rollback/Close calls = %d/%d, want 0/1 for terminal state %q", owner.rollbackCalls, owner.closeCalls, hostArgumentTransactionStateName(state))
			}
			if err := scope.finish(nil); err != nil {
				t.Fatalf("repeat finish: %v", err)
			}
			if owner.rollbackCalls != 0 || owner.closeCalls != 1 {
				t.Fatalf("repeated finish changed lifecycle to %d/%d, want 0/1", owner.rollbackCalls, owner.closeCalls)
			}
		})
	}
}

func TestHostArgumentTransactionFinishRollsBackActiveScopeOnlyOnce(t *testing.T) {
	owner := &atomicHostTransactionCoordinator{}
	scope := &hostArgumentTransactionScope{
		transaction: &atomicHostTransaction{owner: owner},
		state: hostArgumentTransactionActive,
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("finish active transaction: %v", err)
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("repeat finish: %v", err)
	}
	if owner.rollbackCalls != 1 || owner.closeCalls != 1 {
		t.Fatalf("Rollback/Close calls = %d/%d, want exactly 1/1", owner.rollbackCalls, owner.closeCalls)
	}
	if scope.state != hostArgumentTransactionRolledBack {
		t.Fatalf("terminal state = %q, want rolled-back", hostArgumentTransactionStateName(scope.state))
	}
}

func TestHostArgumentTransactionRollbackAcceptsNilContext(t *testing.T) {
	owner := &atomicHostTransactionCoordinator{}
	scope := &hostArgumentTransactionScope{
		transaction: &atomicHostTransaction{owner: owner},
		state: hostArgumentTransactionActive,
	}
	if err := scope.rollback(); err != nil {
		t.Fatalf("rollback with nil context: %v", err)
	}
	if owner.rollbackCalls != 1 || owner.rollbackContextErr != nil {
		t.Fatalf("Rollback calls/context error = %d/%v, want 1/nil", owner.rollbackCalls, owner.rollbackContextErr)
	}
}

func TestHostProcedurePreservesCommittedHostValuesWhenClosePanics(t *testing.T) {
	const moduleName = "HostTransactionCloseAfterCommitPanic"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	closePanic := errors.New("transaction close panicked after commit")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(40)},
		panicCloseCause: closePanic,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, closePanic) {
		t.Fatalf("invoke error = %v, want Close panic cause", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}

	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitted ||
		!outcome.CommitAttempted || !outcome.CommitSucceeded || outcome.CommitOutcomeUnknown {
		t.Fatalf("transaction outcome = %#v, want committed state despite Close panic", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded || outcome.RollbackError != nil ||
		!outcome.CloseAttempted || outcome.CloseSucceeded || !errors.Is(outcome.CloseError, closePanic) {
		t.Fatalf("cleanup outcome = %#v, want no Rollback and recorded Close panic", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 41 {
		t.Fatalf("Host value = %d, want committed value 41 despite Close panic", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostProcedureMixedScalarArrayConflictPublishesNeitherStagedWrite(t *testing.T) {
	const moduleName = "HostAtomicMixedScalarArrayConflict"
	for _, conflictLocation := range []string{"cell-B1", "array-A1"} {
		t.Run(conflictLocation, func(t *testing.T) {
			evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: moduleName, Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
						{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
						{Name: "marker", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44: marker = marker + 1"),
				},
			}
			if err := evaluation.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }

			bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
			arrayValue, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
			if err != nil { t.Fatal(err) }
			_ = arrayValue.SetArrayAt([]int64{0}, runtime.Long(10))
			_ = arrayValue.SetArrayAt([]int64{1}, runtime.Long(20))
			coordinator := &atomicHostTransactionCoordinator{
				values: map[string]runtime.Variant{"cell-B1": runtime.Long(5)},
				arrayValues: map[string]runtime.Variant{"array-A1": arrayValue},
				arrayMetadata: map[string]runtime.ArrayArgumentMetadata{
					"array-A1": {ElementDefault: runtime.Long(0), Bounds: bounds},
				},
			}
			coordinator.beforeCommit = func() {
				// Simulate an independent Host writer winning after VBA has
				// staged both the scalar and array replacements.
				coordinator.versions[conflictLocation]++
				if conflictLocation == "cell-B1" {
					coordinator.values["cell-B1"] = runtime.Long(99)
					return
				}
				externalArray, buildErr := runtime.ArrayWithBounds(bounds, runtime.Long(0))
				if buildErr != nil { t.Fatalf("build competing array: %v", buildErr) }
				_ = externalArray.SetArrayAt([]int64{0}, runtime.Long(77))
				_ = externalArray.SetArrayAt([]int64{1}, runtime.Long(20))
				coordinator.arrayValues["array-A1"] = externalArray
				coordinator.arrayMetadata["array-A1"] = runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds}
			}
			arrayReference := &atomicHostArrayTransactionReference{
				atomicHostTransactionReference: &atomicHostTransactionReference{
					coordinator: coordinator, domain: "workbook-1",
					location: runtime.HostArgumentTransactionLocation{Identity: "array-A1", Handle: "opaque:array-A1"},
				},
				metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
			}
			scalarReference := &atomicHostTransactionReference{
				coordinator: coordinator, domain: "workbook-1",
				location: runtime.HostArgumentTransactionLocation{Identity: "cell-B1", Handle: "opaque:cell-B1"},
			}
			_, _, err = evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Mutate", []HostCallArgument{
				{Value: runtime.Empty(), Reference: arrayReference},
				{Value: runtime.Empty(), Reference: scalarReference},
			})
			if !errors.Is(err, runtime.ErrHostArgumentTransactionConflict) {
				t.Fatalf("invoke error = %v, want transaction conflict", err)
			}
			if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
				t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
					coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
			}

			scalar, conversionErr := coordinator.values["cell-B1"].Int64()
			if conversionErr != nil { t.Fatalf("read final scalar: %v", conversionErr) }
			if conflictLocation == "cell-B1" {
				if scalar != 99 { t.Fatalf("conflicting scalar = %d, want competing value 99", scalar) }
			} else if scalar != 5 {
				t.Fatalf("non-conflicting scalar = %d, want original value 5 (staged increment must not leak)", scalar)
			}

			finalArray := coordinator.arrayValues["array-A1"]
			finalBounds, boundsErr := finalArray.ArrayBounds()
			if boundsErr != nil { t.Fatalf("read final array bounds: %v", boundsErr) }
			if conflictLocation == "array-A1" {
				if !reflect.DeepEqual(finalBounds, bounds) { t.Fatalf("competing array bounds = %#v, want %#v", finalBounds, bounds) }
				got, getErr := finalArray.ArrayAt([]int64{0})
				if getErr != nil { t.Fatalf("read competing array element: %v", getErr) }
				value, intErr := got.Int64()
				if intErr != nil || value != 77 { t.Fatalf("competing array element = %d, %v; want 77", value, intErr) }
			} else {
				if !reflect.DeepEqual(finalBounds, bounds) { t.Fatalf("non-conflicting array bounds = %#v, want original %#v (staged ReDim must not leak)", finalBounds, bounds) }
				got, getErr := finalArray.ArrayAt([]int64{0})
				if getErr != nil { t.Fatalf("read original array element: %v", getErr) }
				value, intErr := got.Int64()
				if intErr != nil || value != 10 { t.Fatalf("non-conflicting array element = %d, %v; want original 10", value, intErr) }
			}
			if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, bounds) {
				t.Fatalf("array metadata bounds = %#v, want original %#v", coordinator.arrayMetadata["array-A1"].Bounds, bounds)
			}
		})
	}
}


func TestHostProcedureDoesNotRollbackWhenCommitReturnsContextCanceled(t *testing.T) {
	const moduleName = "HostTransactionCommitCanceled"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	commitErr := context.Canceled
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
		commitErr: commitErr,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(),
		moduleName,
		"Increment",
		[]HostCallArgument{{Value:runtime.Empty(), Reference:reference}},
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("invocation error = %v, want context.Canceled", err)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want unchanged value 10 after definite Commit failure", got)
	}
}


func TestHostProcedurePreservesCanceledAndUnknownCommitOutcomeTogether(t *testing.T) {
	const moduleName = "HostTransactionCanceledUnknownOutcome"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name:"value", Type:&ast.TypeReference{Name:"Long"}, Passing:ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	adapterErr := errors.Join(
		context.Canceled,
		fmt.Errorf("%w: transport closed after dispatch", runtime.ErrHostArgumentCommitOutcomeUnknown),
	)
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1":runtime.Long(40)},
		commitErr: adapterErr,
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity:"cell-A1", Handle:"opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		moduleName,
		"Increment",
		[]HostCallArgument{{Value:runtime.Empty(), Reference:reference}},
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("invoke error = %v, want context.Canceled preserved", err)
	}
	if !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("invoke error = %v, want unknown Commit outcome preserved", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invoke error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown {
		t.Fatalf("transaction outcome = %#v, want terminal unknown publication state", outcome)
	}
	if outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!outcome.CloseAttempted || !outcome.CloseSucceeded {
		t.Fatalf("cleanup outcome = %#v, want no Rollback and successful Close", outcome)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostProcedureRetainsFailedTransactionCloseUntilContextTeardownRetry(t *testing.T) {
	firstCloseErr := errors.New("transaction Close failed at invocation boundary")
	secondCloseErr := errors.New("transaction Close failed during first context teardown")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
		versions: map[string]uint64{"cell-A1": 1},
		closeErrs: []error{firstCloseErr, secondCloseErr, nil},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:A1"}
	reference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1", location: location}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "TransactionCloseRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments("TransactionCloseRetry", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(invokeErr, firstCloseErr) {
		t.Fatalf("invocation error = %v, want first Close failure", invokeErr)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending transaction cleanup callbacks = %d, want 1", len(ctx.pendingTransactionCleanup))
	}
	if coordinator.closeCalls != 1 {
		t.Fatalf("Close calls after invocation = %d, want 1", coordinator.closeCalls)
	}

	if err := ctx.Close(); !errors.Is(err, secondCloseErr) {
		t.Fatalf("first context Close = %v, want second Close failure", err)
	}
	if len(ctx.pendingTransactionCleanup) != 1 || ctx.closed {
		t.Fatal("failed context cleanup was not retained for another Close attempt")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close should finish retained transaction cleanup: %v", err)
	}
	if coordinator.closeCalls != 3 {
		t.Fatalf("transaction Close calls = %d, want initial failure plus two context retries", coordinator.closeCalls)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 {
		t.Fatalf("terminal transaction calls after cleanup retries = Commit:%d Rollback:%d, want 1/0", coordinator.commitCalls, coordinator.rollbackCalls)
	}
	if len(ctx.pendingTransactionCleanup) != 0 || !ctx.closed {
		t.Fatal("successful retry did not discharge transaction cleanup and close context")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("repeated completed context Close: %v", err)
	}
	if coordinator.closeCalls != 3 {
		t.Fatalf("repeated completed Close invoked adapter again: %d", coordinator.closeCalls)
	}
}


func TestHostProcedureRetainsPanickingTransactionCloseForContextRetry(t *testing.T) {
	closePanic := errors.New("transaction Close panic cause")
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
		versions: map[string]uint64{"cell-A1": 1},
		panicCloseCause: closePanic,
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:A1"}
	reference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1", location: location}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "TransactionClosePanicRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments("TransactionClosePanicRetry", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(invokeErr, closePanic) || !strings.Contains(invokeErr.Error(), "Close panicked") {
		t.Fatalf("invocation error = %v, want contextual Close panic preserving cause", invokeErr)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(invokeErr, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError", invokeErr)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateCommitted || transactionErr.Outcome.CloseSucceeded || !errors.Is(transactionErr.Outcome.CloseError, closePanic) {
		t.Fatalf("original transaction outcome = %#v, want committed with original Close panic", transactionErr.Outcome)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending transaction cleanup callbacks = %d, want 1", len(ctx.pendingTransactionCleanup))
	}
	coordinator.panicCloseCause = nil
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry transaction after panic: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("Close calls = %d, want initial panic plus successful context retry", coordinator.closeCalls)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateCommitted || transactionErr.Outcome.CloseSucceeded || !errors.Is(transactionErr.Outcome.CloseError, closePanic) {
		t.Fatalf("context retry mutated original invocation outcome: %#v", transactionErr.Outcome)
	}
	if !ctx.closed || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("context cleanup after retry: closed=%v pending=%d, want true/0", ctx.closed, len(ctx.pendingTransactionCleanup))
	}
}


type partialBeginOperationClosePanicCoordinator struct {
	*atomicHostTransactionCoordinator
	panicCause error
}

func (c *partialBeginOperationClosePanicCoordinator) BeginOperation(
	ctx context.Context,
	domain string,
	operation runtime.HostArgumentTransactionOperation,
	locations []runtime.HostArgumentTransactionLocation,
) (runtime.HostArgumentTransaction, error) {
	tx, err := c.atomicHostTransactionCoordinator.BeginOperation(ctx, domain, operation, locations)
	if tx == nil {
		return nil, err
	}
	return &panicOnceCloseHostTransaction{
		HostArgumentTransaction: tx,
		panicCause:              c.panicCause,
	}, err
}

func TestRecoverableBeginOperationRetainsPartialHandleWhenClosePanics(t *testing.T) {
	const moduleName = "RecoverablePartialBeginOperation"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := evaluation.RegisterModule(&ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}); err != nil {
		t.Fatalf("register module: %v", err)
	}

	beginErr := errors.New("recoverable BeginOperation reservation initialization failed")
	closePanic := errors.New("recoverable partial handle Close panic")
	base := &atomicHostTransactionCoordinator{
		values:                       map[string]runtime.Variant{"cell-A1": runtime.Long(73)},
		versions:                     map[string]uint64{"cell-A1": 9},
		beginErr:                     beginErr,
		returnTransactionOnBeginError: true,
	}
	coordinator := &partialBeginOperationClosePanicCoordinator{
		atomicHostTransactionCoordinator: base,
		panicCause:                       closePanic,
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:A1"}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain:      "workbook-1",
		location:    location,
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArgumentsOperationMetadataContext(
		context.Background(),
		"operation-partial-begin-0001",
		[]byte("request-version=1"),
		moduleName,
		"Increment",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(err, beginErr) {
		t.Fatalf("invocation error = %v, want BeginOperation error", err)
	}
	if !errors.Is(err, closePanic) {
		t.Fatalf("invocation error = %v, want partial transaction Close panic", err)
	}
	if base.operationCalls != 1 || base.beginCalls != 1 {
		t.Fatalf("BeginOperation/Begin calls = %d/%d, want 1/1", base.operationCalls, base.beginCalls)
	}
	if base.rollbackCalls != 0 || base.closeCalls != 1 {
		t.Fatalf("Rollback/Close calls = %d/%d, want 0/1", base.rollbackCalls, base.closeCalls)
	}
	if len(evaluation.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want 1", len(evaluation.pendingTransactionCleanup))
	}
	if got, _ := base.values["cell-A1"].Int64(); got != 73 {
		t.Fatalf("Host value = %d, want unchanged 73", got)
	}
	if err := evaluation.Close(); err != nil {
		t.Fatalf("EvaluationContext cleanup retry: %v", err)
	}
	if base.closeCalls != 2 {
		t.Fatalf("Close calls after teardown retry = %d, want 2", base.closeCalls)
	}
}

func TestRecoverableBeginOperationPanicLeavesUnreturnedResourcesAdapterOwned(t *testing.T) {
	const moduleName = "RecoverableBeginOperationPanic"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := evaluation.RegisterModule(&ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}); err != nil {
		t.Fatalf("register module: %v", err)
	}
	base := &atomicHostTransactionCoordinator{
		values:                    map[string]runtime.Variant{"cell-A1": runtime.Long(12)},
		versions:                  map[string]uint64{"cell-A1": 2},
		panicBeginAfterAllocation: true,
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:A1"}
	reference := &atomicHostTransactionReference{
		coordinator: base,
		domain:      "workbook-1",
		location:    location,
	}
	_, _, err := evaluation.InvokePublicProcedureWithHostArgumentsOperationMetadataContext(
		context.Background(),
		"operation-begin-panic-0001",
		[]byte("request-version=1"),
		moduleName,
		"Increment",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil || !strings.Contains(err.Error(), "BeginOperation panicked") {
		t.Fatalf("invocation error = %v, want BeginOperation panic", err)
	}
	if base.operationCalls != 1 || base.beginCalls != 1 || base.orphanedBeginResources != 1 {
		t.Fatalf("operation/begin/orphaned resources = %d/%d/%d, want 1/1/1", base.operationCalls, base.beginCalls, base.orphanedBeginResources)
	}
	if base.rollbackCalls != 0 || base.closeCalls != 0 {
		t.Fatalf("Rollback/Close calls = %d/%d, want 0/0 because no handle was returned", base.rollbackCalls, base.closeCalls)
	}
	if len(evaluation.pendingTransactionCleanup) != 0 {
		t.Fatalf("pending cleanup callbacks = %d, want 0 when no handle was returned", len(evaluation.pendingTransactionCleanup))
	}
	if got, _ := base.values["cell-A1"].Int64(); got != 12 {
		t.Fatalf("Host value = %d, want unchanged 12", got)
	}
}

func TestHostProcedurePassesCallerOperationIdentityToRecoverableCoordinator(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(4)},
		versions: map[string]uint64{"cell-A1": 1},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:A1"}
	reference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1", location: location}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "RecoverableOperation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}); err != nil {
		t.Fatalf("register module: %v", err)
	}
	metadata := []byte("request-version=7;business-key=invoice-42")
	_, _, err := ctx.InvokePublicProcedureWithHostArgumentsOperationMetadataContext(
		context.Background(), "operation-2026-00042", metadata, "RecoverableOperation", "Increment",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("recoverable invocation: %v", err)
	}
	if coordinator.operationCalls != 1 || coordinator.beginCalls != 1 {
		t.Fatalf("operation Begin calls = %d, legacy Begin calls = %d, want 1/1", coordinator.operationCalls, coordinator.beginCalls)
	}
	got := coordinator.lastOperation
	if got.OperationID != "operation-2026-00042" {
		t.Fatalf("operation ID = %q", got.OperationID)
	}
	if got.OperationKind != "vba-procedure-call" || got.ModuleName != "recoverableoperation" || got.ProcedureName != "increment" {
		t.Fatalf("operation descriptor = %+v", got)
	}
	if got.Fingerprint == "" || len(got.Fingerprint) != 64 {
		t.Fatalf("fingerprint = %q, want SHA-256 hex", got.Fingerprint)
	}
	if string(got.Metadata) != string(metadata) {
		t.Fatalf("operation metadata = %q, want %q", got.Metadata, metadata)
	}
	metadata[0] = 'X'
	if got.Metadata[0] == 'X' {
		t.Fatal("coordinator operation metadata aliases caller memory")
	}
}

func TestHostProcedureInvocationFingerprintBindsMetadataAndTargetLocations(t *testing.T) {
	locations := []runtime.HostArgumentTransactionLocation{
		{Identity: "cell-A1", Handle: "handle-a"},
		{Identity: "cell-B2", Handle: "handle-b"},
	}
	base := fingerprintHostArgumentInvocation("coordinator", "workbook", "vba-procedure-call", "module", "procedure", locations, []byte("payload-a"))
	if base == "" {
		t.Fatal("fingerprint is empty")
	}
	same := fingerprintHostArgumentInvocation("coordinator", "workbook", "vba-procedure-call", "module", "procedure", locations, []byte("payload-a"))
	if same != base {
		t.Fatalf("same invocation fingerprint changed: %q != %q", same, base)
	}
	differentMetadata := fingerprintHostArgumentInvocation("coordinator", "workbook", "vba-procedure-call", "module", "procedure", locations, []byte("payload-b"))
	if differentMetadata == base {
		t.Fatal("different canonical metadata produced the same fingerprint")
	}
	differentLocation := fingerprintHostArgumentInvocation("coordinator", "workbook", "vba-procedure-call", "module", "procedure", locations[:1], []byte("payload-a"))
	if differentLocation == base {
		t.Fatal("different target locations produced the same fingerprint")
	}
}


func TestHostProcedureInvocationFingerprintBindsEveryExecutionNamespace(t *testing.T) {
	locations := []runtime.HostArgumentTransactionLocation{
		{Identity: "cell-A1", Handle: "opaque-A1"},
	}
	base := fingerprintHostArgumentInvocation(
		"coordinator-A", "workbook-A", "vba-procedure-call",
		"module-A", "procedure-A", locations, []byte("canonical-request"),
	)
	if base == "" {
		t.Fatal("base fingerprint is empty")
	}
	cases := []struct {
		name string
		got  string
	}{
		{
			name: "coordinator",
			got: fingerprintHostArgumentInvocation(
				"coordinator-B", "workbook-A", "vba-procedure-call",
				"module-A", "procedure-A", locations, []byte("canonical-request"),
			),
		},
		{
			name: "domain",
			got: fingerprintHostArgumentInvocation(
				"coordinator-A", "workbook-B", "vba-procedure-call",
				"module-A", "procedure-A", locations, []byte("canonical-request"),
			),
		},
		{
			name: "operation kind",
			got: fingerprintHostArgumentInvocation(
				"coordinator-A", "workbook-A", "different-operation",
				"module-A", "procedure-A", locations, []byte("canonical-request"),
			),
		},
		{
			name: "module",
			got: fingerprintHostArgumentInvocation(
				"coordinator-A", "workbook-A", "vba-procedure-call",
				"module-B", "procedure-A", locations, []byte("canonical-request"),
			),
		},
		{
			name: "procedure",
			got: fingerprintHostArgumentInvocation(
				"coordinator-A", "workbook-A", "vba-procedure-call",
				"module-A", "procedure-B", locations, []byte("canonical-request"),
			),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got == "" || tc.got == base {
				t.Fatalf("changing %s did not change the invocation fingerprint: %q", tc.name, tc.got)
			}
		})
	}
}



func TestHostProcedureArrayStagePanicAfterPartialMutationRollsBackValueAndMetadataBuffers(t *testing.T) {
	const moduleName = "HostArrayStagePanicPartialMutation"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Resize", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, "ReDim Preserve values(-1 To 3): values(3) = 44"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("array adapter panicked after writing staging buffers")
	coordinator := &atomicHostTransactionCoordinator{
		arrayValues: map[string]runtime.Variant{"array-A1": value},
		arrayMetadata: map[string]runtime.ArrayArgumentMetadata{
			"array-A1": {ElementDefault: runtime.Long(0), Bounds: bounds},
		},
		panicStageArrayCause: panicCause,
		stageArrayMutateBeforeFailure: true,
	}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference: &atomicHostTransactionReference{
			coordinator: coordinator,
			domain: "workbook-1",
			location: runtime.HostArgumentTransactionLocation{Identity: "array-A1", Handle: "opaque:array-A1"},
		},
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: bounds},
	}
	_, _, err = evaluation.InvokePublicProcedureWithHostArguments(moduleName, "Resize", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !errors.Is(err, panicCause) {
		t.Fatalf("invocation error = %v, want array Stage panic cause", err)
	}
	if coordinator.lastTransaction == nil {
		t.Fatal("coordinator did not retain transaction handle")
	}
	if len(coordinator.lastTransaction.stagedArrays) != 0 ||
		len(coordinator.lastTransaction.stagedArrayMetadata) != 0 {
		t.Errorf("private staged array state after Rollback = %d/%d, want 0/0",
			len(coordinator.lastTransaction.stagedArrays), len(coordinator.lastTransaction.stagedArrayMetadata))
	}
	gotBounds, boundsErr := coordinator.arrayValues["array-A1"].ArrayBounds()
	if boundsErr != nil || !reflect.DeepEqual(gotBounds, bounds) {
		t.Errorf("published array bounds after panic = %#v, %v; want %#v", gotBounds, boundsErr, bounds)
	}
	if !reflect.DeepEqual(coordinator.arrayMetadata["array-A1"].Bounds, bounds) {
		t.Errorf("published array metadata after panic = %#v, want %#v", coordinator.arrayMetadata["array-A1"].Bounds, bounds)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateRolledBack ||
		!transactionErr.Outcome.RollbackAttempted || !transactionErr.Outcome.RollbackSucceeded ||
		transactionErr.Outcome.CommitAttempted {
		t.Errorf("transaction outcome = %#v; want successful rollback and no Commit", transactionErr.Outcome)
	}
	if coordinator.stageArrayCalls != 1 || coordinator.rollbackCalls != 1 || coordinator.commitCalls != 0 {
		t.Errorf("StageArray/Rollback/Commit calls = %d/%d/%d, want 1/1/0",
			coordinator.stageArrayCalls, coordinator.rollbackCalls, coordinator.commitCalls)
	}
}


// A Host argument supplied to a ByVal parameter is a value snapshot even when
// the same adapter reference is also supplied to a ByRef parameter. The local
// ByVal reassignment must not join the ByRef alias group or be written back.
func TestHostProcedureMixedByValAndByRefSameReferenceKeepsValueSemantics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostMixedByValByRef",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "snapshot", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "actual", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "snapshot = snapshot + 100: actual = actual + snapshot"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	events := make([]string, 0, 4)
	reference := &transactionalHostScalarReference{
		identity: "mixed-byval-byref-cell",
		value: runtime.Long(5),
		failAt: map[int]error{},
		panicAt: map[int]any{},
		events: &events,
		name: "shared",
	}

	_, updated, err := ctx.InvokePublicProcedureWithHostArguments("HostMixedByValByRef", "Mutate", []HostCallArgument{
		// A ByVal parameter is a value input: it may not carry a Host storage
		// reference even when the same adapter location is also supplied ByRef.
		{Value: runtime.Long(5)},
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke mixed ByVal/ByRef procedure: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 110 {
		t.Fatalf("Host value = %d, want 110 (ByRef receives the original cell plus the local ByVal snapshot)", got)
	}
	if reference.reads != 1 {
		t.Fatalf("Host reads = %d, want 1 (only the ByRef staging read)", reference.reads)
	}
	if reference.writes != 1 {
		t.Fatalf("Host writes = %d, want exactly one ByRef publication", reference.writes)
	}
	if len(events) != 1 || events[0] != "shared:1" {
		t.Fatalf("Host write events = %#v, want only the ByRef write", events)
	}
	if len(updated) != 2 {
		t.Fatalf("updated arguments = %d, want 2", len(updated))
	}
}


type sharedLegacyAliasScalarReference struct {
	identity string
	value *runtime.Variant
	name string
	reads int
	writes int
	failWrites map[int]error
	errorAfterWrites map[int]error
	panicWrites map[int]any
	events *[]string
}

func (r *sharedLegacyAliasScalarReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *sharedLegacyAliasScalarReference) Write(value runtime.Variant) error {
	r.writes++
	if r.events != nil {
		*r.events = append(*r.events, fmt.Sprintf("%s:%d", r.name, r.writes))
	}
	if err := r.failWrites[r.writes]; err != nil {
		return err
	}
	*r.value = value.Clone()
	if panicValue, ok := r.panicWrites[r.writes]; ok {
		panic(panicValue)
	}
	if err := r.errorAfterWrites[r.writes]; err != nil {
		return err
	}
	return nil
}

func (r *sharedLegacyAliasScalarReference) ArgumentReferenceIdentity() string {
	return r.identity
}

// A later distinct location fails after the earlier canonical alias group has
// been published. Compensation must visit each physical location once, in
// reverse order, and must never write through a duplicate alias wrapper.
func TestHostProcedureWriteFailureCompensatesDistinctAliasGroupsOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostDistinctAliasRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "alias", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: alias = alias + 20: second = second + 30"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 4)
	shared := runtime.Long(1)
	first := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "first",
		events: &events, failWrites: map[int]error{},
	}
	alias := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "alias",
		events: &events, failWrites: map[int]error{},
	}
	secondValue := runtime.Long(2)
	writeFailure := errors.New("second location write failed")
	second := &sharedLegacyAliasScalarReference{
		identity: "second-cell", value: &secondValue, name: "second",
		events: &events, failWrites: map[int]error{1: writeFailure},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostDistinctAliasRollback", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: alias},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected second distinct location write to fail")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 3 || !errors.Is(err, writeFailure) {
		t.Fatalf("primary write failure = %#v, want argument 3 and original cause", writeErr)
	}
	if len(writeErr.RollbackErrors) != 0 {
		t.Fatalf("rollback errors = %#v, want successful compensation", writeErr.RollbackErrors)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatal("successful compensation must report consistent Host storage")
	}
	wantEvents := []string{"first:1", "second:1", "second:2", "first:2"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("write/compensation order = %#v, want %#v", events, wantEvents)
	}
	if first.reads != 1 || alias.reads != 0 || second.reads != 1 {
		t.Fatalf("Read calls first/alias/second = %d/%d/%d, want 1/0/1", first.reads, alias.reads, second.reads)
	}
	if first.writes != 2 || alias.writes != 0 || second.writes != 2 {
		t.Fatalf("Write calls first/alias/second = %d/%d/%d, want 2/0/2", first.writes, alias.writes, second.writes)
	}
	if got, _ := shared.Int64(); got != 1 {
		t.Fatalf("shared aliased storage = %d, want restored original 1", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("second storage = %d, want original 2", got)
	}
}


func TestHostProcedureAliasGroupCompensationFailureIsReportedOnceAtCanonicalInput(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostDistinctAliasRollbackFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "alias", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: alias = alias + 20: second = second + 30"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 4)
	shared := runtime.Long(1)
	rollbackFailure := errors.New("canonical alias storage rollback failed")
	first := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "first",
		events: &events, failWrites: map[int]error{2: rollbackFailure},
	}
	alias := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "alias",
		events: &events, failWrites: map[int]error{},
	}
	secondValue := runtime.Long(2)
	writeFailure := errors.New("second location write failed")
	second := &sharedLegacyAliasScalarReference{
		identity: "second-cell", value: &secondValue, name: "second",
		events: &events, failWrites: map[int]error{1: writeFailure},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostDistinctAliasRollbackFailure", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: alias},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected primary write and canonical compensation failures")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 3 || !errors.Is(err, writeFailure) {
		t.Fatalf("primary write failure = %#v, want argument 3 and original cause", writeErr)
	}
	if len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("rollback errors = %#v, want exactly one canonical alias-group failure", writeErr.RollbackErrors)
	}
	if writeErr.RollbackErrors[0].InputIndex != 1 || !errors.Is(err, rollbackFailure) {
		t.Fatalf("rollback error = %#v, want canonical first input 1 and original cause", writeErr.RollbackErrors[0])
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("failed canonical compensation must report potentially inconsistent Host storage")
	}
	wantEvents := []string{"first:1", "second:1", "second:2", "first:2"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("write/compensation order = %#v, want %#v", events, wantEvents)
	}
	if first.reads != 1 || alias.reads != 0 || second.reads != 1 {
		t.Fatalf("Read calls first/alias/second = %d/%d/%d, want 1/0/1", first.reads, alias.reads, second.reads)
	}
	if first.writes != 2 || alias.writes != 0 || second.writes != 2 {
		t.Fatalf("Write calls first/alias/second = %d/%d/%d, want 2/0/2", first.writes, alias.writes, second.writes)
	}
	if got, _ := shared.Int64(); got != 31 {
		t.Fatalf("shared storage after failed compensation = %d, want partially committed 31", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("second storage after compensation = %d, want original 2", got)
	}
}


func TestHostProcedureAliasGroupCompensationPanicIsReportedOnceAtCanonicalInput(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostDistinctAliasRollbackPanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "alias", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: alias = alias + 20: second = second + 30"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 4)
	shared := runtime.Long(1)
	panicCause := errors.New("canonical alias rollback panicked after mutation")
	first := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "first",
		events: &events, failWrites: map[int]error{}, panicWrites: map[int]any{2: panicCause},
	}
	alias := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "alias",
		events: &events, failWrites: map[int]error{}, panicWrites: map[int]any{},
	}
	secondValue := runtime.Long(2)
	writeFailure := errors.New("second location write failed")
	second := &sharedLegacyAliasScalarReference{
		identity: "second-cell", value: &secondValue, name: "second",
		events: &events, failWrites: map[int]error{1: writeFailure}, panicWrites: map[int]any{},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostDistinctAliasRollbackPanic", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: alias},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected primary write failure and canonical rollback panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 3 || !errors.Is(err, writeFailure) {
		t.Fatalf("primary failure = %#v, want argument 3", writeErr)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one canonical input 1 failure", writeErr.RollbackErrors)
	}
	var adapterPanic *HostArgumentAdapterPanicError
	if !errors.As(err, &adapterPanic) || !errors.Is(err, panicCause) {
		t.Fatalf("rollback panic not preserved in error chain: %v", err)
	}
	if adapterPanic.Operation != "Write rollback" {
		t.Fatalf("panic operation = %q, want Write rollback", adapterPanic.Operation)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("rollback panic must report potentially inconsistent Host storage")
	}
	wantEvents := []string{"first:1", "second:1", "second:2", "first:2"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("write/compensation order = %#v, want %#v", events, wantEvents)
	}
	if first.reads != 1 || alias.reads != 0 || second.reads != 1 ||
		first.writes != 2 || alias.writes != 0 || second.writes != 2 {
		t.Fatalf("canonical/alias/second I/O = read %d/%d/%d write %d/%d/%d",
			first.reads, alias.reads, second.reads, first.writes, alias.writes, second.writes)
	}
	// The fixture mutates the storage before panicking. The runtime must still
	// report an uncertain compensation outcome rather than infer success.
	if got, _ := shared.Int64(); got != 1 {
		t.Fatalf("shared value after panic-after-mutation = %d, want original 1", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("second value = %d, want original 2", got)
	}
}


func TestHostProcedureLegacyWriteErrorAfterMutationCompensatesCurrentAliasLocation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLegacyWriteAfterMutation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "alias", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: alias = alias + 20: second = second + 30"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := make([]string, 0, 4)
	shared := runtime.Long(1)
	first := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "first",
		events: &events, failWrites: map[int]error{}, errorAfterWrites: map[int]error{}, panicWrites: map[int]any{},
	}
	alias := &sharedLegacyAliasScalarReference{
		identity: "shared-first-cell", value: &shared, name: "alias",
		events: &events, failWrites: map[int]error{}, errorAfterWrites: map[int]error{}, panicWrites: map[int]any{},
	}
	secondValue := runtime.Long(2)
	writeFailure := errors.New("second location mutated and then returned an error")
	second := &sharedLegacyAliasScalarReference{
		identity: "second-cell", value: &secondValue, name: "second",
		events: &events, failWrites: map[int]error{},
		errorAfterWrites: map[int]error{1: writeFailure}, panicWrites: map[int]any{},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLegacyWriteAfterMutation", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: alias},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected Host Write error after mutation")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 3 || !errors.Is(err, writeFailure) {
		t.Fatalf("write error = %#v (%v), want primary failure at argument 3", writeErr, err)
	}
	if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
		t.Fatalf("all legacy locations were compensated; rollback errors = %#v", writeErr.RollbackErrors)
	}
	wantEvents := []string{"first:1", "second:1", "second:2", "first:2"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("write/compensation order = %#v, want %#v", events, wantEvents)
	}
	if first.reads != 1 || alias.reads != 0 || second.reads != 1 ||
		first.writes != 2 || alias.writes != 0 || second.writes != 2 {
		t.Fatalf("canonical/alias/second I/O = read %d/%d/%d write %d/%d/%d",
			first.reads, alias.reads, second.reads, first.writes, alias.writes, second.writes)
	}
	if got, _ := shared.Int64(); got != 1 {
		t.Fatalf("shared alias cell = %d, want restored 1", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("partially-mutated failing cell = %d, want restored 2", got)
	}
}


// ownedSnapshotArrayCoordinator models a Host adapter whose transactional
// ReadArray returns independently retained object-reference snapshots.
type ownedSnapshotArrayCoordinator struct {
	base *atomicHostTransactionCoordinator
	value runtime.Variant
	metadata runtime.ArrayArgumentMetadata
}
func (c *ownedSnapshotArrayCoordinator) Identity() string { return "owned-snapshot-array-coordinator" }
func (c *ownedSnapshotArrayCoordinator) Begin(ctx context.Context, domain string, locations []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	tx, err := c.base.Begin(ctx, domain, locations)
	if err != nil { return nil, err }
	return &ownedSnapshotArrayTransaction{HostArgumentTransaction: tx, value: c.value, metadata: c.metadata}, nil
}
type ownedSnapshotArrayTransaction struct {
	runtime.HostArgumentTransaction
	value runtime.Variant
	metadata runtime.ArrayArgumentMetadata
}
func (tx *ownedSnapshotArrayTransaction) ReadArray(context.Context, runtime.HostArgumentTransactionLocation) (runtime.Variant, runtime.ArrayArgumentMetadata, error) {
	value, err := runtime.CloneOwnedObjectReferences(tx.value)
	if err != nil { return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, err }
	metadata := tx.metadata.Clone()
	metadata.ElementDefault, err = runtime.CloneOwnedObjectReferences(tx.metadata.ElementDefault)
	if err != nil {
		_ = runtime.CloseOwnedObjectReferences(value)
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, err
	}
	return value, metadata, nil
}
func (tx *ownedSnapshotArrayTransaction) StageArray(ctx context.Context, location runtime.HostArgumentTransactionLocation, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) error {
	arrayTx, ok := tx.HostArgumentTransaction.(runtime.HostArgumentArrayTransaction)
	if !ok { return errors.New("underlying transaction does not support arrays") }
	return arrayTx.StageArray(ctx, location, value, metadata)
}
var _ runtime.HostArgumentTransactionCoordinator = (*ownedSnapshotArrayCoordinator)(nil)
var _ runtime.HostArgumentArrayTransaction = (*ownedSnapshotArrayTransaction)(nil)

func newOwnedObjectArrayTransactionFixture(t *testing.T, readMetadata runtime.ArrayArgumentMetadata) (*EvaluationContext, *ownedSnapshotArrayCoordinator, *atomicHostArrayTransactionReference, *hostStageReferenceOwner) {
	t.Helper()
	const moduleName = "HostOwnedObjectArrayTransaction"
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	module := &ast.Module{
		Name: moduleName, Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Touch", ast.SubProcedure, []*ast.Parameter{
				{Name:"values", Type:&ast.TypeReference{Name:"Object"}, Passing:ast.ByRef, Dimensions:[]*ast.ArrayBound{{}}},
			}, nil, ""),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	object := &hostStageReferenceOwner{}
	bounds := []runtime.ArrayBound{{Lower:0, Upper:0}}
	// ArrayWithBounds already seeds every element with the object, so the
	// fixture must not additionally SetArrayAt: that would acquire a lease the
	// fixture never releases (it is not an owned Host snapshot).
	value, err := runtime.ArrayWithBounds(bounds, runtime.ObjectValue(object))
	if err != nil { t.Fatal(err) }
	metadata := runtime.ArrayArgumentMetadata{ElementDefault:runtime.ObjectValue(object), Bounds:bounds}
	readMetadata.ElementDefault = runtime.ObjectValue(object)
	base := &atomicHostTransactionCoordinator{
		arrayValues: map[string]runtime.Variant{"array-owned":value},
		arrayMetadata: map[string]runtime.ArrayArgumentMetadata{"array-owned":metadata},
	}
	coordinator := &ownedSnapshotArrayCoordinator{base:base, value:value, metadata:readMetadata}
	reference := &atomicHostArrayTransactionReference{
		atomicHostTransactionReference:&atomicHostTransactionReference{
			coordinator:coordinator, domain:"workbook-1",
			location:runtime.HostArgumentTransactionLocation{Identity:"array-owned", Handle:"opaque:array-owned"},
		},
		metadata:metadata,
	}
	return evaluation, coordinator, reference, object
}

func TestHostProcedureTransactionalReadArrayReleasesOwnedElementAndDefaultSnapshots(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower:0, Upper:0}}
	metadata := runtime.ArrayArgumentMetadata{ElementDefault:runtime.Empty(), Bounds:bounds}
	evaluation, coordinator, reference, owner := newOwnedObjectArrayTransactionFixture(t, metadata)
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostOwnedObjectArrayTransaction", "Touch", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("invoke object array transaction: %v", err) }
	if coordinator.base.beginCalls != 1 || coordinator.base.commitCalls != 1 || coordinator.base.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/close = %d/%d/%d, want 1/1/1", coordinator.base.beginCalls, coordinator.base.commitCalls, coordinator.base.closeCalls)
	}
	owner.mu.Lock()
	active, releases := owner.active, owner.releases
	owner.mu.Unlock()
	// The fixture shares one object between the array element and the array's
	// element default, so every owned clone of the snapshot counts twice:
	// ReadArray transfers 2 leases for the value plus 1 for the metadata
	// default, and initializeOwned retains two independent copies (4 leases).
	// Successful teardown must release all seven.
	if active != 0 || releases != 7 {
		t.Fatalf("object leases after successful array invocation = (active=%d, releases=%d), want (0, 7)", active, releases)
	}
}

func TestHostProcedureTransactionalReadArrayReleasesSnapshotsWhenMetadataValidationFails(t *testing.T) {
	// The Host's preflight declaration is valid, but the atomic ReadArray
	// snapshot returns different bounds. Both owned outputs must be released
	// even though the interpreter rejects the snapshot before creating a stage.
	malformed := runtime.ArrayArgumentMetadata{ElementDefault:runtime.Empty(), Bounds:[]runtime.ArrayBound{{Lower:1, Upper:1}}}
	evaluation, coordinator, reference, owner := newOwnedObjectArrayTransactionFixture(t, malformed)
	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostOwnedObjectArrayTransaction", "Touch", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if err == nil || !strings.Contains(err.Error(), "metadata changed") {
		t.Fatalf("invoke error = %v, want transactional array metadata mismatch", err)
	}
	if coordinator.base.beginCalls != 1 || coordinator.base.commitCalls != 0 || coordinator.base.closeCalls != 1 {
		t.Fatalf("transaction lifecycle begin/commit/close = %d/%d/%d, want 1/0/1", coordinator.base.beginCalls, coordinator.base.commitCalls, coordinator.base.closeCalls)
	}
	owner.mu.Lock()
	active, releases := owner.active, owner.releases
	owner.mu.Unlock()
	if active != 0 || releases != 3 {
		t.Fatalf("object leases after rejected ReadArray snapshot = (active=%d, releases=%d), want (0, 3)", active, releases)
	}
}


func TestHostProcedureTransactionalReadArrayRetriesFailedObjectLeaseReleaseOnContextClose(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower:0, Upper:0}}
	metadata := runtime.ArrayArgumentMetadata{ElementDefault:runtime.Empty(), Bounds:bounds}
	evaluation, _, reference, owner := newOwnedObjectArrayTransactionFixture(t, metadata)
	owner.mu.Lock()
	owner.failReleases = 3
	owner.mu.Unlock()
	_, _, invokeErr := evaluation.InvokePublicProcedureWithHostArguments("HostOwnedObjectArrayTransaction", "Touch", []HostCallArgument{
		{Value:runtime.Empty(), Reference:reference},
	})
	if invokeErr == nil || !strings.Contains(invokeErr.Error(), "release Host ByRef staged object references") {
		t.Fatalf("invoke error = %v, want staged object cleanup failure", invokeErr)
	}
	if len(evaluation.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host lease cleanup = %d, want one retry obligation", len(evaluation.pendingHostLeaseCleanup))
	}
	owner.mu.Lock()
	active, releases := owner.active, owner.releases
	owner.mu.Unlock()
	if active != 3 || releases != 4 {
		t.Fatalf("leases before context retry = (active=%d, releases=%d), want (3, 4)", active, releases)
	}
	if err := evaluation.Close(); err != nil {
		t.Fatalf("retry pending Host lease cleanup during EvaluationContext.Close: %v", err)
	}
	owner.mu.Lock()
	active, releases = owner.active, owner.releases
	owner.mu.Unlock()
	if active != 0 || releases != 7 {
		t.Fatalf("leases after context retry = (active=%d, releases=%d), want (0, 7)", active, releases)
	}
}
