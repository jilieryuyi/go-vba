package runtime

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestAutomationResourceWaitForCloseObservesActiveFailure(t *testing.T) {
	wantErr := errors.New("native resource release failed")
	started := make(chan struct{})
	release := make(chan struct{})
	resource := &AutomationResource{cleanup: func() error {
		close(started)
		<-release
		return wantErr
	}}

	closeDone := make(chan error, 1)
	go func() { closeDone <- resource.Close() }()
	<-started

	const waiters = 12
	results := make(chan error, waiters)
	var wg sync.WaitGroup
	for i := 0; i < waiters; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- resource.WaitForClose()
		}()
	}
	time.Sleep(20 * time.Millisecond)
	close(release)

	if err := <-closeDone; !errors.Is(err, wantErr) {
		t.Fatalf("Close error = %v, want %v", err, wantErr)
	}
	wg.Wait()
	close(results)
	for err := range results {
		if !errors.Is(err, wantErr) {
			t.Errorf("WaitForClose error = %v, want %v", err, wantErr)
		}
	}
}

func TestAutomationResourceWaiterKeepsFailedAttemptResultAcrossRetry(t *testing.T) {
	transient := errors.New("first cleanup attempt failed")
	started := make(chan struct{})
	release := make(chan struct{})
	attempts := 0
	resource := &AutomationResource{cleanup: func() error {
		attempts++
		if attempts == 1 {
			close(started)
			<-release
			return transient
		}
		return nil
	}}

	firstDone := make(chan error, 1)
	go func() { firstDone <- resource.Close() }()
	<-started
	waiterDone := make(chan error, 1)
	go func() { waiterDone <- resource.WaitForClose() }()
	time.Sleep(20 * time.Millisecond)
	close(release)

	if err := <-firstDone; !errors.Is(err, transient) {
		t.Fatalf("first Close error = %v, want transient failure", err)
	}
	if err := <-waiterDone; !errors.Is(err, transient) {
		t.Fatalf("waiter error = %v, want first-attempt failure", err)
	}
	if err := resource.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if err := resource.WaitForClose(); err != nil {
		t.Fatalf("WaitForClose after retry = %v, want nil", err)
	}
	if attempts != 2 {
		t.Fatalf("cleanup attempts = %d, want 2", attempts)
	}
}

func TestAutomationResourceWaitForCloseOnIdleResource(t *testing.T) {
	resource := &AutomationResource{cleanup: func() error { return nil }}
	if err := resource.WaitForClose(); err != nil {
		t.Fatalf("WaitForClose before Close = %v", err)
	}
	if err := resource.Close(); err != nil {
		t.Fatal(err)
	}
	if err := resource.WaitForClose(); err != nil {
		t.Fatalf("WaitForClose after Close = %v", err)
	}
	if err := (*AutomationResource)(nil).WaitForClose(); err != nil {
		t.Fatalf("WaitForClose on nil resource = %v", err)
	}
}
