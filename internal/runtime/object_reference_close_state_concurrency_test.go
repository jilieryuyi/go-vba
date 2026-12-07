package runtime

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestObjectReferenceCloseStateRejectsReentrantRelease(t *testing.T) {
	state := &objectReferenceCloseState{}
	var releases atomic.Int32
	var nestedErr error

	err := state.close(func() error {
		releases.Add(1)
		nestedErr = state.close(func() error {
			releases.Add(100)
			return nil
		})
		return nil
	})
	if err != nil {
		t.Fatalf("outer close: %v", err)
	}
	if !errors.Is(nestedErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("reentrant close error = %v, want ErrObjectReferenceReleaseInProgress", nestedErr)
	}
	if got := releases.Load(); got != 1 {
		t.Fatalf("release callback count = %d, want 1", got)
	}

	// A completed outer release makes later closes idempotent.
	if err := state.close(func() error {
		releases.Add(1000)
		return nil
	}); err != nil {
		t.Fatalf("close after successful release: %v", err)
	}
	if got := releases.Load(); got != 1 {
		t.Fatalf("release callback count after repeated close = %d, want 1", got)
	}
}

func TestObjectReferenceCloseStateSerializesConcurrentReleaseAttempts(t *testing.T) {
	state := &objectReferenceCloseState{}
	entered := make(chan struct{})
	unblock := make(chan struct{})
	firstDone := make(chan error, 1)
	var releases atomic.Int32

	go func() {
		firstDone <- state.close(func() error {
			releases.Add(1)
			close(entered)
			<-unblock
			return nil
		})
	}()

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first release callback did not start")
	}

	secondErr := state.close(func() error {
		releases.Add(100)
		return nil
	})
	if !errors.Is(secondErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("concurrent close error = %v, want ErrObjectReferenceReleaseInProgress", secondErr)
	}
	if got := releases.Load(); got != 1 {
		t.Fatalf("release callback count while first close is active = %d, want 1", got)
	}

	close(unblock)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first close did not finish")
	}

	// The state is now closed; a later attempt must be a no-op.
	if err := state.close(func() error {
		releases.Add(1000)
		return nil
	}); err != nil {
		t.Fatalf("close after concurrent release: %v", err)
	}
	if got := releases.Load(); got != 1 {
		t.Fatalf("total release callback count = %d, want 1", got)
	}
}

func TestObjectReferenceCloseStateAllowsRetryAfterConcurrentReleaseError(t *testing.T) {
	state := &objectReferenceCloseState{}
	var releases atomic.Int32
	transient := errors.New("transient release failure")

	if err := state.close(func() error {
		releases.Add(1)
		return transient
	}); !errors.Is(err, transient) {
		t.Fatalf("first close error = %v, want transient error", err)
	}
	if err := state.close(func() error {
		releases.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("retry close: %v", err)
	}
	if got := releases.Load(); got != 2 {
		t.Fatalf("release callback count after retry = %d, want 2", got)
	}
}
