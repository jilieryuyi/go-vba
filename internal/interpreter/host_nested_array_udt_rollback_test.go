package interpreter

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var (
	errNestedArrayUDTClonePartial = errors.New("nested Array/UDT clone failed after acquiring reference")
	errNestedArrayUDTReleaseOnce  = errors.New("nested Array/UDT rollback Release failed once")
)

type nestedArrayUDTState struct {
	cloneCalls        int
	cloneEvents       []string
	releaseEvents     []string
	failAt            int
	failRelease       string
	releaseFailed     bool
	failReleaseIDs    map[string]bool
	releaseFailedIDs  map[string]bool
}

type nestedArrayUDTObject struct {
	state  *nestedArrayUDTState
	id     string
	closed bool
}

func (o *nestedArrayUDTObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneCalls++
	o.state.cloneEvents = append(o.state.cloneEvents, o.id)
	clone := &nestedArrayUDTObject{state: o.state, id: o.id}
	if o.state.cloneCalls == o.state.failAt {
		return clone, errNestedArrayUDTClonePartial
	}
	return clone, nil
}

func (o *nestedArrayUDTObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.releaseEvents = append(o.state.releaseEvents, o.id)
	if o.state.failReleaseIDs[o.id] && !o.state.releaseFailedIDs[o.id] {
		o.state.releaseFailedIDs[o.id] = true
		return errNestedArrayUDTReleaseOnce
	}
	if o.id == o.state.failRelease && !o.state.releaseFailed {
		o.state.releaseFailed = true
		return errNestedArrayUDTReleaseOnce
	}
	o.closed = true
	return nil
}

// The outer array owns a UDT default and one materialized element. Each UDT
// contains a nested array whose default and element both hold Host references.
// A partial clone in the final leaf must unwind the complete object graph in
// reverse acquisition order and preserve only the transiently failed Release.
func TestHostNestedArrayUDTPartialCloneRollbackPreservesFailedLeaf(t *testing.T) {
	state := &nestedArrayUDTState{
		failAt:      6,
		failRelease: "B",
	}
	nestedDefault := runtime.ObjectValue(&nestedArrayUDTObject{state: state, id: "B"})
	nestedArray, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, nestedDefault)
	if err != nil {
		t.Fatalf("construct nested array: %v", err)
	}
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"A":      runtime.ObjectValue(&nestedArrayUDTObject{state: state, id: "A"}),
		"Nested": nestedArray,
	})
	outerArray, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 1}}, record)
	if err != nil {
		t.Fatalf("construct outer array: %v", err)
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	_, invokeErr := ctx.invokeHostMemberCall(nil, func() (runtime.Variant, error) {
		return outerArray, nil
	})
	if invokeErr == nil || !errors.Is(invokeErr, errNestedArrayUDTClonePartial) {
		t.Fatalf("Host invocation error = %v, want nested partial-clone failure", invokeErr)
	}
	if !errors.Is(invokeErr, errNestedArrayUDTReleaseOnce) {
		t.Fatalf("Host invocation error = %v, want rollback Release failure", invokeErr)
	}
	if got, want := fmt.Sprint(state.cloneEvents), "[A B B A B B]"; got != want {
		t.Fatalf("nested object clone order = %s, want %s", got, want)
	}
	if got, want := fmt.Sprint(state.releaseEvents), "[B B A B B A]"; got != want {
		t.Fatalf("rollback Release order = %s, want %s", got, want)
	}
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(ctx.pendingCloneCleanup))
	}

	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("context Close retry: %v", closeErr)
	}
	if len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup after retry = %d, want 0", len(ctx.pendingCloneCleanup))
	}
	if got, want := fmt.Sprint(state.releaseEvents), "[B B A B B A B]"; got != want {
		t.Fatalf("Release events after retry = %s, want %s", got, want)
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("second context Close: %v", closeErr)
	}
	if got, want := fmt.Sprint(state.releaseEvents), "[B B A B B A B]"; got != want {
		t.Fatalf("Release events after repeated Close = %s, want %s", got, want)
	}
}

// Multiple independent Release failures during a nested graph rollback must
// remain retryable; successful siblings must not be released a second time.
func TestHostNestedArrayUDTPartialCloneRollbackRetriesMultipleFailedLeaves(t *testing.T) {
	state := &nestedArrayUDTState{
		failAt:           6,
		failReleaseIDs:   map[string]bool{"A": true, "B": true},
		releaseFailedIDs: make(map[string]bool),
	}
	nestedDefault, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.ObjectValue(&nestedArrayUDTObject{state: state, id: "B"}),
	)
	if err != nil {
		t.Fatalf("construct nested array: %v", err)
	}
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"A":      runtime.ObjectValue(&nestedArrayUDTObject{state: state, id: "A"}),
		"Nested": nestedDefault,
	})
	outerArray, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 1, Upper: 1}},
		record,
	)
	if err != nil {
		t.Fatalf("construct outer array: %v", err)
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	_, invokeErr := ctx.invokeHostMemberCall(nil, func() (runtime.Variant, error) {
		return outerArray, nil
	})
	if !errors.Is(invokeErr, errNestedArrayUDTClonePartial) {
		t.Fatalf("Host invocation error = %v, want nested partial-clone failure", invokeErr)
	}
	if !errors.Is(invokeErr, errNestedArrayUDTReleaseOnce) {
		t.Fatalf("Host invocation error = %v, want joined rollback Release failures", invokeErr)
	}
	pendingCloneReferences := 0
	for _, entry := range ctx.pendingCloneCleanup {
		if entry.cleanup == nil {
			continue
		}
		pending, _, complete := entry.cleanup.Status()
		if !complete {
			pendingCloneReferences += pending
		}
	}
	if len(ctx.pendingCloneCleanup) != 1 || pendingCloneReferences != 2 {
		t.Fatalf("pending clone cleanup = %d handle(s), %d failed leaf reference(s); want one transaction handle containing both failed leaves", len(ctx.pendingCloneCleanup), pendingCloneReferences)
	}
	if got, want := fmt.Sprint(state.releaseEvents), "[B B A B B A]"; got != want {
		t.Fatalf("initial rollback Release order = %s, want %s", got, want)
	}
	if len(state.releaseFailedIDs) != 2 || !state.releaseFailedIDs["A"] || !state.releaseFailedIDs["B"] {
		t.Fatalf("independently failed rollback leaves = %v, want exactly A and B", state.releaseFailedIDs)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup after retry = %d, want 0", len(ctx.pendingCloneCleanup))
	}
	if got, want := fmt.Sprint(state.releaseEvents), "[B B A B B A B A]"; got != want {
		t.Fatalf("Release events after retry = %s, want %s", got, want)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if got, want := fmt.Sprint(state.releaseEvents), "[B B A B B A B A]"; got != want {
		t.Fatalf("Release events after repeated Close = %s, want %s", got, want)
	}
}
