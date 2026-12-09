package runtime

import (
	"errors"
	"sync"
	"testing"
)

type blockingPendingCleanupLease struct {
	mu       sync.Mutex
	calls    int
	entered  chan struct{}
	release  chan struct{}
}

func (lease *blockingPendingCleanupLease) Close() error {
	lease.mu.Lock()
	lease.calls++
	call := lease.calls
	lease.mu.Unlock()
	if call == 1 {
		return errors.New("initial rollback release failure")
	}
	if call == 2 {
		close(lease.entered)
		<-lease.release
	}
	return nil
}

type blockingPendingCleanupOwner struct {
	lease *blockingPendingCleanupLease
}

func (owner *blockingPendingCleanupOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected retain failure")
}

func TestPendingObjectReferenceCleanupRejectsConcurrentRetryAndCompletesOnce(t *testing.T) {
	lease := &blockingPendingCleanupLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&blockingPendingCleanupOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("CloneOwnedObjectReferences error = %T (%v), want pending cleanup", cloneErr, cloneErr)
	}

	if count, retrying, complete := pending.Status(); count != 1 || retrying || complete {
		t.Fatalf("initial Status = (%d, %t, %t), want (1, false, false)", count, retrying, complete)
	}

	firstDone := make(chan error, 1)
	go func() {
		firstDone <- pending.Retry()
	}()
	<-lease.entered
	if count, retrying, complete := pending.Status(); count != 1 || !retrying || complete {
		t.Fatalf("in-flight Status = (%d, %t, %t), want (1, true, false)", count, retrying, complete)
	}
	if got := pending.Error(); got != "pending cleanup for 1 acquired object reference(s) (retry in progress)" {
		t.Fatalf("Error during retry = %q, want explicit in-progress status", got)
	}

	if err := pending.Retry(); !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("concurrent Retry error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}
	lease.mu.Lock()
	callsDuringRetry := lease.calls
	lease.mu.Unlock()
	if callsDuringRetry != 2 {
		t.Fatalf("Release calls during active retry = %d, want 2", callsDuringRetry)
	}

	close(lease.release)
	if err := <-firstDone; err != nil {
		t.Fatalf("active Retry: %v", err)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("Retry after completion: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("completed Status = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if lease.calls != 2 {
		t.Fatalf("Release calls after completed retry = %d, want exactly 2", lease.calls)
	}
}
