package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type enqueueThenPanicRecoveryReference struct {
	instance *classInstance
	enqueued *crossInstanceRecoveryReference
	value runtime.Variant
	writes int
	panicked bool
}

func (r *enqueueThenPanicRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *enqueueThenPanicRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if !r.panicked {
		r.panicked = true
		// Model a Host callback publishing another restore obligation and then
		// panicking before its own restore can be confirmed as complete.
		enqueueContextRecovery(r.instance, r.enqueued, 20)
		panic("restore panic after publishing another recovery task")
	}
	r.value = value.Clone()
	return nil
}

func TestHostByRefRecoveryPanicPreservesCallbackEnqueuedTask(t *testing.T) {
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPanicEnqueue"}},
	}
	first := &enqueueThenPanicRecoveryReference{
		instance: instance,
		enqueued: &crossInstanceRecoveryReference{value: runtime.Long(80)},
		value: runtime.Long(90),
	}
	enqueueContextRecovery(instance, first, 10)

	err := instance.RetryHostByRefCompensation()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("first retry error = %v, want HostByRefCompensationPanicError", err)
	}
	if first.writes != 1 {
		t.Fatalf("first callback writes = %d, want 1", first.writes)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("retained tasks after panic = %d, want failed current plus callback-enqueued task", len(tasks))
	}
	if tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic || tasks[0].Attempts != 1 {
		t.Fatalf("current task after panic = %+v, want failed task 1", tasks[0])
	}
	if tasks[1].ID != 2 || tasks[1].Status != HostByRefCompensationPending || tasks[1].Attempts != 0 {
		t.Fatalf("callback-enqueued task after panic = %+v, want untouched pending task 2", tasks[1])
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry after callback panic: %v", err)
	}
	if first.writes != 2 || first.enqueued.writes != 1 {
		t.Fatalf("writes after retry: original=%d enqueued=%d, want 2/1", first.writes, first.enqueued.writes)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("original Host value after retry = %d, want 10", got)
	}
	if got, _ := first.enqueued.value.Int64(); got != 20 {
		t.Fatalf("enqueued Host value after retry = %d, want 20", got)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery tasks after retry = %d, want 0", got)
	}
}
