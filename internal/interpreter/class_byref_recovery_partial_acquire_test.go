package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type partialAcquireRecoveryReference struct {
	value             runtime.Variant
	acquireCalls      int
	writeCalls        int
	releaseCalls      int
	acquireFailure    error
	releaseFailures   int
	releasePanics     int
	acquirePanics     int
	panicCleanupCalls int
}

func (r *partialAcquireRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *partialAcquireRecoveryReference) Write(value runtime.Variant) error {
	r.writeCalls++
	r.value = value.Clone()
	return nil
}

func (r *partialAcquireRecoveryReference) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquireCalls++
	if r.acquirePanics > 0 {
		r.acquirePanics--
		// The adapter must clean up resources that have not been transferred
		// through a returned release callback before propagating a panic.
		r.panicCleanupCalls++
		panic("acquire callback panic")
	}
	if r.acquireFailure == nil {
		return func() error {
			r.releaseCalls++
			if r.releasePanics > 0 {
				r.releasePanics--
				panic("recovery lease release panic")
			}
			return nil
		}, nil
	}
	err := r.acquireFailure
	r.acquireFailure = nil
	return func() error {
		r.releaseCalls++
		if r.releasePanics > 0 {
			r.releasePanics--
			panic("partial recovery lease release panic")
		}
		if r.releaseFailures > 0 {
			r.releaseFailures--
			return errors.New("partial lease release failed")
		}
		return nil
	}, err
}

func TestByRefRecoveryAcquirePanicRequiresAdapterSelfCleanup(t *testing.T) {
	reference := &partialAcquireRecoveryReference{
		value: runtime.Long(88),
		acquirePanics: 1,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryLeaseAcquirePanic"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(23),
			status: HostByRefCompensationPending,
			failureKind: HostByRefCompensationFailureWriteError,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if err == nil || !strings.Contains(err.Error(), "acquisition panicked") {
		t.Fatalf("first retry error = %v, want recovered acquisition panic", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].FailureKind != HostByRefCompensationFailureAcquireError ||
		tasks[0].RecoveryLeaseHeld || tasks[0].RestoreCompleted {
		t.Fatalf("task after acquisition panic = %+v, want failed acquire without transferred lease", tasks)
	}
	if reference.acquireCalls != 1 || reference.panicCleanupCalls != 1 ||
		reference.writeCalls != 0 || reference.releaseCalls != 0 {
		t.Fatalf("after panic counts acquire/adapter-cleanup/write/release = %d/%d/%d/%d, want 1/1/0/0",
			reference.acquireCalls, reference.panicCleanupCalls, reference.writeCalls, reference.releaseCalls)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry after adapter panic cleanup: %v", err)
	}
	if reference.acquireCalls != 2 || reference.panicCleanupCalls != 1 ||
		reference.writeCalls != 1 || reference.releaseCalls != 1 {
		t.Fatalf("final counts acquire/adapter-cleanup/write/release = %d/%d/%d/%d, want 2/1/1/1",
			reference.acquireCalls, reference.panicCleanupCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 23 {
		t.Fatalf("Host value after recovery = %d, want 23", got)
	}
}

func TestByRefRecoveryRetainsCleanupFromPartialLeaseAcquisition(t *testing.T) {
	acquireFailure := errors.New("lease acquired partially before adapter error")
	reference := &partialAcquireRecoveryReference{
		value: runtime.Long(99),
		acquireFailure: acquireFailure,
		releaseFailures: 1,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "PartialRecoveryLeaseAcquire"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(17),
			status: HostByRefCompensationPending,
			failureKind: HostByRefCompensationFailureWriteError,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if !errors.Is(err, acquireFailure) {
		t.Fatalf("first recovery error = %v, want partial acquire error", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailureAcquireError ||
		!tasks[0].RecoveryLeaseHeld || tasks[0].RestoreCompleted {
		t.Fatalf("task after partial acquire = %+v, want retained cleanup callback and failed acquisition state", tasks)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 0 || reference.releaseCalls != 0 {
		t.Fatalf("after partial acquire counts = %d/%d/%d, want 1/0/0",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err == nil {
		t.Fatal("second retry error = nil, want partial lease release failure")
	}
	tasks = instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].RestoreCompleted || !tasks[0].RecoveryLeaseHeld {
		t.Fatalf("task after failed partial release = %+v, want retained cleanup-only lease", tasks)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 0 || reference.releaseCalls != 1 {
		t.Fatalf("after failed partial release counts = %d/%d/%d, want 1/0/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry after partial lease cleanup: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after recovery = %d, want 0", got)
	}
	if reference.acquireCalls != 2 || reference.writeCalls != 1 || reference.releaseCalls != 3 {
		t.Fatalf("final acquire/write/release counts = %d/%d/%d, want 2/1/3",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after recovery = %d, want 17", got)
	}
}

func TestByRefRecoveryReleasePanicRetainsCompletedRestoreAndRetriesRelease(t *testing.T) {
	reference := &partialAcquireRecoveryReference{
		value: runtime.Long(88),
		releasePanics: 1,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryLeaseReleasePanic"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(23),
			status: HostByRefCompensationPending,
			failureKind: HostByRefCompensationFailureWriteError,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if err == nil || !strings.Contains(err.Error(), "release panicked") {
		t.Fatalf("first retry error = %v, want recovered release panic", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].FailureKind != HostByRefCompensationFailureReleaseError ||
		!tasks[0].RecoveryLeaseHeld || !tasks[0].RestoreCompleted {
		t.Fatalf("task after release panic = %+v, want completed restore with retained release obligation", tasks)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 1 {
		t.Fatalf("after release panic acquire/write/release = %d/%d/%d, want 1/1/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 23 {
		t.Fatalf("Host value after first retry = %d, want 23", got)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry retained release after panic: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after release retry = %d, want 0", got)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 2 {
		t.Fatalf("final acquire/write/release = %d/%d/%d, want 1/1/2",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
}


func TestByRefRecoveryPartialLeaseReleasePanicRetainsCleanupOnlyObligation(t *testing.T) {
	acquireFailure := errors.New("partial lease acquisition failed")
	reference := &partialAcquireRecoveryReference{
		value: runtime.Long(99),
		acquireFailure: acquireFailure,
		releasePanics: 1,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "PartialRecoveryLeaseReleasePanic"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(17),
			status: HostByRefCompensationPending,
			failureKind: HostByRefCompensationFailureWriteError,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	if err := instance.RetryHostByRefCompensationTask(1); !errors.Is(err, acquireFailure) {
		t.Fatalf("initial retry error = %v, want partial acquisition error", err)
	}
	if err := instance.RetryHostByRefCompensationTask(1); err == nil || !strings.Contains(err.Error(), "release panicked") {
		t.Fatalf("partial lease cleanup error = %v, want recovered release panic", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailureReleaseError ||
		!tasks[0].RecoveryLeaseHeld || tasks[0].RestoreCompleted {
		t.Fatalf("task after partial release panic = %+v, want cleanup-only lease retained", tasks)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 0 || reference.releaseCalls != 1 {
		t.Fatalf("after partial release panic acquire/write/release = %d/%d/%d, want 1/0/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry after partial release panic: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after cleanup = %d, want 0", got)
	}
	if reference.acquireCalls != 2 || reference.writeCalls != 1 || reference.releaseCalls != 3 {
		t.Fatalf("final acquire/write/release = %d/%d/%d, want 2/1/3",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after recovery = %d, want 17", got)
	}
}
