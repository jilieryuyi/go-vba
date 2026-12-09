package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type blockingLeaseByRefRecoveryReference struct {
	entered chan struct{}
	resume  chan struct{}
	value   runtime.Variant
}

func (r *blockingLeaseByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingLeaseByRefRecoveryReference) Write(value runtime.Variant) error {
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

// Releasing the final object lease while a Host ByRef restore callback is in
// flight must retain the lease as a retry handle and must not run
// Class_Terminate or tear down the instance fields prematurely.
func TestFinalReferenceLeaseRetriesAfterActiveHostByRefRecovery(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("RecordLeaseRecoveryTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "LeaseRecoveryRaceProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordLeaseRecoveryTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New LeaseRecoveryRaceProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	lease, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain final object lease: %v", err)
	}

	reference := &blockingLeaseByRefRecoveryReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(99),
	}
	instance.byRefRecoveryMu.Lock()
	taskID := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id:            taskID,
		argumentIndex: 0,
		reference:     reference,
		original:      runtime.Long(11),
		status:        HostByRefCompensationPending,
	})
	instance.byRefRecoveryMu.Unlock()

	retryDone := make(chan error, 1)
	go func() {
		retryDone <- instance.RetryHostByRefCompensationTask(taskID)
	}()
	select {
	case <-reference.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Host ByRef recovery callback did not start")
	}

	closeErr := lease.Close()
	if !errors.Is(closeErr, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("final lease Close during active recovery = %v, want ErrClassInstanceByRefRecoveryInProgress", closeErr)
	}
	instance.referenceMu.Lock()
	references := instance.references
	referenceDisposing := instance.referenceDisposing
	disposed := instance.disposed
	instance.referenceMu.Unlock()
	if references != 0 || !referenceDisposing || disposed {
		t.Fatalf("instance after blocked lease release: references=%d referenceDisposing=%v disposed=%v, want 0/true/false",
			references, referenceDisposing, disposed)
	}
	if lease.closed || lease.closing || !lease.decremented {
		t.Fatalf("lease after blocked release: closed=%v closing=%v decremented=%v, want false/false/true",
			lease.closed, lease.closing, lease.decremented)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls while recovery active = %d, want 0", terminateCalls)
	}
	if instance.fields == nil {
		t.Fatal("instance fields were torn down while Host recovery callback was active")
	}

	close(reference.resume)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("Host ByRef recovery retry: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Host ByRef recovery did not finish")
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending Host ByRef recoveries after callback = %d, want 0", pending)
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("restored Host value = %d, want 11", got)
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("retry final lease Close after Host recovery: %v", err)
	}
	if !lease.closed || lease.closing || !instance.isDisposed() {
		t.Fatalf("final lifecycle: lease closed=%v closing=%v disposed=%v, want true/false/true",
			lease.closed, lease.closing, instance.isDisposed())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after final disposal = %d, want 1", terminateCalls)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent final lease Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Close = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
