package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type staticCleanupEnqueueState struct {
	instance *classInstance
	late     *Environment
	firstCalls int
	lateCalls  int
}

type staticCleanupEnqueueObject struct {
	state *staticCleanupEnqueueState
}

func (o *staticCleanupEnqueueObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &staticCleanupEnqueueObject{state: o.state}, nil
}

func (o *staticCleanupEnqueueObject) Close() error {
	o.state.firstCalls++
	if o.state.firstCalls == 1 {
		// Simulate a Host Release callback registering a new Static scope
		// after finishDisposeUnderGuard has already snapshotted static keys.
		o.state.instance.staticLocals["late"] = o.state.late
	}
	return nil
}

type lateStaticCleanupObject struct {
	state *staticCleanupEnqueueState
}

func (o *lateStaticCleanupObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &lateStaticCleanupObject{state: o.state}, nil
}

func (o *lateStaticCleanupObject) Close() error {
	o.state.lateCalls++
	return nil
}

func TestClassInstanceDisposeRetainsStaticEnvironmentEnqueuedDuringStaticCleanup(t *testing.T) {
	state := &staticCleanupEnqueueState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	first := NewEnvironment()
	if err := first.Declare("trigger", runtime.ObjectValue(&staticCleanupEnqueueObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	late := NewEnvironment()
	if err := late.Declare("late", runtime.ObjectValue(&lateStaticCleanupObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "StaticReentrantCleanupProbe"}},
		staticLocals: map[string]*Environment{"worker": first},
	}
	state.instance = instance
	state.late = late

	leaseRef, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain class instance reference: %v", err)
	}
	lease, ok := leaseRef.(*classInstanceReferenceLease)
	if !ok {
		t.Fatalf("RetainObjectReference returned %T, want *classInstanceReferenceLease", leaseRef)
	}
	if err := lease.Close(); err == nil {
		t.Fatal("first lease Close should report the newly enqueued Static cleanup obligation")
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while a reentrant Static environment remained")
	}
	if lease.closed || lease.closing || !lease.decremented {
		t.Fatalf("lease after pending cleanup: closed=%v closing=%v decremented=%v, want false/false/true", lease.closed, lease.closing, lease.decremented)
	}
	if got := instance.staticLocals["late"]; got != late {
		t.Fatalf("late Static environment = %p, want retained environment %p", got, late)
	}
	if state.firstCalls != 1 || state.lateCalls != 0 {
		t.Fatalf("first dispose callbacks: original=%d late=%d, want 1/0", state.firstCalls, state.lateCalls)
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("retry lease Close should drain reentrant Static environment: %v", err)
	}
	if !lease.closed || lease.closing {
		t.Fatalf("lease after successful retry: closed=%v closing=%v, want true/false", lease.closed, lease.closing)
	}
	if !instance.disposed || instance.staticLocals != nil {
		t.Fatalf("after retry: disposed=%v staticLocals=%v, want true/nil", instance.disposed, instance.staticLocals)
	}
	if state.firstCalls != 1 || state.lateCalls != 1 {
		t.Fatalf("final cleanup callbacks: original=%d late=%d, want 1/1", state.firstCalls, state.lateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
