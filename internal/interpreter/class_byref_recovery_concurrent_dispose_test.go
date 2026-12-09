package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type blockingByRefRecoveryReference struct {
	entered chan struct{}
	proceed chan struct{}
	value   runtime.Variant
}

func (r *blockingByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingByRefRecoveryReference) Write(value runtime.Variant) error {
	select {
	case r.entered <- struct{}{}:
	default:
	}
	<-r.proceed
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryRejectsConcurrentRetryAndDisposal(t *testing.T) {
	reference := &blockingByRefRecoveryReference{
		entered: make(chan struct{}, 1),
		proceed: make(chan struct{}),
		value:   runtime.Long(99),
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentByRefRecovery"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id:            1,
			argumentIndex: 0,
			reference:     reference,
			original:      runtime.Long(17),
			status:        HostByRefCompensationPending,
			failureKind:  HostByRefCompensationFailureWriteError,
		}},
		nextByRefRecoveryID: 1,
	}

	retryDone := make(chan error, 1)
	go func() {
		retryDone <- instance.RetryHostByRefCompensationTask(1)
	}()
	select {
	case <-reference.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Host ByRef restore callback")
	}

	if err := instance.RetryHostByRefCompensationTask(1); !errors.Is(err, errHostByRefRecoveryInProgress) {
		t.Fatalf("concurrent retry error = %v, want recovery-in-progress sentinel", err)
	}
	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("dispose during recovery error = %v, want recovery-in-progress sentinel", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("pending tasks during active callback = %d, want 1", got)
	}

	close(reference.proceed)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("active recovery: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for active recovery to finish")
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after recovery = %d, want 0", got)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after recovery = %d, want 17", got)
	}
}

type blockingLeasedRecoveryReference struct {
	entered  chan struct{}
	resume   chan struct{}
	value    runtime.Variant
	writes   int
	acquires int
	releases int
}

func (r *blockingLeasedRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingLeasedRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

func (r *blockingLeasedRecoveryReference) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquires++
	released := false
	return func() error {
		if released {
			return errors.New("recovery lease released more than once")
		}
		released = true
		r.releases++
		return nil
	}, nil
}

func TestByRefRecoverySerializesConcurrentBatchRetriesAndLeaseRelease(t *testing.T) {
	reference := &blockingLeasedRecoveryReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(99),
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentBatchRecoveryLease"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id:            1,
			argumentIndex: 0,
			reference:     reference,
			original:      runtime.Long(17),
			status:        HostByRefCompensationPending,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- instance.RetryHostByRefCompensation() }()
	select {
	case <-reference.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first batch retry did not enter Host restore callback")
	}

	if err := instance.RetryHostByRefCompensation(); !errors.Is(err, errHostByRefRecoveryInProgress) {
		t.Fatalf("overlapping batch retry error = %v, want recovery-in-progress sentinel", err)
	}
	if err := instance.RetryHostByRefCompensationTask(1); !errors.Is(err, errHostByRefRecoveryInProgress) {
		t.Fatalf("targeted retry overlapping batch error = %v, want recovery-in-progress sentinel", err)
	}
	stats := instance.HostByRefCompensationQueueStats()
	if stats.Total != 1 || stats.Retrying != 1 || stats.RecoveryLeaseHeld != 1 {
		t.Fatalf("queue stats during blocked retry = %+v, want one retrying task holding its active recovery lease", stats)
	}
	if reference.writes != 1 || reference.acquires != 1 || reference.releases != 0 {
		t.Fatalf("callbacks while first retry is blocked: writes=%d acquire=%d release=%d, want 1/1/0",
			reference.writes, reference.acquires, reference.releases)
	}

	close(reference.resume)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first batch retry: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first batch retry did not finish")
	}
	if reference.writes != 1 || reference.acquires != 1 || reference.releases != 1 {
		t.Fatalf("final callbacks: writes=%d acquire=%d release=%d, want exactly 1/1/1",
			reference.writes, reference.acquires, reference.releases)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after serialized retry = %d, want 17", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending recovery tasks after serialized retry = %d, want 0", pending)
	}
}
