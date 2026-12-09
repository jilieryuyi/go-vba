package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassInvocationAdmissionSeparatesDisposalAndTerminationPermit(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	class := &classDefinition{module: &ast.Module{Name: "InvocationAdmissionProbe"}}
	instance := &classInstance{
		context: ctx,
		class: class,
		fields: NewEnvironment(),
		staticLocals: make(map[string]*Environment),
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs: make(map[string][]func()),
		listeners: make(map[string]map[uint64]EventHandler),
	}

	// Once disposal has been admitted, ordinary external invocations must
	// fail before they can increment the active invocation count.
	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()
	if err := instance.beginInvocation(); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("ordinary invocation during disposal = %v, want ErrObjectDisposed", err)
	}
	instance.referenceMu.Lock()
	if instance.activeInvocations != 0 {
		instance.referenceMu.Unlock()
		t.Fatalf("active invocations after rejected disposal admission = %d, want 0", instance.activeInvocations)
	}
	instance.disposing = false
	instance.terminating = true
	instance.referenceMu.Unlock()

	// A Host/external caller cannot borrow the termination exception.
	ctx.currentObject = runtime.ObjectValue(&struct{}{})
	if err := instance.beginInvocation(); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("external invocation during Class_Terminate = %v, want ErrObjectDisposed", err)
	}
	if err := instance.beginTerminationInvocation(); err != nil {
		t.Fatalf("explicit termination-permitted invocation = %v, want success", err)
	}
	instance.endInvocation()

	// The internal caller may make ordinary nested calls while the one-shot
	// Class_Terminate frame is active.
	ctx.currentObject = runtime.ObjectValue(instance)
	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("internal nested invocation during Class_Terminate = %v, want success", err)
	}
	instance.endInvocation()

	instance.referenceMu.Lock()
	instance.terminating = false
	instance.referenceMu.Unlock()
	ctx.currentObject = runtime.Empty()
	if err := ctx.ReleaseObject(runtime.ObjectValue(instance)); err != nil {
		t.Fatalf("release invocation admission probe: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
