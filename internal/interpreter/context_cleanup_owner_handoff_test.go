package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseDefersRootAfterModuleVariableCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	rootState := &cleanupHandoffParentState{}
	root := NewEnvironment()
	if err := root.Declare("rootOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	moduleVariables := NewChildEnvironment(root)
	handoff := &cleanupHandoffState{context: ctx}
	if err := moduleVariables.Declare("moduleOwned", runtime.ObjectValue(&cleanupHandoffObject{state: handoff}), false); err != nil {
		t.Fatal(err)
	}

	ctx.rootVariables = root
	ctx.Variables = root
	ctx.modules["module"] = &moduleRuntime{
		module:       &ast.Module{Name: "ModuleHandoff"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the Host lease registered by module-variable cleanup")
	}
	if handoff.closeRuns != 1 || handoff.callbackRuns != 0 {
		t.Fatalf("module cleanup handoff counts: release=%d lease=%d, want 1/0", handoff.closeRuns, handoff.callbackRuns)
	}
	if rootState.attempts != 0 {
		t.Fatalf("root resource released before handed-off Host lease: attempts=%d, want 0", rootState.attempts)
	}
	if ctx.rootVariables != root || ctx.closed {
		t.Fatalf("root/context state after handoff: root retained=%v closed=%v, want true/false", ctx.rootVariables == root, ctx.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain Host lease and finish root teardown: %v", err)
	}
	if handoff.callbackRuns != 1 || rootState.attempts != 1 || !ctx.closed {
		t.Fatalf("final state: lease=%d root=%d closed=%v, want 1/1/true", handoff.callbackRuns, rootState.attempts, ctx.closed)
	}
}

func TestEvaluationContextCloseDefersRootAfterContextStaticCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	rootState := &cleanupHandoffParentState{}
	root := NewEnvironment()
	if err := root.Declare("rootOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	staticEnvironment := NewChildEnvironment(root)
	handoff := &cleanupHandoffState{context: ctx}
	if err := staticEnvironment.Declare("staticOwned", runtime.ObjectValue(&cleanupHandoffObject{state: handoff}), false); err != nil {
		t.Fatal(err)
	}

	ctx.rootVariables = root
	ctx.Variables = root
	procedure := &ast.ProcedureDeclaration{Name: "StaticOwner"}
	ctx.staticLocals[procedure] = staticEnvironment

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the Host lease registered by context Static cleanup")
	}
	if handoff.closeRuns != 1 || handoff.callbackRuns != 0 {
		t.Fatalf("Static cleanup handoff counts: release=%d lease=%d, want 1/0", handoff.closeRuns, handoff.callbackRuns)
	}
	if rootState.attempts != 0 {
		t.Fatalf("root resource released before handed-off Host lease: attempts=%d, want 0", rootState.attempts)
	}
	if ctx.rootVariables != root || ctx.closed {
		t.Fatalf("root/context state after handoff: root retained=%v closed=%v, want true/false", ctx.rootVariables == root, ctx.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain Host lease and finish root teardown: %v", err)
	}
	if handoff.callbackRuns != 1 || rootState.attempts != 1 || !ctx.closed {
		t.Fatalf("final state: lease=%d root=%d closed=%v, want 1/1/true", handoff.callbackRuns, rootState.attempts, ctx.closed)
	}
}


func TestEvaluationContextCloseRetainsEnvironmentDependencyUntilChildRetrySucceeds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &selectiveReleaseState{
		attempts: make(map[string]int),
		failOnce: map[string]bool{"module-cell": true},
	}
	root := NewEnvironment()
	if err := root.Declare("root-cell", runtime.ObjectValue(&selectiveReleaseObject{
		state: state,
		name:  "root-cell",
	}), false); err != nil {
		t.Fatal(err)
	}
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("module-cell", runtime.ObjectValue(&selectiveReleaseObject{
		state: state,
		name:  "module-cell",
	}), false); err != nil {
		t.Fatal(err)
	}
	ctx.rootVariables = root
	ctx.Variables = root
	ctx.modules["module"] = &moduleRuntime{
		module:       &ast.Module{Name: "ModuleRetry"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the injected child Environment release failure")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironment); got != 1 {
		t.Fatalf("pending Environment dependency tokens=%d, want 1", got)
	}
	if state.attempts["root-cell"] != 0 {
		t.Fatalf("parent Environment released while child token pending: attempts=%d", state.attempts["root-cell"])
	}
	if ctx.closed || ctx.rootVariables != root {
		t.Fatalf("context/root state after failed child close: closed=%v rootRetained=%v", ctx.closed, ctx.rootVariables == root)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry child then release parent: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironment); got != 0 {
		t.Fatalf("Environment dependency tokens after successful retry=%d, want 0", got)
	}
	if state.attempts["module-cell"] != 2 || state.attempts["root-cell"] != 1 || !ctx.closed {
		t.Fatalf("final attempts module=%d root=%d closed=%v, want 2/1/true", state.attempts["module-cell"], state.attempts["root-cell"], ctx.closed)
	}
}
