package runtime

import (
	"testing"
	"time"
)

func TestAutomationOwnedReferenceWriteFailureAfterConcurrentCloseIsRetried(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	initial := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			select {
			case <-started:
			default:
				close(started)
			}
			<-release
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/write-close-race", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil {
		t.Fatal(err)
	}

	writeDone := make(chan error, 1)
	go func() {
		writeDone <- cell.Write(AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{},
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("old owner's Release callback did not start")
	}

	// Close sees the newly published owner, but the old owner's Release has
	// not yet failed and therefore is not in the pending queue.
	if err := cell.Close(); err != nil {
		t.Fatalf("concurrent Close: %v", err)
	}
	close(release)

	select {
	case err := <-writeDone:
		if err == nil {
			t.Fatal("Write should report its first transient old-owner cleanup failure")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Write did not finish after Release callback was unblocked")
	}

	if initial.closeCalls != 2 {
		t.Fatalf("old owner's Release attempts = %d, want failed attempt plus teardown retry", initial.closeCalls)
	}
	cell.mu.Lock()
	pendingOwners, pendingScopes := len(cell.pending), len(cell.pendingCleanup)
	cell.mu.Unlock()
	if pendingOwners != 0 || pendingScopes != 0 {
		t.Fatalf("pending cleanup after completed Close/Write race = (%d owners, %d scopes), want (0, 0)", pendingOwners, pendingScopes)
	}
}
