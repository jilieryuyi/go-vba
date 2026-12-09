package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type panicOnceByRefRecoveryReference struct {
	value runtime.Variant
	panicked bool
	writes int
}

func (r *panicOnceByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panicOnceByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if !r.panicked {
		r.panicked = true
		panic("simulated Host restore panic")
	}
	r.value = value.Clone()
	return nil
}

type recordingByRefRecoveryReference struct {
	value runtime.Variant
	writes int
}

func (r *recordingByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *recordingByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestHostByRefRecoveryPanicPreservesUnattemptedTasks(t *testing.T) {
	first := &panicOnceByRefRecoveryReference{value: runtime.Long(90)}
	second := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPanicQueue"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{id: 1, argumentIndex: 0, reference: first, original: runtime.Long(10), status: HostByRefCompensationFailed},
			{id: 2, argumentIndex: 1, reference: second, original: runtime.Long(20), status: HostByRefCompensationFailed},
		},
		nextByRefRecoveryID: 2,
	}

	err := instance.RetryHostByRefCompensation()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("retry error = %v, want HostByRefCompensationPanicError", err)
	}
	if panicErr.ArgumentIndex != 0 {
		t.Fatalf("panic argument index = %d, want 0", panicErr.ArgumentIndex)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("retained task count = %d, want 2", len(tasks))
	}
	if tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed || tasks[0].FailureKind != HostByRefCompensationFailurePanic || tasks[0].Attempts != 1 {
		t.Fatalf("panicked task state = %+v", tasks[0])
	}
	if tasks[1].ID != 2 || tasks[1].Status != HostByRefCompensationPending || tasks[1].Attempts != 0 {
		t.Fatalf("unattempted task state = %+v; want pending and zero attempts", tasks[1])
	}
	if second.writes != 0 {
		t.Fatalf("later task writes after earlier panic = %d, want 0", second.writes)
	}
	if stats := instance.HostByRefCompensationQueueStats(); stats.Total != 2 || stats.Failed != 1 || stats.Pending != 1 || stats.Panics != 1 {
		t.Fatalf("queue stats after panic = %+v", stats)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry after transient panic: %v", err)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first destination after retry = %d, want 10", got)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("second destination after retry = %d, want 20", got)
	}
	if first.writes != 2 || second.writes != 1 {
		t.Fatalf("write attempts after retry: first=%d second=%d, want 2/1", first.writes, second.writes)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending compensation count = %d, want 0", got)
	}
}


type panicNilOnceByRefRecoveryReference struct {
	value runtime.Variant
	panicked bool
	writes int
}

func (r *panicNilOnceByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panicNilOnceByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if !r.panicked {
		r.panicked = true
		panic(nil)
	}
	r.value = value.Clone()
	return nil
}

func TestHostByRefRecoveryPanicNilPreservesRetryableTask(t *testing.T) {
	reference := &panicNilOnceByRefRecoveryReference{value: runtime.Long(90)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPanicNil"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{id: 1, argumentIndex: 0, reference: reference, original: runtime.Long(10), status: HostByRefCompensationFailed},
		},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensation()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("retry error = %v, want HostByRefCompensationPanicError for panic(nil)", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed {
		t.Fatalf("retained tasks after panic(nil) = %+v, want the failed task retained", tasks)
	}
	if tasks[0].Attempts != 1 || tasks[0].FailureKind != HostByRefCompensationFailurePanic {
		t.Fatalf("task after panic(nil) = %+v, want one panic attempt", tasks[0])
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry retained task after panic(nil): %v", err)
	}
	if got, _ := reference.value.Int64(); got != 10 {
		t.Fatalf("restored Host value = %d, want 10", got)
	}
	if reference.writes != 2 || instance.PendingHostByRefCompensations() != 0 {
		t.Fatalf("after retry: writes=%d pending=%d, want 2/0", reference.writes, instance.PendingHostByRefCompensations())
	}
}
