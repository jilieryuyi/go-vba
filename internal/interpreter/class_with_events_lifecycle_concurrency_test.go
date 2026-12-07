package interpreter

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestDetachWithEventsClosesSourceAndInvalidatesBindings(t *testing.T) {
	var calls atomic.Int32
	instance := &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: map[string][]func(){
			"source": {func() { calls.Add(1) }},
		},
		withEventsGeneration: map[string]uint64{"source": 7},
	}
	if !instance.withEventsGenerationMatches("source", 7) {
		t.Fatal("active WithEvents generation was rejected")
	}
	instance.detachWithEvents()
	if instance.withEventsGenerationMatches("source", 7) {
		t.Fatal("detached WithEvents generation remained active")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("unsubscribe calls = %d, want 1", got)
	}
	instance.detachWithEvents()
	if got := calls.Load(); got != 1 {
		t.Fatalf("unsubscribe calls after repeated detach = %d, want 1", got)
	}
	instance.eventMu.RLock()
	closed := instance.eventClosed
	generation := instance.withEventsGeneration["source"]
	instance.eventMu.RUnlock()
	if !closed {
		t.Fatal("event source was not marked closed")
	}
	if generation != 8 {
		t.Fatalf("generation after detach = %d, want 8", generation)
	}
}

func TestWithEventsGenerationChecksRaceWithDetach(t *testing.T) {
	instance := &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: make(map[string][]func()),
		withEventsGeneration: map[string]uint64{"source": 1},
	}
	var group sync.WaitGroup
	group.Add(2)
	go func() {
		defer group.Done()
		for i := 0; i < 2000; i++ {
			instance.withEventsGenerationMatches("source", 1)
		}
	}()
	go func() {
		defer group.Done()
		for i := 0; i < 2000; i++ {
			instance.detachWithEvents()
		}
	}()
	group.Wait()
	if instance.withEventsGenerationMatches("source", 1) {
		t.Fatal("generation remained active after concurrent detach")
	}
}
