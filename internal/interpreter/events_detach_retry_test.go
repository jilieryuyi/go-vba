package interpreter

import (
	"errors"
	"testing"
)

func TestDetachWithEventsContinuesAndRetriesOnlyFailedUnsubscribers(t *testing.T) {
	panicCause := errors.New("host unsubscribe panic")
	panicCalls := 0
	successCalls := 0
	instance := &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: map[string][]func(){
			"source": {
				func() {
					panicCalls++
					if panicCalls == 1 {
						panic(panicCause)
					}
				},
				func() {
					successCalls++
				},
			},
		},
		withEventsGeneration: map[string]uint64{"source": 12},
	}

	firstErr := instance.detachWithEvents()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first detach error = %v, want original panic cause", firstErr)
	}
	if panicCalls != 1 || successCalls != 1 {
		t.Fatalf("first detach calls: panicking=%d successful=%d, want 1/1",
			panicCalls, successCalls)
	}
	if instance.withEventsGenerationMatches("source", 12) {
		t.Fatal("event generation remained active after detach began")
	}
	if got := len(instance.withEventsUnsubs["source"]); got != 1 {
		t.Fatalf("retained unsubscribe callbacks = %d, want only the failed callback", got)
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("retry detach: %v", err)
	}
	if panicCalls != 2 || successCalls != 1 {
		t.Fatalf("retry calls: panicking=%d successful=%d, want 2/1",
			panicCalls, successCalls)
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("unsubscribe callbacks after retry = %v, want none", instance.withEventsUnsubs)
	}
	if instance.withEventsGeneration["source"] != 13 {
		t.Fatalf("generation after retry = %d, want 13 (no duplicate invalidation)",
			instance.withEventsGeneration["source"])
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("repeated detach: %v", err)
	}
	if panicCalls != 2 || successCalls != 1 {
		t.Fatalf("repeated detach duplicated callbacks: panicking=%d successful=%d",
			panicCalls, successCalls)
	}
}

func TestWithEventsRollbackRetainsOnlyFailedUnsubscribers(t *testing.T) {
	panicCause := errors.New("rollback unsubscribe panic")
	panicCalls := 0
	successCalls := 0
	instance := &classInstance{
		listeners:            make(map[string]map[uint64]EventHandler),
		withEventsUnsubs:     make(map[string][]func()),
		withEventsGeneration: make(map[string]uint64),
	}

	err := instance.rollbackWithEventsSubscriptions("source", []func(){
		func() {
			panicCalls++
			if panicCalls == 1 {
				panic(panicCause)
			}
		},
		func() { successCalls++ },
	})
	if !errors.Is(err, panicCause) {
		t.Fatalf("rollback error = %v, want original panic cause", err)
	}
	if panicCalls != 1 || successCalls != 1 {
		t.Fatalf("rollback calls = %d/%d, want 1/1", panicCalls, successCalls)
	}
	if got := len(instance.withEventsUnsubs["source"]); got != 1 {
		t.Fatalf("retained rollback callbacks = %d, want only failed callback", got)
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("retry retained rollback: %v", err)
	}
	if panicCalls != 2 || successCalls != 1 {
		t.Fatalf("retry calls = %d/%d, want 2/1", panicCalls, successCalls)
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("pending rollback callbacks after retry = %v, want none", instance.withEventsUnsubs)
	}
}

func TestWithEventsRollbackKeepsCommittedSubscriptionsWhenOldCleanupFails(t *testing.T) {
	panicCause := errors.New("old source unsubscribe panic")
	oldCalls := 0
	newCalls := 0
	instance := &classInstance{
		listeners:            make(map[string]map[uint64]EventHandler),
		withEventsUnsubs:     make(map[string][]func()),
		withEventsGeneration: make(map[string]uint64),
	}
	newSubscription := func() { newCalls++ }
	instance.withEventsUnsubs["source"] = []func(){newSubscription}

	err := instance.rollbackWithEventsSubscriptions("source", []func(){
		func() {
			oldCalls++
			if oldCalls == 1 {
				panic(panicCause)
			}
		},
	})
	if !errors.Is(err, panicCause) {
		t.Fatalf("old subscription cleanup error = %v, want original panic", err)
	}
	pending := instance.withEventsUnsubs["source"]
	if len(pending) != 2 {
		t.Fatalf("pending callbacks after old cleanup failure = %d, want new active + old failed", len(pending))
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("detach after committed replacement: %v", err)
	}
	if oldCalls != 2 {
		t.Fatalf("old unsubscribe calls = %d, want 2", oldCalls)
	}
	if newCalls != 1 {
		t.Fatalf("new unsubscribe calls = %d, want 1", newCalls)
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("pending subscriptions after detach = %v, want empty", instance.withEventsUnsubs)
	}
}
