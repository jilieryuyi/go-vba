package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
