package runtime

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceCellReentrantOwnerReleaseFailureIsRetryable(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	closeReturned := make(chan struct{})
	var startOnce sync.Once
	var mu sync.Mutex
	var events []string
	record := func(label string) {
		mu.Lock()
		events = append(events, label)
		mu.Unlock()
	}

	source := &closeDuringRetryReference{onClose: func() error {
		record("source")
		return nil
	}}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/reentrant-register-after-close-failure", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: source,
	})
	if err != nil {
		t.Fatal(err)
	}

	reentrantCalls := 0
	activeCalls := 0
	injected := errors.New("injected active Release failure")
	injectedReentrant := errors.New("injected reentrant Release failure")
	active := &closeDuringRetryReference{onClose: func() error {
		record("active")
		mu.Lock()
		activeCalls++
		attempt := activeCalls
		mu.Unlock()
		if attempt > 1 {
			return nil
		}

		startOnce.Do(func() { close(started) })
		<-release
		<-closeReturned

		newOwner, adoptErr := AdoptAutomationOwnedValue(AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &closeDuringRetryReference{onClose: func() error {
				record("reentrant")
				mu.Lock()
				defer mu.Unlock()
				reentrantCalls++
				if reentrantCalls <= 2 {
					return injectedReentrant
				}
				return nil
			}},
		})
		if adoptErr != nil {
			return adoptErr
		}
		if retainErr := cell.retainPendingOwner(newOwner); retainErr != nil {
			return retainErr
		}
		return injected
	}}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: active})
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
		t.Fatal("cleanup did not enter active Release callback")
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
	case err := <-firstDone:
		if !errors.Is(err, injected) || !errors.Is(err, injectedReentrant) {
			t.Fatalf("first RetryCleanup error = %v, want both active and reentrant Release failures", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active RetryCleanup did not drain reentrant work")
	}

	mu.Lock()
	got := append([]string(nil), events...)
	mu.Unlock()
	want := []string{"active", "reentrant", "source"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Release callbacks after first pass = %v, want %v", got, want)
	}

	complete, err := cell.RetryCleanupStatus()
	if err != nil || complete {
		t.Fatalf("status after failed active/reentrant releases = (%v, %v), want (false, nil)", complete, err)
	}
	if err := cell.RetryCleanup(); !errors.Is(err, injectedReentrant) {
		t.Fatalf("second RetryCleanup error = %v, want reentrant owner failure", err)
	}
	complete, err = cell.RetryCleanupStatus()
	if err != nil || complete {
		t.Fatalf("status after reentrant owner retry = (%v, %v), want (false, nil)", complete, err)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("third RetryCleanup: %v", err)
	}

	mu.Lock()
	got = append([]string(nil), events...)
	gotActiveCalls, gotReentrantCalls := activeCalls, reentrantCalls
	mu.Unlock()
	want = []string{"active", "reentrant", "source", "reentrant", "active", "reentrant"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Release callbacks after retries = %v, want %v", got, want)
	}
	if gotActiveCalls != 2 || gotReentrantCalls != 3 {
		t.Fatalf("Release attempts = active:%d reentrant:%d, want active:2 reentrant:3", gotActiveCalls, gotReentrantCalls)
	}
	complete, err = cell.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("final cleanup status = (%v, %v), want (true, nil)", complete, err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
}
