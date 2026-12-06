package runtime

import (
	"errors"
	"testing"
	"time"
)

func TestAutomationResourceScopeReportsIndependentCleanupInProgress(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope
	resource, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	resourceCloseDone := make(chan error, 1)
	go func() { resourceCloseDone <- resource.Close() }()
	<-started

	scopeErr := scope.Close()
	if !errors.Is(scopeErr, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("scope Close error = %v, want cleanup-in-progress sentinel", scopeErr)
	}
	if resource.isDone() {
		t.Fatal("resource reported done while independent cleanup was blocked")
	}
	if err := scope.WaitForClose(); !errors.Is(err, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("WaitForClose error = %v, want cleanup-in-progress sentinel", err)
	}

	close(release)
	select {
	case err := <-resourceCloseDone:
		if err != nil {
			t.Fatalf("independent resource Close: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("independent resource cleanup did not finish")
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry after resource cleanup: %v", err)
	}
	if !resource.isDone() {
		t.Fatal("resource not done after independent cleanup completed")
	}
}
