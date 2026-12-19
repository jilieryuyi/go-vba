package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/context_clone_rollback_batch_panic_handoff_test.go
var errContextCloneBatchRelease = errors.New("injected context clone rollback release failure")

type contextCloneBatchLease struct {
	close func() error
}

func (lease *contextCloneBatchLease) Close() error {
	if lease == nil || lease.close == nil {
		return nil
	}
	return lease.close()
}

type contextCloneBatchOwner struct {
	lease runtime.ObjectReferenceLease
}

func (owner *contextCloneBatchOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected partial AddRef failure")
}

func contextCloneBatchPending(t *testing.T, release func() error) *runtime.PendingObjectReferenceCleanup {
	t.Helper()
	_, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&contextCloneBatchOwner{
		lease: &contextCloneBatchLease{close: release},
	}))
	if err == nil {
		t.Fatal("clone unexpectedly succeeded")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", err, err)
	}
	if _, _, complete := pending.Status(); complete {
		t.Fatal("failed rollback handle is already complete")
	}
	return pending
}

func TestContextCloneRollbackBatchPreservesDistinctReentrantHandleAfterPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	firstAttempts := 0
	secondAttempts := 0
	var firstPending, secondPending *runtime.PendingObjectReferenceCleanup
	secondPending = contextCloneBatchPending(t, func() error {
		secondAttempts++
		if secondAttempts == 1 {
			return errContextCloneBatchRelease
		}
		return nil
	})
	firstPending = contextCloneBatchPending(t, func() error {
		firstAttempts++
		switch firstAttempts {
		case 1:
			return errContextCloneBatchRelease
		case 2:
			// Re-handoff of the active handle must be deduplicated. A distinct
			// handle must be appended to the live queue and survive this panic.
			ctx.retainPendingCloneCleanup(firstPending)
			ctx.retainPendingCloneCleanup(secondPending)
			panic("injected clone rollback Release panic")
		default:
			return nil
		}
	})

	ctx.retainPendingCloneCleanup(firstPending)
	entry := ctx.pendingCloneCleanup[0]
	if entry.cleanup != firstPending || entry.token == nil {
		t.Fatal("initial clone rollback obligation was not tracked")
	}
	token := entry.token
	tokenID := token.ID()

	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close unexpectedly succeeded after Release panic")
	}
	// firstAttempts = 2: attempt 1 was the clone rollback that produced the
	// handle, attempt 2 is this Close pass (which panics). secondAttempts = 1:
	// its only attempt so far is its own clone rollback; it was enqueued by the
	// panicking callback and must not run in this pass.
	if firstAttempts != 2 || secondAttempts != 1 {
		t.Fatalf("attempts after panic = first:%d second:%d, want 2/1", firstAttempts, secondAttempts)
	}
	if len(ctx.pendingCloneCleanup) != 2 {
		t.Fatalf("pending clone rollback entries = %d, want 2", len(ctx.pendingCloneCleanup))
	}
	if ctx.pendingCloneCleanup[0].cleanup != firstPending || ctx.pendingCloneCleanup[1].cleanup != secondPending {
		t.Fatal("detached retry restoration lost FIFO order or distinct callback-enqueued handle")
	}
	if ctx.pendingCloneCleanup[0].token != token || token.ID() != tokenID ||
		token.Owner() != cleanupOwnerCloneRollback {
		t.Fatal("older retry did not preserve its original dependency token")
	}
	if ctx.pendingCloneCleanup[1].token == nil ||
		ctx.pendingCloneCleanup[1].token.Owner() != cleanupOwnerCloneRollback {
		t.Fatal("newly registered handle did not receive its own dependency token")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 2 {
		t.Fatalf("clone rollback dependency tokens = %d, want 2", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if firstAttempts != 3 || secondAttempts != 2 {
		t.Fatalf("final release attempts = first:%d second:%d, want 3/2", firstAttempts, secondAttempts)
	}
	if len(ctx.pendingCloneCleanup) != 0 || ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: queue=%d tokens=%d closed=%v, want 0/0/true",
			len(ctx.pendingCloneCleanup), ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}

// Source: internal/interpreter/context_clone_rollback_reentrant_token_test.go
var errCloneRollbackReleaseOnce = errors.New("clone rollback lease release failed")

type contextCloneRollbackState struct {
	ctx       *EvaluationContext
	pending   *runtime.PendingObjectReferenceCleanup
	attempts  int
}

type contextCloneRollbackLease struct {
	state *contextCloneRollbackState
}

func (l *contextCloneRollbackLease) Close() error {
	l.state.attempts++
	// Attempt 1 is the clone transaction's own rollback release; failing it is
	// what produces a PendingObjectReferenceCleanup. Attempt 2 is the first
	// Retry from Context.Close, which simulates a callback handing the same
	// retry handle back while Close drains its detached batch.
	if l.state.attempts <= 2 {
		l.state.ctx.retainPendingCloneCleanup(l.state.pending)
		return errCloneRollbackReleaseOnce
	}
	return nil
}

type contextCloneRollbackOwner struct {
	state *contextCloneRollbackState
}

func (o *contextCloneRollbackOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &contextCloneRollbackLease{state: o.state}, errors.New("injected partial AddRef failure")
}

func TestCloneRollbackCleanupDeduplicatesReentrantHandoffAndPreservesToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &contextCloneRollbackState{ctx: ctx}

	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&contextCloneRollbackOwner{state: state}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want partial AddRef failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	state.pending = pending

	// The first lease close happened during CloneOwnedObjectReferences rollback.
	if state.attempts != 1 {
		t.Fatalf("initial rollback attempts = %d, want 1", state.attempts)
	}
	ctx.retainPendingCloneCleanup(pending)
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("duplicate initial handoff queued %d entries, want 1", len(ctx.pendingCloneCleanup))
	}
	entry := ctx.pendingCloneCleanup[0]
	if entry.token == nil || entry.token.Owner() != cleanupOwnerCloneRollback {
		t.Fatalf("initial clone cleanup token = %#v, want owner %q", entry.token, cleanupOwnerCloneRollback)
	}
	tokenID := entry.token.ID()

	firstErr := ctx.Close()
	if !errors.Is(firstErr, errCloneRollbackReleaseOnce) {
		t.Fatalf("first Close = %v, want transient rollback release failure", firstErr)
	}
	if state.attempts != 2 {
		t.Fatalf("release attempts after first Close = %d, want 2", state.attempts)
	}
	if len(ctx.pendingCloneCleanup) != 1 || ctx.pendingCloneCleanup[0].cleanup != pending {
		t.Fatalf("reentrant handoff duplicated or replaced retry handle: %#v", ctx.pendingCloneCleanup)
	}
	if ctx.pendingCloneCleanup[0].token != entry.token ||
		entry.token.ID() != tokenID ||
		entry.token.Owner() != cleanupOwnerCloneRollback {
		t.Fatal("failed reentrant clone cleanup did not preserve original token identity and owner")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 1 {
		t.Fatalf("clone rollback tokens after failure = %d, want exactly 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should complete clone rollback: %v", err)
	}
	if state.attempts != 3 || len(ctx.pendingCloneCleanup) != 0 || !ctx.closed {
		t.Fatalf("final clone cleanup state: attempts=%d pending=%d closed=%v, want 3/0/true",
			state.attempts, len(ctx.pendingCloneCleanup), ctx.closed)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 0 {
		t.Fatalf("clone rollback tokens after completion = %d, want 0", got)
	}
}
