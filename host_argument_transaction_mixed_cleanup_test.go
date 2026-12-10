package govba

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type mixedCleanupLeaseOwner struct {
	retains          int
	releases         int
	failRetainAt     int
	releaseFailures  int
}

type mixedCleanupLease struct {
	owner  *mixedCleanupLeaseOwner
	closed bool
}

func (owner *mixedCleanupLeaseOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	owner.retains++
	if owner.failRetainAt > 0 && owner.retains == owner.failRetainAt {
		return nil, errors.New("injected mixed-queue Retain failure")
	}
	return &mixedCleanupLease{owner: owner}, nil
}

func (lease *mixedCleanupLease) Close() error {
	if lease.closed {
		return nil
	}
	if lease.owner.releaseFailures > 0 {
		lease.owner.releaseFailures--
		return errors.New("injected mixed-queue Release failure")
	}
	lease.closed = true
	lease.owner.releases++
	return nil
}

func TestPublicHostTransactionCloseRetriesBothCleanupQueuesInOnePass(t *testing.T) {
	// The second Retain fails, leaving the first lease in a pending recursive
	// clone rollback handle. Its first retry fails and must remain queued.
	cloneOwner := &mixedCleanupLeaseOwner{releaseFailures: 2}
	cloneSource := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(cloneOwner),
		runtime.ObjectValue(cloneOwner),
	})
	// Fail the second Retain performed by the recursive snapshot clone, not
	// either Retain used to establish the caller-owned source array.
	cloneOwner.failRetainAt = cloneOwner.retains + 2
	_, cloneErr := runtime.CloneOwnedObjectReferences(cloneSource)
	if cloneErr == nil || !strings.Contains(cloneErr.Error(), "injected mixed-queue Retain failure") {
		t.Fatalf("prepare clone rollback = %v, want injected Retain failure", cloneErr)
	}
	if cloneOwner.retains != 2 || cloneOwner.releases != 0 {
		t.Fatalf("clone owner Retain/Release = %d/%d, want 2/0", cloneOwner.retains, cloneOwner.releases)
	}

	// A separately acquired staged snapshot has its own failed Release
	// obligation. Both queues must be attempted even though the clone queue
	// reports an error first.
	stageOwner := &mixedCleanupLeaseOwner{releaseFailures: 1}
	stageSnapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(stageOwner))
	if err != nil {
		t.Fatalf("prepare stage snapshot: %v", err)
	}

	tx := &retryScalarStageCleanupTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	adapter.retainPendingCloneCleanup(cloneErr)
	adapter.retainPendingStageCleanup(stageSnapshot)

	firstErr := adapter.Close()
	if firstErr == nil ||
		!strings.Contains(firstErr.Error(), "injected mixed-queue Release failure") {
		t.Fatalf("first Close = %v, want joined cleanup failure", firstErr)
	}
	if cloneOwner.releases != 0 || stageOwner.releases != 0 {
		t.Fatalf("first-pass successful releases = clone:%d stage:%d, want 0/0", cloneOwner.releases, stageOwner.releases)
	}
	adapter.mu.Lock()
	clonePending, stagePending := len(adapter.pendingCloneCleanup), len(adapter.pendingStageCleanup)
	adapter.mu.Unlock()
	if clonePending != 1 || stagePending != 1 {
		t.Fatalf("queues after first Close = clone:%d stage:%d, want 1/1", clonePending, stagePending)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls after partial mixed cleanup = %d, want 0", tx.closeCalls)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after mixed cleanup retry: %v", err)
	}
	if cloneOwner.releases != 1 || stageOwner.releases != 1 {
		t.Fatalf("successful releases after retry = clone:%d stage:%d, want 1/1", cloneOwner.releases, stageOwner.releases)
	}
	adapter.mu.Lock()
	clonePending, stagePending = len(adapter.pendingCloneCleanup), len(adapter.pendingStageCleanup)
	adapter.mu.Unlock()
	if clonePending != 0 || stagePending != 0 {
		t.Fatalf("queues after successful retry = clone:%d stage:%d, want 0/0", clonePending, stagePending)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after mixed cleanup = %d, want 1", tx.closeCalls)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("idempotent third Close: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after idempotent Close = %d, want 1", tx.closeCalls)
	}

	if err := runtime.CloseOwnedObjectReferences(cloneSource); err != nil {
		t.Fatalf("close caller-owned clone source: %v", err)
	}
	if cloneOwner.releases != 3 {
		t.Fatalf("clone owner final releases = %d, want 3 (rollback and two source edges)", cloneOwner.releases)
	}
}
