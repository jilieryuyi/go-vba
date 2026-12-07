//go:build windows && amd64

package runtime

import (
	"errors"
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
