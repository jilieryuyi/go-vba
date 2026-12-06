package runtime

import (
	"sync/atomic"
	"testing"
)

func TestAutomationResourceScopeOwnAfterRejectsPrerequisiteDuringDirectClose(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope

	prerequisite, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- prerequisite.Close() }()
	<-started

	var dependentCalls atomic.Int32
	if _, err := scope.OwnAfter(func() error {
		dependentCalls.Add(1)
		return nil
	}, prerequisite); err == nil {
		t.Fatal("OwnAfter accepted a prerequisite whose direct cleanup is in progress")
	}
	if got := dependentCalls.Load(); got != 0 {
		t.Fatalf("dependent cleanup calls after rejected registration = %d, want 0", got)
	}

	close(release)
	if err := <-closeDone; err != nil {
		t.Fatalf("prerequisite Close: %v", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close: %v", err)
	}
	if got := dependentCalls.Load(); got != 0 {
		t.Fatalf("dependent cleanup calls after scope Close = %d, want 0", got)
	}
}
