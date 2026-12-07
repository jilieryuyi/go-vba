package runtime

import (
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"strings"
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
	case <-time.After(time.Second):
		t.Fatal("reentrant-safe concurrent Close did not return")
	}
	select {
	case <-started:
	default:
		t.Fatal("cleanup did not start")
	}
	close(release)
	wg.Wait()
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


func TestAutomationResourceConcurrentCloseRunsCleanupOnce(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls int
	resource := &AutomationResource{cleanup: func() error {
		calls++
		close(started)
		<-release
		return nil
	}}
	firstDone := make(chan error, 1)
	go func() { firstDone <- resource.Close() }()
	<-started
	secondDone := make(chan error, 1)
	go func() { secondDone <- resource.Close() }()
	select {
	case err := <-secondDone:
		if err != nil { t.Fatalf("concurrent Close: %v", err) }
	case <-time.After(time.Second):
		t.Fatal("concurrent Close blocked behind active cleanup")
	}
	close(release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if calls != 1 || !resource.isDone() {
		t.Fatalf("cleanup calls=%d done=%v, want 1 and true", calls, resource.isDone())
	}
}

func TestAutomationResourceCleanupDoesNotHoldResourceMutex(t *testing.T) {
	var resource *AutomationResource
	resource = &AutomationResource{cleanup: func() error {
		if resource.isDone() {
			t.Fatal("resource reported done before cleanup succeeded")
		}
		return nil
	}}
	if err := resource.Close(); err != nil {
		t.Fatal(err)
	}
	if !resource.isDone() {
		t.Fatal("resource not marked done after cleanup")
	}
}

func TestAutomationResourceDisownRejectsInFlightCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	resource := &AutomationResource{cleanup: func() error {
		close(started)
		<-release
		return nil
	}}
	closeDone := make(chan error, 1)
	go func() { closeDone <- resource.Close() }()
	<-started
	if err := resource.Disown(); err == nil {
		t.Fatal("Disown succeeded while cleanup was in flight")
	}
	close(release)
	if err := <-closeDone; err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceScopeRetryPreservesReverseReleaseOrder(t *testing.T) {
	var order []string
	attempts := map[string]int{}
	var scope AutomationResourceScope
	for _, name := range []string{"a", "b", "c"} {
		name := name
		_, err := scope.Own(func() error {
			order = append(order, name)
			attempts[name]++
			if name == "a" && attempts[name] == 1 || name == "c" && attempts[name] == 1 {
				return errors.New(name + " transient failure")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := scope.Close(); err == nil {
		t.Fatal("expected first close to report failures")
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	want := []string{"c", "b", "a", "c", "a"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("cleanup order=%v want %v", order, want)
	}
}

func TestAutomationResourceScopeConcurrentOwnAndCloseDoNotLeak(t *testing.T) {
	var scope AutomationResourceScope
	const workers = 64
	start := make(chan struct{})
	var wg sync.WaitGroup
	var cleaned atomic.Int32
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			resource, err := scope.Own(func() error {
				cleaned.Add(1)
				return nil
			})
			if err != nil {
				if resource != nil {
					errs <- errors.New("late Own returned both resource and error")
				}
				if !strings.Contains(err.Error(), "already closed") {
					errs <- err
				}
				return
			}
			if resource == nil {
				errs <- errors.New("successful Own returned nil resource")
			}
		}()
	}
	close(start)
	if err := scope.Close(); err != nil {
		t.Errorf("scope Close: %v", err)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if got := cleaned.Load(); got != workers {
		t.Fatalf("cleanup count = %d, want %d", got, workers)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("final scope Close: %v", err)
	}
	if got := cleaned.Load(); got != workers {
		t.Fatalf("cleanup count after repeated Close = %d, want %d", got, workers)
	}
}

func TestAutomationResourceConcurrentCloseFailureIsRetryable(t *testing.T) {
	transient := errors.New("transient cleanup failure")
	var attempts atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	resource := &AutomationResource{cleanup: func() error {
		attempt := attempts.Add(1)
		if attempt == 1 {
			close(started)
			<-release
			return transient
		}
		return nil
	}}
	first := make(chan error, 1)
	go func() { first <- resource.Close() }()
	<-started
	second := make(chan error, 1)
	go func() { second <- resource.Close() }()
	select {
	case err := <-second:
		if err != nil { t.Fatalf("concurrent Close: %v", err) }
	case <-time.After(time.Second):
		t.Fatal("concurrent Close blocked behind active cleanup")
	}
	close(release)
	if err := <-first; !errors.Is(err, transient) {
		t.Fatalf("first Close error = %v, want transient error", err)
	}
	if resource.isDone() {
		t.Fatal("resource marked done after failed cleanup")
	}
	if err := resource.Close(); err != nil {
		t.Fatalf("retry after concurrent failure: %v", err)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("cleanup attempts = %d, want 2", got)
	}
}



func TestAutomationResourceCleanupCanRecursivelyCloseResource(t *testing.T) {
	var resource *AutomationResource
	var calls int
	resource=&AutomationResource{cleanup:func() error {
		calls++
		return resource.Close()
	}}
	done:=make(chan error,1)
	go func(){done<-resource.Close()}()
	select {
	case err:=<-done:
		if err!=nil {t.Fatalf("Close: %v",err)}
	case <-time.After(time.Second):
		t.Fatal("recursive resource Close deadlocked")
	}
	if calls!=1 || !resource.isDone() {t.Fatalf("cleanup calls=%d done=%v",calls,resource.isDone())}
}

func TestAutomationResourceScopeCleanupCanRecursivelyCloseScope(t *testing.T) {
	var scope AutomationResourceScope
	var calls int
	_,err:=scope.Own(func() error {
		calls++
		return scope.Close()
	})
	if err!=nil {t.Fatal(err)}
	done:=make(chan error,1)
	go func(){done<-scope.Close()}()
	select {
	case err:=<-done:
		if err!=nil {t.Fatalf("Close: %v",err)}
	case <-time.After(time.Second):
		t.Fatal("recursive scope Close deadlocked")
	}
	if calls!=1 {t.Fatalf("cleanup calls=%d, want 1",calls)}
	if err:=scope.Close();err!=nil {t.Fatal(err)}
	if calls!=1 {t.Fatal("recursive Close repeated successful cleanup")}
}


func TestAutomationResourceScopeRetainsLateOwnFailureDuringClose(t *testing.T) {
	started:=make(chan struct{})
	release:=make(chan struct{})
	var scope AutomationResourceScope
	_,err:=scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err!=nil {t.Fatal(err)}
	firstDone:=make(chan error,1)
	go func(){firstDone<-scope.Close()}()
	<-started

	transient:=errors.New("late resource release failed once")
	attempts:=0
	_,ownErr:=scope.Own(func() error {
		attempts++
		if attempts==1 {return transient}
		return nil
	})
	if !errors.Is(ownErr,transient) {t.Fatalf("late Own error=%v, want transient failure",ownErr)}
	close(release)
	if err:=<-firstDone;err!=nil {t.Fatalf("outer Close: %v",err)}
	if attempts!=1 {t.Fatalf("late cleanup attempts=%d, want 1",attempts)}
	if err:=scope.Close();err!=nil {t.Fatalf("retry Close: %v",err)}
	if attempts!=2 {t.Fatalf("late cleanup attempts after retry=%d, want 2",attempts)}
}

func TestAutomationResourceDisownAndCloseRaceHasSingleOwner(t *testing.T) {
	for i:=0;i<128;i++ {
		var calls atomic.Int32
		resource:=&AutomationResource{cleanup:func() error {calls.Add(1);return nil}}
		start:=make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		var disownErr,closeErr error
		go func(){defer wg.Done();<-start;disownErr=resource.Disown()}()
		go func(){defer wg.Done();<-start;closeErr=resource.Close()}()
		close(start)
		wg.Wait()
		if closeErr!=nil {t.Fatalf("iteration %d Close: %v",i,closeErr)}
		got:=calls.Load()
		if disownErr==nil {
			if got!=0 {t.Fatalf("iteration %d: Disown won but cleanup ran %d times",i,got)}
		} else if got!=1 {
			t.Fatalf("iteration %d: Close won but cleanup ran %d times",i,got)
		}
	}
}

func TestAutomationResourceRetriesCleanupAfterPanic(t *testing.T) {
	panicCause := errors.New("native Release panicked")
	var attempts int
	resource := &AutomationResource{cleanup: func() error {
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
		return nil
	}}

	if err := resource.Close(); !errors.Is(err, panicCause) {
		t.Fatalf("first Close error = %v, want panic cause", err)
	}
	if resource.isDone() {
		t.Fatal("resource marked done after cleanup panic")
	}
	resource.mu.Lock()
	closing := resource.closing
	resource.mu.Unlock()
	if closing {
		t.Fatal("resource remained in closing state after cleanup panic")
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

func TestAutomationResourceScopeRetriesPanickingCleanup(t *testing.T) {
	panicCause := errors.New("SAFEARRAY destroy panicked")
	var attempts, siblingAttempts int
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		siblingAttempts++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := scope.Close(); !errors.Is(err, panicCause) {
		t.Fatalf("first scope Close error = %v, want panic cause", err)
	}
	if attempts != 1 || siblingAttempts != 1 {
		t.Fatalf("cleanup attempts after panic = panicking:%d sibling:%d, want 1/1", attempts, siblingAttempts)
	}
	if len(scope.resources) != 1 {
		t.Fatalf("pending resources after panic = %d, want only the panicking leaf", len(scope.resources))
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if attempts != 2 || siblingAttempts != 1 || len(scope.resources) != 0 {
		t.Fatalf("cleanup attempts=%d sibling=%d pending=%d, want 2/1/0", attempts, siblingAttempts, len(scope.resources))
	}
}

func TestAutomationResourceConvertsNonErrorPanicToRetryableFailure(t *testing.T) {
	var attempts int
	resource := &AutomationResource{cleanup: func() error {
		attempts++
		if attempts == 1 {
			panic("native cleanup fault")
		}
		return nil
	}}

	err := resource.Close()
	if err == nil || !strings.Contains(err.Error(), "native cleanup fault") {
		t.Fatalf("first Close error = %v, want descriptive panic error", err)
	}
	if resource.isDone() {
		t.Fatal("resource marked done after non-error panic")
	}
	if err := resource.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if attempts != 2 || !resource.isDone() {
		t.Fatalf("attempts=%d done=%v, want 2 and true", attempts, resource.isDone())
	}
}

func TestAutomationResourceScopeRetainsLateRegistrationAfterPanic(t *testing.T) {
	var scope AutomationResourceScope
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("late COM Release panicked")
	attempts := 0
	_, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
		return nil
	})
	if !errors.Is(err, panicCause) {
		t.Fatalf("late Own error = %v, want panic cause", err)
	}
	if attempts != 1 || len(scope.resources) != 1 {
		t.Fatalf("attempts=%d pending=%d, want 1 and 1", attempts, len(scope.resources))
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if attempts != 2 || len(scope.resources) != 0 {
		t.Fatalf("attempts=%d pending=%d, want 2 and 0", attempts, len(scope.resources))
	}
}


func TestAutomationResourceTransferChainKeepsSingleCleanupOwner(t *testing.T) {
	var source, middle, destination AutomationResourceScope
	var cleanupCalls int
	resource, err := source.Own(func() error {
		cleanupCalls++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&middle); err != nil {
		t.Fatal(err)
	}
	// Repeating a transfer to the current owner is idempotent and must not
	// append a duplicate cleanup registration.
	if err := resource.TransferTo(&middle); err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&destination); err != nil {
		t.Fatal(err)
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	if err := middle.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls != 0 {
		t.Fatalf("cleanup ran from a former owner: %d calls", cleanupCalls)
	}
	if err := destination.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls != 1 {
		t.Fatalf("destination cleanup calls = %d, want exactly 1", cleanupCalls)
	}
	if err := destination.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls != 1 {
		t.Fatalf("repeated destination close ran cleanup again: %d", cleanupCalls)
	}
}


func TestAutomationResourceScopeStatusTracksOwnershipAndCleanupRetry(t *testing.T) {
	attempts := 0
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		attempts++
		if attempts == 1 { return errors.New("temporary cleanup failure") }
		return nil
	}); err != nil { t.Fatal(err) }

	status := scope.Status()
	if status.CloseRequested || status.Closing || status.OwnedResources != 1 || status.PendingResources != 1 || status.CleanupComplete {
		t.Fatalf("initial scope status = %+v", status)
	}
	if err := scope.Close(); err == nil { t.Fatal("first Close unexpectedly succeeded") }
	status = scope.Status()
	if !status.CloseRequested || status.Closing || status.OwnedResources != 1 || status.PendingResources != 1 || status.CleanupComplete || status.LastCloseError == nil {
		t.Fatalf("failed-close scope status = %+v", status)
	}
	if err := scope.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	status = scope.Status()
	if !status.CloseRequested || status.Closing || status.OwnedResources != 0 || status.PendingResources != 0 || !status.CleanupComplete || status.LastCloseError != nil {
		t.Fatalf("completed scope status = %+v", status)
	}
}
