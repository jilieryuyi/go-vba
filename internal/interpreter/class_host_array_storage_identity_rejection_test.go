package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type classHostMismatchedArrayStorageIdentityWrapper struct {
	*classHostVersionedArrayWrapper
}

func (r *classHostMismatchedArrayStorageIdentityWrapper) ArrayStorageIdentity() string {
	return "different-array-storage-location"
}

func TestClassHostArraySplitCapabilitiesRejectMismatchedArrayStorageIdentityBeforeAccess(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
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
	leaseWrapper := &classHostArrayLeaseWrapper{storage: storage}
	versionedWrapper := &classHostMismatchedArrayStorageIdentityWrapper{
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
		Name: "RejectMismatchedArrayStorageIdentity",
		Parameters: []*ast.Parameter{arrayParameter("first"), arrayParameter("second")},
		Body: parseStatementsForContext("first(0) = second(0)"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostArrayMismatchedStorageIdentity"},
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
		t.Fatalf("mismatched array storage identity error = %v; want ErrUnsupportedArgument", err)
	}
	if storage.leaseAcquires != 0 || storage.leaseReleases != 0 {
		t.Fatalf("Lease acquire/release before array identity rejection = %d/%d; want 0/0",
			storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 0 || storage.compares != 0 || storage.reads != 0 || storage.legacyWrites != 0 {
		t.Fatalf("Host access before array identity rejection: snapshots=%d CAS=%d reads=%d writes=%d; want all zero",
			storage.snapshots, storage.compares, storage.reads, storage.legacyWrites)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
