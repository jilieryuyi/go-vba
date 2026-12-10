package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type completedVariableCloneLease struct {
	attempts int
}

func (lease *completedVariableCloneLease) Close() error {
	lease.attempts++
	if lease.attempts == 1 {
		return errors.New("initial rollback release failure")
	}
	return nil
}

type partialVariableCloneOwner struct {
	lease *completedVariableCloneLease
}

func (owner *partialVariableCloneOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected partial clone acquisition failure")
}

func TestVariableDoesNotResurrectCompletedCloneCleanupHandoff(t *testing.T) {
	lease := &completedVariableCloneLease{}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&partialVariableCloneOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want partial acquisition failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	if _, _, complete := pending.Status(); complete {
		t.Fatal("rollback handle unexpectedly completed during initial failed release")
	}

	cell := &variable{name: "completed-handoff"}
	cell.retainPendingCloneCleanup(cloneErr)
	if len(cell.pendingCloneCleanup) != 1 || len(cell.pendingCloneCleanupSet) != 1 {
		t.Fatalf("initial handoff queue/set = %d/%d, want 1/1",
			len(cell.pendingCloneCleanup), len(cell.pendingCloneCleanupSet))
	}
	if err := cell.retryObjectCleanup(); err != nil {
		t.Fatalf("retryObjectCleanup: %v", err)
	}
	if lease.attempts != 2 {
		t.Fatalf("Release attempts = %d, want 2", lease.attempts)
	}
	if _, _, complete := pending.Status(); !complete {
		t.Fatal("rollback handle remains incomplete after successful retry")
	}
	if len(cell.pendingCloneCleanup) != 0 || len(cell.pendingCloneCleanupSet) != 0 {
		t.Fatalf("completed handoff remains tracked: queue/set = %d/%d",
			len(cell.pendingCloneCleanup), len(cell.pendingCloneCleanupSet))
	}

	// Another owner may still be propagating the original wrapped error after
	// this Variable has completed the shared handle. That stale handoff must
	// not recreate a queue entry or dedup marker.
	cell.retainPendingCloneCleanup(cloneErr)
	if len(cell.pendingCloneCleanup) != 0 || len(cell.pendingCloneCleanupSet) != 0 {
		t.Fatalf("stale completed handoff resurrected cleanup: queue/set = %d/%d",
			len(cell.pendingCloneCleanup), len(cell.pendingCloneCleanupSet))
	}
	if cell.hasPendingCleanupObligations() {
		t.Fatal("Variable reports pending cleanup after completed stale handoff")
	}
}
