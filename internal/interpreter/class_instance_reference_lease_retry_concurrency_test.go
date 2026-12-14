package interpreter

import (
	"errors"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type retryableLeaseReleaseState struct {
	closeCalls int
	failures int
}

type retryableLeaseReleaseObject struct {
	state *retryableLeaseReleaseState
}

func (o *retryableLeaseReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &retryableLeaseReleaseObject{state: o.state}, nil
}

func (o *retryableLeaseReleaseObject) Close() error {
	o.state.closeCalls++
	if o.state.failures > 0 {
		o.state.failures--
		return errors.New("transient class field release failure")
	}
	return nil
}

func TestClassInstanceReferenceLeaseRetryDoesNotDecrementTwice(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &retryableLeaseReleaseState{failures: 1}
	fields := NewEnvironment()
	if err := fields.Declare("resource", runtime.ObjectValue(&retryableLeaseReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare field resource: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "LeaseCleanupRetryProbe"}},
		fields: fields,
	}
	leaseRef, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain object reference: %v", err)
	}
	lease, ok := leaseRef.(*classInstanceReferenceLease)
	if !ok {
		t.Fatalf("RetainObjectReference returned %T, want *classInstanceReferenceLease", leaseRef)
	}

	firstErr := lease.Close()
	if firstErr == nil {
		t.Fatal("first lease Close succeeded despite injected field cleanup failure")
	}
	instance.referenceMu.Lock()
	referencesAfterFailure := instance.references
	referenceDisposingAfterFailure := instance.referenceDisposing
	instance.referenceMu.Unlock()
	if referencesAfterFailure != 0 || !referenceDisposingAfterFailure {
		t.Fatalf("after failed disposal: references=%d referenceDisposing=%v, want 0/true",
			referencesAfterFailure, referenceDisposingAfterFailure)
	}
	if lease.closed || lease.closing || !lease.decremented {
		t.Fatalf("failed lease state: closed=%v closing=%v decremented=%v, want false/false/true",
			lease.closed, lease.closing, lease.decremented)
	}
	if state.closeCalls != 1 {
		t.Fatalf("field Close calls after first attempt = %d, want 1", state.closeCalls)
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("retry lease Close: %v", err)
	}
	instance.referenceMu.Lock()
	finalReferences := instance.references
	instance.referenceMu.Unlock()
	if finalReferences != 0 {
		t.Fatalf("reference count after retry = %d, want 0 (no second decrement)", finalReferences)
	}
	if !lease.closed || lease.closing || !instance.isDisposed() {
		t.Fatalf("final state: lease closed=%v closing=%v instance disposed=%v, want true/false/true",
			lease.closed, lease.closing, instance.isDisposed())
	}
	if state.closeCalls != 2 {
		t.Fatalf("field Close calls after retry = %d, want 2", state.closeCalls)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent final lease Close: %v", err)
	}
	if state.closeCalls != 2 {
		t.Fatalf("idempotent Close repeated field cleanup: calls=%d, want 2", state.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

func TestClassInstanceDistinctReferenceLeasesReleaseConcurrently(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &retryableLeaseReleaseState{}
	fields := NewEnvironment()
	if err := fields.Declare("resource", runtime.ObjectValue(&retryableLeaseReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare field resource: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentDistinctLeaseProbe"}},
		fields: fields,
	}
	first, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain first reference: %v", err)
	}
	second, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain second reference: %v", err)
	}

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, lease := range []runtime.ObjectReferenceLease{first, second} {
		wg.Add(1)
		go func(lease runtime.ObjectReferenceLease) {
			defer wg.Done()
			<-start
			errs <- lease.Close()
		}(lease)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent lease Close: %v", err)
		}
	}

	instance.referenceMu.Lock()
	finalReferences := instance.references
	instance.referenceMu.Unlock()
	if finalReferences != 0 {
		t.Fatalf("reference count after both lease closes = %d, want 0", finalReferences)
	}
	if !instance.isDisposed() {
		t.Fatal("last concurrent lease did not dispose the instance")
	}
	if state.closeCalls != 1 {
		t.Fatalf("owned field Close calls = %d, want exactly 1", state.closeCalls)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("first lease idempotent Close: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("second lease idempotent Close: %v", err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("idempotent lease Close repeated cleanup: calls=%d, want 1", state.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
