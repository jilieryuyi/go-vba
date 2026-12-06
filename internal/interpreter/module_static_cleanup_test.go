package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestResetModuleStaticLocalsReleasesCOMReferences(t *testing.T) {
	state := &environmentOwnedObjectState{}
	first := newCleanupTestEnvironment(t, state)
	second := newCleanupTestEnvironment(t, state)
	module := &moduleRuntime{
		module: &ast.Module{Name: "StaticProbe"},
		staticLocals: map[string]*Environment{"first": first, "second": second},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.modules["staticprobe"] = module

	if err := ctx.ResetModuleStaticLocals("StaticProbe"); err != nil {
		t.Fatalf("reset Static locals: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("COM Release count = %d, want 2", state.releases)
	}
	if len(module.staticLocals) != 0 {
		t.Fatalf("retained Static environments after reset: %d", len(module.staticLocals))
	}
	if err := ctx.ResetModuleStaticLocals("StaticProbe"); err != nil {
		t.Fatalf("repeat reset: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("repeat reset released references again: %d", state.releases)
	}
}

func TestResetModuleStaticLocalsRetainsFailedEnvironmentForRetry(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	failed := newCleanupTestEnvironment(t, state)
	successful := newCleanupTestEnvironment(t, state)
	module := &moduleRuntime{
		module: &ast.Module{Name: "StaticProbe"},
		staticLocals: map[string]*Environment{"failed": failed, "successful": successful},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.modules["staticprobe"] = module

	if err := ctx.ResetModuleStaticLocals("StaticProbe"); err == nil {
		t.Fatal("expected COM Release failure")
	}
	if module.staticLocals["failed"] != failed {
		t.Fatal("failed environment was discarded instead of retained")
	}
	if _, exists := module.staticLocals["successful"]; exists {
		t.Fatal("successfully closed environment was retained")
	}
	if state.releases != 1 {
		t.Fatalf("successful releases on first reset = %d, want 1", state.releases)
	}

	if err := ctx.ResetModuleStaticLocals("StaticProbe"); err != nil {
		t.Fatalf("retry reset: %v", err)
	}
	if len(module.staticLocals) != 0 || state.releases != 2 {
		t.Fatalf("retry did not finish cleanup: environments=%d releases=%d", len(module.staticLocals), state.releases)
	}
}

func TestResetAllModuleStaticLocalsContinuesAfterReleaseFailure(t *testing.T) {
	failedState := &environmentOwnedObjectState{failNext: 1}
	successState := &environmentOwnedObjectState{}
	failed := newCleanupTestEnvironment(t, failedState)
	successful := newCleanupTestEnvironment(t, successState)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	failedModule := &moduleRuntime{module: &ast.Module{Name: "A"}, staticLocals: map[string]*Environment{"worker": failed}}
	successModule := &moduleRuntime{module: &ast.Module{Name: "B"}, staticLocals: map[string]*Environment{"worker": successful}}
	ctx.modules["a"] = failedModule
	ctx.modules["b"] = successModule

	if err := ctx.ResetAllModuleStaticLocals(); err == nil {
		t.Fatal("expected aggregated COM Release failure")
	}
	if failedModule.staticLocals["worker"] != failed {
		t.Fatal("failed module environment was discarded")
	}
	if len(successModule.staticLocals) != 0 {
		t.Fatal("successful module environment was not released")
	}
	if successState.releases != 1 {
		t.Fatalf("successful module Release count = %d, want 1", successState.releases)
	}
	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("retry all Static resets: %v", err)
	}
	if len(failedModule.staticLocals) != 0 || failedState.releases != 1 {
		t.Fatalf("failed module retry incomplete: environments=%d releases=%d", len(failedModule.staticLocals), failedState.releases)
	}
}
