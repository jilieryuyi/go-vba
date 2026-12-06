package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseReleasesOwnedEnvironmentsOnce(t *testing.T) {
	state := &environmentOwnedObjectState{}
	root := newCleanupTestEnvironment(t, state)
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("moduleItem", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	moduleStatic := NewChildEnvironment(moduleVariables)
	if err := moduleStatic.Declare("staticItem", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{Name: "Worker"}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = moduleVariables
	ctx.modules["probe"] = &moduleRuntime{
		module: &ast.Module{Name: "Probe"},
		variables: moduleVariables,
		staticLocals: map[string]*Environment{"worker": moduleStatic},
	}
	ctx.staticLocals[procedure] = NewChildEnvironment(root)

	// Add a fourth owned reference to the context-level Static environment.
	contextStatic := ctx.staticLocals[procedure]
	if err := contextStatic.Declare("contextStatic", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("released COM references = %d, want 4", state.releases)
	}
	if !ctx.closed || ctx.closing {
		t.Fatal("context did not reach the closed state")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("repeated Close: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("repeated Close released references again: %d", state.releases)
	}
	if _, err := ctx.Evaluate(nil); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("Evaluate after Close error = %v, want ErrEvaluationContextClosed", err)
	}
}

func TestEvaluationContextCloseRetriesFailedEnvironmentRelease(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	root := NewEnvironment()
	moduleVariables := newCleanupTestEnvironment(t, state)
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = moduleVariables
	ctx.modules["probe"] = &moduleRuntime{
		module: &ast.Module{Name: "Probe"},
		variables: moduleVariables,
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("expected first Close to report COM Release failure")
	}
	if ctx.closed || !ctx.closing {
		t.Fatal("context should remain sealed but incomplete after cleanup failure")
	}
	if ctx.modules["probe"].variables != moduleVariables {
		t.Fatal("failed module environment was discarded")
	}
	if _, err := ctx.Evaluate(nil); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("Evaluate during retryable teardown error = %v, want ErrEvaluationContextClosed", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed || ctx.modules["probe"].variables != nil {
		t.Fatal("retry did not complete context teardown")
	}
	if state.releases != 1 {
		t.Fatalf("successful COM Release count = %d, want 1", state.releases)
	}
}

func TestEvaluationContextCloseRejectsActiveExecution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.executeDepth = 1
	if err := ctx.Close(); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("Close during execution error = %v, want ErrResetDuringExecution", err)
	}
	if ctx.closing || ctx.closed {
		t.Fatal("Close changed lifecycle state while execution was active")
	}
}
