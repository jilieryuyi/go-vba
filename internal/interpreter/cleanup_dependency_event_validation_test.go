package interpreter

import (
	"errors"
	"fmt"
	"testing"
)

func TestCleanupDependencyValidateRejectsCorruptEventHistory(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*CleanupDependencyRegistry)
	}{
		{
			name: "zero sequence",
			mutate: func(r *CleanupDependencyRegistry) {
				r.events[0].Sequence = 0
			},
		},
		{
			name: "duplicate sequence",
			mutate: func(r *CleanupDependencyRegistry) {
				r.events[2].Sequence = r.events[1].Sequence
			},
		},
		{
			name: "decreasing sequence",
			mutate: func(r *CleanupDependencyRegistry) {
				r.events[3].Sequence = r.events[1].Sequence
			},
		},
		{
			name: "sequence beyond latest",
			mutate: func(r *CleanupDependencyRegistry) {
				r.events[3].Sequence = r.nextEventSequence + 1
			},
		},
		{
			name: "event history exceeds bound",
			mutate: func(r *CleanupDependencyRegistry) {
				r.events = make([]CleanupDependencyEvent, cleanupDependencyEventLimit+1)
			},
		},
		{
			name: "latest sequence missing from retained history",
			mutate: func(r *CleanupDependencyRegistry) {
				r.nextEventSequence++
			},
		},
		{
			name: "sequence counter without retained history",
			mutate: func(r *CleanupDependencyRegistry) {
				r.events = nil
			},
		},
		{
			name: "premature sequence exhaustion",
			mutate: func(r *CleanupDependencyRegistry) {
				r.eventSequenceExhausted = true
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			registry := NewCleanupDependencyRegistry()
			token, err := registry.Register("event-validation")
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 3; i++ {
				if err := token.Transfer(fmt.Sprintf("event-validation:%d", i)); err != nil {
					t.Fatal(err)
				}
			}
			test.mutate(registry)
			if err := registry.Validate(); !errors.Is(err, ErrCleanupDependencyInvariant) {
				t.Fatalf("Validate error = %v, want ErrCleanupDependencyInvariant", err)
			}
		})
	}
}

func TestCleanupDependencyValidateAcceptsBoundedMonotonicEventWindow(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("event-window")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < cleanupDependencyEventLimit+32; i++ {
		if err := token.Transfer(fmt.Sprintf("event-window:%d", i)); err != nil {
			t.Fatalf("transfer %d: %v", i, err)
		}
	}
	if got := len(registry.Events()); got != cleanupDependencyEventLimit {
		t.Fatalf("retained event count = %d, want %d", got, cleanupDependencyEventLimit)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("Validate bounded event window: %v", err)
	}
}


// TestCleanupDependencyEventSequenceExhaustionDoesNotWrap verifies that the
// final legal sequence is retained and exhaustion becomes visible immediately.
func TestCleanupDependencyEventSequenceExhaustionDoesNotWrap(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("event-sequence-boundary")
	if err != nil {
		t.Fatal(err)
	}

	registry.mu.Lock()
	registry.nextEventSequence = ^uint64(0) - 1
	registry.events[len(registry.events)-1].Sequence = registry.nextEventSequence
	registry.recordEventLocked(CleanupDependencyEvent{
		TokenID: token.ID(),
		Action:  "boundary",
	})
	if !registry.eventSequenceExhausted {
		registry.mu.Unlock()
		t.Fatal("sequence exhaustion was not marked when MaxUint64 was emitted")
	}
	if registry.nextEventSequence != ^uint64(0) {
		registry.mu.Unlock()
		t.Fatalf("next event sequence = %d, want MaxUint64", registry.nextEventSequence)
	}
	before := append([]CleanupDependencyEvent(nil), registry.events...)
	registry.recordEventLocked(CleanupDependencyEvent{
		TokenID: token.ID(),
		Action:  "must-not-wrap",
	})
	after := append([]CleanupDependencyEvent(nil), registry.events...)
	registry.mu.Unlock()

	if len(after) != len(before) {
		t.Fatalf("event history length changed after exhaustion: before=%d after=%d", len(before), len(after))
	}
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("event history changed after exhaustion at index %d: before=%#v after=%#v", i, before[i], after[i])
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("Validate at MaxUint64 boundary: %v", err)
	}
}
