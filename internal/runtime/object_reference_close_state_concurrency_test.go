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

func TestObjectReferenceCloseStateRemainsRetryableAfterReleasePanic(t *testing.T) {
	state := &objectReferenceCloseState{}
	panicValue := errors.New("native Release panic")
	var releases atomic.Int32

	func() {
		defer func() {
			if recovered := recover(); recovered != panicValue {
				t.Fatalf("Release panic = %v, want original panic value", recovered)
			}
		}()
		_ = state.close(func() error {
			releases.Add(1)
			panic(panicValue)
		})
	}()

	if err := state.close(func() error {
		releases.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("retry after Release panic: %v", err)
	}
	if got := releases.Load(); got != 2 {
		t.Fatalf("Release callback count = %d, want 2", got)
	}
	if err := state.close(func() error {
		releases.Add(100)
		return nil
	}); err != nil {
		t.Fatalf("close after successful retry: %v", err)
	}
	if got := releases.Load(); got != 2 {
		t.Fatalf("Release callback count after idempotent close = %d, want 2", got)
	}
}

func TestObjectReferenceCloseStateConcurrentContendersNeverDoubleRelease(t *testing.T) {
	state := &objectReferenceCloseState{}
	const contenders = 12
	entered := make(chan struct{})
	unblock := make(chan struct{})
	var releases atomic.Int32
	firstDone := make(chan error, 1)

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
		t.Fatal("initial Release callback did not start")
	}

	start := make(chan struct{})
	errs := make(chan error, contenders)
	var wg sync.WaitGroup
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- state.close(func() error {
				releases.Add(100)
				return nil
			})
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
			t.Errorf("concurrent contender error = %v, want ErrObjectReferenceReleaseInProgress", err)
		}
	}
	close(unblock)
	if err := <-firstDone; err != nil {
		t.Fatalf("initial Release: %v", err)
	}
	if got := releases.Load(); got != 1 {
		t.Fatalf("Release callback count = %d, want exactly one", got)
	}
}
