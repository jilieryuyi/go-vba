package interpreter

import (
	"errors"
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

	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		close(release)
		t.Fatalf("concurrent Context.Close = %v, want ErrEvaluationContextCloseReentrant", err)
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
	if !ctx.closedState.Load() {
		t.Fatal("context completion state was not published after the single teardown pass")
	}
}
