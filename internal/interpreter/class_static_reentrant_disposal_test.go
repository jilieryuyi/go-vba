package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type classStaticReentrantReleaseState struct {
	closeCalls int
	nestedErr error
	reenter func()
}

type classStaticReentrantReleaseObject struct {
	state *classStaticReentrantReleaseState
}

func (o *classStaticReentrantReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &classStaticReentrantReleaseObject{state: o.state}, nil
}

func (o *classStaticReentrantReleaseObject) Close() error {
	o.state.closeCalls++
	if o.state.reenter != nil {
		callback := o.state.reenter
		o.state.reenter = nil
		callback()
	}
	return nil
}

func TestClassStaticReleaseCallbackCannotReenterInstanceDisposal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "StaticReentrantDisposeProbe"}},
		fields: NewEnvironment(),
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs: make(map[string][]func()),
		listeners: make(map[string]map[uint64]EventHandler),
	}
	value := runtime.ObjectValue(instance)

	state := &classStaticReentrantReleaseState{}
	staticScope, err := NewChildEnvironmentChecked(instance.fields)
	if err != nil {
		t.Fatalf("create Static child scope: %v", err)
	}
	if err := staticScope.Declare("resource", runtime.ObjectValue(&classStaticReentrantReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare Static resource: %v", err)
	}
	instance.staticLocals = map[string]*Environment{"worker": staticScope}
	state.reenter = func() {
		state.nestedErr = ctx.ReleaseObject(value)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("outer ReleaseObject: %v", err)
	}
	if !errors.Is(state.nestedErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("nested ReleaseObject error = %v, want ErrClassInstanceDisposalInProgress", state.nestedErr)
	}
	if state.closeCalls != 1 {
		t.Fatalf("Static resource Close calls = %d, want exactly 1", state.closeCalls)
	}
	if !instance.isDisposed() || instance.fields != nil || instance.staticLocals != nil {
		t.Fatalf("outer disposal did not complete: disposed=%v fieldsNil=%v static=%d",
			instance.isDisposed(), instance.fields == nil, len(instance.staticLocals))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
