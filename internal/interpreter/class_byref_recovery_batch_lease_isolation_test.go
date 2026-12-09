package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestBatchByRefRecoveryKeepsOnlyLeaseWhoseReleaseFailed(t *testing.T) {
	firstReleaseFailure := errors.New("first lease release failed")
	first := &releaseRetryRecoveryReference{
		value: runtime.Long(101),
		releaseFailure: firstReleaseFailure,
	}
	second := &releaseRetryRecoveryReference{value: runtime.Long(202)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "BatchRecoveryLeaseRelease"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{
				id: 1, argumentIndex: 0, reference: first, original: runtime.Long(11),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: first,
			},
			{
				id: 2, argumentIndex: 1, reference: second, original: runtime.Long(22),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: second,
			},
		},
		nextByRefRecoveryID: 2,
	}

	err := instance.RetryHostByRefCompensation()
	if !errors.Is(err, firstReleaseFailure) {
		t.Fatalf("batch recovery error = %v, want first lease release failure", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 1 {
		t.Fatalf("remaining tasks after partial batch completion = %+v, want only task 1", tasks)
	}
	if !tasks[0].RestoreCompleted || !tasks[0].RecoveryLeaseHeld ||
		tasks[0].FailureKind != HostByRefCompensationFailureReleaseError {
		t.Fatalf("remaining task state = %+v, want completed restore with held failed-release lease", tasks[0])
	}
	if first.acquireCalls != 1 || first.writeCalls != 1 || first.releaseCalls != 1 {
		t.Fatalf("first lease counts = acquire %d, write %d, release %d; want 1/1/1",
			first.acquireCalls, first.writeCalls, first.releaseCalls)
	}
	if second.acquireCalls != 1 || second.writeCalls != 1 || second.releaseCalls != 1 {
		t.Fatalf("second lease counts = acquire %d, write %d, release %d; want 1/1/1",
			second.acquireCalls, second.writeCalls, second.releaseCalls)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first Host value = %d, want 11", got)
	}
	if got, _ := second.value.Int64(); got != 22 {
		t.Fatalf("second Host value = %d, want 22", got)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry remaining lease release: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("remaining recovery tasks = %d, want 0", got)
	}
	if first.acquireCalls != 1 || first.writeCalls != 1 || first.releaseCalls != 2 {
		t.Fatalf("first lease counts after retry = acquire %d, write %d, release %d; want 1/1/2",
			first.acquireCalls, first.writeCalls, first.releaseCalls)
	}
	if second.acquireCalls != 1 || second.writeCalls != 1 || second.releaseCalls != 1 {
		t.Fatalf("completed second lease was replayed: acquire %d, write %d, release %d; want 1/1/1",
			second.acquireCalls, second.writeCalls, second.releaseCalls)
	}
}
