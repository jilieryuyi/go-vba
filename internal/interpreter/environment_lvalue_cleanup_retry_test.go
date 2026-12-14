package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type lvalueCleanupRetryState struct {
	failNext int
	clones   int
	releases int
	label    string
	attempts *[]string
	onClose  func()
}

type lvalueCleanupRetryObject struct {
	state  *lvalueCleanupRetryState
	closed bool
}

func (*lvalueCleanupRetryObject) VBATypeName() string { return "ILValueCleanupRetry" }

func (o *lvalueCleanupRetryObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.clones++
	return &lvalueCleanupRetryObject{state: o.state}, nil
}

func (o *lvalueCleanupRetryObject) Close() error {
	if o.closed {
		return nil
	}
	if o.state.attempts != nil {
		*o.state.attempts = append(*o.state.attempts, o.state.label)
	}
	if o.state.onClose != nil {
		callback := o.state.onClose
		o.state.onClose = nil
		callback()
	}
	if o.state.failNext > 0 {
		o.state.failNext--
		return errors.New("transient indexed l-value Release failure")
	}
	o.closed = true
	o.state.releases++
	return nil
}

// ownedLValueCleanupValue acquires an owned object-reference graph for a
// fixture that a test attaches to an Environment directly. Environment.Close
// only releases references the retained snapshot actually owns, so a bare
// ObjectValue would never reach the Release path these tests verify.
func ownedLValueCleanupValue(t *testing.T, object runtime.Object) runtime.Variant {
	t.Helper()
	value, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(object))
	if err != nil {
		t.Fatalf("acquire owned object reference: %v", err)
	}
	return value
}

// acquireOwnedObjectReference is ownedLValueCleanupValue for fixtures that
// cannot report a *testing.T (callbacks and rollback leases).
func acquireOwnedObjectReference(object runtime.Object) (runtime.Variant, error) {
	return runtime.CloneOwnedObjectReferences(runtime.ObjectValue(object))
}

// Environment.Close must continue releasing earlier snapshots after a later
// snapshot fails, and retain only the failed snapshot for a subsequent retry.
// Reusing the source slice as the pending buffer while iterating backwards
// would overwrite an unvisited entry and retry the failed object immediately.
func TestEnvironmentCloseDoesNotOverwriteUnvisitedLValueSnapshots(t *testing.T) {
	firstState := &lvalueCleanupRetryState{}
	secondState := &lvalueCleanupRetryState{failNext: 1}
	owner := NewEnvironment()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.Variables = owner

	_, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&lvalueCleanupRetryObject{state: firstState}),
		runtime.ObjectValue(&lvalueCleanupRetryObject{state: secondState}),
	})
	if err != nil {
		t.Fatalf("retain l-value snapshots: %v", err)
	}
	if firstState.clones != 1 || secondState.clones != 1 {
		t.Fatalf("snapshot clone counts = (%d, %d), want (1, 1)", firstState.clones, secondState.clones)
	}

	if err := owner.Close(); err == nil {
		t.Fatal("first Close should report the second snapshot's transient Release failure")
	}
	if firstState.releases != 1 {
		t.Fatalf("first snapshot Releases after initial Close = %d, want 1", firstState.releases)
	}
	if secondState.releases != 0 {
		t.Fatalf("second snapshot Releases after initial Close = %d, want 0 because its first Release failed", secondState.releases)
	}
	if len(owner.lvalueCleanup) != 1 {
		t.Fatalf("pending l-value snapshots after initial Close = %d, want only the failed snapshot", len(owner.lvalueCleanup))
	}
	if owner.cleanupDependencies == nil || owner.cleanupDependencies.PendingFor("environment:lvalue-snapshot") != 1 {
		t.Fatalf("pending snapshot cleanup tokens after initial Close = %d, want 1", owner.cleanupDependencies.PendingFor("environment:lvalue-snapshot"))
	}
	if len(owner.lvalueCleanup) != 1 || owner.lvalueCleanup[0].token == nil {
		t.Fatalf("retained snapshot records = %d, want one stable token", len(owner.lvalueCleanup))
	}
	failedTokenID := owner.lvalueCleanup[0].token.ID()

	if err := owner.Close(); err != nil {
		t.Fatalf("second Close should retry the failed snapshot: %v", err)
	}
	if firstState.releases != 1 {
		t.Fatalf("first snapshot Releases after retry = %d, want 1 (no duplicate cleanup)", firstState.releases)
	}
	if secondState.releases != 1 {
		t.Fatalf("second snapshot Releases after retry = %d, want 1", secondState.releases)
	}
	if len(owner.lvalueCleanup) != 0 {
		t.Fatalf("pending l-value snapshots after successful retry = %d, want 0", len(owner.lvalueCleanup))
	}
	if owner.cleanupDependencies.PendingFor("environment:lvalue-snapshot") != 0 {
		t.Fatalf("pending snapshot cleanup tokens after successful retry = %d, want 0", owner.cleanupDependencies.PendingFor("environment:lvalue-snapshot"))
	}
	if len(owner.lvalueCleanup) != 0 {
		t.Fatalf("retained snapshot records after successful retry = %d, want 0 (failed token %d)", len(owner.lvalueCleanup), failedTokenID)
	}
}


// Failed snapshots must retain their relative acquisition order. Since Close
// always releases in reverse acquisition order, a later retry must preserve
// that same reverse order rather than reversing the failed subset twice.
func TestEnvironmentClosePreservesReverseOrderAcrossMultipleLValueRetries(t *testing.T) {
	var attempts []string
	first := &lvalueCleanupRetryState{label: "first", attempts: &attempts}
	second := &lvalueCleanupRetryState{label: "second", attempts: &attempts, failNext: 1}
	third := &lvalueCleanupRetryState{label: "third", attempts: &attempts, failNext: 1}

	owner := NewEnvironment()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.Variables = owner
	_, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&lvalueCleanupRetryObject{state: first}),
		runtime.ObjectValue(&lvalueCleanupRetryObject{state: second}),
		runtime.ObjectValue(&lvalueCleanupRetryObject{state: third}),
	})
	if err != nil {
		t.Fatalf("retain l-value snapshots: %v", err)
	}

	if err := owner.Close(); err == nil {
		t.Fatal("first Close should report transient failures")
	}
	wantFirst := []string{"third", "second", "first"}
	if !equalLValueCleanupAttempts(attempts, wantFirst) {
		t.Fatalf("first Close release attempts = %v, want %v", attempts, wantFirst)
	}
	if len(owner.lvalueCleanup) != 2 {
		t.Fatalf("pending snapshots after first Close = %d, want 2", len(owner.lvalueCleanup))
	}

	attempts = nil
	if err := owner.Close(); err != nil {
		t.Fatalf("second Close should release retained snapshots: %v", err)
	}
	wantRetry := []string{"third", "second"}
	if !equalLValueCleanupAttempts(attempts, wantRetry) {
		t.Fatalf("retry release attempts = %v, want %v", attempts, wantRetry)
	}
	if len(owner.lvalueCleanup) != 0 {
		t.Fatalf("pending snapshots after retry = %d, want 0", len(owner.lvalueCleanup))
	}
	if first.releases != 1 || second.releases != 1 || third.releases != 1 {
		t.Fatalf("successful Release counts = first:%d second:%d third:%d, want 1 each", first.releases, second.releases, third.releases)
	}
}

func equalLValueCleanupAttempts(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestEnvironmentRetainsLValueCleanupTokenAtAcquisition(t *testing.T) {
	state := &lvalueCleanupRetryState{failNext: 1}
	owner := NewEnvironment()
	value := ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: state})
	if err := owner.retainLValueSnapshot(value); err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	if owner.cleanupDependencies == nil || owner.cleanupDependencies.PendingFor("environment:lvalue-snapshot") != 1 {
		t.Fatal("snapshot dependency must be registered when the snapshot is acquired")
	}
	if len(owner.lvalueCleanup) != 1 || owner.lvalueCleanup[0].token == nil {
		t.Fatal("snapshot must be paired with its cleanup token at acquisition")
	}
	token := owner.lvalueCleanup[0].token
	id := token.ID()
	if err := owner.Close(); err == nil {
		t.Fatal("first Close should retain the transiently failing snapshot")
	}
	if len(owner.lvalueCleanup) != 1 || owner.lvalueCleanup[0].token != token || token.ID() != id {
		t.Fatal("failed snapshot retry must retain the exact token")
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if owner.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup dependencies = %d, want 0", owner.cleanupDependencies.Pending())
	}
}

func TestEvaluationContextSharesEnvironmentLValueCleanupRegistry(t *testing.T) {
	state := &lvalueCleanupRetryState{failNext: 1}
	owner := NewEnvironment()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.Variables = owner

	_, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&lvalueCleanupRetryObject{state: state}),
	})
	if err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	if ctx.cleanupDependencies == nil || owner.cleanupDependencies != ctx.cleanupDependencies {
		t.Fatal("Environment and EvaluationContext must share one cleanup dependency registry")
	}
	if ctx.cleanupDependencies.PendingFor("environment:lvalue-snapshot") != 1 {
		t.Fatalf("context-visible Environment snapshot obligations = %d, want 1", ctx.cleanupDependencies.PendingFor("environment:lvalue-snapshot"))
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("first context Close should retain the transiently failing Environment snapshot")
	}
	if ctx.closed {
		t.Fatal("context must remain retryable while its Environment snapshot is pending")
	}
	if ctx.cleanupDependencies.PendingFor("environment:lvalue-snapshot") != 1 {
		t.Fatalf("pending Environment snapshot obligations after failed Close = %d, want 1", ctx.cleanupDependencies.PendingFor("environment:lvalue-snapshot"))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry context Close: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context should close after the retained snapshot is released")
	}
	if ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("context cleanup dependencies after successful Close = %d, want 0", ctx.cleanupDependencies.Pending())
	}
}

func TestEnvironmentLValueSnapshotBatchRegistrationIsAtomic(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	registry.nextID = ^uint64(0) - 1
	owner := NewEnvironment()

	err := owner.retainLValueSnapshots([]runtime.Variant{
		runtime.String("first"),
		runtime.String("second"),
	}, registry)
	if err == nil {
		t.Fatal("batch registration should fail when the dependency ID space is exhausted")
	}
	if len(owner.lvalueCleanup) != 0 {
		t.Fatalf("partially attached snapshot batch: records=%d, want 0", len(owner.lvalueCleanup))
	}
	if registry.Pending() != 0 {
		t.Fatalf("registered dependencies after atomic rollback = %d, want 0", registry.Pending())
	}
}

func TestEnvironmentCloseCompletesOrphanedLValueCleanupTokens(t *testing.T) {
	owner := NewEnvironment()
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("environment:lvalue-snapshot")
	if err != nil {
		t.Fatalf("register orphan token: %v", err)
	}
	owner.cleanupDependencies = registry
	owner.lvalueCleanup = append(owner.lvalueCleanup, environmentLValueCleanup{token: token})

	if err := owner.Close(); err == nil {
		t.Fatal("Close should report the inconsistent orphan-token queue")
	}
	if registry.Pending() != 0 {
		t.Fatalf("orphan cleanup dependencies after Close = %d, want 0", registry.Pending())
	}
	if token.Owner() != "" {
		t.Fatalf("orphan token owner after Close = %q, want completed", token.Owner())
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("retry Close after orphan token was discharged: %v", err)
	}
}

func TestEnvironmentCloseDoesNotRegisterMissingLValueTokensDuringTeardown(t *testing.T) {
	owner := NewEnvironment()
	state := &lvalueCleanupRetryState{}
	owner.lvalueCleanup = append(owner.lvalueCleanup,
		environmentLValueCleanup{value: ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: state}), hasValue: true})
	registry := NewCleanupDependencyRegistry()
	owner.cleanupDependencies = registry

	if err := owner.Close(); err == nil {
		t.Fatal("Close should report a snapshot that was attached without an acquisition-time token")
	}
	if state.releases != 1 {
		t.Fatalf("snapshot Release count = %d, want 1 despite missing token", state.releases)
	}
	if registry.Pending() != 0 {
		t.Fatalf("teardown manufactured cleanup dependencies: pending=%d, want 0", registry.Pending())
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("retry Close after invariant was reported: %v", err)
	}
}

func TestEvaluationContextRetriesEnvironmentLValueSnapshotAfterDirectCloseFailure(t *testing.T) {
	state := &lvalueCleanupRetryState{failNext: 1}
	owner := NewEnvironment()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.Variables = owner
	_, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&lvalueCleanupRetryObject{state: state}),
	})
	if err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	token := owner.lvalueCleanup[0].token
	if err := owner.Close(); err == nil {
		t.Fatal("direct Environment.Close should retain the transiently failing snapshot")
	}
	if token.Owner() != "environment:lvalue-snapshot" {
		t.Fatalf("token owner after failed direct Close = %q, want environment:lvalue-snapshot", token.Owner())
	}
	if ctx.cleanupDependencies.PendingFor("environment:lvalue-snapshot") != 1 {
		t.Fatal("failed Environment cleanup must remain visible to its owning context")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("EvaluationContext.Close should retry the Environment snapshot: %v", err)
	}
	if !ctx.closed || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("context teardown incomplete: closed=%v pending=%d", ctx.closed, ctx.cleanupDependencies.Pending())
	}
	if state.releases != 1 {
		t.Fatalf("snapshot successful Release count = %d, want 1", state.releases)
	}
}

type lvalueCleanupPanicState struct {
	panics int
}

type lvalueCleanupPanicObject struct {
	state *lvalueCleanupPanicState
}

func (*lvalueCleanupPanicObject) VBATypeName() string { return "ILValueCleanupPanic" }

func (o *lvalueCleanupPanicObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &lvalueCleanupPanicObject{state: o.state}, nil
}

func (o *lvalueCleanupPanicObject) Close() error {
	if o.state.panics > 0 {
		o.state.panics--
		panic("transient indexed l-value Release panic")
	}
	return nil
}

func TestEnvironmentCloseRetainsPairedTokenAfterReleasePanic(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.retainLValueSnapshot(ownedLValueCleanupValue(t, &lvalueCleanupPanicObject{state: &lvalueCleanupPanicState{panics: 1}})); err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	token := owner.lvalueCleanup[0].token

	if err := owner.Close(); err == nil {
		t.Fatal("first Close should report the recovered Release panic")
	}
	if len(owner.lvalueCleanup) != 1 || owner.lvalueCleanup[0].token != token {
		t.Fatal("Release panic must preserve the exact paired cleanup record")
	}
	if token.Owner() != "environment:lvalue-snapshot" {
		t.Fatalf("token owner after panic = %q, want environment:lvalue-snapshot", token.Owner())
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("retry Close after Release panic: %v", err)
	}
	if owner.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending dependencies after retry = %d, want 0", owner.cleanupDependencies.Pending())
	}
}

type lvalueCleanupReentrantCloseState struct {
	owner        *Environment
	reentrantErr error
}

type lvalueCleanupReentrantCloseObject struct {
	state  *lvalueCleanupReentrantCloseState
	closed bool
}

func (*lvalueCleanupReentrantCloseObject) VBATypeName() string { return "ILValueCleanupReentrantClose" }

func (o *lvalueCleanupReentrantCloseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &lvalueCleanupReentrantCloseObject{state: o.state}, nil
}

func (o *lvalueCleanupReentrantCloseObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.reentrantErr = o.state.owner.Close()
	o.closed = true
	return nil
}

func TestEnvironmentCloseRejectsReentrantCloseFromLValueRelease(t *testing.T) {
	owner := NewEnvironment()
	state := &lvalueCleanupReentrantCloseState{owner: owner}
	if err := owner.retainLValueSnapshot(ownedLValueCleanupValue(t, &lvalueCleanupReentrantCloseObject{state: state})); err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("outer Close should finish after callback's reentrant Close is rejected: %v", err)
	}
	if !errors.Is(state.reentrantErr, ErrEnvironmentClosing) {
		t.Fatalf("reentrant Close error = %v, want ErrEnvironmentClosing", state.reentrantErr)
	}
	if owner.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending dependencies after outer Close = %d, want 0", owner.cleanupDependencies.Pending())
	}
}

func TestEvaluationContextDoesNotFinishWithEnvironmentLValueDependencyPending(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerEnvironmentLValue)
	if err != nil {
		t.Fatalf("register environment l-value dependency: %v", err)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("Close must not mark the context closed while an Environment l-value dependency remains")
	}
	if ctx.closed {
		t.Fatal("context was marked closed with an outstanding Environment l-value dependency")
	}
	if token.Owner() != cleanupOwnerEnvironmentLValue {
		t.Fatalf("pending token owner = %q, want %q", token.Owner(), cleanupOwnerEnvironmentLValue)
	}

	token.Complete()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after completing the outstanding dependency: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context should close after all Environment l-value dependencies complete")
	}
}

// An Environment l-value snapshot is owned by the Environment that retained
// it, but its dependency is registered in the context-wide registry. Keep the
// Environment graph alive while any such token remains, including defensive
// cases where the token is temporarily detached from the Environment queue.
func TestEvaluationContextRetainsEnvironmentWhileLValueDependencyIsPending(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	if root == nil || root.closed {
		t.Fatal("new context must own an open root Environment")
	}
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerEnvironmentLValue)
	if err != nil {
		t.Fatalf("register Environment l-value dependency: %v", err)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("Close must report the outstanding Environment l-value dependency")
	}
	if ctx.closed {
		t.Fatal("context must remain retryable while Environment l-value cleanup is pending")
	}
	if root.closed || ctx.rootVariables != root {
		t.Fatal("root Environment was released while its l-value dependency remained pending")
	}

	token.Complete()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after completing the Environment l-value dependency: %v", err)
	}
	if !ctx.closed || ctx.rootVariables != nil {
		t.Fatal("context should finish teardown after the dependency is completed")
	}
}

// Pending indexed l-value snapshots can retain references into a nested
// activation. Context teardown must therefore preserve both that activation
// and every lexical parent until the context-wide dependency is discharged.
func TestEvaluationContextRetainsNestedEnvironmentChainWhileLValueDependencyIsPending(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	child := NewChildEnvironment(root)
	ctx.Variables = child

	if root == nil || child.parent != root {
		t.Fatal("test requires a child Environment linked to the context root")
	}
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerEnvironmentLValue)
	if err != nil {
		t.Fatalf("register Environment l-value dependency: %v", err)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("Close must report the outstanding nested Environment l-value dependency")
	}
	if ctx.closed {
		t.Fatal("context must remain retryable while nested l-value cleanup is pending")
	}
	if child.closed || root.closed {
		t.Fatalf("nested Environment chain was released prematurely: child.closed=%v root.closed=%v", child.closed, root.closed)
	}
	if ctx.Variables != child || ctx.rootVariables != root {
		t.Fatal("context detached a nested Environment or its lexical parent while cleanup was pending")
	}

	token.Complete()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after completing nested Environment dependency: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context should finish teardown after nested Environment dependency completes")
	}
}

// Module variables and both module-owned and context-owned procedure Static
// scopes are dependent Environments. A pending indexed l-value cleanup token
// must keep the entire graph attached until the context can retry teardown.
func TestEvaluationContextRetainsModuleAndStaticEnvironmentsWhileLValueDependencyIsPending(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	moduleStatic := NewChildEnvironment(moduleVariables)
	contextStatic := NewChildEnvironment(root)
	procedure := &ast.ProcedureDeclaration{Name: "StaticProcedure"}
	module := &moduleRuntime{
		module:       &ast.Module{Name: "LifecycleModule"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"staticprocedure": moduleStatic},
	}
	ctx.modules["lifecyclemodule"] = module
	ctx.staticLocals[procedure] = contextStatic

	token, err := ctx.cleanupDependencies.Register(cleanupOwnerEnvironmentLValue)
	if err != nil {
		t.Fatalf("register Environment l-value dependency: %v", err)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("Close must report the outstanding Environment l-value dependency")
	}
	if ctx.closed {
		t.Fatal("context must remain retryable while module/static l-value dependencies are pending")
	}
	for name, environment := range map[string]*Environment{
		"root": root, "module variables": moduleVariables,
		"module Static": moduleStatic, "context Static": contextStatic,
	} {
		if environment == nil || environment.closed {
			t.Errorf("%s Environment was released while l-value cleanup remained pending", name)
		}
	}
	if ctx.rootVariables != root || ctx.modules["lifecyclemodule"] != module ||
		module.variables != moduleVariables || module.staticLocals["staticprocedure"] != moduleStatic ||
		ctx.staticLocals[procedure] != contextStatic {
		t.Fatal("context detached module or Static Environment ownership while cleanup was pending")
	}

	token.Complete()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after completing module/static Environment dependency: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context should finish teardown after module/static dependency completes")
	}
	for name, environment := range map[string]*Environment{
		"root": root, "module variables": moduleVariables,
		"module Static": moduleStatic, "context Static": contextStatic,
	} {
		if !environment.closed {
			t.Errorf("%s Environment remains open after successful context teardown", name)
		}
	}
}

// A Release callback may transfer a new indexed-l-value snapshot while the
// current detached batch is being drained. The new entry must remain in the
// live queue, retain its acquisition-time token, and be retried by a later
// Close rather than being overwritten by the old batch.
func TestEnvironmentCloseRetainsCallbackEnqueuedLValueSnapshot(t *testing.T) {
	owner := NewEnvironment()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.Variables = owner

	lateState := &lvalueCleanupRetryState{}
	firstState := &lvalueCleanupRetryState{}
	firstState.onClose = func() {
		if err := owner.retainLValueSnapshotFromCleanup(
			ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: lateState}),
			ctx.cleanupDependencies,
		); err != nil {
			t.Errorf("enqueue l-value snapshot from Release callback: %v", err)
		}
	}
	if err := owner.retainLValueSnapshots([]runtime.Variant{
		ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: firstState}),
	}, ctx.cleanupDependencies); err != nil {
		t.Fatalf("retain initial l-value snapshot: %v", err)
	}

	if err := owner.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first Close should report callback-enqueued cleanup as pending, got %v", err)
	}
	if firstState.releases != 1 {
		t.Fatalf("initial snapshot Releases = %d, want 1", firstState.releases)
	}
	if lateState.releases != 0 {
		t.Fatalf("callback-enqueued snapshot Releases during first Close = %d, want 0", lateState.releases)
	}
	if len(owner.lvalueCleanup) != 1 {
		t.Fatalf("live l-value queue after callback registration = %d, want 1", len(owner.lvalueCleanup))
	}
	if owner.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentLValue) != 1 {
		t.Fatalf("pending Environment l-value tokens = %d, want 1", owner.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentLValue))
	}

	if err := owner.Close(); err != nil {
		t.Fatalf("second Close should drain callback-enqueued snapshot: %v", err)
	}
	if lateState.releases != 1 {
		t.Fatalf("callback-enqueued snapshot Releases after retry = %d, want 1", lateState.releases)
	}
	if len(owner.lvalueCleanup) != 0 || owner.cleanupDependencies.Pending() != 0 {
		t.Fatalf("cleanup queue/tokens remain after retry: queue=%d pending=%d", len(owner.lvalueCleanup), owner.cleanupDependencies.Pending())
	}
}

// EvaluationContext must observe callback-enqueued Environment work as a
// failed Environment close, retaining the root pointer and its dependency
// token until a later context-level retry drains the new snapshot.
func TestEvaluationContextRetainsRootAfterCallbackEnqueuesEnvironmentLValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	lateState := &lvalueCleanupRetryState{}
	firstState := &lvalueCleanupRetryState{}
	firstState.onClose = func() {
		if err := root.retainLValueSnapshotFromCleanup(
			ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: lateState}),
			ctx.cleanupDependencies,
		); err != nil {
			t.Errorf("enqueue root l-value snapshot from Release callback: %v", err)
		}
	}
	if err := root.retainLValueSnapshots([]runtime.Variant{
		ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: firstState}),
	}, ctx.cleanupDependencies); err != nil {
		t.Fatalf("retain initial root l-value snapshot: %v", err)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first context Close must report callback-enqueued root cleanup")
	}
	if ctx.closed || ctx.rootVariables != root {
		t.Fatal("context detached the root Environment with pending callback cleanup")
	}
	// The root publishes expiry (closed) when Close takes its lifecycle lock;
	// the retryable state is an unpublished completion.
	if root.closeComplete.Load() {
		t.Fatal("root Environment completed while callback-enqueued cleanup was pending")
	}
	if lateState.releases != 0 || root.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentLValue) != 1 {
		t.Fatalf("callback snapshot state: releases=%d pending=%d, want 0 and 1",
			lateState.releases, root.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentLValue))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close should finish root cleanup: %v", err)
	}
	if !ctx.closed || ctx.rootVariables != nil || lateState.releases != 1 {
		t.Fatalf("context retry result: closed=%v root=%p late releases=%d",
			ctx.closed, ctx.rootVariables, lateState.releases)
	}
}

// A variable's detached object-cleanup batch can receive new obligations from
// a Release callback. Environment.Close must surface that work even when the
// batch it detached completed without error, so EvaluationContext retains the
// variable Environment and its parent until a later retry.
func TestEvaluationContextRetainsEnvironmentForCallbackEnqueuedVariableCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	owner := NewChildEnvironment(root)
	ctx.Variables = owner

	lateState := &lvalueCleanupRetryState{}
	firstState := &lvalueCleanupRetryState{}
	cell := &variable{name: "CallbackCleanup", ownerEnvironment: owner}
	firstState.onClose = func() {
		cell.pendingObjectCleanup = append(cell.pendingObjectCleanup,
			ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: lateState}))
	}
	cell.pendingObjectCleanup = append(cell.pendingObjectCleanup,
		ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: firstState}))
	owner.values["callbackcleanup"] = cell
	owner.order = append(owner.order, cell)

	if err := ctx.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first context Close should report callback-enqueued variable cleanup, got %v", err)
	}
	if ctx.closed || ctx.Variables != owner || ctx.rootVariables != root {
		t.Fatalf("context detached an Environment with callback-enqueued variable cleanup: closed=%v variables=%p root=%p",
			ctx.closed, ctx.Variables, ctx.rootVariables)
	}
	// The owning scope publishes expiry (closed) when Close takes its lifecycle
	// lock; the retryable state is an unpublished completion plus an open parent.
	if owner.closeComplete.Load() || root.closed {
		t.Fatalf("an Environment completed while callback-enqueued variable cleanup was pending: owner=%v root=%v",
			owner.closeComplete.Load(), root.closed)
	}
	if firstState.releases != 1 || lateState.releases != 0 || len(cell.pendingObjectCleanup) != 1 {
		t.Fatalf("first close cleanup state: first=%d late=%d pending=%d, want 1, 0, 1",
			firstState.releases, lateState.releases, len(cell.pendingObjectCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close should drain variable cleanup: %v", err)
	}
	if !ctx.closed || lateState.releases != 1 || len(cell.pendingObjectCleanup) != 0 {
		t.Fatalf("retry state: closed=%v late releases=%d pending=%d, want true, 1, 0",
			ctx.closed, lateState.releases, len(cell.pendingObjectCleanup))
	}
}


// A snapshot owned by a nested Static Environment must keep both its module
// Environment and project root alive until the exact snapshot token is
// discharged by a later Context.Close retry.
func TestEvaluationContextRetainsNestedStaticAncestorsForLValueSnapshot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	state := &lvalueCleanupRetryState{failNext: 1}
	if err := staticEnvironment.retainLValueSnapshots([]runtime.Variant{
		ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: state}),
	}, ctx.cleanupDependencies); err != nil {
		t.Fatalf("retain Static l-value snapshot: %v", err)
	}

	module := &ast.Module{Name: "NestedLValueDependency"}
	ctx.modules["nested-lvalue-dependency"] = &moduleRuntime{
		module: module,
		variables: moduleVariables,
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should retain the failed Static l-value snapshot")
	}
	if state.releases != 0 {
		t.Fatalf("snapshot successful releases after first Close=%d, want 0", state.releases)
	}
	if ctx.closed || ctx.rootVariables != root || root.closed {
		t.Fatal("project root was closed while a nested Static l-value snapshot remained pending")
	}
	if ctx.modules["nested-lvalue-dependency"] == nil ||
		ctx.modules["nested-lvalue-dependency"].variables != moduleVariables ||
		moduleVariables.closed {
		t.Fatal("module Environment was detached or closed while its Static child retained an l-value snapshot")
	}
	// Environment.Close publishes scope expiry (closed) as soon as it takes the
	// lifecycle lock, before any Release callback runs. The retryable state after
	// a failed snapshot Release is therefore an unpublished completion, not an
	// open scope.
	if ctx.modules["nested-lvalue-dependency"].staticLocals["worker"] != staticEnvironment ||
		staticEnvironment.closeComplete.Load() {
		t.Fatal("Static Environment was detached or marked complete after its snapshot Release failed")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentLValue); got != 1 {
		t.Fatalf("pending nested Environment l-value tokens=%d, want 1", got)
	}
	staticToken := staticEnvironment.contextCleanupToken
	if staticToken == nil || staticToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("failed Static Environment token=%v, want retry owner %q", staticToken, cleanupOwnerEnvironmentRetry)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 1 {
		t.Fatalf("pending Environment retry tokens=%d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should release nested snapshot and ancestors: %v", err)
	}
	if state.releases != 1 || !ctx.closed || ctx.rootVariables != nil {
		t.Fatalf("final retry state: releases=%d closed=%v root=%p, want 1/true/nil",
			state.releases, ctx.closed, ctx.rootVariables)
	}
	if ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("cleanup dependencies after successful retry=%d, want 0", ctx.cleanupDependencies.Pending())
	}
	if staticEnvironment.contextCleanupToken != nil {
		t.Fatal("successfully closed Static Environment retained its lifecycle token")
	}
}
