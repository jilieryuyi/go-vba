package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type releaseReentrantByRefRecoveryReference struct {
	instance *classInstance
	value runtime.Variant
	later *recordingByRefRecoveryReference
	acquireCalls int
	writeCalls int
	releaseCalls int
	reentrantRetryErr error
}

func (r *releaseReentrantByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *releaseReentrantByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writeCalls++
	r.value = value.Clone()
	return nil
}

func (r *releaseReentrantByRefRecoveryReference) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquireCalls++
	return func() error {
		r.releaseCalls++
		// Reentrant retry must be rejected while the outer batch owns the lease.
		r.reentrantRetryErr = r.instance.RetryHostByRefCompensation()
		// Enqueue a distinct obligation from inside the release callback.
		r.instance.byRefRecoveryMu.Lock()
		id := r.instance.nextHostByRefRecoveryIDLocked()
		r.instance.pendingByRefRecovery = append(r.instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id, argumentIndex: 1, reference: r.later,
			original: runtime.Long(20), status: HostByRefCompensationPending,
		})
		r.instance.byRefRecoveryMu.Unlock()
		return nil
	}, nil
}

func TestByRefRecoveryPreservesTaskEnqueuedReentrantlyDuringLeaseRelease(t *testing.T) {
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	first := &releaseReentrantByRefRecoveryReference{
		value: runtime.Long(90), later: later,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "LeaseReleaseReentrantEnqueue"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: first,
			original: runtime.Long(10), status: HostByRefCompensationPending,
			recoveryLease: first,
		}},
		nextByRefRecoveryID: 1,
	}
	first.instance = instance

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("first recovery batch: %v", err)
	}
	if first.reentrantRetryErr != errHostByRefRecoveryInProgress {
		t.Fatalf("reentrant retry error = %v, want recovery-in-progress sentinel", first.reentrantRetryErr)
	}
	if first.acquireCalls != 1 || first.writeCalls != 1 || first.releaseCalls != 1 {
		t.Fatalf("first callback counts acquire/write/release = %d/%d/%d, want 1/1/1",
			first.acquireCalls, first.writeCalls, first.releaseCalls)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first Host value = %d, want 10", got)
	}

	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 2 ||
		tasks[0].Status != HostByRefCompensationPending || tasks[0].Attempts != 0 {
		t.Fatalf("queue after lease release callback = %+v, want reentrant task 2 Pending and unattempted", tasks)
	}
	if later.writes != 0 {
		t.Fatalf("new task writes during original batch = %d, want 0", later.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry reentrantly enqueued task: %v", err)
	}
	if later.writes != 1 {
		t.Fatalf("new task writes after second batch = %d, want 1", later.writes)
	}
	if got, _ := later.value.Int64(); got != 20 {
		t.Fatalf("new Host value = %d, want 20", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending tasks after second batch = %d, want 0", pending)
	}
}
