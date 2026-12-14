package runtime

import (
	"errors"
	"fmt"
	"testing"
)

type sliceBackedError []string

func (e sliceBackedError) Error() string { return fmt.Sprint([]string(e)) }

func TestMapErrorWrappedHostWithNonComparableOuterError(t *testing.T) {
	outer := sliceBackedError{"adapter", "failure"}
	host := NewHostError(91, "object not set", "Office.Range", "", 0, errors.New("host cause"))
	err := errors.Join(outer, fmt.Errorf("host boundary: %w", host))

	mapped := MapError(err)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 {
		t.Fatalf("mapped number = %d, want 91", mapped.Number)
	}
	if !errors.Is(mapped, host.(*HostError).Cause) {
		t.Fatal("host cause was lost")
	}
	// A slice-backed value is not comparable, so errors.Is can never match it.
	// Verify discoverability by type instead: errors.As walks the same chain.
	var gotOuter sliceBackedError
	if !errors.As(mapped, &gotOuter) {
		t.Fatal("non-comparable outer error was lost")
	}
}


func TestMapErrorWrappedHostWithoutCauseAndNonComparableOuterError(t *testing.T) {
	outer := sliceBackedError{"adapter", "context"}
	host := NewHostError(70001, "host-defined failure", "Office.Adapter", "", 0, nil)
	err := errors.Join(outer, fmt.Errorf("operation context: %w", host))

	mapped := MapError(err)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 70001 || mapped.Description != "host-defined failure" {
		t.Fatalf("mapped host metadata = %#v", mapped)
	}
	if !errors.As(mapped, new(sliceBackedError)) {
		t.Fatal("non-comparable outer wrapper was lost")
	}
	if !errors.Is(mapped, host.(*HostError)) {
		t.Fatal("wrapped HostError was lost")
	}
}
