package runtime

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestAutomationOwnedValueConcurrentCloseIsNotLostDuringPendingRetry(t *testing.T) {
	current := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: current})
	if err != nil {
		t.Fatal(err)
	}

	var block atomic.Bool
	started := make(chan struct{})
	release := make(chan struct{})
	rejected := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			if block.Load() {
				select {
				case <-started:
				default:
					close(started)
				}
				<-release
			}
			return nil
		},
	}
	if _, err := owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: rejected}); err == nil {
		t.Fatal("Replace should fail while rejected value's first cleanup fails")
	}
	pending := rejected.lastClone
	if pending == nil || pending.closeCalls != 1 {
		t.Fatalf("rejected clone close calls = %v, want one failed attempt", pending)
	}
	pending.failFirst = false
	block.Store(true)

	retryDone := make(chan error, 1)
	go func() { retryDone <- owner.RetryPendingCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("pending cleanup callback did not start")
	}

	if err := owner.Close(); err != nil {
		t.Fatalf("concurrent Close: %v", err)
	}
	if current.closed != 0 {
		t.Fatal("current value closed before pending cleanup callback completed")
	}
	close(release)

	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("RetryPendingCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending cleanup retry did not finish")
	}
	if current.closed != 1 {
		t.Fatalf("current value close count = %d, want 1; concurrent Close request was lost", current.closed)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if current.closed != 1 {
		t.Fatalf("current value was closed repeatedly: %d", current.closed)
	}
}
