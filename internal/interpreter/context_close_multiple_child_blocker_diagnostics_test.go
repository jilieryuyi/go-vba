package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseReportsEveryFailedChildBlockingSharedRoot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	rootState := &teardownParentGateState{}
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	alphaState := &teardownParentGateState{failNext: 1}
	betaState := &teardownParentGateState{failNext: 1}
	alpha := NewChildEnvironment(root)
	beta := NewChildEnvironment(root)
	if err := alpha.Declare("alphaResource", runtime.ObjectValue(&teardownParentGateObject{state: alphaState}), false); err != nil {
		t.Fatal(err)
	}
	if err := beta.Declare("betaResource", runtime.ObjectValue(&teardownParentGateObject{state: betaState}), false); err != nil {
		t.Fatal(err)
	}

	ctx.modules["alpha"] = &moduleRuntime{module: &ast.Module{Name: "Alpha"}, variables: alpha}
	ctx.modules["beta"] = &moduleRuntime{module: &ast.Module{Name: "Beta"}, variables: beta}

	err := ctx.Close()
	if !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrEnvironmentCleanupPending", err)
	}
	for _, label := range []string{"module Alpha variables", "module Beta variables"} {
		if !strings.Contains(err.Error(), label) {
			t.Errorf("first Close error %q does not identify blocked child %q", err, label)
		}
	}
	if alphaState.attempts != 1 || betaState.attempts != 1 || rootState.attempts != 0 {
		t.Fatalf("first close attempts: alpha=%d beta=%d root=%d, want 1/1/0",
			alphaState.attempts, betaState.attempts, rootState.attempts)
	}
	if ctx.closed || ctx.rootVariables != root || ctx.modules["alpha"].variables != alpha ||
		ctx.modules["beta"].variables != beta || root.closed {
		t.Fatal("shared root or failed child registrations were discarded before child retries succeeded")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry both children before root: %v", err)
	}
	if alphaState.attempts != 2 || betaState.attempts != 2 || rootState.attempts != 1 || !ctx.closed {
		t.Fatalf("final attempts: alpha=%d beta=%d root=%d closed=%v, want 2/2/1/true",
			alphaState.attempts, betaState.attempts, rootState.attempts, ctx.closed)
	}
}


func TestEvaluationContextCloseRetriesAllSiblingBlockersAcrossPartialProgress(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	rootState := &teardownParentGateState{}
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	type child struct {
		name     string
		state    *teardownParentGateState
		env      *Environment
	}
	children := []child{
		{name: "Alpha", state: &teardownParentGateState{failNext: 2}},
		{name: "Beta", state: &teardownParentGateState{failNext: 1}},
		{name: "Gamma", state: &teardownParentGateState{failNext: 2}},
	}
	for i := range children {
		entry := &children[i]
		entry.env = NewChildEnvironment(root)
		if err := entry.env.Declare(strings.ToLower(entry.name)+"Resource",
			runtime.ObjectValue(&teardownParentGateObject{state: entry.state}), false); err != nil {
			t.Fatal(err)
		}
		key := strings.ToLower(entry.name)
		ctx.modules[key] = &moduleRuntime{module: &ast.Module{Name: entry.name}, variables: entry.env}
	}

	assertBlocked := func(pass int, wantAttempts [3]int, wantBlockers []string) {
		t.Helper()
		err := ctx.Close()
		if !errors.Is(err, ErrEnvironmentCleanupPending) {
			t.Fatalf("Close pass %d error = %v, want ErrEnvironmentCleanupPending", pass, err)
		}
		lastLabelIndex := -1
		for i, entry := range children {
			label := "module " + entry.name + " variables"
			labelIndex := strings.Index(err.Error(), label)
			blocked := false
			for _, want := range wantBlockers {
				if want == entry.name {
					blocked = true
					break
				}
			}
			if !blocked {
				if labelIndex >= 0 {
					t.Errorf("Close pass %d error %q reports recovered child %q", pass, err, label)
				}
				if entry.state.attempts != wantAttempts[i] {
					t.Errorf("Close pass %d %s attempts = %d, want %d", pass, entry.name, entry.state.attempts, wantAttempts[i])
				}
				continue
			}
			if labelIndex < 0 {
				t.Errorf("Close pass %d error %q omits blocker %q", pass, err, label)
			} else if labelIndex <= lastLabelIndex {
				t.Errorf("Close pass %d blocker diagnostics are not in stable module order: %q", pass, err)
			} else {
				lastLabelIndex = labelIndex
			}
			if entry.state.attempts != wantAttempts[i] {
				t.Errorf("Close pass %d %s attempts = %d, want %d", pass, entry.name, entry.state.attempts, wantAttempts[i])
			}
			if entry.env.closeComplete.Load() {
				t.Errorf("Close pass %d completed blocked child %s", pass, entry.name)
			}
		}
		if rootState.attempts != 0 || root.closed || ctx.closed || ctx.rootVariables != root {
			t.Fatalf("Close pass %d released shared root before every child completed: root attempts=%d root closed=%v context closed=%v",
				pass, rootState.attempts, root.closed, ctx.closed)
		}
	}

	assertBlocked(1, [3]int{1, 1, 1}, []string{"Alpha", "Beta", "Gamma"})
	assertBlocked(2, [3]int{2, 2, 2}, []string{"Alpha", "Gamma"})
	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close should finish remaining child retries before shared root: %v", err)
	}
	if children[0].state.attempts != 3 || children[1].state.attempts != 2 ||
		children[2].state.attempts != 3 || rootState.attempts != 1 || !ctx.closed {
		t.Fatalf("final attempts alpha=%d beta=%d gamma=%d root=%d closed=%v; want 3/2/3/1/true",
			children[0].state.attempts, children[1].state.attempts,
			children[2].state.attempts, rootState.attempts, ctx.closed)
	}
}


func TestEvaluationContextClosePreservesThreeLevelEnvironmentDependencyChain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	rootState := &teardownParentGateState{}
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	moduleEnv := NewChildEnvironment(root)
	procedureEnv := NewChildEnvironment(moduleEnv)
	leafState := &teardownParentGateState{failNext: 1}
	if err := procedureEnv.Declare("procedureResource",
		runtime.ObjectValue(&teardownParentGateObject{state: leafState}), false); err != nil {
		t.Fatal(err)
	}

	if err := root.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("root-first Close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := moduleEnv.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("module Environment Close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := procedureEnv.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first procedure Environment Close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if root.closed || moduleEnv.closed || procedureEnv.closeComplete.Load() || rootState.attempts != 0 {
		t.Fatalf("ancestor released before leaf cleanup: root=%v module=%v procedure=%v root releases=%d",
			root.closed, moduleEnv.closed, procedureEnv.closeComplete.Load(), rootState.attempts)
	}

	if err := root.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("root retry while descendants remain blocked = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := procedureEnv.Close(); err != nil {
		t.Fatalf("procedure Environment retry = %v", err)
	}
	if err := moduleEnv.Close(); err != nil {
		t.Fatalf("module Environment retry = %v", err)
	}
	if err := root.Close(); err != nil {
		t.Fatalf("root retry after descendants complete = %v", err)
	}
	if leafState.attempts != 2 || rootState.attempts != 1 ||
		!procedureEnv.closeComplete.Load() || !moduleEnv.closeComplete.Load() ||
		!root.closeComplete.Load() {
		t.Fatalf("final state leaf attempts=%d root releases=%d procedure=%v module=%v root=%v",
			leafState.attempts, rootState.attempts, procedureEnv.closeComplete.Load(),
			moduleEnv.closeComplete.Load(), root.closeComplete.Load())
	}
}


func TestEnvironmentAttachToParentKeepsLexicalAndTeardownGraphsConsistent(t *testing.T) {
	originalParent := NewEnvironment()
	staticParent := NewEnvironment()
	frame := NewEnvironment()

	if err := frame.attachToParent(staticParent); err != nil {
		t.Fatalf("attach activation frame to Static Environment: %v", err)
	}
	if frame.parent != staticParent {
		t.Fatal("activation frame lexical parent does not match Static Environment")
	}
	if _, ok := staticParent.children[frame]; !ok {
		t.Fatal("Static Environment does not own activation frame in its child registry")
	}
	if _, ok := originalParent.children[frame]; ok {
		t.Fatal("detached activation frame unexpectedly remains registered under original parent")
	}
	if err := originalParent.Close(); err != nil {
		t.Fatalf("close unused original parent: %v", err)
	}
	if err := staticParent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("close Static parent before activation frame = %v, want ErrEnvironmentCleanupPending", err)
	}
	if staticParent.closed || frame.closed {
		t.Fatal("Static parent or activation frame was marked closed while child remained active")
	}
	if err := frame.Close(); err != nil {
		t.Fatalf("close activation frame: %v", err)
	}
	if err := staticParent.Close(); err != nil {
		t.Fatalf("close Static parent after activation frame: %v", err)
	}
}


func TestEnvironmentAttachToParentRejectsReparentingAndExpiredParents(t *testing.T) {
	firstParent := NewEnvironment()
	secondParent := NewEnvironment()
	frame := NewEnvironment()

	if err := frame.attachToParent(firstParent); err != nil {
		t.Fatalf("initial attach: %v", err)
	}
	if err := frame.attachToParent(secondParent); err == nil {
		t.Fatal("reattaching an owned activation frame should fail")
	}
	if frame.parent != firstParent {
		t.Fatal("failed reparenting changed the lexical parent")
	}
	if _, ok := firstParent.children[frame]; !ok {
		t.Fatal("failed reparenting removed the original ownership edge")
	}
	if _, ok := secondParent.children[frame]; ok {
		t.Fatal("failed reparenting registered a second ownership edge")
	}

	if err := firstParent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("close original parent while frame is active = %v, want pending", err)
	}
	if err := frame.Close(); err != nil {
		t.Fatalf("close activation frame: %v", err)
	}
	if err := firstParent.Close(); err != nil {
		t.Fatalf("close original parent after frame: %v", err)
	}
	if err := secondParent.Close(); err != nil {
		t.Fatalf("close unused second parent: %v", err)
	}

	expiredParent := NewEnvironment()
	if err := expiredParent.Close(); err != nil {
		t.Fatalf("close parent before attach: %v", err)
	}
	detached := NewEnvironment()
	if err := detached.attachToParent(expiredParent); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("attach to expired parent = %v, want ErrEnvironmentParentClosed", err)
	}
	if detached.parent != nil {
		t.Fatal("failed attach to expired parent changed the detached frame")
	}
	if err := detached.Close(); err != nil {
		t.Fatalf("close frame after rejected attach: %v", err)
	}
}
