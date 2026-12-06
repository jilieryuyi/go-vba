package runtime

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAutomationResourceScopeCloseWaitsForEveryLease(t *testing.T) {
	var scope AutomationResourceScope
	var cleanups atomic.Int32
	if _, err := scope.Own(func() error {
		cleanups.Add(1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	const leases = 8
	releases := make([]func(), 0, leases)
	for i := 0; i < leases; i++ {
		release, err := scope.BeginUse()
		if err != nil {
			t.Fatalf("BeginUse %d: %v", i, err)
		}
		releases = append(releases, release)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)

	for i := 0; i < leases-1; i++ {
		releases[i]()
	}
	select {
	case err := <-closeDone:
		t.Fatalf("Close returned with one lease outstanding: %v", err)
	default:
	}
	if got := cleanups.Load(); got != 0 {
		t.Fatalf("cleanup ran before final lease release: %d", got)
	}

	releases[leases-1]()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not finish after all leases were released")
	}
	if got := cleanups.Load(); got != 1 {
		t.Fatalf("cleanup calls=%d, want 1", got)
	}
}

func TestAutomationResourceScopeBeginUseRacingCloseHasSingleOutcome(t *testing.T) {
	for iteration := 0; iteration < 128; iteration++ {
		var scope AutomationResourceScope
		var cleanupCalls atomic.Int32
		if _, err := scope.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		}); err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		var release func()
		var beginErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			release, beginErr = scope.BeginUse()
		}()
		closeDone := make(chan error, 1)
		go func() {
			defer wg.Done()
			<-start
			closeDone <- scope.Close()
		}()
		close(start)
		wg.Wait()

		if beginErr == nil {
			if release == nil {
				t.Fatalf("iteration %d: successful BeginUse returned nil release", iteration)
			}
			if got := cleanupCalls.Load(); got != 0 {
				t.Fatalf("iteration %d: cleanup ran while winning lease held: %d", iteration, got)
			}
			release()
		} else if release != nil {
			t.Fatalf("iteration %d: failed BeginUse returned release function", iteration)
		}

		select {
		case err := <-closeDone:
			if err != nil {
				t.Fatalf("iteration %d: Close: %v", iteration, err)
			}
		case <-time.After(time.Second):
			t.Fatalf("iteration %d: Close did not finish", iteration)
		}
		if got := cleanupCalls.Load(); got != 1 {
			t.Fatalf("iteration %d: cleanup calls=%d, want 1", iteration, got)
		}
		if scope.activeUses != 0 {
			t.Fatalf("iteration %d: activeUses=%d, want 0", iteration, scope.activeUses)
		}
	}
}
