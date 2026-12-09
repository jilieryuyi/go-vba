package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)


func TestResetModuleStaticLocalsInvalidatesPreviouslyIssuedDispatchReferences(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	staticEnvironment := NewEnvironment()
	if err := staticEnvironment.DeclareTyped("counter", runtime.Long(11), runtime.LongKind, false); err != nil {
		t.Fatalf("declare Static counter: %v", err)
	}
	module := &moduleRuntime{
		module:       &ast.Module{Name: "StaticGenerationProbe"},
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}
	ctx.modules["staticgenerationprobe"] = module

	staleReference, err := staticEnvironment.DispatchReference("counter")
	if err != nil {
		t.Fatalf("create dispatch reference: %v", err)
	}
	if err := ctx.ResetModuleStaticLocals("StaticGenerationProbe"); err != nil {
		t.Fatalf("reset Static locals: %v", err)
	}

	if _, err := staleReference.Read(); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("stale Static dispatch read = %v, want ErrEnvironmentClosed", err)
	}
	if err := staleReference.Write(runtime.Long(99)); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("stale Static dispatch write = %v, want ErrEnvironmentClosed", err)
	}

	// A subsequent invocation receives a fresh Environment; an old dispatch
	// reference must never become valid against the replacement storage.
	replacement := NewEnvironment()
	if err := replacement.DeclareTyped("counter", runtime.Long(22), runtime.LongKind, false); err != nil {
		t.Fatalf("declare replacement Static counter: %v", err)
	}
	freshReference, err := replacement.DispatchReference("counter")
	if err != nil {
		t.Fatalf("create replacement dispatch reference: %v", err)
	}
	if err := freshReference.Write(runtime.Long(33)); err != nil {
		t.Fatalf("write replacement Static counter: %v", err)
	}
	if _, err := staleReference.Read(); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("stale reference became valid after Static storage recreation: %v", err)
	}
	value, err := replacement.Get("counter")
	if err != nil {
		t.Fatalf("read replacement Static counter: %v", err)
	}
	if got, _ := value.Int64(); got != 33 {
		t.Fatalf("replacement Static counter = %d, want 33", got)
	}
	if err := replacement.Close(); err != nil {
		t.Fatalf("close replacement Environment: %v", err)
	}
}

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

func TestResetModuleStaticLocalsClosesSharedEnvironmentOnce(t *testing.T) {
	state := &environmentOwnedObjectState{}
	shared := newCleanupTestEnvironment(t, state)
	module := &moduleRuntime{
		module: &ast.Module{Name: "SharedStaticProbe"},
		staticLocals: map[string]*Environment{
			"first": shared,
			"second": shared,
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.modules["sharedstaticprobe"] = module

	if err := ctx.ResetModuleStaticLocals("SharedStaticProbe"); err != nil {
		t.Fatalf("reset shared Static environment: %v", err)
	}
	if len(module.staticLocals) != 0 {
		t.Fatalf("remaining aliases after successful reset = %d, want 0", len(module.staticLocals))
	}
	if state.releases != 1 {
		t.Fatalf("shared environment released %d references, want exactly 1", state.releases)
	}
}

func TestResetAllModuleStaticLocalsRetainsEveryAliasAfterSharedFailure(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	shared := newCleanupTestEnvironment(t, state)
	firstModule := &moduleRuntime{
		module: &ast.Module{Name: "A"},
		staticLocals: map[string]*Environment{"worker": shared},
	}
	secondModule := &moduleRuntime{
		module: &ast.Module{Name: "B"},
		staticLocals: map[string]*Environment{"worker": shared},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.modules["a"] = firstModule
	ctx.modules["b"] = secondModule

	if err := ctx.ResetAllModuleStaticLocals(); err == nil {
		t.Fatal("expected shared Static environment cleanup failure")
	}
	if firstModule.staticLocals["worker"] != shared || secondModule.staticLocals["worker"] != shared {
		t.Fatal("failed shared environment lost one or more module aliases")
	}
	if state.releases != 0 {
		t.Fatalf("successful releases before retry = %d, want 0", state.releases)
	}

	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("retry shared Static cleanup: %v", err)
	}
	if len(firstModule.staticLocals) != 0 || len(secondModule.staticLocals) != 0 {
		t.Fatal("successful retry did not remove every alias")
	}
	if state.releases != 1 {
		t.Fatalf("shared environment releases after retry = %d, want exactly 1", state.releases)
	}
}

func TestResetModuleStaticLocalsRemovesCrossModuleAliases(t *testing.T) {
	state := &environmentOwnedObjectState{}
	shared := newCleanupTestEnvironment(t, state)
	firstModule := &moduleRuntime{
		module: &ast.Module{Name: "First"},
		staticLocals: map[string]*Environment{"worker": shared},
	}
	secondModule := &moduleRuntime{
		module: &ast.Module{Name: "Second"},
		staticLocals: map[string]*Environment{"alias": shared},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.modules["first"] = firstModule
	ctx.modules["second"] = secondModule

	if err := ctx.ResetModuleStaticLocals("First"); err != nil {
		t.Fatalf("reset first module Static locals: %v", err)
	}
	if len(firstModule.staticLocals) != 0 || len(secondModule.staticLocals) != 0 {
		t.Fatalf("successful reset left stale aliases: first=%d second=%d",
			len(firstModule.staticLocals), len(secondModule.staticLocals))
	}
	if state.releases != 1 {
		t.Fatalf("shared environment releases = %d, want exactly 1", state.releases)
	}
}

func TestResetModuleStaticLocalsFailureRetainsCrossModuleAliases(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	shared := newCleanupTestEnvironment(t, state)
	firstModule := &moduleRuntime{
		module: &ast.Module{Name: "First"},
		staticLocals: map[string]*Environment{"worker": shared},
	}
	secondModule := &moduleRuntime{
		module: &ast.Module{Name: "Second"},
		staticLocals: map[string]*Environment{"alias": shared},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.modules["first"] = firstModule
	ctx.modules["second"] = secondModule

	if err := ctx.ResetModuleStaticLocals("First"); err == nil {
		t.Fatal("expected transient shared Environment cleanup failure")
	}
	if firstModule.staticLocals["worker"] != shared || secondModule.staticLocals["alias"] != shared {
		t.Fatal("failed reset discarded one or more cross-module aliases")
	}
	if state.releases != 0 {
		t.Fatalf("successful releases before retry = %d, want 0", state.releases)
	}

	if err := ctx.ResetModuleStaticLocals("Second"); err != nil {
		t.Fatalf("retry reset through second module alias: %v", err)
	}
	if len(firstModule.staticLocals) != 0 || len(secondModule.staticLocals) != 0 {
		t.Fatal("successful retry did not remove every cross-module alias")
	}
	if state.releases != 1 {
		t.Fatalf("shared environment releases after retry = %d, want exactly 1", state.releases)
	}
}

func TestModuleStaticResetRejectsReentrantResetFromReleaseCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &environmentCloseReentrantState{}
	environment := NewEnvironment()
	object := &environmentCloseReentrantObject{state: state}
	object.onClose = func() {
		state.nestedErr = ctx.ResetAllModuleStaticLocals()
	}
	if err := environment.Declare("resource", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}
	module := &moduleRuntime{
		module: &ast.Module{Name: "ReentrantStaticReset"},
		staticLocals: map[string]*Environment{"worker": environment},
	}
	ctx.modules["reentrantstaticreset"] = module

	if err := ctx.ResetModuleStaticLocals("ReentrantStaticReset"); err != nil {
		t.Fatalf("outer Static reset: %v", err)
	}
	if state.nestedErr != ErrModuleStaticResetInProgress {
		t.Fatalf("nested Static reset error = %v, want ErrModuleStaticResetInProgress", state.nestedErr)
	}
	if state.closeCalls != 1 {
		t.Fatalf("release callback count = %d, want exactly 1", state.closeCalls)
	}
	if len(module.staticLocals) != 0 {
		t.Fatalf("Static environments after outer reset = %d, want 0", len(module.staticLocals))
	}
	if ctx.moduleStaticResetActive {
		t.Fatal("Static reset reentrancy guard remained active after completion")
	}
}



func TestModuleStaticResetRetainsEnvironmentDependencyTokenAcrossRetry(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	environment := newCleanupTestEnvironment(t, state)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "StaticTokenProbe"},
		staticLocals: map[string]*Environment{"worker": environment},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.modules["statictokenprobe"] = module

	if err := ctx.ResetModuleStaticLocals("StaticTokenProbe"); err == nil {
		t.Fatal("first Static reset should report injected Release failure")
	}
	token := ctx.environmentCleanupTokens[environment]
	if token == nil {
		t.Fatal("failed Static Environment has no retained cleanup token")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironment); got != 1 {
		t.Fatalf("pending Environment tokens=%d, want 1", got)
	}
	if module.staticLocals["worker"] != environment {
		t.Fatal("failed Static Environment was removed from its owner registry")
	}

	if err := ctx.ResetModuleStaticLocals("StaticTokenProbe"); err != nil {
		t.Fatalf("retry Static reset: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironment); got != 0 {
		t.Fatalf("pending Environment tokens after retry=%d, want 0", got)
	}
	if _, exists := ctx.environmentCleanupTokens[environment]; exists {
		t.Fatal("completed Environment token remains in context ownership map")
	}
	if len(module.staticLocals) != 0 || state.releases != 1 {
		t.Fatalf("Static retry result: environments=%d releases=%d, want 0/1", len(module.staticLocals), state.releases)
	}
}


func TestProcedureStaticEnvironmentRejectsExpiredOwnersWithoutPublishing(t *testing.T) {
	procedure := &ast.ProcedureDeclaration{Name: "Worker", IsStatic: true}

	t.Run("module owner", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		moduleVariables := NewEnvironment()
		if err := moduleVariables.Close(); err != nil {
			t.Fatalf("close module owner: %v", err)
		}
		module := &moduleRuntime{module: &ast.Module{Name: "ExpiredModule"}, variables: moduleVariables}
		environment, err := ctx.procedureStaticEnvironment(procedure, ctx.rootVariables, module)
		if !errors.Is(err, ErrEnvironmentParentClosed) {
			t.Fatalf("Static Environment creation error = %v, want ErrEnvironmentParentClosed", err)
		}
		if environment != nil {
			t.Fatal("failed Static Environment creation returned an Environment")
		}
		if len(module.staticLocals) != 0 {
			t.Fatalf("failed creation published %d module Static entries", len(module.staticLocals))
		}
		if err := ctx.Close(); err != nil {
			t.Fatalf("close context: %v", err)
		}
	})

	t.Run("context owner", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		parent := NewEnvironment()
		if err := parent.Close(); err != nil {
			t.Fatalf("close procedure parent: %v", err)
		}
		environment, err := ctx.procedureStaticEnvironment(procedure, parent, nil)
		if !errors.Is(err, ErrEnvironmentParentClosed) {
			t.Fatalf("Static Environment creation error = %v, want ErrEnvironmentParentClosed", err)
		}
		if environment != nil {
			t.Fatal("failed Static Environment creation returned an Environment")
		}
		if len(ctx.staticLocals) != 0 {
			t.Fatalf("failed creation published %d context Static entries", len(ctx.staticLocals))
		}
		if err := ctx.Close(); err != nil {
			t.Fatalf("close context: %v", err)
		}
	})
}

func TestResetAllModuleStaticLocalsClosesEnvironmentsInStableRegistryOrder(t *testing.T) {
	state := &orderedCleanupState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	newStatic := func(id string) *Environment {
		environment := NewEnvironment()
		if err := environment.Declare("resource", runtime.ObjectValue(&orderedCleanupObject{
			state: state,
			id:    id,
		}), false); err != nil {
			t.Fatalf("declare Static resource %s: %v", id, err)
		}
		return environment
	}

	// Insert module names and Static keys in reverse order. ResetAll must
	// close modules lexically, then each module's Static keys lexically.
	moduleB := &moduleRuntime{
		module: &ast.Module{Name: "B"},
		staticLocals: map[string]*Environment{
			"z-last":  newStatic("B.z"),
			"a-first": newStatic("B.a"),
		},
	}
	moduleA := &moduleRuntime{
		module: &ast.Module{Name: "A"},
		staticLocals: map[string]*Environment{
			"z-last":  newStatic("A.z"),
			"a-first": newStatic("A.a"),
		},
	}
	ctx.modules["b"] = moduleB
	ctx.modules["a"] = moduleA

	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("ResetAllModuleStaticLocals: %v", err)
	}
	want := []string{"A.a", "A.z", "B.a", "B.z"}
	if len(state.order) != len(want) {
		t.Fatalf("Static Environment close order = %v, want %v", state.order, want)
	}
	for i := range want {
		if state.order[i] != want[i] {
			t.Fatalf("Static Environment close order = %v, want %v", state.order, want)
		}
	}
	if len(moduleA.staticLocals) != 0 || len(moduleB.staticLocals) != 0 {
		t.Fatalf("Static registries not emptied: A=%d B=%d", len(moduleA.staticLocals), len(moduleB.staticLocals))
	}
}
