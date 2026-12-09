package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type errorValuedPanicRecoveryReference struct {
	value runtime.Variant
	cause error
	writes int
}

func (r *errorValuedPanicRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *errorValuedPanicRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == 1 {
		panic(r.cause)
	}
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryWritePanicPreservesErrorCause(t *testing.T) {
	cause := errors.New("Host write panic cause")
	reference := &errorValuedPanicRecoveryReference{
		value: runtime.Long(99),
		cause: cause,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryWritePanicCause"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 4,
			reference: reference,
			original: runtime.Long(17),
			status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if !errors.Is(err, cause) {
		t.Fatalf("recovery panic error = %v, want errors.Is original panic cause", err)
	}
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("recovery error type = %T (%v), want HostByRefCompensationPanicError", err, err)
	}
	if panicErr.ArgumentIndex != 4 {
		t.Fatalf("panic argument index = %d, want 4", panicErr.ArgumentIndex)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic {
		t.Fatalf("task after write panic = %+v, want retained panic failure", tasks)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry after error-valued panic: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after retry = %d, want 17", got)
	}
	if reference.writes != 2 || instance.PendingHostByRefCompensations() != 0 {
		t.Fatalf("final writes/pending = %d/%d, want 2/0", reference.writes, instance.PendingHostByRefCompensations())
	}
}
