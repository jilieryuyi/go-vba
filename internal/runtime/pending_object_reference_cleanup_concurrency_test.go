package runtime

import (
	"errors"
	"sync"
	"testing"
	"time"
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


func TestPendingCleanupRetryNotifiesOwnerRegisteredWhileRetryIsInFlight(t *testing.T) {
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
		t.Fatalf("clone error %v does not expose pending cleanup", cloneErr)
	}

	firstOwner := NewObjectReferenceOwnerToken()
	secondOwner := NewObjectReferenceOwnerToken()
	firstOwner.registerPendingCleanup(pending)
	secondOwner.registerPendingCleanup(pending)
	firstOwner.CloseAdmission()
	secondOwner.CloseAdmission()
	firstDone, secondDone := firstOwner.Done(), secondOwner.Done()

	retryResult := make(chan error, 1)
	go func() { retryResult <- pending.Retry() }()
	<-lease.entered

	// Register a third lifecycle owner after Retry detached the batch but
	// before it publishes completion. The in-flight count must keep this
	// registration visible to the completion notification.
	lateOwner := NewObjectReferenceOwnerToken()
	lateOwner.registerPendingCleanup(pending)
	lateOwner.CloseAdmission()
	lateDone := lateOwner.Done()
	for name, done := range map[string]<-chan struct{}{
		"first": firstDone, "second": secondDone, "late": lateDone,
	} {
		select {
		case <-done:
			t.Fatalf("%s Owner Token Done closed during active cleanup retry", name)
		default:
		}
	}

	close(lease.release)
	if err := <-retryResult; err != nil {
		t.Fatalf("pending cleanup retry: %v", err)
	}
	for name, done := range map[string]<-chan struct{}{
		"first": firstDone, "second": secondDone, "late": lateDone,
	} {
		select {
		case <-done:
		default:
			t.Fatalf("%s Owner Token Done remained open after shared cleanup completed", name)
		}
	}
	for name, owner := range map[string]*ObjectReferenceOwnerToken{
		"first": firstOwner, "second": secondOwner, "late": lateOwner,
	} {
		if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
			t.Fatalf("%s Owner Token pending status = (%d,%d), want (0,0)", name, handles, refs)
		}
	}
}


func TestOwnerTokenConcurrentPruneAndRetryPreservesDoneNotification(t *testing.T) {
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
		t.Fatalf("clone error %v does not expose pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(pending)
	owner.CloseAdmission()
	done := owner.Done()

	retryResult := make(chan error, 1)
	go func() { retryResult <- pending.Retry() }()
	select {
	case <-lease.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup retry did not enter blocking Release callback")
	}

	pruneDone := make(chan struct{})
	go func() {
		defer close(pruneDone)
		for i := 0; i < 128; i++ {
			owner.PruneCompletedPendingCleanups()
		}
	}()
	select {
	case <-pruneDone:
	case <-time.After(2 * time.Second):
		t.Fatal("concurrent pending cleanup pruning did not finish")
	}
	select {
	case <-done:
		t.Fatal("Owner Token Done closed while cleanup Release was still blocked")
	default:
	}

	close(lease.release)
	select {
	case err := <-retryResult:
		if err != nil {
			t.Fatalf("pending cleanup retry: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending cleanup retry did not finish")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Owner Token Done was lost during concurrent prune/retry")
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("final pending status = (%d,%d), want (0,0)", handles, refs)
	}
}


func TestPendingCleanupConcurrentOwnerRegistrationDrainsEveryToken(t *testing.T) {
	lease := &blockingPendingCleanupLease{entered: make(chan struct{}), release: make(chan struct{})}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&blockingPendingCleanupOwner{lease: lease}))
	if cloneErr == nil { t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback") }
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil { t.Fatalf("clone error %v does not expose pending cleanup", cloneErr) }

	const ownerCount = 32
	owners := make([]*ObjectReferenceOwnerToken, ownerCount)
	dones := make([]<-chan struct{}, ownerCount)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range owners {
		owners[i] = NewObjectReferenceOwnerToken()
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			owners[i].registerPendingCleanup(pending)
			owners[i].CloseAdmission()
			dones[i] = owners[i].Done()
		}(i)
	}
	close(start)
	wg.Wait()
	for i, done := range dones {
		select { case <-done: t.Fatalf("Owner Token %d drained before cleanup retry", i); default: }
	}

	retryResult := make(chan error, 1)
	go func() { retryResult <- pending.Retry() }()
	select { case <-lease.entered: case <-time.After(2*time.Second): t.Fatal("cleanup retry did not enter Release callback") }
	close(lease.release)
	select { case err := <-retryResult: if err != nil { t.Fatalf("pending cleanup retry: %v", err) }; case <-time.After(2*time.Second): t.Fatal("cleanup retry deadlocked") }
	for i, done := range dones {
		select { case <-done: case <-time.After(2*time.Second): t.Fatalf("Owner Token %d missed completion notification", i) }
		if handles, refs := owners[i].PendingCleanupStatus(); handles != 0 || refs != 0 { t.Fatalf("Owner Token %d pending status = (%d,%d), want (0,0)", i, handles, refs) }
	}
}
