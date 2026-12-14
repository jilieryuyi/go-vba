package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Host typed object-array element remains a live ByRef location when it is
// forwarded into a nested procedure. The final replacement must be committed
// once for the shared array even though the caller supplied two array aliases.
func TestClassHostTypedObjectArrayElementByRefForwardingCommitsOnce(t *testing.T) {
	const (
		customerName = "Customer"
		customerID   = "project.crm.customer"
	)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: customerName,
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register Customer class: %v", err)
	}

	original := &arrayIdentityTestObject{name: customerName, identity: customerID}
	replacement := &arrayIdentityTestObject{name: customerName, identity: customerID}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		t.Fatalf("create Host Customer array: %v", err)
	}
	if err := value.SetArrayAt([]int64{-1}, runtime.ObjectValue(original)); err != nil {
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

	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: customerName, IsObject: true},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	replaceElement := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ReplaceCustomerElement",
		Parameters: []*ast.Parameter{
			{Name: "target", Type: &ast.TypeReference{Name: customerName, IsObject: true}, Passing: ast.ByRef},
			{Name: "replacement", Type: &ast.TypeReference{Name: customerName, IsObject: true}, Passing: ast.ByVal},
		},
		Body: parseStatementsForContext("Set target = replacement"),
	}
	outer := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ForwardHostCustomerElement",
		Parameters: []*ast.Parameter{
			arrayParameter("first"),
			arrayParameter("second"),
			{Name: "CustomerReplacement", Type: &ast.TypeReference{Name: customerName, IsObject: true}, Passing: ast.ByVal},
		},
		Body: parseStatementsForContext("ReplaceCustomerElement first(-1), CustomerReplacement\nSet second(0) = first(-1)"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostTypedObjectArrayForwarding"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(outer.Name): {outer},
				normalizeIdentifier(replaceElement.Name): {replaceElement},
			},
		},
		fields: NewEnvironment(),
	}
	_, updated, err := instance.invokeNamedProcedure(outer, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: lease},
		{Name: "second", Value: runtime.Empty(), Reference: versioned},
		{Name: "CustomerReplacement", Value: runtime.ObjectValue(replacement)},
	})
	if err != nil {
		t.Fatalf("invoke nested Host object-array ByRef forwarding: %v", err)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "customer-v1-next" {
		t.Fatalf("Host version = %q; want customer-v1-next", storage.version)
	}
	if err := storage.metadata.ValidateValue(storage.value); err != nil {
		t.Fatalf("committed Host metadata validation: %v", err)
	}
	for _, index := range []int64{-1, 0} {
		got, readErr := storage.value.ArrayAt([]int64{index})
		if readErr != nil {
			t.Fatalf("read committed element %d: %v", index, readErr)
		}
		object, objectErr := got.Object()
		if objectErr != nil || object != replacement {
			t.Fatalf("committed element %d = %p, err=%v; want replacement %p", index, object, objectErr, replacement)
		}
	}
	if len(updated) != 3 {
		t.Fatalf("updated argument count = %d; want 3", len(updated))
	}
	for alias := 0; alias < 2; alias++ {
		for _, index := range []int64{-1, 0} {
			got, readErr := updated[alias].Value.ArrayAt([]int64{index})
			if readErr != nil {
				t.Fatalf("read returned alias %d element %d: %v", alias+1, index, readErr)
			}
			object, objectErr := got.Object()
			if objectErr != nil || object != replacement {
				t.Fatalf("returned alias %d element %d = %p, err=%v; want replacement %p",
					alias+1, index, object, objectErr, replacement)
			}
		}
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose Class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
