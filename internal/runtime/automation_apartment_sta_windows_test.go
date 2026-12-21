//go:build windows && amd64

package runtime

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestNativeAutomationSTARunsOnStableLockedThreadAndAllowsReentrancy(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer apartment.Close()
	var first, nested uint32
	err = apartment.Do(func() error {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		first = uint32(id)
		return apartment.Do(func() error {
			id, _, _ := nativeCOMGetCurrentThreadID.Call()
			nested = uint32(id)
			return nil
		})
	})
	if err != nil { t.Fatal(err) }
	if first == 0 || first != nested || first != apartment.threadID {
		t.Fatalf("thread IDs: first=%d nested=%d executor=%d", first, nested, apartment.threadID)
	}
}

func TestNativeAutomationSTAWithResourceScopeCleansUpOnApartmentThread(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer apartment.Close()
	var callbackThread, cleanupThread uint32
	err = apartment.WithResourceScope(func(scope *AutomationResourceScope) error {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		callbackThread = uint32(id)
		_, err := scope.Own(func() error {
			id, _, _ := nativeCOMGetCurrentThreadID.Call()
			cleanupThread = uint32(id)
			return nil
		})
		return err
	})
	if err != nil { t.Fatal(err) }
	if callbackThread == 0 || callbackThread != cleanupThread || callbackThread != apartment.threadID {
		t.Fatalf("callback=%d cleanup=%d executor=%d", callbackThread, cleanupThread, apartment.threadID)
	}
}

func TestNativeAutomationSTACloseDrainsAcceptedTasksAndRejectsNewTasks(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	entered := make(chan struct{})
	release := make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- apartment.Do(func() error { close(entered); <-release; return nil })
	}()
	<-entered

	secondRan := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() { secondDone <- apartment.Do(func() error { close(secondRan); return nil }) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		apartment.mu.Lock()
		queued := len(apartment.queue)
		apartment.mu.Unlock()
		if queued == 1 { break }
		if time.Now().After(deadline) { t.Fatal("second task was not queued") }
		time.Sleep(time.Millisecond)
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- apartment.Close() }()
	close(release)
	if err := <-firstDone; err != nil { t.Fatal(err) }
	if err := <-secondDone; err != nil { t.Fatal(err) }
	select {
	case <-secondRan:
	case <-time.After(5 * time.Second): t.Fatal("accepted task was not drained")
	}
	if err := <-closeDone; err != nil { t.Fatal(err) }
	if err := apartment.Do(func() error { return nil }); !errors.Is(err, ErrNativeAutomationApartmentClosed) {
		t.Fatalf("Do after Close = %v", err)
	}
	if err := apartment.Close(); err != nil { t.Fatalf("second Close: %v", err) }
}

func TestNativeAutomationSTAContainsTaskPanicAndContinues(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer apartment.Close()
	if err := apartment.Do(func() error { panic("STA test panic") }); err == nil {
		t.Fatal("panic did not become an error")
	}
	if err := apartment.Do(func() error { return nil }); err != nil {
		t.Fatalf("STA did not continue after panic: %v", err)
	}
}

func TestNativeAutomationSTAWithDispatchReferenceAcquiresUsesAndReleasesOnApartment(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer apartment.Close()
	pointer, keepAlive := newFakeNativeAutomationReferencePointer()
	defer keepAlive()
	originalRelease := nativeCOMReleaseCall
	var acquireThread, useThread, releaseThread uint32
	releaseCount := 0
	nativeCOMReleaseCall = func(function, released uintptr) {
		if released != pointer { t.Errorf("Release pointer = %#x, want %#x", released, pointer) }
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		releaseThread = uint32(id)
		releaseCount++
	}
	defer func() { nativeCOMReleaseCall = originalRelease }()
	err = apartment.WithDispatchReference(
		func() (*NativeAutomationDispatchReference, error) {
			id, _, _ := nativeCOMGetCurrentThreadID.Call()
			acquireThread = uint32(id)
			return AdoptNativeAutomationDispatchReference(pointer)
		},
		func(reference *NativeAutomationDispatchReference) error {
			id, _, _ := nativeCOMGetCurrentThreadID.Call()
			useThread = uint32(id)
			if reference.Pointer() != pointer { return errors.New("unexpected IDispatch pointer") }
			return nil
		},
	)
	if err != nil { t.Fatal(err) }
	if acquireThread != apartment.threadID || useThread != apartment.threadID || releaseThread != apartment.threadID {
		t.Fatalf("thread IDs acquire=%d use=%d release=%d STA=%d", acquireThread, useThread, releaseThread, apartment.threadID)
	}
	if releaseCount != 1 { t.Fatalf("Release count = %d, want 1", releaseCount) }
}

func TestNativeAutomationSTAWithResourceScopePreservesTypedPanicAndClosesScope(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}
	defer apartment.Close()

	cleanupCalled := false
	callbackPanic := errors.New("STA scoped callback panic")
	err = apartment.WithResourceScope(func(scope *AutomationResourceScope) error {
		if _, ownErr := scope.Own(func() error {
			cleanupCalled = true
			return nil
		}); ownErr != nil {
			return ownErr
		}
		panic(callbackPanic)
	})
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("WithResourceScope error %T does not preserve callback panic: %v", err, err)
	}
	if !errors.Is(err, callbackPanic) {
		t.Fatalf("WithResourceScope error %v does not unwrap callback panic", err)
	}
	if !cleanupCalled {
		t.Fatal("resource scope cleanup did not run after callback panic")
	}
	if err := apartment.Do(func() error { return nil }); err != nil {
		t.Fatalf("STA executor did not continue after scoped panic: %v", err)
	}
}


func TestNativeAutomationSTACloseKeepsApartmentAliveUntilByRefCleanupSucceeds(t *testing.T) {
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("pre-existing pending ByRef cleanup count=%d; want 0", got)
	}
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}

	var attempts int
	scope := &AutomationResourceScope{}
	if _, err := scope.Own(func() error {
		attempts++
		if attempts <= 2 {
			return errors.New("injected COM Release failure")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reference := &nativeAutomationEventByRefReference{active: true, apartment: apartment}
	reference.retainScope(scope)
	if err := reference.close(); err == nil {
		t.Fatal("initial ByRef cleanup should fail")
	}
	enqueueNativeAutomationEventByRefCleanup(reference)
	if got := pendingNativeAutomationEventByRefCleanupCountForApartment(apartment); got != 1 {
		t.Fatalf("pending cleanup count for owning STA=%d; want 1", got)
	}

	// The first shutdown attempt retries the retained release. It must refuse
	// to stop the message pump while the native owner is still outstanding.
	if err := apartment.Close(); err == nil {
		t.Fatal("Close succeeded while the retained COM Release still failed")
	}
	if err := apartment.Do(func() error { return nil }); err != nil {
		t.Fatalf("STA stopped after retryable cleanup failure: %v", err)
	}
	if got := pendingNativeAutomationEventByRefCleanupCountForApartment(apartment); got != 1 {
		t.Fatalf("failed shutdown lost retained cleanup; pending=%d", got)
	}

	if err := apartment.Close(); err != nil {
		t.Fatalf("Close after cleanup became retryable: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("COM Release attempts=%d; want 3", attempts)
	}
	if got := pendingNativeAutomationEventByRefCleanupCountForApartment(apartment); got != 0 {
		t.Fatalf("closed STA still owns pending cleanup=%d", got)
	}
	if err := apartment.Do(func() error { return nil }); !errors.Is(err, ErrNativeAutomationApartmentClosed) {
		t.Fatalf("Do after successful Close=%v; want apartment closed", err)
	}
	if err := apartment.Close(); err != nil {
		t.Fatalf("repeated Close after successful shutdown: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("repeated Close retried completed ByRef cleanup: attempts=%d, want 3", attempts)
	}
	if got := pendingNativeAutomationEventByRefCleanupCountForApartment(apartment); got != 0 {
		t.Fatalf("repeated Close changed pending cleanup count=%d; want 0", got)
	}
}


func TestNativeAutomationSTAByRefCleanupAccountingIsApartmentScoped(t *testing.T) {
	first, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	makePending := func(apartment *NativeAutomationSTA) *nativeAutomationEventByRefReference {
		scope := &AutomationResourceScope{}
		attempts := 0
		if _, err := scope.Own(func() error {
			attempts++
			if attempts == 1 {
				return errors.New("injected first Release failure")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		reference := &nativeAutomationEventByRefReference{active: true, apartment: apartment}
		reference.retainScope(scope)
		if err := reference.close(); err == nil {
			t.Fatal("initial scope close should retain failed cleanup")
		}
		enqueueNativeAutomationEventByRefCleanup(reference)
		return reference
	}
	firstRef := makePending(first)
	secondRef := makePending(second)

	if got := pendingNativeAutomationEventByRefCleanupCountForApartment(first); got != 1 {
		t.Fatalf("first STA pending count=%d; want 1", got)
	}
	if got := pendingNativeAutomationEventByRefCleanupCountForApartment(second); got != 1 {
		t.Fatalf("second STA pending count=%d; want 1", got)
	}
	if err := RetryNativeAutomationEventByRefCleanup(first); err != nil {
		t.Fatalf("retry first STA cleanup: %v", err)
	}
	if got := pendingNativeAutomationEventByRefCleanupCountForApartment(first); got != 0 {
		t.Fatalf("first STA pending count after retry=%d; want 0", got)
	}
	if got := pendingNativeAutomationEventByRefCleanupCountForApartment(second); got != 1 {
		t.Fatalf("retrying first STA changed second STA pending count=%d; want 1", got)
	}
	if err := RetryNativeAutomationEventByRefCleanup(second); err != nil {
		t.Fatalf("retry second STA cleanup: %v", err)
	}
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("global pending cleanup count=%d; want 0", got)
	}
	if firstRef.apartment != first || secondRef.apartment != second {
		t.Fatal("cleanup references lost their owning STA")
	}
}


func TestNativeAutomationSTACloseDrainsByRefCleanupCreatedByAcceptedTask(t *testing.T) {
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("pre-existing pending ByRef cleanup count=%d; want 0", got)
	}
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	taskDone := make(chan error, 1)
	var releaseAttempts int
	go func() {
		taskDone <- apartment.Do(func() error {
			close(entered)
			<-release
			scope := &AutomationResourceScope{}
			if _, err := scope.Own(func() error {
				releaseAttempts++
				if releaseAttempts == 1 {
					return errors.New("initial callback cleanup failure")
				}
				return nil
			}); err != nil {
				return err
			}
			reference := &nativeAutomationEventByRefReference{active: true, apartment: apartment}
			reference.retainScope(scope)
			if err := reference.close(); err == nil {
				return errors.New("expected initial ByRef cleanup failure")
			}
			enqueueNativeAutomationEventByRefCleanup(reference)
			return nil
		})
	}()
	<-entered

	closeDone := make(chan error, 1)
	go func() { closeDone <- apartment.Close() }()

	// Wait until Close has closed admission and queued its terminal task.
	deadline := time.Now().Add(5 * time.Second)
	for {
		apartment.mu.Lock()
		queued, closed := len(apartment.queue), apartment.closed
		apartment.mu.Unlock()
		if queued == 1 && closed {
			break
		}
		if time.Now().After(deadline) {
			close(release)
			t.Fatal("STA shutdown task was not queued")
		}
		time.Sleep(time.Millisecond)
	}
	close(release)
	if err := <-taskDone; err != nil {
		t.Fatalf("accepted task failed: %v", err)
	}
	if err := <-closeDone; err != nil {
		t.Fatalf("Close did not drain cleanup created by accepted task: %v", err)
	}
	if releaseAttempts != 2 {
		t.Fatalf("ByRef Release attempts=%d; want 2", releaseAttempts)
	}
	if got := pendingNativeAutomationEventByRefCleanupCountForApartment(apartment); got != 0 {
		t.Fatalf("closed STA retained pending cleanup count=%d; want 0", got)
	}
}


func TestNativeAutomationSTAPostFailureRollsBackDoAndCloseAdmission(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}
	originalPost := nativeSTAPostThreadMessageCall
	defer func() {
		nativeSTAPostThreadMessageCall = originalPost
		_ = apartment.Close()
	}()

	nativeSTAPostThreadMessageCall = func(uint32) error {
		return fmt.Errorf("%w: injected PostThreadMessageW failure", ErrNativeAutomationSTAPostFailed)
	}
	if err := apartment.Do(func() error { return nil }); !errors.Is(err, ErrNativeAutomationSTAPostFailed) {
		t.Fatalf("Do after injected wake failure=%v; want ErrNativeAutomationSTAPostFailed", err)
	}
	if err := apartment.Close(); !errors.Is(err, ErrNativeAutomationSTAPostFailed) {
		t.Fatalf("Close after injected wake failure=%v; want ErrNativeAutomationSTAPostFailed", err)
	}

	apartment.mu.Lock()
	closed, queued := apartment.closed, len(apartment.queue)
	apartment.mu.Unlock()
	if closed || queued != 0 {
		t.Fatalf("failed wake left apartment closed=%v queued=%d; want open and empty", closed, queued)
	}

	nativeSTAPostThreadMessageCall = originalPost
	if err := apartment.Do(func() error { return nil }); err != nil {
		t.Fatalf("STA did not accept work after failed Close rollback: %v", err)
	}
	if err := apartment.Close(); err != nil {
		t.Fatalf("Close retry after restoring message post: %v", err)
	}
}

func TestNativeAutomationSTAConcurrentCloseDrainsAcceptedTask(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	entered := make(chan struct{})
	release := make(chan struct{})
	taskDone := make(chan error, 1)
	go func() {
		taskDone <- apartment.Do(func() error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered
	const callers = 8
	results := make(chan error, callers)
	var started sync.WaitGroup
	started.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			started.Done()
			results <- apartment.Close()
		}()
	}
	started.Wait()
	// Wait until Close has closed admission and appended its shutdown task.
	deadline := time.Now().Add(5 * time.Second)
	for {
		apartment.mu.Lock()
		closed := apartment.closed
		apartment.mu.Unlock()
		if closed { break }
		if time.Now().After(deadline) {
			close(release)
			t.Fatal("concurrent Close callers did not close task admission")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case err := <-results:
		t.Fatalf("Close returned before accepted task completed: %v", err)
	default:
	}
	close(release)
	if err := <-taskDone; err != nil { t.Fatalf("accepted Do task: %v", err) }
	for i := 0; i < callers; i++ {
		if err := <-results; err != nil { t.Fatalf("Close caller %d: %v", i, err) }
	}
	if err := apartment.Do(func() error { return nil }); !errors.Is(err, ErrNativeAutomationApartmentClosed) {
		t.Fatalf("Do after concurrent Close=%v; want ErrNativeAutomationApartmentClosed", err)
	}
}

func TestNativeAutomationSTACloseReturnsMessagePumpTerminalError(t *testing.T) {
	wantErr := errors.New("injected message pump failure")
	originalWait := nativeSTAMsgWaitCall
	nativeSTAMsgWaitCall = func() (uintptr, error) { return nativeSTAwaitFailed, wantErr }
	defer func() { nativeSTAMsgWaitCall = originalWait }()

	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	select {
	case <-apartment.done:
	case <-time.After(5 * time.Second):
		t.Fatal("STA worker did not terminate after injected message pump failure")
	}
	if err := apartment.Close(); !errors.Is(err, ErrNativeAutomationSTAMessagePumpFailed) {
		t.Fatalf("Close after message pump failure=%v; want ErrNativeAutomationSTAMessagePumpFailed", err)
	}
	if err := apartment.Do(func() error { return nil }); !errors.Is(err, ErrNativeAutomationApartmentClosed) {
		t.Fatalf("Do after terminal message pump failure=%v; want ErrNativeAutomationApartmentClosed", err)
	}
}

func TestNativeAutomationSTAWaitFailureCompletesAcceptedQueuedTask(t *testing.T) {
	waitEntered := make(chan struct{})
	allowFailure := make(chan struct{})
	wantErr := errors.New("injected message pump failure with queued work")
	originalWait := nativeSTAMsgWaitCall
	nativeSTAMsgWaitCall = func() (uintptr, error) {
		select {
		case <-waitEntered:
		default:
			close(waitEntered)
		}
		<-allowFailure
		return nativeSTAwaitFailed, wantErr
	}
	defer func() { nativeSTAMsgWaitCall = originalWait }()

	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	select {
	case <-waitEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("STA worker did not enter the injected message wait")
	}

	taskDone := make(chan error, 1)
	go func() { taskDone <- apartment.Do(func() error { return nil }) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		apartment.mu.Lock()
		queued := len(apartment.queue)
		apartment.mu.Unlock()
		if queued == 1 { break }
		if time.Now().After(deadline) {
			close(allowFailure)
			t.Fatal("accepted task was not queued before message pump failure")
		}
		time.Sleep(time.Millisecond)
	}
	close(allowFailure)

	select {
	case err := <-taskDone:
		if !errors.Is(err, ErrNativeAutomationSTAMessagePumpFailed) {
			t.Fatalf("accepted task error=%v; want ErrNativeAutomationSTAMessagePumpFailed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("accepted task waiter remained blocked after message pump failure")
	}
	if err := apartment.Close(); !errors.Is(err, ErrNativeAutomationSTAMessagePumpFailed) {
		t.Fatalf("Close after message pump failure=%v; want ErrNativeAutomationSTAMessagePumpFailed", err)
	}
}

func TestNewNativeAutomationSTAReportsWorkerPanicBeforeReady(t *testing.T) {
	originalInitialize := nativeSTAInitializeCOMCall
	nativeSTAInitializeCOMCall = func() (uintptr, error) {
		panic("injected startup panic before readiness")
	}
	defer func() { nativeSTAInitializeCOMCall = originalInitialize }()

	apartment, err := NewNativeAutomationSTA()
	if apartment != nil {
		t.Fatal("NewNativeAutomationSTA returned an apartment after startup panic")
	}
	if !errors.Is(err, ErrNativeAutomationSTAWorkerPanicked) {
		t.Fatalf("constructor error=%v; want ErrNativeAutomationSTAWorkerPanicked", err)
	}
}

func TestNativeAutomationSTAWorkerPanicCompletesInFlightAndQueuedTasks(t *testing.T) {
	entered := make(chan struct{})
	allowPanic := make(chan struct{})
	originalBeforeTask := nativeSTABeforeTaskRunCall
	nativeSTABeforeTaskRunCall = func() {
		close(entered)
		<-allowPanic
		panic("injected STA worker panic before task dispatch")
	}
	defer func() { nativeSTABeforeTaskRunCall = originalBeforeTask }()

	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	const taskCount = 3
	results := make(chan error, taskCount)
	go func() { results <- apartment.Do(func() error { return nil }) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(allowPanic)
		t.Fatal("STA worker did not enter the injected pre-task hook")
	}
	for i := 1; i < taskCount; i++ {
		go func() { results <- apartment.Do(func() error { return nil }) }()
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		apartment.mu.Lock()
		queued := len(apartment.queue)
		inFlight := apartment.inFlight != nil
		apartment.mu.Unlock()
		if queued == taskCount-1 && inFlight { break }
		if time.Now().After(deadline) {
			close(allowPanic)
			t.Fatalf("STA state before panic: queued=%d inFlight=%v", queued, inFlight)
		}
		time.Sleep(time.Millisecond)
	}
	close(allowPanic)

	for i := 0; i < taskCount; i++ {
		select {
		case err := <-results:
			if !errors.Is(err, ErrNativeAutomationSTAWorkerPanicked) {
				t.Fatalf("task error=%v; want ErrNativeAutomationSTAWorkerPanicked", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("STA task waiter remained blocked after worker panic")
		}
	}
	select {
	case <-apartment.done:
	case <-time.After(5 * time.Second):
		t.Fatal("STA worker did not terminate after panic")
	}
	if err := apartment.Close(); !errors.Is(err, ErrNativeAutomationSTAWorkerPanicked) {
		t.Fatalf("Close after worker panic=%v; want ErrNativeAutomationSTAWorkerPanicked", err)
	}
}

func TestNativeAutomationSTAWorkerPanicCompletesAcceptedQueuedTasks(t *testing.T) {
	waitEntered := make(chan struct{})
	allowPanic := make(chan struct{})
	originalWait := nativeSTAMsgWaitCall
	nativeSTAMsgWaitCall = func() (uintptr, error) {
		close(waitEntered)
		<-allowPanic
		panic("injected STA worker panic")
	}
	defer func() { nativeSTAMsgWaitCall = originalWait }()

	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	select {
	case <-waitEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("STA worker did not enter injected wait")
	}

	const taskCount = 3
	results := make(chan error, taskCount)
	for i := 0; i < taskCount; i++ {
		go func() { results <- apartment.Do(func() error { return nil }) }()
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		apartment.mu.Lock()
		queued := len(apartment.queue)
		apartment.mu.Unlock()
		if queued == taskCount { break }
		if time.Now().After(deadline) {
			close(allowPanic)
			t.Fatalf("accepted tasks queued=%d; want %d", queued, taskCount)
		}
		time.Sleep(time.Millisecond)
	}
	close(allowPanic)

	for i := 0; i < taskCount; i++ {
		select {
		case err := <-results:
			if !errors.Is(err, ErrNativeAutomationSTAWorkerPanicked) {
				t.Fatalf("accepted task error=%v; want ErrNativeAutomationSTAWorkerPanicked", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("accepted task waiter remained blocked after STA worker panic")
		}
	}
	select {
	case <-apartment.done:
	case <-time.After(5 * time.Second):
		t.Fatal("STA worker did not terminate after panic")
	}
	if err := apartment.Close(); !errors.Is(err, ErrNativeAutomationSTAWorkerPanicked) {
		t.Fatalf("Close after worker panic=%v; want ErrNativeAutomationSTAWorkerPanicked", err)
	}
}

func TestNativeAutomationSTACloseRefusesWhileNativeEventCallbackLeaseIsActive(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}
	if !apartment.beginEventCallback() {
		t.Fatal("new STA rejected an event callback lease")
	}
	if err := apartment.Close(); err == nil {
		t.Fatal("Close succeeded while a native event callback lease was active")
	}
	if err := apartment.Do(func() error { return nil }); err != nil {
		t.Fatalf("STA did not reopen after active callback blocked shutdown: %v", err)
	}
	apartment.endEventCallback()
	if err := apartment.Close(); err != nil {
		t.Fatalf("Close after callback lease ended: %v", err)
	}
}

func TestNativeAutomationSTACloseReportsCOMUninitializePanic(t *testing.T) {
	originalUninitialize := nativeSTAUninitializeCOMCall
	nativeSTAUninitializeCOMCall = func() {
		panic("injected CoUninitialize panic")
	}
	defer func() { nativeSTAUninitializeCOMCall = originalUninitialize }()

	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}
	if err := apartment.Close(); !errors.Is(err, ErrNativeAutomationSTAWorkerPanicked) {
		t.Fatalf("Close after CoUninitialize panic=%v; want ErrNativeAutomationSTAWorkerPanicked", err)
	}
	if err := apartment.Do(func() error { return nil }); !errors.Is(err, ErrNativeAutomationApartmentClosed) {
		t.Fatalf("Do after CoUninitialize panic=%v; want ErrNativeAutomationApartmentClosed", err)
	}
}

