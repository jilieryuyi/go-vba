package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type cleanupHandoffParentState struct {
	attempts int
}

type cleanupHandoffParentObject struct {
	state *cleanupHandoffParentState
}

func (o *cleanupHandoffParentObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &cleanupHandoffParentObject{state: o.state}, nil
}

func (o *cleanupHandoffParentObject) Close() error {
	o.state.attempts++
	return nil
}

type cleanupHandoffState struct {
	context      *EvaluationContext
	callbackRuns int
	closeRuns    int
}

type cleanupHandoffObject struct {
	state *cleanupHandoffState
}

func (o *cleanupHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &cleanupHandoffObject{state: o.state}, nil
}

func (o *cleanupHandoffObject) Close() error {
	o.state.closeRuns++
	if o.state.closeRuns == 1 {
		o.state.context.retainPendingHostLeaseCleanup(func() error {
			o.state.callbackRuns++
			return nil
		})
	}
	return nil
}

func TestEvaluationContextCloseDefersParentEnvironmentsAfterStaticCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	rootState := &cleanupHandoffParentState{}
	moduleState := &cleanupHandoffParentState{}

	root := NewEnvironment()
	if err := root.Declare("rootOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("moduleOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: moduleState}), false); err != nil {
		t.Fatal(err)
	}
	staticEnvironment := NewChildEnvironment(moduleVariables)
	handoff := &cleanupHandoffState{context: ctx}
	if err := staticEnvironment.Declare("staticOwned", runtime.ObjectValue(&cleanupHandoffObject{state: handoff}), false); err != nil {
		t.Fatal(err)
	}
	laterStaticState := &cleanupHandoffParentState{}
	laterStaticEnvironment := NewChildEnvironment(moduleVariables)
	if err := laterStaticEnvironment.Declare("laterStaticOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: laterStaticState}), false); err != nil {
		t.Fatal(err)
	}

	ctx.rootVariables = root
	ctx.Variables = root
	ctx.modules["probe"] = &moduleRuntime{
		module:       &ast.Module{Name: "HandoffProbe"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"aWorker": staticEnvironment, "zLater": laterStaticEnvironment},
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the cleanup obligation handed off by Static Release")
	}
	if handoff.closeRuns != 1 || handoff.callbackRuns != 0 {
		t.Fatalf("handoff state after first Close: object Close=%d callback=%d, want 1/0", handoff.closeRuns, handoff.callbackRuns)
	}
	if moduleState.attempts != 0 || rootState.attempts != 0 {
		t.Fatalf("parent resources released before handed-off cleanup: module=%d root=%d", moduleState.attempts, rootState.attempts)
	}
	if laterStaticState.attempts != 0 || ctx.modules["probe"].staticLocals["zLater"] != laterStaticEnvironment {
		t.Fatal("later Static scope was closed after an earlier Static Release handed off new cleanup work")
	}
	if ctx.modules["probe"].variables != moduleVariables || ctx.rootVariables != root {
		t.Fatal("parent Environment registrations were discarded while callback work remained pending")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain callback and release parents: %v", err)
	}
	if handoff.callbackRuns != 1 || moduleState.attempts != 1 || rootState.attempts != 1 || laterStaticState.attempts != 1 {
		t.Fatalf("final cleanup counts: callback=%d laterStatic=%d module=%d root=%d, want 1/1/1/1", handoff.callbackRuns, laterStaticState.attempts, moduleState.attempts, rootState.attempts)
	}
	if !ctx.closed {
		t.Fatal("context did not close after callback handoff was drained")
	}
}
