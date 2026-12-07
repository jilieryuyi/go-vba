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
		VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{},
	})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.retainPendingOwner(owner); err != nil {
		t.Fatal(err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- cell.RetryCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not enter Release callback")
	}

	secondDone := make(chan error, 1)
	go func() { secondDone <- cell.RetryCleanup() }()
	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatalf("concurrent RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second RetryCleanup blocked behind active Release callback")
	}

	complete, statusErr := cell.RetryCleanupStatus()
	if statusErr != nil || complete {
		t.Fatalf("status during active retry = (%v, %v), want (false, nil)", complete, statusErr)
	}
	close(release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not finish after Release callback")
	}
	callsMu.Lock()
	defer callsMu.Unlock()
	if calls != 1 {
		t.Fatalf("Release callback count = %d, want 1", calls)
	}
	complete, statusErr = cell.RetryCleanupStatus()
	if statusErr != nil || !complete {
		t.Fatalf("final status = (%v, %v), want (true, nil)", complete, statusErr)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("cell Close: %v", err)
	}
}


func TestAutomationOwnedReferenceCellReentrantRegistrationAfterCloseIsDrained(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	closeReturned := make(chan struct{})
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
	cell, err := NewAutomationOwnedReferenceCell("com/retry/reentrant-register-after-close", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: source,
	})
	if err != nil {
		t.Fatal(err)
	}

	blocking := &closeDuringRetryReference{onClose: func() error {
		record("active")
		startOnce.Do(func() { close(started) })
		<-release
		<-closeReturned
		newOwner, adoptErr := AdoptAutomationOwnedValue(AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &closeDuringRetryReference{onClose: func() error {
				record("reentrant")
				return nil
			}},
		})
		if adoptErr != nil {
			return adoptErr
		}
		return cell.retainPendingOwner(newOwner)
	}}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: blocking})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.retainPendingOwner(owner); err != nil {
		t.Fatal(err)
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- cell.RetryCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup did not enter blocking Release callback")
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- cell.Close() }()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close during active retry: %v", err)
		}
		close(closeReturned)
	case <-time.After(2 * time.Second):
		t.Fatal("Close blocked behind active Release callback")
	}
	close(release)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("active RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active retry failed to drain reentrant owner")
	}
	eventsMu.Lock()
	got := append([]string(nil), events...)
	eventsMu.Unlock()
	if want := []string{"active", "reentrant", "source"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Release order = %v, want %v", got, want)
	}
	complete, err := cell.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("final cleanup status = (%v, %v), want (true, nil)", complete, err)
	}
}
