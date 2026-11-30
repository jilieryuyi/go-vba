package runtime

import (
	"errors"
	"testing"
)

func TestErrorCatalogIncludesArgumentAndObjectErrors(t *testing.T) {
	cases := map[int]string{
		424: "ObjectRequired",
		448: "NamedArgumentNotFound",
		438: "ObjectDoesNotSupportMember",
		449: "ArgumentNotOptional",
		450: "WrongNumberOfArguments",
	}
	for number, name := range cases {
		definition, ok := ErrorDefinitionFor(number)
		if !ok || definition.Name != name {
			t.Fatalf("ErrorDefinitionFor(%d) = %#v, %v; want %q", number, definition, ok, name)
		}
	}
}

func TestMapErrorClassifiesArgumentAndObjectCauses(t *testing.T) {
	cases := []struct {
		cause  error
		number int
	}{
		{ErrObjectRequired, ErrNumberObjectRequired},
		{ErrNamedArgumentNotFound, ErrNumberNamedArgumentNotFound},
		{ErrObjectDoesNotSupportMember, ErrNumberObjectDoesNotSupport},
		{ErrArgumentNotOptional, ErrNumberArgumentNotOptional},
		{ErrWrongNumberOfArguments, ErrNumberWrongNumberOfArguments},
	}
	for _, tc := range cases {
		mapped := MapError(tc.cause)
		if mapped.Number != tc.number {
			t.Errorf("MapError(%v).Number = %d, want %d", tc.cause, mapped.Number, tc.number)
		}
	}
}

func TestMapErrorHostNumberOverridesNestedRuntimeError(t *testing.T) {
	cause := &RuntimeError{Number: ErrNumberTypeMismatch, Description: "inner mismatch", Cause: ErrTypeMismatch}
	err := NewHostError(ErrNumberObjectRequired, "host requires object", "Document.Range", "host.chm", 17, cause)
	mapped := MapError(err)
	if mapped.Number != ErrNumberObjectRequired || mapped.Description != "host requires object" {
		t.Fatalf("host metadata did not override nested runtime error: %#v", mapped)
	}
	if mapped.Source != "Document.Range" || mapped.HelpFile != "host.chm" || mapped.HelpContext != 17 {
		t.Fatalf("host help/source metadata lost: %#v", mapped)
	}
	if !errors.Is(mapped, ErrTypeMismatch) {
		t.Fatal("nested cause chain was not preserved")
	}
}

func TestMapErrorHostWithoutNumberInheritsNestedRuntimeError(t *testing.T) {
	cause := &RuntimeError{Number: ErrNumberSubscriptOutOfRange, Description: "index outside bounds", Source: "Module.Read", Cause: errors.New("bounds")}
	err := NewHostError(0, "", "Host.Collection", "collection.chm", 9, cause)
	mapped := MapError(err)
	if mapped.Number != ErrNumberSubscriptOutOfRange || mapped.Description != "index outside bounds" {
		t.Fatalf("nested runtime classification was not retained: %#v", mapped)
	}
	if mapped.Source != "Host.Collection" || mapped.HelpFile != "collection.chm" || mapped.HelpContext != 9 {
		t.Fatalf("host context was not merged: %#v", mapped)
	}
}

func TestMapErrorCopiesCallStack(t *testing.T) {
	original := &RuntimeError{Number: 5, Description: "failure", CallStack: []ErrorFrame{{Procedure: "Run"}}}
	mapped := MapError(original)
	mapped.CallStack[0].Procedure = "Changed"
	if original.CallStack[0].Procedure != "Run" {
		t.Fatal("MapError must not share mutable call stack storage")
	}
}

func TestMapErrorClassifiesArrayAccessFailures(t *testing.T) {
	cases := []struct {
		name  string
		cause error
	}{
		{"unallocated", ErrArrayNotAllocated},
		{"subscript", ErrArraySubscriptOutOfRange},
		{"dimension count", ErrArrayDimensionMismatch},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mapped := MapError(tc.cause)
			if mapped.Number != ErrNumberSubscriptOutOfRange {
				t.Fatalf("MapError(%v).Number = %d, want %d", tc.cause, mapped.Number, ErrNumberSubscriptOutOfRange)
			}
			if !errors.Is(mapped, tc.cause) {
				t.Fatalf("mapped error lost cause %v", tc.cause)
			}
		})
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
