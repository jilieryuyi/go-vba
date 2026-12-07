package runtime

import (
	"testing"
)

func TestAutomationResourceScopeStatusDuringActiveCleanupPass(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope

	if _, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	<-started

	status := scope.Status()
	if !status.CloseRequested {
		t.Fatal("CloseRequested = false while cleanup callback is active")
	}
	if !status.Closing {
		t.Fatal("Closing = false while cleanup callback is active")
	}
	if status.ActiveUses != 0 {
		t.Fatalf("ActiveUses = %d, want 0", status.ActiveUses)
	}
	if status.OwnedResources != 1 || status.PendingResources != 1 {
		t.Fatalf("resource counts = owned:%d pending:%d, want 1/1", status.OwnedResources, status.PendingResources)
	}
	if status.CleanupComplete {
		t.Fatal("CleanupComplete = true while cleanup callback is blocked")
	}
	if status.LastCloseError != nil {
		t.Fatalf("LastCloseError = %v before pass completion, want nil", status.LastCloseError)
	}

	close(release)
	if err := <-closeDone; err != nil {
		t.Fatalf("Close: %v", err)
	}

	status = scope.Status()
	if !status.CloseRequested || status.Closing || status.ActiveUses != 0 {
		t.Fatalf("terminal lifecycle status = %+v", status)
	}
	if status.OwnedResources != 0 || status.PendingResources != 0 || !status.CleanupComplete {
		t.Fatalf("terminal cleanup status = %+v", status)
	}
	if status.LastCloseError != nil {
		t.Fatalf("LastCloseError after successful cleanup = %v", status.LastCloseError)
	}
}
