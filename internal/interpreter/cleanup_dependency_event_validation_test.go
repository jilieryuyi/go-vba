package interpreter

import (
	"errors"\n\t"fmt"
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
