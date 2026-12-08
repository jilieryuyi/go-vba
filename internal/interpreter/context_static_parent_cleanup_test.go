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

func TestEvaluationContextCloseRetainsModuleAndRootAfterModuleVariableCleanupEnqueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	ctx.modules["probe"] = &moduleRuntime{module: &ast.Module{Name: "Probe"}, variables: moduleVariables}

	cell := &variable{name: "moduleResource", ownerEnvironment: moduleVariables}
	lateCalls := 0
	late := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		lateCalls++
		return nil
	}})
	firstCalls := 0
	first := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		firstCalls++
		if firstCalls == 1 {
			cell.pendingObjectCleanup = append(cell.pendingObjectCleanup, late)
		}
		return nil
	}})
	cell.pendingObjectCleanup = []runtime.Variant{first}
	moduleVariables.values["moduleresource"] = cell
	moduleVariables.order = append(moduleVariables.order, cell)

	if err := ctx.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first context Close error = %v, want ErrEnvironmentCleanupPending", err)
	}
	if ctx.closed || ctx.rootVariables != root || ctx.modules["probe"].variables != moduleVariables || !root.closed || !moduleVariables.closed {
		t.Fatal("module or root Environment was detached while module variable cleanup remained pending")
	}
	if firstCalls != 1 || lateCalls != 0 || len(cell.pendingObjectCleanup) != 1 {
		t.Fatalf("first close: first=%d late=%d pending=%d, want 1/0/1", firstCalls, lateCalls, len(cell.pendingObjectCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if !ctx.closed || lateCalls != 1 || len(cell.pendingObjectCleanup) != 0 {
		t.Fatalf("retry: closed=%v late=%d pending=%d, want true/1/0", ctx.closed, lateCalls, len(cell.pendingObjectCleanup))
	}
}

func TestEvaluationContextCloseRetainsModuleAndRootAfterStaticVariableCleanupEnqueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	ctx.modules["probe"] = &moduleRuntime{
		module: &ast.Module{Name: "Probe"},
		variables: moduleVariables,
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}

	cell := &variable{name: "staticResource", ownerEnvironment: staticEnvironment}
	lateCalls := 0
	late := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		lateCalls++
		return nil
	}})
	firstCalls := 0
	first := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		firstCalls++
		if firstCalls == 1 {
			cell.pendingObjectCleanup = append(cell.pendingObjectCleanup, late)
		}
		return nil
	}})
	cell.pendingObjectCleanup = []runtime.Variant{first}
	staticEnvironment.values["staticresource"] = cell
	staticEnvironment.order = append(staticEnvironment.order, cell)

	if err := ctx.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first context Close error = %v, want ErrEnvironmentCleanupPending", err)
	}
	module := ctx.modules["probe"]
	if ctx.closed || ctx.rootVariables != root || module.variables != moduleVariables ||
		module.staticLocals["worker"] != staticEnvironment ||
		!root.closed || !moduleVariables.closed || !staticEnvironment.closed {
		t.Fatal("Static, Module, or root Environment was detached while Static variable cleanup remained pending")
	}
	if firstCalls != 1 || lateCalls != 0 || len(cell.pendingObjectCleanup) != 1 {
		t.Fatalf("first close: first=%d late=%d pending=%d, want 1/0/1", firstCalls, lateCalls, len(cell.pendingObjectCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if !ctx.closed || lateCalls != 1 || len(cell.pendingObjectCleanup) != 0 {
		t.Fatalf("retry: closed=%v late=%d pending=%d, want true/1/0", ctx.closed, lateCalls, len(cell.pendingObjectCleanup))
	}
}
