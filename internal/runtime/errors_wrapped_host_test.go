package runtime

import (
	"errors"
	"fmt"
	"testing"
)

func TestMapErrorPreservesWrappersOutsideHostError(t *testing.T) {
	outerCause := errors.New("outer adapter sentinel")
	hostCause := errors.New("host transport failure")
	host := NewHostError(91, "host object failure", "Office.Range", "", 0, hostCause)
	wrapped := fmt.Errorf("dispatch boundary: %w", host)
	wrapped = fmt.Errorf("request boundary: %w", errors.Join(outerCause, wrapped))

	mapped := MapError(wrapped)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 || mapped.Description != "host object failure" {
		t.Fatalf("mapped host metadata = %#v", mapped)
	}
	for _, cause := range []error{outerCause, hostCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain does not preserve %v", cause)
		}
	}
	var gotHost *HostError
	if !errors.As(mapped, &gotHost) {
		t.Fatal("mapped wrapped error chain does not expose the original HostError")
	}
	if gotHost.Description != "host object failure" || gotHost.Source != "Office.Range" {
		t.Errorf("errors.As HostError = %#v, want original host metadata", gotHost)
	}
}

func TestMapErrorPreservesOuterWrapperAroundHostWithoutCause(t *testing.T) {
	sentinel := errors.New("adapter sentinel")
	host := NewHostError(0, "adapter supplied description", "Office.Workbook", "", 0, nil)
	mapped := MapError(fmt.Errorf("adapter context: %w", errors.Join(sentinel, host)))
	if mapped == nil || mapped.Description != "adapter supplied description" {
		t.Fatalf("mapped error = %#v", mapped)
	}
	if !errors.Is(mapped, sentinel) {
		t.Fatal("outer adapter sentinel was lost from the mapped cause chain")
	}
}


func TestMapErrorPreservesDirectHostErrorTypeAndCause(t *testing.T) {
	providerSentinel := errors.New("provider diagnostic")
	host := &HostError{
		Number: 438,
		Description: "host member failure",
		Source: "Office.Range.Value",
		HelpFile: "office-help.chm",
		HelpContext: 4380,
		Cause: providerSentinel,
	}
	mapped := MapError(host)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	var gotHost *HostError
	if !errors.As(mapped, &gotHost) {
		t.Fatalf("mapped error chain does not expose original *HostError: %T %v", mapped, mapped)
	}
	if gotHost != host {
		t.Fatalf("errors.As returned HostError %p, want original %p", gotHost, host)
	}
	if !errors.Is(mapped, providerSentinel) {
		t.Fatal("mapped error chain does not preserve provider cause")
	}
	if mapped.Number != host.Number || mapped.Description != host.Description ||
		mapped.Source != host.Source || mapped.HelpFile != host.HelpFile || mapped.HelpContext != host.HelpContext {
		t.Fatalf("mapped VBA metadata = %#v, want HostError metadata", mapped)
	}
}


func TestMapErrorPreservesNestedHostErrorMetadataAndCauseChain(t *testing.T) {
	providerSentinel := errors.New("inner provider sentinel")
	inner := &HostError{
		Number: 438,
		Description: "inner dispatch failure",
		Source: "Office.Range.Value",
		HelpFile: "inner.chm",
		HelpContext: 4380,
		Cause: providerSentinel,
	}
	outer := &HostError{
		Number: 91,
		Description: "outer object failure",
		Source: "Office.Workbook",
		HelpFile: "outer.chm",
		HelpContext: 9100,
		Cause: fmt.Errorf("adapter invocation: %w", inner),
	}

	mapped := MapError(outer)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 || mapped.Description != "outer object failure" ||
		mapped.Source != "Office.Workbook" || mapped.HelpFile != "outer.chm" ||
		mapped.HelpContext != 9100 {
		t.Fatalf("outer HostError metadata was not given precedence: %#v", mapped)
	}
	var gotOuter *HostError
	if !errors.As(mapped, &gotOuter) || gotOuter != outer {
		t.Fatalf("outer HostError not discoverable: got %#v", gotOuter)
	}
	var gotInner *HostError
	if !errors.As(errors.Unwrap(gotOuter), &gotInner) || gotInner != inner {
		t.Fatalf("inner HostError not discoverable through outer cause: got %#v", gotInner)
	}
	if !errors.Is(mapped, providerSentinel) {
		t.Fatal("nested provider sentinel was lost")
	}
}

func TestMapErrorPreservesEveryHostErrorInJoinedCauses(t *testing.T) {
	firstCause := errors.New("first provider sentinel")
	secondCause := errors.New("second provider sentinel")
	first := &HostError{Number: 438, Description: "first host failure", Source: "Office.Range", Cause: firstCause}
	second := &HostError{Number: 91, Description: "second host failure", Source: "Office.Workbook", Cause: secondCause}

	mapped := MapError(errors.Join(first, second))
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != first.Number || mapped.Description != first.Description || mapped.Source != first.Source {
		t.Fatalf("first HostError should supply primary VBA metadata: %#v", mapped)
	}
	var gotFirst *HostError
	if !errors.As(mapped, &gotFirst) || gotFirst != first {
		t.Fatalf("first HostError not discoverable: %#v", gotFirst)
	}
	var gotSecond *HostError
	if !errors.As(errors.Unwrap(gotFirst), &gotSecond) {
		// errors.Join is a multi-error node; inspect the mapped error's full
		// chain directly so the second sibling remains discoverable as well.
		if !errors.As(mapped, &gotSecond) || gotSecond == first {
			t.Fatalf("second HostError not discoverable: %#v", gotSecond)
		}
	}
	if gotSecond != second {
		t.Fatalf("second HostError = %#v, want original %#v", gotSecond, second)
	}
	for _, sentinel := range []error{firstCause, secondCause} {
		if !errors.Is(mapped, sentinel) {
			t.Errorf("joined provider sentinel %v was lost", sentinel)
		}
	}
}
