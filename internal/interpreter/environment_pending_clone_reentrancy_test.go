package interpreter

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

var (
	errReentrantCloneAcquire = errors.New("injected reentrant clone acquisition failure")
	errReentrantCloneRelease = errors.New("injected reentrant clone release failure")
	errReentrantClonePanic   = errors.New("injected panic after reentrant cleanup registration")
)

type reentrantCloneLease struct {
	close func() error
}

func (lease *reentrantCloneLease) Close() error {
	if lease == nil || lease.close == nil {
		return nil
	}
	return lease.close()
}

type reentrantCloneSource struct {
	lease runtime.ObjectReferenceLease
}

func (source *reentrantCloneSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return source.lease, errReentrantCloneAcquire
}

func makeReentrantCloneFailure(closeFn func() error) (runtime.Variant, error) {
	value := runtime.ObjectValue(&reentrantCloneSource{
		lease: &reentrantCloneLease{close: closeFn},
	})
	_, err := runtime.CloneOwnedObjectReferences(value)
	if !errors.Is(err, errReentrantCloneAcquire) || !errors.Is(err, errReentrantCloneRelease) {
		return runtime.Variant{}, fmt.Errorf("prepare failed clone: %w", err)
	}
	return value, err
}

func TestEnvironmentDetachedCloneBatchPreservesReentrantRegistrationAfterPanic(t *testing.T) {
	env := NewEnvironment()

	var firstErr error
	firstAttempts := 0
	firstValue, err := makeReentrantCloneFailure(func() error {
		firstAttempts++
		switch firstAttempts {
		case 1:
			return errReentrantCloneRelease
		case 2:
			// The first handle is still part of the detached batch. Re-registering
			// it must be deduplicated, while a distinct handle must enter the live
			// queue and survive the panic below.
			env.retainPendingCloneCleanup(firstErr)
			env.retainPendingCloneCleanup(secondErr)
			panic(errReentrantClonePanic)
		default:
			return nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	_, firstErr = runtime.CloneOwnedObjectReferences(firstValue)
	if !errors.Is(firstErr, errReentrantCloneAcquire) || !errors.Is(firstErr, errReentrantCloneRelease) {
		t.Fatalf("first clone error = %v, want acquisition and rollback errors", firstErr)
	}

	secondAttempts := 0
	secondValue, err := makeReentrantCloneFailure(func() error {
		secondAttempts++
		if secondAttempts == 1 {
			return errReentrantCloneRelease
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, secondErr := runtime.CloneOwnedObjectReferences(secondValue)
	if !errors.Is(secondErr, errReentrantCloneAcquire) || !errors.Is(secondErr, errReentrantCloneRelease) {
		t.Fatalf("second clone error = %v, want acquisition and rollback errors", secondErr)
	}

	env.retainPendingCloneCleanup(firstErr)
	if got := env.pendingCloneCleanupCount(); got != 1 {
		t.Fatalf("initial queue length = %d, want 1", got)
	}

	closeErr := env.Close()
	if closeErr == nil {
		t.Fatal("first Close unexpectedly succeeded after reentrant cleanup panic")
	}
	if firstAttempts != 2 || secondAttempts != 1 {
		t.Fatalf("release attempts after panic = first:%d second:%d, want 2/1", firstAttempts, secondAttempts)
	}

	env.pendingCloneCleanupMu.Lock()
	queue := append([]*runtime.PendingObjectReferenceCleanup(nil), env.pendingCloneCleanup...)
	env.pendingCloneCleanupMu.Unlock()
	if len(queue) != 2 {
		t.Fatalf("queue after panic = %d, want 2 retained obligations", len(queue))
	}
	var firstPending, secondPending *runtime.PendingObjectReferenceCleanup
	if !errors.As(firstErr, &firstPending) || !errors.As(secondErr, &secondPending) {
		t.Fatal("clone errors did not expose pending cleanup handles")
	}
	if queue[0] != firstPending || queue[1] != secondPending {
		t.Fatal("retry queue lost FIFO order: older failed handle must precede callback-enqueued handle")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("queue after successful retry = %d, want 0", got)
	}
	if firstAttempts != 3 || secondAttempts != 2 {
		t.Fatalf("final release attempts = first:%d second:%d, want 3/2", firstAttempts, secondAttempts)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete after both obligations were discharged")
	}
}
