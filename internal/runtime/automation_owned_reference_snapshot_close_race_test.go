package runtime

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceSnapshotCleanupFailureAfterCloseIsRetried(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	initial := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			once.Do(func() {
				close(started)
				<-release
			})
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

	if err := cell.Close(); err != nil {
		t.Fatalf("Close cell while snapshot cleanup is blocked: %v", err)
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
	if pendingOwners != 0 || pendingScopes != 0 {
		t.Fatalf("pending cleanup after snapshot/Close race = (%d owners, %d scopes), want (0, 0)", pendingOwners, pendingScopes)
	}
}

// Keep errors imported in this test file available for assertion helpers.
var _ = errors.Is
var _ = fmt.Errorf
