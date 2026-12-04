package interpreter

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type transactionalHostScalarReference struct {
	identity string
	value runtime.Variant
	writes int
	failAt map[int]error
	events *[]string
	name string
}

func (r *transactionalHostScalarReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *transactionalHostScalarReference) Write(value runtime.Variant) error {
	r.writes++
	*r.events = append(*r.events, fmt.Sprintf("%s:%d", r.name, r.writes))
	if err := r.failAt[r.writes]; err != nil {
		return err
	}
	r.value = value.Clone()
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
