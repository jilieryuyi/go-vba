package runtime

import (
	"errors"
	"testing"
)

func TestMapErrorClassifiesUnallocatedArray(t *testing.T) {
	mapped := MapError(ErrArrayNotAllocated)
	if mapped.Number != ErrNumberSubscriptOutOfRange {
		t.Fatalf("array allocation error number = %d", mapped.Number)
	}
	if !errors.Is(mapped, ErrArrayNotAllocated) {
		t.Fatal("array allocation cause was lost")
	}
}

func TestMapErrorClassifiesArraySubscript(t *testing.T) {
	mapped := MapError(ErrArraySubscriptOutOfRange)
	if mapped.Number != ErrNumberSubscriptOutOfRange {
		t.Fatalf("array subscript error number = %d", mapped.Number)
	}
}

func TestMapErrorClassifiesArrayDimensionMismatch(t *testing.T) {
	mapped := MapError(ErrArrayDimensionMismatch)
	if mapped.Number != ErrNumberSubscriptOutOfRange {
		t.Fatalf("array dimension error number = %d", mapped.Number)
	}
}

func TestInvalidReDimPreserveHasDistinctCause(t *testing.T) {
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}, {Lower: 0, Upper: 1}}, Empty())
	if err != nil {
		t.Fatal(err)
	}
	_, err = array.ReDim([]ArrayBound{{Lower: 0, Upper: 2}, {Lower: 0, Upper: 1}}, true)
	if !errors.Is(err, ErrInvalidArrayPreserve) {
		t.Fatalf("ReDim Preserve error = %v, want ErrInvalidArrayPreserve", err)
	}
	if got := MapError(err).Number; got != ErrNumberApplicationDefined {
		t.Fatalf("invalid Preserve maps to %d, want application-defined 5", got)
	}
}
