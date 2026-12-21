package interpreter

import (
	"errors"
	"testing"
	"time"
)

func TestDetachWithEventsDoesNotRetryReentrantFailedUnsubscribeForever(t *testing.T) {
	failure := errors.New("persistent unsubscribe failure")
	calls := 0
	var nestedErr error
	instance := &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: make(map[string][]func()),
		withEventsGeneration: map[string]uint64{"source": 9},
	}
	instance.withEventsUnsubs["source"] = []func(){func() {
		calls++
		nestedErr = instance.detachWithEvents()
		panic(failure)
	}}

	done := make(chan error, 1)
	go func() { done <- instance.detachWithEvents() }()
	select {
	case err := <-done:
		if !errors.Is(err, failure) {
			t.Fatalf("first detach error = %v, want persistent unsubscribe failure", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("detach looped indefinitely after reentrant unsubscribe failure")
	}
	if nestedErr != nil {
		t.Fatalf("reentrant detach error = %v, want nil while outer detach is active", nestedErr)
	}
	if calls != 1 {
		t.Fatalf("first detach unsubscribe calls = %d, want 1", calls)
	}
	if got := len(instance.withEventsUnsubs["source"]); got != 1 {
		t.Fatalf("retained failed unsubscribe callbacks = %d, want 1", got)
	}

	secondErr := instance.detachWithEvents()
	if !errors.Is(secondErr, failure) {
		t.Fatalf("second detach error = %v, want persistent unsubscribe failure", secondErr)
	}
	if calls != 2 {
		t.Fatalf("total unsubscribe calls after explicit retry = %d, want 2", calls)
	}
	if got := len(instance.withEventsUnsubs["source"]); got != 1 {
		t.Fatalf("retained failed unsubscribe callbacks after retry = %d, want 1", got)
	}
}

func TestDetachWithEventsAllowsReentrantUnsubscribe(t *testing.T) {
	instance := &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: make(map[string][]func()),
		withEventsGeneration: map[string]uint64{"source": 4},
	}
	unsubscribeCalls := 0
	var nestedErr error
	instance.withEventsUnsubs["source"] = []func(){
		func() {
			unsubscribeCalls++
			nestedErr = instance.detachWithEvents()
		},
	}

	done := make(chan error, 1)
	go func() {
		done <- instance.detachWithEvents()
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("outer detach: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("detach deadlocked when unsubscribe re-entered detachWithEvents")
	}
	if nestedErr != nil {
		t.Fatalf("reentrant detach: %v", nestedErr)
	}
	if unsubscribeCalls != 1 {
		t.Fatalf("unsubscribe calls = %d, want 1", unsubscribeCalls)
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("pending unsubscribers = %v, want empty", instance.withEventsUnsubs)
	}
	if instance.withEventsGeneration["source"] != 5 {
		t.Fatalf("source generation = %d, want 5", instance.withEventsGeneration["source"])
	}
}
