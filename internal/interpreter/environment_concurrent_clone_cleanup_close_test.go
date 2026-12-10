package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestEnvironmentCloseRejectsConcurrentCloseWhileCloneRollbackIsInFlight(t *testing.T) {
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

	firstClose := make(chan error, 1)
	go func() { firstClose <- env.Close() }()
	<-lease.entered

	// The first Close owns the detached retry batch and is currently inside a
	// Host Release callback. A second Close must fail admission immediately;
	// it must not inspect or retry the detached handle concurrently.
	if err := env.Close(); !errors.Is(err, ErrEnvironmentClosing) {
		t.Fatalf("concurrent Environment.Close = %v, want ErrEnvironmentClosing", err)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while first Close is blocked = %d, want 2", got)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("detached clone cleanup unexpectedly returned to live queue: %d", got)
	}

	close(lease.release)
	if err := <-firstClose; err != nil {
		t.Fatalf("first Environment.Close: %v", err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Environment.Close after completion: %v", err)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("final Release calls = %d, want exactly 2", got)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("final clone cleanup queue = %d, want 0", got)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close")
	}
}
