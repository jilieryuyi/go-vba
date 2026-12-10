package interpreter

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type environmentInFlightCloneLease struct {
	mu      sync.Mutex
	calls   int
	entered chan struct{}
	release chan struct{}
}

func (lease *environmentInFlightCloneLease) Close() error {
	lease.mu.Lock()
	lease.calls++
	call := lease.calls
	lease.mu.Unlock()

	switch call {
	case 1:
		return errors.New("initial rollback release failure")
	case 2:
		close(lease.entered)
		<-lease.release
		return nil
	default:
		return fmt.Errorf("unexpected extra Release attempt %d", call)
	}
}

type environmentInFlightCloneOwner struct {
	lease *environmentInFlightCloneLease
}

func (owner *environmentInFlightCloneOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected retain failure")
}

func (lease *environmentInFlightCloneLease) callCount() int {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	return lease.calls
}

func TestEnvironmentClosePreservesCloneCleanupRetainedDuringExternalRetry(t *testing.T) {
	env := NewEnvironment()
	lease := &environmentInFlightCloneLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	_, cloneErr := runtime.CloneOwnedObjectReferences(
		runtime.ObjectValue(&environmentInFlightCloneOwner{lease: lease}),
	)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("pending cleanup handle unavailable: %v", cloneErr)
	}
	if got := lease.callCount(); got != 1 {
		t.Fatalf("initial rollback Release calls = %d, want 1", got)
	}

	// An independent owner starts retrying the same handle. Environment must
	// retain the obligation while that retry is in flight.
	retryDone := make(chan error, 1)
	go func() { retryDone <- pending.Retry() }()
	<-lease.entered

	env.retainPendingCloneCleanup(cloneErr)
	if got := env.pendingCloneCleanupCount(); got != 1 {
		t.Fatalf("queued clone cleanup handles = %d, want 1", got)
	}

	closeErr := env.Close()
	if !errors.Is(closeErr, runtime.ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("first Environment.Close error = %v, want ErrObjectReferenceReleaseInProgress", closeErr)
	}
	if got := env.pendingCloneCleanupCount(); got != 1 {
		t.Fatalf("queue after in-flight retry rejection = %d, want 1", got)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while external retry is blocked = %d, want 2", got)
	}

	close(lease.release)
	if err := <-retryDone; err != nil {
		t.Fatalf("external retry: %v", err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("second Environment.Close should drain completed handoff: %v", err)
	}
	if got := lease.callCount(); got != 2 || env.pendingCloneCleanupCount() != 0 {
		t.Fatalf("final state: Release calls=%d queued=%d, want 2/0",
			got, env.pendingCloneCleanupCount())
	}
}


func TestExternalCloneRetryCannotStealEnvironmentInFlightRetry(t *testing.T) {
	env := NewEnvironment()
	lease := &environmentInFlightCloneLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	_, cloneErr := runtime.CloneOwnedObjectReferences(
		runtime.ObjectValue(&environmentInFlightCloneOwner{lease: lease}),
	)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("pending cleanup handle unavailable: %v", cloneErr)
	}
	env.retainPendingCloneCleanup(cloneErr)

	// Environment wins the retry gate after its status preflight and enters
	// the Host Release callback. A concurrent secondary owner must not run
	// the same callback or steal the Environment's retry obligation.
	closeDone := make(chan error, 1)
	go func() { closeDone <- env.Close() }()
	<-lease.entered

	if err := pending.Retry(); !errors.Is(err, runtime.ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("secondary Retry during Environment cleanup = %v, want ErrObjectReferenceReleaseInProgress", err)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while Environment retry is in flight = %d, want 2", got)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("detached Environment batch unexpectedly reappeared before callback completion: queue=%d", got)
	}

	close(lease.release)
	if err := <-closeDone; err != nil {
		t.Fatalf("Environment.Close after owning retry completes: %v", err)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent Retry after Environment completion: %v", err)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("final Release calls = %d, want exactly 2", got)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("final Environment rollback queue = %d, want 0", got)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close after owning the retry")
	}
}
