package interpreter

import (
	"errors"
	"fmt"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"strings"
	"testing"
)

// Source: internal/interpreter/context_cleanup_cross_queue_dependency_test.go
var (
	errCrossQueueCloneRollback = errors.New("cross-queue clone rollback failed once")
)

type crossQueueCloneState struct {
	attempts int
}

type crossQueueCloneLease struct {
	state *crossQueueCloneState
}

func (l *crossQueueCloneLease) Close() error {
	l.state.attempts++
	// Attempt 1 is the clone transaction's rollback release; failing it is what
	// registers a PendingObjectReferenceCleanup. Attempt 2 is that pending
	// cleanup's first Retry, which must also fail so the queue survives one
	// Close cycle. Attempt 3 drains it.
	if l.state.attempts < 3 {
		return errCrossQueueCloneRollback
	}
	return nil
}

type crossQueueCloneOwner struct {
	state *crossQueueCloneState
}

func (o *crossQueueCloneOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &crossQueueCloneLease{state: o.state}, errors.New("injected partial clone retain failure")
}

type crossQueueCloseObject struct {
	state    *crossQueueCloseState
	failWith error
}

// crossQueueCloseState is shared by every reference produced by
// CloneAutomationObjectReference so the owning Environment's copy observes the
// same closed/attempts bookkeeping as the value handed to Declare.
type crossQueueCloseState struct {
	attempts int
	closed   bool
}

func (o *crossQueueCloseObject) VBATypeName() string { return "CrossQueueCleanupObject" }

// closeAttempts and isClosed tolerate a never-cloned receiver so a missed
// cleanup reports an assertion message instead of panicking on a nil state.
func (o *crossQueueCloseObject) closeAttempts() int {
	if o == nil || o.state == nil {
		return 0
	}
	return o.state.attempts
}

func (o *crossQueueCloseObject) isClosed() bool {
	if o == nil || o.state == nil {
		return false
	}
	return o.state.closed
}

func (o *crossQueueCloseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	if o.state == nil {
		o.state = &crossQueueCloseState{}
	}
	return &crossQueueCloseObject{state: o.state, failWith: o.failWith}, nil
}

func (o *crossQueueCloseObject) Close() error {
	if o.state == nil {
		o.state = &crossQueueCloseState{}
	}
	if o.state.closed {
		return nil
	}
	o.state.attempts++
	if o.state.attempts == 1 && o.failWith != nil {
		return o.failWith
	}
	o.state.closed = true
	return nil
}

func TestCloneRollbackFailureBlocksVariantAndProcedureFrameQueues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	cloneState := &crossQueueCloneState{}

	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&crossQueueCloneOwner{state: cloneState}))
	if cloneErr == nil {
		t.Fatal("clone error = nil, want partial retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	if cloneState.attempts != 1 {
		t.Fatalf("initial clone rollback attempts = %d, want 1", cloneState.attempts)
	}
	ctx.retainPendingCloneCleanup(pending)

	variantObject := &crossQueueCloseObject{}
	variantEntry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, variantObject))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, variantEntry)

	frameObject := &crossQueueCloseObject{}
	frame := NewEnvironment()
	if err := frame.Declare("owned", ownedLValueCleanupValue(t, frameObject), false); err != nil {
		t.Fatalf("declare frame object: %v", err)
	}
	if err := ctx.retainPendingFrameCleanup(frame); err != nil {
		t.Fatalf("retain frame cleanup: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, errCrossQueueCloneRollback) {
		t.Fatalf("first Close error = %v, want clone rollback failure", firstErr)
	}
	if variantObject.closeAttempts() != 0 || frameObject.closeAttempts() != 0 {
		t.Fatalf("dependent queues ran before clone rollback recovered: Variant attempts=%d frame attempts=%d",
			variantObject.closeAttempts(), frameObject.closeAttempts())
	}
	if len(ctx.pendingCloneCleanup) != 1 || len(ctx.pendingVariantCleanup) != 1 || len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("blocked queues were not retained: clone=%d variant=%d frame=%d",
			len(ctx.pendingCloneCleanup), len(ctx.pendingVariantCleanup), len(ctx.pendingFrameCleanup))
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("Variant token count while blocked = %d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerProcedureFrame); got != 1 {
		t.Fatalf("frame token count while blocked = %d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain queues in dependency order: %v", err)
	}
	if cloneState.attempts != 3 {
		t.Fatalf("clone rollback attempts = %d, want 3", cloneState.attempts)
	}
	if variantObject.closeAttempts() != 1 || !variantObject.isClosed() {
		t.Fatalf("Variant cleanup attempts=%d closed=%v, want 1/true", variantObject.closeAttempts(), variantObject.isClosed())
	}
	if frameObject.closeAttempts() != 1 || !frameObject.isClosed() {
		t.Fatalf("frame cleanup attempts=%d closed=%v, want 1/true", frameObject.closeAttempts(), frameObject.isClosed())
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final context state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestCloneRollbackQueueRetainsOwnershipWhenDependencyTokenRegistrationIsExhausted(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = &CleanupDependencyRegistry{
		nextID:         ^uint64(0),
		exhausted:      true,
		pending:        make(map[uint64]*CleanupDependencyToken),
		pendingByOwner: make(map[string]int),
	}
	state := &crossQueueCloneState{}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&crossQueueCloneOwner{state: state}))
	if cloneErr == nil {
		t.Fatal("clone error = nil, want partial retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 1 || ctx.pendingCloneCleanup[0].token != nil {
		t.Fatalf("Clone Rollback fallback entry = %+v, want one queue entry without token", ctx.pendingCloneCleanup)
	}
	if blockers := ctx.cleanupPhaseBlockers(cleanupPhaseVariant); len(blockers) == 0 {
		t.Fatal("queue-only Clone Rollback did not block Variant phase")
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, errCrossQueueCloneRollback) {
		t.Fatalf("first Close error = %v, want injected Clone Rollback failure", firstErr)
	}
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("failed Clone Rollback queue length = %d, want 1", len(ctx.pendingCloneCleanup))
	}
	if ctx.closed {
		t.Fatal("context closed while queue-only Clone Rollback remained")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry queue-only Clone Rollback: %v", err)
	}
	if len(ctx.pendingCloneCleanup) != 0 || !ctx.closed {
		t.Fatalf("final state: Clone Rollback queue=%d closed=%v, want 0/true",
			len(ctx.pendingCloneCleanup), ctx.closed)
	}
}


type dependencyOrderedCleanup struct {
	attempts int
	failures int
}

func (c *dependencyOrderedCleanup) close() error {
	c.attempts++
	if c.failures > 0 {
		c.failures--
		return errors.New("injected dependent cleanup failure")
	}
	return nil
}

func TestContextCloseEnforcesEnumeratorDependenciesWhenLeaseIsRetainedFirst(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &dependencyOrderedCleanup{}
	firstEnumerator := &dependencyOrderedCleanup{failures: 1}
	secondEnumerator := &dependencyOrderedCleanup{}

	// Exercise the less common handoff order: a lease enters the retry queue
	// before the enumerators that still use it.
	ctx.retainPendingHostLeaseCleanup(lease.close)
	ctx.retainPendingEnumeratorCleanup(firstEnumerator.close)
	ctx.retainPendingEnumeratorCleanup(secondEnumerator.close)

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the failed enumerator cleanup")
	}
	if firstEnumerator.attempts != 1 || secondEnumerator.attempts != 1 {
		t.Fatalf("first pass enumerator attempts = %d/%d, want 1/1", firstEnumerator.attempts, secondEnumerator.attempts)
	}
	if lease.attempts != 0 {
		t.Fatalf("Host lease released while a dependent enumerator remained pending: attempts=%d", lease.attempts)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 1 {
		t.Fatalf("pending Host lease tokens=%d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry enumerator then release lease: %v", err)
	}
	if firstEnumerator.attempts != 2 || secondEnumerator.attempts != 1 || lease.attempts != 1 {
		t.Fatalf("final cleanup attempts enumerators=%d/%d lease=%d, want 2/1/1",
			firstEnumerator.attempts, secondEnumerator.attempts, lease.attempts)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("dependency registry invariant after teardown: %v", err)
	}
}

func TestContextCloseLinksEnumeratorsToLeaseRetainedAfterEnumerator(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	enumerator := &dependencyOrderedCleanup{failures: 1}
	lease := &dependencyOrderedCleanup{}

	ctx.retainPendingEnumeratorCleanup(enumerator.close)
	ctx.retainPendingHostLeaseCleanup(lease.close)

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report enumerator cleanup failure")
	}
	if lease.attempts != 0 {
		t.Fatalf("lease release ran despite later lease handoff dependency: attempts=%d", lease.attempts)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if enumerator.attempts != 2 || lease.attempts != 1 {
		t.Fatalf("cleanup attempts enumerator=%d lease=%d, want 2/1", enumerator.attempts, lease.attempts)
	}
}


func TestContextCleanupDiagnosticsExposeLiveEnumeratorLeaseEdges(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	// The enumerator depends on the lease, so the lease is only attempted after
	// the enumerator succeeds. Injecting a lease failure here would need a third
	// Close and would not change the edge being asserted.
	lease := &dependencyOrderedCleanup{}
	enumerator := &dependencyOrderedCleanup{failures: 1}
	ctx.retainPendingHostLeaseCleanup(lease.close)
	ctx.retainPendingEnumeratorCleanup(enumerator.close)

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.DependencyEdges) != 1 {
		t.Fatalf("dependency edge count=%d, want 1; diagnostics=%+v", len(diagnostics.DependencyEdges), diagnostics)
	}
	edge := diagnostics.DependencyEdges[0]
	if edge.DependentOwner != cleanupOwnerEnumerator || edge.PrerequisiteOwner != cleanupOwnerHostLease {
		t.Fatalf("unexpected dependency edge owners: %+v", edge)
	}
	if edge.DependentID == 0 || edge.PrerequisiteID == 0 || edge.DependentID == edge.PrerequisiteID {
		t.Fatalf("invalid dependency edge token IDs: %+v", edge)
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("Close should retain injected cleanup failures")
	}
	after := ctx.CleanupDiagnostics()
	if len(after.DependencyEdges) != 1 {
		t.Fatalf("edge should remain while dependent cleanup is pending: %+v", after.DependencyEdges)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if got := ctx.CleanupDiagnostics().DependencyEdges; len(got) != 0 {
		t.Fatalf("completed cleanup left stale dependency edges: %+v", got)
	}
}

// Source: internal/interpreter/context_cleanup_dependency_order_test.go
func TestContextCloseRetriesEnumeratorBeforeReleasingDependentHostLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	enumeratorFailure := errors.New("temporary Host enumerator close failure")
	var order []string
	enumeratorAttempts := 0
	leaseAttempts := 0

	// Register the lease first to exercise the reverse acquisition order:
	// the enumerator is acquired later and must close before its backing lease.
	ctx.retainPendingHostLeaseCleanup(func() error {
		order = append(order, "lease")
		leaseAttempts++
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error {
		order = append(order, "enumerator")
		enumeratorAttempts++
		if enumeratorAttempts == 1 {
			return enumeratorFailure
		}
		return nil
	})

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.DependencyEdges) != 1 {
		t.Fatalf("pending cleanup dependency edges = %d, want 1: %+v", len(diagnostics.DependencyEdges), diagnostics.DependencyEdges)
	}
	edge := diagnostics.DependencyEdges[0]
	if edge.DependentOwner != cleanupOwnerEnumerator || edge.PrerequisiteOwner != cleanupOwnerHostLease {
		t.Fatalf("cleanup dependency = %+v, want enumerator before Host lease", edge)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, enumeratorFailure) || !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Context.Close = %v, want enumerator failure and pending-cleanup sentinel", firstErr)
	}
	if want := []string{"enumerator"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("first cleanup order = %v, want %v; dependent Host lease must remain held", order, want)
	}
	if enumeratorAttempts != 1 || leaseAttempts != 0 {
		t.Fatalf("first cleanup attempts: enumerator=%d lease=%d, want 1/0", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnumerator); got != 1 {
		t.Fatalf("pending enumerator tokens = %d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 1 {
		t.Fatalf("pending Host lease tokens = %d, want 1", got)
	}

	order = nil
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should retry enumerator then release Host lease: %v", err)
	}
	if want := []string{"enumerator", "lease"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", order, want)
	}
	if enumeratorAttempts != 2 || leaseAttempts != 1 {
		t.Fatalf("final cleanup attempts: enumerator=%d lease=%d, want 2/1", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup dependency tokens after successful Close = %d, want 0", got)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry invariant after Close: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context lifecycle after successful retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
}

func TestContextCloseLinksEnumeratorAndLaterHostLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	enumeratorFailure := errors.New("temporary Host enumerator close failure")
	var order []string
	enumeratorAttempts := 0
	leaseAttempts := 0

	// Exercise the opposite acquisition order: the enumerator exists before
	// its provider transfers the backing Host lease into the Context.
	ctx.retainPendingEnumeratorCleanup(func() error {
		order = append(order, "enumerator")
		enumeratorAttempts++
		if enumeratorAttempts == 1 {
			return enumeratorFailure
		}
		return nil
	})
	ctx.retainPendingHostLeaseCleanup(func() error {
		order = append(order, "lease")
		leaseAttempts++
		return nil
	})

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.DependencyEdges) != 1 {
		t.Fatalf("pending cleanup dependency edges = %d, want 1: %+v", len(diagnostics.DependencyEdges), diagnostics.DependencyEdges)
	}
	edge := diagnostics.DependencyEdges[0]
	if edge.DependentOwner != cleanupOwnerEnumerator || edge.PrerequisiteOwner != cleanupOwnerHostLease {
		t.Fatalf("cleanup dependency = %+v, want enumerator before Host lease", edge)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, enumeratorFailure) || !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Context.Close = %v, want enumerator failure and pending-cleanup sentinel", firstErr)
	}
	if want := []string{"enumerator"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("first cleanup order = %v, want %v; dependent Host lease must remain held", order, want)
	}
	if enumeratorAttempts != 1 || leaseAttempts != 0 {
		t.Fatalf("first cleanup attempts: enumerator=%d lease=%d, want 1/0", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnumerator); got != 1 {
		t.Fatalf("pending enumerator tokens = %d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 1 {
		t.Fatalf("pending Host lease tokens = %d, want 1", got)
	}

	order = nil
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should retry enumerator then release Host lease: %v", err)
	}
	if want := []string{"enumerator", "lease"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", order, want)
	}
	if enumeratorAttempts != 2 || leaseAttempts != 1 {
		t.Fatalf("final cleanup attempts: enumerator=%d lease=%d, want 2/1", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup dependency tokens after successful Close = %d, want 0", got)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry invariant after Close: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context lifecycle after successful retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
}

// Source: internal/interpreter/context_cleanup_handoff_dependency_test.go
type cleanupHandoffParentState struct {
	attempts int
}

type cleanupHandoffParentObject struct {
	state *cleanupHandoffParentState
}

func (o *cleanupHandoffParentObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &cleanupHandoffParentObject{state: o.state}, nil
}

func (o *cleanupHandoffParentObject) Close() error {
	o.state.attempts++
	return nil
}

type cleanupHandoffState struct {
	context      *EvaluationContext
	callbackRuns int
	closeRuns    int
}

type cleanupHandoffObject struct {
	state *cleanupHandoffState
}

func (o *cleanupHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &cleanupHandoffObject{state: o.state}, nil
}

func (o *cleanupHandoffObject) Close() error {
	o.state.closeRuns++
	if o.state.closeRuns == 1 {
		o.state.context.retainPendingHostLeaseCleanup(func() error {
			o.state.callbackRuns++
			return nil
		})
	}
	return nil
}

func TestEvaluationContextCloseDefersParentEnvironmentsAfterStaticCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	rootState := &cleanupHandoffParentState{}
	moduleState := &cleanupHandoffParentState{}

	root := NewEnvironment()
	if err := root.Declare("rootOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("moduleOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: moduleState}), false); err != nil {
		t.Fatal(err)
	}
	staticEnvironment := NewChildEnvironment(moduleVariables)
	handoff := &cleanupHandoffState{context: ctx}
	if err := staticEnvironment.Declare("staticOwned", runtime.ObjectValue(&cleanupHandoffObject{state: handoff}), false); err != nil {
		t.Fatal(err)
	}
	laterStaticState := &cleanupHandoffParentState{}
	laterStaticEnvironment := NewChildEnvironment(moduleVariables)
	if err := laterStaticEnvironment.Declare("laterStaticOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: laterStaticState}), false); err != nil {
		t.Fatal(err)
	}

	ctx.rootVariables = root
	ctx.Variables = root
	ctx.modules["probe"] = &moduleRuntime{
		module:       &ast.Module{Name: "HandoffProbe"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"aWorker": staticEnvironment, "zLater": laterStaticEnvironment},
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the cleanup obligation handed off by Static Release")
	}
	if handoff.closeRuns != 1 || handoff.callbackRuns != 0 {
		t.Fatalf("handoff state after first Close: object Close=%d callback=%d, want 1/0", handoff.closeRuns, handoff.callbackRuns)
	}
	if moduleState.attempts != 0 || rootState.attempts != 0 {
		t.Fatalf("parent resources released before handed-off cleanup: module=%d root=%d", moduleState.attempts, rootState.attempts)
	}
	if laterStaticState.attempts != 0 || ctx.modules["probe"].staticLocals["zLater"] != laterStaticEnvironment {
		t.Fatal("later Static scope was closed after an earlier Static Release handed off new cleanup work")
	}
	if ctx.modules["probe"].variables != moduleVariables || ctx.rootVariables != root {
		t.Fatal("parent Environment registrations were discarded while callback work remained pending")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain callback and release parents: %v", err)
	}
	if handoff.callbackRuns != 1 || moduleState.attempts != 1 || rootState.attempts != 1 || laterStaticState.attempts != 1 {
		t.Fatalf("final cleanup counts: callback=%d laterStatic=%d module=%d root=%d, want 1/1/1/1", handoff.callbackRuns, laterStaticState.attempts, moduleState.attempts, rootState.attempts)
	}
	if !ctx.closed {
		t.Fatal("context did not close after callback handoff was drained")
	}
}

// Source: internal/interpreter/context_cleanup_late_phase_enqueue_test.go
func TestEvaluationContextCloseRetainsFrameEnqueuedByRootEnvironmentCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lateCalls := 0
	lateFrame := NewEnvironment()
	if err := lateFrame.Declare("late", runtime.ObjectValue(&teardownReentrantObject{calls: &lateCalls}), false); err != nil {
		t.Fatalf("declare late activation object: %v", err)
	}

	if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
		onClose: func() {
			ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, lateFrame)
		},
	}), false); err != nil {
		t.Fatalf("declare root cleanup trigger: %v", err)
	}

	// Root/current environments are closed after the pending-frame phase.
	// A callback here therefore registers work in a phase that has already
	// passed; Close must retain it and leave the context retryable.
	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want deferred teardown obligation", err)
	}
	if lateCalls != 0 {
		t.Fatalf("late activation Release calls during first Close = %d, want 0", lateCalls)
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: pending frames=%d closed=%v closing=%v",
			len(ctx.pendingFrameCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain late activation: %v", err)
	}
	if lateCalls != 1 || len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: late Releases=%d pending frames=%d closed=%v",
			lateCalls, len(ctx.pendingFrameCleanup), ctx.closed)
	}
}

func TestEvaluationContextCloseRetainsEarlierPhaseObligationsEnqueuedByRootCleanup(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, *int)
		pending func(*EvaluationContext) int
	}{
		{
			name: "Host lease",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error {
					(*calls)++
					return nil
				}))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingHostLeaseCleanup) },
		},
		{
			name: "enumerator",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error {
					(*calls)++
					return nil
				}))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingEnumeratorCleanup) },
		},
		{
			name: "rejected transaction",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
					(*calls)++
					return nil
				}))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingTransactionCleanup) },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			cleanupCalls := 0
			if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
				onClose: func() { test.enqueue(ctx, &cleanupCalls) },
			}), false); err != nil {
				t.Fatalf("declare root cleanup trigger: %v", err)
			}

			// Root environment cleanup runs after these queues have already
			// been drained. The newly registered obligation must survive the
			// first Close and execute on a later retry, never inline.
			err := ctx.Close()
			if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
				t.Fatalf("first Close error = %v, want deferred teardown obligation", err)
			}
			if got := test.pending(ctx); got != 1 {
				t.Fatalf("pending obligations after first Close = %d, want 1", got)
			}
			if cleanupCalls != 0 || ctx.closed || !ctx.closing {
				t.Fatalf("after first Close: cleanup calls=%d closed=%v closing=%v",
					cleanupCalls, ctx.closed, ctx.closing)
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("second Close should drain deferred obligation: %v", err)
			}
			if cleanupCalls != 1 || test.pending(ctx) != 0 || !ctx.closed {
				t.Fatalf("after retry: cleanup calls=%d pending=%d closed=%v",
					cleanupCalls, test.pending(ctx), ctx.closed)
			}
		})
	}
}

func TestEvaluationContextCloseRetainsVariantAndLValueObligationsEnqueuedByRootCleanup(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, *int)
		pending func(*EvaluationContext) int
	}{
		{
			name: "Variant",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
					ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{calls: calls})))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingVariantCleanup) },
		},
		{
			name: "persistent LValue",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup,
					ctx.trackLValueCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{calls: calls})))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingLValueCleanup) },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			cleanupCalls := 0
			if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
				onClose: func() { test.enqueue(ctx, &cleanupCalls) },
			}), false); err != nil {
				t.Fatalf("declare root cleanup trigger: %v", err)
			}

			err := ctx.Close()
			if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
				t.Fatalf("first Close error = %v, want deferred cleanup obligation", err)
			}
			if cleanupCalls != 0 || test.pending(ctx) != 1 || ctx.closed || !ctx.closing {
				t.Fatalf("after first Close: calls=%d pending=%d closed=%v closing=%v",
					cleanupCalls, test.pending(ctx), ctx.closed, ctx.closing)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
			if cleanupCalls != 1 || test.pending(ctx) != 0 || !ctx.closed {
				t.Fatalf("after retry: calls=%d pending=%d closed=%v",
					cleanupCalls, test.pending(ctx), ctx.closed)
			}
		})
	}
}

type lateCloneCleanupObject struct {
	calls int
}

func (o *lateCloneCleanupObject) Close() error {
	o.calls++
	if o.calls == 1 {
		return errors.New("injected partial clone cleanup failure")
	}
	return nil
}

type lateCloneCleanupSource struct {
	partial runtime.Object
	cloneErr error
}

func (s *lateCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return s.partial, s.cloneErr
}

func TestEvaluationContextCloseRetainsCloneCleanupEnqueuedByRootCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	partial := &lateCloneCleanupObject{}
	cloneFailure := errors.New("injected partial clone failure")
	if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
		onClose: func() {
			_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&lateCloneCleanupSource{
				partial: partial,
				cloneErr: cloneFailure,
			}))
			var pending *runtime.PendingObjectReferenceCleanup
			if !errors.As(cloneErr, &pending) {
				t.Errorf("clone error = %v, want PendingObjectReferenceCleanup", cloneErr)
				return
			}
			ctx.retainPendingCloneCleanup(pending)
		},
	}), false); err != nil {
		t.Fatalf("declare root cleanup trigger: %v", err)
	}

	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want deferred clone cleanup obligation", err)
	}
	if partial.calls != 1 || len(ctx.pendingCloneCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: partial releases=%d pending=%d closed=%v closing=%v",
			partial.calls, len(ctx.pendingCloneCleanup), ctx.closed, ctx.closing)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry clone cleanup: %v", err)
	}
	if partial.calls != 2 || len(ctx.pendingCloneCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: partial releases=%d pending=%d closed=%v",
			partial.calls, len(ctx.pendingCloneCleanup), ctx.closed)
	}
}

// Source: internal/interpreter/context_cleanup_owner_handoff_test.go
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

// Source: internal/interpreter/context_cleanup_panic_token_history_test.go
func TestTrackedCleanupObligationRecordsPanicAndCompletesSameTokenOnRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	panicValue := errors.New("injected cleanup panic")
	attempts := 0

	cleanup := ctx.trackCleanupObligation("test:panic-retry", func() error {
		attempts++
		if attempts == 1 {
			panic(panicValue)
		}
		return nil
	})

	before := ctx.cleanupDependencies.PendingTokens()
	if len(before) != 1 || before[0].Owner != "test:panic-retry" {
		t.Fatalf("initial token snapshot = %#v, want one token owned by test:panic-retry", before)
	}
	tokenID := before[0].ID

	firstErr := cleanup()
	if firstErr == nil || !strings.Contains(firstErr.Error(), panicValue.Error()) {
		t.Fatalf("first cleanup error = %v, want recovered panic containing %q", firstErr, panicValue)
	}
	afterPanic := ctx.cleanupDependencies.PendingTokens()
	if len(afterPanic) != 1 || afterPanic[0].ID != tokenID || afterPanic[0].Owner != "test:panic-retry" {
		t.Fatalf("panic changed pending token identity/owner: before=%#v after=%#v", before, afterPanic)
	}

	events := ctx.cleanupDependencies.Events()
	if len(events) != 2 {
		t.Fatalf("events after panic = %#v, want registration and failure", events)
	}
	failure := events[1]
	if failure.Action != "cleanup-failed" || failure.TokenID != tokenID ||
		failure.FromOwner != "test:panic-retry" || !strings.Contains(failure.Error, panicValue.Error()) {
		t.Fatalf("panic failure event = %#v, want failure for token %d", failure, tokenID)
	}

	if err := cleanup(); err != nil {
		t.Fatalf("retry cleanup: %v", err)
	}
	if attempts != 2 || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("retry state: attempts=%d pending=%d, want 2/0", attempts, ctx.cleanupDependencies.Pending())
	}
	finalEvents := ctx.cleanupDependencies.Events()
	if len(finalEvents) != 3 || finalEvents[2].Action != "completed" ||
		finalEvents[2].TokenID != tokenID || finalEvents[2].FromOwner != "test:panic-retry" {
		t.Fatalf("completion history = %#v, want completion of original token %d", finalEvents, tokenID)
	}
}

// Source: internal/interpreter/context_cleanup_queue_handoff_test.go
func TestEvaluationContextCloseDefersEarlierQueueWorkRegisteredByLaterPhase(t *testing.T) {
    tests := []struct {
        name string
        seed func(*EvaluationContext, *int, *int)
        wantEarlier string
    }{
        {
            name: "enumerator callback registers Host lease cleanup",
            seed: func(ctx *EvaluationContext, enumeratorRuns, earlierRuns *int) {
                ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error {
                    *enumeratorRuns++
                    ctx.retainPendingHostLeaseCleanup(func() error {
                        *earlierRuns++
                        return nil
                    })
                    return nil
                }))
            },
            wantEarlier: "Host lease",
        },
        {
            name: "transaction callback registers enumerator cleanup",
            seed: func(ctx *EvaluationContext, transactionRuns, earlierRuns *int) {
                ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
                    *transactionRuns++
                    ctx.retainPendingEnumeratorCleanup(func() error {
                        *earlierRuns++
                        return nil
                    })
                    return nil
                }))
            },
            wantEarlier: "enumerator",
        },
    }

    for _, test := range tests {
        t.Run(test.name, func(t *testing.T) {
            ctx := NewEvaluationContext(semantic.ModuleOptions{})
            laterRuns := 0
            earlierRuns := 0
            test.seed(ctx, &laterRuns, &earlierRuns)

            err := ctx.Close()
            if !errors.Is(err, ErrHostCleanupPending) {
                t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
            }
            if laterRuns != 1 || earlierRuns != 0 {
                t.Fatalf("first Close callback counts: later=%d earlier=%d, want 1/0", laterRuns, earlierRuns)
            }
            if ctx.closed {
                t.Fatal("context closed while an earlier-phase obligation remained pending")
            }

            if err := ctx.Close(); err != nil {
                t.Fatalf("second Close should drain earlier-phase work and finish: %v", err)
            }
            if laterRuns != 1 || earlierRuns != 1 {
                t.Fatalf("final callback counts: later=%d earlier=%d, want 1/1", laterRuns, earlierRuns)
            }
            if !ctx.closed {
                t.Fatal("context did not close after the handed-off earlier-phase work drained")
            }
        })
    }
}

func TestEvaluationContextCloseStopsAfterFrameCallbackRegistersHostLease(t *testing.T) {
    ctx := NewEvaluationContext(semantic.ModuleOptions{})
    state := &cleanupHandoffState{context: ctx}
    frame := NewEnvironment()
    if err := frame.Declare("frameOwned", runtime.ObjectValue(&cleanupHandoffObject{state: state}), false); err != nil {
        t.Fatal(err)
    }
    ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, frame)

    err := ctx.Close()
    if !errors.Is(err, ErrHostCleanupPending) {
        t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
    }
    if state.closeRuns != 1 || state.callbackRuns != 0 {
        t.Fatalf("frame callback counts after first Close: release=%d host=%d, want 1/0", state.closeRuns, state.callbackRuns)
    }
    if len(ctx.pendingHostLeaseCleanup) != 1 {
        t.Fatalf("pending Host lease callbacks = %d, want 1", len(ctx.pendingHostLeaseCleanup))
    }
    if ctx.closed {
        t.Fatal("context closed while frame callback had transferred a Host lease obligation")
    }

    if err := ctx.Close(); err != nil {
        t.Fatalf("second Close should drain Host lease and finish teardown: %v", err)
    }
    if state.closeRuns != 1 || state.callbackRuns != 1 {
        t.Fatalf("final callback counts: release=%d host=%d, want 1/1", state.closeRuns, state.callbackRuns)
    }
    if !ctx.closed {
        t.Fatal("context did not close after Host lease cleanup")
    }
}

func TestEvaluationContextCloseStopsVariantAndLValueBackEdges(t *testing.T) {
    tests := []struct {
        name string
        enqueue func(*EvaluationContext, runtime.Variant)
    }{
        {
            name: "Variant callback registers Host lease",
            enqueue: func(ctx *EvaluationContext, value runtime.Variant) {
                ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, ctx.trackVariantCleanup(value))
            },
        },
        {
            name: "LValue callback registers Host lease",
            enqueue: func(ctx *EvaluationContext, value runtime.Variant) {
                ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, ctx.trackLValueCleanup(value))
            },
        },
    }

    for _, test := range tests {
        t.Run(test.name, func(t *testing.T) {
            ctx := NewEvaluationContext(semantic.ModuleOptions{})
            state := &cleanupHandoffState{context: ctx}
            test.enqueue(ctx, ownedLValueCleanupValue(t, &cleanupHandoffObject{state: state}))

            err := ctx.Close()
            if !errors.Is(err, ErrHostCleanupPending) {
                t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
            }
            if state.closeRuns != 1 || state.callbackRuns != 0 {
                t.Fatalf("first Close counts: object release=%d lease=%d, want 1/0", state.closeRuns, state.callbackRuns)
            }
            if len(ctx.pendingHostLeaseCleanup) != 1 || ctx.closed {
                t.Fatalf("Host lease queue=%d context.closed=%v; want 1/false", len(ctx.pendingHostLeaseCleanup), ctx.closed)
            }

            if err := ctx.Close(); err != nil {
                t.Fatalf("second Close should drain Host lease and finish: %v", err)
            }
            if state.closeRuns != 1 || state.callbackRuns != 1 || !ctx.closed {
                t.Fatalf("final state: release=%d lease=%d closed=%v, want 1/1/true", state.closeRuns, state.callbackRuns, ctx.closed)
            }
        })
    }
}

func TestEvaluationContextCloseStopsCloneRetryWhenReleaseRegistersHostLease(t *testing.T) {
    ctx := NewEvaluationContext(semantic.ModuleOptions{})
    state, source := newPartialCloneCleanupSource()
    state.context = ctx

    if _, err := ctx.cloneOwnedObjectReferences(source); !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
        t.Fatalf("initial clone error = %v, want clone and rollback Release errors", err)
    }
    if len(ctx.pendingCloneCleanup) != 1 {
        t.Fatalf("pending Clone cleanup handles = %d, want 1", len(ctx.pendingCloneCleanup))
    }

    err := ctx.Close()
    if !errors.Is(err, ErrHostCleanupPending) {
        t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
    }
    if state.attempts != 2 || len(ctx.pendingHostLeaseCleanup) != 1 {
        t.Fatalf("after Clone retry: Release attempts=%d pending Host leases=%d, want 2/1", state.attempts, len(ctx.pendingHostLeaseCleanup))
    }
    if ctx.closed {
        t.Fatal("context closed while Clone retry had registered a Host lease")
    }

    if err := ctx.Close(); err != nil {
        t.Fatalf("second Close should drain Host lease and finish: %v", err)
    }
    if state.attempts != 2 || len(ctx.pendingCloneCleanup) != 0 || len(ctx.pendingHostLeaseCleanup) != 0 || !ctx.closed {
        t.Fatalf("final state: releases=%d Clone=%d Host=%d closed=%v, want 2/0/0/true", state.attempts, len(ctx.pendingCloneCleanup), len(ctx.pendingHostLeaseCleanup), ctx.closed)
    }
}

type lvalueToFrameHandoffObject struct { context *EvaluationContext; frame *Environment; closeRuns *int }

func (o *lvalueToFrameHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &lvalueToFrameHandoffObject{context: o.context, frame: o.frame, closeRuns: o.closeRuns}, nil
}

func (o *lvalueToFrameHandoffObject) Close() error {
	*o.closeRuns++
	o.context.pendingFrameCleanup = append(o.context.pendingFrameCleanup, o.frame)
	return nil
}

func TestEvaluationContextCloseDefersFrameRegisteredByLValueCleanup(t *testing.T) {
 ctx := NewEvaluationContext(semantic.ModuleOptions{})
 frame := NewEnvironment()
 closeRuns := 0
 value := ownedLValueCleanupValue(t, &lvalueToFrameHandoffObject{context:ctx, frame:frame, closeRuns:&closeRuns})
 ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, ctx.trackLValueCleanup(value))
 if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) { t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err) }
 if closeRuns != 1 || len(ctx.pendingFrameCleanup) != 1 || frame.closed { t.Fatalf("after first Close: callback=%d frame queue=%d frame.closed=%v, want 1/1/false", closeRuns, len(ctx.pendingFrameCleanup), frame.closed) }
 if ctx.closed { t.Fatal("context closed while LValue callback handed off a Frame obligation") }
 if err := ctx.Close(); err != nil { t.Fatalf("second Close: %v", err) }
 if closeRuns != 1 || len(ctx.pendingFrameCleanup) != 0 || !frame.closed || !ctx.closed { t.Fatalf("final state: callback=%d frame queue=%d frame.closed=%v context.closed=%v", closeRuns, len(ctx.pendingFrameCleanup), frame.closed, ctx.closed) }
}

// Source: internal/interpreter/context_cleanup_queue_token_identity_test.go
func TestCleanupDiagnosticsDetectsSwappedQueueTokenOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	hostToken, err := ctx.cleanupDependencies.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	enumeratorToken, err := ctx.cleanupDependencies.Register(cleanupOwnerEnumerator)
	if err != nil {
		t.Fatal(err)
	}

	// Keep aggregate queue and owner counts balanced while deliberately
	// attaching each obligation to the other queue.
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil }, token: enumeratorToken,
	})
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil }, token: hostToken,
	})

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueMismatches) != 0 {
		t.Fatalf("aggregate queue counts unexpectedly mismatch: %+v", diagnostics.QueueMismatches)
	}
	if len(diagnostics.QueueTokenMismatches) != 2 {
		t.Fatalf("queue token mismatches = %d, want 2: %+v", len(diagnostics.QueueTokenMismatches), diagnostics.QueueTokenMismatches)
	}
	for _, mismatch := range diagnostics.QueueTokenMismatches {
		if mismatch.Reason != "token owner does not match queue owner" {
			t.Fatalf("unexpected mismatch: %+v", mismatch)
		}
		if mismatch.TokenID == 0 || mismatch.ExpectedOwner == "" || mismatch.RegisteredOwner == "" {
			t.Fatalf("mismatch lacks token ownership details: %+v", mismatch)
		}
	}
}

func TestCleanupDiagnosticsRejectsForeignRegistryTokenWithCollidingID(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	localToken, err := ctx.cleanupDependencies.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	foreignRegistry := NewCleanupDependencyRegistry()
	foreignToken, err := foreignRegistry.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	if localToken.ID() != foreignToken.ID() {
		t.Fatalf("test requires colliding IDs: local=%d foreign=%d", localToken.ID(), foreignToken.ID())
	}

	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil }, token: foreignToken,
	})
	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueTokenMismatches) != 1 {
		t.Fatalf("queue token mismatches = %d, want 1: %+v", len(diagnostics.QueueTokenMismatches), diagnostics.QueueTokenMismatches)
	}
	mismatch := diagnostics.QueueTokenMismatches[0]
	if mismatch.Reason != "token belongs to a different context registry" {
		t.Fatalf("unexpected mismatch: %+v", mismatch)
	}
	if mismatch.TokenID != localToken.ID() || mismatch.RegisteredOwner != cleanupOwnerHostLease {
		t.Fatalf("foreign token identity details were not preserved: %+v", mismatch)
	}
}


func TestCleanupDiagnosticsReportsMissingQueueToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil },
	})

	diagnostics := ctx.CleanupDiagnostics()
	if diagnostics.QueueUntrackedEntries["host-lease"] != 1 {
		t.Fatalf("untracked host lease entries = %d, want 1", diagnostics.QueueUntrackedEntries["host-lease"])
	}
	if len(diagnostics.QueueTokenMismatches) != 1 {
		t.Fatalf("queue token mismatches = %d, want 1: %+v", len(diagnostics.QueueTokenMismatches), diagnostics.QueueTokenMismatches)
	}
	mismatch := diagnostics.QueueTokenMismatches[0]
	if mismatch.Queue != "host-lease" || mismatch.EntryIndex != 0 || mismatch.Reason != "missing token" {
		t.Fatalf("unexpected missing-token diagnostic: %+v", mismatch)
	}
}

func TestCleanupDiagnosticsDetectsDuplicateQueueTokenAttachment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	entry := trackedCleanupObligation{cleanup: func() error { return nil }, token: token}
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, entry, entry)

	diagnostics := ctx.CleanupDiagnostics()
	foundDuplicate := false
	for _, mismatch := range diagnostics.QueueTokenMismatches {
		if mismatch.Queue == "host-lease" && mismatch.EntryIndex == 1 &&
			mismatch.TokenID == token.ID() && mismatch.Reason == "token is also attached to queue host-lease" {
			foundDuplicate = true
			break
		}
	}
	if !foundDuplicate {
		t.Fatalf("duplicate queue attachment was not diagnosed: %+v", diagnostics.QueueTokenMismatches)
	}
}


func TestEvaluationContextDoesNotRequeueCompletedCloneCleanupFromStaleError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state, source := newPartialCloneCleanupSource()
	_, cloneErr := runtime.CloneOwnedObjectReferences(source)
	if !errors.Is(cloneErr, errPartialCloneForEnvironment) || !errors.Is(cloneErr, errPartialCloneRelease) {
		t.Fatalf("clone error = %v, want partial clone and rollback Release errors", cloneErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error %T (%v) does not contain pending cleanup", cloneErr, cloneErr)
	}
	if state.attempts != 1 {
		t.Fatalf("initial Release attempts = %d, want 1", state.attempts)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("external owner retry: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("pending status after external retry = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}

	// The original clone error may still be propagated after another owner
	// has completed its cleanup handle. The context must not create a new
	// queue entry or dependency token for that discharged obligation.
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 0 || len(ctx.cloneCleanupRetained) != 0 {
		t.Fatalf("completed cleanup was retained: queue=%d set=%d, want 0/0",
			len(ctx.pendingCloneCleanup), len(ctx.cloneCleanupRetained))
	}
	if ctx.cleanupDependencies != nil && ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("completed cleanup created %d dependency tokens, want 0", ctx.cleanupDependencies.Pending())
	}
	if state.attempts != 2 {
		t.Fatalf("Release attempts after stale handoff = %d, want exactly 2", state.attempts)
	}
}


type contextInFlightCloneCleanupLease struct {
	calls int
	entered chan struct{}
	release chan struct{}
}

func (lease *contextInFlightCloneCleanupLease) Close() error {
	lease.calls++
	if lease.calls == 1 {
		return errors.New("initial clone rollback release failure")
	}
	if lease.calls == 2 {
		close(lease.entered)
		<-lease.release
	}
	return nil
}

type contextInFlightCloneCleanupOwner struct {
	lease *contextInFlightCloneCleanupLease
}

func (owner *contextInFlightCloneCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected partial retain failure")
}

func TestEvaluationContextRetainsInFlightCloneCleanupHandoff(t *testing.T) {
	lease := &contextInFlightCloneCleanupLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&contextInFlightCloneCleanupOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want partial retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error %T (%v) does not contain pending cleanup", cloneErr, cloneErr)
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- pending.Retry() }()
	<-lease.entered
	if count, retrying, complete := pending.Status(); count != 1 || !retrying || complete {
		t.Fatalf("pending Status during external retry = (%d, %t, %t), want (1, true, false)", count, retrying, complete)
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 1 || len(ctx.cloneCleanupRetained) != 1 {
		t.Fatalf("in-flight handoff queue/set = %d/%d, want 1/1",
			len(ctx.pendingCloneCleanup), len(ctx.cloneCleanupRetained))
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 1 {
		t.Fatalf("clone rollback dependency tokens = %d, want 1", got)
	}

	// Close races the still-active external retry. It must retain the same
	// queue entry and token rather than completing the obligation prematurely.
	closeErr := ctx.Close()
	if !errors.Is(closeErr, runtime.ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("context Close during external retry = %v, want ErrObjectReferenceReleaseInProgress", closeErr)
	}
	if len(ctx.pendingCloneCleanup) != 1 || len(ctx.cloneCleanupRetained) != 1 {
		t.Fatalf("in-flight cleanup lost after Close attempt: queue/set=%d/%d, want 1/1",
			len(ctx.pendingCloneCleanup), len(ctx.cloneCleanupRetained))
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 1 {
		t.Fatalf("clone rollback tokens after in-flight Close = %d, want 1", got)
	}
	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueTokenMismatches) != 0 || len(diagnostics.QueueMismatches) != 0 {
		t.Fatalf("queue/token diagnostics after in-flight Close = queue=%+v token=%+v, want no mismatches",
			diagnostics.QueueMismatches, diagnostics.QueueTokenMismatches)
	}

	close(lease.release)
	if err := <-retryDone; err != nil {
		t.Fatalf("external in-flight Retry: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("pending Status after external retry = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should discharge transferred completed handle: %v", err)
	}
	if len(ctx.pendingCloneCleanup) != 0 || len(ctx.cloneCleanupRetained) != 0 {
		t.Fatalf("context retained clone cleanup after Close: queue/set=%d/%d, want 0/0",
			len(ctx.pendingCloneCleanup), len(ctx.cloneCleanupRetained))
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup dependency tokens after Close = %d, want 0", got)
	}
	if lease.calls != 2 {
		t.Fatalf("clone rollback Release calls = %d, want exactly 2", lease.calls)
	}
}

// Source: internal/interpreter/context_cleanup_reentrant_registration_test.go
type reentrantCleanupRegistrationState struct {
	ctx          *EvaluationContext
	attempts     int
	registered   bool
	variant      *crossQueueCloseObject
	frameObject  *crossQueueCloseObject
	frame        *Environment
	registerErr  error
}

type reentrantCleanupRegistrationLease struct {
	state *reentrantCleanupRegistrationState
}

func (l *reentrantCleanupRegistrationLease) Close() error {
	l.state.attempts++
	if l.state.attempts == 1 {
		return errors.New("injected first rollback release failure")
	}
	if l.state.registered {
		return nil
	}
	l.state.registered = true

	l.state.variant = &crossQueueCloseObject{}
	// The Variant queue only releases references the retained graph actually
	// owns, so acquire an owned reference instead of a bare ObjectValue.
	ownedVariant, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(l.state.variant))
	if cloneErr != nil {
		l.state.registerErr = cloneErr
		return cloneErr
	}
	entry := l.state.ctx.trackVariantCleanup(ownedVariant)
	l.state.ctx.pendingVariantCleanup = append(l.state.ctx.pendingVariantCleanup, entry)

	l.state.frameObject = &crossQueueCloseObject{}
	l.state.frame = NewEnvironment()
	ownedFrameObject, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(l.state.frameObject))
	if cloneErr != nil {
		l.state.registerErr = cloneErr
		return cloneErr
	}
	if err := l.state.frame.Declare("late", ownedFrameObject, false); err != nil {
		l.state.registerErr = err
		return err
	}
	l.state.registerErr = l.state.ctx.retainPendingFrameCleanup(l.state.frame)
	return l.state.registerErr
}

type reentrantCleanupRegistrationOwner struct {
	state *reentrantCleanupRegistrationState
}

func (o *reentrantCleanupRegistrationOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &reentrantCleanupRegistrationLease{state: o.state}, errors.New("injected partial clone retain failure")
}

func TestCloneRollbackRecoveryDrainsFreshVariantAndFrameRegistrations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &reentrantCleanupRegistrationState{ctx: ctx}

	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&reentrantCleanupRegistrationOwner{state: state}))
	if cloneErr == nil {
		t.Fatal("clone error = nil, want partial retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	ctx.retainPendingCloneCleanup(pending)

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should recover Clone Rollback and drain freshly registered work: %v", err)
	}
	if state.registerErr != nil {
		t.Fatalf("reentrant cleanup registration failed: %v", state.registerErr)
	}
	if state.attempts != 2 {
		t.Fatalf("rollback release attempts=%d, want 2", state.attempts)
	}
	if !state.registered || state.variant == nil || state.frame == nil || state.frameObject == nil {
		t.Fatal("Clone Rollback callback did not register both dependent cleanup classes")
	}
	if state.variant.state.attempts != 1 || !state.variant.state.closed {
		t.Fatalf("fresh Variant cleanup attempts=%d closed=%v, want 1/true",
			state.variant.state.attempts, state.variant.state.closed)
	}
	if state.frameObject.state.attempts != 1 || !state.frameObject.state.closed {
		t.Fatalf("fresh Procedure Frame cleanup attempts=%d closed=%v, want 1/true",
			state.frameObject.state.attempts, state.frameObject.state.closed)
	}
	if state.frame.contextCleanupToken != nil {
		t.Fatal("successfully closed fresh frame retained its cleanup token")
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


type phaseReentrantCloseObject struct {
	crossQueueCloseObject
	onClose func() error
}

func (o *phaseReentrantCloseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	if o.state == nil {
		o.state = &crossQueueCloseState{}
	}
	clone := &phaseReentrantCloseObject{onClose: o.onClose}
	clone.state = o.state
	clone.failWith = o.failWith
	return clone, nil
}

func (o *phaseReentrantCloseObject) Close() error {
	if o.state == nil {
		o.state = &crossQueueCloseState{}
	}
	if o.state.closed {
		return nil
	}
	o.state.attempts++
	if o.onClose != nil {
		if err := o.onClose(); err != nil {
			return err
		}
	}
	o.state.closed = true
	return nil
}

func TestVariantAndFrameCallbacksRegisterLaterCleanupPhases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var frame *Environment
	var frameObject, lvalueObject *phaseReentrantCloseObject
	var registerErr error

	frameObject = &phaseReentrantCloseObject{}
	frameObject.onClose = func() error {
		lvalueObject = &phaseReentrantCloseObject{}
		entry := ctx.trackLValueCleanup(ownedLValueCleanupValue(t, lvalueObject))
		ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, entry)
		return nil
	}
	frame = NewEnvironment()
	if err := frame.Declare("frame-owned", ownedLValueCleanupValue(t, frameObject), false); err != nil {
		t.Fatalf("declare frame object: %v", err)
	}

	variantObject := &phaseReentrantCloseObject{}
	variantObject.onClose = func() error {
		registerErr = ctx.retainPendingFrameCleanup(frame)
		return registerErr
	}
	variantEntry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, variantObject))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, variantEntry)

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should drain Variant -> Frame -> LValue registrations in phase order: %v", err)
	}
	if registerErr != nil {
		t.Fatalf("Variant callback could not register frame cleanup: %v", registerErr)
	}
	if variantObject.state.attempts != 1 || !variantObject.state.closed {
		t.Fatalf("Variant callback attempts=%d closed=%v, want 1/true", variantObject.state.attempts, variantObject.state.closed)
	}
	if frameObject.state.attempts != 1 || !frameObject.state.closed {
		t.Fatalf("Frame callback attempts=%d closed=%v, want 1/true", frameObject.state.attempts, frameObject.state.closed)
	}
	if lvalueObject == nil || lvalueObject.state.attempts != 1 || !lvalueObject.state.closed {
		t.Fatalf("LValue registered from frame callback was not drained: object=%+v", lvalueObject)
	}
	if frame.contextCleanupToken != nil {
		t.Fatal("successfully closed frame retained its cleanup token")
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantCallbackSamePhaseRegistrationIsRetainedForNextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nested *phaseReentrantCloseObject
	outer := &phaseReentrantCloseObject{}
	outer.onClose = func() error {
		nested = &phaseReentrantCloseObject{}
		entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, nested))
		ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)
		return nil
	}
	entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, outer))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want retryable cleanup-pending error", firstErr)
	}
	if outer.state.attempts != 1 || !outer.state.closed {
		t.Fatalf("outer Variant attempts=%d closed=%v, want 1/true", outer.state.attempts, outer.state.closed)
	}
	if nested == nil || nested.state.attempts != 0 || nested.state.closed {
		t.Fatalf("same-phase Variant ran in detached batch unexpectedly: %+v", nested)
	}
	if len(ctx.pendingVariantCleanup) != 1 || ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 1 {
		t.Fatalf("new Variant obligation was not retained: queue=%d tokens=%d",
			len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant))
	}
	if ctx.closed {
		t.Fatal("context closed while same-phase cleanup remained queued")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain retained same-phase Variant: %v", err)
	}
	if nested.state.attempts != 1 || !nested.state.closed {
		t.Fatalf("nested Variant attempts=%d closed=%v, want 1/true", nested.state.attempts, nested.state.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantCallbackFailureRetainsOldAndNewCleanupObligations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	injectedErr := errors.New("outer Variant cleanup failed after registering nested work")
	var nested *phaseReentrantCloseObject
	registered := false
	outer := &phaseReentrantCloseObject{}
	outer.onClose = func() error {
		if !registered {
			registered = true
			nested = &phaseReentrantCloseObject{}
			entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, nested))
			ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)
			return injectedErr
		}
		return nil
	}
	outerEntry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, outer))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, outerEntry)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, injectedErr) {
		t.Fatalf("first Close error = %v, want injected outer cleanup failure", firstErr)
	}
	if outer.state.attempts != 1 || outer.state.closed {
		t.Fatalf("outer after failed cleanup: attempts=%d closed=%v, want 1/false", outer.state.attempts, outer.state.closed)
	}
	if nested == nil || nested.state.attempts != 0 || nested.state.closed {
		t.Fatalf("nested Variant should remain queued: %+v", nested)
	}
	if len(ctx.pendingVariantCleanup) != 2 || ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 2 {
		t.Fatalf("failed and newly registered obligations not both retained: queue=%d tokens=%d",
			len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant))
	}
	if ctx.closed {
		t.Fatal("context closed while failed and newly registered Variant obligations remain")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry both retained obligations: %v", err)
	}
	if outer.state.attempts != 2 || !outer.state.closed {
		t.Fatalf("outer retry: attempts=%d closed=%v, want 2/true", outer.state.attempts, outer.state.closed)
	}
	if nested.state.attempts != 1 || !nested.state.closed {
		t.Fatalf("nested cleanup: attempts=%d closed=%v, want 1/true", nested.state.attempts, nested.state.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantCallbackPanicRetainsFailedAndReentrantCleanupObligations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nested *phaseReentrantCloseObject
	panicked := false
	outer := &phaseReentrantCloseObject{}
	outer.onClose = func() error {
		if !panicked {
			panicked = true
			nested = &phaseReentrantCloseObject{}
			entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, nested))
			ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)
			panic("injected Variant cleanup panic")
		}
		return nil
	}
	entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, outer))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)

	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close error = nil, want recovered cleanup panic")
	}
	if outer.state.attempts != 1 || outer.state.closed {
		t.Fatalf("outer after panic: attempts=%d closed=%v, want 1/false", outer.state.attempts, outer.state.closed)
	}
	if nested == nil || nested.state.attempts != 0 || nested.state.closed {
		t.Fatalf("nested Variant should remain queued after panic: %+v", nested)
	}
	if len(ctx.pendingVariantCleanup) != 2 || ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 2 {
		t.Fatalf("panic path lost an obligation: queue=%d tokens=%d",
			len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant))
	}
	if ctx.closed {
		t.Fatal("context closed while panic and reentrant obligations remain")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry both obligations after panic: %v", err)
	}
	if outer.state.attempts != 2 || !outer.state.closed {
		t.Fatalf("outer retry: attempts=%d closed=%v, want 2/true", outer.state.attempts, outer.state.closed)
	}
	if nested.state.attempts != 1 || !nested.state.closed {
		t.Fatalf("nested cleanup: attempts=%d closed=%v, want 1/true", nested.state.attempts, nested.state.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantQueueRetainsOwnershipWhenDependencyTokenRegistrationIsExhausted(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = &CleanupDependencyRegistry{
		nextID:         ^uint64(0),
		exhausted:      true,
		pending:        make(map[uint64]*CleanupDependencyToken),
		pendingByOwner: make(map[string]int),
	}
	object := &phaseReentrantCloseObject{}
	entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, object))
	if entry.token != nil {
		t.Fatal("tracked Variant unexpectedly received a token from an exhausted registry")
	}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)

	if blockers := ctx.cleanupPhaseBlockers(cleanupPhaseProcedureFrame); len(blockers) == 0 {
		t.Fatal("pending queue-only Variant did not block Procedure Frame phase")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should release queue-owned Variant despite diagnostic token exhaustion: %v", err)
	}
	if object.state.attempts != 1 || !object.state.closed {
		t.Fatalf("Variant cleanup attempts=%d closed=%v, want 1/true", object.state.attempts, object.state.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: registry pending=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestCleanupQueuesRetainOwnershipWhenDependencyTokenRegistrationIsExhausted(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*EvaluationContext, *int) error
	}{
		{
			name: "host lease",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				ctx.retainPendingHostLeaseCleanup(func() error { *attempts++; return nil })
				return nil
			},
		},
		{
			name: "enumerator",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				ctx.retainPendingEnumeratorCleanup(func() error { *attempts++; return nil })
				return nil
			},
		},
		{
			name: "transaction",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				return ctx.RetainHostArgumentTransactionCleanup(func() error { *attempts++; return nil })
			},
		},
		{
			name: "persistent lvalue",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				object := &crossQueueCloseObject{}
				entry := ctx.trackLValueCleanup(ownedLValueCleanupValue(t, object))
				ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, entry)
				return nil
			},
		},
		{
			name: "procedure frame",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				frame := NewEnvironment()
				if err := frame.Declare("owned", ownedLValueCleanupValue(t, &crossQueueCloseObject{}), false); err != nil {
					return err
				}
				err := ctx.retainPendingFrameCleanup(frame)
				if !errors.Is(err, ErrCleanupDependencyIDExhausted) {
					return fmt.Errorf("retain frame error = %v, want token ID exhaustion", err)
				}
				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.cleanupDependencies = &CleanupDependencyRegistry{
				nextID:         ^uint64(0),
				exhausted:      true,
				pending:        make(map[uint64]*CleanupDependencyToken),
				pendingByOwner: make(map[string]int),
			}
			attempts := 0
			if err := tt.setup(ctx, &attempts); err != nil {
				t.Fatalf("setup cleanup obligation: %v", err)
			}
			if !ctx.hasPendingCleanupObligations() {
				t.Fatal("queue-owned cleanup obligation was not reported as pending")
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("Close should drain queue-owned cleanup without tokens: %v", err)
			}
			if tt.name != "persistent lvalue" && tt.name != "procedure frame" && attempts != 1 {
				t.Fatalf("cleanup callback attempts = %d, want 1", attempts)
			}
			if !ctx.closed || ctx.cleanupDependencies.Pending() != 0 {
				t.Fatalf("final state: closed=%v pending tokens=%d, want true/0",
					ctx.closed, ctx.cleanupDependencies.Pending())
			}
		})
	}
}


// TestCloseCallbackCannotReenterStaticReset verifies that a cleanup callback
// cannot begin module Static teardown while the outer Close owns the lifecycle.
func TestCloseCallbackCannotReenterStaticReset(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nestedErr error
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup,
		ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error {
			nestedErr = ctx.ResetAllModuleStaticLocals()
			return nil
		}),
	)

	if err := ctx.Close(); err != nil {
		t.Fatalf("outer Close should complete after rejected nested reset: %v", err)
	}
	if !errors.Is(nestedErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("nested Static reset error=%v, want Close-reentrant sentinel", nestedErr)
	}
	if !ctx.closed || ctx.moduleStaticResetActive {
		t.Fatalf("lifecycle state after outer Close: closed=%v resetActive=%v", ctx.closed, ctx.moduleStaticResetActive)
	}
	if ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup tokens=%d, want 0", ctx.cleanupDependencies.Pending())
	}
}

// TestStaticEnvironmentReleaseCannotReenterClose verifies that an Environment
// Release callback cannot close the context while Static reset owns teardown.
func TestStaticEnvironmentReleaseCannotReenterClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nestedErr error
	object := &phaseReentrantCloseObject{}
	object.onClose = func() error {
		nestedErr = ctx.Close()
		return nil
	}
	environment := NewEnvironment()
	if err := environment.Declare("owned", ownedLValueCleanupValue(t, object), false); err != nil {
		t.Fatalf("declare Static-owned object: %v", err)
	}
	ctx.modules["reentrantstatic"] = &moduleRuntime{
		module: &ast.Module{Name: "ReentrantStatic"},
		staticLocals: map[string]*Environment{"worker": environment},
	}

	if err := ctx.ResetModuleStaticLocals("ReentrantStatic"); err != nil {
		t.Fatalf("Static reset should complete after rejected nested Close: %v", err)
	}
	if !errors.Is(nestedErr, ErrModuleStaticResetInProgress) {
		t.Fatalf("nested Close error=%v, want Static-reset-in-progress sentinel", nestedErr)
	}
	if !object.state.closed || object.state.attempts != 1 {
		t.Fatalf("Static-owned object attempts=%d closed=%v, want 1/true", object.state.attempts, object.state.closed)
	}
	if ctx.closed || ctx.moduleStaticResetActive {
		t.Fatalf("lifecycle state after Static reset: closed=%v resetActive=%v", ctx.closed, ctx.moduleStaticResetActive)
	}
	if _, exists := ctx.modules["reentrantstatic"].staticLocals["worker"]; exists {
		t.Fatal("successfully reset Static environment remains registered")
	}
}


// TestStaticResetRetainsEnvironmentsRegisteredByReleaseCallbacks exercises
// both reset entry points when a successful Release callback registers a new
// Static Environment after the current pass has snapshotted its keys.
func TestStaticResetRetainsEnvironmentsRegisteredByReleaseCallbacks(t *testing.T) {
	resetters := []struct {
		name string
		reset func(*EvaluationContext) error
	}{
		{
			name: "module",
			reset: func(ctx *EvaluationContext) error {
				return ctx.ResetModuleStaticLocals("ReentrantStatic")
			},
		},
		{
			name: "all",
			reset: func(ctx *EvaluationContext) error {
				return ctx.ResetAllModuleStaticLocals()
			},
		},
	}

	for _, resetter := range resetters {
		t.Run(resetter.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			module := &moduleRuntime{
				module: &ast.Module{Name: "ReentrantStatic"},
				staticLocals: make(map[string]*Environment),
			}
			ctx.modules["reentrantstatic"] = module

			lateObject := &phaseReentrantCloseObject{}
			lateEnvironment := NewEnvironment()
			if err := lateEnvironment.Declare("late-owned", ownedLValueCleanupValue(t, lateObject), false); err != nil {
				t.Fatalf("declare late Static object: %v", err)
			}

			earlyObject := &phaseReentrantCloseObject{}
			earlyObject.onClose = func() error {
				module.staticLocals["early"] = lateEnvironment
				return nil
			}
			earlyEnvironment := NewEnvironment()
			if err := earlyEnvironment.Declare("early-owned", ownedLValueCleanupValue(t, earlyObject), false); err != nil {
				t.Fatalf("declare early Static object: %v", err)
			}
			module.staticLocals["early"] = earlyEnvironment

			firstErr := resetter.reset(ctx)
			if !errors.Is(firstErr, ErrModuleStaticCleanupPending) {
				t.Fatalf("first reset error=%v, want Static-cleanup-pending", firstErr)
			}
			if earlyObject.state.attempts != 1 || !earlyObject.state.closed {
				t.Fatalf("early object attempts=%d closed=%v, want 1/true", earlyObject.state.attempts, earlyObject.state.closed)
			}
			if lateObject.state.attempts != 0 || lateObject.state.closed {
				t.Fatalf("late object ran in first pass: attempts=%d closed=%v", lateObject.state.attempts, lateObject.state.closed)
			}
			if module.staticLocals["early"] != lateEnvironment {
				t.Fatal("replacement Static environment registered by Release callback was lost")
			}

			if err := resetter.reset(ctx); err != nil {
				t.Fatalf("second reset should converge: %v", err)
			}
			if earlyObject.state.attempts != 1 || !earlyObject.state.closed {
				t.Fatalf("early object was released more than once: attempts=%d", earlyObject.state.attempts)
			}
			if lateObject.state.attempts != 1 || !lateObject.state.closed {
				t.Fatalf("late object attempts=%d closed=%v, want 1/true", lateObject.state.attempts, lateObject.state.closed)
			}
			if len(module.staticLocals) != 0 {
				t.Fatalf("Static environments remain after retry: %d", len(module.staticLocals))
			}
		})
	}
}


// TestStaticResetHandsOffWhenReleaseRegistersContextCleanup ensures a Release
// callback can transfer a new cleanup obligation without allowing the reset
// pass to continue tearing down dependent Static environments.
func TestStaticResetHandsOffWhenReleaseRegistersContextCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &moduleRuntime{
		module: &ast.Module{Name: "ReentrantStatic"},
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["reentrantstatic"] = module

	leaseAttempts := 0
	earlyObject := &phaseReentrantCloseObject{}
	earlyObject.onClose = func() error {
		entry := ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error {
			leaseAttempts++
			return nil
		})
		ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, entry)
		return nil
	}
	earlyEnvironment := NewEnvironment()
	if err := earlyEnvironment.Declare("early-owned", ownedLValueCleanupValue(t, earlyObject), false); err != nil {
		t.Fatalf("declare early Static object: %v", err)
	}

	laterObject := &phaseReentrantCloseObject{}
	laterEnvironment := NewEnvironment()
	if err := laterEnvironment.Declare("later-owned", ownedLValueCleanupValue(t, laterObject), false); err != nil {
		t.Fatalf("declare later Static object: %v", err)
	}
	module.staticLocals["early"] = earlyEnvironment
	module.staticLocals["later"] = laterEnvironment

	resetErr := ctx.ResetModuleStaticLocals("ReentrantStatic")
	if !errors.Is(resetErr, ErrHostCleanupPending) || !errors.Is(resetErr, ErrModuleStaticCleanupPending) {
		t.Fatalf("reset error=%v, want both Host and Static cleanup pending", resetErr)
	}
	if earlyObject.state.attempts != 1 || !earlyObject.state.closed {
		t.Fatalf("early object attempts=%d closed=%v, want 1/true", earlyObject.state.attempts, earlyObject.state.closed)
	}
	if laterObject.state.attempts != 0 || laterObject.state.closed {
		t.Fatalf("later Static environment was released after handoff: attempts=%d closed=%v", laterObject.state.attempts, laterObject.state.closed)
	}
	if module.staticLocals["later"] != laterEnvironment {
		t.Fatal("dependent Static environment was not retained for Close")
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host Lease cleanup=%d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should drain handed-off cleanup and remaining Static environment: %v", err)
	}
	if leaseAttempts != 1 {
		t.Fatalf("handed-off Host Lease attempts=%d, want 1", leaseAttempts)
	}
	if laterObject.state.attempts != 1 || !laterObject.state.closed {
		t.Fatalf("later object attempts=%d closed=%v, want 1/true", laterObject.state.attempts, laterObject.state.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v", ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


// TestResetModuleStaticLocalsDoesNotReleaseOtherModules verifies that the
// module-scoped reset leaves independently owned Static scopes in other
// modules untouched; the all-modules reset must subsequently release them.
func TestResetModuleStaticLocalsDoesNotReleaseOtherModules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleA := &moduleRuntime{module: &ast.Module{Name: "ModuleA"}, staticLocals: make(map[string]*Environment)}
	moduleB := &moduleRuntime{module: &ast.Module{Name: "ModuleB"}, staticLocals: make(map[string]*Environment)}
	ctx.modules["modulea"] = moduleA
	ctx.modules["moduleb"] = moduleB

	objectA := &phaseReentrantCloseObject{}
	envA := NewEnvironment()
	if err := envA.Declare("owned", ownedLValueCleanupValue(t, objectA), false); err != nil {
		t.Fatal(err)
	}
	objectB := &phaseReentrantCloseObject{}
	envB := NewEnvironment()
	if err := envB.Declare("owned", ownedLValueCleanupValue(t, objectB), false); err != nil {
		t.Fatal(err)
	}
	moduleA.staticLocals["worker"] = envA
	moduleB.staticLocals["worker"] = envB

	if err := ctx.ResetModuleStaticLocals("MODULEA"); err != nil {
		t.Fatalf("ResetModuleStaticLocals(ModuleA): %v", err)
	}
	if objectA.state.attempts != 1 || !objectA.state.closed {
		t.Fatalf("ModuleA object attempts=%d closed=%v, want 1/true", objectA.state.attempts, objectA.state.closed)
	}
	if objectB.state.attempts != 0 || objectB.state.closed {
		t.Fatalf("module-scoped reset touched ModuleB: attempts=%d closed=%v", objectB.state.attempts, objectB.state.closed)
	}
	if moduleB.staticLocals["worker"] != envB {
		t.Fatal("module-scoped reset removed another module's Static environment")
	}
	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("ResetAllModuleStaticLocals: %v", err)
	}
	if objectA.state.attempts != 1 {
		t.Fatalf("ModuleA object was released again: attempts=%d", objectA.state.attempts)
	}
	if objectB.state.attempts != 1 || !objectB.state.closed {
		t.Fatalf("ModuleB object attempts=%d closed=%v, want 1/true", objectB.state.attempts, objectB.state.closed)
	}
}

// TestResetModuleStaticLocalsRemovesSharedEnvironmentAliases closes a shared
// Environment once and removes every module alias to that same ownership unit.
func TestResetModuleStaticLocalsRemovesSharedEnvironmentAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleA := &moduleRuntime{module: &ast.Module{Name: "ModuleA"}, staticLocals: make(map[string]*Environment)}
	moduleB := &moduleRuntime{module: &ast.Module{Name: "ModuleB"}, staticLocals: make(map[string]*Environment)}
	ctx.modules["modulea"] = moduleA
	ctx.modules["moduleb"] = moduleB

	object := &phaseReentrantCloseObject{}
	shared := NewEnvironment()
	if err := shared.Declare("owned", ownedLValueCleanupValue(t, object), false); err != nil {
		t.Fatal(err)
	}
	moduleA.staticLocals["worker-a"] = shared
	moduleB.staticLocals["worker-b"] = shared

	if err := ctx.ResetModuleStaticLocals("ModuleA"); err != nil {
		t.Fatalf("ResetModuleStaticLocals(ModuleA): %v", err)
	}
	if object.state.attempts != 1 || !object.state.closed {
		t.Fatalf("shared object attempts=%d closed=%v, want 1/true", object.state.attempts, object.state.closed)
	}
	if len(moduleA.staticLocals) != 0 || len(moduleB.staticLocals) != 0 {
		t.Fatalf("shared aliases remain after release: ModuleA=%d ModuleB=%d", len(moduleA.staticLocals), len(moduleB.staticLocals))
	}
	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("ResetAllModuleStaticLocals after shared alias removal: %v", err)
	}
	if object.state.attempts != 1 {
		t.Fatalf("shared object was released more than once: attempts=%d", object.state.attempts)
	}
}


// TestSharedStaticEnvironmentFailureRetainsAliasesAcrossModules verifies that
// a failed release keeps every alias registered, and retrying through another
// module alias completes the one shared ownership unit exactly once.
func TestSharedStaticEnvironmentFailureRetainsAliasesAcrossModules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleA := &moduleRuntime{module: &ast.Module{Name: "ModuleA"}, staticLocals: make(map[string]*Environment)}
	moduleB := &moduleRuntime{module: &ast.Module{Name: "ModuleB"}, staticLocals: make(map[string]*Environment)}
	ctx.modules["modulea"] = moduleA
	ctx.modules["moduleb"] = moduleB

	object := &phaseReentrantCloseObject{}
	attempts := 0
	object.onClose = func() error {
		attempts++
		if attempts == 1 {
			return errors.New("injected Static release failure")
		}
		return nil
	}
	shared := NewEnvironment()
	if err := shared.Declare("owned", ownedLValueCleanupValue(t, object), false); err != nil {
		t.Fatal(err)
	}
	moduleA.staticLocals["worker-a"] = shared
	moduleB.staticLocals["worker-b"] = shared

	firstErr := ctx.ResetModuleStaticLocals("ModuleA")
	if !errors.Is(firstErr, ErrModuleStaticCleanupPending) {
		t.Fatalf("first reset error=%v, want Static-cleanup-pending", firstErr)
	}
	if object.state.attempts != 1 || object.state.closed {
		t.Fatalf("failed release state: attempts=%d closed=%v, want 1/false", object.state.attempts, object.state.closed)
	}
	if moduleA.staticLocals["worker-a"] != shared || moduleB.staticLocals["worker-b"] != shared {
		t.Fatal("failed shared Environment release did not retain every module alias")
	}

	if err := ctx.ResetModuleStaticLocals("ModuleB"); err != nil {
		t.Fatalf("retry through ModuleB alias: %v", err)
	}
	if object.state.attempts != 2 || !object.state.closed {
		t.Fatalf("retried release state: attempts=%d closed=%v, want 2/true", object.state.attempts, object.state.closed)
	}
	if len(moduleA.staticLocals) != 0 || len(moduleB.staticLocals) != 0 {
		t.Fatalf("aliases remain after successful retry: ModuleA=%d ModuleB=%d", len(moduleA.staticLocals), len(moduleB.staticLocals))
	}
	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("global reset after shared release: %v", err)
	}
	if object.state.attempts != 2 {
		t.Fatalf("successful shared release was repeated: attempts=%d", object.state.attempts)
	}
}


// TestDuplicateModuleRegistrationPreservesExistingStaticOwnership verifies
// that a rejected same-name registration cannot replace the live module
// runtime or orphan its procedure Static Environment.
func TestDuplicateModuleRegistrationPreservesExistingStaticOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	original := &ast.Module{
		Name: "StableModule",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "OriginalWorker"},
		},
	}
	if err := ctx.RegisterModule(original); err != nil {
		t.Fatalf("register original module: %v", err)
	}
	moduleState := ctx.modules["stablemodule"]
	if moduleState == nil {
		t.Fatal("original module runtime was not registered")
	}
	procedure := moduleState.procedures["originalworker"]
	if procedure == nil {
		t.Fatal("original procedure was not registered")
	}

	object := &phaseReentrantCloseObject{}
	staticEnvironment := NewChildEnvironment(moduleState.variables)
	if err := staticEnvironment.Declare("owned", ownedLValueCleanupValue(t, object), false); err != nil {
		t.Fatal(err)
	}
	moduleState.staticLocals = map[string]*Environment{"originalworker": staticEnvironment}

	replacement := &ast.Module{
		Name: "STABLEMODULE",
			Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "ReplacementWorker"},
		},
	}
	if err := ctx.RegisterModule(replacement); !errors.Is(err, ErrDuplicateProcedure) {
		t.Fatalf("duplicate registration error = %v, want ErrDuplicateProcedure", err)
	}
	if ctx.modules["stablemodule"] != moduleState {
		t.Fatal("duplicate registration replaced the original module runtime")
	}
	if moduleState.procedures["originalworker"] != procedure {
		t.Fatal("duplicate registration changed the original procedure registry")
	}
	if _, exists := moduleState.procedures["replacementworker"]; exists {
		t.Fatal("rejected replacement procedure was published")
	}
	if moduleState.staticLocals["originalworker"] != staticEnvironment {
		t.Fatal("duplicate registration orphaned the original Static Environment")
	}
	if object.state.attempts != 0 || object.state.closed {
		t.Fatalf("duplicate registration unexpectedly released Static object: attempts=%d closed=%v", object.state.attempts, object.state.closed)
	}

	if err := ctx.ResetModuleStaticLocals("StableModule"); err != nil {
		t.Fatalf("reset original module Static storage: %v", err)
	}
	if object.state.attempts != 1 || !object.state.closed {
		t.Fatalf("original Static object attempts=%d closed=%v, want 1/true", object.state.attempts, object.state.closed)
	}
}

// Source: internal/interpreter/context_cleanup_reentrant_variant_frame_test.go
type teardownReentrantObject struct {
	onClose func()
	calls   *int
}

func (o *teardownReentrantObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &teardownReentrantObject{onClose: o.onClose, calls: o.calls}, nil
}

func (o *teardownReentrantObject) Close() error {
	if o.calls != nil {
		*o.calls++
	}
	if o.onClose != nil {
		callback := o.onClose
		o.onClose = nil
		callback()
	}
	return nil
}

func TestEvaluationContextCloseRetainsVariantRegisteredDuringVariantCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lateCalls := 0
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
		ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{
			onClose: func() {
				ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
					ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{calls: &lateCalls})))
			},
		})),
	)

	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("initial Variant cleanup tokens=%d, want 1", got)
	}
	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want retained teardown obligation", err)
	}
	if lateCalls != 0 {
		t.Fatalf("late Variant Release calls during first Close = %d, want 0 (new batch is deferred)", lateCalls)
	}
	if len(ctx.pendingVariantCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: pending variants=%d closed=%v closing=%v", len(ctx.pendingVariantCleanup), ctx.closed, ctx.closing)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("Variant cleanup tokens after reentrant enqueue=%d, want 1 (the original was released; only the deferred batch remains)", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if lateCalls != 1 || len(ctx.pendingVariantCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: late Releases=%d pending=%d closed=%v", lateCalls, len(ctx.pendingVariantCleanup), ctx.closed)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 0 {
		t.Fatalf("Variant cleanup tokens after retry=%d, want 0", got)
	}
}

func TestEvaluationContextCloseRetainsFrameRegisteredDuringFrameCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lateCalls := 0
	lateFrame := NewEnvironment()
	if err := lateFrame.Declare("late", runtime.ObjectValue(&teardownReentrantObject{calls: &lateCalls}), false); err != nil {
		t.Fatal(err)
	}

	frame := NewEnvironment()
	if err := frame.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
		onClose: func() {
			ctx.retainPendingFrameCleanup(lateFrame)
		},
	}), false); err != nil {
		t.Fatal(err)
	}
	ctx.retainPendingFrameCleanup(frame)

	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want retained frame obligation", err)
	}
	if lateCalls != 0 {
		t.Fatalf("late frame Release calls during first Close = %d, want 0", lateCalls)
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: pending frames=%d closed=%v closing=%v",
			len(ctx.pendingFrameCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if lateCalls != 1 || len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: late Releases=%d pending=%d closed=%v",
			lateCalls, len(ctx.pendingFrameCleanup), ctx.closed)
	}
}

var errVariantCleanupTransient = errors.New("temporary Variant cleanup failure")

type variantCleanupRetryState struct {
	attempts int
}

type variantCleanupRetryObject struct {
	state *variantCleanupRetryState
}

func (*variantCleanupRetryObject) VBATypeName() string { return "VariantCleanupRetry" }

func (o *variantCleanupRetryObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &variantCleanupRetryObject{state: o.state}, nil
}

func (o *variantCleanupRetryObject) Close() error {
	o.state.attempts++
	if o.state.attempts == 1 {
		return errVariantCleanupTransient
	}
	return nil
}

func TestEvaluationContextVariantCleanupRetainsTokenAcrossFailureRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &variantCleanupRetryState{}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
		ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &variantCleanupRetryObject{state: state})))
	entry := ctx.pendingVariantCleanup[0]
	if entry.token == nil || entry.token.Owner() != cleanupOwnerVariant {
		t.Fatalf("initial Variant token = %#v, want owner %q", entry.token, cleanupOwnerVariant)
	}
	tokenID := entry.token.ID()

	if err := ctx.Close(); !errors.Is(err, errVariantCleanupTransient) {
		t.Fatalf("first Close = %v, want Variant cleanup failure", err)
	}
	if len(ctx.pendingVariantCleanup) != 1 || ctx.pendingVariantCleanup[0].token != entry.token ||
		entry.token.ID() != tokenID || entry.token.Owner() != cleanupOwnerVariant {
		t.Fatal("failed Variant cleanup did not preserve its original tracked entry and token")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("pending Variant tokens after failure=%d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if state.attempts != 2 || len(ctx.pendingVariantCleanup) != 0 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 0 || !ctx.closed {
		t.Fatalf("final Variant cleanup state: attempts=%d queue=%d tokens=%d closed=%v",
			state.attempts, len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant), ctx.closed)
	}
}

// Source: internal/interpreter/context_cleanup_validation_test.go
func TestValidateCleanupAcceptsEmptyAndConsistentContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("new Context cleanup ledger: %v", err)
	}

	ctx.retainPendingEnumeratorCleanup(func() error { return nil })
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("consistent pending enumerator ledger: %v", err)
	}
}

func TestValidateCleanupReportsQueueTokenMisplacementAndDuplicate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entry := ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error { return nil })
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, trackedCleanupObligation{cleanup: func() error { return nil }, token: entry.token})
	// Simulate a bookkeeping defect: the same token is attached to two queues.
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		token: entry.token,
		cleanup: func() error { return nil },
	})

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) {
		t.Fatalf("ValidateCleanup error = %v, want ErrCleanupDiagnosticsInvalid", err)
	}
	for _, fragment := range []string{"host-lease", "enumerator", "also attached"} {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("ValidateCleanup error %q does not identify %q", err, fragment)
		}
	}
}

func TestValidateCleanupRejectsForeignAndCompletedEnvironmentTokens(t *testing.T) {
	t.Run("foreign registry", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		foreign := NewEvaluationContext(semantic.ModuleOptions{})
		environment := NewEnvironment()
		if _, err := foreign.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment); err != nil {
			t.Fatalf("register foreign Environment token: %v", err)
		}
		ctx.staticLocals[nil] = environment
		err := ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "different cleanup registry") {
			t.Fatalf("ValidateCleanup error = %v, want foreign registry diagnostic", err)
		}
	})

	t.Run("completed token still attached", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		environment := NewEnvironment()
		token, err := ctx.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment)
		if err != nil {
			t.Fatalf("register Environment token: %v", err)
		}
		if !token.Complete() {
			t.Fatal("complete Environment token")
		}
		ctx.staticLocals[nil] = environment
		err = ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "completed or unregistered token") {
			t.Fatalf("ValidateCleanup error = %v, want stale token diagnostic", err)
		}
	})
}

func TestValidateCleanupReportsUntrackedCloneRollbackHandle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want partial acquisition failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}

	// Model the registration-failure fallback: the cleanup handle remains
	// queued even though no diagnostic dependency token could be attached.
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{cleanup: pending})
	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) {
		t.Fatalf("ValidateCleanup error = %v, want ErrCleanupDiagnosticsInvalid", err)
	}
	if !strings.Contains(err.Error(), "clone-rollback") || !strings.Contains(err.Error(), "missing token") {
		t.Fatalf("ValidateCleanup error %q does not identify untracked clone rollback", err)
	}
	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("release test cleanup handle: %v", err)
	}
}

type validationCloneLease struct {
	fail bool
}

func (lease *validationCloneLease) Close() error {
	if lease.fail {
		return errors.New("injected clone rollback release failure")
	}
	return nil
}

type validationCloneOwner struct {
	lease *validationCloneLease
}

func (owner *validationCloneOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected partial clone acquisition failure")
}

func TestValidateCleanupChecksCloneRetentionLedger(t *testing.T) {
	t.Run("queue handle without retained marker", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		lease := &validationCloneLease{fail: true}
		_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
		var pending *runtime.PendingObjectReferenceCleanup
		if !errors.As(cloneErr, &pending) {
			t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
		}
		token, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
		if err != nil {
			t.Fatal(err)
		}
		ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{
			cleanup: pending,
			token: token,
		})
		err = ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "no retained-handle marker") {
			t.Fatalf("ValidateCleanup error = %v, want missing retained marker diagnostic", err)
		}
		lease.fail = false
		if retryErr := pending.Retry(); retryErr != nil {
			t.Fatalf("release test rollback handle: %v", retryErr)
		}
		token.Complete()
	})

	t.Run("duplicate queue handle", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		lease := &validationCloneLease{fail: true}
		_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
		var pending *runtime.PendingObjectReferenceCleanup
		if !errors.As(cloneErr, &pending) {
			t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
		}
		first, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
		if err != nil {
			t.Fatal(err)
		}
		second, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
		if err != nil {
			t.Fatal(err)
		}
		ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}
		ctx.pendingCloneCleanup = []trackedCloneCleanup{
			{cleanup: pending, token: first},
			{cleanup: pending, token: second},
		}
		err = ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "duplicates a cleanup handle") {
			t.Fatalf("ValidateCleanup error = %v, want duplicate handle diagnostic", err)
		}
		lease.fail = false
		if retryErr := pending.Retry(); retryErr != nil {
			t.Fatalf("release test rollback handle: %v", retryErr)
		}
		first.Complete()
		second.Complete()
	})

	t.Run("nil retained handle", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{
			nil: {},
		}
		err := ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "nil handles") {
			t.Fatalf("ValidateCleanup error = %v, want nil retained handle diagnostic", err)
		}
	})
}

func TestValidateCleanupReportsMissingTokensAcrossEveryQueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{})
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, trackedVariantCleanup{value: runtime.Empty()})
	ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, trackedVariantCleanup{value: runtime.Empty()})
	ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, NewEnvironment())

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) {
		t.Fatalf("ValidateCleanup error = %v, want ErrCleanupDiagnosticsInvalid", err)
	}
	for _, queue := range []string{
		"host-lease", "enumerator", "transaction", "clone-rollback",
		"variant", "persistent-lvalue", "procedure-frame",
	} {
		if !strings.Contains(err.Error(), "queue \""+queue+"\"") {
			t.Errorf("ValidateCleanup error %q does not identify missing token queue %q", err, queue)
		}
	}
}

func TestValidateCleanupRejectsCompletedRetainedCloneHandle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
	}
	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("complete Runtime rollback handle: %v", err)
	}
	ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
		!strings.Contains(err.Error(), "completed handles") {
		t.Fatalf("ValidateCleanup error = %v, want completed retained handle diagnostic", err)
	}
	delete(ctx.cloneCleanupRetained, pending)
}

func TestValidateCleanupRejectsRetainedCloneHandleMissingFromQueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
	}
	ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
		!strings.Contains(err.Error(), "absent from the retry queue") {
		t.Fatalf("ValidateCleanup error = %v, want orphaned retained handle diagnostic", err)
	}
	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("release orphaned test cleanup handle: %v", err)
	}
	delete(ctx.cloneCleanupRetained, pending)
}

func TestValidateCleanupAcceptsQueuedRetainedCloneHandle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
	}
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
	if err != nil {
		t.Fatalf("register clone rollback token: %v", err)
	}
	ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{cleanup: pending, token: token})
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("ValidateCleanup rejected a consistent queued retained handle: %v", err)
	}

	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("release test cleanup handle: %v", err)
	}
	token.Complete()
	delete(ctx.cloneCleanupRetained, pending)
	ctx.pendingCloneCleanup = nil
}
