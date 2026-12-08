package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type disposeRecoveryProbeReference struct {
	attempts int
	failOnce error
	value runtime.Variant
}

func (r *disposeRecoveryProbeReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *disposeRecoveryProbeReference) Write(value runtime.Variant) error {
	r.attempts++
	if r.attempts == 1 && r.failOnce != nil {
		return r.failOnce
	}
	r.value = value.Clone()
	return nil
}

func TestClassDisposeWaitsForPendingHostByRefRecovery(t *testing.T) {
	writeFailure := errors.New("Host destination temporarily unavailable")
	reference := &disposeRecoveryProbeReference{
		failOnce: writeFailure,
		value: runtime.Long(99),
	}
	fields := NewEnvironment()
	if err := fields.Declare("sentinel", runtime.Long(42), false); err != nil {
		t.Fatalf("declare field: %v", err)
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryOwnedClass"}},
		fields: fields,
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(7),
			status: HostByRefCompensationFailed,
			lastError: writeFailure.Error(),
			failureKind: HostByRefCompensationFailureWriteError,
		}},
		nextByRefRecoveryID: 1,
	}

	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("dispose with pending ByRef recovery = %v, want ErrClassInstanceByRefRecoveryPending", err)
	}
	if instance.disposed || instance.fields != fields {
		t.Fatalf("dispose crossed recovery barrier: disposed=%v fieldsRetained=%v", instance.disposed, instance.fields == fields)
	}
	if instance.PendingHostByRefCompensations() != 1 {
		t.Fatalf("pending recovery count after blocked dispose = %d, want 1", instance.PendingHostByRefCompensations())
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry retained ByRef recovery: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 7 {
		t.Fatalf("Host value after recovery = %d, want original value 7", got)
	}
	if instance.PendingHostByRefCompensations() != 0 {
		t.Fatalf("pending recovery count after successful retry = %d, want 0", instance.PendingHostByRefCompensations())
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose after ByRef recovery: %v", err)
	}
	if !instance.disposed || instance.fields != nil {
		t.Fatalf("final disposal state: disposed=%v fieldsNil=%v, want true/true", instance.disposed, instance.fields == nil)
	}
	if reference.attempts != 2 {
		t.Fatalf("Host restore attempts = %d, want 2 (one failed, one successful)", reference.attempts)
	}
}
