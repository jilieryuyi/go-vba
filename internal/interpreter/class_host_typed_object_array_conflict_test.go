package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type classHostObjectArrayConflictWrapper struct {
	*classHostVersionedArrayWrapper
	externalValue runtime.Variant
	externalMetadata runtime.ArrayArgumentMetadata
}

func (r *classHostObjectArrayConflictWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.storage.compares++
	if expected != r.storage.version {
		return r.storage.version, runtime.ErrHostArrayVersionConflict
	}
	r.storage.value = r.externalValue.Clone()
	r.storage.metadata = r.externalMetadata.Clone()
	r.storage.version += "-external"
	return r.storage.version, runtime.ErrHostArrayVersionConflict
}

func TestClassHostTypedObjectArrayConflictPreservesConcurrentHostReplacement(t *testing.T) {
	const (
		typeName = "Customer"
		identity = "project.crm.customer"
	)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: typeName,
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register Customer class: %v", err)
	}

	initialObject := &arrayIdentityTestObject{name: typeName, identity: identity}
	stagedObject := &arrayIdentityTestObject{name: typeName, identity: identity}
	externalObject := &arrayIdentityTestObject{name: typeName, identity: identity}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	newArray := func(first, second interface{}) runtime.Variant {
		value, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
		if err != nil {
			t.Fatalf("create Host Customer array: %v", err)
		}
		if first != nil {
			if err := value.SetArrayAt([]int64{-1}, runtime.ObjectValue(first)); err != nil {
				t.Fatalf("set first Customer element: %v", err)
			}
		}
		if second != nil {
			if err := value.SetArrayAt([]int64{0}, runtime.ObjectValue(second)); err != nil {
				t.Fatalf("set second Customer element: %v", err)
			}
		}
		return value
	}
	initial := newArray(initialObject, initialObject)
	external := newArray(externalObject, externalObject)
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Nothing(),
		Bounds: bounds,
		ObjectTypeName: typeName,
		ObjectTypeIdentity: identity,
	}
	storage := &classHostArrayLeaseStorage{
		value: initial,
		metadata: metadata,
		version: "customer-v1",
	}
	lease := &classHostArrayLeaseWrapper{storage: storage}
	versioned := &classHostObjectArrayConflictWrapper{
		classHostVersionedArrayWrapper: &classHostVersionedArrayWrapper{storage: storage},
		externalValue: external,
		externalMetadata: metadata,
	}
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: typeName, IsObject: true},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ReplaceCustomerThenConflict",
		Parameters: []*ast.Parameter{
			arrayParameter("first"),
			arrayParameter("second"),
			{
				Name: "replacement",
				Type: &ast.TypeReference{Name: typeName, IsObject: true},
				Passing: ast.ByVal,
			},
		},
		Body: parseStatementsForContext(
			"Set first(-1) = replacement\n" +
				"Set second(0) = first(-1)",
		),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostTypedObjectArrayConflict"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}
	_, _, invokeErr := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: lease},
		{Name: "second", Value: runtime.Empty(), Reference: versioned},
		{Name: "replacement", Value: runtime.ObjectValue(stagedObject)},
	})
	if !errors.Is(invokeErr, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("Class Host invocation error = %v; want version conflict", invokeErr)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "customer-v1-external" {
		t.Fatalf("Host array version = %q; want external version", storage.version)
	}
	if err := storage.metadata.ValidateValue(storage.value); err != nil {
		t.Fatalf("concurrent Host array does not match declared metadata: %v", err)
	}
	for _, index := range []int64{-1, 0} {
		element, err := storage.value.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read concurrent Host element %d: %v", index, err)
		}
		object, err := element.Object()
		if err != nil || object != externalObject {
			t.Fatalf("Host element %d = %p, err=%v; want concurrent replacement %p", index, object, err, externalObject)
		}
		typed, ok := object.(interface{ VBATypeIdentity() string })
		if !ok || typed.VBATypeIdentity() != identity {
			t.Fatalf("Host element %d lost project-qualified identity: %T, provider=%t", index, object, ok)
		}
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose Class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
