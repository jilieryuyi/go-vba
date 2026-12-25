package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

var errVariableCloneBatchInitialRelease = errors.New("injected initial clone rollback release failure")

type variableCloneBatchLease struct {
	close func() error
}

func (lease *variableCloneBatchLease) Close() error {
	if lease == nil || lease.close == nil {
		return nil
	}
	return lease.close()
}

type variableCloneBatchOwner struct {
	lease runtime.ObjectReferenceLease
}

func (owner *variableCloneBatchOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected partial object-reference acquisition failure")
}

func variableCloneBatchPending(t *testing.T, release func() error) error {
	t.Helper()
	_, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&variableCloneBatchOwner{
		lease: &variableCloneBatchLease{close: release},
	}))
	if err == nil {
		t.Fatal("clone unexpectedly succeeded")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", err, err)
	}
	if _, _, complete := pending.Status(); complete {
		t.Fatal("failed rollback handle unexpectedly completed")
	}
	return err
}

func TestVariableCloneCleanupBatchPreservesDistinctReentrantHandleAfterPanic(t *testing.T) {
	cell := &variable{name: "clone-batch"}
	firstAttempts, secondAttempts := 0, 0
	var firstErr, secondErr error

	secondErr = variableCloneBatchPending(t, func() error {
		secondAttempts++
		if secondAttempts == 1 {
			return errVariableCloneBatchInitialRelease
		}
		return nil
	})
	firstErr = variableCloneBatchPending(t, func() error {
		firstAttempts++
		switch firstAttempts {
		case 1:
			return errVariableCloneBatchInitialRelease
		case 2:
			// Re-handoff of the active handle must deduplicate. The distinct
			// handle must survive the panic and remain behind the older entry.
			cell.retainPendingCloneCleanup(firstErr)
			cell.retainPendingCloneCleanup(secondErr)
			panic("injected Variable clone rollback Release panic")
		default:
			return nil
		}
	})

	cell.retainPendingCloneCleanup(firstErr)
	var firstPending, secondPending *runtime.PendingObjectReferenceCleanup
	if !errors.As(firstErr, &firstPending) || !errors.As(secondErr, &secondPending) {
		t.Fatal("failed to extract pending cleanup handles")
	}
	if len(cell.pendingCloneCleanup) != 1 || cell.pendingCloneCleanup[0] != firstPending {
		t.Fatal("initial Variable cleanup queue does not contain only the first handle")
	}

	if err := cell.retryObjectCleanup(); err == nil {
		t.Fatal("first retryObjectCleanup unexpectedly succeeded after Release panic")
	}
	// The second handle already made one failed Release while its initial
	// clone rollback was being constructed. The panic must not retry it again.
	if firstAttempts != 2 || secondAttempts != 1 {
		t.Fatalf("attempts after panic = first:%d second:%d, want 2/1", firstAttempts, secondAttempts)
	}
	if len(cell.pendingCloneCleanup) != 2 ||
		cell.pendingCloneCleanup[0] != firstPending ||
		cell.pendingCloneCleanup[1] != secondPending {
		t.Fatal("Variable cleanup queue lost FIFO order or distinct reentrant handle")
	}
	if len(cell.pendingCloneCleanupSet) != 2 {
		t.Fatalf("Variable clone cleanup dedup set size = %d, want 2", len(cell.pendingCloneCleanupSet))
	}

	if err := cell.retryObjectCleanup(); err != nil {
		t.Fatalf("second retryObjectCleanup: %v", err)
	}
	if firstAttempts != 3 || secondAttempts != 2 {
		t.Fatalf("final Release attempts = first:%d second:%d, want 3/2", firstAttempts, secondAttempts)
	}
	if len(cell.pendingCloneCleanup) != 0 || len(cell.pendingCloneCleanupSet) != 0 {
		t.Fatalf("final Variable cleanup queue/set = %d/%d, want 0/0",
			len(cell.pendingCloneCleanup), len(cell.pendingCloneCleanupSet))
	}
}
