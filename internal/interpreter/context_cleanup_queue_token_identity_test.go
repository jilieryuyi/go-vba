package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
