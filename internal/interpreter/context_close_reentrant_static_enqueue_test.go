package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type contextStaticEnqueueState struct {
	instance *classInstance
	late *Environment
	triggerCalls int
	lateCalls int
}

type contextStaticEnqueueTrigger struct { state *contextStaticEnqueueState }

func (o *contextStaticEnqueueTrigger) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextStaticEnqueueTrigger{state:o.state}, nil
}
func (o *contextStaticEnqueueTrigger) Close() error {
	o.state.triggerCalls++
	if o.state.triggerCalls == 1 {
		o.state.instance.staticLocals["late"] = o.state.late
	}
	return nil
}

type contextLateStaticObject struct { state *contextStaticEnqueueState }
func (o *contextLateStaticObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextLateStaticObject{state:o.state}, nil
}
func (o *contextLateStaticObject) Close() error {
	o.state.lateCalls++
	return nil
}

func TestEvaluationContextCloseRetainsClassWithReentrantStaticEnvironment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &contextStaticEnqueueState{}
	first := NewEnvironment()
	if err := first.Declare("trigger", runtime.ObjectValue(&contextStaticEnqueueTrigger{state:state}), false); err != nil {
		t.Fatalf("declare trigger: %v", err)
	}
	late := NewEnvironment()
	if err := late.Declare("late", runtime.ObjectValue(&contextLateStaticObject{state:state}), false); err != nil {
		t.Fatalf("declare late resource: %v", err)
	}
	instance := &classInstance{
		context:ctx,
		class:&classDefinition{module:&ast.Module{Name:"ContextReentrantStaticProbe"}},
		fields:NewEnvironment(),
		staticLocals:map[string]*Environment{"worker":first},
	}
	state.instance, state.late = instance, late
	ctx.registerClassInstance(instance)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context after first Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after first Close = %d, want 1", got)
	}
	if instance.disposed {
		t.Fatal("class instance marked disposed while reentrant Static cleanup remained")
	}
	if got := instance.staticLocals["late"]; got != late {
		t.Fatalf("late Static environment = %p, want %p", got, late)
	}
	if state.triggerCalls != 1 || state.lateCalls != 0 {
		t.Fatalf("first Close release calls: trigger=%d late=%d, want 1/0", state.triggerCalls, state.lateCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain retained class cleanup: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context after retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after retry = %d, want 0", got)
	}
	if !instance.disposed || instance.staticLocals != nil {
		t.Fatalf("instance after retry: disposed=%v staticLocals=%v, want true/nil", instance.disposed, instance.staticLocals)
	}
	if state.triggerCalls != 1 || state.lateCalls != 1 {
		t.Fatalf("final Release calls: trigger=%d late=%d, want 1/1", state.triggerCalls, state.lateCalls)
	}
}
