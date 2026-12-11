//go:build windows && amd64

package runtime

import (
    "errors"
    "os"
    "os/exec"
    "strings"
    "sync"
    "testing"
    "time"
)

func TestNewNativeAutomationMTAReportsWorkerPanicBeforeReady(t *testing.T) {
	originalInitialize := nativeMTAInitializeCOMCall
	nativeMTAInitializeCOMCall = func() (uintptr, error) {
		panic("injected MTA startup panic")
	}
	defer func() { nativeMTAInitializeCOMCall = originalInitialize }()

	apartment, err := NewNativeAutomationMTA()
	if apartment != nil {
		t.Fatal("NewNativeAutomationMTA returned an apartment after startup panic")
	}
	if !errors.Is(err, ErrNativeAutomationMTAWorkerPanicked) {
		t.Fatalf("constructor error=%v; want ErrNativeAutomationMTAWorkerPanicked", err)
	}
}

func TestNativeAutomationMTAWorkerPanicCompletesInFlightAndQueuedTasks(t *testing.T) {
	entered := make(chan struct{})
	allowPanic := make(chan struct{})
	originalBeforeTask := nativeMTABeforeTaskRunCall
	nativeMTABeforeTaskRunCall = func() {
		close(entered)
		<-allowPanic
		panic("injected MTA worker panic")
	}
	defer func() { nativeMTABeforeTaskRunCall = originalBeforeTask }()

	apartment, err := NewNativeAutomationMTA()
	if err != nil { t.Fatal(err) }
	const taskCount = 3
	results := make(chan error, taskCount)
	for i := 0; i < taskCount; i++ {
		go func() { results <- apartment.Do(func() error { return nil }) }()
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(allowPanic)
		t.Fatal("MTA worker did not enter the injected pre-task hook")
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
			t.Fatalf("MTA state before panic: queued=%d inFlight=%v", queued, inFlight)
		}
		time.Sleep(time.Millisecond)
	}
	close(allowPanic)

	for i := 0; i < taskCount; i++ {
		select {
		case err := <-results:
			if !errors.Is(err, ErrNativeAutomationMTAWorkerPanicked) {
				t.Fatalf("task error=%v; want ErrNativeAutomationMTAWorkerPanicked", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("MTA task waiter remained blocked after worker panic")
		}
	}
	select {
	case <-apartment.done:
	case <-time.After(5 * time.Second):
		t.Fatal("MTA worker did not terminate after panic")
	}
	if err := apartment.Close(); !errors.Is(err, ErrNativeAutomationMTAWorkerPanicked) {
		t.Fatalf("Close after worker panic=%v; want ErrNativeAutomationMTAWorkerPanicked", err)
	}
}

func TestNativeAutomationMTARunsOnStableLockedThreadAndAllowsReentrancy(t *testing.T) {
    apartment, err := NewNativeAutomationMTA()
    if err != nil { t.Fatal(err) }
    defer apartment.Close()
    var first, second uint32
    err = apartment.Do(func() error {
        id, _, _ := nativeCOMGetCurrentThreadID.Call()
        first = uint32(id)
        return apartment.Do(func() error {
            nested, _, _ := nativeCOMGetCurrentThreadID.Call()
            second = uint32(nested)
            return nil
        })
    })
    if err != nil { t.Fatal(err) }
    if first == 0 || first != second || first != apartment.threadID {
        t.Fatalf("nested task thread IDs = %d and %d, executor thread = %d", first, second, apartment.threadID)
    }
}

func TestNativeAutomationMTACloseDrainsQueuedTasks(t *testing.T) {
    apartment, err := NewNativeAutomationMTA()
    if err != nil { t.Fatal(err) }
    entered := make(chan struct{})
    release := make(chan struct{})
    firstDone := make(chan error, 1)
    go func() { firstDone <- apartment.Do(func() error { close(entered); <-release; return nil }) }()
    <-entered
    secondDone := make(chan error, 1)
    ranSecond := make(chan struct{})
    go func() { secondDone <- apartment.Do(func() error { close(ranSecond); return nil }) }()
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
    select { case <-ranSecond: case <-time.After(5 * time.Second): t.Fatal("queued task did not run before apartment shutdown") }
    if err := <-closeDone; err != nil { t.Fatal(err) }
    if err := apartment.Do(func() error { return nil }); !errors.Is(err, ErrNativeAutomationApartmentClosed) {
        t.Fatalf("Do after Close error = %v, want ErrNativeAutomationApartmentClosed", err)
    }
    if err := apartment.Close(); err != nil { t.Fatalf("second Close: %v", err) }
}

func TestNativeAutomationMTAReportsTaskPanicAndContinues(t *testing.T) {
    apartment, err := NewNativeAutomationMTA()
    if err != nil { t.Fatal(err) }
    defer apartment.Close()
    panicErr := apartment.Do(func() error { panic("test panic") })
    if panicErr == nil { t.Fatal("Do after task panic returned nil") }
    var wg sync.WaitGroup
    wg.Add(1)
    go func() { defer wg.Done(); if err := apartment.Do(func() error { return nil }); err != nil { t.Errorf("executor did not recover after task panic: %v", err) } }()
    wg.Wait()
}
func TestNativeAutomationMTAWithResourceScopeCleansUpOnApartmentThread(t *testing.T) {
    apartment, err := NewNativeAutomationMTA()
    if err != nil { t.Fatal(err) }
    defer apartment.Close()
    var callbackThread, cleanupThread uint32
    err = apartment.WithResourceScope(func(scope *AutomationResourceScope) error {
        id, _, _ := nativeCOMGetCurrentThreadID.Call()
        callbackThread = uint32(id)
        _, err := scope.Own(func() error {
            cleanupID, _, _ := nativeCOMGetCurrentThreadID.Call()
            cleanupThread = uint32(cleanupID)
            return nil
        })
        return err
    })
    if err != nil { t.Fatal(err) }
    if callbackThread == 0 || callbackThread != cleanupThread || callbackThread != apartment.threadID {
        t.Fatalf("callback thread = %d, cleanup thread = %d, executor thread = %d", callbackThread, cleanupThread, apartment.threadID)
    }
}

func TestNativeAutomationMTAWithResourceScopeJoinsCallbackAndCleanupErrors(t *testing.T) {
    apartment, err := NewNativeAutomationMTA()
    if err != nil { t.Fatal(err) }
    defer apartment.Close()
    callbackErr := errors.New("callback failure")
    cleanupErr := errors.New("cleanup failure")
    err = apartment.WithResourceScope(func(scope *AutomationResourceScope) error {
        if _, ownErr := scope.Own(func() error { return cleanupErr }); ownErr != nil { return ownErr }
        return callbackErr
    })
    if !errors.Is(err, callbackErr) || !errors.Is(err, cleanupErr) {
        t.Fatalf("WithResourceScope error = %v, want callback and cleanup errors", err)
    }
}
func TestNativeAutomationMTAWithResourceScopePreservesPanicAndCleanupError(t *testing.T) {
    apartment, err := NewNativeAutomationMTA()
    if err != nil { t.Fatal(err) }
    defer apartment.Close()
    cleanupErr := errors.New("cleanup failure after panic")
    err = apartment.WithResourceScope(func(scope *AutomationResourceScope) error {
        if _, ownErr := scope.Own(func() error { return cleanupErr }); ownErr != nil { return ownErr }
        panic("callback panic")
    })
    if err == nil || !errors.Is(err, cleanupErr) {
        t.Fatalf("WithResourceScope panic result = %v, want panic and cleanup error", err)
    }
    if err := apartment.Do(func() error { return nil }); err != nil {
        t.Fatalf("executor did not recover after scoped panic: %v", err)
    }
}
func TestNativeAutomationMTAReleasesCOMReferenceThroughResourceScope(t *testing.T) {
    apartment, err := NewNativeAutomationMTA()
    if err != nil { t.Fatal(err) }
    defer apartment.Close()
    pointer, keepAlive := newFakeNativeAutomationReferencePointer()
    defer keepAlive()
    originalRelease := nativeCOMReleaseCall
    var releaseThread uint32
    nativeCOMReleaseCall = func(function, released uintptr) {
        if released != pointer { t.Errorf("Release pointer = %#x, want %#x", released, pointer) }
        id, _, _ := nativeCOMGetCurrentThreadID.Call()
        releaseThread = uint32(id)
    }
    defer func() { nativeCOMReleaseCall = originalRelease }()
    reference := &NativeAutomationDispatchReference{pointer: pointer}
    err = apartment.WithResourceScope(func(scope *AutomationResourceScope) error {
        _, ownErr := scope.Own(reference.Close)
        return ownErr
    })
    if err != nil { t.Fatal(err) }
    if got := reference.Pointer(); got != 0 { t.Fatalf("reference pointer after scoped cleanup = %#x, want zero", got) }
    if releaseThread == 0 || releaseThread != apartment.threadID {
        t.Fatalf("COM Release thread = %d, MTA thread = %d", releaseThread, apartment.threadID)
    }
}
func TestNativeAutomationMTAWithDispatchReferenceAcquiresUsesAndReleasesOnApartment(t *testing.T) {
	apartment, err := NewNativeAutomationMTA()
	if err != nil { t.Fatal(err) }
	defer apartment.Close()
	pointer, keepAlive := newFakeNativeAutomationReferencePointer()
	defer keepAlive()
	originalRelease := nativeCOMReleaseCall
	var acquireThread, useThread, releaseThread uint32
	var releaseCount int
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
			if reference.Pointer() != pointer { return errors.New("callback received unexpected IDispatch pointer") }
			return nil
		},
	)
	if err != nil { t.Fatal(err) }
	if acquireThread == 0 || acquireThread != apartment.threadID || useThread != apartment.threadID || releaseThread != apartment.threadID {
		t.Fatalf("thread IDs: acquire=%d use=%d release=%d executor=%d", acquireThread, useThread, releaseThread, apartment.threadID)
	}
	if releaseCount != 1 { t.Fatalf("Release count = %d, want 1", releaseCount) }
}

func TestNativeAutomationMTAWithDispatchReferenceReleasesAfterCallbackError(t *testing.T) {
	apartment, err := NewNativeAutomationMTA()
	if err != nil { t.Fatal(err) }
	defer apartment.Close()
	pointer, keepAlive := newFakeNativeAutomationReferencePointer()
	defer keepAlive()
	originalRelease := nativeCOMReleaseCall
	releaseCount := 0
	nativeCOMReleaseCall = func(function, released uintptr) { releaseCount++ }
	defer func() { nativeCOMReleaseCall = originalRelease }()
	callbackErr := errors.New("dispatch callback failed")
	err = apartment.WithDispatchReference(
		func() (*NativeAutomationDispatchReference, error) { return AdoptNativeAutomationDispatchReference(pointer) },
		func(*NativeAutomationDispatchReference) error { return callbackErr },
	)
	if !errors.Is(err, callbackErr) { t.Fatalf("WithDispatchReference error = %v, want callback error", err) }
	if releaseCount != 1 { t.Fatalf("Release count = %d, want 1", releaseCount) }
}

func TestNativeAutomationCallbackPreservesPanicNil(t *testing.T) {
	const helperEnv = "GOVBA_NATIVE_CALLBACK_PANICNIL_HELPER"
	if os.Getenv(helperEnv) == "1" {
		err := runNativeAutomationCallback("test native callback", func() error {
			panic(nil)
		})
		var panicErr *NativeAutomationCallbackPanicError
		if !errors.As(err, &panicErr) {
			t.Fatalf("callback error %T does not expose NativeAutomationCallbackPanicError: %v", err, err)
		}
		if panicErr.Value != nil {
			t.Fatalf("panicnil payload = %#v, want nil", panicErr.Value)
		}
		if panicErr.Operation != "test native callback" {
			t.Fatalf("operation = %q", panicErr.Operation)
		}
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestNativeAutomationCallbackPreservesPanicNil$")
	env := os.Environ()
	found := false
	for i, entry := range env {
		if strings.HasPrefix(entry, "GODEBUG=") {
			env[i] = "GODEBUG=panicnil=1"
			found = true
			break
		}
	}
	if !found {
		env = append(env, "GODEBUG=panicnil=1")
	}
	cmd.Env = append(env, helperEnv+"=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("panicnil compatibility subprocess failed: %v\n%s", err, output)
	}
}

func TestNativeAutomationMTACloseReportsCOMUninitializePanic(t *testing.T) {
	originalUninitialize := nativeMTAUninitializeCOMCall
	nativeMTAUninitializeCOMCall = func() {
		panic("injected MTA CoUninitialize panic")
	}
	defer func() { nativeMTAUninitializeCOMCall = originalUninitialize }()

	apartment, err := NewNativeAutomationMTA()
	if err != nil {
		t.Fatal(err)
	}
	if err := apartment.Close(); !errors.Is(err, ErrNativeAutomationMTAWorkerPanicked) {
		t.Fatalf("Close after CoUninitialize panic=%v; want ErrNativeAutomationMTAWorkerPanicked", err)
	}
	if err := apartment.Do(func() error { return nil }); !errors.Is(err, ErrNativeAutomationApartmentClosed) {
		t.Fatalf("Do after CoUninitialize panic=%v; want ErrNativeAutomationApartmentClosed", err)
	}
}

