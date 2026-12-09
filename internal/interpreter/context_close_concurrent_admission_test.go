package interpreter

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestConcurrentContextCloseHasSingleTeardownOwner(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	closeResult := make(chan error, 1)
	cleanupCalls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		cleanupCalls++
		close(entered)
		<-release
		return nil
	}); err != nil {
		t.Fatalf("retain blocking cleanup: %v", err)
	}

	go func() {
		closeResult <- ctx.Close()
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("first Context.Close did not enter its cleanup callback")
	}

	if !ctx.closingState.Load() || ctx.closedState.Load() {
		close(release)
		t.Fatalf("context state during teardown: closing=%t closed=%t, want closing=true closed=false",
			ctx.closingState.Load(), ctx.closedState.Load())
	}

	// Keep the owner inside its callback while a burst of independent callers
	// attempts to enter Close. Every contender must be rejected before it can
	// detach or drain the same cleanup queue.
	const contenders = 32
	start := make(chan struct{})
	results := make(chan error, contenders)
	var ready sync.WaitGroup
	ready.Add(contenders)
	for i := 0; i < contenders; i++ {
		go func() {
			ready.Done()
			<-start
			results <- ctx.Close()
		}()
	}
	ready.Wait()
	close(start)
	for i := 0; i < contenders; i++ {
		select {
		case err := <-results:
			if !errors.Is(err, ErrEvaluationContextCloseReentrant) {
				close(release)
				t.Fatalf("concurrent Context.Close = %v, want ErrEvaluationContextCloseReentrant", err)
			}
		case <-time.After(5 * time.Second):
			close(release)
			t.Fatal("concurrent Context.Close contender did not return")
		}
	}

	close(release)
	select {
	case err := <-closeResult:
		if err != nil {
			t.Fatalf("first Context.Close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first Context.Close did not finish after cleanup callback was released")
	}

	if cleanupCalls != 1 {
		t.Fatalf("cleanup callback calls = %d, want exactly 1", cleanupCalls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() {
		t.Fatalf("context completion state: closing=%t closed=%t, want closing=false closed=true",
			ctx.closingState.Load(), ctx.closedState.Load())
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after completion = %v, want nil", err)
	}
	if cleanupCalls != 1 {
		t.Fatalf("cleanup callback calls after idempotent Close = %d, want exactly 1", cleanupCalls)
	}
}

func TestContextRejectsCleanupRetentionFromCloseCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var lateCleanupCalls int
	var admissionErr error

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		admissionErr = ctx.RetainHostArgumentTransactionCleanup(func() error {
			lateCleanupCalls++
			return nil
		})
		return nil
	}); err != nil {
		t.Fatalf("retain original cleanup: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close: %v", err)
	}
	if !errors.Is(admissionErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("cleanup retention from active Close callback = %v, want ErrEvaluationContextCloseReentrant", admissionErr)
	}
	if lateCleanupCalls != 0 {
		t.Fatalf("late cleanup calls = %d, want 0; rejected work must remain caller-owned", lateCleanupCalls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() {
		t.Fatalf("context state after Close: closing=%t closed=%t, want false/true",
			ctx.closingState.Load(), ctx.closedState.Load())
	}
}
