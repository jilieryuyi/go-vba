package runtime

import (
	"testing"
	"time"
)

func TestAutomationOwnedReferenceWriteRejectedAfterCloseRetriesCandidateCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	candidate := &reentrantOwnedReferenceObject{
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
	cell, err := NewAutomationOwnedReferenceCell("com/write-rejected-after-close", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	writeDone := make(chan error, 1)
	go func() {
		writeDone <- cell.Write(AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: candidate,
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("rejected candidate's Release callback did not start")
	}
	close(release)

	select {
	case err := <-writeDone:
		if err == nil {
			t.Fatal("Write to closed cell should fail")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("rejected Write did not finish after Release callback was unblocked")
	}

	if candidate.lastClone == nil {
		t.Fatal("candidate was not cloned")
	}
	if candidate.lastClone.closeCalls != 2 {
		t.Fatalf("candidate Release attempts = %d, want failed attempt plus immediate retry", candidate.lastClone.closeCalls)
	}
	cell.mu.Lock()
	pendingOwners, pendingScopes := len(cell.pending), len(cell.pendingCleanup)
	cell.mu.Unlock()
	if pendingOwners != 0 || pendingScopes != 0 {
		t.Fatalf("pending cleanup after rejected Write = (%d owners, %d scopes), want (0, 0)", pendingOwners, pendingScopes)
	}
}
