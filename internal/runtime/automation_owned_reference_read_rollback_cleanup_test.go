package runtime

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

type pinnedReadCleanupGate struct {
	mu sync.Mutex
	blockClone bool
	cloneStarted chan struct{}
	cloneRelease chan struct{}
	closeCalls int
	failFirstClose bool
}

type pinnedReadCleanupObject struct { gate *pinnedReadCleanupGate }

func (o *pinnedReadCleanupObject) CloneAutomationObjectReference() (Object, error) {
	o.gate.mu.Lock()
	block, started, release := o.gate.blockClone, o.gate.cloneStarted, o.gate.cloneRelease
	o.gate.mu.Unlock()
	if block {
		close(started)
		<-release
	}
	return &pinnedReadCleanupObject{gate:o.gate}, nil
}

func (o *pinnedReadCleanupObject) Close() error {
	o.gate.mu.Lock()
	defer o.gate.mu.Unlock()
	o.gate.closeCalls++
	if o.gate.failFirstClose && o.gate.closeCalls == 1 {
		return fmt.Errorf("transient pinned snapshot Release failure")
	}
	return nil
}

func TestAutomationOwnedReferenceReadRetainsOwnerWhenRollbackFinalReleaseFails(t *testing.T) {
	gate := &pinnedReadCleanupGate{failFirstClose:true}
	cell, err := NewAutomationOwnedReferenceCell("com/read-rollback-cleanup", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value:&pinnedReadCleanupObject{gate:gate},
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	tx.mu.Lock()
	snapshotOwner := tx.snapshots[cell].owner
	tx.mu.Unlock()

	gate.mu.Lock()
	gate.blockClone = true
	gate.cloneStarted = make(chan struct{})
	gate.cloneRelease = make(chan struct{})
	started, release := gate.cloneStarted, gate.cloneRelease
	gate.mu.Unlock()

	readDone := make(chan error, 1)
	go func() {
		_, readErr := tx.Read(cell)
		readDone <- readErr
	}()
	select {
	case <-started:
	case <-time.After(2*time.Second):
		t.Fatal("Read snapshot clone did not reach barrier")
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback with active Read pin: %v", err)
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || cleanupComplete {
		t.Fatalf("lifecycle while Read is in flight = (%s, %v), want (rolled_back, false)", state, cleanupComplete)
	}
	close(release)
	select {
	case err := <-readDone:
		if err == nil { t.Fatal("Read should report final snapshot Release failure") }
	case <-time.After(2*time.Second):
		t.Fatal("Read did not finish after clone barrier was released")
	}

	tx.mu.Lock()
	pending := len(tx.pending)
	retained := pending == 1 && tx.pending[0] == snapshotOwner
	tx.mu.Unlock()
	if pending != 1 {
		t.Fatalf("transaction pending owners = %d, want 1", pending)
	}
	if !retained { t.Fatal("transaction did not retain the pinned snapshot owner") }
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !cleanupComplete {
		t.Fatalf("lifecycle after Read cleanup retry = (%s, %v), want (rolled_back, true)", state, cleanupComplete)
	}
	tx.mu.Lock()
	pending = len(tx.pending)
	tx.mu.Unlock()
	if pending != 0 { t.Fatalf("pending owners after retry = %d, want 0", pending) }

	if err := cell.Close(); err != nil { t.Fatal(err) }
}
