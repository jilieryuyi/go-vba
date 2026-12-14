package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassHostTypedObjectArrayAliasesCommitReplacementAndPreserveIdentity(t *testing.T) {
	const (
		customerTypeName = "Customer"
		customerIdentity = "project.crm.customer"
	)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: customerTypeName,
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register Customer class: %v", err)
	}

	original := &arrayIdentityTestObject{name: customerTypeName, identity: customerIdentity}
	replacement := &arrayIdentityTestObject{name: customerTypeName, identity: customerIdentity}
	value, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 1}},
		runtime.Nothing(),
	)
	if err != nil {
		t.Fatalf("create Host object array: %v", err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.ObjectValue(original)); err != nil {
		t.Fatalf("initialize Host object array: %v", err)
	}
	storage := &classHostArrayLeaseStorage{
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Nothing(),
			Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
			ObjectTypeName: customerTypeName,
			ObjectTypeIdentity: customerIdentity,
		},
		version: "customer-v1",
	}
	lease := &classHostArrayLeaseWrapper{storage: storage}
	versioned := &classHostVersionedArrayWrapper{storage: storage}

	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: customerTypeName, IsObject: true},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ReplaceAliasedCustomerArrayElements",
		Parameters: []*ast.Parameter{
			arrayParameter("first"),
			arrayParameter("second"),
			{
				Name: customerTypeName + "Replacement",
				Type: &ast.TypeReference{Name: customerTypeName, IsObject: true},
				Passing: ast.ByVal,
			},
		},
		Body: parseStatementsForContext(
			"Set first(0) = CustomerReplacement\n" +
				"Set second(1) = first(0)",
		),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostTypedObjectArrayAliases"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, updated, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: lease},
		{Name: "second", Value: runtime.Empty(), Reference: versioned},
		{Name: "CustomerReplacement", Value: runtime.ObjectValue(replacement)},
	})
	if err != nil {
		t.Fatalf("invoke Class Host typed object array procedure: %v", err)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "customer-v1-next" {
		t.Fatalf("Host object array version = %q; want customer-v1-next", storage.version)
	}
	if err := storage.metadata.ValidateValue(storage.value); err != nil {
		t.Fatalf("committed Host object array no longer matches declared metadata: %v", err)
	}
	for _, index := range []int64{0, 1} {
		element, elementErr := storage.value.ArrayAt([]int64{index})
		if elementErr != nil {
			t.Fatalf("read committed object array element %d: %v", index, elementErr)
		}
		object, objectErr := element.Object()
		if objectErr != nil || object != replacement {
			t.Fatalf("committed element %d object = %p, err=%v; want replacement %p", index, object, objectErr, replacement)
		}
		typed, ok := object.(interface {
			VBATypeName() string
			VBATypeIdentity() string
		})
		if !ok || typed.VBATypeName() != customerTypeName || typed.VBATypeIdentity() != customerIdentity {
			t.Fatalf("committed element %d lost declared object identity: %T, provider=%t", index, object, ok)
		}
	}
	if len(updated) != 3 {
		t.Fatalf("updated argument count = %d; want 3", len(updated))
	}
	for aliasIndex := 0; aliasIndex < 2; aliasIndex++ {
		for _, elementIndex := range []int64{0, 1} {
			element, elementErr := updated[aliasIndex].Value.ArrayAt([]int64{elementIndex})
			if elementErr != nil {
				t.Fatalf("read returned alias %d element %d: %v", aliasIndex+1, elementIndex, elementErr)
			}
			object, objectErr := element.Object()
			if objectErr != nil || object != replacement {
				t.Fatalf("returned alias %d element %d = %p, err=%v; want replacement %p",
						aliasIndex+1, elementIndex, object, objectErr, replacement)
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
