package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type explicitDisposeLeaseRaceState struct {
	entered chan struct{}
	resume chan struct{}
	calls int
	failFirst bool
}

type explicitDisposeLeaseRaceObject struct {
	state *explicitDisposeLeaseRaceState
}

func (o *explicitDisposeLeaseRaceObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &explicitDisposeLeaseRaceObject{state: o.state}, nil
}

func (o *explicitDisposeLeaseRaceObject) Close() error {
	o.state.calls++
	if o.state.calls == 1 {
		close(o.state.entered)
		<-o.state.resume
		if o.state.failFirst {
			return errors.New("transient explicit-disposal cleanup failure")
		}
	}
	return nil
}

func newExplicitDisposeLeaseRace(t *testing.T, failFirst bool) (*EvaluationContext, runtime.Variant, *classInstance, *classInstanceReferenceLease, *explicitDisposeLeaseRaceState) {
	t.Helper()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &explicitDisposeLeaseRaceState{
		entered: make(chan struct{}),
		resume: make(chan struct{}),
		failFirst: failFirst,
	}
	fields := NewEnvironment()
	if err := fields.Declare("resource", runtime.ObjectValue(&explicitDisposeLeaseRaceObject{state: state}), false); err != nil {
		t.Fatalf("declare owned field: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "ExplicitDisposeLeaseRaceProbe"}},
		fields: fields,
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs: make(map[string][]func()),
		listeners: make(map[string]map[uint64]EventHandler),
	}
	lease, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain class instance: %v", err)
	}
	return ctx, runtime.ObjectValue(instance), instance, lease.(*classInstanceReferenceLease), state
}

func TestExplicitReleaseObjectRacingFinalLeaseClose(t *testing.T) {
	ctx, value, instance, lease, state := newExplicitDisposeLeaseRace(t, false)
	releaseDone := make(chan error, 1)
	go func() {
		releaseDone <- ctx.ReleaseObject(value)
	}()
	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("explicit ReleaseObject did not enter owned-object cleanup")
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("final reference lease Close during explicit disposal: %v", err)
	}
	instance.referenceMu.Lock()
	references := instance.references
	referenceDisposing := instance.referenceDisposing
	instance.referenceMu.Unlock()
	if references != 0 || !referenceDisposing {
		t.Fatalf("reference state during explicit disposal: references=%d referenceDisposing=%v, want 0/true", references, referenceDisposing)
	}
	if instance.isDisposed() {
		t.Fatal("instance reported disposed before explicit cleanup completed")
	}

	close(state.resume)
	select {
	case err := <-releaseDone:
		if err != nil {
			t.Fatalf("explicit ReleaseObject: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("explicit ReleaseObject did not finish")
	}
	if !instance.isDisposed() || state.calls != 1 {
		t.Fatalf("final state: disposed=%v owned Close calls=%d, want true/1", instance.isDisposed(), state.calls)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent lease Close: %v", err)
	}
	if state.calls != 1 {
		t.Fatalf("idempotent lease Close repeated cleanup: %d calls, want 1", state.calls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

func TestExplicitReleaseObjectFailureDuringFinalLeaseCloseRemainsRetryable(t *testing.T) {
	ctx, value, instance, lease, state := newExplicitDisposeLeaseRace(t, true)
	releaseDone := make(chan error, 1)
	go func() {
		releaseDone <- ctx.ReleaseObject(value)
	}()
	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("explicit ReleaseObject did not enter owned-object cleanup")
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("final reference lease Close during explicit disposal: %v", err)
	}
	close(state.resume)
	select {
	case err := <-releaseDone:
		if err == nil {
			t.Fatal("explicit ReleaseObject succeeded despite injected cleanup failure")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("explicit ReleaseObject did not return after cleanup resumed")
	}

	instance.referenceMu.Lock()
	references := instance.references
	referenceDisposing := instance.referenceDisposing
	instance.referenceMu.Unlock()
	if references != 0 || !referenceDisposing {
		t.Fatalf("state after failed explicit disposal: references=%d referenceDisposing=%v, want 0/true", references, referenceDisposing)
	}
	if instance.isDisposed() || instance.fields == nil {
		t.Fatal("failed explicit disposal discarded its retry state")
	}
	if !lease.closed || lease.closing || !lease.decremented {
		t.Fatalf("lease state after concurrent decrement: closed=%v closing=%v decremented=%v, want true/false/true",
			lease.closed, lease.closing, lease.decremented)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("retry explicit ReleaseObject after cleanup failure: %v", err)
	}
	if !instance.isDisposed() || state.calls != 2 {
		t.Fatalf("retry result: disposed=%v owned Close calls=%d, want true/2", instance.isDisposed(), state.calls)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent lease Close after disposal retry: %v", err)
	}
	if state.calls != 2 {
		t.Fatalf("idempotent lease Close repeated cleanup: %d calls, want 2", state.calls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
