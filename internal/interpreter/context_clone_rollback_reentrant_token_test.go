package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
