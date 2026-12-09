package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassDisposalWaitsForActiveProcedureInvocationLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	instance := &classInstance{
		context: ctx,
		class:   &classDefinition{module: &ast.Module{Name: "ActiveInvocationDisposal"}},
	}

	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("begin first invocation: %v", err)
	}
	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("begin nested invocation: %v", err)
	}

	err := instance.dispose()
	if !errors.Is(err, ErrClassInstanceInvocationsInProgress) {
		t.Fatalf("dispose with active invocations = %v, want ErrClassInstanceInvocationsInProgress", err)
	}
	instance.referenceMu.Lock()
	active, disposing, disposed := instance.activeInvocations, instance.disposing, instance.disposed
	instance.referenceMu.Unlock()
	if active != 2 || disposing || disposed {
		t.Fatalf("state after rejected disposal = active:%d disposing:%t disposed:%t; want 2,false,false", active, disposing, disposed)
	}

	instance.endInvocation()
	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceInvocationsInProgress) {
		t.Fatalf("dispose with one invocation remaining = %v, want ErrClassInstanceInvocationsInProgress", err)
	}
	instance.endInvocation()

	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose after all invocations exit: %v", err)
	}
	if !instance.isDisposed() {
		t.Fatal("instance should be disposed after the final invocation lease exits")
	}
}

func TestClassTerminateCanEnterInvocationDuringDisposal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	instance := &classInstance{
		context:    ctx,
		class:      &classDefinition{module: &ast.Module{Name: "TerminateInvocationLease"}},
		disposing:  true,
		terminating: true,
	}
	ctx.currentObject = runtime.ObjectValue(instance)
	if err := instance.beginInvocation(); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("ordinary invocation during disposal = %v, want ErrObjectDisposed", err)
	}
	if err := instance.beginTerminationInvocation(); err != nil {
		t.Fatalf("explicit Class_Terminate invocation permit should be allowed: %v", err)
	}
	instance.endInvocation()
}


func TestExternalFieldAccessCannotBorrowClassTerminateInvocationPermit(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "FieldAccessTerminationAdmission",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "Items", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New FieldAccessTerminationAdmission"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)

	// Model a call made from the instance's own termination callback. The
	// internal-caller exception lets ensureAlive pass, but it must not grant a
	// general-purpose invocation lease to host member accessors.
	ctx.currentObject = runtime.ObjectValue(instance)
	instance.referenceMu.Lock()
	instance.disposing = true
	instance.terminating = true
	instance.referenceMu.Unlock()

	if _, err := instance.ReadMember("Value"); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("ReadMember during Class_Terminate = %v, want ErrObjectDisposed", err)
	}
	if err := instance.LetMember("Value", runtime.Long(1)); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("LetMember during Class_Terminate = %v, want ErrObjectDisposed", err)
	}
	if err := instance.SetMember("Value", runtime.Long(1)); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("SetMember during Class_Terminate = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.readArrayField("Items", []int64{0}); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("readArrayField during Class_Terminate = %v, want ErrObjectDisposed", err)
	}
	if err := instance.writeArrayField("Items", []int64{0}, runtime.Long(1), ast.LetAssignment); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("writeArrayField during Class_Terminate = %v, want ErrObjectDisposed", err)
	}

	instance.referenceMu.Lock()
	instance.disposing = false
	instance.terminating = false
	instance.referenceMu.Unlock()
	ctx.currentObject = runtime.Variant{}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release field-access probe: %v", err)
	}
}


func TestArrayFieldCellDoesNotRecheckAdmissionInsideExistingLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ArrayCellLeaseAdmission",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Items", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
			}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ArrayCellLeaseAdmission"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("acquire operation lease: %v", err)
	}

	// Disposal may briefly set disposing before it observes this active lease
	// and backs out. Once admitted, the array operation must not perform a
	// second lifecycle check that rejects it during that transient window.
	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()
	cell, cellErr := instance.arrayFieldCell("Items")
	instance.referenceMu.Lock()
	instance.disposing = false
	instance.referenceMu.Unlock()
	instance.endInvocation()
	if cellErr != nil || cell == nil {
		t.Fatalf("arrayFieldCell inside admitted lease = %v, %v; want a valid cell", cell, cellErr)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release array cell probe: %v", err)
	}
}
