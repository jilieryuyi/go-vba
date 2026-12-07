package runtime

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type cleanupReentrantOwner struct {
	onClose func() error
	closes  atomic.Int32
}

func (o *cleanupReentrantOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return &cleanupReentrantLease{owner: o}, nil
}

type cleanupReentrantLease struct {
	owner *cleanupReentrantOwner
}

func (l *cleanupReentrantLease) Close() error {
	l.owner.closes.Add(1)
	if l.owner.onClose != nil {
		return l.owner.onClose()
	}
	return nil
}

func TestVariantCleanupDrainRejectsReentrantDrain(t *testing.T) {
	state := &objectReferenceCleanupState{}
	owner := &cleanupReentrantOwner{}
	owner.onClose = func() error {
		return state.drainForClose()
	}

	owned, err := CloneOwnedObjectReferences(ObjectValue(owner))
	if err != nil {
		t.Fatalf("clone owned reference: %v", err)
	}
	state.retain(owned)

	err = state.drainForClose()
	if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("outer cleanup drain error = %v, want reentrant-drain error", err)
	}
	if got := owner.closes.Load(); got != 1 {
		t.Fatalf("lease Close count after reentry = %d, want 1", got)
	}
	state.mu.Lock()
	pending, draining := len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 1 || draining {
		t.Fatalf("cleanup state after reentry: pending=%d draining=%t, want 1/false", pending, draining)
	}
	owner.onClose = nil
	if err := state.drainForClose(); err != nil {
		t.Fatalf("retry cleanup drain: %v", err)
	}
	if got := owner.closes.Load(); got != 2 {
		t.Fatalf("lease Close count after retry = %d, want 2", got)
	}
	state.mu.Lock()
	pending, draining = len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 0 || draining {
		t.Fatalf("cleanup state after retry: pending=%d draining=%t, want 0/false", pending, draining)
	}
}

func TestVariantCleanupDrainSerializesConcurrentDrains(t *testing.T) {
	state := &objectReferenceCleanupState{}
	entered := make(chan struct{})
	unblock := make(chan struct{})
	owner := &cleanupReentrantOwner{
		onClose: func() error {
			close(entered)
			<-unblock
			return nil
		},
	}
	owned, err := CloneOwnedObjectReferences(ObjectValue(owner))
	if err != nil {
		t.Fatalf("clone owned reference: %v", err)
	}
	state.retain(owned)

	firstDone := make(chan error, 1)
	go func() { firstDone <- state.drainForClose() }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first cleanup callback did not start")
	}

	const contenders = 8
	start := make(chan struct{})
	errs := make(chan error, contenders)
	var wg sync.WaitGroup
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- state.drainForClose()
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
			t.Errorf("concurrent drain error = %v, want ErrObjectReferenceReleaseInProgress", err)
		}
	}
	close(unblock)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first cleanup drain: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first cleanup drain did not finish")
	}
	if got := owner.closes.Load(); got != 1 {
		t.Fatalf("lease Close count = %d, want exactly 1", got)
	}
	state.mu.Lock()
	pending, draining := len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 0 || draining {
		t.Fatalf("cleanup state after concurrent drain: pending=%d draining=%t", pending, draining)
	}
}
