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
	stage := &hostProcedureStage{}
	if err := stage.initializeOwned(hostContext, value); err != nil {
		t.Fatalf("initialize Host ByRef stage: %v", err)
	}

	instance.referenceMu.Lock()
	referencesAfterStage := instance.references
	instance.referenceMu.Unlock()
	if referencesAfterStage != 3 {
		t.Fatalf("class references after staging = %d, want caller + original snapshot + current snapshot (3)", referencesAfterStage)
	}
	owners, foreignReferences := source.foreignClassOwnerCounts()
	if owners != 1 || foreignReferences != 2 {
		t.Fatalf("foreign owners/references after staging = %d/%d, want 1/2", owners, foreignReferences)
	}

	if err := source.ReleaseObject(value); err != nil {
		t.Fatalf("release caller's original object reference: %v", err)
	}
	instance.referenceMu.Lock()
	referencesAfterCallerRelease := instance.references
	instance.referenceMu.Unlock()
	if referencesAfterCallerRelease != 2 {
		t.Fatalf("class references after caller release = %d, want two Host stage leases", referencesAfterCallerRelease)
	}
	if instance.disposed {
		t.Fatal("class instance disposed while Host ByRef snapshots still owned it")
	}

	closeErr := source.Close()
	var foreignOwnerErr *ForeignClassOwnerReferencesError
	if !errors.As(closeErr, &foreignOwnerErr) {
		t.Fatalf("source Context.Close error = %v, want ForeignClassOwnerReferencesError", closeErr)
	}
	if instance.disposed {
		t.Fatal("source Context disposed class while Host ByRef leases remained")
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
	if !instance.disposed {
		t.Fatal("class instance was not disposed after its final Host lease was released")
	}
}
