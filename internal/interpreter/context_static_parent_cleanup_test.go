package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type teardownParentGateState struct {
	failNext int
	attempts int
}

type teardownParentGateObject struct {
	state *teardownParentGateState
}

func (o *teardownParentGateObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &teardownParentGateObject{state: o.state}, nil
}

func (o *teardownParentGateObject) Close() error {
	o.state.attempts++
	if o.state.failNext > 0 {
		o.state.failNext--
		return errors.New("injected child environment release failure")
	}
	return nil
}

func TestEvaluationContextCloseRetainsStaticParentsUntilStaticRetrySucceeds(t *testing.T) {
	staticState := &teardownParentGateState{failNext: 1}
	moduleState := &teardownParentGateState{}
	rootState := &teardownParentGateState{}

	root := NewEnvironment()
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("moduleResource", runtime.ObjectValue(&teardownParentGateObject{state: moduleState}), false); err != nil {
		t.Fatal(err)
	}
	staticEnvironment := NewChildEnvironment(moduleVariables)
	if err := staticEnvironment.Declare("staticResource", runtime.ObjectValue(&teardownParentGateObject{state: staticState}), false); err != nil {
		t.Fatal(err)
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = root
	ctx.modules["probe"] = &moduleRuntime{
		module:       &ast.Module{Name: "Probe"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the Static child release failure")
	}
	if staticState.attempts != 1 {
		t.Fatalf("Static release attempts = %d, want 1", staticState.attempts)
	}
	if moduleState.attempts != 0 || rootState.attempts != 0 {
		t.Fatalf("parent resources were released before Static retry: module=%d root=%d", moduleState.attempts, rootState.attempts)
	}
	if ctx.modules["probe"].variables != moduleVariables || ctx.rootVariables != root {
		t.Fatal("parent Environment registry entries were discarded while Static child remained pending")
	}
	if ctx.modules["probe"].staticLocals["worker"] != staticEnvironment {
		t.Fatal("failed Static Environment was not retained")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should finish Static and parent cleanup: %v", err)
	}
	if staticState.attempts != 2 || moduleState.attempts != 1 || rootState.attempts != 1 {
		t.Fatalf("release attempts after retry: Static=%d module=%d root=%d, want 2/1/1", staticState.attempts, moduleState.attempts, rootState.attempts)
	}
	if !ctx.closed {
		t.Fatal("context did not close after all dependent environments were released")
	}
}
