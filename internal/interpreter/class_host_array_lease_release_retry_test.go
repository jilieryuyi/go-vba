package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var errClassHostArrayLeaseReleaseOnce = errors.New("injected Class Host array lease release failure")

type classHostArrayFailOnceLeaseWrapper struct {
	*classHostArrayLeaseWrapper
	releaseAttempts int
}

func (r *classHostArrayFailOnceLeaseWrapper) AcquireArgumentLease() (func() error, error) {
	r.storage.leaseAcquires++
	return func() error {
		r.releaseAttempts++
		r.storage.leaseReleases++
		if r.releaseAttempts == 1 {
			return errClassHostArrayLeaseReleaseOnce
		}
		return nil
	}, nil
}

func TestClassHostVersionedArrayCommitRetainsFailedLeaseReleaseForContextClose(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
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
	storage := &classHostArrayLeaseStorage{
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
			ElementTypeIdentity: "class-host-array-long-v1",
		},
		version: "v1",
	}
	lease := &classHostArrayFailOnceLeaseWrapper{
		classHostArrayLeaseWrapper: &classHostArrayLeaseWrapper{storage: storage},
	}
	versioned := &classHostVersionedArrayWrapper{storage: storage}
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
		Name: "CommitArrayBeforeLeaseReleaseRetry",
		Parameters: []*ast.Parameter{arrayParameter("first"), arrayParameter("second")},
		Body: parseStatementsForContext("ReDim Preserve first(0 To 2): first(2) = 40: second(2) = second(2) + 2"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostArrayLeaseReleaseRetry"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, _, invokeErr := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: lease},
		{Name: "second", Value: runtime.Empty(), Reference: versioned},
	})
	if !errors.Is(invokeErr, errClassHostArrayLeaseReleaseOnce) {
		t.Fatalf("Class Host array invocation error = %v; want retained Lease release failure", invokeErr)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(invokeErr, &releaseErr) {
		t.Fatalf("Class Host array invocation error = %v; want HostArgumentLeaseReleaseError", invokeErr)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 || lease.releaseAttempts != 1 {
		t.Fatalf("Lease acquire/release attempts = %d/%d/%d; want 1/1/1",
			storage.leaseAcquires, storage.leaseReleases, lease.releaseAttempts)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("versioned snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "v1-next" {
		t.Fatalf("array version = %q; want committed v1-next", storage.version)
	}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || len(gotBounds) != 1 || gotBounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 2}) {
		t.Fatalf("committed array bounds = %#v, %v; want 0 To 2", gotBounds, boundsErr)
	}
	got, getErr := storage.value.ArrayAt([]int64{2})
	if getErr != nil {
		t.Fatal(getErr)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("committed array element 2 = %v, %v; want 42", got, numberErr)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host lease cleanup = %d; want 1", len(ctx.pendingHostLeaseCleanup))
	}
	if instance.isDisposed() {
		t.Fatal("Class instance was unexpectedly disposed before context close")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retry for committed array's retained Lease: %v", err)
	}
	if storage.leaseReleases != 2 || lease.releaseAttempts != 2 {
		t.Fatalf("Lease release attempts after Close = %d/%d; want 2/2",
			storage.leaseReleases, lease.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending Host lease cleanup after Close = %d; want 0", len(ctx.pendingHostLeaseCleanup))
	}
	if !instance.isDisposed() || !ctx.closed || ctx.closing {
		t.Fatalf("final lifecycle state: disposed=%t closed=%t closing=%t; want true/true/false",
			instance.isDisposed(), ctx.closed, ctx.closing)
	}
}
