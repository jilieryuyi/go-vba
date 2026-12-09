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
	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("Class_Terminate internal invocation should be allowed during disposal: %v", err)
	}
	instance.endInvocation()
}
