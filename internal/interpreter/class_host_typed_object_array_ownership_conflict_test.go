package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type classHostOwnedCustomerState struct {
	clones          int
	releases        int
	releaseFailures map[string]int
	releaseAttempts map[string]int
}

var errClassHostOwnedCustomerRelease = errors.New("injected Customer Release failure")

type classHostOwnedCustomer struct {
	state    *classHostOwnedCustomerState
	id       string
	closed   bool
}

func (o *classHostOwnedCustomer) VBATypeName() string     { return "Customer" }
func (o *classHostOwnedCustomer) VBATypeIdentity() string { return "project.crm.customer" }
func (o *classHostOwnedCustomer) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.clones++
	return &classHostOwnedCustomer{state: o.state, id: o.id}, nil
}
func (o *classHostOwnedCustomer) Close() error {
	if o.closed {
		return nil
	}
	o.state.releaseAttempts[o.id]++
	if o.state.releaseFailures[o.id] > 0 {
		o.state.releaseFailures[o.id]--
		return errClassHostOwnedCustomerRelease
	}
	o.closed = true
	o.state.releases++
	return nil
}

type classHostOwnedObjectArrayConflictWrapper struct {
	*classHostVersionedArrayWrapper
	external runtime.Variant
}

func (r *classHostOwnedObjectArrayConflictWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.storage.compares++
	r.storage.value = r.external.Clone()
	r.storage.metadata = metadata.Clone()
	r.storage.version += "-external"
	return r.storage.version, runtime.ErrHostArrayVersionConflict
}

func TestClassHostTypedObjectArrayConflictReleasesStagedObjectReferences(t *testing.T) {
	const (
		typeName = "Customer"
		identity = "project.crm.customer"
	)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: typeName, Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register Customer class: %v", err)
	}

	state := &classHostOwnedCustomerState{releaseFailures: map[string]int{"replacement-a": 1, "replacement-b": 1}, releaseAttempts: make(map[string]int)}
	initialObject := &classHostOwnedCustomer{state: state, id: "initial"}
	initial, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := initial.SetArrayAt([]int64{-1}, runtime.ObjectValue(initialObject)); err != nil { t.Fatal(err) }
	externalObject := &arrayIdentityTestObject{name: typeName, identity: identity}
	external, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := external.SetArrayAt([]int64{-1}, runtime.ObjectValue(externalObject)); err != nil { t.Fatal(err) }

	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Nothing(), Bounds: bounds,
		ObjectTypeName: typeName, ObjectTypeIdentity: identity,
	}
	storage := &classHostArrayLeaseStorage{value: initial, metadata: metadata, version: "customer-v1"}
	lease := &classHostArrayLeaseWrapper{storage: storage}
	versioned := &classHostOwnedObjectArrayConflictWrapper{
		classHostVersionedArrayWrapper: &classHostVersionedArrayWrapper{storage: storage},
		external: external,
	}

	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Type: &ast.TypeReference{Name: typeName, IsObject: true},
			Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "StageOwnedCustomerThenConflict",
		Parameters: []*ast.Parameter{
			arrayParameter("first"), arrayParameter("second"),
			{Name: "replacementA", Type: &ast.TypeReference{Name: typeName, IsObject: true}, Passing: ast.ByVal},
			{Name: "replacementB", Type: &ast.TypeReference{Name: typeName, IsObject: true}, Passing: ast.ByVal},
		},
		Body: parseStatementsForContext("Set first(-1) = replacementA: Set first(0) = replacementB"),
	}
	replacementA := &classHostOwnedCustomer{state: state, id: "replacement-a"}
	replacementB := &classHostOwnedCustomer{state: state, id: "replacement-b"}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostOwnedObjectArrayConflict"},
			procedures: map[string][]*ast.ProcedureDeclaration{normalizeIdentifier(procedure.Name): {procedure}},
		},
		fields: NewEnvironment(),
	}

	_, _, invokeErr := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: lease},
		{Name: "second", Value: runtime.Empty(), Reference: versioned},
		{Name: "replacementA", Value: runtime.ObjectValue(replacementA)},
		{Name: "replacementB", Value: runtime.ObjectValue(replacementB)},
	})
	if !errors.Is(invokeErr, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("invoke error = %v; want Host array version conflict", invokeErr)
	}
	if !errors.Is(invokeErr, errClassHostOwnedCustomerRelease) {
		t.Fatalf("invoke error = %v; want staged-reference Release failure to remain observable", invokeErr)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 || storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("lease/snapshot/CAS/legacy writes = %d/%d/%d/%d/%d; want 1/1/1/1/0",
			storage.leaseAcquires, storage.leaseReleases, storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if err := instance.dispose(); err != nil { t.Fatalf("dispose Class instance: %v", err) }
	if err := ctx.Close(); err != nil { t.Fatalf("close EvaluationContext: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(initial); err != nil { t.Fatalf("release original Host array: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(external); err != nil { t.Fatalf("release external Host array: %v", err) }
	if state.clones == 0 {
		t.Fatal("test did not acquire any owned object references")
	}
	for _, id := range []string{"replacement-a", "replacement-b"} {
		if state.releaseFailures[id] != 0 {
			t.Fatalf("context teardown did not retry staged replacement %q Release; remaining injected failures=%d", id, state.releaseFailures[id])
		}
		if state.releaseAttempts[id] < 2 {
			t.Fatalf("staged replacement %q Release attempts = %d; want failed attempt plus teardown retry", id, state.releaseAttempts[id])
		}
	}
	if state.releases != state.clones {
		t.Fatalf("owned object references leaked after CAS conflict: AddRef=%d Release=%d", state.clones, state.releases)
	}
}
