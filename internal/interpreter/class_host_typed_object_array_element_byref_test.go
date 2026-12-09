package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassHostTypedObjectArrayElementByRefRejectsWrongClassWithoutCommit(t *testing.T) {
	const (
		customerName = "Customer"
		customerID = "project.crm.customer"
	)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, module := range []*ast.Module{
		{Name: customerName, Kind: ast.ClassModule},
		{Name: "WrongCustomer", Kind: ast.ClassModule},
	} {
		if err := ctx.RegisterClassModuleWithIdentity("project.crm", module); err != nil {
			t.Fatalf("register class %s: %v", module.Name, err)
		}
	}
	original := &arrayIdentityTestObject{name: customerName, identity: customerID}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		t.Fatalf("create Host Customer array: %v", err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.ObjectValue(original)); err != nil {
		t.Fatalf("initialize Host Customer array: %v", err)
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Nothing(),
		Bounds: bounds,
		ObjectTypeName: customerName,
		ObjectTypeIdentity: customerID,
	}
	storage := &classHostArrayLeaseStorage{value: value, metadata: metadata, version: "customer-v1"}
	lease := &classHostArrayLeaseWrapper{storage: storage}
	versioned := &classHostVersionedArrayWrapper{storage: storage}

	arrayParameter := &ast.Parameter{
		Name: "items",
		Type: &ast.TypeReference{Name: customerName, IsObject: true},
		Passing: ast.ByRef,
		Dimensions: []*ast.ArrayBound{{}},
	}
	elementParameter := &ast.Parameter{
		Name: "target",
		Type: &ast.TypeReference{Name: customerName, IsObject: true},
		Passing: ast.ByRef,
	}
	replaceElement := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ReplaceCustomerElement",
		Parameters: []*ast.Parameter{elementParameter},
		Body: parseStatementsForContext("Set target = New WrongCustomer"),
	}
	arrayAliasParameter := *arrayParameter
	arrayAliasParameter.Name = "itemsAlias"
	outer := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ForwardHostCustomerElement",
		Parameters: []*ast.Parameter{arrayParameter, &arrayAliasParameter},
		Body: parseStatementsForContext("ReplaceCustomerElement items(0)"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostTypedObjectArrayByRef"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(outer.Name): {outer},
				normalizeIdentifier(replaceElement.Name): {replaceElement},
			},
		},
		fields: NewEnvironment(),
	}
	_, _, invokeErr := instance.invokeNamedProcedure(outer, []HostCallArgument{
		{Name: "items", Value: runtime.Empty(), Reference: lease},
		{Name: "itemsAlias", Value: runtime.Empty(), Reference: versioned},
	})
	if !errors.Is(invokeErr, ErrObjectTypeMismatch) {
		t.Fatalf("Class Host invocation error = %v; want ErrObjectTypeMismatch", invokeErr)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 0 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/0/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "customer-v1" {
		t.Fatalf("Host version = %q; want unchanged customer-v1", storage.version)
	}
	if err := storage.metadata.ValidateValue(storage.value); err != nil {
		t.Fatalf("Host array metadata validation: %v", err)
	}
	got, err := storage.value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read Host Customer element: %v", err)
	}
	object, err := got.Object()
	if err != nil || object != original {
		t.Fatalf("Host Customer element = %p, err=%v; want original %p", object, err, original)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose Class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
