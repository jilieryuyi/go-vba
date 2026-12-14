package govba

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type hostCloseReentrantCleanupOwner struct {
	retains         int
	releases        int
	releaseFailures int
	afterRelease    func()
}

type hostCloseReentrantCleanupLease struct {
	owner  *hostCloseReentrantCleanupOwner
	closed bool
}

func (owner *hostCloseReentrantCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	owner.retains++
	return &hostCloseReentrantCleanupLease{owner: owner}, nil
}

func (lease *hostCloseReentrantCleanupLease) Close() error {
	if lease.closed {
		return nil
	}
	if lease.owner.releaseFailures > 0 {
		lease.owner.releaseFailures--
		return errors.New("injected reentrant cleanup Release failure")
	}
	lease.closed = true
	lease.owner.releases++
	if lease.owner.afterRelease != nil {
		lease.owner.afterRelease()
	}
	return nil
}

type reentrantHostCloseCleanupTransaction struct {
	*bridgeTestTransaction
	adapter    *publicHostArgumentTransactionAdapter
	owner      *hostCloseReentrantCleanupOwner
	closeCalls int
}

func (tx *reentrantHostCloseCleanupTransaction) Close() error {
	tx.closeCalls++
	pending, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(tx.owner))
	if err != nil {
		return err
	}
	tx.adapter.retainPendingStageCleanup(pending)
	return nil
}

func TestPublicHostTransactionAdapterRetriesCleanupRegisteredByHostClose(t *testing.T) {
	owner := &hostCloseReentrantCleanupOwner{}
	tx := &reentrantHostCloseCleanupTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		owner: owner,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	tx.adapter = adapter

	firstErr := adapter.Close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "cleanup registered during Host Close") {
		t.Fatalf("first Close error = %v, want Host Close cleanup barrier error", firstErr)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after first pass = %d, want 1", tx.closeCalls)
	}
	if owner.retains != 1 || owner.releases != 0 {
		t.Fatalf("native lease after Host Close callback = (retains=%d, releases=%d), want (1, 0)", owner.retains, owner.releases)
	}
	adapter.mu.Lock()
	pending := len(adapter.pendingStageCleanup)
	hostCloseComplete := adapter.hostCloseComplete
	closed := adapter.closed
	adapter.mu.Unlock()
	if pending != 1 || !hostCloseComplete || closed {
		t.Fatalf("state after Host Close callback = (pending=%d, hostCloseComplete=%v, closed=%v), want (1, true, false)", pending, hostCloseComplete, closed)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close should drain callback-registered cleanup: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after cleanup retry = %d, want 1 (do not repeat successful Host Close)", tx.closeCalls)
	}
	adapter.mu.Lock()
	pending = len(adapter.pendingStageCleanup)
	closed = adapter.closed
	adapter.mu.Unlock()
	if pending != 0 || !closed {
		t.Fatalf("final state = (pending=%d, closed=%v), want (0, true)", pending, closed)
	}
	if owner.releases != 1 {
		t.Fatalf("native lease releases after retry = %d, want 1", owner.releases)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after idempotent Close = %d, want 1", tx.closeCalls)
	}
}


func TestPublicHostTransactionAdapterRetriesFailedReentrantHostCloseCleanup(t *testing.T) {
	owner := &hostCloseReentrantCleanupOwner{releaseFailures: 1}
	tx := &reentrantHostCloseCleanupTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		owner: owner,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	tx.adapter = adapter

	firstErr := adapter.Close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "cleanup registered during Host Close") {
		t.Fatalf("first Close error = %v, want reentrant cleanup barrier", firstErr)
	}
	if tx.closeCalls != 1 || owner.retains != 1 || owner.releases != 0 {
		t.Fatalf("after Host Close callback: close=%d retain=%d release=%d, want 1/1/0", tx.closeCalls, owner.retains, owner.releases)
	}

	secondErr := adapter.Close()
	if secondErr == nil || !strings.Contains(secondErr.Error(), "injected reentrant cleanup Release failure") {
		t.Fatalf("second Close error = %v, want injected cleanup Release failure", secondErr)
	}
	if tx.closeCalls != 1 || owner.releases != 0 {
		t.Fatalf("after failed cleanup retry: close=%d releases=%d, want 1/0", tx.closeCalls, owner.releases)
	}
	adapter.mu.Lock()
	pending := len(adapter.pendingStageCleanup)
	closed := adapter.closed
	adapter.mu.Unlock()
	if pending != 1 || closed {
		t.Fatalf("state after failed cleanup retry = (pending=%d, closed=%v), want (1, false)", pending, closed)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("third Close should finish pending cleanup: %v", err)
	}
	if tx.closeCalls != 1 || owner.releases != 1 {
		t.Fatalf("after successful cleanup retry: close=%d releases=%d, want 1/1", tx.closeCalls, owner.releases)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("final idempotent Close: %v", err)
	}
	if tx.closeCalls != 1 || owner.releases != 1 {
		t.Fatalf("final counts: close=%d releases=%d, want 1/1", tx.closeCalls, owner.releases)
	}
}


type panicOnceHostCloseTransaction struct {
	*bridgeTestTransaction
	closeCalls int
}

func (tx *panicOnceHostCloseTransaction) Close() error {
	tx.closeCalls++
	if tx.closeCalls == 1 {
		panic("injected Host Close panic")
	}
	return nil
}

func TestPublicHostTransactionAdapterRetriesHostCloseAfterCallbackPanic(t *testing.T) {
	tx := &panicOnceHostCloseTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}

	firstErr := adapter.Close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "injected Host Close panic") {
		t.Fatalf("first Close error = %v, want recovered Host Close panic", firstErr)
	}
	adapter.mu.Lock()
	firstClosed := adapter.closed
	firstHostCloseComplete := adapter.hostCloseComplete
	firstCloseInProgress := adapter.closeInProgress
	adapter.mu.Unlock()
	if firstClosed || firstHostCloseComplete || firstCloseInProgress {
		t.Fatalf("state after Host Close panic = (closed=%v, hostCloseComplete=%v, closeInProgress=%v), want (false, false, false)", firstClosed, firstHostCloseComplete, firstCloseInProgress)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close should retry Host callback after panic: %v", err)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Host Close calls = %d, want 2 (one panic and one successful retry)", tx.closeCalls)
	}
	adapter.mu.Lock()
	closed := adapter.closed
	hostCloseComplete := adapter.hostCloseComplete
	adapter.mu.Unlock()
	if !closed || !hostCloseComplete {
		t.Fatalf("final state = (closed=%v, hostCloseComplete=%v), want (true, true)", closed, hostCloseComplete)
	}
}


// TestPublicHostTransactionAdapterRetriesCleanupRegisteredDuringCleanupRetry
// verifies that a Release callback may transfer another cleanup obligation while
// Close is draining a detached batch. The new obligation must form a barrier
// even though the underlying Host Close already completed successfully.
func TestPublicHostTransactionAdapterRetriesCleanupRegisteredDuringCleanupRetry(t *testing.T) {
	owner := &hostCloseReentrantCleanupOwner{}
	tx := &reentrantHostCloseCleanupTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		owner: owner,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	tx.adapter = adapter

	spawned := false
	owner.afterRelease = func() {
		if spawned {
			return
		}
		spawned = true
		pending, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
		if err != nil {
			t.Errorf("clone reentrant cleanup lease: %v", err)
			return
		}
		adapter.retainPendingStageCleanup(pending)
	}

	firstErr := adapter.Close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "cleanup registered during Host Close") {
		t.Fatalf("first Close error = %v, want Host Close cleanup barrier", firstErr)
	}
	if tx.closeCalls != 1 || owner.retains != 1 || owner.releases != 0 {
		t.Fatalf("first pass counts = (close=%d, retain=%d, release=%d), want (1, 1, 0)", tx.closeCalls, owner.retains, owner.releases)
	}

	secondErr := adapter.Close()
	if secondErr == nil || !strings.Contains(secondErr.Error(), "cleanup registered during Close") {
		t.Fatalf("second Close error = %v, want barrier for cleanup registered during retry", secondErr)
	}
	adapter.mu.Lock()
	pending := len(adapter.pendingStageCleanup)
	closed := adapter.closed
	hostCloseComplete := adapter.hostCloseComplete
	adapter.mu.Unlock()
	if pending != 1 || closed || !hostCloseComplete {
		t.Fatalf("after reentrant retry = (pending=%d, closed=%v, hostCloseComplete=%v), want (1, false, true)", pending, closed, hostCloseComplete)
	}
	if tx.closeCalls != 1 || owner.retains != 2 || owner.releases != 1 {
		t.Fatalf("second pass counts = (close=%d, retain=%d, release=%d), want (1, 2, 1)", tx.closeCalls, owner.retains, owner.releases)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("third Close should drain the newly registered cleanup: %v", err)
	}
	if tx.closeCalls != 1 || owner.retains != 2 || owner.releases != 2 {
		t.Fatalf("final counts = (close=%d, retain=%d, release=%d), want (1, 2, 2)", tx.closeCalls, owner.retains, owner.releases)
	}
	adapter.mu.Lock()
	pending = len(adapter.pendingStageCleanup)
	closed = adapter.closed
	adapter.mu.Unlock()
	if pending != 0 || !closed {
		t.Fatalf("final state = (pending=%d, closed=%v), want (0, true)", pending, closed)
	}
}
