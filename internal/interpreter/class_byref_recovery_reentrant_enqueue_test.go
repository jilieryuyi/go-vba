package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type reentrantEnqueueByRefRecoveryReference struct {
	instance *classInstance
	value    runtime.Variant
	later    *recordingByRefRecoveryReference
	writes   int
}

func (r *reentrantEnqueueByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *reentrantEnqueueByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()

	// A Host callback may synchronously trigger another operation that
	// creates a recovery obligation for the same class instance. The active
	// batch must not lose or accidentally consume that newly enqueued task.
	r.instance.byRefRecoveryMu.Lock()
	id := r.instance.nextHostByRefRecoveryIDLocked()
	r.instance.pendingByRefRecovery = append(r.instance.pendingByRefRecovery, &hostByRefRecovery{
		id:            id,
		argumentIndex: 1,
		reference:     r.later,
		original:      runtime.Long(20),
		status:        HostByRefCompensationPending,
	})
	r.instance.byRefRecoveryMu.Unlock()
	return nil
}

func TestBatchByRefRecoveryPreservesTaskEnqueuedReentrantlyByHostCallback(t *testing.T) {
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	first := &reentrantEnqueueByRefRecoveryReference{
		value: runtime.Long(90),
		later: later,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ReentrantRecoveryEnqueue"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id:            1,
			argumentIndex: 0,
			reference:     first,
			original:      runtime.Long(10),
			status:        HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}
	first.instance = instance

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("first batch recovery: %v", err)
	}
	if first.writes != 1 {
		t.Fatalf("first Host restore writes = %d, want 1", first.writes)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first Host value = %d, want 10", got)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 2 || tasks[0].Status != HostByRefCompensationPending {
		t.Fatalf("queue after reentrant enqueue = %+v, want exactly task 2 pending", tasks)
	}
	if later.writes != 0 {
		t.Fatalf("reentrantly enqueued Host writes during original batch = %d, want 0", later.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry reentrantly enqueued task: %v", err)
	}
	if later.writes != 1 {
		t.Fatalf("later Host writes after second batch = %d, want 1", later.writes)
	}
	if got, _ := later.value.Int64(); got != 20 {
		t.Fatalf("later Host value = %d, want 20", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending recovery tasks = %d, want 0", pending)
	}
}
