package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// This test uses a real classInstance rather than a synthetic
// ObjectReferenceOwner. A Host ByRef stage owns two snapshots (original and
// current); both must pin the source Context until invocation cleanup drains
// them. Releasing the caller's original Variant must not dispose the object
// while either staged snapshot remains alive.
func TestHostProcedureStagePinsRealClassInstanceUntilCleanup(t *testing.T) {
	source := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "HostByRefPinnedClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mValue",
				Type: &ast.TypeReference{Name: "Long"},
			}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("Value = mValue"),
			},
		},
	}
	if err := source.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := source.Evaluate(parseExpressionForContext("New HostByRefPinnedClass"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("object type = %T, want *classInstance", object)
	}

	hostContext := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	writer := &variable{name: "hostByRefWriter"}
	busySibling := &variable{name: "hostByRefBusySibling", value: value.Clone()}
	stage := &hostProcedureStage{cells: []*variable{writer, busySibling}}
	if err := stage.initializeOwned(hostContext, value); err != nil {
		t.Fatalf("initialize Host ByRef stage: %v", err)
	}

	secondValue, err := source.Evaluate(parseExpressionForContext("New HostByRefPinnedClass"))
	if err != nil {
		t.Fatalf("construct replacement class: %v", err)
	}
	secondObject, err := secondValue.Object()
	if err != nil {
		t.Fatalf("read replacement class object: %v", err)
	}
	secondInstance, ok := secondObject.(*classInstance)
	if !ok {
		t.Fatalf("replacement object type = %T, want *classInstance", secondObject)
	}

	// A busy alias sibling rejects publication. The candidate's temporary
	// Host lease must be released while the original stage remains unchanged.
	busySibling.accessMu.Lock()
	rejectedErr := stage.assignAndPublish(writer, secondValue)
	busySibling.accessMu.Unlock()
	if !errors.Is(rejectedErr, ErrVariableBusy) {
		t.Fatalf("replace with busy alias sibling = %v, want ErrVariableBusy", rejectedErr)
	}
	secondInstance.referenceMu.Lock()
	referencesAfterRejectedCandidate := secondInstance.references
	secondInstance.referenceMu.Unlock()
	if referencesAfterRejectedCandidate != 1 {
		t.Fatalf("replacement references after rejected publication = %d, want caller-only reference (1)", referencesAfterRejectedCandidate)
	}
	if owners, references := source.foreignClassOwnerCounts(); owners != 1 || references != 2 {
		t.Fatalf("foreign owners/references after rejected publication = %d/%d, want 1/2", owners, references)
	}
	if err := stage.assignAndPublish(writer, secondValue); err != nil {
		t.Fatalf("replace staged Class instance after retry: %v", err)
	}
	instance.referenceMu.Lock()
	firstReferences := instance.references
	instance.referenceMu.Unlock()
	secondInstance.referenceMu.Lock()
	secondReferences := secondInstance.references
	secondInstance.referenceMu.Unlock()
	if firstReferences != 3 || secondReferences != 2 {
		t.Fatalf("references after replacement = old:%d new:%d, want old caller+two retained snapshots (3), new caller+current snapshot (2)", firstReferences, secondReferences)
	}
	if instance.disposed || secondInstance.disposed {
		t.Fatal("a Class instance was disposed during Host ByRef replacement")
	}
	if owners, references := source.foreignClassOwnerCounts(); owners != 1 || references != 3 {
		t.Fatalf("foreign owners/references after replacement = %d/%d, want 1/3", owners, references)
	}

	if err := source.ReleaseObject(value); err != nil {
		t.Fatalf("release caller's original object reference: %v", err)
	}
	if err := source.ReleaseObject(secondValue); err != nil {
		t.Fatalf("release caller's replacement object reference: %v", err)
	}
	instance.referenceMu.Lock()
	firstReferences = instance.references
	instance.referenceMu.Unlock()
	secondInstance.referenceMu.Lock()
	secondReferences = secondInstance.references
	secondInstance.referenceMu.Unlock()
	if firstReferences != 2 || secondReferences != 1 {
		t.Fatalf("references after caller releases = old:%d new:%d, want old:2 new:1", firstReferences, secondReferences)
	}

	closeErr := source.Close()
	var foreignOwnerErr *ForeignClassOwnerReferencesError
	if !errors.As(closeErr, &foreignOwnerErr) {
		t.Fatalf("source Context.Close error = %v, want ForeignClassOwnerReferencesError", closeErr)
	}
	if instance.disposed || secondInstance.disposed {
		t.Fatal("source Context disposed a Class instance while Host ByRef leases remained")
	}

	if err := stage.closeOwned(hostContext); err != nil {
		t.Fatalf("release Host ByRef stage snapshots: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("stage owner status after cleanup = closed:%t outstanding:%d, want closed: true, outstanding: 0", closed, outstanding)
	}
	if owners, references := source.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("foreign owner counts after stage cleanup = %d/%d, want 0/0", owners, references)
	}
	if err := source.Close(); err != nil {
		t.Fatalf("retry source Context.Close after Host cleanup: %v", err)
	}
	if !instance.disposed || !secondInstance.disposed {
		t.Fatalf("Class disposal after final Host lease release = old:%t new:%t, want both disposed", instance.disposed, secondInstance.disposed)
	}
}
