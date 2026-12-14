package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
