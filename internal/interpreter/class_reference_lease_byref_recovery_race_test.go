package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type blockingLeaseRecoveryReference struct {
	entered chan struct{}
	resume  chan struct{}
	value   runtime.Variant
}

func (r *blockingLeaseRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingLeaseRecoveryReference) Write(value runtime.Variant) error {
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

func TestFinalReferenceLeaseRemainsRetryableWhileByRefRecoveryIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	reference := &blockingLeaseRecoveryReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(99),
	}
	fields := NewEnvironment()
	if err := fields.Declare("sentinel", runtime.Long(42), false); err != nil {
		t.Fatalf("declare field: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class:   &classDefinition{module: &ast.Module{Name: "LeaseRecoveryRaceProbe"}},
		fields:  fields,
		pendingByRefRecovery: []*hostByRefRecovery{{
			id:             1,
			argumentIndex:  0,
			reference:      reference,
			original:       runtime.Long(11),
			status:         HostByRefCompensationFailed,
			lastError:      "initial restore failed",
			failureKind:    HostByRefCompensationFailureWriteError,
		}},
		nextByRefRecoveryID: 1,
	}
	leaseRef, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain class instance: %v", err)
	}
	lease := leaseRef.(*classInstanceReferenceLease)

	retryDone := make(chan error, 1)
	go func() {
		retryDone <- instance.RetryHostByRefCompensationTask(1)
	}()
	select {
	case <-reference.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("ByRef recovery did not enter the blocking Host callback")
	}

	firstCloseErr := lease.Close()
	if !errors.Is(firstCloseErr, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("final lease Close during active recovery = %v, want ErrClassInstanceByRefRecoveryInProgress", firstCloseErr)
	}
	instance.referenceMu.Lock()
	references := instance.references
	referenceDisposing := instance.referenceDisposing
	instance.referenceMu.Unlock()
	if references != 0 || !referenceDisposing {
		t.Fatalf("reference state after blocked lease Close: references=%d referenceDisposing=%v, want 0/true", references, referenceDisposing)
	}
	if lease.closed || lease.closing || !lease.decremented {
		t.Fatalf("lease after blocked disposal: closed=%v closing=%v decremented=%v, want false/false/true", lease.closed, lease.closing, lease.decremented)
	}
	if instance.isDisposed() || instance.fields == nil {
		t.Fatal("lease Close crossed the active recovery barrier")
	}

	close(reference.resume)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("finish ByRef recovery: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ByRef recovery did not finish after Host callback resumed")
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("Host value after recovery = %d, want 11", got)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery count = %d, want 0", got)
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("retry final lease Close after recovery: %v", err)
	}
	if !lease.closed || lease.closing || !instance.isDisposed() || instance.fields != nil {
		t.Fatalf("final state: lease closed=%v closing=%v disposed=%v fieldsNil=%v, want true/false/true/true",
			lease.closed, lease.closing, instance.isDisposed(), instance.fields == nil)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent lease Close: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
