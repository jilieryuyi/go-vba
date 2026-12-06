package runtime

import (
	"errors"
	"testing"
	"time"
)

func TestAutomationResourceScopeWaitForCloseReturnsActivePassError(t *testing.T) {
	wantErr := errors.New("native release failed")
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

	waitDone := make(chan error, 1)
	go func() { waitDone <- scope.WaitForClose() }()
	select {
	case err := <-waitDone:
		t.Fatalf("WaitForClose returned before active pass finished: %v", err)
	case <-time.After(20 * time.Millisecond):
	}

	// Close preserves its reentrant-safe nonblocking behavior. Callers that
	// need completion and the cleanup error use WaitForClose explicitly.
	if err := scope.Close(); err != nil {
		t.Fatalf("concurrent Close should remain nonblocking: %v", err)
	}
	close(release)

	if err := <-closeDone; !errors.Is(err, wantErr) {
		t.Fatalf("Close error = %v, want %v", err, wantErr)
	}
	select {
	case err := <-waitDone:
		if !errors.Is(err, wantErr) {
			t.Fatalf("WaitForClose error = %v, want %v", err, wantErr)
		}
	case <-time.After(time.Second):
		t.Fatal("WaitForClose did not finish after active pass")
	}
	if err := scope.WaitForClose(); !errors.Is(err, wantErr) {
		t.Fatalf("WaitForClose after completion = %v, want %v", err, wantErr)
	}
}

func TestAutomationResourceScopeWaitForCloseTracksLatestCompletedPass(t *testing.T) {
	transient := errors.New("transient release failure")
	attempts := 0
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			return transient
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); !errors.Is(err, transient) {
		t.Fatalf("first Close = %v, want transient error", err)
	}
	if err := scope.WaitForClose(); !errors.Is(err, transient) {
		t.Fatalf("WaitForClose after first pass = %v, want transient error", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if err := scope.WaitForClose(); err != nil {
		t.Fatalf("WaitForClose after successful retry: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("cleanup attempts = %d, want 2", attempts)
	}
}

func TestAutomationResourceScopeWaitForCloseOnOpenScopeIsNoop(t *testing.T) {
	var scope AutomationResourceScope
	if err := scope.WaitForClose(); err != nil {
		t.Fatalf("WaitForClose on open scope: %v", err)
	}
	if err := (*AutomationResourceScope)(nil).WaitForClose(); err != nil {
		t.Fatalf("WaitForClose on nil scope: %v", err)
	}
}
