package runtime

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func waitForAutomationScopeClosing(t *testing.T, scope *AutomationResourceScope) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		scope.mu.Lock()
		closing := scope.closing
		scope.mu.Unlock()
		if closing {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("scope.Close did not enter closing state")
}

func TestAutomationResourceScopeCloseWaitsForActiveUse(t *testing.T) {
	var scope AutomationResourceScope
	var cleanups atomic.Int32
	if _, err := scope.Own(func() error {
		cleanups.Add(1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	release, err := scope.BeginUse()
	if err != nil {
		t.Fatal(err)
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)

	if got := cleanups.Load(); got != 0 {
		t.Fatalf("cleanup ran with active lease: %d", got)
	}
	if _, err := scope.BeginUse(); err == nil {
		t.Fatal("BeginUse succeeded after Close began")
	}
	select {
	case err := <-closeDone:
		t.Fatalf("Close returned before lease release: %v", err)
	default:
	}

	release()
	release() // idempotent release must not underflow the active-use count.
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close after release: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not resume after final lease release")
	}
	if got := cleanups.Load(); got != 1 {
		t.Fatalf("cleanup calls=%d, want 1", got)
	}
}

func TestAutomationResourceScopeOwnDuringActiveUseIsDeferredToClose(t *testing.T) {
	var scope AutomationResourceScope
	release, err := scope.BeginUse()
	if err != nil {
		t.Fatal(err)
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)

	var cleaned atomic.Int32
	if _, err := scope.Own(func() error {
		cleaned.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("Own during active lease: %v", err)
	}
	if got := cleaned.Load(); got != 0 {
		t.Fatalf("late resource cleaned before active use ended: %d", got)
	}
	release()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not finish after lease release")
	}
	if got := cleaned.Load(); got != 1 {
		t.Fatalf("cleanup calls=%d, want 1", got)
	}
}

func TestAutomationResourceScopeBeginUseRejectsClosedScope(t *testing.T) {
	var scope AutomationResourceScope
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.BeginUse(); err == nil {
		t.Fatal("BeginUse succeeded on closed scope")
	}
	if _, err := (*AutomationResourceScope)(nil).BeginUse(); !errors.Is(err, errors.Unwrap(err)) && err == nil {
		t.Fatal("nil scope unexpectedly accepted")
	}
}
