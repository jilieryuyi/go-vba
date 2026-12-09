package interpreter

import (
	"errors"
	"testing"
)

func TestDetachWithEventsRetainsFailedUnsubscribeForRetry(t *testing.T) {
	instance := &classInstance{
		withEventsUnsubs: map[string][]func(){},
		withEventsGeneration: map[string]uint64{"source": 7},
	}
	calls := 0
	instance.withEventsUnsubs["source"] = []func(){
		func() {
			calls++
			if calls == 1 {
				panic(errors.New("transient unsubscribe failure"))
			}
		},
	}

	firstErr := instance.detachWithEvents()
	if firstErr == nil {
		t.Fatal("first detach error = nil, want transient unsubscribe failure")
	}
	if !instance.isEventClosed() {
		t.Fatal("event gate reopened after failed unsubscribe")
	}
	instance.withEventsMu.Lock()
	retained := len(instance.withEventsUnsubs["source"])
	active := instance.withEventsDetachActive
	instance.withEventsMu.Unlock()
	if retained != 1 {
		t.Fatalf("retained unsubscribe obligations = %d, want 1", retained)
	}
	if active {
		t.Fatal("detach active flag remained set after failed pass")
	}
	instance.eventMu.RLock()
	generation := instance.withEventsGeneration["source"]
	instance.eventMu.RUnlock()
	if generation != 8 {
		t.Fatalf("generation after first detach = %d, want 8", generation)
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("retry detach: %v", err)
	}
	if calls != 2 {
		t.Fatalf("unsubscribe calls = %d, want 2", calls)
	}
	instance.withEventsMu.Lock()
	retained = len(instance.withEventsUnsubs["source"])
	active = instance.withEventsDetachActive
	instance.withEventsMu.Unlock()
	if retained != 0 || active {
		t.Fatalf("after successful retry: retained=%d active=%v, want 0/false", retained, active)
	}
	instance.eventMu.RLock()
	generation = instance.withEventsGeneration["source"]
	instance.eventMu.RUnlock()
	if generation != 8 {
		t.Fatalf("generation after retry = %d, want stable 8", generation)
	}
}

func TestDetachWithEventsCoalescesReentrantDetachRequest(t *testing.T) {
	instance := &classInstance{
		withEventsUnsubs: map[string][]func(){},
		withEventsGeneration: map[string]uint64{"source": 2},
	}
	calls := 0
	instance.withEventsUnsubs["source"] = []func(){
		func() {
			calls++
			if err := instance.detachWithEvents(); err != nil {
				t.Errorf("reentrant detach: %v", err)
			}
		},
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("outer detach: %v", err)
	}
	if calls != 1 {
		t.Fatalf("unsubscribe calls = %d, want 1", calls)
	}
	instance.withEventsMu.Lock()
	active := instance.withEventsDetachActive
	retry := instance.withEventsDetachRetry
	retained := len(instance.withEventsUnsubs["source"])
	instance.withEventsMu.Unlock()
	if active || retry || retained != 0 {
		t.Fatalf("after reentrant detach: active=%v retry=%v retained=%d, want false/false/0",
			active, retry, retained)
	}
}

func TestDetachWithEventsRetriesOnlyFailedSubscriptionsAcrossFields(t *testing.T) {
	instance := &classInstance{
		withEventsUnsubs: map[string][]func(){},
		withEventsGeneration: map[string]uint64{"alpha": 4, "beta": 9},
	}
	failedCalls := 0
	successCalls := 0
	instance.withEventsUnsubs["alpha"] = []func(){
		func() {
			failedCalls++
			if failedCalls == 1 {
				panic("temporary alpha unsubscribe failure")
			}
		},
	}
	instance.withEventsUnsubs["beta"] = []func(){
		func() { successCalls++ },
	}

	firstErr := instance.detachWithEvents()
	if firstErr == nil {
		t.Fatal("first detach error = nil, want alpha cleanup failure")
	}
	instance.withEventsMu.Lock()
	alphaRetained := len(instance.withEventsUnsubs["alpha"])
	betaRetained := len(instance.withEventsUnsubs["beta"])
	instance.withEventsMu.Unlock()
	if alphaRetained != 1 || betaRetained != 0 {
		t.Fatalf("retained subscriptions after partial failure: alpha=%d beta=%d, want 1/0",
			alphaRetained, betaRetained)
	}
	if failedCalls != 1 || successCalls != 1 {
		t.Fatalf("first pass calls: alpha=%d beta=%d, want 1/1", failedCalls, successCalls)
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("retry detach after partial failure: %v", err)
	}
	if failedCalls != 2 || successCalls != 1 {
		t.Fatalf("calls after retry: alpha=%d beta=%d, want 2/1 (successful cleanup must not repeat)",
			failedCalls, successCalls)
	}
	instance.withEventsMu.Lock()
	alphaRetained = len(instance.withEventsUnsubs["alpha"])
	betaRetained = len(instance.withEventsUnsubs["beta"])
	instance.withEventsMu.Unlock()
	if alphaRetained != 0 || betaRetained != 0 {
		t.Fatalf("retained subscriptions after retry: alpha=%d beta=%d, want 0/0",
			alphaRetained, betaRetained)
	}
	instance.eventMu.RLock()
	alphaGeneration := instance.withEventsGeneration["alpha"]
	betaGeneration := instance.withEventsGeneration["beta"]
	instance.eventMu.RUnlock()
	if alphaGeneration != 5 || betaGeneration != 10 {
		t.Fatalf("generations after retry: alpha=%d beta=%d, want 5/10",
			alphaGeneration, betaGeneration)
	}
}

func TestDetachWithEventsDrainsCleanupPublishedByReentrantCallback(t *testing.T) {
	instance := &classInstance{
		withEventsUnsubs: map[string][]func(){},
		withEventsGeneration: map[string]uint64{"source": 1},
	}
	firstCalls := 0
	publishedCalls := 0
	instance.withEventsUnsubs["source"] = []func(){
		func() {
			firstCalls++
			instance.withEventsMu.Lock()
			instance.eventMu.Lock()
			instance.withEventsUnsubs["late"] = append(instance.withEventsUnsubs["late"], func() {
				publishedCalls++
			})
			instance.eventMu.Unlock()
			instance.withEventsMu.Unlock()
			if err := instance.detachWithEvents(); err != nil {
				t.Errorf("reentrant detach after publishing cleanup: %v", err)
			}
		},
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("outer detach: %v", err)
	}
	if firstCalls != 1 || publishedCalls != 1 {
		t.Fatalf("cleanup calls: initial=%d reentrant-published=%d, want 1/1", firstCalls, publishedCalls)
	}
	instance.withEventsMu.Lock()
	pending := 0
	for _, callbacks := range instance.withEventsUnsubs {
		pending += len(callbacks)
	}
	active := instance.withEventsDetachActive
	retry := instance.withEventsDetachRetry
	instance.withEventsMu.Unlock()
	if pending != 0 || active || retry {
		t.Fatalf("after draining reentrant cleanup: pending=%d active=%v retry=%v, want 0/false/false",
			pending, active, retry)
	}
}

func TestDetachWithEventsRetainsEarlierFailureAcrossLaterFieldReentrancy(t *testing.T) {
	instance := &classInstance{
		withEventsUnsubs: map[string][]func(){},
		withEventsGeneration: map[string]uint64{"alpha": 3, "beta": 8},
	}
	alphaCalls := 0
	betaCalls := 0
	instance.withEventsUnsubs["alpha"] = []func(){
		func() {
			alphaCalls++
			if alphaCalls == 1 {
				panic(errors.New("temporary alpha unsubscribe failure"))
			}
		},
	}
	instance.withEventsUnsubs["beta"] = []func(){
		func() {
			betaCalls++
			// This is deliberately later in the stable alpha/beta field order.
			// The active detach pass has not published alpha's failure yet.
			if err := instance.detachWithEvents(); err != nil {
				t.Errorf("reentrant detach from beta unsubscribe: %v", err)
			}
		},
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("outer detach: %v", err)
	}
	if alphaCalls != 2 || betaCalls != 1 {
		t.Fatalf("unsubscribe calls after reentrant pass: alpha=%d beta=%d, want 2/1",
			alphaCalls, betaCalls)
	}
	instance.withEventsMu.Lock()
	pending := 0
	for _, callbacks := range instance.withEventsUnsubs {
		pending += len(callbacks)
	}
	active := instance.withEventsDetachActive
	retry := instance.withEventsDetachRetry
	instance.withEventsMu.Unlock()
	if pending != 0 || active || retry {
		t.Fatalf("after reentrant retry: pending=%d active=%v retry=%v, want 0/false/false",
			pending, active, retry)
	}
	instance.eventMu.RLock()
	alphaGeneration := instance.withEventsGeneration["alpha"]
	betaGeneration := instance.withEventsGeneration["beta"]
	instance.eventMu.RUnlock()
	if alphaGeneration != 4 || betaGeneration != 9 {
		t.Fatalf("generations after reentrant retry: alpha=%d beta=%d, want 4/9",
			alphaGeneration, betaGeneration)
	}
}
