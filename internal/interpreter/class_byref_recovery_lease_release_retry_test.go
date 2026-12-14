package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type releaseRetryRecoveryReference struct {
	value runtime.Variant
	acquireCalls int
	writeCalls int
	releaseCalls int
	releaseFailure error
}

func (r *releaseRetryRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *releaseRetryRecoveryReference) Write(value runtime.Variant) error {
	r.writeCalls++
	r.value = value.Clone()
	return nil
}

func (r *releaseRetryRecoveryReference) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquireCalls++
	return func() error {
		r.releaseCalls++
		if r.releaseFailure != nil {
			err := r.releaseFailure
			r.releaseFailure = nil
			return err
		}
		return nil
	}, nil
}

func TestByRefRecoveryReleaseFailureRetriesLeaseWithoutRepeatingRestore(t *testing.T) {
	releaseFailure := errors.New("temporary recovery lease release failure")
	reference := &releaseRetryRecoveryReference{
		value: runtime.Long(99),
		releaseFailure: releaseFailure,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryLeaseReleaseRetry"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(17),
			status: HostByRefCompensationFailed,
			failureKind: HostByRefCompensationFailureWriteError,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if !errors.Is(err, releaseFailure) {
		t.Fatalf("first recovery error = %v, want lease release failure", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 {
		t.Fatalf("retained tasks = %d, want 1", len(tasks))
	}
	if tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailureReleaseError ||
		!tasks[0].RestoreCompleted || !tasks[0].RecoveryLeaseHeld {
		t.Fatalf("task after release failure = %+v", tasks[0])
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 1 {
		t.Fatalf("first pass acquire/write/release = %d/%d/%d, want 1/1/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after first pass = %d, want 17", got)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry lease release: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after release retry = %d, want 0", got)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 2 {
		t.Fatalf("after retry acquire/write/release = %d/%d/%d, want 1/1/2",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
}


type blockingSerializedByRefRecoveryReference struct {
	entered chan struct{}
	resume chan struct{}
	writes int
	value runtime.Variant
}

func (r *blockingSerializedByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingSerializedByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	select {
	case r.entered <- struct{}{}:
	default:
	}
	<-r.resume
	return nil
}

func TestByRefRecoverySerializesRetryAndBlocksDisposeUntilCallbackReturns(t *testing.T) {
	reference := &blockingSerializedByRefRecoveryReference{
		entered: make(chan struct{}, 1),
		resume: make(chan struct{}),
		value: runtime.Long(99),
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryRetryDisposeSerialization"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(17),
			status: HostByRefCompensationFailed,
			failureKind: HostByRefCompensationFailureWriteError,
		}},
		nextByRefRecoveryID: 1,
	}

	firstResult := make(chan error, 1)
	go func() {
		firstResult <- instance.RetryHostByRefCompensationTask(1)
	}()

	select {
	case <-reference.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first recovery did not enter Host Write callback")
	}

	if err := instance.RetryHostByRefCompensationTask(1); !errors.Is(err, errHostByRefRecoveryInProgress) {
		t.Fatalf("overlapping recovery = %v, want recovery-in-progress sentinel", err)
	}
	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("Dispose during Host recovery callback = %v, want recovery-in-progress sentinel", err)
	}
	if instance.disposed {
		t.Fatal("Dispose marked instance disposed while recovery callback was still running")
	}
	if reference.writes != 1 {
		t.Fatalf("Host writes while first callback blocked = %d, want exactly 1", reference.writes)
	}

	close(reference.resume)
	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatalf("first recovery result: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first recovery did not finish after Host callback was released")
	}

	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery tasks after callback = %d, want 0", got)
	}
	if reference.writes != 1 {
		t.Fatalf("Host writes after recovery completion = %d, want 1", reference.writes)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("Dispose after recovery callback completion: %v", err)
	}
	if !instance.disposed {
		t.Fatal("instance was not disposed after recovery completed")
	}
}


type transientPanicByRefRecoveryReference struct {
	value runtime.Variant
	writes int
	panicked bool
}

func (r *transientPanicByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *transientPanicByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if !r.panicked {
		r.panicked = true
		panic("transient Host restore panic")
	}
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryPanicRetainsTaskClearsGateAndKeepsDisposeBlocked(t *testing.T) {
	reference := &transientPanicByRefRecoveryReference{value: runtime.Long(99)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPanicRetry"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 3,
			reference: reference,
			original: runtime.Long(23),
			status: HostByRefCompensationFailed,
			failureKind: HostByRefCompensationFailureWriteError,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if err == nil {
		t.Fatal("recovery after Host panic returned nil")
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 {
		t.Fatalf("tasks after callback panic = %d, want 1", len(tasks))
	}
	if tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic ||
		tasks[0].RestoreCompleted {
		t.Fatalf("task after callback panic = %+v, want retained failed panic task", tasks[0])
	}
	if reference.writes != 1 {
		t.Fatalf("Host writes after panic = %d, want 1", reference.writes)
	}
	if disposeErr := instance.dispose(); !errors.Is(disposeErr, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("Dispose with panic-retained recovery task = %v, want recovery-pending sentinel", disposeErr)
	}
	if instance.disposed {
		t.Fatal("Dispose marked instance disposed while panic-retained recovery task remained")
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry after recovered Host panic: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after successful retry = %d, want 0", got)
	}
	if reference.writes != 2 {
		t.Fatalf("Host writes after successful retry = %d, want 2", reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 23 {
		t.Fatalf("Host value after successful retry = %d, want 23", got)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("Dispose after panic task recovered: %v", err)
	}
	if !instance.disposed {
		t.Fatal("instance was not disposed after panic task recovered")
	}
}
