package runtime

import (
	"reflect"
	"sync"
	"testing"
	"time"
)

type closeDuringRetryReference struct {
	onClose func() error
}

func (reference *closeDuringRetryReference) CloneAutomationObjectReference() (Object, error) {
	return &closeDuringRetryReference{onClose: reference.onClose}, nil
}

func (reference *closeDuringRetryReference) Close() error {
	if reference.onClose != nil {
		return reference.onClose()
	}
	return nil
}

func TestAutomationOwnedReferenceCellCloseDuringRetryDrainsNewOwner(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var eventsMu sync.Mutex
	var events []string
	record := func(label string) {
		eventsMu.Lock()
		events = append(events, label)
		eventsMu.Unlock()
	}

	source := &closeDuringRetryReference{onClose: func() error {
		record("source")
		return nil
	}}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/close-during-active-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: source,
	})
	if err != nil {
		t.Fatal(err)
	}

	var reentrantComplete bool
	var reentrantErr error
	makePendingOwner := func(label string, block bool) *AutomationOwnedValue {
		t.Helper()
		object := &closeDuringRetryReference{onClose: func() error {
			record(label)
			if block {
				// A Release callback may re-enter the cell. Status must be
				// non-blocking and report that the outer drain is still active.
				reentrantComplete, reentrantErr = cell.RetryCleanupStatus()
				startOnce.Do(func() { close(started) })
				<-release
			}
			return nil
		}}
		owner, adoptErr := AdoptAutomationOwnedValue(AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: object,
		})
		if adoptErr != nil {
			t.Fatal(adoptErr)
		}
		return owner
	}

	ownerA := makePendingOwner("A", false)
	ownerB := makePendingOwner("B", true)
	if err := cell.retainPendingOwner(ownerA); err != nil {
		t.Fatal(err)
	}
	if err := cell.retainPendingOwner(ownerB); err != nil {
		t.Fatal(err)
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- cell.RetryCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("retry did not enter the newest pending owner's Release callback")
	}

	completeWhileActive, statusErr := cell.RetryCleanupStatus()
	if statusErr != nil || completeWhileActive {
		t.Fatalf("RetryCleanupStatus during active pass = (%v, %v), want (false, nil)", completeWhileActive, statusErr)
	}
	if reentrantErr != nil || reentrantComplete {
		t.Fatalf("reentrant RetryCleanupStatus = (%v, %v), want (false, nil)", reentrantComplete, reentrantErr)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- cell.Close() }()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close during active retry: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close blocked behind an active Release callback")
	}

	eventsMu.Lock()
	beforeRelease := append([]string(nil), events...)
	eventsMu.Unlock()
	if !reflect.DeepEqual(beforeRelease, []string{"B"}) {
		t.Fatalf("callbacks before unblocking active retry = %v, want [B]", beforeRelease)
	}

	close(release)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("active RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active RetryCleanup did not drain work registered by Close")
	}

	eventsMu.Lock()
	got := append([]string(nil), events...)
	eventsMu.Unlock()
	if want := []string{"B", "A", "source"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Release callbacks = %v, want %v", got, want)
	}

	complete, err := cell.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("final RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("idempotent Close after drain: %v", err)
	}
	eventsMu.Lock()
	defer eventsMu.Unlock()
	if !reflect.DeepEqual(events, []string{"B", "A", "source"}) {
		t.Fatalf("Release callbacks after idempotent Close = %v, unexpected extra release", events)
	}
}


func TestAutomationOwnedReferenceCellConcurrentRetryCleanupIsNonBlocking(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var callsMu sync.Mutex
	calls := 0
	object := &closeDuringRetryReference{onClose: func() error {
		callsMu.Lock()
		calls++
		callsMu.Unlock()
		startOnce.Do(func() { close(started) })
		<-release
		return nil
	}}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/concurrent-callers", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err == nil {
		// Close performs the first pass, so it must be invoked asynchronously
		// below instead of here.
		t.Fatal("Close unexpectedly completed before the blocking callback was released")
	}
}
