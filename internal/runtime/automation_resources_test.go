package runtime

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestAutomationResourceScopeClosesInReverseOrderOnce(t *testing.T) {
	var order []int
	var scope AutomationResourceScope
	for i := 1; i <= 3; i++ {
		n := i
		if _, err := scope.Own(func() error {
			order = append(order, n)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if want := []int{3, 2, 1}; !reflect.DeepEqual(order, want) {
		t.Fatalf("cleanup order=%v want %v", order, want)
	}
}

func TestAutomationResourceCanCloseEarlyOrTransferOwnership(t *testing.T) {
	var closed, transferred int
	var scope AutomationResourceScope
	early, err := scope.Own(func() error {
		closed++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	owned, err := scope.Own(func() error {
		transferred++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := early.Close(); err != nil {
		t.Fatal(err)
	}
	if err := early.Close(); err != nil {
		t.Fatal(err)
	}
	if err := owned.Disown(); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if closed != 1 || transferred != 0 {
		t.Fatalf("closed=%d transferred=%d", closed, transferred)
	}
	if err := owned.Disown(); err == nil {
		t.Fatal("expected repeated transfer to fail")
	}
}

func TestAutomationResourceScopeContinuesAfterCleanupErrors(t *testing.T) {
	wantErr := errors.New("release failed")
	var order []int
	var scope AutomationResourceScope
	_, _ = scope.Own(func() error {
		order = append(order, 1)
		return nil
	})
	_, _ = scope.Own(func() error {
		order = append(order, 2)
		return wantErr
	})
	_, _ = scope.Own(func() error {
		order = append(order, 3)
		return nil
	})
	err := scope.Close()
	if !errors.Is(err, wantErr) {
		t.Fatalf("Close error=%v; want wrapped cleanup error", err)
	}
	if !reflect.DeepEqual(order, []int{3, 2, 1}) {
		t.Fatalf("cleanup order=%v", order)
	}
}

func TestAutomationResourceScopeCleansLateRegistrationImmediately(t *testing.T) {
	var scope AutomationResourceScope
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	cleaned := false
	if _, err := scope.Own(func() error {
		cleaned = true
		return nil
	}); err == nil {
		t.Fatal("expected closed-scope error")
	}
	if !cleaned {
		t.Fatal("late resource was not immediately cleaned")
	}
}

func TestAutomationResourceRejectsNilCleanup(t *testing.T) {
	var scope AutomationResourceScope
	if _, err := scope.Own(nil); err == nil {
		t.Fatal("expected nil cleanup error")
	}
}

func TestAutomationResourceScopeConcurrentCloseWaitsForCleanup(t *testing.T) {
	var scope AutomationResourceScope
	started := make(chan struct{})
	release := make(chan struct{})
	_, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = scope.Close()
	}()
	<-started
	secondDone := make(chan struct{})
	go func() {
		_ = scope.Close()
		close(secondDone)
	}()
	select {
	case <-secondDone:
		t.Fatal("concurrent Close returned before cleanup completed")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	wg.Wait()
	select {
	case <-secondDone:
	case <-time.After(time.Second):
		t.Fatal("concurrent Close did not complete")
	}
}


func TestAutomationResourceRetriesCleanupAfterFailure(t *testing.T) {
	wantErr := errors.New("transient release failure")
	attempts := 0
	resource := &AutomationResource{cleanup: func() error {
		attempts++
		if attempts == 1 {
			return wantErr
		}
		return nil
	}}
	if err := resource.Close(); !errors.Is(err, wantErr) {
		t.Fatalf("first Close error = %v, want transient failure", err)
	}
	if resource.isDone() {
		t.Fatal("resource marked done after failed cleanup")
	}
	if err := resource.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !resource.isDone() || attempts != 2 {
		t.Fatalf("done=%v attempts=%d, want true and 2", resource.isDone(), attempts)
	}
	if err := resource.Close(); err != nil || attempts != 2 {
		t.Fatalf("Close after success: err=%v attempts=%d", err, attempts)
	}
}

func TestAutomationResourceScopeRetriesFailedCleanup(t *testing.T) {
	wantErr := errors.New("transient SAFEARRAY destroy failure")
	attempts := 0
	var scope AutomationResourceScope
	_, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			return wantErr
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); !errors.Is(err, wantErr) {
		t.Fatalf("first scope Close error = %v, want transient failure", err)
	}
	if attempts != 1 {
		t.Fatalf("cleanup attempts after first Close = %d, want 1", attempts)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("second scope Close retry: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("cleanup attempts after retry = %d, want 2", attempts)
	}
	if err := scope.Close(); err != nil || attempts != 2 {
		t.Fatalf("third scope Close: err=%v attempts=%d", err, attempts)
	}
}

func TestAutomationResourceScopeKeepsFailedResourcesWhileReleasingOthers(t *testing.T) {
	wantErr := errors.New("first resource transient failure")
	attempts := 0
	var order []string
	var scope AutomationResourceScope
	_, _ = scope.Own(func() error {
		order = append(order, "retry")
		attempts++
		if attempts == 1 {
			return wantErr
		}
		return nil
	})
	_, _ = scope.Own(func() error {
		order = append(order, "release-once")
		return nil
	})
	if err := scope.Close(); !errors.Is(err, wantErr) {
		t.Fatalf("first Close error = %v, want transient failure", err)
	}
	if !reflect.DeepEqual(order, []string{"release-once", "retry"}) {
		t.Fatalf("first cleanup order = %v", order)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !reflect.DeepEqual(order, []string{"release-once", "retry", "retry"}) {
		t.Fatalf("cleanup order after retry = %v", order)
	}
}


func TestAutomationResourceScopeRetainsFailedLateRegistrationForRetry(t *testing.T) {
	wantErr := errors.New("late cleanup transient failure")
	attempts := 0
	var scope AutomationResourceScope
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			return wantErr
		}
		return nil
	}); !errors.Is(err, wantErr) {
		t.Fatalf("late Own error = %v, want transient cleanup failure", err)
	}
	if attempts != 1 {
		t.Fatalf("late cleanup attempts = %d, want 1", attempts)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope retry after late registration: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("late cleanup attempts after retry = %d, want 2", attempts)
	}
}
