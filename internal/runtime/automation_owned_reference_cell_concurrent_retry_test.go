package runtime

import (
	"sync"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceCellConcurrentRetrySerializesRelease(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var callbackCalls int

	object := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			callbackCalls++
			if callbackCalls == 2 {
				once.Do(func() { close(started) })
				<-release
			}
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/concurrent-cell", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err == nil {
		t.Fatal("initial Close should retain the injected transient Release failure")
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- cell.RetryCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first retry did not enter the Release callback")
	}

	secondDone := make(chan error, 1)
	go func() { secondDone <- cell.RetryCleanup() }()
	select {
	case err := <-secondDone:
		t.Fatalf("second RetryCleanup returned while the first Release was active: %v", err)
	case <-time.After(50 * time.Millisecond):
		// The cleanup mutex must keep the second pass out of the callback.
	}

	close(release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not finish after Release returned")
	}
	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatalf("second RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second RetryCleanup did not finish after the first pass")
	}

	if callbackCalls != 2 {
		t.Fatalf("Release callback calls = %d, want 2 (one failed attempt and one successful retry)", callbackCalls)
	}
	if object.closeCalls != 2 {
		t.Fatalf("owned Release attempts = %d, want 2", object.closeCalls)
	}
	cell.mu.Lock()
	pendingOwners, pendingScopes := len(cell.pending), len(cell.pendingCleanup)
	cell.mu.Unlock()
	if pendingOwners != 0 || pendingScopes != 0 {
		t.Fatalf("pending cleanup = (%d owners, %d scopes), want (0, 0)", pendingOwners, pendingScopes)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("idempotent RetryCleanup: %v", err)
	}
	if object.closeCalls != 2 {
		t.Fatalf("successful Release was repeated: %d calls", object.closeCalls)
	}
}
