package interpreter

import (
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type blockingTargetedRecoveryReference struct {
	entered chan struct{}
	resume  chan struct{}
	value   runtime.Variant
}

func (r *blockingTargetedRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingTargetedRecoveryReference) Write(value runtime.Variant) error {
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

func TestTargetedByRefRecoveryPreservesConcurrentlyEnqueuedTask(t *testing.T) {
	target := &blockingTargetedRecoveryReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(90),
	}
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentRecoveryEnqueue"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: target,
			original: runtime.Long(10), status: HostByRefCompensationFailed,
		}},
		nextByRefRecoveryID: 1,
	}

	done := make(chan error, 1)
	go func() { done <- instance.RetryHostByRefCompensationTask(1) }()
	select {
	case <-target.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("targeted recovery did not enter Host callback")
	}

	instance.byRefRecoveryMu.Lock()
	laterID := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id: laterID, argumentIndex: 1, reference: later,
		original: runtime.Long(20), status: HostByRefCompensationPending,
	})
	instance.byRefRecoveryMu.Unlock()

	close(target.resume)
	select {
	case err := <-done:
		if err != nil { t.Fatalf("targeted retry: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("targeted recovery did not finish")
	}

	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 2 || tasks[0].Status != HostByRefCompensationPending {
		t.Fatalf("queue after targeted retry = %+v, want only concurrently enqueued task 2 pending", tasks)
	}
	if got, _ := target.value.Int64(); got != 10 {
		t.Fatalf("target restored value = %d, want 10", got)
	}
	if later.writes != 0 {
		t.Fatalf("unselected concurrent task writes = %d, want 0", later.writes)
	}
	if stats := instance.HostByRefCompensationQueueStats(); stats.Total != 1 || stats.Pending != 1 || stats.Retrying != 0 {
		t.Fatalf("queue stats = %+v, want one pending task", stats)
	}
}

func TestBatchByRefRecoveryPreservesTaskEnqueuedDuringActiveBatch(t *testing.T) {
	first := &blockingTargetedRecoveryReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(90),
	}
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "BatchRecoveryConcurrentEnqueue"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: first,
			original: runtime.Long(10), status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}

	done := make(chan error, 1)
	go func() { done <- instance.RetryHostByRefCompensation() }()
	select {
	case <-first.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("batch recovery did not enter first Host callback")
	}

	instance.byRefRecoveryMu.Lock()
	laterID := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id: laterID, argumentIndex: 1, reference: later,
		original: runtime.Long(20), status: HostByRefCompensationPending,
	})
	instance.byRefRecoveryMu.Unlock()

	close(first.resume)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("first batch recovery: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first batch recovery did not finish")
	}

	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 2 || tasks[0].Status != HostByRefCompensationPending {
		t.Fatalf("queue after batch recovery = %+v, want newly enqueued task 2 pending", tasks)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first Host value = %d, want restored value 10", got)
	}
	if later.writes != 0 {
		t.Fatalf("newly enqueued task writes during original batch = %d, want 0", later.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry newly enqueued task: %v", err)
	}
	if later.writes != 1 {
		t.Fatalf("newly enqueued task writes after next batch = %d, want 1", later.writes)
	}
	if got, _ := later.value.Int64(); got != 20 {
		t.Fatalf("newly enqueued Host value = %d, want 20", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending tasks after second batch = %d, want 0", pending)
	}
}
