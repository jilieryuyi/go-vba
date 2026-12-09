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
