package runtime

import (
	"errors"
	"strings"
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

func TestVariantCleanupDrainPreservesReferencesRetainedDuringDrain(t *testing.T) {
	state := &objectReferenceCleanupState{}
	firstEntered := make(chan struct{})
	continueFirst := make(chan struct{})
	var orderMu sync.Mutex
	var order []string

	first := &cleanupReentrantOwner{
		onClose: func() error {
			orderMu.Lock()
			order = append(order, "first")
			orderMu.Unlock()
			close(firstEntered)
			<-continueFirst
			return nil
		},
	}
	second := &cleanupReentrantOwner{
		onClose: func() error {
			orderMu.Lock()
			order = append(order, "second")
			orderMu.Unlock()
			return nil
		},
	}
	firstOwned, err := CloneOwnedObjectReferences(ObjectValue(first))
	if err != nil {
		t.Fatalf("clone first reference: %v", err)
	}
	secondOwned, err := CloneOwnedObjectReferences(ObjectValue(second))
	if err != nil {
		t.Fatalf("clone second reference: %v", err)
	}
	state.retain(firstOwned)

	firstDone := make(chan error, 1)
	go func() { firstDone <- state.drainForClose() }()
	select {
	case <-firstEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("first Release callback did not start")
	}

	// A failed cleanup elsewhere may enqueue another value while this batch
	// is detached. The active drain must not overwrite this newly retained work.
	state.retain(secondOwned)
	state.mu.Lock()
	pendingWhileDraining, drainingWhileRetaining := len(state.pending), state.draining
	state.mu.Unlock()
	if pendingWhileDraining != 1 || !drainingWhileRetaining {
		t.Fatalf("state while retaining during drain: pending=%d draining=%t, want 1/true", pendingWhileDraining, drainingWhileRetaining)
	}

	close(continueFirst)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first drain: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first drain did not finish")
	}

	state.mu.Lock()
	pendingAfterFirstDrain, drainingAfterFirstDrain := len(state.pending), state.draining
	state.mu.Unlock()
	if pendingAfterFirstDrain != 1 || drainingAfterFirstDrain {
		t.Fatalf("state after first drain: pending=%d draining=%t, want 1/false", pendingAfterFirstDrain, drainingAfterFirstDrain)
	}
	if got := first.closes.Load(); got != 1 {
		t.Fatalf("first lease Close count = %d, want 1", got)
	}
	if got := second.closes.Load(); got != 0 {
		t.Fatalf("second lease Close count before retry = %d, want 0", got)
	}
	if err := state.drainForClose(); err != nil {
		t.Fatalf("second drain: %v", err)
	}
	if got := second.closes.Load(); got != 1 {
		t.Fatalf("second lease Close count after retry = %d, want 1", got)
	}
	orderMu.Lock()
	gotOrder := append([]string(nil), order...)
	orderMu.Unlock()
	if len(gotOrder) != 2 || gotOrder[0] != "first" || gotOrder[1] != "second" {
		t.Fatalf("Release order = %v, want [first second]", gotOrder)
	}
	state.mu.Lock()
	pending, draining := len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 0 || draining {
		t.Fatalf("final cleanup state: pending=%d draining=%t, want 0/false", pending, draining)
	}
}

func TestVariantCleanupDrainRetainsOnlyPanickingLeafForRetry(t *testing.T) {
	state := &objectReferenceCleanupState{}
	panicValue := errors.New("native Release panic")
	var orderMu sync.Mutex
	var order []string
	first := &cleanupReentrantOwner{
		onClose: func() error {
			orderMu.Lock()
			order = append(order, "first")
			orderMu.Unlock()
			panic(panicValue)
		},
	}
	second := &cleanupReentrantOwner{
		onClose: func() error {
			orderMu.Lock()
			order = append(order, "second")
			orderMu.Unlock()
			return nil
		},
	}
	firstOwned, err := CloneOwnedObjectReferences(ObjectValue(first))
	if err != nil {
		t.Fatalf("clone first reference: %v", err)
	}
	secondOwned, err := CloneOwnedObjectReferences(ObjectValue(second))
	if err != nil {
		t.Fatalf("clone second reference: %v", err)
	}
	state.retain(firstOwned)
	state.retain(secondOwned)

	err = state.drainForClose()
	if err == nil || !strings.Contains(err.Error(), panicValue.Error()) {
		t.Fatalf("first drain error = %v, want wrapped Release panic", err)
	}
	if got := first.closes.Load(); got != 1 {
		t.Fatalf("first lease Close count after panic = %d, want 1", got)
	}
	if got := second.closes.Load(); got != 1 {
		t.Fatalf("second lease Close count = %d, want 1", got)
	}
	state.mu.Lock()
	pending, draining := len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 1 || draining {
		t.Fatalf("state after panic: pending=%d draining=%t, want 1/false", pending, draining)
	}

	first.onClose = nil
	if err := state.drainForClose(); err != nil {
		t.Fatalf("retry after panic: %v", err)
	}
	if got := first.closes.Load(); got != 2 {
		t.Fatalf("first lease Close count after retry = %d, want 2", got)
	}
	if got := second.closes.Load(); got != 1 {
		t.Fatalf("second lease Close count after retry = %d, want 1 (no duplicate release)", got)
	}
	orderMu.Lock()
	gotOrder := append([]string(nil), order...)
	orderMu.Unlock()
	if len(gotOrder) != 2 || gotOrder[0] != "second" || gotOrder[1] != "first" {
		t.Fatalf("Release order = %v, want [second first]", gotOrder)
	}
	state.mu.Lock()
	pending, draining = len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 0 || draining {
		t.Fatalf("final state: pending=%d draining=%t, want 0/false", pending, draining)
	}
}
