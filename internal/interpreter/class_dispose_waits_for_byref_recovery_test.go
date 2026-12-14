package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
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
		// The fixture task is already marked Failed with a write error, so the
		// attempt that produced it has been consumed.
		attempts: 1,
		failOnce: writeFailure,
		value:    runtime.Long(99),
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
		t.Fatalf("Host restore attempts = %d, want 2 (the failed attempt that created the task, plus one successful retry)", reference.attempts)
	}
}


type blockingDisposeRecoveryReference struct {
	entered chan struct{}
	resume chan struct{}
	value runtime.Variant
}

func (r *blockingDisposeRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingDisposeRecoveryReference) Write(value runtime.Variant) error {
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

func TestClassDisposeDoesNotRaceActiveHostByRefRecovery(t *testing.T) {
	reference := &blockingDisposeRecoveryReference{
		entered: make(chan struct{}),
		resume: make(chan struct{}),
		value: runtime.Long(99),
	}
	fields := NewEnvironment()
	if err := fields.Declare("sentinel", runtime.Long(42), false); err != nil {
		t.Fatalf("declare field: %v", err)
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ActiveRecoveryDisposeProbe"}},
		fields: fields,
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 7,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(11),
			status: HostByRefCompensationFailed,
			lastError: "initial restore failed",
			failureKind: HostByRefCompensationFailureWriteError,
		}},
		nextByRefRecoveryID: 7,
	}

	retryDone := make(chan error, 1)
	go func() {
		retryDone <- instance.RetryHostByRefCompensationTask(7)
	}()
	select {
	case <-reference.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("ByRef recovery did not enter the blocking Host callback")
	}

	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("Dispose during active recovery = %v, want ErrClassInstanceByRefRecoveryInProgress", err)
	}
	if instance.disposed || instance.fields != fields {
		t.Fatalf("Dispose crossed active recovery barrier: disposed=%v fieldsRetained=%v", instance.disposed, instance.fields == fields)
	}
	if got := instance.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("pending recovery count during active callback = %d, want 1", got)
	}

	close(reference.resume)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("finish ByRef recovery: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ByRef recovery did not finish after Host callback resumed")
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("Host value after active recovery = %d, want 11", got)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("Dispose after active recovery: %v", err)
	}
	if !instance.disposed || instance.fields != nil {
		t.Fatalf("final disposal state: disposed=%v fieldsNil=%v, want true/true", instance.disposed, instance.fields == nil)
	}
}


func TestClassTerminateByRefRecoveryKeepsInstanceRegisteredUntilRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var instance *classInstance
	reference := &disposeRecoveryProbeReference{value: runtime.Long(99)}
	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("EnqueueByRefRecoveryDuringTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		instance.byRefRecoveryMu.Lock()
		id := instance.nextHostByRefRecoveryIDLocked()
		instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id, argumentIndex: 0, reference: reference,
			original: runtime.Long(7), status: HostByRefCompensationPending,
		})
		instance.byRefRecoveryMu.Unlock()
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminateEnqueuesByRefRecovery",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Class_Terminate",
			Body: parseStatementsForContext("EnqueueByRefRecoveryDuringTerminate()"),
		}},
	}); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New TerminateEnqueuesByRefRecovery"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("get class object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object type = %T, want *classInstance", object)
	}

	firstErr := ctx.ReleaseObject(value)
	if !errors.Is(firstErr, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("first ReleaseObject error = %v, want pending ByRef recovery barrier", firstErr)
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while Class_Terminate left a ByRef recovery task")
	}
	if instance.PendingHostByRefCompensations() != 1 {
		t.Fatalf("pending recovery tasks after first release = %d, want 1", instance.PendingHostByRefCompensations())
	}
	if terminateCalls != 1 || !instance.terminationDone {
		t.Fatalf("termination calls/done = %d/%v, want 1/true", terminateCalls, instance.terminationDone)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry retained ByRef recovery: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 7 {
		t.Fatalf("Host value after recovery = %d, want 7", got)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("retry ReleaseObject after recovery: %v", err)
	}
	if !instance.disposed || instance.PendingHostByRefCompensations() != 0 {
		t.Fatalf("final instance state: disposed=%v pending=%d, want true/0", instance.disposed, instance.PendingHostByRefCompensations())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate replayed during disposal retry: %d calls, want exactly 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after disposal: %v", err)
	}
}


func TestClassDisposeWaitsForRecoveryLeaseReleaseWithoutRepeatingRestore(t *testing.T) {
	releaseFailure := errors.New("temporary class recovery lease release failure")
	reference := &releaseRetryRecoveryReference{
		value: runtime.Long(900),
		releaseFailure: releaseFailure,
	}
	fields := NewEnvironment()
	if err := fields.Declare("sentinel", runtime.Long(42), false); err != nil {
		t.Fatalf("declare field: %v", err)
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryLeaseDisposeBarrier"}},
		fields: fields,
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(17),
			status: HostByRefCompensationFailed,
			failureKind: HostByRefCompensationFailureWriteError,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	if err := instance.RetryHostByRefCompensationTask(1); !errors.Is(err, releaseFailure) {
		t.Fatalf("first recovery attempt = %v, want recovery lease release failure", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || !tasks[0].RestoreCompleted || !tasks[0].RecoveryLeaseHeld {
		t.Fatalf("recovery state after failed release = %+v, want completed restore with held lease", tasks)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 1 {
		t.Fatalf("first recovery counts = acquire/write/release %d/%d/%d, want 1/1/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after restore = %d, want 17", got)
	}

	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("dispose with held recovery lease = %v, want pending recovery barrier", err)
	}
	if instance.disposed || instance.fields != fields {
		t.Fatalf("dispose crossed held-lease barrier: disposed=%v fieldsRetained=%v",
			instance.disposed, instance.fields == fields)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry retained recovery lease: %v", err)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 2 {
		t.Fatalf("lease-only retry counts = acquire/write/release %d/%d/%d, want 1/1/2",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose after recovery lease release: %v", err)
	}
	if !instance.disposed || instance.fields != nil {
		t.Fatalf("final disposal state: disposed=%v fieldsNil=%v, want true/true",
			instance.disposed, instance.fields == nil)
	}
}
