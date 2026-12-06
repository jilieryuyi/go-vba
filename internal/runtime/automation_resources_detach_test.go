package runtime

import (
	"sync/atomic"
	"testing"
)

func TestAutomationResourceDisownDetachesFromOpenScope(t *testing.T) {
	var scope AutomationResourceScope
	var cleanupCalls atomic.Int32
	resource, err := scope.Own(func() error {
		cleanupCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(scope.resources); got != 1 {
		t.Fatalf("registered resources = %d, want 1", got)
	}
	if err := resource.Disown(); err != nil {
		t.Fatal(err)
	}
	if got := len(scope.resources); got != 0 {
		t.Fatalf("registered resources after Disown = %d, want 0", got)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if got := cleanupCalls.Load(); got != 0 {
		t.Fatalf("disowned cleanup calls = %d, want 0", got)
	}
}

func TestAutomationResourceEarlyCloseDetachesFromOpenScope(t *testing.T) {
	var scope AutomationResourceScope
	var cleanupCalls atomic.Int32
	resource, err := scope.Own(func() error {
		cleanupCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.Close(); err != nil {
		t.Fatal(err)
	}
	if got := len(scope.resources); got != 0 {
		t.Fatalf("registered resources after early Close = %d, want 0", got)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if got := cleanupCalls.Load(); got != 1 {
		t.Fatalf("cleanup calls = %d, want 1", got)
	}
}

func TestAutomationResourceDisownDuringScopeCloseKeepsSnapshotStable(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope
	var transferredCalls atomic.Int32
	transferred, err := scope.Own(func() error {
		transferredCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	<-started
	if err := transferred.Disown(); err != nil {
		t.Fatalf("Disown of a not-yet-closing resource: %v", err)
	}
	close(release)
	if err := <-closeDone; err != nil {
		t.Fatal(err)
	}
	if got := transferredCalls.Load(); got != 0 {
		t.Fatalf("transferred cleanup calls = %d, want 0", got)
	}
	if len(scope.resources) != 0 {
		t.Fatalf("pending resources after close = %d, want 0", len(scope.resources))
	}
}

func TestAutomationResourceScopeDisownRacingCloseHasSingleOwner(t *testing.T) {
	for i := 0; i < 128; i++ {
		var scope AutomationResourceScope
		var cleanupCalls atomic.Int32
		resource, err := scope.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var disownErr, closeErr error
		done := make(chan struct{}, 2)
		go func() {
			<-start
			disownErr = resource.Disown()
			done <- struct{}{}
		}()
		go func() {
			<-start
			closeErr = scope.Close()
			done <- struct{}{}
		}()
		close(start)
		<-done
		<-done
		if closeErr != nil {
			t.Fatalf("iteration %d scope Close: %v", i, closeErr)
		}
		calls := cleanupCalls.Load()
		if disownErr == nil && calls != 0 {
			t.Fatalf("iteration %d: Disown won but cleanup ran %d times", i, calls)
		}
		if disownErr != nil && calls != 1 {
			t.Fatalf("iteration %d: Close won but cleanup ran %d times", i, calls)
		}
		if len(scope.resources) != 0 {
			t.Fatalf("iteration %d: pending resources = %d, want 0", i, len(scope.resources))
		}
	}
}
