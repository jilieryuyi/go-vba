package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassHostVersionedUDTArrayAliasesCommitNestedFieldMutationOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	recordType := &ast.TypeReference{Name: "ItemRecord"}
	module := &ast.Module{
		Name: "ClassHostVersionedUDTArrayAliases",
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
	if identity == "" {
		t.Fatal("missing ItemRecord declaration identity")
	}
	defaultRecord := runtime.UserDefinedValueWithIdentity("ItemRecord", identity,
		map[string]runtime.Variant{"Value": runtime.Long(0)})
	record := runtime.UserDefinedValueWithIdentity("ItemRecord", identity,
		map[string]runtime.Variant{"Value": runtime.Long(5)})
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	array, err := runtime.ArrayWithBounds(bounds, defaultRecord)
	if err != nil {
		t.Fatalf("create Host UDT array: %v", err)
	}
	if err := array.SetArrayAt([]int64{-1}, record); err != nil {
		t.Fatalf("initialize Host UDT array: %v", err)
	}
	storage := &classHostArrayLeaseStorage{
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultRecord,
			Bounds: bounds,
			ElementTypeIdentity: identity,
		},
		version: "udt-v1",
	}
	leaseWrapper := &classHostArrayLeaseWrapper{storage: storage}
	versionedWrapper := &classHostVersionedArrayWrapper{storage: storage}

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
		Name: "MutateUDTArrayAliases",
		Parameters: []*ast.Parameter{
			arrayParameter("first"),
			arrayParameter("second"),
		},
		Body: parseStatementsForContext(
			"first(-1).Value = first(-1).Value + 1\n" +
				"second(-1).Value = second(-1).Value + 10",
		),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostVersionedUDTArrayAliases"},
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
		t.Fatalf("invoke Class Host UDT array aliases: %v", err)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "udt-v1-next" {
		t.Fatalf("Host UDT array version = %q; want udt-v1-next", storage.version)
	}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("Host UDT array bounds = %#v, %v; want %#v", gotBounds, err, bounds)
	}
	gotRecord, err := storage.value.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatalf("read committed UDT element: %v", err)
	}
	gotValue, err := gotRecord.Field("Value")
	if err != nil {
		t.Fatalf("read committed UDT field: %v", err)
	}
	if got, valueErr := gotValue.Int64(); valueErr != nil || got != 16 {
		t.Fatalf("committed UDT Value = %v, %v; want 16", gotValue, valueErr)
	}
	if gotIdentity, identityErr := gotRecord.UserDefinedTypeIdentity(); identityErr != nil || gotIdentity != identity {
		t.Fatalf("committed UDT identity = %q, %v; want %q", gotIdentity, identityErr, identity)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d; want 2", len(updated))
	}
	for index, argument := range updated {
		element, elementErr := argument.Value.ArrayAt([]int64{-1})
		if elementErr != nil {
			t.Fatalf("read updated argument %d: %v", index+1, elementErr)
		}
		field, fieldErr := element.Field("Value")
		if fieldErr != nil {
			t.Fatalf("read updated argument %d field: %v", index+1, fieldErr)
		}
		if got, valueErr := field.Int64(); valueErr != nil || got != 16 {
			t.Fatalf("updated argument %d UDT field = %v, %v; want 16", index+1, field, valueErr)
		}
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
