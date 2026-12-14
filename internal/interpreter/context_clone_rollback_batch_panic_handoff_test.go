package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
