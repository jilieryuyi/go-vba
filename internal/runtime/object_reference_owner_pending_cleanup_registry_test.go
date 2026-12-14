package runtime

import (
	"errors"
	"sync"
	"testing"
)

type ownerRegistryRetryLease struct {
	mu      sync.Mutex
	calls   int
	entered chan struct{}
	resume  chan struct{}
}

func (lease *ownerRegistryRetryLease) Close() error {
	lease.mu.Lock()
	lease.calls++
	call := lease.calls
	lease.mu.Unlock()
	switch call {
	case 1:
		return errors.New("initial rollback release failure")
	case 2:
		close(lease.entered)
		<-lease.resume
		return nil
	default:
		return errors.New("unexpected duplicate release")
	}
}

type ownerRegistryRetrySource struct {
	lease *ownerRegistryRetryLease
}

func (source *ownerRegistryRetrySource) RetainObjectReference() (ObjectReferenceLease, error) {
	return source.lease, errors.New("injected retain failure")
}

func (lease *ownerRegistryRetryLease) callCount() int {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	return lease.calls
}

func TestOwnerTokenPendingCleanupRegistryPreservesInFlightRetry(t *testing.T) {
	lease := &ownerRegistryRetryLease{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(pending)
	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("initial pending status = (%d,%d), want (1,1)", handles, refs)
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- pending.Retry() }()
	<-lease.entered

	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("in-flight pending status = (%d,%d), want (1,1)", handles, refs)
	}
	if removed := owner.PruneCompletedPendingCleanups(); removed != 0 {
		t.Fatalf("PruneCompletedPendingCleanups removed %d in-flight handle(s), want 0", removed)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("registry after in-flight prune = (%d,%d), want (1,1)", handles, refs)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while retry is blocked = %d, want 2", got)
	}

	close(lease.resume)
	if err := <-retryDone; err != nil {
		t.Fatalf("pending retry: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("completed pending status = (%d,%d), want (0,0)", handles, refs)
	}
	// Retry completion notifies every registered owner, so the handle is
	// already pruned when the pass returns and a later prune is a no-op.
	if removed := owner.PruneCompletedPendingCleanups(); removed != 0 {
		t.Fatalf("completed prune removed %d already-notified handle(s), want 0", removed)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("final Release calls = %d, want exactly 2", got)
	}
}

func TestOwnerTokenPendingCleanupRegistryConcurrentObservationDuringRetry(t *testing.T) {
	lease := &ownerRegistryRetryLease{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(pending)
	retryDone := make(chan error, 1)
	go func() { retryDone <- pending.Retry() }()
	<-lease.entered

	const workers = 16
	const observations = 64
	var wait sync.WaitGroup
	errs := make(chan error, workers)
	wait.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func() {
			defer wait.Done()
			for i := 0; i < observations; i++ {
				handles, refs := owner.PendingCleanupStatus()
				if handles != 1 || refs != 1 {
					errs <- errors.New("in-flight cleanup disappeared from registry diagnostics")
					return
				}
				if removed := owner.PruneCompletedPendingCleanups(); removed != 0 {
					errs <- errors.New("pruning removed an in-flight cleanup handle")
					return
				}
			}
		}()
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while concurrent observations ran = %d, want 2", got)
	}

	close(lease.resume)
	if err := <-retryDone; err != nil {
		t.Fatalf("pending retry: %v", err)
	}
	if removed := owner.PruneCompletedPendingCleanups(); removed != 0 {
		t.Fatalf("completed prune removed %d already-notified handles, want 0", removed)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("final pending status = (%d,%d), want (0,0)", handles, refs)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("final Release calls = %d, want exactly 2", got)
	}
}

func TestOwnerTokenConcurrentRetryDoesNotDoubleReleasePendingCleanup(t *testing.T) {
	lease := &ownerRegistryRetryLease{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(pending)
	owner.CloseAdmission()
	closed, active := owner.Status()
	if !closed || active != 0 {
		t.Fatalf("owner status before retry = closed:%v active:%d, want true/0", closed, active)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- owner.RetryPendingCleanups() }()
	<-lease.entered

	secondErr := owner.RetryPendingCleanups()
	if !errors.Is(secondErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("concurrent RetryPendingCleanups error = %v, want ErrObjectReferenceReleaseInProgress", secondErr)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while first retry is blocked = %d, want exactly 2", got)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("registry during concurrent retry = (%d,%d), want (1,1)", handles, refs)
	}

	close(lease.resume)
	if err := <-firstDone; err != nil {
		t.Fatalf("first RetryPendingCleanups: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("registry after retry = (%d,%d), want (0,0)", handles, refs)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("final Release calls = %d, want exactly 2", got)
	}
}


func TestOwnerTokenConcurrentRetryPreservesPendingCleanupBatchOrder(t *testing.T) {
	firstLease := &ownerRegistryRetryLease{entered: make(chan struct{}), resume: make(chan struct{})}
	secondLease := &ownerRegistryRetryLease{entered: make(chan struct{}), resume: make(chan struct{})}
	_, firstErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: firstLease}))
	_, secondErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: secondLease}))
	var firstPending, secondPending *PendingObjectReferenceCleanup
	if !errors.As(firstErr, &firstPending) || firstPending == nil {
		t.Fatalf("first clone error = %v, want pending cleanup", firstErr)
	}
	if !errors.As(secondErr, &secondPending) || secondPending == nil {
		t.Fatalf("second clone error = %v, want pending cleanup", secondErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(firstPending)
	owner.registerPendingCleanup(secondPending)
	owner.CloseAdmission()

	firstDone := make(chan error, 1)
	go func() { firstDone <- owner.RetryPendingCleanups() }()
	<-firstLease.entered

	if err := owner.RetryPendingCleanups(); !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("overlapping batch retry error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}
	if got := firstLease.callCount(); got != 2 {
		t.Fatalf("first lease calls while blocked = %d, want 2", got)
	}
	if got := secondLease.callCount(); got != 1 {
		t.Fatalf("second lease calls before first batch advances = %d, want only initial failed release (1)", got)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 2 || refs != 2 {
		t.Fatalf("pending registry during first handle retry = (%d,%d), want (2,2)", handles, refs)
	}

	close(firstLease.resume)
	// The serialized batch advances to the second handle as soon as the first
	// release returns, so its gate must be opened before awaiting the batch.
	<-secondLease.entered
	close(secondLease.resume)
	if err := <-firstDone; err != nil {
		t.Fatalf("serialized batch retry: %v", err)
	}
	if got := secondLease.callCount(); got != 2 {
		t.Fatalf("second lease calls after first handle completes = %d, want 2", got)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("pending registry after batch = (%d,%d), want (0,0)", handles, refs)
	}
}


type ownerRegistryCallbackLease struct {
	mu sync.Mutex
	calls int
	onRetry func() error
}

func (lease *ownerRegistryCallbackLease) Close() error {
	lease.mu.Lock()
	lease.calls++
	call := lease.calls
	lease.mu.Unlock()
	if call == 1 {
		return errors.New("initial rollback release failure")
	}
	if call == 2 && lease.onRetry != nil {
		return lease.onRetry()
	}
	return nil
}

func TestOwnerTokenRetryRetainsCleanupRegisteredReentrantlyDuringBatch(t *testing.T) {
	var secondPending *PendingObjectReferenceCleanup
	secondLease := &ownerRegistryCallbackLease{}
	// Build the second pending handle with an independent callback lease so
	// its first failed rollback is retained before the owner starts closing.
	secondSource := &ownerRegistryCallbackSource{lease: secondLease}
	_, secondErr := CloneOwnedObjectReferences(ObjectValue(secondSource))
	if !errors.As(secondErr, &secondPending) || secondPending == nil {
		t.Fatalf("second clone error = %v, want pending cleanup", secondErr)
	}

	owner := NewObjectReferenceOwnerToken()
	firstLease := &ownerRegistryCallbackLease{}
	firstLease.onRetry = func() error {
		owner.registerPendingCleanup(secondPending)
		return nil
	}
	_, firstErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryCallbackSource{lease: firstLease}))
	var firstPending *PendingObjectReferenceCleanup
	if !errors.As(firstErr, &firstPending) || firstPending == nil {
		t.Fatalf("first clone error = %v, want pending cleanup", firstErr)
	}
	owner.registerPendingCleanup(firstPending)
	owner.CloseAdmission()

	if err := owner.RetryPendingCleanups(); err != nil {
		t.Fatalf("first retry batch: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("registry after reentrant registration = (%d,%d), want (1,1)", handles, refs)
	}
	if _, _, complete := secondPending.Status(); complete {
		t.Fatal("reentrantly registered cleanup was incorrectly consumed by the detached batch")
	}
	if err := owner.RetryPendingCleanups(); err != nil {
		t.Fatalf("second retry batch: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("registry after second batch = (%d,%d), want (0,0)", handles, refs)
	}
}

type ownerRegistryCallbackSource struct {
	lease *ownerRegistryCallbackLease
}

func (source *ownerRegistryCallbackSource) RetainObjectReference() (ObjectReferenceLease, error) {
	return source.lease, errors.New("injected retain failure")
}


func TestOwnerTokenRetryPendingCleanupsRestoresBatchAdmissionAfterPanic(t *testing.T) {
	lease := &panicRetryCleanupLease{}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&panicRetryCleanupOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(pending)
	owner.CloseAdmission()

	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = owner.RetryPendingCleanups()
	}()
	if !panicked {
		t.Fatal("RetryPendingCleanups did not propagate the injected Release panic")
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("registry after retry panic = (%d,%d), want (1,1)", handles, refs)
	}
	if _, _, complete := pending.Status(); complete {
		t.Fatal("pending cleanup completed after its Release callback panicked")
	}

	// The deferred batch-claim release must run even on panic; otherwise this
	// second call would be rejected forever as an overlapping retry.
	if err := owner.RetryPendingCleanups(); err != nil {
		t.Fatalf("RetryPendingCleanups after panic: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("registry after successful retry = (%d,%d), want (0,0)", handles, refs)
	}
	if lease.calls != 3 {
		t.Fatalf("Release calls = %d, want 3 (initial failure, panic, success)", lease.calls)
	}
}


func TestOwnerTokenPendingCleanupRegistryDeduplicatesConcurrentRegistrationAfterAdmissionClose(t *testing.T) {
	lease := &ownerRegistryRetryLease{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.CloseAdmission()

	const registrars = 64
	var wait sync.WaitGroup
	wait.Add(registrars)
	for i := 0; i < registrars; i++ {
		go func() {
			defer wait.Done()
			owner.registerPendingCleanup(pending)
		}()
	}
	wait.Wait()

	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("registry after concurrent duplicate registration = (%d,%d), want (1,1)", handles, refs)
	}
	close(lease.resume)
	if err := owner.RetryPendingCleanups(); err != nil {
		t.Fatalf("RetryPendingCleanups after concurrent registration: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("registry after retry = (%d,%d), want (0,0)", handles, refs)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls = %d, want initial failure plus one retry", got)
	}
}
