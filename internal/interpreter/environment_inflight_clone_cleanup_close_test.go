package interpreter

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestEnvironmentClosePreservesCloneCleanupRetainedDuringExternalRetry(t *testing.T) {
	env := NewEnvironment()
	entered := make(chan struct{})
	release := make(chan struct{})
	releaseCalls := 0

	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		switch releaseCalls {
		case 1:
			return errors.New("initial rollback release failure")
		case 2:
			close(entered)
			<-release
			return nil
		default:
			return fmt.Errorf("unexpected extra Release attempt %d", releaseCalls)
		}
	}}
	pendingErr := pendingCloneCleanupForTest(t, lease)
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(pendingErr, &pending) || pending == nil {
		t.Fatalf("pending cleanup handle unavailable: %v", pendingErr)
	}

	// Another owner starts retrying the same handle. Environment must retain
	// the in-flight obligation rather than dropping it as already complete.
	retryDone := make(chan error, 1)
	go func() { retryDone <- pending.Retry() }()
	<-entered

	env.retainPendingCloneCleanup(pendingErr)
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
	if releaseCalls != 2 {
		t.Fatalf("Release calls while external retry is blocked = %d, want 2", releaseCalls)
	}

	close(release)
	if err := <-retryDone; err != nil {
		t.Fatalf("external retry: %v", err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("second Environment.Close should drain completed handoff: %v", err)
	}
	if releaseCalls != 2 || env.pendingCloneCleanupCount() != 0 {
		t.Fatalf("final state: Release calls=%d queued=%d, want 2/0",
			releaseCalls, env.pendingCloneCleanupCount())
	}
}
