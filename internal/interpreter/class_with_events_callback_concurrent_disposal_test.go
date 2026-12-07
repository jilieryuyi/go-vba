package interpreter

import (
	"errors"
	"testing"
)

func TestConcurrentWithEventsCallbackLeaseBlocksDisposalUntilCallbackReturns(t *testing.T) {
	instance := &classInstance{
		withEventsGeneration: map[string]uint64{"source": 11},
		withEventsUnsubs:     make(map[string][]func()),
		listeners:            make(map[string]map[uint64]EventHandler),
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	callbackDone := make(chan struct{})

	go func() {
		defer close(callbackDone)
		if !instance.beginWithEventsCallback("source", 11) {
			return
		}
		close(entered)
		<-release
		instance.endWithEventsCallback()
	}()

	<-entered
	firstDispose := make(chan error, 1)
	go func() {
		firstDispose <- instance.dispose()
	}()

	if err := <-firstDispose; !errors.Is(err, ErrClassInstanceCallbacksInProgress) {
		t.Fatalf("dispose during active callback = %v, want ErrClassInstanceCallbacksInProgress", err)
	}
	if instance.isDisposed() {
		t.Fatal("instance became disposed while callback lease was active")
	}
	if instance.beginWithEventsCallback("source", 11) {
		instance.endWithEventsCallback()
		t.Fatal("new callback was admitted after disposal invalidated the event source")
	}

	close(release)
	<-callbackDone
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose after callback returned: %v", err)
	}
	if !instance.isDisposed() {
		t.Fatal("instance was not disposed after callback lease drained")
	}
}
