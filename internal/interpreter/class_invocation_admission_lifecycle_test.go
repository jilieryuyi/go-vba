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


func TestClassDisposeDefersOneShotTerminateUntilActiveInvocationDrains(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("CountActiveInvocationTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination counter: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ActiveInvocationDisposalProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("CountActiveInvocationTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New ActiveInvocationDisposalProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("admit active invocation: %v", err)
	}
	firstErr := ctx.ReleaseObject(value)
	if !errors.Is(firstErr, ErrClassInstanceInvocationsInProgress) {
		t.Fatalf("ReleaseObject during active invocation = %v, want ErrClassInstanceInvocationsInProgress", firstErr)
	}
	instance.referenceMu.Lock()
	active := instance.activeInvocations
	disposing := instance.disposing
	disposed := instance.disposed
	terminationDone := instance.terminationDone
	instance.referenceMu.Unlock()
	if active != 1 || disposing || disposed || terminationDone {
		t.Fatalf("state after deferred disposal: active=%d disposing=%v disposed=%v terminationDone=%v; want 1/false/false/false",
			active, disposing, disposed, terminationDone)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls while invocation remains active = %d, want 0", terminateCalls)
	}

	instance.endInvocation()
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("ReleaseObject after invocation drains: %v", err)
	}
	if terminateCalls != 1 || !instance.isDisposed() {
		t.Fatalf("final state: Class_Terminate calls=%d disposed=%v, want 1/true", terminateCalls, instance.isDisposed())
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
