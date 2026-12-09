package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type partialAcquireRecoveryReference struct {
	value runtime.Variant
	acquireCalls int
	writeCalls int
	releaseCalls int
	acquireFailure error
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
	if r.acquireFailure == nil {
		return func() error {
			r.releaseCalls++
			return nil
		}, nil
	}
	err := r.acquireFailure
	r.acquireFailure = nil
	return func() error {
		r.releaseCalls++
		return nil
	}, err
}

func TestByRefRecoveryRetainsCleanupFromPartialLeaseAcquisition(t *testing.T) {
	acquireFailure := errors.New("lease acquired partially before adapter error")
	reference := &partialAcquireRecoveryReference{
		value: runtime.Long(99),
		acquireFailure: acquireFailure,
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

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry using retained partial lease: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after cleanup = %d, want 0", got)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 1 {
		t.Fatalf("final acquire/write/release counts = %d/%d/%d, want 1/1/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after recovery = %d, want 17", got)
	}
}
