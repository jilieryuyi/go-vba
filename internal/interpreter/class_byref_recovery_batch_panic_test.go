package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type batchPanicRecoveryReference struct {
	value      runtime.Variant
	writeCalls int
	panicWrites int
}

func (r *batchPanicRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *batchPanicRecoveryReference) Write(value runtime.Variant) error {
	r.writeCalls++
	if r.panicWrites > 0 {
		r.panicWrites--
		panic("batch restore panic")
	}
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryBatchPanicRetainsOnlyIncompleteTasksInOrder(t *testing.T) {
	first := &batchPanicRecoveryReference{value: runtime.Long(101)}
	second := &batchPanicRecoveryReference{value: runtime.Long(202), panicWrites: 1}
	third := &batchPanicRecoveryReference{value: runtime.Long(303)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "BatchRecoveryPanic"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{id: 1, argumentIndex: 0, reference: first, original: runtime.Long(11), status: HostByRefCompensationPending},
			{id: 2, argumentIndex: 1, reference: second, original: runtime.Long(22), status: HostByRefCompensationPending},
			{id: 3, argumentIndex: 2, reference: third, original: runtime.Long(33), status: HostByRefCompensationPending},
		},
		nextByRefRecoveryID: 3,
	}

	err := instance.RetryHostByRefCompensation()
	if err == nil || !strings.Contains(err.Error(), "batch restore panic") {
		t.Fatalf("batch retry error = %v, want recovered callback panic", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("retained tasks = %d, want failed current and untouched later task", len(tasks))
	}
	if tasks[0].ID != 2 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic {
		t.Fatalf("current task after panic = %+v, want failed task 2", tasks[0])
	}
	if tasks[1].ID != 3 || tasks[1].Status != HostByRefCompensationPending {
		t.Fatalf("later task after panic = %+v, want pending task 3", tasks[1])
	}
	if first.writeCalls != 1 || second.writeCalls != 1 || third.writeCalls != 0 {
		t.Fatalf("write calls first/second/third = %d/%d/%d, want 1/1/0",
			first.writeCalls, second.writeCalls, third.writeCalls)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first Host value = %d, want 11", got)
	}
	if got, _ := third.value.Int64(); got != 303 {
		t.Fatalf("third Host value = %d, want untouched 303", got)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry retained batch tasks: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after retry = %d, want 0", got)
	}
	if first.writeCalls != 1 || second.writeCalls != 2 || third.writeCalls != 1 {
		t.Fatalf("final write calls first/second/third = %d/%d/%d, want 1/2/1",
			first.writeCalls, second.writeCalls, third.writeCalls)
	}
	if got, _ := second.value.Int64(); got != 22 {
		t.Fatalf("second Host value after retry = %d, want 22", got)
	}
	if got, _ := third.value.Int64(); got != 33 {
		t.Fatalf("third Host value after retry = %d, want 33", got)
	}
}


type panickingByRefPanicStringer struct{}

func (panickingByRefPanicStringer) String() string {
	panic("injected panic while formatting panic payload")
}

type panicPayloadRecoveryReference struct {
	value runtime.Variant
	writes int
}

func (r *panicPayloadRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panicPayloadRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == 1 {
		panic(panickingByRefPanicStringer{})
	}
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryResetsActiveGuardWhenPanicPayloadStringerPanics(t *testing.T) {
	reference := &panicPayloadRecoveryReference{value: runtime.Long(99)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "PanicPayloadFormatterRecovery"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: reference,
			original: runtime.Long(17), status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}

	firstErr := instance.RetryHostByRefCompensation()
	if firstErr == nil {
		t.Fatal("first retry succeeded despite injected callback panic")
	}
	// Calling Error must itself be safe even though the panic payload's
	// String method panics.
	_ = firstErr.Error()

	instance.byRefRecoveryMu.Lock()
	active := instance.byRefRecoveryActive
	instance.byRefRecoveryMu.Unlock()
	if active {
		t.Fatal("recovery-active guard remained set after panic handling")
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic {
		t.Fatalf("retained task after formatter panic = %+v", tasks)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry after panic-payload formatting failure: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after successful retry = %d, want 17", got)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after successful retry = %d, want 0", got)
	}
}


type panickingByRefErrorFormatter struct {
	cause error
}

func (e panickingByRefErrorFormatter) Error() string {
	panic("injected error formatter panic")
}

func (e panickingByRefErrorFormatter) Unwrap() error {
	return e.cause
}

type errorFormatterRecoveryReference struct {
	value runtime.Variant
	writes int
	failure error
}

func (r *errorFormatterRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *errorFormatterRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == 1 {
		return r.failure
	}
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryContainsPanickingCallbackErrorFormatter(t *testing.T) {
	cause := errors.New("underlying Host write failure")
	reference := &errorFormatterRecoveryReference{
		value: runtime.Long(99),
		failure: panickingByRefErrorFormatter{cause: cause},
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "PanickingCallbackErrorFormatter"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: reference,
			original: runtime.Long(17), status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}

	firstErr := instance.RetryHostByRefCompensation()
	if firstErr == nil {
		t.Fatal("first retry succeeded despite injected Host write error")
	}
	if message := firstErr.Error(); !strings.Contains(message, "error formatter panicked") {
		t.Fatalf("safe error message = %q, want formatter-panic diagnostic", message)
	}
	if !errors.Is(firstErr, cause) {
		t.Fatal("safe callback error wrapper did not preserve errors.Is cause")
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailureWriteError ||
		!strings.Contains(tasks[0].LastError, "error formatter panicked") {
		t.Fatalf("retained task after callback error formatter panic = %+v; want ordinary WriteError with safe diagnostic", tasks)
	}

	instance.byRefRecoveryMu.Lock()
	active := instance.byRefRecoveryActive
	instance.byRefRecoveryMu.Unlock()
	if active {
		t.Fatal("recovery-active guard remained set after callback error formatter panic")
	}
	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry after callback error formatter panic: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after successful retry = %d, want 17", got)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after successful retry = %d, want 0", got)
	}
}


func TestHostByRefWritebackErrorSafelyFormatsPanickingCommitError(t *testing.T) {
	cause := errors.New("underlying commit failure")
	writebackErr := &HostByRefWritebackError{
		ArgumentIndex: 2,
		CommitError: panickingByRefErrorFormatter{cause: cause},
		CompensationErrors: []error{errors.New("compensation failure")},
		PendingCompensations: 1,
	}

	message := writebackErr.Error()
	if !strings.Contains(message, "error formatter panicked") {
		t.Fatalf("writeback error message = %q, want safe formatter diagnostic", message)
	}
	if !strings.Contains(message, "pending compensations: 1") {
		t.Fatalf("writeback error message = %q, want pending compensation count", message)
	}
	if !errors.Is(writebackErr, cause) {
		t.Fatal("writeback error lost errors.Is access to wrapped commit cause")
	}
}
