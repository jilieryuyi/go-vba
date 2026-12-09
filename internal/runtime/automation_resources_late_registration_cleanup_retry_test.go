package runtime

import (
	"errors"
	"testing"
	"time"
)

func TestAutomationResourceScopeRetainsLateRegistrationCleanupFailure(t *testing.T) {
	outerStarted := make(chan struct{})
	releaseOuter := make(chan struct{})
	lateFailure := errors.New("late resource release failed once")
	lateAttempts := 0
	var scope AutomationResourceScope

	if _, err := scope.Own(func() error {
		close(outerStarted)
		<-releaseOuter
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	select {
	case <-outerStarted:
	case <-time.After(time.Second):
		t.Fatal("scope Close did not enter its cleanup callback")
	}

	lateResource, err := scope.Own(func() error {
		lateAttempts++
		if lateAttempts == 1 {
			return lateFailure
		}
		return nil
	})
	if lateResource != nil {
		t.Fatal("failed late cleanup unexpectedly returned an owned resource handle")
	}
	if !errors.Is(err, lateFailure) {
		t.Fatalf("late Own error = %v, want late cleanup failure", err)
	}
	if len(scope.resources) != 2 {
		t.Fatalf("registered resources during close = %d, want original plus retained late resource", len(scope.resources))
	}

	close(releaseOuter)
	select {
	case closeErr := <-closeDone:
		if closeErr != nil {
			t.Fatalf("outer Close error = %v; late Own reports its own failure", closeErr)
		}
	case <-time.After(time.Second):
		t.Fatal("outer Close did not finish")
	}

	status := scope.Status()
	if !status.CloseRequested || status.Closing || status.OwnedResources != 1 || status.PendingResources != 1 || status.CleanupComplete {
		t.Fatalf("status after first Close = %+v, want one retained late resource", status)
	}
	if len(scope.resources) != 1 {
		t.Fatalf("resources retained after first Close = %d, want 1", len(scope.resources))
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if lateAttempts != 2 {
		t.Fatalf("late cleanup attempts = %d, want 2", lateAttempts)
	}
	if status := scope.Status(); !status.CleanupComplete || status.OwnedResources != 0 || status.PendingResources != 0 {
		t.Fatalf("final status = %+v, want fully cleaned scope", status)
	}
}
