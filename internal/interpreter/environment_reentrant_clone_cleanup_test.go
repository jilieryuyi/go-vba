package interpreter

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type reentrantCloneCleanupLease struct {
	close func() error
}

func (l *reentrantCloneCleanupLease) Close() error {
	if l == nil || l.close == nil {
		return nil
	}
	return l.close()
}

type reentrantCloneCleanupOwner struct {
	retainErr error
	lease     runtime.ObjectReferenceLease
}

func (o *reentrantCloneCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return o.lease, o.retainErr
}

func pendingCloneCleanupForTest(t *testing.T, lease runtime.ObjectReferenceLease) error {
	t.Helper()
	owner := &reentrantCloneCleanupOwner{
		retainErr: errors.New("injected retain failure"),
		lease:     lease,
	}
	_, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want rollback cleanup error")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("CloneOwnedObjectReferences error = %T (%v), want pending cleanup", err, err)
	}
	return err
}

func TestEnvironmentClosePreservesReentrantPendingCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	var events []string
	outerCalls := 0
	nestedCalls := 0
	nestedRegistered := false

	var nestedErr error
	outerLease := &reentrantCloneCleanupLease{close: func() error {
		outerCalls++
		switch outerCalls {
		case 1:
			return errors.New("outer initial rollback failure")
		case 2:
			events = append(events, "outer-retry")
			if !nestedRegistered {
				nestedRegistered = true
				nestedLease := &reentrantCloneCleanupLease{close: func() error {
					nestedCalls++
					if nestedCalls == 1 {
						events = append(events, "nested-initial")
						return errors.New("nested initial rollback failure")
					}
					events = append(events, "nested-retry")
					return nil
				}}
				nestedErr = pendingCloneCleanupForTest(t, nestedLease)
				env.retainPendingCloneCleanup(nestedErr)
			}
			return errors.New("outer retry failure")
		default:
			events = append(events, "outer-final")
			return nil
		}
	}}
	env.retainPendingCloneCleanup(pendingCloneCleanupForTest(t, outerLease))
	// Ignore the initial rollback attempts performed while constructing the
	// pending handles; only teardown/retry order is relevant below.
	events = nil

	if err := env.Close(); err == nil {
		t.Fatal("first Close should retain both failed cleanup obligations")
	}
	if got := len(env.pendingCloneCleanup); got != 2 {
		t.Fatalf("pending clone cleanups after first Close = %d, want 2", got)
	}
	if want := []string{"outer-retry", "nested-initial"}; fmt.Sprint(events) != fmt.Sprint(want) {
		t.Fatalf("first Close events = %v, want %v", events, want)
	}

	events = nil
	if err := env.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got := len(env.pendingCloneCleanup); got != 0 {
		t.Fatalf("pending clone cleanups after retry = %d, want 0", got)
	}
	if want := []string{"outer-final", "nested-retry"}; fmt.Sprint(events) != fmt.Sprint(want) {
		t.Fatalf("second Close events = %v, want %v", events, want)
	}
}
