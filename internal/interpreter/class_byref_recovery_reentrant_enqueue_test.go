package interpreter

import (
	"errors"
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


type failingReentrantEnqueueByRefRecoveryReference struct {
	instance *classInstance
	value    runtime.Variant
	later    *recordingByRefRecoveryReference
	writes   int
	failure  error
}

func (r *failingReentrantEnqueueByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *failingReentrantEnqueueByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == 1 {
		r.instance.byRefRecoveryMu.Lock()
		id := r.instance.nextHostByRefRecoveryIDLocked()
		r.instance.pendingByRefRecovery = append(r.instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id, argumentIndex: 1, reference: r.later,
			original: runtime.Long(20), status: HostByRefCompensationPending,
		})
		r.instance.byRefRecoveryMu.Unlock()
		return r.failure
	}
	r.value = value.Clone()
	return nil
}

func TestBatchByRefRecoveryPreservesReentrantEnqueueWhenHostCallbackFails(t *testing.T) {
	callbackErr := errors.New("Host restore callback failed after enqueuing another obligation")
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	first := &failingReentrantEnqueueByRefRecoveryReference{
		value: runtime.Long(90), later: later, failure: callbackErr,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ReentrantRecoveryEnqueueFailure"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: first,
			original: runtime.Long(10), status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}
	first.instance = instance

	if err := instance.RetryHostByRefCompensation(); !errors.Is(err, callbackErr) {
		t.Fatalf("first batch recovery error = %v, want callback error", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("queue after failed reentrant callback = %+v, want both original and newly enqueued tasks", tasks)
	}
	if tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed {
		t.Fatalf("original task after callback failure = %+v, want task 1 Failed", tasks[0])
	}
	if tasks[1].ID != 2 || tasks[1].Status != HostByRefCompensationPending {
		t.Fatalf("reentrant task after callback failure = %+v, want task 2 Pending", tasks[1])
	}
	if later.writes != 0 {
		t.Fatalf("new task writes during failed batch = %d, want 0", later.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry both retained obligations: %v", err)
	}
	if first.writes != 2 {
		t.Fatalf("original task writes after retry = %d, want 2 total attempts", first.writes)
	}
	if later.writes != 1 {
		t.Fatalf("new task writes after retry = %d, want exactly 1", later.writes)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("original Host value after retry = %d, want 10", got)
	}
	if got, _ := later.value.Int64(); got != 20 {
		t.Fatalf("new Host value after retry = %d, want 20", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending tasks after retry = %d, want 0", pending)
	}
}


type panickingReentrantEnqueueByRefRecoveryReference struct {
	instance *classInstance
	value    runtime.Variant
	later    *recordingByRefRecoveryReference
	writes   int
}

func (r *panickingReentrantEnqueueByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panickingReentrantEnqueueByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == 1 {
		r.instance.byRefRecoveryMu.Lock()
		id := r.instance.nextHostByRefRecoveryIDLocked()
		r.instance.pendingByRefRecovery = append(r.instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id, argumentIndex: 1, reference: r.later,
			original: runtime.Long(20), status: HostByRefCompensationPending,
		})
		r.instance.byRefRecoveryMu.Unlock()
		// Only the first attempt panics: a transient Host fault must leave a
		// retryable obligation, and the retry must be able to complete.
		panic("simulated Host callback panic after enqueue")
	}
	r.value = value.Clone()
	return nil
}

func TestBatchByRefRecoveryPreservesReentrantEnqueueWhenHostCallbackPanics(t *testing.T) {
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	first := &panickingReentrantEnqueueByRefRecoveryReference{
		value: runtime.Long(90), later: later,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ReentrantRecoveryEnqueuePanic"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: first,
			original: runtime.Long(10), status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}
	first.instance = instance

	err := instance.RetryHostByRefCompensation()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("first batch recovery error = %v, want HostByRefCompensationPanicError", err)
	}
	if panicErr.ArgumentIndex != 0 {
		t.Fatalf("panic argument index = %d, want 0", panicErr.ArgumentIndex)
	}
	if first.writes != 1 {
		t.Fatalf("original callback writes = %d, want exactly one attempt", first.writes)
	}
	if later.writes != 0 {
		t.Fatalf("newly enqueued callback writes = %d, want 0 during interrupted batch", later.writes)
	}

	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("queue after callback panic = %+v, want original and reentrant obligations retained", tasks)
	}
	if tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic || tasks[0].Attempts != 1 {
		t.Fatalf("original task after panic = %+v, want task 1 Failed with panic classification", tasks[0])
	}
	if tasks[1].ID != 2 || tasks[1].Status != HostByRefCompensationPending || tasks[1].Attempts != 0 {
		t.Fatalf("reentrant task after panic = %+v, want task 2 Pending and unattempted", tasks[1])
	}
	if got, _ := later.value.Int64(); got != 80 {
		t.Fatalf("new Host value after interrupted batch = %d, want unchanged 80", got)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry both retained obligations after panic: %v", err)
	}
	if first.writes != 2 || later.writes != 1 {
		t.Fatalf("callback attempts after retry = %d/%d, want 2/1", first.writes, later.writes)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("original Host value after retry = %d, want 10", got)
	}
	if got, _ := later.value.Int64(); got != 20 {
		t.Fatalf("reentrant Host value after retry = %d, want 20", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending recovery tasks after retry = %d, want 0", pending)
	}
}
