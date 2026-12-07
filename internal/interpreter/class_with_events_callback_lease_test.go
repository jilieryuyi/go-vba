package interpreter

import (
	"errors"
	"testing"
)

func TestClassDisposeDefersCleanupUntilWithEventsCallbackReturns(t *testing.T) {
	instance := &classInstance{
		withEventsGeneration: map[string]uint64{"source": 3},
		withEventsUnsubs:     make(map[string][]func()),
		listeners:            make(map[string]map[uint64]EventHandler),
	}
	if !instance.beginWithEventsCallback("source", 3) {
		t.Fatal("failed to acquire active callback lease")
	}
	err := instance.dispose()
	if !errors.Is(err, ErrClassInstanceCallbacksInProgress) {
		t.Fatalf("dispose error = %v, want ErrClassInstanceCallbacksInProgress", err)
	}
	if instance.isDisposed() {
		t.Fatal("instance marked disposed while callback still active")
	}
	if instance.fields != nil {
		t.Fatal("unexpected fields environment")
	}
	instance.endWithEventsCallback()
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose retry after callback exit: %v", err)
	}
	if !instance.isDisposed() {
		t.Fatal("instance not marked disposed after callback exit")
	}
}

func TestWithEventsCallbackAdmissionClosesAtomicallyWithDetach(t *testing.T) {
	instance := &classInstance{
		withEventsGeneration: map[string]uint64{"source": 5},
		withEventsUnsubs:     make(map[string][]func()),
		listeners:            make(map[string]map[uint64]EventHandler),
	}
	if !instance.beginWithEventsCallback("source", 5) {
		t.Fatal("initial callback admission failed")
	}
	instance.endWithEventsCallback()
	instance.detachWithEvents()
	if instance.beginWithEventsCallback("source", 5) {
		instance.endWithEventsCallback()
		t.Fatal("callback admitted after event source teardown")
	}
}
