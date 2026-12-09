package interpreter

import (
	"testing"
	"time"
)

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
