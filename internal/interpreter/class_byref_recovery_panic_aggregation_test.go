package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type failOnceByRefRecoveryReference struct {
	value runtime.Variant
	failure error
	writes int
}

func (r *failOnceByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *failOnceByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.failure != nil {
		err := r.failure
		r.failure = nil
		return err
	}
	r.value = value.Clone()
	return nil
}

func TestHostByRefRecoveryPanicAggregatesEarlierFailuresAndPreservesTail(t *testing.T) {
	writeFailure := errors.New("temporary restore write failure")
	first := &failOnceByRefRecoveryReference{value: runtime.Long(90), failure: writeFailure}
	second := &panicOnceByRefRecoveryReference{value: runtime.Long(80)}
	third := &recordingByRefRecoveryReference{value: runtime.Long(70)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPanicAggregation"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{id: 1, argumentIndex: 1, reference: first, original: runtime.Long(10), status: HostByRefCompensationFailed},
			{id: 2, argumentIndex: 2, reference: second, original: runtime.Long(20), status: HostByRefCompensationFailed},
			{id: 3, argumentIndex: 3, reference: third, original: runtime.Long(30), status: HostByRefCompensationFailed},
		},
		nextByRefRecoveryID: 3,
	}

	err := instance.RetryHostByRefCompensation()
	if !errors.Is(err, writeFailure) {
		t.Fatalf("retry error = %v, want earlier write failure preserved", err)
	}
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("retry error = %v, want panic error included", err)
	}
	if panicErr.ArgumentIndex != 2 {
		t.Fatalf("panic argument index = %d, want 2", panicErr.ArgumentIndex)
	}

	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 3 {
		t.Fatalf("retained task count = %d, want 3", len(tasks))
	}
	if tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed || tasks[0].FailureKind != HostByRefCompensationFailureWriteError || tasks[0].Attempts != 1 {
		t.Fatalf("earlier failed task = %+v", tasks[0])
	}
	if tasks[1].ID != 2 || tasks[1].Status != HostByRefCompensationFailed || tasks[1].FailureKind != HostByRefCompensationFailurePanic || tasks[1].Attempts != 1 {
		t.Fatalf("panicked task = %+v", tasks[1])
	}
	if tasks[2].ID != 3 || tasks[2].Status != HostByRefCompensationPending || tasks[2].Attempts != 0 {
		t.Fatalf("unattempted tail task = %+v", tasks[2])
	}
	if third.writes != 0 {
		t.Fatalf("tail callback writes = %d, want 0", third.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry after transient failures: %v", err)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first destination = %d, want 10", got)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("second destination = %d, want 20", got)
	}
	if got, _ := third.value.Int64(); got != 30 {
		t.Fatalf("third destination = %d, want 30", got)
	}
	if first.writes != 2 || second.writes != 2 || third.writes != 1 {
		t.Fatalf("write attempts = %d/%d/%d, want 2/2/1", first.writes, second.writes, third.writes)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending compensation count = %d, want 0", got)
	}
}
