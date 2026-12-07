package runtime

import (
	"testing"
	"time"
)

func TestAutomationOwnedReferenceCellReadRetainsDetachedOwnerAfterWriteReleaseFailure(t *testing.T) {
	oldGate := &pinnedReadCleanupGate{failFirstClose:true}
	cell, err := NewAutomationOwnedReferenceCell("com/cell-read-write-cleanup", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value:&pinnedReadCleanupObject{gate:oldGate},
	})
	if err != nil { t.Fatal(err) }

	oldGate.mu.Lock()
	oldGate.blockClone = true
	oldGate.cloneStarted = make(chan struct{})
	oldGate.cloneRelease = make(chan struct{})
	started, release := oldGate.cloneStarted, oldGate.cloneRelease
	oldGate.mu.Unlock()

	readDone := make(chan error, 1)
	go func() {
		_, _, readErr := cell.Read()
		readDone <- readErr
	}()
	select {
	case <-started:
	case <-time.After(2*time.Second):
		t.Fatal("cell Read snapshot clone did not reach barrier")
	}

	newGate := &pinnedReadCleanupGate{}
	if err := cell.Write(AutomationValue{
		VARTYPE: AutomationVTUnknown, Value:&pinnedReadCleanupObject{gate:newGate},
	}); err != nil {
		t.Fatalf("Write replacing pinned owner: %v", err)
	}
	close(release)
	select {
	case err := <-readDone:
		if err == nil { t.Fatal("Read should report deferred final Release failure") }
	case <-time.After(2*time.Second):
		t.Fatal("Read did not finish after clone barrier was released")
	}

	oldGate.mu.Lock()
	closeCalls := oldGate.closeCalls
	oldGate.mu.Unlock()
	if closeCalls != 2 {
		t.Fatalf("old owner Release attempts = %d, want failed deferred release plus snapshot cleanup", closeCalls)
	}

	cell.mu.Lock()
	pending := len(cell.pending)
	retained := false
	for _, owner := range cell.pending {
		if owner != nil { retained = true }
	}
	cell.mu.Unlock()
	if pending != 1 || !retained {
		t.Fatalf("cell pending owners = %d, want exactly the detached owner", pending)
	}

	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup detached owner: %v", err)
	}
	cell.mu.Lock()
	pending = len(cell.pending)
	cell.mu.Unlock()
	if pending != 0 { t.Fatalf("pending owners after retry = %d, want 0", pending) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}
