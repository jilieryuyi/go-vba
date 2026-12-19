package interpreter

import (
	"errors"
	"fmt"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"sync"
	"testing"
)

// Source: internal/interpreter/environment_concurrent_clone_cleanup_close_test.go
func TestEnvironmentCloseRejectsConcurrentCloseWhileCloneRollbackIsInFlight(t *testing.T) {
	env := NewEnvironment()
	lease := &environmentInFlightCloneLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	_, cloneErr := runtime.CloneOwnedObjectReferences(
		runtime.ObjectValue(&environmentInFlightCloneOwner{lease: lease}),
	)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("pending cleanup handle unavailable: %v", cloneErr)
	}
	env.retainPendingCloneCleanup(cloneErr)

	firstClose := make(chan error, 1)
	go func() { firstClose <- env.Close() }()
	<-lease.entered

	// The first Close owns the detached retry batch and is currently inside a
	// Host Release callback. A second Close must fail admission immediately;
	// it must not inspect or retry the detached handle concurrently.
	if err := env.Close(); !errors.Is(err, ErrEnvironmentClosing) {
		t.Fatalf("concurrent Environment.Close = %v, want ErrEnvironmentClosing", err)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while first Close is blocked = %d, want 2", got)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("detached clone cleanup unexpectedly returned to live queue: %d", got)
	}

	close(lease.release)
	if err := <-firstClose; err != nil {
		t.Fatalf("first Environment.Close: %v", err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Environment.Close after completion: %v", err)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("final Release calls = %d, want exactly 2", got)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("final clone cleanup queue = %d, want 0", got)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close")
	}
}

// Source: internal/interpreter/environment_inflight_clone_cleanup_close_test.go
type environmentInFlightCloneLease struct {
	mu      sync.Mutex
	calls   int
	entered chan struct{}
	release chan struct{}
}

func (lease *environmentInFlightCloneLease) Close() error {
	lease.mu.Lock()
	lease.calls++
	call := lease.calls
	lease.mu.Unlock()

	switch call {
	case 1:
		return errors.New("initial rollback release failure")
	case 2:
		close(lease.entered)
		<-lease.release
		return nil
	default:
		return fmt.Errorf("unexpected extra Release attempt %d", call)
	}
}

type environmentInFlightCloneOwner struct {
	lease *environmentInFlightCloneLease
}

func (owner *environmentInFlightCloneOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected retain failure")
}

func (lease *environmentInFlightCloneLease) callCount() int {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	return lease.calls
}

func TestEnvironmentClosePreservesCloneCleanupRetainedDuringExternalRetry(t *testing.T) {
	env := NewEnvironment()
	lease := &environmentInFlightCloneLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	_, cloneErr := runtime.CloneOwnedObjectReferences(
		runtime.ObjectValue(&environmentInFlightCloneOwner{lease: lease}),
	)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("pending cleanup handle unavailable: %v", cloneErr)
	}
	if got := lease.callCount(); got != 1 {
		t.Fatalf("initial rollback Release calls = %d, want 1", got)
	}

	// An independent owner starts retrying the same handle. Environment must
	// retain the obligation while that retry is in flight.
	retryDone := make(chan error, 1)
	go func() { retryDone <- pending.Retry() }()
	<-lease.entered

	env.retainPendingCloneCleanup(cloneErr)
	if got := env.pendingCloneCleanupCount(); got != 1 {
		t.Fatalf("queued clone cleanup handles = %d, want 1", got)
	}

	closeErr := env.Close()
	if !errors.Is(closeErr, runtime.ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("first Environment.Close error = %v, want ErrObjectReferenceReleaseInProgress", closeErr)
	}
	if got := env.pendingCloneCleanupCount(); got != 1 {
		t.Fatalf("queue after in-flight retry rejection = %d, want 1", got)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while external retry is blocked = %d, want 2", got)
	}

	close(lease.release)
	if err := <-retryDone; err != nil {
		t.Fatalf("external retry: %v", err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("second Environment.Close should drain completed handoff: %v", err)
	}
	if got := lease.callCount(); got != 2 || env.pendingCloneCleanupCount() != 0 {
		t.Fatalf("final state: Release calls=%d queued=%d, want 2/0",
			got, env.pendingCloneCleanupCount())
	}
}


func TestExternalCloneRetryCannotStealEnvironmentInFlightRetry(t *testing.T) {
	env := NewEnvironment()
	lease := &environmentInFlightCloneLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	_, cloneErr := runtime.CloneOwnedObjectReferences(
		runtime.ObjectValue(&environmentInFlightCloneOwner{lease: lease}),
	)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("pending cleanup handle unavailable: %v", cloneErr)
	}
	env.retainPendingCloneCleanup(cloneErr)

	// Environment wins the retry gate after its status preflight and enters
	// the Host Release callback. A concurrent secondary owner must not run
	// the same callback or steal the Environment's retry obligation.
	closeDone := make(chan error, 1)
	go func() { closeDone <- env.Close() }()
	<-lease.entered

	if err := pending.Retry(); !errors.Is(err, runtime.ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("secondary Retry during Environment cleanup = %v, want ErrObjectReferenceReleaseInProgress", err)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while Environment retry is in flight = %d, want 2", got)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("detached Environment batch unexpectedly reappeared before callback completion: queue=%d", got)
	}

	close(lease.release)
	if err := <-closeDone; err != nil {
		t.Fatalf("Environment.Close after owning retry completes: %v", err)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent Retry after Environment completion: %v", err)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("final Release calls = %d, want exactly 2", got)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("final Environment rollback queue = %d, want 0", got)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close after owning the retry")
	}
}

// Source: internal/interpreter/environment_lvalue_cleanup_retry_test.go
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

// Source: internal/interpreter/environment_pending_clone_cleanup_test.go
var (
	errPartialCloneForEnvironment = errors.New("partial clone failed")
	errPartialCloneRelease        = errors.New("partial clone Release failed")
)

type partialCloneCleanupState struct {
	attempts      int
	cloneAttempts int
	failures      int
	context       *EvaluationContext
}

type partialCloneCleanupObject struct {
	state *partialCloneCleanupState
}

func (o *partialCloneCleanupObject) Close() error {
	o.state.attempts++
	failures := o.state.failures
	if failures == 0 {
		failures = 1
	}
	if o.state.attempts <= failures {
		return errPartialCloneRelease
	}
	if o.state.attempts == failures+1 && o.state.context != nil {
		o.state.context.retainPendingHostLeaseCleanup(func() error { return nil })
	}
	return nil
}

type partialCloneCleanupSource struct {
	partial runtime.Object
}

func (o *partialCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return o.partial, errPartialCloneForEnvironment
}

func newPartialCloneCleanupSource() (*partialCloneCleanupState, runtime.Variant) {
	state := &partialCloneCleanupState{}
	return state, runtime.ObjectValue(&partialCloneCleanupSource{
		partial: &partialCloneCleanupObject{state: state},
	})
}

func TestEnvironmentDeclareRetainsFailedPartialCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	state, source := newPartialCloneCleanupSource()

	err := env.Declare("item", source, false)
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", err)
	}
	if state.attempts != 1 {
		t.Fatalf("initial partial clone Release attempts = %d, want 1", state.attempts)
	}
	if _, getErr := env.Get("item"); !errors.Is(getErr, ErrUnknownVariable) {
		t.Fatalf("failed Declare published a variable: Get error = %v, want ErrUnknownVariable", getErr)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(env.pendingCloneCleanup))
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.attempts != 2 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close retry: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(env.pendingCloneCleanup))
	}
}

func TestEnvironmentAssignmentRetainsFailedPartialCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("item", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	cell, err := env.findVariable("item")
	if err != nil {
		t.Fatal(err)
	}
	state, source := newPartialCloneCleanupSource()

	err = cell.assignValue(source, ast.SetAssignment)
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("assignment error = %v, want clone and rollback Release errors", err)
	}
	// The new value could not be fully retained. The assignment must therefore
	// leave the previous cell value and its ownership untouched.
	current, getErr := env.Get("item")
	if getErr != nil {
		t.Fatalf("read previous value after failed assignment: %v", getErr)
	}
	if got, valueErr := current.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("value after failed assignment = %v, %v; want previous value 1", current, valueErr)
	}
	if len(cell.pendingCloneCleanup) != 1 {
		t.Fatalf("variable pending clone cleanup handles = %d, want 1", len(cell.pendingCloneCleanup))
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.attempts != 2 || len(cell.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close retry: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(cell.pendingCloneCleanup))
	}
}

func TestEvaluationContextOwnsFailedCloneCleanupUntilClose(t *testing.T) {
	state, source := newPartialCloneCleanupSource()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	_, cloneErr := ctx.cloneOwnedObjectReferences(source)
	if !errors.Is(cloneErr, errPartialCloneForEnvironment) || !errors.Is(cloneErr, errPartialCloneRelease) {
		t.Fatalf("clone error = %v, want clone and rollback Release errors", cloneErr)
	}
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("context pending clone cleanup handles = %d, want 1", len(ctx.pendingCloneCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if state.attempts != 2 || len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("after context Close: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(ctx.pendingCloneCleanup))
	}
}

// getOwnedPartialCloneObject is the reference retained by Declare for the
// GetOwned fixture. Declare stores the object returned by the clone hook, so
// this type stays clonable and releasable itself: the later GetOwned snapshot
// must reach the same state counter and fail on its second attempt.
type getOwnedPartialCloneObject struct {
	state *partialCloneCleanupState
}

func (o *getOwnedPartialCloneObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneAttempts++
	if o.state.cloneAttempts == 2 {
		return &partialCloneCleanupObject{state: o.state}, errPartialCloneForEnvironment
	}
	return &getOwnedPartialCloneObject{state: o.state}, nil
}

func (o *getOwnedPartialCloneObject) Close() error {
	return (&partialCloneCleanupObject{state: o.state}).Close()
}

func TestEnvironmentGetOwnedRetainsFailedPartialCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	state := &partialCloneCleanupState{}
	if err := env.Declare("item", runtime.ObjectValue(&getOwnedPartialCloneObject{state: state}), false); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	_, err := env.GetOwned("item")
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("GetOwned error = %v, want clone and rollback Release errors", err)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(env.pendingCloneCleanup))
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.cloneAttempts != 2 || state.attempts != 3 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close: clone attempts=%d Release attempts=%d pending=%d, want 2, 3, 0", state.cloneAttempts, state.attempts, len(env.pendingCloneCleanup))
	}
}

var errPartialCloneHookPanic = errors.New("clone hook panicked")

type successfulCloneCleanupSource struct {
	state *partialCloneCleanupState
}

func (o *successfulCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return &partialCloneCleanupObject{state: o.state}, nil
}

type panicCloneCleanupSource struct{}

func (o *panicCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	panic(errPartialCloneHookPanic)
}

func TestEnvironmentDeclareRetainsRollbackCleanupAfterClonePanic(t *testing.T) {
	env := NewEnvironment()
	state := &partialCloneCleanupState{}
	value := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(&successfulCloneCleanupSource{state: state}),
		runtime.ObjectValue(&panicCloneCleanupSource{}),
	})

	err := env.Declare("items", value, false)
	if !errors.Is(err, errPartialCloneHookPanic) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone panic and rollback Release errors", err)
	}
	if state.attempts != 1 || len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("after panic rollback: Release attempts=%d pending=%d, want 1 and 1", state.attempts, len(env.pendingCloneCleanup))
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.attempts != 2 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(env.pendingCloneCleanup))
	}
}

func TestEvaluationContextRetainsEnvironmentOwnedCloneCleanupAcrossRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.projectEnvironment()
	moduleVariables := NewChildEnvironment(root)
	state, source := newPartialCloneCleanupSource()
	state.failures = 2

	if err := moduleVariables.Declare("item", source, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", err)
	}
	ctx.modules["clone-owner"] = &moduleRuntime{
		module:       &ast.Module{Name: "CloneOwner"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}

	if err := ctx.Close(); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first context Close error = %v, want pending Environment-owned clone cleanup", err)
	}
	if state.attempts != 2 {
		t.Fatalf("Release attempts after first context Close = %d, want 2", state.attempts)
	}
	if ctx.closed || ctx.modules["clone-owner"].variables != moduleVariables ||
		ctx.rootVariables != root || root.closed || !moduleVariables.closed {
		t.Fatal("context detached the Environment or its parent while clone cleanup remained pending")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 1 {
		t.Fatalf("pending Environment retry tokens=%d, want 1", got)
	}
	environmentToken := moduleVariables.contextCleanupToken
	if environmentToken == nil || environmentToken.Owner() != cleanupOwnerEnvironmentRetry || moduleVariables.contextCleanupRegistry != ctx.cleanupDependencies {
		t.Fatalf("Environment cleanup token = %#v, want attached retry token", environmentToken)
	}
	environmentTokenID := environmentToken.ID()

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if moduleVariables.contextCleanupToken != nil || moduleVariables.contextCleanupRegistry != nil || environmentToken.ID() != environmentTokenID {
		t.Fatalf("Environment token was not completed and detached after successful retry: attached=%v ID=%d want ID=%d", moduleVariables.contextCleanupToken != nil, environmentToken.ID(), environmentTokenID)
	}
	if state.attempts != 3 || !ctx.closed || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("final state: releases=%d closed=%v dependencies=%d, want 3/true/0",
			state.attempts, ctx.closed, ctx.cleanupDependencies.Pending())
	}
	// A successful Close detaches the module registry, so the module entry may
	// already be gone; only an entry that survived must have released its
	// Environment.
	if module := ctx.modules["clone-owner"]; module != nil && module.variables != nil {
		t.Fatal("successfully closed module Environment remains attached to the module registry")
	}
}

func TestEvaluationContextRetainsVariableOwnedCloneCleanupAcrossRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.projectEnvironment()
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("item", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	cell, err := moduleVariables.findVariable("item")
	if err != nil {
		t.Fatal(err)
	}
	state, source := newPartialCloneCleanupSource()
	state.failures = 2
	if err := cell.assignValue(source, ast.SetAssignment); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("assignment error = %v, want clone and rollback Release errors", err)
	}
	ctx.modules["variable-clone-owner"] = &moduleRuntime{
		module:       &ast.Module{Name: "VariableCloneOwner"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}

	if err := ctx.Close(); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first context Close error = %v, want pending variable-owned clone cleanup", err)
	}
	if state.attempts != 2 || ctx.closed || ctx.modules["variable-clone-owner"].variables != moduleVariables ||
		ctx.rootVariables != root || root.closed || !moduleVariables.closed {
		t.Fatalf("first close: releases=%d closed=%v moduleRetained=%v rootRetained=%v",
			state.attempts, ctx.closed, ctx.modules["variable-clone-owner"].variables == moduleVariables, ctx.rootVariables == root)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 1 {
		t.Fatalf("pending Environment retry tokens=%d, want 1", got)
	}
	environmentToken := moduleVariables.contextCleanupToken
	if environmentToken == nil || environmentToken.Owner() != cleanupOwnerEnvironmentRetry || moduleVariables.contextCleanupRegistry != ctx.cleanupDependencies {
		t.Fatalf("Environment cleanup token = %#v, want attached retry token", environmentToken)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if moduleVariables.contextCleanupToken != nil || moduleVariables.contextCleanupRegistry != nil {
		t.Fatal("successful Environment retry retained its context cleanup token")
	}
	if state.attempts != 3 || !ctx.closed || ctx.cleanupDependencies.Pending() != 0 ||
		len(cell.pendingCloneCleanup) != 0 {
		t.Fatalf("final state: releases=%d closed=%v dependencies=%d variableQueue=%d, want 3/true/0/0",
			state.attempts, ctx.closed, ctx.cleanupDependencies.Pending(), len(cell.pendingCloneCleanup))
	}
}


func TestEnvironmentCleanupTokenCannotBeReusedAcrossContexts(t *testing.T) {
	first := NewEvaluationContext(semantic.ModuleOptions{})
	second := NewEvaluationContext(semantic.ModuleOptions{})
	environment := NewEnvironment()
	state, source := newPartialCloneCleanupSource()
	state.failures = 2
	if err := environment.Declare("item", source, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", err)
	}

	if err := first.closeTrackedEnvironment(environment); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first context close = %v, want pending clone rollback", err)
	}
	token := environment.contextCleanupToken
	if token == nil || environment.contextCleanupRegistry != first.cleanupDependencies {
		t.Fatal("first context did not attach its token and registry to the Environment")
	}

	if err := second.closeTrackedEnvironment(environment); !errors.Is(err, ErrCleanupDependencyOwnerMismatch) {
		t.Fatalf("second context close = %v, want cross-context token ownership rejection", err)
	}
	if environment.contextCleanupToken != token || environment.contextCleanupRegistry != first.cleanupDependencies {
		t.Fatal("rejected cross-context close changed the original Environment token")
	}

	if err := first.closeTrackedEnvironment(environment); err != nil {
		t.Fatalf("first context retry: %v", err)
	}
	if environment.contextCleanupToken != nil || environment.contextCleanupRegistry != nil ||
		first.cleanupDependencies.Pending() != 0 || second.cleanupDependencies.Pending() != 0 {
		t.Fatal("successful owner-context retry did not complete and detach Environment cleanup state")
	}
}


func TestChildEnvironmentCloneRollbackKeepsContextTokenAcrossRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	parent := ctx.projectEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}
	state, source := newPartialCloneCleanupSource()
	state.failures = 2
	if err := child.Declare("item", source, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", err)
	}

	if err := ctx.closeTrackedEnvironment(child); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first tracked child close = %v, want pending clone rollback", err)
	}
	if state.attempts != 2 || child.closeComplete.Load() {
		t.Fatalf("first close: Release attempts=%d child complete=%v, want 2/false", state.attempts, child.closeComplete.Load())
	}
	token := child.contextCleanupToken
	if token == nil || child.contextCleanupRegistry != ctx.cleanupDependencies {
		t.Fatal("context did not attach its cleanup token to the child Environment")
	}
	tokenID := token.ID()
	if tokenID == 0 || token.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("child token after failed Close = ID %d owner %q, want nonzero/%q",
			tokenID, token.Owner(), cleanupOwnerEnvironmentRetry)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 1 {
		t.Fatalf("context retry dependency count=%d, want 1", got)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup registry invariant after failed child Close: %v", err)
	}

	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close while child clone rollback is pending = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closeComplete.Load() {
		t.Fatal("parent completed while child clone rollback remained pending")
	}

	if err := ctx.closeTrackedEnvironment(child); err != nil {
		t.Fatalf("retry tracked child Close: %v", err)
	}
	if child.contextCleanupToken != nil || child.contextCleanupRegistry != nil {
		t.Fatal("successful child retry retained its context cleanup token")
	}
	if token.ID() != tokenID || token.Owner() != "" {
		t.Fatalf("completed token identity/owner = %d/%q, want %d/empty", token.ID(), token.Owner(), tokenID)
	}
	if state.attempts != 3 || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("successful retry: Release attempts=%d pending dependencies=%d, want 3/0",
			state.attempts, ctx.cleanupDependencies.Pending())
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup registry invariant after successful child retry: %v", err)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("parent Close after child completion: %v", err)
	}
	if !child.closeComplete.Load() || !parent.closeComplete.Load() {
		t.Fatal("child and parent must complete after clone rollback token is discharged")
	}
}


type environmentCompositeRollbackState struct {
	retains int
	order   []string
	closes  map[string]int
}

type environmentCompositeRollbackLease struct {
	state *environmentCompositeRollbackState
	name  string
	fail  bool
}

func (lease *environmentCompositeRollbackLease) Close() error {
	lease.state.closes[lease.name]++
	lease.state.order = append(lease.state.order, lease.name)
	if lease.fail && lease.state.closes[lease.name] == 1 {
		return errPartialCloneRelease
	}
	return nil
}

type environmentCompositeRollbackObject struct {
	state       *environmentCompositeRollbackState
	name        string
	failRetain  bool
	failRelease bool
}

func (object *environmentCompositeRollbackObject) RetainObjectReferenceFor(*runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	object.state.retains++
	lease := &environmentCompositeRollbackLease{state: object.state, name: object.name, fail: object.failRelease}
	if object.failRetain {
		// A non-nil lease returned alongside an error is still an acquired
		// resource and must be included in the transaction rollback.
		return lease, errPartialCloneForEnvironment
	}
	return lease, nil
}

func TestEnvironmentDeclareCompositePartialRetainRollsBackInReverseAndRetries(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCompositeRollbackState{closes: make(map[string]int)}
	first := &environmentCompositeRollbackObject{state: state, name: "first"}
	second := &environmentCompositeRollbackObject{
		state:       state,
		name:        "second",
		failRetain:  true,
		failRelease: true,
	}
	value := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(first),
		runtime.ObjectValue(second),
	})

	err := env.Declare("items", value, false)
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want retain and rollback Release errors", err)
	}
	if state.retains != 2 {
		t.Fatalf("retain calls = %d, want 2", state.retains)
	}
	if want := []string{"second", "first"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("initial rollback order = %v, want %v", state.order, want)
	}
	if state.closes["first"] != 1 || state.closes["second"] != 1 {
		t.Fatalf("initial rollback close counts = %#v, want first=1 second=1", state.closes)
	}
	if _, getErr := env.Get("items"); !errors.Is(getErr, ErrUnknownVariable) {
		t.Fatalf("failed composite Declare published a variable: %v", getErr)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(env.pendingCloneCleanup))
	}
	ownerToken := env.objectReferenceOwnerToken()
	if handles, references := ownerToken.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("owner-token rollback registry = (%d, %d), want (1, 1)", handles, references)
	}
	if _, active := ownerToken.Status(); active != 1 {
		t.Fatalf("owner-token active leases after failed rollback = %d, want 1", active)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close retry: %v", err)
	}
	if want := []string{"second", "first", "second"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("rollback order after Environment retry = %v, want %v", state.order, want)
	}
	if state.closes["first"] != 1 || state.closes["second"] != 2 {
		t.Fatalf("final rollback close counts = %#v, want first=1 second=2", state.closes)
	}
	if len(env.pendingCloneCleanup) != 0 || !env.closeComplete.Load() {
		t.Fatalf("final Environment state: pending=%d closeComplete=%v, want 0/true", len(env.pendingCloneCleanup), env.closeComplete.Load())
	}
	if handles, references := ownerToken.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("owner-token registry after Environment retry = (%d, %d), want (0, 0)", handles, references)
	}
	if _, active := ownerToken.Status(); active != 0 {
		t.Fatalf("owner-token active leases after Environment retry = %d, want 0", active)
	}
	select {
	case <-ownerToken.AcquisitionsDone():
	default:
		t.Fatal("owner-token acquisition drain did not close during Environment teardown")
	}
	select {
	case <-ownerToken.Done():
	default:
		t.Fatal("owner-token full drain did not close after Environment cleanup")
	}
}


func TestEvaluationContextAndEnvironmentShareCloneRollbackHandleWithoutDoubleRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	state, source := newPartialCloneCleanupSource()

	// The Environment is the operation owner, so its queue must retain the
	// failed rollback handle. The Context also retains the same handle to keep
	// its cross-phase dependency graph aware of the outstanding cleanup.
	err := root.Declare("shared", source, false)
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Environment Declare error = %v, want clone and rollback Release errors", err)
	}
	if len(root.pendingCloneCleanup) != 1 {
		t.Fatalf("Environment pending handles = %d, want 1", len(root.pendingCloneCleanup))
	}
	pending := root.pendingCloneCleanup[0]
	ownerToken := root.objectReferenceOwnerToken()
	if handles, references := ownerToken.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("Environment owner-token registry = (%d, %d), want (1, 1)", handles, references)
	}
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 1 || ctx.pendingCloneCleanup[0].cleanup != pending {
		t.Fatal("Context did not retain the exact Environment rollback handle")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close: %v", err)
	}
	if state.attempts != 2 {
		t.Fatalf("Host Release attempts = %d, want 2 (initial rollback plus one successful retry)", state.attempts)
	}
	if len(ctx.pendingCloneCleanup) != 0 || len(root.pendingCloneCleanup) != 0 {
		t.Fatalf("pending queues after Close: Context=%d Environment=%d, want 0/0",
			len(ctx.pendingCloneCleanup), len(root.pendingCloneCleanup))
	}
	if handles, references := ownerToken.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("owner-token registry after Context Close = (%d, %d), want (0, 0)", handles, references)
	}
	select {
	case <-ownerToken.Done():
	default:
		t.Fatal("owner token did not drain after Context and Environment teardown")
	}
	if !ctx.closed || !root.closeComplete.Load() {
		t.Fatalf("final lifecycle state: Context closed=%v Environment complete=%v, want true/true",
			ctx.closed, root.closeComplete.Load())
	}
}


type childSharedCloneRollbackState struct {
	context  *EvaluationContext
	pending  *runtime.PendingObjectReferenceCleanup
	attempts int
}

type childSharedCloneRollbackLease struct {
	state *childSharedCloneRollbackState
}

func (lease *childSharedCloneRollbackLease) Close() error {
	lease.state.attempts++
	if lease.state.attempts == 2 {
		// Re-enter the Context queue while its detached batch is active.
		// The exact handle must be deduplicated and retain its original token.
		lease.state.context.retainPendingCloneCleanup(lease.state.pending)
		return errPartialCloneRelease
	}
	if lease.state.attempts == 1 {
		return errPartialCloneRelease
	}
	return nil
}

type childSharedCloneRollbackObject struct {
	state *childSharedCloneRollbackState
}

func (object *childSharedCloneRollbackObject) RetainObjectReferenceFor(*runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	return &childSharedCloneRollbackLease{state: object.state}, errPartialCloneForEnvironment
}

func TestChildEnvironmentSharedCloneRollbackHandleSurvivesContextRetryAndReentrantHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	parent := ctx.projectEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}
	state := &childSharedCloneRollbackState{context: ctx}
	value := runtime.Array([]runtime.Variant{runtime.ObjectValue(&childSharedCloneRollbackObject{state: state})})
	if err := child.Declare("nested", value, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("child Declare error = %v, want retain and rollback Release errors", err)
	}
	if len(child.pendingCloneCleanup) != 1 {
		t.Fatalf("child pending clone handles = %d, want 1", len(child.pendingCloneCleanup))
	}
	state.pending = child.pendingCloneCleanup[0]
	ctx.retainPendingCloneCleanup(state.pending)
	if len(ctx.pendingCloneCleanup) != 1 || ctx.pendingCloneCleanup[0].cleanup != state.pending {
		t.Fatal("Context did not retain the child's exact rollback handle")
	}
	contextToken := ctx.pendingCloneCleanup[0].token
	if contextToken == nil || contextToken.Owner() != cleanupOwnerCloneRollback {
		t.Fatalf("Context clone cleanup token = %#v, want %q", contextToken, cleanupOwnerCloneRollback)
	}
	contextTokenID := contextToken.ID()
	childOwner := child.objectReferenceOwnerToken()
	if handles, references := childOwner.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("child Owner Token registry = (%d, %d), want (1, 1)", handles, references)
	}

	ctx.modules["sharedclonechild"] = &moduleRuntime{
		module:       &ast.Module{Name: "SharedCloneChild"},
		variables:    child,
		staticLocals: make(map[string]*Environment),
	}
	if err := ctx.Close(); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first Context Close = %v, want transient clone rollback failure", err)
	}
	if state.attempts != 2 {
		t.Fatalf("Release attempts after first Context Close = %d, want 2", state.attempts)
	}
	if len(ctx.pendingCloneCleanup) != 1 || ctx.pendingCloneCleanup[0].cleanup != state.pending {
		t.Fatal("reentrant callback duplicated, lost, or replaced the shared cleanup handle")
	}
	if ctx.pendingCloneCleanup[0].token != contextToken || contextToken.ID() != contextTokenID ||
		contextToken.Owner() != cleanupOwnerCloneRollback {
		t.Fatal("reentrant callback changed Context cleanup token identity or owner")
	}
	if child.closeComplete.Load() || parent.closeComplete.Load() || ctx.closed {
		t.Fatal("child/parent/context teardown advanced while shared clone rollback remained pending")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 1 {
		t.Fatalf("Context clone rollback dependency count = %d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context Close should retry rollback then close child and parent: %v", err)
	}
	if state.attempts != 3 {
		t.Fatalf("final Host Release attempts = %d, want 3 (initial, failed retry, successful retry)", state.attempts)
	}
	if len(ctx.pendingCloneCleanup) != 0 || len(child.pendingCloneCleanup) != 0 {
		t.Fatalf("final queues: Context=%d child=%d, want 0/0", len(ctx.pendingCloneCleanup), len(child.pendingCloneCleanup))
	}
	if handles, references := childOwner.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("child Owner Token registry after teardown = (%d, %d), want (0, 0)", handles, references)
	}
	if !child.closeComplete.Load() || !parent.closeComplete.Load() || !ctx.closed {
		t.Fatalf("final lifecycle: child=%v parent=%v context=%v, want true/true/true",
			child.closeComplete.Load(), parent.closeComplete.Load(), ctx.closed)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 0 {
		t.Fatalf("Context clone rollback dependencies after completion = %d, want 0", got)
	}
}


type environmentCloneBatchReentryState struct {
	env          *Environment
	first        *runtime.PendingObjectReferenceCleanup
	secondErr    error
	attempts     int
	callbackRuns int
}

type environmentCloneBatchReentryObject struct {
	state *environmentCloneBatchReentryState
}

func (object *environmentCloneBatchReentryObject) Close() error {
	object.state.attempts++
	if object.state.attempts == 1 {
		return errPartialCloneRelease
	}
	if object.state.callbackRuns == 0 {
		object.state.callbackRuns++
		// Re-register the active handle and append a distinct new obligation
		// while Environment.Close is processing a detached clone batch.
		object.state.env.retainPendingCloneCleanup(object.state.first)
		object.state.env.retainPendingCloneCleanup(object.state.secondErr)
	}
	return nil
}

type environmentCloneBatchReentrySource struct {
	state *environmentCloneBatchReentryState
}

func (source *environmentCloneBatchReentrySource) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentCloneBatchReentryObject{state: source.state}, errPartialCloneForEnvironment
}

func TestEnvironmentCloneCleanupDetachedBatchPreservesReentrantSameAndNewHandles(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCloneBatchReentryState{env: env}
	firstSource := runtime.ObjectValue(&environmentCloneBatchReentrySource{state: state})
	if err := env.Declare("first", firstSource, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first Declare error = %v, want clone and rollback Release errors", err)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("initial Environment queue length = %d, want 1", len(env.pendingCloneCleanup))
	}
	state.first = env.pendingCloneCleanup[0]

	// Produce a second independent retry handle under a separate owner token.
	// It is transferred only from the first handle's Release callback, after
	// Environment.Close has detached its original queue batch.
	secondOwner := runtime.NewObjectReferenceOwnerToken()
	secondState, secondSource := newPartialCloneCleanupSource()
	_, state.secondErr = runtime.CloneOwnedObjectReferencesFor(secondSource, secondOwner)
	if !errors.Is(state.secondErr, errPartialCloneForEnvironment) ||
		!errors.Is(state.secondErr, errPartialCloneRelease) {
		t.Fatalf("second clone error = %v, want clone and rollback Release errors", state.secondErr)
	}
	secondOwner.CloseAdmission()
	if secondState.attempts != 1 {
		t.Fatalf("second handle initial Release attempts = %d, want 1", secondState.attempts)
	}

	firstSet := env.pendingCloneCleanupSet
	if len(firstSet) != 1 {
		t.Fatalf("initial deduplication set size = %d, want 1", len(firstSet))
	}
	if err := env.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first Environment Close = %v, want ErrEnvironmentCleanupPending for callback-transferred work", err)
	}
	if state.attempts != 2 || state.callbackRuns != 1 {
		t.Fatalf("first handle attempts=%d callback runs=%d, want 2 and 1", state.attempts, state.callbackRuns)
	}
	if len(env.pendingCloneCleanup) != 1 || env.pendingCloneCleanup[0] == state.first {
		t.Fatalf("live queue after detached batch = %#v, want only the distinct second handle", env.pendingCloneCleanup)
	}
	if _, exists := env.pendingCloneCleanupSet[state.first]; exists {
		t.Fatal("completed first handle remained in the Environment deduplication set")
	}
	if _, exists := env.pendingCloneCleanupSet[env.pendingCloneCleanup[0]]; !exists {
		t.Fatal("new second handle is missing from the Environment deduplication set")
	}
	if secondState.attempts != 1 {
		t.Fatalf("new second handle was retried in the same detached batch: attempts=%d, want 1", secondState.attempts)
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment marked closed while callback-transferred second handle is pending")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("second Environment Close: %v", err)
	}
	if state.attempts != 2 || secondState.attempts != 2 {
		t.Fatalf("final Release attempts: first=%d second=%d, want 2/2", state.attempts, secondState.attempts)
	}
	if len(env.pendingCloneCleanup) != 0 || len(env.pendingCloneCleanupSet) != 0 {
		t.Fatalf("final Environment queue/set sizes = %d/%d, want 0/0",
			len(env.pendingCloneCleanup), len(env.pendingCloneCleanupSet))
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete after the reentrant second handle was retried")
	}
	select {
	case <-secondOwner.Done():
	default:
		t.Fatal("second owner token did not drain after its transferred cleanup handle completed")
	}
}


func TestEnvironmentPendingCloneCleanupConcurrentRetentionDeduplicatesHandle(t *testing.T) {
	env := NewEnvironment()
	owner := runtime.NewObjectReferenceOwnerToken()
	state, source := newPartialCloneCleanupSource()
	_, cloneErr := runtime.CloneOwnedObjectReferencesFor(source, owner)
	if !errors.Is(cloneErr, errPartialCloneForEnvironment) ||
		!errors.Is(cloneErr, errPartialCloneRelease) {
		t.Fatalf("clone error = %v, want clone and rollback Release errors", cloneErr)
	}
	owner.CloseAdmission()
	if state.attempts != 1 {
		t.Fatalf("initial Release attempts = %d, want 1", state.attempts)
	}

	const contenders = 64
	start := make(chan struct{})
	var workers sync.WaitGroup
	workers.Add(contenders)
	for i := 0; i < contenders; i++ {
		go func() {
			defer workers.Done()
			<-start
			env.retainPendingCloneCleanup(cloneErr)
		}()
	}
	close(start)
	workers.Wait()

	env.pendingCloneCleanupMu.Lock()
	queueCount := len(env.pendingCloneCleanup)
	setCount := len(env.pendingCloneCleanupSet)
	env.pendingCloneCleanupMu.Unlock()
	if queueCount != 1 || setCount != 1 {
		t.Fatalf("concurrent retention queue/set sizes = %d/%d, want 1/1", queueCount, setCount)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close retry: %v", err)
	}
	if state.attempts != 2 {
		t.Fatalf("Release attempts after Close = %d, want 2", state.attempts)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("pending clone cleanup count after Close = %d, want 0", got)
	}
	select {
	case <-owner.Done():
	default:
		t.Fatal("owner token did not drain after cleanup retry")
	}
}


type blockingEnvironmentCloneCleanupState struct {
	started chan struct{}
	release chan struct{}
	attempts int
}

type blockingEnvironmentCloneCleanupObject struct {
	state *blockingEnvironmentCloneCleanupState
}

func (object *blockingEnvironmentCloneCleanupObject) Close() error {
	object.state.attempts++
	// The first attempt is the rollback performed by the initial clone, which
	// runs on the test goroutine before the channels can be observed. Only the
	// Environment.Close retry blocks, so the test can transfer a second
	// cleanup batch while this Release callback is still in flight.
	if object.state.attempts == 1 {
		return errPartialCloneRelease
	}
	if object.state.attempts == 2 {
		close(object.state.started)
		<-object.state.release
		return errPartialCloneRelease
	}
	return nil
}

type blockingEnvironmentCloneCleanupSource struct {
	state *blockingEnvironmentCloneCleanupState
}

func (source *blockingEnvironmentCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return &blockingEnvironmentCloneCleanupObject{state: source.state}, errPartialCloneForEnvironment
}

func TestEnvironmentCloneCleanupRetentionDuringDetachedRetryPreservesBothBatches(t *testing.T) {
	env := NewEnvironment()
	firstState := &blockingEnvironmentCloneCleanupState{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	firstOwner := runtime.NewObjectReferenceOwnerToken()
	_, firstErr := runtime.CloneOwnedObjectReferencesFor(
		runtime.ObjectValue(&blockingEnvironmentCloneCleanupSource{state: firstState}),
		firstOwner,
	)
	if !errors.Is(firstErr, errPartialCloneForEnvironment) ||
		!errors.Is(firstErr, errPartialCloneRelease) {
		t.Fatalf("first clone error = %v, want clone and rollback Release errors", firstErr)
	}
	firstOwner.CloseAdmission()
	env.retainPendingCloneCleanup(firstErr)

	secondOwner := runtime.NewObjectReferenceOwnerToken()
	secondState, secondSource := newPartialCloneCleanupSource()
	_, secondErr := runtime.CloneOwnedObjectReferencesFor(secondSource, secondOwner)
	if !errors.Is(secondErr, errPartialCloneForEnvironment) ||
		!errors.Is(secondErr, errPartialCloneRelease) {
		t.Fatalf("second clone error = %v, want clone and rollback Release errors", secondErr)
	}
	secondOwner.CloseAdmission()

	closeResult := make(chan error, 1)
	go func() {
		closeResult <- env.Close()
	}()
	<-firstState.started

	// The first batch is detached and its Release callback is blocked. A
	// concurrent reader can still transfer a new cleanup obligation safely.
	env.retainPendingCloneCleanup(secondErr)
	close(firstState.release)
	if err := <-closeResult; !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first Close = %v, want pending callback-era cleanup", err)
	}
	var firstPending, secondPending *runtime.PendingObjectReferenceCleanup
	_ = errors.As(firstErr, &firstPending)
	_ = errors.As(secondErr, &secondPending)
	env.pendingCloneCleanupMu.Lock()
	queueCount := len(env.pendingCloneCleanup)
	firstStillTracked := false
	secondStillTracked := false
	for _, cleanup := range env.pendingCloneCleanup {
		if cleanup == firstPending {
			firstStillTracked = true
		}
		if cleanup == secondPending {
			secondStillTracked = true
		}
	}
	env.pendingCloneCleanupMu.Unlock()
	if queueCount != 2 || !firstStillTracked || !secondStillTracked {
		t.Fatalf("merged retry queue count=%d first=%v second=%v, want both handles retained", queueCount, firstStillTracked, secondStillTracked)
	}
	if firstState.attempts != 2 || secondState.attempts != 1 {
		t.Fatalf("first-pass Release attempts=%d/%d, want 2/1 (rollback plus one blocked retry, then untried handoff)",
			firstState.attempts, secondState.attempts)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if firstState.attempts != 3 || secondState.attempts != 2 {
		t.Fatalf("final Release attempts=%d/%d, want 3/2", firstState.attempts, secondState.attempts)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("pending cleanup count after retry = %d, want 0", got)
	}
	select {
	case <-firstOwner.Done():
	default:
		t.Fatal("first owner token did not drain")
	}
	select {
	case <-secondOwner.Done():
	default:
		t.Fatal("second owner token did not drain")
	}
}


func TestEnvironmentPendingCloneCleanupConcurrentDistinctHandles(t *testing.T) {
	env := NewEnvironment()
	const handles = 32
	type retained struct {
		state *partialCloneCleanupState
		owner *runtime.ObjectReferenceOwnerToken
		err error
	}
	items := make([]retained, handles)
	for i := range items {
		owner := runtime.NewObjectReferenceOwnerToken()
		state, source := newPartialCloneCleanupSource()
		_, err := runtime.CloneOwnedObjectReferencesFor(source, owner)
		if !errors.Is(err, errPartialCloneForEnvironment) ||
			!errors.Is(err, errPartialCloneRelease) {
			t.Fatalf("handle %d clone error = %v, want clone and rollback Release errors", i, err)
		}
		owner.CloseAdmission()
		if state.attempts != 1 {
			t.Fatalf("handle %d initial Release attempts = %d, want 1", i, state.attempts)
		}
		items[i] = retained{state: state, owner: owner, err: err}
	}

	start := make(chan struct{})
	var workers sync.WaitGroup
	workers.Add(handles)
	for i := range items {
		item := items[i]
		go func() {
			defer workers.Done()
			<-start
			env.retainPendingCloneCleanup(item.err)
		}()
	}
	close(start)
	workers.Wait()

	env.pendingCloneCleanupMu.Lock()
	queueCount := len(env.pendingCloneCleanup)
	setCount := len(env.pendingCloneCleanupSet)
	env.pendingCloneCleanupMu.Unlock()
	if queueCount != handles || setCount != handles {
		t.Fatalf("distinct concurrent retention queue/set sizes = %d/%d, want %d/%d",
			queueCount, setCount, handles, handles)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close: %v", err)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("pending cleanup count after Close = %d, want 0", got)
	}
	for i, item := range items {
		if item.state.attempts != 2 {
			t.Errorf("handle %d Release attempts = %d, want 2", i, item.state.attempts)
		}
		select {
		case <-item.owner.Done():
		default:
			t.Errorf("handle %d owner token did not drain", i)
		}
	}
}


func TestEnvironmentDoesNotRequeueCompletedCloneCleanupFromStaleError(t *testing.T) {
	env := NewEnvironment()
	state, source := newPartialCloneCleanupSource()
	cloneErr := env.Declare("item", source, false)
	if !errors.Is(cloneErr, errPartialCloneForEnvironment) || !errors.Is(cloneErr, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", cloneErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("Declare error %T (%v) does not retain pending cleanup handle", cloneErr, cloneErr)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("pending status after Close = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}
	if state.attempts != 2 {
		t.Fatalf("Release attempts after completion = %d, want 2", state.attempts)
	}

	// The original error can outlive its queue entry and be observed by a
	// second cleanup owner. That stale handoff must not resurrect completed work.
	env.retainPendingCloneCleanup(cloneErr)
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("completed cleanup was requeued from stale error: pending=%d, want 0", got)
	}
	if len(env.pendingCloneCleanupSet) != 0 {
		t.Fatalf("completed cleanup remains in deduplication set: %d entries", len(env.pendingCloneCleanupSet))
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Close after stale handoff: %v", err)
	}
	if state.attempts != 2 {
		t.Fatalf("stale handoff repeated Release: attempts=%d, want 2", state.attempts)
	}
}


func TestEnvironmentRejectsCompletedCloneCleanupTransferredAcrossOwners(t *testing.T) {
	firstOwner := NewEnvironment()
	secondOwner := NewEnvironment()
	state, source := newPartialCloneCleanupSource()
	cloneErr := firstOwner.Declare("item", source, false)
	if !errors.Is(cloneErr, errPartialCloneForEnvironment) || !errors.Is(cloneErr, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", cloneErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("Declare error %T (%v) does not contain pending cleanup", cloneErr, cloneErr)
	}

	if err := firstOwner.Close(); err != nil {
		t.Fatalf("first owner Close: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("pending status after first owner Close = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}

	// A propagated error can be observed by a different lifecycle owner after
	// the original owner has already discharged the shared cleanup handle.
	secondOwner.retainPendingCloneCleanup(cloneErr)
	if got := secondOwner.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("second owner accepted completed cleanup: pending=%d, want 0", got)
	}
	if len(secondOwner.pendingCloneCleanupSet) != 0 {
		t.Fatalf("second owner recorded completed cleanup in deduplication set: %d", len(secondOwner.pendingCloneCleanupSet))
	}
	if err := secondOwner.Close(); err != nil {
		t.Fatalf("second owner Close: %v", err)
	}
	if state.attempts != 2 {
		t.Fatalf("shared cleanup Release attempts = %d, want exactly 2", state.attempts)
	}
}


func TestEvaluationContextMultipleChildCloneRollbacksGateSharedParentAcrossRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	if root == nil {
		t.Fatal("EvaluationContext root Environment is nil")
	}

	firstEnvironment := NewChildEnvironment(root)
	secondEnvironment := NewChildEnvironment(root)
	firstState, firstSource := newPartialCloneCleanupSource()
	secondState, secondSource := newPartialCloneCleanupSource()
	firstState.failures = 2
	secondState.failures = 3

	if err := firstEnvironment.Declare("partial", firstSource, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first child Declare error = %v, want clone and rollback Release errors", err)
	}
	if err := secondEnvironment.Declare("partial", secondSource, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("second child Declare error = %v, want clone and rollback Release errors", err)
	}

	ctx.modules["clone-child-first"] = &moduleRuntime{
		module: &ast.Module{Name: "CloneChildFirst"}, variables: firstEnvironment,
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["clone-child-second"] = &moduleRuntime{
		module: &ast.Module{Name: "CloneChildSecond"}, variables: secondEnvironment,
		staticLocals: make(map[string]*Environment),
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first context Close should retain both child Clone Rollback failures")
	}
	firstToken := firstEnvironment.contextCleanupToken
	secondToken := secondEnvironment.contextCleanupToken
	rootToken := root.contextCleanupToken
	if firstToken == nil || secondToken == nil || rootToken == nil {
		t.Fatalf("cleanup tokens missing after first Close: first=%v second=%v root=%v",
			firstToken != nil, secondToken != nil, rootToken != nil)
	}
	if firstToken.Owner() != cleanupOwnerEnvironmentRetry || secondToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("child retry owners = %q/%q, want both retry owner", firstToken.Owner(), secondToken.Owner())
	}
	if ctx.cleanupDependencies.Pending() != 3 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 2 {
		t.Fatalf("first-pass dependency ledger: pending=%d retry=%d, want 3/2",
			ctx.cleanupDependencies.Pending(), ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry))
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("dependency ledger after first Close: %v", err)
	}

	// On the next pass, the first child succeeds while the second still fails.
	// The shared root must remain alive until the slower sibling is discharged.
	if err := ctx.Close(); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("second context Close error = %v, want remaining second-child rollback failure", err)
	}
	if firstState.attempts != 3 || secondState.attempts != 3 {
		t.Fatalf("second-pass Release attempts = %d/%d, want 3/3", firstState.attempts, secondState.attempts)
	}
	if firstEnvironment.contextCleanupToken != nil || firstToken.Owner() != "" {
		t.Fatal("successfully closed first child retained its cleanup token")
	}
	if secondEnvironment.contextCleanupToken != secondToken || secondToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatal("still-failing second child lost or changed its retry token")
	}
	if firstEnvironment.closeComplete.Load() == false || secondEnvironment.closeComplete.Load() {
		t.Fatalf("child completion after mixed retry: first=%v second=%v, want true/false",
			firstEnvironment.closeComplete.Load(), secondEnvironment.closeComplete.Load())
	}
	if root.closeComplete.Load() || root.contextCleanupToken != rootToken {
		t.Fatal("shared parent completed or lost its token while second child remained pending")
	}
	if ctx.cleanupDependencies.Pending() != 2 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 1 {
		t.Fatalf("mixed-retry dependency ledger: pending=%d retry=%d, want 2/1",
			ctx.cleanupDependencies.Pending(), ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry))
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("dependency ledger after mixed retry: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("final context Close after both child retries: %v", err)
	}
	if secondState.attempts != 4 || !secondEnvironment.closeComplete.Load() ||
		!root.closeComplete.Load() || !ctx.closed {
		t.Fatalf("final teardown: second Releases=%d child=%v root=%v context=%v, want 4/true/true/true",
			secondState.attempts, secondEnvironment.closeComplete.Load(), root.closeComplete.Load(), ctx.closed)
	}
	if secondEnvironment.contextCleanupToken != nil || secondToken.Owner() != "" ||
		root.contextCleanupToken != nil || rootToken.Owner() != "" ||
		ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("final cleanup ledger: child=%q root=%q pending=%d, want empty/empty/0",
			secondToken.Owner(), rootToken.Owner(), ctx.cleanupDependencies.Pending())
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("final dependency ledger: %v", err)
	}
}


var errEnvironmentCloneCleanupReentryPanic = errors.New("environment clone cleanup reentry panic")

type environmentCloneBatchPanicState struct {
	env          *Environment
	first        *runtime.PendingObjectReferenceCleanup
	thirdErr     error
	attempts     int
	callbackRuns int
}

type environmentCloneBatchPanicObject struct {
	state *environmentCloneBatchPanicState
}

func (object *environmentCloneBatchPanicObject) Close() error {
	state := object.state
	state.attempts++
	if state.attempts == 1 {
		return errPartialCloneRelease
	}
	if state.attempts == 2 {
		state.callbackRuns++
		// The active handle is still in the deduplication set even though its
		// queue entry is detached. Re-registering it must be a no-op, while a
		// distinct handle is appended to the live queue before this callback
		// panics.
		state.env.retainPendingCloneCleanup(state.first)
		state.env.retainPendingCloneCleanup(state.thirdErr)
		panic(errEnvironmentCloneCleanupReentryPanic)
	}
	return nil
}

type environmentCloneBatchPanicSource struct {
	state *environmentCloneBatchPanicState
}

func (source *environmentCloneBatchPanicSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentCloneBatchPanicObject{state: source.state}, errPartialCloneForEnvironment
}

func TestEnvironmentCloneCleanupDetachedBatchReconcilesAfterReentrantPanic(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCloneBatchPanicState{env: env}
	firstErr := env.Declare("first", runtime.ObjectValue(&environmentCloneBatchPanicSource{state: state}), false)
	if !errors.Is(firstErr, errPartialCloneForEnvironment) || !errors.Is(firstErr, errPartialCloneRelease) {
		t.Fatalf("first Declare error = %v, want clone and rollback Release errors", firstErr)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("initial queue length = %d, want 1", len(env.pendingCloneCleanup))
	}
	state.first = env.pendingCloneCleanup[0]

	// Keep a second, older-than-callback handle in the detached batch. It
	// fails once during Close so the restoration order is observable.
	secondOwner := runtime.NewObjectReferenceOwnerToken()
	secondState, secondSource := newPartialCloneCleanupSource()
	secondState.failures = 2
	_, secondErr := runtime.CloneOwnedObjectReferencesFor(secondSource, secondOwner)
	if !errors.Is(secondErr, errPartialCloneForEnvironment) || !errors.Is(secondErr, errPartialCloneRelease) {
		t.Fatalf("second clone error = %v, want clone and rollback Release errors", secondErr)
	}
	secondOwner.CloseAdmission()
	var second *runtime.PendingObjectReferenceCleanup
	if !errors.As(secondErr, &second) || second == nil {
		t.Fatalf("second clone error %T (%v) has no pending handle", secondErr, secondErr)
	}
	env.retainPendingCloneCleanup(secondErr)

	thirdOwner := runtime.NewObjectReferenceOwnerToken()
	thirdState, thirdSource := newPartialCloneCleanupSource()
	_, state.thirdErr = runtime.CloneOwnedObjectReferencesFor(thirdSource, thirdOwner)
	if !errors.Is(state.thirdErr, errPartialCloneForEnvironment) || !errors.Is(state.thirdErr, errPartialCloneRelease) {
		t.Fatalf("third clone error = %v, want clone and rollback Release errors", state.thirdErr)
	}
	thirdOwner.CloseAdmission()

	if len(env.pendingCloneCleanup) != 2 {
		t.Fatalf("initial detached batch size = %d, want 2", len(env.pendingCloneCleanup))
	}
	if err := env.Close(); err == nil || !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first Close error = %v, want pending cleanup and recovered callback panic", err)
	}
	if state.attempts != 2 || state.callbackRuns != 1 {
		t.Fatalf("panicking callback attempts/runs = %d/%d, want 2/1", state.attempts, state.callbackRuns)
	}
	if secondState.attempts != 2 || thirdState.attempts != 1 {
		t.Fatalf("other Release attempts after first Close = second:%d third:%d, want 2/1",
			secondState.attempts, thirdState.attempts)
	}

	var first *runtime.PendingObjectReferenceCleanup
	if !errors.As(firstErr, &first) || first == nil {
		t.Fatalf("first clone error %T (%v) has no pending handle", firstErr, firstErr)
	}
	if len(env.pendingCloneCleanup) != 3 {
		t.Fatalf("restored queue length = %d, want 3", len(env.pendingCloneCleanup))
	}
	wantOrder := []*runtime.PendingObjectReferenceCleanup{first, second, func() *runtime.PendingObjectReferenceCleanup {
		var pending *runtime.PendingObjectReferenceCleanup
		if !errors.As(state.thirdErr, &pending) {
			t.Fatal("third clone error has no pending handle")
		}
		return pending
	}()}
	for i, want := range wantOrder {
		if env.pendingCloneCleanup[i] != want {
			t.Fatalf("restored queue[%d] = %p, want FIFO handle %p", i, env.pendingCloneCleanup[i], want)
		}
		if _, exists := env.pendingCloneCleanupSet[want]; !exists {
			t.Fatalf("restored handle %d is missing from deduplication set", i)
		}
	}
	if len(env.pendingCloneCleanupSet) != len(wantOrder) {
		t.Fatalf("restored deduplication set size = %d, want %d", len(env.pendingCloneCleanupSet), len(wantOrder))
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment completed while panic-recovered and callback-enqueued cleanup remains")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("second Close after recovered callback panic: %v", err)
	}
	if state.attempts != 3 || secondState.attempts != 3 || thirdState.attempts != 2 {
		t.Fatalf("final Release attempts first/second/third = %d/%d/%d, want 3/3/2",
			state.attempts, secondState.attempts, thirdState.attempts)
	}
	if len(env.pendingCloneCleanup) != 0 || len(env.pendingCloneCleanupSet) != 0 {
		t.Fatalf("final queue/set sizes = %d/%d, want 0/0",
			len(env.pendingCloneCleanup), len(env.pendingCloneCleanupSet))
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete after all retry handles drained")
	}
	for name, owner := range map[string]*runtime.ObjectReferenceOwnerToken{
		"second": secondOwner, "third": thirdOwner,
	} {
		select {
		case <-owner.Done():
		default:
			t.Errorf("%s owner token did not drain", name)
		}
	}
}

// Source: internal/interpreter/environment_pending_clone_reentrancy_test.go
var (
	errReentrantCloneAcquire = errors.New("injected reentrant clone acquisition failure")
	errReentrantCloneRelease = errors.New("injected reentrant clone release failure")
	errReentrantClonePanic   = errors.New("injected panic after reentrant cleanup registration")
)

type reentrantCloneLease struct {
	close func() error
}

func (lease *reentrantCloneLease) Close() error {
	if lease == nil || lease.close == nil {
		return nil
	}
	return lease.close()
}

type reentrantCloneSource struct {
	lease runtime.ObjectReferenceLease
}

func (source *reentrantCloneSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return source.lease, errReentrantCloneAcquire
}

func reentrantCloneValue(closeFn func() error) runtime.Variant {
	return runtime.ObjectValue(&reentrantCloneSource{
		lease: &reentrantCloneLease{close: closeFn},
	})
}

func TestEnvironmentDetachedCloneBatchPreservesReentrantRegistrationAfterPanic(t *testing.T) {
	env := NewEnvironment()

	var firstErr error
	var secondErr error
	firstAttempts := 0
	firstValue := reentrantCloneValue(func() error {
		firstAttempts++
		switch firstAttempts {
		case 1:
			return errReentrantCloneRelease
		case 2:
			// The first handle is still part of the detached batch. Re-registering
			// it must be deduplicated, while a distinct handle must enter the live
			// queue and survive the panic below.
			env.retainPendingCloneCleanup(firstErr)
			env.retainPendingCloneCleanup(secondErr)
			panic(errReentrantClonePanic)
		default:
			return nil
		}
	})
	_, firstErr = runtime.CloneOwnedObjectReferences(firstValue)
	if !errors.Is(firstErr, errReentrantCloneAcquire) || !errors.Is(firstErr, errReentrantCloneRelease) {
		t.Fatalf("first clone error = %v, want acquisition and rollback errors", firstErr)
	}

	secondAttempts := 0
	secondValue := reentrantCloneValue(func() error {
		secondAttempts++
		if secondAttempts == 1 {
			return errReentrantCloneRelease
		}
		return nil
	})
	_, secondErr = runtime.CloneOwnedObjectReferences(secondValue)
	if !errors.Is(secondErr, errReentrantCloneAcquire) || !errors.Is(secondErr, errReentrantCloneRelease) {
		t.Fatalf("second clone error = %v, want acquisition and rollback errors", secondErr)
	}

	env.retainPendingCloneCleanup(firstErr)
	if got := env.pendingCloneCleanupCount(); got != 1 {
		t.Fatalf("initial queue length = %d, want 1", got)
	}

	closeErr := env.Close()
	if closeErr == nil {
		t.Fatal("first Close unexpectedly succeeded after reentrant cleanup panic")
	}
	if firstAttempts != 2 || secondAttempts != 1 {
		t.Fatalf("release attempts after panic = first:%d second:%d, want 2/1", firstAttempts, secondAttempts)
	}

	env.pendingCloneCleanupMu.Lock()
	queue := append([]*runtime.PendingObjectReferenceCleanup(nil), env.pendingCloneCleanup...)
	env.pendingCloneCleanupMu.Unlock()
	if len(queue) != 2 {
		t.Fatalf("queue after panic = %d, want 2 retained obligations", len(queue))
	}
	var firstPending, secondPending *runtime.PendingObjectReferenceCleanup
	if !errors.As(firstErr, &firstPending) || !errors.As(secondErr, &secondPending) {
		t.Fatal("clone errors did not expose pending cleanup handles")
	}
	if queue[0] != firstPending || queue[1] != secondPending {
		t.Fatal("retry queue lost FIFO order: older failed handle must precede callback-enqueued handle")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("queue after successful retry = %d, want 0", got)
	}
	if firstAttempts != 3 || secondAttempts != 2 {
		t.Fatalf("final release attempts = first:%d second:%d, want 3/2", firstAttempts, secondAttempts)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete after both obligations were discharged")
	}
}

// Source: internal/interpreter/environment_reentrant_clone_cleanup_test.go
type reentrantCloneCleanupLease struct {
	close func() error
}

func (l *reentrantCloneCleanupLease) Close() error {
	if l == nil || l.close == nil {
		return nil
	}
	return l.close()
}

type reentrantCloneCleanupOwner struct {
	retainErr error
	lease     runtime.ObjectReferenceLease
}

func (o *reentrantCloneCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return o.lease, o.retainErr
}

func pendingCloneCleanupForTest(t *testing.T, lease runtime.ObjectReferenceLease) error {
	t.Helper()
	owner := &reentrantCloneCleanupOwner{
		retainErr: errors.New("injected retain failure"),
		lease:     lease,
	}
	_, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want rollback cleanup error")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("CloneOwnedObjectReferences error = %T (%v), want pending cleanup", err, err)
	}
	return err
}

func pendingCloneCleanupHandleForTest(t *testing.T, lease runtime.ObjectReferenceLease) *runtime.PendingObjectReferenceCleanup {
	t.Helper()
	err := pendingCloneCleanupForTest(t, lease)
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) || pending == nil {
		t.Fatalf("CloneOwnedObjectReferences error = %v, want pending cleanup handle", err)
	}
	return pending
}

func TestEnvironmentClosePreservesReentrantPendingCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	var events []string
	outerCalls := 0
	nestedCalls := 0
	nestedRegistered := false
	outerLease := &reentrantCloneCleanupLease{close: func() error {
		outerCalls++
		switch outerCalls {
		case 1:
			return errors.New("outer initial rollback failure")
		case 2:
			events = append(events, "outer-retry")
			if !nestedRegistered {
				nestedRegistered = true
				nestedLease := &reentrantCloneCleanupLease{close: func() error {
					nestedCalls++
					if nestedCalls == 1 {
						events = append(events, "nested-initial")
						return errors.New("nested initial rollback failure")
					}
					events = append(events, "nested-retry")
					return nil
				}}
								env.retainPendingCloneCleanup(pendingCloneCleanupForTest(t, nestedLease))
			}
			return errors.New("outer retry failure")
		default:
			events = append(events, "outer-final")
			return nil
		}
	}}
	env.retainPendingCloneCleanup(pendingCloneCleanupForTest(t, outerLease))
	// Ignore the initial rollback attempts performed while constructing the
	// pending handles; only teardown/retry order is relevant below.
	events = nil

	if err := env.Close(); err == nil {
		t.Fatal("first Close should retain both failed cleanup obligations")
	}
	if got := len(env.pendingCloneCleanup); got != 2 {
		t.Fatalf("pending clone cleanups after first Close = %d, want 2", got)
	}
	if want := []string{"outer-retry", "nested-initial"}; fmt.Sprint(events) != fmt.Sprint(want) {
		t.Fatalf("first Close events = %v, want %v", events, want)
	}

	events = nil
	if err := env.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got := len(env.pendingCloneCleanup); got != 0 {
		t.Fatalf("pending clone cleanups after retry = %d, want 0", got)
	}
	if want := []string{"outer-final", "nested-retry"}; fmt.Sprint(events) != fmt.Sprint(want) {
		t.Fatalf("second Close events = %v, want %v", events, want)
	}
}

func TestEvaluationContextRetainsRootForCallbackEnqueuedCloneRollback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	outerCalls, nestedCalls := 0, 0
	nestedRegistered := false

	outerLease := &reentrantCloneCleanupLease{close: func() error {
		outerCalls++
		switch outerCalls {
		case 1:
			return errors.New("outer initial rollback failure")
		case 2:
			if !nestedRegistered {
				nestedRegistered = true
				nestedLease := &reentrantCloneCleanupLease{close: func() error {
					nestedCalls++
					if nestedCalls == 1 {
						return errors.New("nested initial rollback failure")
					}
					return nil
				}}
				root.retainPendingCloneCleanup(pendingCloneCleanupForTest(t, nestedLease))
			}
			return errors.New("outer retry failure")
		default:
			return nil
		}
	}}
	root.retainPendingCloneCleanup(pendingCloneCleanupForTest(t, outerLease))

	if err := ctx.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first context Close error = %v, want ErrEnvironmentCleanupPending", err)
	}
	if ctx.closed || ctx.rootVariables != root || !root.closed || len(root.pendingCloneCleanup) != 2 {
		t.Fatalf("first close state: closed=%v rootRetained=%v rootClosed=%v pending=%d",
			ctx.closed, ctx.rootVariables == root, root.closed, len(root.pendingCloneCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if !ctx.closed || len(root.pendingCloneCleanup) != 0 || outerCalls != 3 || nestedCalls != 2 {
		t.Fatalf("retry state: closed=%v pending=%d outer=%d nested=%d, want true/0/3/2",
			ctx.closed, len(root.pendingCloneCleanup), outerCalls, nestedCalls)
	}
}

func TestEvaluationContextDeduplicatesRepeatedPendingCloneCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial clone rollback release failure")
		}
		// The context queue is detached while Retry invokes this callback.
		// Diagnostics must still discover the retained handle and its in-flight
		// resource through the deduplication set.
		diagnostics := ctx.CleanupDiagnostics()
		if diagnostics.CloneCleanupHandles != 1 ||
			diagnostics.CloneCleanupPendingReferences != 1 ||
			diagnostics.CloneCleanupRetryingHandles != 1 ||
			diagnostics.CloneCleanupCompletedHandles != 0 {
			t.Fatalf("in-flight clone cleanup diagnostics = handles:%d refs:%d retrying:%d complete:%d, want 1/1/1/0",
				diagnostics.CloneCleanupHandles, diagnostics.CloneCleanupPendingReferences,
				diagnostics.CloneCleanupRetryingHandles, diagnostics.CloneCleanupCompletedHandles)
		}
		return nil
	}}
	pending := pendingCloneCleanupHandleForTest(t, lease)

	ctx.retainPendingCloneCleanup(pending)
	ctx.retainPendingCloneCleanup(pending)
	if got := len(ctx.pendingCloneCleanup); got != 1 {
		t.Fatalf("duplicate handoff queued %d handles, want exactly one", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 1 {
		t.Fatalf("clone rollback dependency count=%d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should retry the single retained handle: %v", err)
	}
	if releaseCalls != 2 || len(ctx.pendingCloneCleanup) != 0 || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("final state: release calls=%d queued=%d dependencies=%d, want 2/0/0",
			releaseCalls, len(ctx.pendingCloneCleanup), ctx.cleanupDependencies.Pending())
	}
	diagnostics := ctx.CleanupDiagnostics()
	if diagnostics.CloneCleanupHandles != 0 || diagnostics.CloneCleanupPendingReferences != 0 ||
		diagnostics.CloneCleanupRetryingHandles != 0 || diagnostics.CloneCleanupCompletedHandles != 0 {
		t.Fatalf("completed clone cleanup diagnostics = handles:%d refs:%d retrying:%d complete:%d, want 0/0/0/0",
			diagnostics.CloneCleanupHandles, diagnostics.CloneCleanupPendingReferences,
			diagnostics.CloneCleanupRetryingHandles, diagnostics.CloneCleanupCompletedHandles)
	}
}

func TestEnvironmentDeduplicatesRepeatedPendingCloneCleanupHandoff(t *testing.T) {
	env := NewEnvironment()
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial environment clone rollback failure")
		}
		return nil
	}}
	pending := pendingCloneCleanupHandleForTest(t, lease)

	env.retainPendingCloneCleanup(pending)
	env.retainPendingCloneCleanup(pending)
	if got := len(env.pendingCloneCleanup); got != 1 {
		t.Fatalf("environment queued %d duplicate handles, want 1", got)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if releaseCalls != 2 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("final state: releases=%d pending=%d, want 2/0", releaseCalls, len(env.pendingCloneCleanup))
	}
}

func TestVariableDeduplicatesRepeatedPendingCloneCleanupHandoff(t *testing.T) {
	cell := &variable{name: "item"}
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial variable clone rollback failure")
		}
		return nil
	}}
	pending := pendingCloneCleanupHandleForTest(t, lease)

	err := fmt.Errorf("first handoff: %w", pending)
	cell.retainPendingCloneCleanup(err)
	cell.retainPendingCloneCleanup(fmt.Errorf("second handoff: %w", pending))
	if got := len(cell.pendingCloneCleanup); got != 1 {
		t.Fatalf("variable queued %d duplicate handles, want 1", got)
	}
	if err := cell.retryObjectCleanup(); err != nil {
		t.Fatalf("retryObjectCleanup: %v", err)
	}
	if releaseCalls != 2 || len(cell.pendingCloneCleanup) != 0 {
		t.Fatalf("final state: releases=%d pending=%d, want 2/0", releaseCalls, len(cell.pendingCloneCleanup))
	}
}

func TestEvaluationContextClearsCloneCleanupDedupMarkerWithoutToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial clone rollback release failure")
		}
		return nil
	}}
	pending := pendingCloneCleanupHandleForTest(t, lease)

	// Simulate a retained handle whose dependency token could not be created.
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{cleanup: pending})

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if releaseCalls != 2 {
		t.Fatalf("release calls=%d, want 2", releaseCalls)
	}
	if _, retained := ctx.cloneCleanupRetained[pending]; retained {
		t.Fatal("successful cleanup left a stale nil-token deduplication marker")
	}
	if len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup queue length=%d, want 0", len(ctx.pendingCloneCleanup))
	}
}


func TestEvaluationContextRetainsVariableCloneCleanupEnqueuedDuringRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.projectEnvironment()
	child, err := NewChildEnvironmentChecked(root)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}
	if err := child.Declare("item", runtime.Long(1), false); err != nil {
		t.Fatalf("Declare item: %v", err)
	}
	cell, err := child.findVariable("item")
	if err != nil {
		t.Fatalf("find item: %v", err)
	}
	ctx.modules["variable-reentrant-clone"] = &moduleRuntime{
		module:       &ast.Module{Name: "VariableReentrantClone"},
		variables:    child,
		staticLocals: make(map[string]*Environment),
	}

	outerCalls, nestedCalls := 0, 0
	nestedRegistered := false
	var outerPending *runtime.PendingObjectReferenceCleanup
	outerLease := &reentrantCloneCleanupLease{close: func() error {
		outerCalls++
		switch outerCalls {
		case 1:
			return errors.New("outer initial rollback failure")
		case 2:
			if !nestedRegistered {
				nestedRegistered = true
				nestedLease := &reentrantCloneCleanupLease{close: func() error {
					nestedCalls++
					if nestedCalls == 1 {
						return errors.New("nested initial rollback failure")
					}
					return nil
				}}
				cell.retainPendingCloneCleanup(pendingCloneCleanupForTest(t, nestedLease))
			}
			return errors.New("outer retry failure")
		default:
			return nil
		}
	}}
	outerPending = pendingCloneCleanupHandleForTest(t, outerLease)
	cell.retainPendingCloneCleanup(outerPending)

	if err := ctx.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first context Close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if outerCalls != 2 || nestedCalls != 1 || len(cell.pendingCloneCleanup) != 2 {
		t.Fatalf("first close: outer=%d nested=%d variable queue=%d, want 2/1/2",
			outerCalls, nestedCalls, len(cell.pendingCloneCleanup))
	}
	if _, retained := cell.pendingCloneCleanupSet[outerPending]; !retained {
		t.Fatal("failed outer cleanup lost its variable deduplication marker")
	}
	environmentToken := child.contextCleanupToken
	if environmentToken == nil || environmentToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("child context token = %#v, want retry owner", environmentToken)
	}
	tokenID := environmentToken.ID()
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 1 {
		t.Fatalf("context retry token count=%d, want 1", got)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("registry invariant after reentrant variable cleanup: %v", err)
	}
	if ctx.closed || ctx.modules["variable-reentrant-clone"].variables != child || child.closeComplete.Load() {
		t.Fatal("context detached or completed child while variable cleanup remained pending")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if outerCalls != 3 || nestedCalls != 2 || len(cell.pendingCloneCleanup) != 0 {
		t.Fatalf("second close: outer=%d nested=%d variable queue=%d, want 3/2/0",
			outerCalls, nestedCalls, len(cell.pendingCloneCleanup))
	}
	if _, retained := cell.pendingCloneCleanupSet[outerPending]; retained {
		t.Fatal("successful retry retained outer variable deduplication marker")
	}
	if child.contextCleanupToken != nil || environmentToken.ID() != tokenID || environmentToken.Owner() != "" {
		t.Fatal("successful child cleanup did not complete and detach the original context token")
	}
	if !ctx.closed || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("final context state: closed=%v pending tokens=%d, want true/0",
			ctx.closed, ctx.cleanupDependencies.Pending())
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("registry invariant after successful context cleanup: %v", err)
	}
}


func TestEnvironmentCloneCleanupDiagnosticsIncludeDetachedReentrantRetry(t *testing.T) {
	env := NewEnvironment()
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial environment clone rollback failure")
		}
		handles, pending, retrying, completed, objectValues := env.cloneCleanupStatus()
		if handles != 1 || pending != 1 || retrying != 1 || completed != 0 || objectValues != 0 {
			t.Fatalf("reentrant Environment cleanup status = %d/%d/%d/%d/%d, want 1/1/1/0/0",
				handles, pending, retrying, completed, objectValues)
		}
		return nil
	}}
	pendingErr := pendingCloneCleanupForTest(t, lease)
	env.retainPendingCloneCleanup(pendingErr)

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close: %v", err)
	}
	handles, pending, retrying, completed, objectValues := env.cloneCleanupStatus()
	if handles != 0 || pending != 0 || retrying != 0 || completed != 0 || objectValues != 0 {
		t.Fatalf("completed Environment cleanup status = %d/%d/%d/%d/%d, want all zero",
			handles, pending, retrying, completed, objectValues)
	}
	if releaseCalls != 2 {
		t.Fatalf("Host cleanup calls = %d, want initial failure plus one retry", releaseCalls)
	}
}

func TestEnvironmentCloneCleanupDiagnosticsIncludeOwnedCellOutsideOrder(t *testing.T) {
	env := NewEnvironment()
	cell := &variable{name: "detached", ownerEnvironment: env}
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial detached variable clone rollback failure")
		}
		return nil
	}}
	pendingErr := pendingCloneCleanupForTest(t, lease)
	cell.retainPendingCloneCleanup(pendingErr)
	env.values["detached"] = cell

	handles, pending, retrying, completed, objectValues := env.cloneCleanupStatus()
	if handles != 1 || pending != 1 || retrying != 0 || completed != 0 || objectValues != 0 {
		t.Fatalf("detached owned-cell cleanup status = %d/%d/%d/%d/%d, want 1/1/0/0/0",
			handles, pending, retrying, completed, objectValues)
	}
	if releaseCalls != 1 {
		t.Fatalf("diagnostic snapshot invoked Host cleanup %d times, want no additional calls", releaseCalls)
	}
}


func TestEnvironmentCloseDeduplicatesCloneCleanupSharedWithOwnedVariable(t *testing.T) {
	env := NewEnvironment()
	cell := &variable{name: "shared", ownerEnvironment: env}
	env.values["shared"] = cell

	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial shared clone rollback failure")
		}
		return nil
	}}
	pendingErr := pendingCloneCleanupForTest(t, lease)

	// Model a cleanup handle observed by both the operation scope and the
	// variable that owns the affected cell. Both queues may contain the same
	// pointer, but Host cleanup must execute only once after the initial fail.
	cell.retainPendingCloneCleanup(pendingErr)
	env.retainPendingCloneCleanup(pendingErr)

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close: %v", err)
	}
	if releaseCalls != 2 {
		t.Fatalf("Host cleanup calls = %d, want 2 total (initial failure + one successful retry)", releaseCalls)
	}
	if len(cell.pendingCloneCleanup) != 0 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("shared cleanup remained queued: variable=%d environment=%d",
			len(cell.pendingCloneCleanup), len(env.pendingCloneCleanup))
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(pendingErr, &pending) || pending == nil {
		t.Fatalf("pending cleanup handle unavailable: %v", pendingErr)
	}
	if _, retained := cell.pendingCloneCleanupSet[pending]; retained {
		t.Fatal("variable retained completed shared cleanup handle")
	}
	if _, retained := env.pendingCloneCleanupSet[pending]; retained {
		t.Fatal("Environment retained completed shared cleanup handle")
	}
}


func TestEnvironmentCloseRetainsVariableCloneCleanupAfterReleasePanic(t *testing.T) {
	env := NewEnvironment()
	cell := &variable{name: "panic-retry", ownerEnvironment: env}
	env.values["panic-retry"] = cell

	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		switch releaseCalls {
		case 1:
			return errors.New("initial clone rollback failure")
		case 2:
			panic("injected Host Release panic")
		default:
			return nil
		}
	}}
	pendingErr := pendingCloneCleanupForTest(t, lease)
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(pendingErr, &pending) || pending == nil {
		t.Fatalf("pending cleanup handle unavailable: %v", pendingErr)
	}
	cell.retainPendingCloneCleanup(pendingErr)

	firstErr := env.Close()
	if firstErr == nil {
		t.Fatal("first Environment Close should report the recovered Host panic")
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment marked close complete while Variable cleanup remained pending")
	}
	if len(cell.pendingCloneCleanup) != 1 || cell.pendingCloneCleanup[0] != pending {
		t.Fatalf("Variable did not retain the original pending handle after panic: %#v", cell.pendingCloneCleanup)
	}
	if _, retained := cell.pendingCloneCleanupSet[pending]; !retained {
		t.Fatal("Variable lost its deduplication marker after Host panic")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("second Environment Close should retry successfully: %v", err)
	}
	if releaseCalls != 3 {
		t.Fatalf("Host Release calls = %d, want 3 (initial failure, panic, successful retry)", releaseCalls)
	}
	if !env.closeComplete.Load() || len(cell.pendingCloneCleanup) != 0 {
		t.Fatalf("final state: closeComplete=%v pending=%d, want true/0", env.closeComplete.Load(), len(cell.pendingCloneCleanup))
	}
	if _, retained := cell.pendingCloneCleanupSet[pending]; retained {
		t.Fatal("successful retry retained the completed cleanup marker")
	}
}
