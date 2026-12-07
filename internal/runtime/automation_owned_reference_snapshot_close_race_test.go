package runtime

import (
	"sync"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceSnapshotCleanupFailureAfterCloseIsRetried(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var callbackMu sync.Mutex
	callbacks := 0
	initial := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			callbackMu.Lock()
			callbacks++
			first := callbacks == 1
			callbackMu.Unlock()
			if first {
				close(started)
				<-release
			}
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/snapshot-close-race", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	snapshotOwner := initial.lastClone
	if snapshotOwner == nil {
		t.Fatal("Read did not create an independently owned snapshot")
	}

	snapshotDone := make(chan error, 1)
	go func() { snapshotDone <- cell.closeSnapshot(snapshot) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("snapshot Release callback did not start")
	}

	if err := cell.Close(); err == nil {
		t.Fatal("Close should report the initial owner's transient Release failure")
	}
	close(release)

	select {
	case err := <-snapshotDone:
		if err == nil {
			t.Fatal("snapshot cleanup should report its first transient Release failure")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("snapshot cleanup did not finish after callback was unblocked")
	}
	if snapshotOwner.closeCalls != 2 {
		t.Fatalf("snapshot Release attempts = %d, want failed attempt plus immediate retry", snapshotOwner.closeCalls)
	}
	cell.mu.Lock()
	pendingOwners, pendingScopes := len(cell.pending), len(cell.pendingCleanup)
	cell.mu.Unlock()
	if pendingOwners != 1 || pendingScopes != 0 {
		t.Fatalf("pending cleanup before final retry = (%d owners, %d scopes), want (1, 0)", pendingOwners, pendingScopes)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("retry original cell owner cleanup: %v", err)
	}
	cell.mu.Lock()
	pendingOwners, pendingScopes = len(cell.pending), len(cell.pendingCleanup)
	cell.mu.Unlock()
	if pendingOwners != 0 || pendingScopes != 0 {
		t.Fatalf("pending cleanup after final retry = (%d owners, %d scopes), want (0, 0)", pendingOwners, pendingScopes)
	}
}

