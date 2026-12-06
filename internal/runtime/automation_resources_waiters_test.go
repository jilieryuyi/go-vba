package runtime

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestAutomationResourceScopeMultipleWaitersObserveSameCloseResult(t *testing.T) {
	wantErr := errors.New("shared native cleanup failure")
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		close(started)
		<-release
		return wantErr
	}); err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	<-started

	const waiterCount = 16
	waiterStart := make(chan struct{})
	waiterResults := make(chan error, waiterCount)
	var wg sync.WaitGroup
	for i := 0; i < waiterCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-waiterStart
			waiterResults <- scope.WaitForClose()
		}()
	}
	close(waiterStart)

	// Keep the cleanup pass active long enough for all observers to enter
	// WaitForClose. Their result must be the same failed pass, not nil.
	time.Sleep(20 * time.Millisecond)
	close(release)
	if err := <-closeDone; !errors.Is(err, wantErr) {
		t.Fatalf("Close error = %v, want %v", err, wantErr)
	}
	wg.Wait()
	close(waiterResults)
	for err := range waiterResults {
		if !errors.Is(err, wantErr) {
			t.Errorf("WaitForClose error = %v, want %v", err, wantErr)
		}
	}
}

func TestAutomationResourceScopeWaiterCanRetryAfterFailedPass(t *testing.T) {
	transient := errors.New("first pass failed")
	started := make(chan struct{})
	release := make(chan struct{})
	attempts := 0
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			close(started)
			<-release
			return transient
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- scope.Close() }()
	<-started
	waiterDone := make(chan error, 1)
	go func() { waiterDone <- scope.WaitForClose() }()
	time.Sleep(20 * time.Millisecond)
	close(release)

	if err := <-firstDone; !errors.Is(err, transient) {
		t.Fatalf("first Close error = %v, want transient failure", err)
	}
	if err := <-waiterDone; !errors.Is(err, transient) {
		t.Fatalf("waiter error = %v, want first-pass failure", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if err := scope.WaitForClose(); err != nil {
		t.Fatalf("WaitForClose after retry = %v, want nil", err)
	}
	if attempts != 2 {
		t.Fatalf("cleanup attempts = %d, want 2", attempts)
	}
}
