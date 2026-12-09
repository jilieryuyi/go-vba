package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type classHostUDTArrayConflictWrapper struct {
	*classHostVersionedArrayWrapper
	externalValue runtime.Variant
	externalMetadata runtime.ArrayArgumentMetadata
}

func (r *classHostUDTArrayConflictWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.storage.compares++
	if expected != r.storage.version {
		return r.storage.version, runtime.ErrHostArrayVersionConflict
	}
	// Model a concurrent Host-side replacement between the VBA snapshot and
	// publication. The adapter must preserve this newer value, not overwrite it.
	r.storage.value = r.externalValue.Clone()
	r.storage.metadata = r.externalMetadata.Clone()
	r.storage.version = r.storage.version + "-external"
	return r.storage.version, runtime.ErrHostArrayVersionConflict
}

func TestClassHostVersionedUDTArrayConflictPreservesConcurrentHostReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	recordType := &ast.TypeReference{Name: "ItemRecord"}
	module := &ast.Module{
		Name: "ClassHostVersionedUDTArrayConflict",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "ItemRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT module: %v", err)
	}
	identity := ctx.userTypeIdentity("ItemRecord")
	defaultRecord := runtime.UserDefinedValueWithIdentity("ItemRecord", identity,
		map[string]runtime.Variant{"Value": runtime.Long(0)})
	initialRecord := runtime.UserDefinedValueWithIdentity("ItemRecord", identity,
		map[string]runtime.Variant{"Value": runtime.Long(5)})
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	initial, err := runtime.ArrayWithBounds(bounds, defaultRecord)
	if err != nil {
		t.Fatalf("create initial UDT array: %v", err)
	}
	if err := initial.SetArrayAt([]int64{-1}, initialRecord); err != nil {
		t.Fatalf("initialize initial UDT array: %v", err)
	}
	storage := &classHostArrayLeaseStorage{
		value: initial,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultRecord,
			Bounds: bounds,
			ElementTypeIdentity: identity,
		},
		version: "udt-v1",
	}
	externalRecord := runtime.UserDefinedValueWithIdentity("ItemRecord", identity,
		map[string]runtime.Variant{"Value": runtime.Long(777)})
	external, err := runtime.ArrayWithBounds(bounds, defaultRecord)
	if err != nil {
		t.Fatalf("create concurrent UDT array: %v", err)
	}
	if err := external.SetArrayAt([]int64{-1}, externalRecord); err != nil {
		t.Fatalf("initialize concurrent UDT array: %v", err)
	}
	lease := &classHostArrayLeaseWrapper{storage: storage}
	versioned := &classHostUDTArrayConflictWrapper{
		classHostVersionedArrayWrapper: &classHostVersionedArrayWrapper{storage: storage},
		externalValue: external,
		externalMetadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultRecord,
			Bounds: bounds,
			ElementTypeIdentity: identity,
		},
	}
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: recordType,
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateConflictingUDTArray",
		Parameters: []*ast.Parameter{arrayParameter("first"), arrayParameter("second")},
		Body: parseStatementsForContext(
			"first(-1).Value = first(-1).Value + 1\n" +
				"second(-1).Value = second(-1).Value + 10",
		),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: module.Name},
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
	if !errors.Is(invokeErr, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("Class Host invocation error = %v; want Host array version conflict", invokeErr)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "udt-v1-external" {
		t.Fatalf("Host array version = %q; want concurrent external version", storage.version)
	}
	got, err := storage.value.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatalf("read concurrent Host array element: %v", err)
	}
	field, err := got.Field("Value")
	if err != nil {
		t.Fatalf("read concurrent UDT field: %v", err)
	}
	if value, valueErr := field.Int64(); valueErr != nil || value != 777 {
		t.Fatalf("concurrent Host UDT field = %v, %v; want 777 (stale VBA value must not overwrite it)", field, valueErr)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose Class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
