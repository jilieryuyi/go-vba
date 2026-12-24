package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"strings"
	"testing"
)

// Source: internal/interpreter/module_static_cleanup_handoff_test.go
type singleStaticHandoffState struct {
	context      *EvaluationContext
	closeCalls   int
	callbackRuns int
	failFirst    bool
}

type singleStaticHandoffObject struct {
	state *singleStaticHandoffState
}

func (o *singleStaticHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &singleStaticHandoffObject{state: o.state}, nil
}

func (o *singleStaticHandoffObject) Close() error {
	o.state.closeCalls++
	if o.state.closeCalls == 1 {
		o.state.context.retainPendingHostLeaseCleanup(func() error {
			o.state.callbackRuns++
			return nil
		})
		if o.state.failFirst {
			return errors.New("injected Static release failure after cleanup handoff")
		}
	}
	return nil
}

type singleStaticHandoffCounter struct {
	closeCalls int
}

type singleStaticHandoffCounterObject struct {
	state *singleStaticHandoffCounter
}

func (o *singleStaticHandoffCounterObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &singleStaticHandoffCounterObject{state: o.state}, nil
}

func (o *singleStaticHandoffCounterObject) Close() error {
	o.state.closeCalls++
	return nil
}


type failOnceStaticCloseState struct {
	closeCalls int
}

type failOnceStaticCloseObject struct {
	state *failOnceStaticCloseState
}

func (o *failOnceStaticCloseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &failOnceStaticCloseObject{state: o.state}, nil
}

func (o *failOnceStaticCloseObject) Close() error {
	o.state.closeCalls++
	if o.state.closeCalls == 1 {
		return errors.New("injected one-time Static close failure")
	}
	return nil
}

// drainHandedOffHostLeaseCleanup discharges the Host lease callbacks a Release
// callback handed to the context, mirroring how Close drains the queue: a
// successful callback completes its dependency token so the obligation is not
// reported as pending by a later reset.
func drainHandedOffHostLeaseCleanup(t *testing.T, ctx *EvaluationContext) {
	t.Helper()
	pending := ctx.pendingHostLeaseCleanup
	ctx.pendingHostLeaseCleanup = nil
	for _, obligation := range pending {
		if err := obligation.cleanup(); err != nil {
			t.Fatalf("drain handed-off Host cleanup: %v", err)
		}
		if obligation.token != nil {
			obligation.token.Complete()
		}
	}
}


func TestResetModuleStaticLocalsDefersLaterScopesAfterCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleVariables := NewChildEnvironment(ctx.rootVariables)

	firstState := &singleStaticHandoffState{context: ctx}
	firstStatic := NewChildEnvironment(moduleVariables)
	if err := firstStatic.Declare("handoff", runtime.ObjectValue(&singleStaticHandoffObject{state: firstState}), false); err != nil {
		t.Fatal(err)
	}
	laterState := &singleStaticHandoffCounter{}
	laterStatic := NewChildEnvironment(moduleVariables)
	if err := laterStatic.Declare("later", runtime.ObjectValue(&singleStaticHandoffCounterObject{state: laterState}), false); err != nil {
		t.Fatal(err)
	}

	ctx.modules["probe"] = &moduleRuntime{
		module:       &ast.Module{Name: "Probe"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"aFirst": firstStatic, "zLater": laterStatic},
	}
	sharedProcedure := &ast.ProcedureDeclaration{Name: "SharedProcedure"}
	ctx.staticLocals[sharedProcedure] = laterStatic

	if err := ctx.ResetModuleStaticLocals("Probe"); err == nil {
		t.Fatal("reset should report callback handoff")
	}
	if firstState.closeCalls != 1 || laterState.closeCalls != 0 {
		t.Fatalf("first reset close counts: first=%d later=%d, want 1/0", firstState.closeCalls, laterState.closeCalls)
	}
	if ctx.modules["probe"].staticLocals["zLater"] != laterStatic {
		t.Fatal("later Static environment was removed after callback handoff")
	}
	if ctx.staticLocals[sharedProcedure] != laterStatic {
		t.Fatal("unvisited context Static alias was removed during Module reset handoff")
	}

	drainHandedOffHostLeaseCleanup(t, ctx)
	if firstState.callbackRuns != 1 {
		t.Fatalf("handoff callback runs = %d, want 1", firstState.callbackRuns)
	}

	if err := ctx.ResetModuleStaticLocals("Probe"); err != nil {
		t.Fatalf("second reset should close remaining Static scope: %v", err)
	}
	if _, exists := ctx.staticLocals[sharedProcedure]; exists {
		t.Fatal("successfully closed shared Environment retained a context Static alias")
	}
	if laterState.closeCalls != 1 {
		t.Fatalf("later Static close calls = %d, want 1", laterState.closeCalls)
	}
	if len(ctx.modules["probe"].staticLocals) != 0 {
		t.Fatalf("Static registry still contains %d entries", len(ctx.modules["probe"].staticLocals))
	}
}

func TestResetModuleStaticLocalsRetainsFailedScopeAfterCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	firstState := &singleStaticHandoffState{context: ctx, failFirst: true}
	firstStatic := NewChildEnvironment(moduleVariables)
	if err := firstStatic.Declare("handoff", runtime.ObjectValue(&singleStaticHandoffObject{state: firstState}), false); err != nil {
		t.Fatal(err)
	}
	laterState := &singleStaticHandoffCounter{}
	laterStatic := NewChildEnvironment(moduleVariables)
	if err := laterStatic.Declare("later", runtime.ObjectValue(&singleStaticHandoffCounterObject{state: laterState}), false); err != nil {
		t.Fatal(err)
	}
	ctx.modules["probe"] = &moduleRuntime{
		module:       &ast.Module{Name: "Probe"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"aFirst": firstStatic, "zLater": laterStatic},
	}
	sharedProcedure := &ast.ProcedureDeclaration{Name: "SharedProcedure"}
	ctx.staticLocals[sharedProcedure] = firstStatic

	err := ctx.ResetModuleStaticLocals("Probe")
	if !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("reset error = %v, want ErrHostCleanupPending", err)
	}
	if firstState.closeCalls != 1 || laterState.closeCalls != 0 {
		t.Fatalf("first reset close counts: failed=%d later=%d, want 1/0", firstState.closeCalls, laterState.closeCalls)
	}
	if ctx.modules["probe"].staticLocals["aFirst"] != firstStatic || ctx.modules["probe"].staticLocals["zLater"] != laterStatic {
		t.Fatal("failed Static scope or unvisited Static scope was removed")
	}
	if ctx.staticLocals[sharedProcedure] != firstStatic {
		t.Fatal("failed shared Environment lost its context Static alias")
	}

	drainHandedOffHostLeaseCleanup(t, ctx)
	if firstState.callbackRuns != 1 {
		t.Fatalf("handoff callback runs = %d, want 1", firstState.callbackRuns)
	}

	if err := ctx.ResetModuleStaticLocals("Probe"); err != nil {
		t.Fatalf("retry reset should finish after failed Static release is retried: %v", err)
	}
	if _, exists := ctx.staticLocals[sharedProcedure]; exists {
		t.Fatal("successful retry left a stale context Static alias")
	}
	if firstState.closeCalls != 2 || laterState.closeCalls != 1 {
		t.Fatalf("retry close counts: failed=%d later=%d, want 2/1", firstState.closeCalls, laterState.closeCalls)
	}
	if len(ctx.modules["probe"].staticLocals) != 0 {
		t.Fatalf("Static registry still contains %d entries", len(ctx.modules["probe"].staticLocals))
	}
}

func TestResetAllModuleStaticLocalsRemovesSharedAliasesBeforeCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &singleStaticHandoffState{context: ctx}
	shared := NewEnvironment()
	if err := shared.Declare("handoff", runtime.ObjectValue(&singleStaticHandoffObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	first := &moduleRuntime{
		module: &ast.Module{Name: "First"},
		staticLocals: map[string]*Environment{"worker": shared},
	}
	second := &moduleRuntime{
		module: &ast.Module{Name: "Second"},
		staticLocals: map[string]*Environment{"alias": shared},
	}
	ctx.modules["first"] = first
	ctx.modules["second"] = second
	sharedProcedure := &ast.ProcedureDeclaration{Name: "SharedProcedure"}
	ctx.staticLocals[sharedProcedure] = shared

	if err := ctx.ResetAllModuleStaticLocals(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("reset error = %v, want ErrHostCleanupPending", err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("shared Environment close calls = %d, want 1", state.closeCalls)
	}
	if len(first.staticLocals) != 0 || len(second.staticLocals) != 0 {
		t.Fatalf("successful shared reset left aliases after callback handoff: first=%d second=%d",
			len(first.staticLocals), len(second.staticLocals))
	}
	if _, exists := ctx.staticLocals[sharedProcedure]; exists {
		t.Fatal("successful shared reset left a context-level Static alias")
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("handed-off Host cleanup count = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	drainHandedOffHostLeaseCleanup(t, ctx)
	if state.callbackRuns != 1 {
		t.Fatalf("handoff callback runs = %d, want 1", state.callbackRuns)
	}
}


func TestContextCloseDoesNotRetryFailedSharedStaticEnvironmentInSamePass(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	state := &singleStaticHandoffState{context: ctx, failFirst: true}
	shared := NewChildEnvironment(moduleVariables)
	if err := shared.Declare("handoff", runtime.ObjectValue(&singleStaticHandoffObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	module := &moduleRuntime{
		module:       &ast.Module{Name: "Probe"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"worker": shared},
	}
	ctx.modules["probe"] = module
	procedure := &ast.ProcedureDeclaration{Name: "SharedProcedure"}
	ctx.staticLocals[procedure] = shared

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ErrHostCleanupPending", err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("failed shared Static Environment was closed %d times in first pass, want exactly once", state.closeCalls)
	}
	if module.staticLocals["worker"] != shared || ctx.staticLocals[procedure] != shared {
		t.Fatal("failed shared Static Environment lost one of its retry aliases")
	}
	if module.variables != moduleVariables {
		t.Fatal("module parent Environment was released after Static cleanup failed")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should finish the retained cleanup: %v", err)
	}
	if state.closeCalls != 2 {
		t.Fatalf("shared Static Environment close calls after retry = %d, want 2", state.closeCalls)
	}
	if len(module.staticLocals) != 0 {
		t.Fatalf("Module Static registry retains %d aliases after successful retry", len(module.staticLocals))
	}
	if _, exists := ctx.staticLocals[procedure]; exists {
		t.Fatal("context Static registry retained an alias after successful retry")
	}
	if !ctx.closed {
		t.Fatal("Context.Close did not mark context closed after cleanup completed")
	}
}


func TestContextCloseKeepsEarlierModuleProgressWhenLaterStaticFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	failedParent := NewChildEnvironment(ctx.rootVariables)
	succeededParent := NewChildEnvironment(ctx.rootVariables)

	failedState := &failOnceStaticCloseState{}
	failedStatic := NewChildEnvironment(failedParent)
	if err := failedStatic.Declare("resource", runtime.ObjectValue(&failOnceStaticCloseObject{state: failedState}), false); err != nil {
		t.Fatal(err)
	}
	succeededState := &singleStaticHandoffCounter{}
	succeededStatic := NewChildEnvironment(succeededParent)
	if err := succeededStatic.Declare("resource", runtime.ObjectValue(&singleStaticHandoffCounterObject{state: succeededState}), false); err != nil {
		t.Fatal(err)
	}

	failedModule := &moduleRuntime{module: &ast.Module{Name: "B_Failed"}, variables: failedParent, staticLocals: map[string]*Environment{
		"worker": failedStatic, "z_success_alias": succeededStatic,
	}}
	succeededModule := &moduleRuntime{module: &ast.Module{Name: "A_Succeeded"}, variables: succeededParent, staticLocals: map[string]*Environment{
		"worker": succeededStatic, "z_failed_alias": failedStatic,
	}}
	ctx.modules["b_failed"] = failedModule
	ctx.modules["a_succeeded"] = succeededModule
	failedProcedure := &ast.ProcedureDeclaration{Name: "FailedAlias"}
	succeededProcedure := &ast.ProcedureDeclaration{Name: "SucceededAlias"}
	ctx.staticLocals[failedProcedure] = failedStatic
	ctx.staticLocals[succeededProcedure] = succeededStatic

	if err := ctx.Close(); err == nil {
		t.Fatal("first Context.Close should report the injected Static cleanup failure")
	}
	if failedState.closeCalls != 1 || succeededState.closeCalls != 1 {
		t.Fatalf("first close counts: failed=%d succeeded=%d, want 1/1", failedState.closeCalls, succeededState.closeCalls)
	}
	if failedModule.staticLocals["worker"] != failedStatic || ctx.staticLocals[failedProcedure] != failedStatic {
		t.Fatal("failed Environment did not retain all aliases")
	}
	if failedParent.closed || succeededParent.closed {
		t.Fatal("module parent Environment closed before Static cleanup retry completed")
	}
	if len(succeededModule.staticLocals) != 1 || succeededModule.staticLocals["z_failed_alias"] != failedStatic {
		t.Fatal("successful Module Static alias was not removed while failed cross-module alias was retained")
	}
	if _, exists := failedModule.staticLocals["z_success_alias"]; exists {
		t.Fatal("cross-module alias to successfully closed Environment was retained")
	}
	if failedModule.staticLocals["worker"] != failedStatic || succeededModule.staticLocals["z_failed_alias"] != failedStatic {
		t.Fatal("failed Environment did not retain all cross-module aliases")
	}
	if _, exists := ctx.staticLocals[succeededProcedure]; exists {
		t.Fatal("successfully closed Context Static Environment retained an alias")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should retry only the failed Environment: %v", err)
	}
	if failedState.closeCalls != 2 || succeededState.closeCalls != 1 {
		t.Fatalf("retry close counts: failed=%d succeeded=%d, want 2/1", failedState.closeCalls, succeededState.closeCalls)
	}
	if !failedParent.closed || !succeededParent.closed {
		t.Fatal("module parent Environments were not closed after Static cleanup succeeded")
	}
	if len(failedModule.staticLocals) != 0 || len(succeededModule.staticLocals) != 0 {
		t.Fatal("cross-module Static aliases remain after retry completed")
	}
	if _, exists := ctx.staticLocals[failedProcedure]; exists {
		t.Fatal("failed Environment retained a context Static alias after successful retry")
	}
}

func TestResetModuleStaticLocalsRetainsAndRemovesCrossModuleAliasesAcrossRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &failOnceStaticCloseState{}
	shared := NewEnvironment()
	if err := shared.Declare("resource", runtime.ObjectValue(&failOnceStaticCloseObject{state: state}), false); err != nil {
		t.Fatal(err)
	}

	target := &moduleRuntime{
		module:       &ast.Module{Name: "Target"},
		staticLocals: map[string]*Environment{"worker": shared},
	}
	other := &moduleRuntime{
		module:       &ast.Module{Name: "Other"},
		staticLocals: map[string]*Environment{"alias": shared},
	}
	ctx.modules["target"] = target
	ctx.modules["other"] = other
	procedure := &ast.ProcedureDeclaration{Name: "SharedProcedure"}
	ctx.staticLocals[procedure] = shared

	if err := ctx.ResetModuleStaticLocals("Target"); err == nil {
		t.Fatal("first reset should report the injected Static cleanup failure")
	}
	if state.closeCalls != 1 {
		t.Fatalf("first reset close calls = %d, want 1", state.closeCalls)
	}
	if target.staticLocals["worker"] != shared || other.staticLocals["alias"] != shared || ctx.staticLocals[procedure] != shared {
		t.Fatal("failed Static Environment lost an alias in one of the registries")
	}

	if err := ctx.ResetModuleStaticLocals("Target"); err != nil {
		t.Fatalf("retry reset should close the retained Static Environment: %v", err)
	}
	if state.closeCalls != 2 {
		t.Fatalf("retry close calls = %d, want 2", state.closeCalls)
	}
	if len(target.staticLocals) != 0 || len(other.staticLocals) != 0 {
		t.Fatalf("successful retry left module aliases: target=%d other=%d", len(target.staticLocals), len(other.staticLocals))
	}
	if _, exists := ctx.staticLocals[procedure]; exists {
		t.Fatal("successful retry left a context-level Static alias")
	}
}

// Source: internal/interpreter/module_static_cleanup_test.go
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
	token := environment.contextCleanupToken
	if token == nil {
		t.Fatal("failed Static Environment has no retained cleanup token")
	}
	// A failed tracked Close transfers the same retained token to the
	// retry owner. The obligation remains pending, but it is no longer
	// counted under the initial Environment-close owner.
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 1 {
		t.Fatalf("pending Environment retry tokens=%d, want 1", got)
	}
	if token.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("failed Static Environment token owner=%q, want %q", token.Owner(), cleanupOwnerEnvironmentRetry)
	}
	if module.staticLocals["worker"] != environment {
		t.Fatal("failed Static Environment was removed from its owner registry")
	}

	if err := ctx.ResetModuleStaticLocals("StaticTokenProbe"); err != nil {
		t.Fatalf("retry Static reset: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 0 {
		t.Fatalf("pending Environment retry tokens after retry=%d, want 0", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironment); got != 0 {
		t.Fatalf("pending initial Environment tokens after retry=%d, want 0", got)
	}
	if environment.contextCleanupToken != nil {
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

// Source: internal/interpreter/module_static_distinct_failure_order_test.go
// Distinct failed Static environments must each contribute one diagnostic,
// while aliases of each environment must not duplicate that diagnostic. The
// module/key ordering is stable so callers can compare and log failures.
func TestResetAllModuleStaticLocalsAggregatesDistinctFailuresInStableOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	firstState := &failOnceStaticCloseState{}
	secondState := &failOnceStaticCloseState{}

	firstEnvironment := NewEnvironment()
	if err := firstEnvironment.Declare("resource", runtime.ObjectValue(&failOnceStaticCloseObject{state: firstState}), false); err != nil {
		t.Fatal(err)
	}
	secondEnvironment := NewEnvironment()
	if err := secondEnvironment.Declare("resource", runtime.ObjectValue(&failOnceStaticCloseObject{state: secondState}), false); err != nil {
		t.Fatal(err)
	}

	moduleA := &moduleRuntime{
		module: &ast.Module{Name: "A"},
		staticLocals: map[string]*Environment{
			"first": firstEnvironment,
			"alias": firstEnvironment,
		},
	}
	moduleB := &moduleRuntime{
		module: &ast.Module{Name: "B"},
		staticLocals: map[string]*Environment{
			"second": secondEnvironment,
			"alias":  secondEnvironment,
		},
	}
	ctx.modules["b"] = moduleB
	ctx.modules["a"] = moduleA

	err := ctx.ResetAllModuleStaticLocals()
	if err == nil {
		t.Fatal("first reset should report both injected cleanup failures")
	}
	message := err.Error()
	firstDiagnostic := "reset Static locals A.alias"
	secondDiagnostic := "reset Static locals B.alias"
	firstIndex := strings.Index(message, firstDiagnostic)
	secondIndex := strings.Index(message, secondDiagnostic)
	if firstIndex < 0 || secondIndex < 0 || firstIndex >= secondIndex {
		t.Fatalf("diagnostics are missing or not in stable module order: %v", err)
	}
	const failure = "injected one-time Static close failure"
	if got := strings.Count(message, failure); got != 2 {
		t.Fatalf("distinct cleanup failures in diagnostic = %d, want 2: %v", got, err)
	}
	if firstState.closeCalls != 1 || secondState.closeCalls != 1 {
		t.Fatalf("first-pass close calls = %d/%d, want 1/1", firstState.closeCalls, secondState.closeCalls)
	}
	if len(moduleA.staticLocals) != 2 || len(moduleB.staticLocals) != 2 {
		t.Fatalf("failed environments lost aliases: A=%d B=%d", len(moduleA.staticLocals), len(moduleB.staticLocals))
	}

	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("retry all Static cleanup: %v", err)
	}
	if len(moduleA.staticLocals) != 0 || len(moduleB.staticLocals) != 0 {
		t.Fatalf("aliases remain after successful retry: A=%d B=%d", len(moduleA.staticLocals), len(moduleB.staticLocals))
	}
	if firstState.closeCalls != 2 || secondState.closeCalls != 2 {
		t.Fatalf("retry close calls = %d/%d, want 2/2", firstState.closeCalls, secondState.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/module_static_partial_progress_aliases_test.go
// A successful Environment may be registered under several module and
// context aliases while a later Environment fails to close. ResetAll must
// remove every alias of the successful Environment, retain every alias of
// the failed Environment, and remove the latter globally on retry.
func TestResetAllModuleStaticLocalsRemovesAllAliasesAfterPartialProgress(t *testing.T) {
	successState := &environmentOwnedObjectState{}
	failedState := &environmentOwnedObjectState{failNext: 1}
	successful := newCleanupTestEnvironment(t, successState)
	failed := newCleanupTestEnvironment(t, failedState)

	moduleA := &moduleRuntime{
		module: &ast.Module{Name: "A"},
		staticLocals: map[string]*Environment{
			"first": successful,
			"second": successful,
		},
	}
	moduleB := &moduleRuntime{
		module: &ast.Module{Name: "B"},
		staticLocals: map[string]*Environment{
			"first": failed,
			"second": failed,
		},
	}
	moduleC := &moduleRuntime{
		module: &ast.Module{Name: "C"},
		staticLocals: map[string]*Environment{
			"success-alias": successful,
			"failed-alias":  failed,
		},
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.modules["a"] = moduleA
	ctx.modules["b"] = moduleB
	ctx.modules["c"] = moduleC
	successProcedure := &ast.ProcedureDeclaration{Name: "SuccessfulContextStatic"}
	failedProcedure := &ast.ProcedureDeclaration{Name: "FailedContextStatic"}
	ctx.staticLocals[successProcedure] = successful
	ctx.staticLocals[failedProcedure] = failed
	ctx.staticLocalSequence[successProcedure] = 11
	ctx.staticLocalSequence[failedProcedure] = 19

	if err := ctx.ResetAllModuleStaticLocals(); err == nil {
		t.Fatal("first reset should report the injected later Environment failure")
	}

	if successState.releases != 1 {
		t.Fatalf("successful Environment releases after partial progress = %d, want 1", successState.releases)
	}
	if len(moduleA.staticLocals) != 0 {
		t.Fatalf("successful Environment aliases survived partial progress: A=%v", moduleA.staticLocals)
	}
	if _, exists := moduleC.staticLocals["success-alias"]; exists {
		t.Fatalf("successful Environment alias survived partial progress: C=%v", moduleC.staticLocals)
	}
	if _, exists := ctx.staticLocals[successProcedure]; exists {
		t.Fatal("successful context-level Static alias survived partial progress")
	}
	if _, exists := ctx.staticLocalSequence[successProcedure]; exists {
		t.Fatal("successful context-level Static registration sequence survived partial progress")
	}
	if sequence, exists := ctx.staticLocalSequence[failedProcedure]; !exists || sequence != 19 {
		t.Fatalf("failed context-level Static registration sequence = %d, %v; want retained sequence 19", sequence, exists)
	}
	if moduleB.staticLocals["first"] != failed || moduleB.staticLocals["second"] != failed ||
		moduleC.staticLocals["failed-alias"] != failed {
		t.Fatal("failed Environment lost one or more module aliases")
	}
	if ctx.staticLocals[failedProcedure] != failed {
		t.Fatal("failed Environment lost its context-level Static alias")
	}
	if failedState.releases != 0 {
		t.Fatalf("failed Environment successful releases before retry = %d, want 0", failedState.releases)
	}

	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("retry all Static resets: %v", err)
	}
	if len(moduleA.staticLocals) != 0 || len(moduleB.staticLocals) != 0 || len(moduleC.staticLocals) != 0 {
		t.Fatalf("module Static aliases remain after retry: A=%d B=%d C=%d",
			len(moduleA.staticLocals), len(moduleB.staticLocals), len(moduleC.staticLocals))
	}
	if len(ctx.staticLocals) != 0 {
		t.Fatalf("context-level Static aliases after retry = %d, want 0", len(ctx.staticLocals))
	}
	if len(ctx.staticLocalSequence) != 0 {
		t.Fatalf("context-level Static registration sequences after retry = %d, want 0", len(ctx.staticLocalSequence))
	}
	if failedState.releases != 1 || successState.releases != 1 {
		t.Fatalf("successful release counts after retry: successful=%d failed=%d, want 1/1",
			successState.releases, failedState.releases)
	}
}

// Source: internal/interpreter/module_static_reentrant_registration_test.go
func TestResetModuleStaticLocalsRetainsReentrantStaticRegistrationForRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &moduleRuntime{
		module: &ast.Module{Name: "ReentrantModuleStatic"},
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["reentrantmodulestatic"] = module

	firstState := &environmentCloseReentrantState{}
	first := NewEnvironment()
	firstObject := &environmentCloseReentrantObject{state: firstState}
	lateState := &environmentCloseReentrantState{}
	late := NewEnvironment()
	if err := late.Declare("resource", runtime.ObjectValue(&environmentCloseReentrantObject{state: lateState}), false); err != nil {
		t.Fatalf("declare late Static resource: %v", err)
	}
	firstObject.onClose = func() {
		module.staticLocals["late"] = late
	}
	if err := first.Declare("resource", runtime.ObjectValue(firstObject), false); err != nil {
		t.Fatalf("declare initial Static resource: %v", err)
	}
	module.staticLocals["initial"] = first

	if err := ctx.ResetModuleStaticLocals("ReentrantModuleStatic"); !errors.Is(err, ErrModuleStaticCleanupPending) {
		t.Fatalf("first reset error = %v, want ErrModuleStaticCleanupPending", err)
	}
	if firstState.closeCalls != 1 {
		t.Fatalf("initial resource Close calls = %d, want 1", firstState.closeCalls)
	}
	if module.staticLocals["late"] != late {
		t.Fatal("reentrant Static Environment was lost after the first reset pass")
	}
	if first.closing || !first.closed {
		t.Fatalf("initial Environment lifecycle: closing=%v closed=%v, want false/true", first.closing, first.closed)
	}
	if late.closed {
		t.Fatal("late Static Environment was closed in the pass that registered it")
	}

	if err := ctx.ResetModuleStaticLocals("ReentrantModuleStatic"); err != nil {
		t.Fatalf("retry module Static reset: %v", err)
	}
	if len(module.staticLocals) != 0 {
		t.Fatalf("module Static entries after retry = %d, want 0", len(module.staticLocals))
	}
	if lateState.closeCalls != 1 || !late.closed {
		t.Fatalf("late resource cleanup: Close calls=%d Environment closed=%v, want 1/true", lateState.closeCalls, late.closed)
	}
	if firstState.closeCalls != 1 {
		t.Fatalf("initial resource was released more than once: %d", firstState.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


func TestContextCloseRetainsModuleParentsWhenStaticReleaseEnqueuesNewScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "ContextCloseReentrantStatic"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["contextclosereentrantstatic"] = module

	firstState := &environmentCloseReentrantState{}
	first := NewChildEnvironment(moduleVariables)
	lateState := &environmentCloseReentrantState{}
	late := NewChildEnvironment(moduleVariables)
	if err := late.Declare("resource", runtime.ObjectValue(&environmentCloseReentrantObject{state: lateState}), false); err != nil {
		t.Fatalf("declare late Static resource: %v", err)
	}
	firstObject := &environmentCloseReentrantObject{state: firstState}
	firstObject.onClose = func() {
		module.staticLocals["late"] = late
	}
	if err := first.Declare("resource", runtime.ObjectValue(firstObject), false); err != nil {
		t.Fatalf("declare initial Static resource: %v", err)
	}
	module.staticLocals["initial"] = first

	if err := ctx.Close(); !errors.Is(err, ErrModuleStaticCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ErrModuleStaticCleanupPending", err)
	}
	if firstState.closeCalls != 1 {
		t.Fatalf("initial Static resource Close calls = %d, want 1", firstState.closeCalls)
	}
	if module.staticLocals["late"] != late {
		t.Fatal("Context.Close lost Static Environment registered by Release callback")
	}
	if moduleVariables.closed {
		t.Fatal("module parent Environment was closed while callback-enqueued Static scope remained")
	}
	if ctx.closed {
		t.Fatal("context was marked closed with a pending module Static scope")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close: %v", err)
	}
	if lateState.closeCalls != 1 || !late.closed {
		t.Fatalf("late Static resource cleanup: Close calls=%d Environment closed=%v, want 1/true", lateState.closeCalls, late.closed)
	}
	if !moduleVariables.closed || !ctx.closed {
		t.Fatalf("final lifecycle: module parent closed=%v context closed=%v, want true/true", moduleVariables.closed, ctx.closed)
	}
	if firstState.closeCalls != 1 {
		t.Fatalf("initial Static resource released more than once: %d", firstState.closeCalls)
	}
}


func TestResetAllModuleStaticLocalsRetainsCrossModuleReentrantRegistration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	earlier := &moduleRuntime{
		module: &ast.Module{Name: "A_EarlierModule"},
		staticLocals: make(map[string]*Environment),
	}
	later := &moduleRuntime{
		module: &ast.Module{Name: "Z_LaterModule"},
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["a_earliermodule"] = earlier
	ctx.modules["z_latermodule"] = later

	lateState := &environmentCloseReentrantState{}
	late := NewEnvironment()
	if err := late.Declare("resource", runtime.ObjectValue(&environmentCloseReentrantObject{state: lateState}), false); err != nil {
		t.Fatalf("declare late cross-module Static resource: %v", err)
	}
	firstState := &environmentCloseReentrantState{}
	first := NewEnvironment()
	firstObject := &environmentCloseReentrantObject{state: firstState}
	firstObject.onClose = func() {
		// The earlier module's key snapshot has already been processed.
		earlier.staticLocals["registered-during-later-module-close"] = late
	}
	if err := first.Declare("resource", runtime.ObjectValue(firstObject), false); err != nil {
		t.Fatalf("declare later-module Static resource: %v", err)
	}
	later.staticLocals["initial"] = first

	if err := ctx.ResetAllModuleStaticLocals(); !errors.Is(err, ErrModuleStaticCleanupPending) {
		t.Fatalf("first reset-all error = %v, want ErrModuleStaticCleanupPending", err)
	}
	if firstState.closeCalls != 1 || !first.closed {
		t.Fatalf("later module resource cleanup: Close calls=%d Environment closed=%v, want 1/true", firstState.closeCalls, first.closed)
	}
	if earlier.staticLocals["registered-during-later-module-close"] != late {
		t.Fatal("cross-module Static Environment was lost after its module snapshot had been processed")
	}
	if late.closed || lateState.closeCalls != 0 {
		t.Fatalf("late Static was cleaned in registration pass: closed=%v Close calls=%d", late.closed, lateState.closeCalls)
	}

	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("retry reset-all: %v", err)
	}
	if len(earlier.staticLocals) != 0 || len(later.staticLocals) != 0 {
		t.Fatalf("module Static registries after retry: earlier=%d later=%d, want 0/0", len(earlier.staticLocals), len(later.staticLocals))
	}
	if lateState.closeCalls != 1 || !late.closed {
		t.Fatalf("late cross-module resource cleanup: Close calls=%d Environment closed=%v, want 1/true", lateState.closeCalls, late.closed)
	}
	if firstState.closeCalls != 1 {
		t.Fatalf("initial resource was released more than once: %d", firstState.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/module_static_shared_failure_diagnostic_test.go
func TestSharedStaticCleanupFailureIsReportedOnceAcrossAliases(t *testing.T) {
	tests := []struct {
		name  string
		reset func(*EvaluationContext) error
	}{
		{
			name: "single module reset",
			reset: func(ctx *EvaluationContext) error {
				return ctx.ResetModuleStaticLocals("A")
			},
		},
		{
			name: "all modules reset",
			reset: func(ctx *EvaluationContext) error {
				return ctx.ResetAllModuleStaticLocals()
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			state := &failOnceStaticCloseState{}
			shared := NewEnvironment()
			if err := shared.Declare("resource", runtime.ObjectValue(&failOnceStaticCloseObject{state: state}), false); err != nil {
				t.Fatal(err)
			}

			first := &moduleRuntime{
				module: &ast.Module{Name: "A"},
				staticLocals: map[string]*Environment{
					"first": shared,
					"second": shared,
				},
			}
			second := &moduleRuntime{
				module: &ast.Module{Name: "B"},
				staticLocals: map[string]*Environment{"cross-module-alias": shared},
			}
			ctx.modules["a"] = first
			ctx.modules["b"] = second
			procedure := &ast.ProcedureDeclaration{Name: "SharedStatic"}
			ctx.staticLocals[procedure] = shared

			err := test.reset(ctx)
			if err == nil {
				t.Fatal("first reset should report the injected shared Environment failure")
			}
			const failure = "injected one-time Static close failure"
			if got := strings.Count(err.Error(), failure); got != 1 {
				t.Fatalf("shared cleanup failure appears %d times in diagnostics, want exactly once: %v", got, err)
			}
			if state.closeCalls != 1 {
				t.Fatalf("shared Environment close calls = %d, want 1", state.closeCalls)
			}
			if first.staticLocals["first"] != shared ||
				first.staticLocals["second"] != shared ||
				second.staticLocals["cross-module-alias"] != shared ||
				ctx.staticLocals[procedure] != shared {
				t.Fatal("failed shared Environment lost one or more aliases")
			}

			if err := test.reset(ctx); err != nil {
				t.Fatalf("retry shared Static cleanup: %v", err)
			}
			if state.closeCalls != 2 {
				t.Fatalf("shared Environment close calls after retry = %d, want 2", state.closeCalls)
			}
			if len(first.staticLocals) != 0 || len(second.staticLocals) != 0 {
				t.Fatalf("module aliases remain after retry: first=%d second=%d", len(first.staticLocals), len(second.staticLocals))
			}
			if _, exists := ctx.staticLocals[procedure]; exists {
				t.Fatal("context-level Static alias remains after retry")
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
		})
	}
}
