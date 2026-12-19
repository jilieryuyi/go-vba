package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Source: internal/interpreter/context_close_active_byref_recovery_test.go
type contextCloseBlockingByRefReference struct {
	entered chan struct{}
	resume  chan struct{}
	value   runtime.Variant
}

func (r *contextCloseBlockingByRefReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextCloseBlockingByRefReference) Write(value runtime.Variant) error {
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

func TestContextCloseRetainsClassWhileHostByRefRecoveryIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordContextCloseRecoveryTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseRecoveryProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordContextCloseRecoveryTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseRecoveryProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	reference := &contextCloseBlockingByRefReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(99),
	}
	instance.byRefRecoveryMu.Lock()
	taskID := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id: taskID, argumentIndex: 0, reference: reference,
		original: runtime.Long(11), status: HostByRefCompensationPending,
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

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("Context.Close during active Host recovery = %v, want ErrClassInstanceByRefRecoveryInProgress", closeErr)
	}
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("Context.Close error = %v, want ErrClassInstanceCleanupPending", closeErr)
	}
	if ctx.closed {
		t.Fatal("EvaluationContext marked closed while class recovery was active")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered class instances after blocked Close = %d, want 1", got)
	}
	if instance.fields == nil || instance.isDisposed() {
		t.Fatal("Context.Close tore down the class instance during Host recovery")
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls during active recovery = %d, want 0", terminateCalls)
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
		t.Fatalf("pending Host ByRef recoveries after retry = %d, want 0", pending)
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("Host value after recovery = %d, want 11", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after Host recovery: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final context/class state: contextClosed=%v registered=%d disposed=%v, want true/0/true",
			ctx.closed, ctx.classInstanceCount(), instance.isDisposed())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after final Context.Close = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Context.Close = %d, want 1", terminateCalls)
	}
}

// Source: internal/interpreter/context_close_active_class_invocation_test.go
func TestEvaluationContextCloseRetainsClassWhileInvocationLeaseIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseActiveInvocation",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseActiveInvocation"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("begin active invocation: %v", err)
	}
	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(closeErr, ErrClassInstanceInvocationsInProgress) {
		instance.endInvocation()
		t.Fatalf("Close with active invocation = %v, want class cleanup pending and active invocation errors", closeErr)
	}
	if ctx.closed || !ctx.closing {
		instance.endInvocation()
		t.Fatalf("context state after blocked close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() {
		instance.endInvocation()
		t.Fatal("Close disposed a class instance while an invocation lease was active")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		instance.endInvocation()
		t.Fatalf("registered class instances after blocked close = %d, want 1", got)
	}
	if err := ctx.ensureOpen(); !errors.Is(err, ErrEvaluationContextClosed) {
		instance.endInvocation()
		t.Fatalf("context admission after teardown began = %v, want ErrEvaluationContextClosed", err)
	}

	instance.endInvocation()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retry after invocation exits: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context state after successful retry: closed=%t closing=%t, want true/false", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after successful Close = %d, want 0", got)
	}
}

// Source: internal/interpreter/context_close_active_with_events_binding_test.go
func TestContextCloseRetainsClassWhileWithEventsBindingPreparationIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordWithEventsBindingTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseWithEventsBindingProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordWithEventsBindingTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseWithEventsBindingProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	releaseBinding, err := instance.beginWithEventsBinding("source")
	if err != nil {
		t.Fatalf("begin WithEvents binding reservation: %v", err)
	}
	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(closeErr, ErrClassInstanceDisposalInProgress) {
		releaseBinding()
		t.Fatalf("Context.Close during WithEvents binding preparation = %v, want cleanup-pending and disposal-in-progress errors", closeErr)
	}
	if ctx.closed || !ctx.closing {
		releaseBinding()
		t.Fatalf("context state after blocked Close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() || instance.fields == nil {
		releaseBinding()
		t.Fatal("Context.Close disposed the instance while WithEvents subscription preparation was active")
	}
	if terminateCalls != 0 {
		releaseBinding()
		t.Fatalf("Class_Terminate calls during binding preparation = %d, want 0", terminateCalls)
	}
	instance.withEventsMu.Lock()
	pins := instance.withEventsCommits
	instance.withEventsMu.Unlock()
	if pins != 1 {
		releaseBinding()
		t.Fatalf("WithEvents lifecycle pins during preparation = %d, want 1", pins)
	}
	if err := instance.beginInvocation(); !errors.Is(err, ErrObjectDisposed) {
		releaseBinding()
		t.Fatalf("new external invocation after Context.Close began = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.beginWithEventsBinding("another-source"); !errors.Is(err, ErrObjectDisposed) {
		releaseBinding()
		t.Fatalf("new WithEvents binding after Context.Close began = %v, want ErrObjectDisposed", err)
	}

	releaseBinding()
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after binding preparation drains: %v", err)
	}
	if !ctx.closed || !ctx.closedState.Load() || ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final context/class state: contextClosed=%v atomicClosed=%v registered=%d disposed=%v, want true/true/0/true",
			ctx.closed, ctx.closedState.Load(), ctx.classInstanceCount(), instance.isDisposed())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after final Context.Close = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Context.Close = %d, want 1", terminateCalls)
	}
}

// Source: internal/interpreter/context_close_active_with_events_commit_test.go
func TestContextCloseRetainsClassWhileWithEventsCommitIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordWithEventsCommitTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseWithEventsCommitProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordWithEventsCommitTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseWithEventsCommitProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	releaseBinding, err := instance.beginWithEventsBinding("source")
	if err != nil {
		t.Fatalf("begin WithEvents binding reservation: %v", err)
	}
	if err := instance.beginWithEventsCommit(); err != nil {
		releaseBinding()
		t.Fatalf("begin WithEvents commit pin: %v", err)
	}
	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(closeErr, ErrClassInstanceDisposalInProgress) {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("Context.Close during WithEvents commit = %v, want class cleanup pending and disposal-in-progress errors", closeErr)
	}
	if ctx.closed || !ctx.closing {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("context state after blocked Close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() || instance.fields == nil {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatal("Context.Close disposed the instance while a WithEvents commit was active")
	}
	if terminateCalls != 0 {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("Class_Terminate calls during WithEvents commit = %d, want 0", terminateCalls)
	}
	instance.withEventsMu.Lock()
	commits := instance.withEventsCommits
	instance.withEventsMu.Unlock()
	if commits != 2 {
		instance.endWithEventsCommit()
		t.Fatalf("WithEvents commit pins after blocked Close = %d, want 2", commits)
	}
	// A failed Close leaves the context in closing state while the instance's
	// per-attempt disposing flag is reset. That must not reopen external entry.
	if err := instance.beginInvocation(); !errors.Is(err, ErrObjectDisposed) {
		instance.endWithEventsCommit()
		t.Fatalf("new external invocation after Close began = %v, want ErrObjectDisposed", err)
	}
	if err := instance.beginWithEventsCommit(); !errors.Is(err, ErrObjectDisposed) {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("new WithEvents commit after Close began = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.beginWithEventsBinding("another-source"); !errors.Is(err, ErrObjectDisposed) {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("new WithEvents binding after Close began = %v, want ErrObjectDisposed", err)
	}

	instance.endWithEventsCommit()
	releaseBinding()
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after WithEvents commit: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final context/class state: contextClosed=%v registered=%d disposed=%v, want true/0/true",
			ctx.closed, ctx.classInstanceCount(), instance.isDisposed())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after final Context.Close = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Context.Close = %d, want 1", terminateCalls)
	}
}

// Source: internal/interpreter/context_close_admission_rollback_test.go
func TestContextCloseRejectedPreflightRestoresFreshAdmission(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.executeDepth = 1

	if err := ctx.Close(); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("Close during execution = %v, want ErrResetDuringExecution", err)
	}
	if ctx.closingState.Load() {
		t.Fatal("rejected first Close left operation admission sealed")
	}
	if ctx.closedState.Load() {
		t.Fatal("rejected first Close marked the context closed")
	}

	release, err := ctx.beginOperation()
	if err != nil {
		t.Fatalf("operation admission after rejected first Close: %v", err)
	}
	release()
	ctx.executeDepth = 0

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after execution completed: %v", err)
	}
}

func TestContextCloseRejectedPreflightPreservesRetryableClosingState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.operationMu.Lock()
	ctx.closing = true
	ctx.closingState.Store(true)
	ctx.operationMu.Unlock()
	ctx.executeDepth = 1

	if err := ctx.Close(); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("retry Close during execution = %v, want ErrResetDuringExecution", err)
	}
	if !ctx.closingState.Load() {
		t.Fatal("rejected retry Close reopened a context whose teardown had already started")
	}

	if release, err := ctx.beginOperation(); !errors.Is(err, ErrEvaluationContextClosed) {
		if err == nil {
			release()
		}
		t.Fatalf("operation admission during retryable teardown = %v, want ErrEvaluationContextClosed", err)
	}
	ctx.executeDepth = 0
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after execution completed: %v", err)
	}
}

// Source: internal/interpreter/context_close_byref_recovery_retry_test.go
type contextCloseByRefRecoveryReference struct {
	value runtime.Variant
	attempts int
	failure error
}

func (r *contextCloseByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextCloseByRefRecoveryReference) Write(value runtime.Variant) error {
	r.attempts++
	if r.attempts == 1 && r.failure != nil {
		return r.failure
	}
	r.value = value.Clone()
	return nil
}

func TestContextCloseRetainsClassTerminateByRefRecoveryForContextRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	recoveryFailure := errors.New("Host destination unavailable during Close")
	reference := &contextCloseByRefRecoveryReference{
		value: runtime.Long(99),
		failure: recoveryFailure,
	}
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("EnqueueCloseByRefRecovery", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		// Resolve the terminating instance through its active Class_Terminate receiver.
		value := ctx.currentObject
		object, err := value.Object()
		if err != nil {
			return runtime.Empty(), err
		}
		instance, ok := object.(*classInstance)
		if !ok {
			return runtime.Empty(), errors.New("active Class_Terminate receiver is not a class instance")
		}
		instance.byRefRecoveryMu.Lock()
		id := instance.nextHostByRefRecoveryIDLocked()
		instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(7),
			status: HostByRefCompensationPending,
		})
		instance.byRefRecoveryMu.Unlock()
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseByRefRecovery",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Class_Terminate",
			Body: parseStatementsForContext("EnqueueCloseByRefRecovery()"),
		}},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseByRefRecovery")); err != nil {
		t.Fatalf("construct class: %v", err)
	}

	firstCloseErr := ctx.Close()
	if !errors.Is(firstCloseErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want class cleanup pending", firstCloseErr)
	}
	if !ctx.closing || ctx.closed {
		t.Fatalf("context state after blocked Close: closing=%v closed=%v, want true/false", ctx.closing, ctx.closed)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls = %d, want exactly one", terminateCalls)
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 1 || stats.Queue.Total != 1 {
		t.Fatalf("recovery stats after Close = %+v, want one retained task", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, recoveryFailure) {
		t.Fatalf("context-level recovery retry = %v, want Host write failure", err)
	}
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 1 || stats.Queue.Total != 1 || stats.Queue.Failed != 1 {
		t.Fatalf("stats after failed context retry = %+v, want failed task retained", stats)
	}
	if got, _ := reference.value.Int64(); got != 99 {
		t.Fatalf("Host value after failed restore = %d, want unchanged 99", got)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("second context-level recovery retry: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 7 {
		t.Fatalf("Host value after successful restore = %d, want 7", got)
	}
	if stats := ctx.HostByRefRecoveryStats(); stats.Queue.Total != 0 {
		t.Fatalf("recovery stats after successful retry = %+v, want empty queue", stats)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after Host ByRef recovery: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 {
		t.Fatalf("final context state: closed=%v registered=%d, want true/0", ctx.closed, ctx.classInstanceCount())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate replayed during recovery/Close retries: %d calls", terminateCalls)
	}
	if reference.attempts != 2 {
		t.Fatalf("Host restore attempts = %d, want exactly 2", reference.attempts)
	}
}

// Source: internal/interpreter/context_close_class_cycle_static_dependency_test.go
// Context teardown must not advance to module Static storage while a mutually
// owned Class cycle still has a failed resource release. The module parent is
// also retained until the cycle is fully disposed.
func TestEvaluationContextCloseBlocksModuleStaticUntilClassCycleRetrySucceeds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "CycleDependencyModule"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["cycledependencymodule"] = module

	staticState := &cyclingStaticReleaseState{}
	staticEnvironment := NewChildEnvironment(moduleVariables)
	if err := staticEnvironment.Declare("resource", runtime.ObjectValue(&cyclingStaticReleaseObject{state: staticState}), false); err != nil {
		t.Fatalf("declare module Static resource: %v", err)
	}
	module.staticLocals["worker"] = staticEnvironment

	var terminateA, terminateB atomic.Int32
	for _, item := range []struct {
		name string
		counter *atomic.Int32
	}{
		{name: "ContextCycleA", counter: &terminateA},
		{name: "ContextCycleB", counter: &terminateB},
	} {
		counter := item.counter
		if err := ctx.RegisterBuiltinFunction("Record"+item.name+"Terminate", func([]runtime.Variant) (runtime.Variant, error) {
			counter.Add(1)
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s marker: %v", item.name, err)
		}
	}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	for _, item := range []struct{name, marker string}{
		{name: "ContextCycleA", marker: "RecordContextCycleATerminate"},
		{name: "ContextCycleB", marker: "RecordContextCycleBTerminate"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mPeer", Type: objectType}, {Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext(item.marker+"()")},
			},
		}); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}

	valueA, err := ctx.Evaluate(parseExpressionForContext("New ContextCycleA"))
	if err != nil { t.Fatalf("construct A: %v", err) }
	valueB, err := ctx.Evaluate(parseExpressionForContext("New ContextCycleB"))
	if err != nil { t.Fatalf("construct B: %v", err) }
	rawA, err := valueA.Object()
	if err != nil { t.Fatalf("read A: %v", err) }
	rawB, err := valueB.Object()
	if err != nil { t.Fatalf("read B: %v", err) }
	instanceA, instanceB := rawA.(*classInstance), rawB.(*classInstance)
	if err := instanceA.fields.Assign("mPeer", runtime.ObjectValue(instanceB), ast.SetAssignment); err != nil {
		t.Fatalf("link A to B: %v", err)
	}
	if err := instanceB.fields.Assign("mPeer", runtime.ObjectValue(instanceA), ast.SetAssignment); err != nil {
		t.Fatalf("link B to A: %v", err)
	}
	failingState := &cyclicClassReleaseState{}
	failingState.alwaysFail.Store(true)
	if err := instanceA.fields.Assign("mResource", runtime.ObjectValue(&cyclicClassReleaseObject{state: failingState}), ast.SetAssignment); err != nil {
		t.Fatalf("assign failing resource: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Context.Close = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if instanceA.isDisposed() {
		t.Fatal("A was marked disposed while its resource release remained pending")
	}
	if staticEnvironment.closed || moduleVariables.closed {
		t.Fatalf("Static dependency closed before Class cycle retry: Static=%v module parent=%v", staticEnvironment.closed, moduleVariables.closed)
	}
	if staticState.closes.Load() != 0 {
		t.Fatalf("module Static resource Close attempts during blocked pass = %d, want 0", staticState.closes.Load())
	}
	// The cycle resource keeps failing through the first Close pass, so nothing
	// dependent on it may be released yet.
	if failingState.closes.Load() != 2 {
		t.Fatalf("cycle resource Close attempts after first pass = %d, want 2", failingState.closes.Load())
	}
	// The retry now succeeds, so the whole remaining teardown can finish.
	failingState.alwaysFail.Store(false)
	if terminateA.Load() != 1 || terminateB.Load() != 1 {
		t.Fatalf("Class_Terminate counts after first pass: A=%d B=%d, want 1/1", terminateA.Load(), terminateB.Load())
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after cycle resource recovers: %v", err)
	}
	if !instanceA.isDisposed() || !instanceB.isDisposed() {
		t.Fatalf("cycle instances after retry: A disposed=%v B disposed=%v", instanceA.isDisposed(), instanceB.isDisposed())
	}
	if failingState.closes.Load() != 3 {
		t.Fatalf("cycle resource Close attempts after retry = %d, want 3", failingState.closes.Load())
	}
	if staticState.closes.Load() != 1 || !staticEnvironment.closed {
		t.Fatalf("module Static cleanup after retry: Close calls=%d closed=%v, want 1/true", staticState.closes.Load(), staticEnvironment.closed)
	}
	if !moduleVariables.closed || !ctx.closed {
		t.Fatalf("final teardown state: module parent=%v context=%v, want true/true", moduleVariables.closed, ctx.closed)
	}
	if terminateA.Load() != 1 || terminateB.Load() != 1 {
		t.Fatalf("Class_Terminate replayed during retry: A=%d B=%d", terminateA.Load(), terminateB.Load())
	}
}

// Source: internal/interpreter/context_close_class_disposal_interleave_test.go
type contextCloseInterleaveState struct {
	attempts atomic.Int32
	entered  chan struct{}
	resume   chan struct{}
}

type contextCloseInterleaveObject struct {
	state *contextCloseInterleaveState
}

func (o *contextCloseInterleaveObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextCloseInterleaveObject{state: o.state}, nil
}

func (o *contextCloseInterleaveObject) Close() error {
	if o.state.attempts.Add(1) == 1 {
		close(o.state.entered)
		<-o.state.resume
	}
	return nil
}

func TestEvaluationContextCloseDuringClassDisposalRetainsInstanceForRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "ContextCloseInterleaveProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mResource", Type: objectType}}},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseInterleaveProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	state := &contextCloseInterleaveState{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	if err := instance.fields.Assign("mResource", runtime.ObjectValue(&contextCloseInterleaveObject{state: state}), ast.SetAssignment); err != nil {
		t.Fatalf("assign blocking resource: %v", err)
	}

	releaseDone := make(chan error, 1)
	go func() {
		releaseDone <- ctx.ReleaseObject(value)
	}()
	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("explicit disposal did not enter the blocking field callback")
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) {
		close(state.resume)
		t.Fatalf("EvaluationContext.Close during disposal = %v, want ErrClassInstanceCleanupPending", closeErr)
	}
	if instance.isDisposed() {
		close(state.resume)
		t.Fatal("context Close marked the instance disposed while its callback was blocked")
	}
	if got := len(ctx.classInstances); got != 1 {
		close(state.resume)
		t.Fatalf("registered instances during blocked disposal = %d, want 1", got)
	}
	diagnostics := ctx.CleanupDiagnostics()
	var foundClassParentEdge bool
	for _, edge := range diagnostics.DependencyEdges {
		if edge.DependentOwner == "context:class-instance" && edge.PrerequisiteOwner == cleanupOwnerEnvironment {
			foundClassParentEdge = true
			break
		}
	}
	if !foundClassParentEdge {
		close(state.resume)
		t.Fatalf("blocked Class disposal should retain its project Environment dependency: %+v", diagnostics.DependencyEdges)
	}

	close(state.resume)
	select {
	case err := <-releaseDone:
		if err != nil {
			t.Fatalf("finish explicit disposal: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("explicit disposal did not finish after callback resumed")
	}
	if !instance.isDisposed() {
		t.Fatal("instance was not disposed after explicit cleanup completed")
	}
	if got := len(ctx.classInstances); got != 0 {
		t.Fatalf("registered instances after disposal = %d, want 0", got)
	}
	for _, edge := range ctx.CleanupDiagnostics().DependencyEdges {
		if edge.DependentOwner == "context:class-instance" {
			t.Fatalf("disposed Class left a pending dependency edge: %+v", edge)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry EvaluationContext.Close after instance disposal: %v", err)
	}
	if got := state.attempts.Load(); got != 1 {
		t.Fatalf("resource Close attempts = %d, want exactly 1", got)
	}
}

// Source: internal/interpreter/context_close_class_terminate_spawn_test.go
func TestEvaluationContextCloseRejectsInstanceCreationDuringClassTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var creationErr error
	spawnCalls := 0

	if err := ctx.RegisterBuiltinFunction("TrySpawnClassDuringTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		spawnCalls++
		_, creationErr = ctx.Evaluate(parseExpressionForContext("New LateCloseInstance"))
		return runtime.Empty(), creationErr
	}); err != nil {
		t.Fatalf("register spawn callback: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "SpawnerClass", body: "TrySpawnClassDuringTerminate()"},
		{name: "LateCloseInstance", body: ""},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.body),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}
	spawner, err := ctx.Evaluate(parseExpressionForContext("New SpawnerClass"))
	if err != nil {
		t.Fatalf("construct spawner: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrEvaluationContextClosed) {
		t.Fatalf("first Close error = %v, want ErrEvaluationContextClosed from rejected construction", firstErr)
	}
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("first Close error = %v, want ErrClassTerminateFailed", firstErr)
	}
	if spawnCalls != 1 {
		t.Fatalf("spawn callback calls = %d, want 1", spawnCalls)
	}
	if !errors.Is(creationErr, ErrEvaluationContextClosed) {
		t.Fatalf("construction during Close error = %v, want ErrEvaluationContextClosed", creationErr)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after rejected construction = %d, want 0", got)
	}
	if ctx.closed {
		t.Fatal("context closed despite preserving the Class_Terminate diagnostic")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after one-shot Class_Terminate rejection: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context did not close after retry")
	}
	if spawnCalls != 1 {
		t.Fatalf("Class_Terminate replayed on retry: spawn calls=%d", spawnCalls)
	}
	if err := ctx.ReleaseObject(spawner); err != nil {
		t.Fatalf("release disposed spawner: %v", err)
	}
}

// Source: internal/interpreter/context_close_compensation_admission_test.go
func TestContextAdmitsHostByRefCompensationRetryBetweenCloseAttempts(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseErr := errors.New("transient transaction cleanup failure")
	calls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			return releaseErr
		}
		return nil
	}); err != nil {
		t.Fatalf("retain cleanup: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, releaseErr) {
		t.Fatalf("first Context.Close = %v, want cleanup failure", err)
	}
	if ctx.closeActive.Load() || !ctx.closingState.Load() {
		t.Fatalf("state between Close attempts: active=%t closing=%t, want false/true",
			ctx.closeActive.Load(), ctx.closingState.Load())
	}

	// A failed Close leaves the context closing but not closed. Host ByRef
	// recovery must stay admissible: Close never retries compensations itself,
	// so this call is the only way to clear the barrier keeping the context
	// from finishing teardown.
	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("RetryHostByRefCompensations between Close attempts = %v, want admission", err)
	}
	if calls != 1 {
		t.Fatalf("cleanup calls after compensation retry = %d, want 1", calls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if calls != 2 {
		t.Fatalf("cleanup calls after Close retry = %d, want 2", calls)
	}
}

// Source: internal/interpreter/context_close_concurrent_admission_test.go
func TestConcurrentContextCloseHasSingleTeardownOwner(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	closeResult := make(chan error, 1)
	cleanupCalls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		cleanupCalls++
		close(entered)
		<-release
		return nil
	}); err != nil {
		t.Fatalf("retain blocking cleanup: %v", err)
	}

	go func() {
		closeResult <- ctx.Close()
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("first Context.Close did not enter its cleanup callback")
	}

	if !ctx.closingState.Load() || ctx.closedState.Load() {
		close(release)
		t.Fatalf("context state during teardown: closing=%t closed=%t, want closing=true closed=false",
			ctx.closingState.Load(), ctx.closedState.Load())
	}

	// Keep the owner inside its callback while a burst of independent callers
	// attempts to enter Close. Every contender must be rejected before it can
	// detach or drain the same cleanup queue.
	const contenders = 32
	start := make(chan struct{})
	results := make(chan error, contenders)
	var ready sync.WaitGroup
	ready.Add(contenders)
	for i := 0; i < contenders; i++ {
		go func() {
			ready.Done()
			<-start
			results <- ctx.Close()
		}()
	}
	ready.Wait()
	close(start)
	for i := 0; i < contenders; i++ {
		select {
		case err := <-results:
			if !errors.Is(err, ErrEvaluationContextCloseReentrant) {
				close(release)
				t.Fatalf("concurrent Context.Close = %v, want ErrEvaluationContextCloseReentrant", err)
			}
		case <-time.After(5 * time.Second):
			close(release)
			t.Fatal("concurrent Context.Close contender did not return")
		}
	}

	close(release)
	select {
	case err := <-closeResult:
		if err != nil {
			t.Fatalf("first Context.Close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first Context.Close did not finish after cleanup callback was released")
	}

	if cleanupCalls != 1 {
		t.Fatalf("cleanup callback calls = %d, want exactly 1", cleanupCalls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() {
		t.Fatalf("context completion state: closing=%t closed=%t, want closing=false closed=true",
			ctx.closingState.Load(), ctx.closedState.Load())
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after completion = %v, want nil", err)
	}
	if cleanupCalls != 1 {
		t.Fatalf("cleanup callback calls after idempotent Close = %d, want exactly 1", cleanupCalls)
	}
}

func TestContextRejectsCleanupRetentionFromCloseCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var lateCleanupCalls int
	var admissionErr error

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		admissionErr = ctx.RetainHostArgumentTransactionCleanup(func() error {
			lateCleanupCalls++
			return nil
		})
		return nil
	}); err != nil {
		t.Fatalf("retain original cleanup: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close: %v", err)
	}
	if !errors.Is(admissionErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("cleanup retention from active Close callback = %v, want ErrEvaluationContextCloseReentrant", admissionErr)
	}
	if lateCleanupCalls != 0 {
		t.Fatalf("late cleanup calls = %d, want 0; rejected work must remain caller-owned", lateCleanupCalls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() {
		t.Fatalf("context state after Close: closing=%t closed=%t, want false/true",
			ctx.closingState.Load(), ctx.closedState.Load())
	}
}

// Source: internal/interpreter/context_close_cross_instance_dual_pending_cleanup_test.go
type crossInstanceDualPendingState struct {
	context *EvaluationContext
	owner *classInstance
	target runtime.Variant
	ownerTriggerCalls int
	targetReleaseCalls int
	targetReleaseErr error
	targetResourceCloseCalls int
	lateCleanupCloseCalls int
	ownerTerminateCalls int
	targetTerminateCalls int
	targetFailure error
	lateCleanupFailure error
}

type crossInstanceDualPendingObject struct {
	state *crossInstanceDualPendingState
	kind string
}

func (o *crossInstanceDualPendingObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &crossInstanceDualPendingObject{state: o.state, kind: o.kind}, nil
}

func (o *crossInstanceDualPendingObject) Close() error {
	switch o.kind {
	case "owner-trigger":
		o.state.ownerTriggerCalls++
		if o.state.ownerTriggerCalls == 1 {
			o.state.targetReleaseCalls++
			o.state.targetReleaseErr = o.state.context.ReleaseObject(o.state.target)
		}
	case "target-resource":
		o.state.targetResourceCloseCalls++
		if o.state.targetResourceCloseCalls == 1 {
			// Transfer a real owned obligation to the owner's field scope, then
			// fail so this target resource stays un-released for a later pass.
			// The snapshot must own a reference: releasing a plain Host object
			// value is a no-op, so it would never become a retryable obligation.
			snapshot, err := acquireOwnedObjectReference(&crossInstanceDualPendingObject{state: o.state, kind: "late-owner-cleanup"})
			if err != nil {
				return err
			}
			if err := o.state.owner.fields.retainLValueSnapshotFromCleanup(snapshot, nil); err != nil {
				return err
			}
			return o.state.targetFailure
		}
		if o.state.targetResourceCloseCalls == 2 {
			return o.state.targetFailure
		}
	case "late-owner-cleanup":
		o.state.lateCleanupCloseCalls++
		if o.state.lateCleanupCloseCalls == 1 {
			return o.state.lateCleanupFailure
		}
	}
	return nil
}

func TestEvaluationContextCloseRetainsBothCrossInstanceCleanupObligationsAfterCallbackFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &crossInstanceDualPendingState{
		context: ctx,
		targetFailure: errors.New("target resource failed after owner cleanup handoff"),
		lateCleanupFailure: errors.New("owner field cleanup failed after handoff"),
	}

	for _, item := range []struct {
		name string
		counter *int
	}{
		{name: "MarkDualPendingOwnerTerminate", counter: &state.ownerTerminateCalls},
		{name: "MarkDualPendingTargetTerminate", counter: &state.targetTerminateCalls},
	} {
		counter := item.counter
		if err := ctx.RegisterBuiltinFunction(item.name, func([]runtime.Variant) (runtime.Variant, error) {
			(*counter)++
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	for _, item := range []struct{ name, marker string }{
		{name: "DualPendingTarget", marker: "MarkDualPendingTargetTerminate"},
		{name: "DualPendingOwner", marker: "MarkDualPendingOwnerTerminate"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name, Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext(item.marker + "()")},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	target, err := ctx.Evaluate(parseExpressionForContext("New DualPendingTarget"))
	if err != nil { t.Fatalf("construct target: %v", err) }
	state.target = target
	ownerValue, err := ctx.Evaluate(parseExpressionForContext("New DualPendingOwner"))
	if err != nil { t.Fatalf("construct owner: %v", err) }
	targetObject, err := target.Object()
	if err != nil { t.Fatalf("read target object: %v", err) }
	ownerObject, err := ownerValue.Object()
	if err != nil { t.Fatalf("read owner object: %v", err) }
	targetInstance := targetObject.(*classInstance)
	ownerInstance := ownerObject.(*classInstance)
	state.owner = ownerInstance
	ownerFields := ownerInstance.fields

	if err := targetInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceDualPendingObject{state: state, kind: "target-resource"}), ast.SetAssignment); err != nil {
		t.Fatalf("assign target resource: %v", err)
	}
	if err := ownerInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceDualPendingObject{state: state, kind: "owner-trigger"}), ast.SetAssignment); err != nil {
		t.Fatalf("assign owner trigger: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want pending instance cleanup: %v", firstErr, ErrClassInstanceCleanupPending)
	}
	if !errors.Is(state.targetReleaseErr, state.targetFailure) {
		t.Fatalf("nested target ReleaseObject error = %v, want original target resource failure", state.targetReleaseErr)
	}
	if targetInstance.isDisposed() {
		t.Fatal("target marked disposed despite failed resource release")
	}
	if ownerInstance.isDisposed() {
		t.Fatal("owner marked disposed despite callback-enqueued cleanup")
	}
	if ownerFields != nil && ownerFields.closeComplete.Load() {
		t.Fatal("owner field scope marked complete despite callback-enqueued cleanup")
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 ||
		state.targetResourceCloseCalls != 2 || state.lateCleanupCloseCalls != 1 {
		t.Fatalf("first Close callbacks: trigger=%d nestedRelease=%d targetResource=%d lateOwner=%d, want 1/1/2/1",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls, state.lateCleanupCloseCalls)
	}
	if state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("Class_Terminate counts owner=%d target=%d, want 1/1", state.ownerTerminateCalls, state.targetTerminateCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain both retained obligations: %v", err)
	}
	if !ownerInstance.isDisposed() || !targetInstance.isDisposed() || !ctx.closed {
		t.Fatalf("final lifecycle owner=%v target=%v context=%v, want all closed",
			ownerInstance.isDisposed(), targetInstance.isDisposed(), ctx.closed)
	}
	if state.lateCleanupCloseCalls != 2 {
		t.Fatalf("late owner cleanup calls=%d, want 2", state.lateCleanupCloseCalls)
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 ||
		state.targetResourceCloseCalls != 3 || state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("completed cleanup replayed: trigger=%d nestedRelease=%d targetResource=%d ownerTerminate=%d targetTerminate=%d (want resource=3)",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls, state.ownerTerminateCalls, state.targetTerminateCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after retry=%d, want 0", got)
	}
}

// Source: internal/interpreter/context_close_cross_instance_field_release_test.go
type contextCloseCrossFieldState struct {
	context *EvaluationContext
	target runtime.Variant
	triggerCloseCalls int
	targetReleaseCalls int
	targetReleaseErr error
	resourceCloseCalls int
	targetTerminateCalls int
	ownerTerminateCalls int
	resourceFailure error
}

type contextCloseCrossFieldObject struct {
	state *contextCloseCrossFieldState
	trigger bool
}

func (o *contextCloseCrossFieldObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextCloseCrossFieldObject{state: o.state, trigger: o.trigger}, nil
}

func (o *contextCloseCrossFieldObject) Close() error {
	if o.trigger {
		o.state.triggerCloseCalls++
		if o.state.triggerCloseCalls == 1 {
			o.state.targetReleaseCalls++
			o.state.targetReleaseErr = o.state.context.ReleaseObject(o.state.target)
		}
		return nil
	}
	o.state.resourceCloseCalls++
	if o.state.resourceCloseCalls == 1 {
		return o.state.resourceFailure
	}
	return nil
}

func TestEvaluationContextCloseRetriesCrossInstanceFieldCleanupAfterReleaseCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &contextCloseCrossFieldState{
		context: ctx,
		resourceFailure: errors.New("target field resource release failed once"),
	}

	for _, item := range []struct {
		name, marker string
		counter *int
	}{
		{name: "FieldReleaseTarget", marker: "MarkFieldTargetTerminate", counter: &state.targetTerminateCalls},
		{name: "FieldReleaseOwner", marker: "MarkFieldOwnerTerminate", counter: &state.ownerTerminateCalls},
	} {
		counter := item.counter
		if err := ctx.RegisterBuiltinFunction(item.marker, func([]runtime.Variant) (runtime.Variant, error) {
			(*counter)++
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s: %v", item.marker, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	for _, item := range []struct {
		name, marker string
	}{
		{name: "FieldReleaseTarget", marker: "MarkFieldTargetTerminate"},
		{name: "FieldReleaseOwner", marker: "MarkFieldOwnerTerminate"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.marker + "()"),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	target, err := ctx.Evaluate(parseExpressionForContext("New FieldReleaseTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	state.target = target
	owner, err := ctx.Evaluate(parseExpressionForContext("New FieldReleaseOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	targetObject, err := target.Object()
	if err != nil {
		t.Fatalf("read target object: %v", err)
	}
	ownerObject, err := owner.Object()
	if err != nil {
		t.Fatalf("read owner object: %v", err)
	}
	targetInstance := targetObject.(*classInstance)
	ownerInstance := ownerObject.(*classInstance)

	if err := targetInstance.fields.Assign("mResource", runtime.ObjectValue(&contextCloseCrossFieldObject{state: state}), ast.SetAssignment); err != nil {
		t.Fatalf("assign target resource: %v", err)
	}
	if err := ownerInstance.fields.Assign("mResource", runtime.ObjectValue(&contextCloseCrossFieldObject{state: state, trigger: true}), ast.SetAssignment); err != nil {
		t.Fatalf("assign owner trigger: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should recover nested target field cleanup from its snapshot: %v", err)
	}
	if !errors.Is(state.targetReleaseErr, state.resourceFailure) {
		t.Fatalf("nested target ReleaseObject error = %v, want original resource release failure", state.targetReleaseErr)
	}
	if state.triggerCloseCalls != 1 || state.targetReleaseCalls != 1 {
		t.Fatalf("owner field callback/release counts = %d/%d, want 1/1", state.triggerCloseCalls, state.targetReleaseCalls)
	}
	if state.resourceCloseCalls != 2 {
		t.Fatalf("target resource Close attempts = %d, want failed nested attempt plus successful snapshot retry (2)", state.resourceCloseCalls)
	}
	if state.targetTerminateCalls != 1 || state.ownerTerminateCalls != 1 {
		t.Fatalf("Class_Terminate calls target=%d owner=%d, want 1/1", state.targetTerminateCalls, state.ownerTerminateCalls)
	}
	if !targetInstance.isDisposed() || !ownerInstance.isDisposed() {
		t.Fatalf("instances not disposed: target=%v owner=%v", targetInstance.isDisposed(), ownerInstance.isDisposed())
	}
	if ctx.classInstanceCount() != 0 || !ctx.closed {
		t.Fatalf("context teardown incomplete: registered=%d closed=%v", ctx.classInstanceCount(), ctx.closed)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if state.triggerCloseCalls != 1 || state.targetReleaseCalls != 1 ||
		state.resourceCloseCalls != 2 || state.targetTerminateCalls != 1 || state.ownerTerminateCalls != 1 {
		t.Fatalf("cleanup replayed after successful Close: trigger=%d nestedRelease=%d resource=%d targetTerminate=%d ownerTerminate=%d",
			state.triggerCloseCalls, state.targetReleaseCalls, state.resourceCloseCalls, state.targetTerminateCalls, state.ownerTerminateCalls)
	}
	if err := ctx.ReleaseObject(owner); err != nil {
		t.Fatalf("release disposed owner: %v", err)
	}
	if err := ctx.ReleaseObject(target); err != nil {
		t.Fatalf("release disposed target: %v", err)
	}
}

// Source: internal/interpreter/context_close_cross_instance_reentrant_lvalue_handoff_test.go
type crossInstanceLValueHandoffState struct {
	context *EvaluationContext
	owner *classInstance
	target runtime.Variant
	ownerTriggerCalls int
	targetReleaseCalls int
	targetReleaseErr error
	targetResourceCloseCalls int
	lateCleanupCloseCalls int
	ownerTerminateCalls int
	targetTerminateCalls int
	lateCleanupFailure error
}

type crossInstanceLValueHandoffObject struct {
	state *crossInstanceLValueHandoffState
	kind string
}

func (o *crossInstanceLValueHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &crossInstanceLValueHandoffObject{state: o.state, kind: o.kind}, nil
}

func (o *crossInstanceLValueHandoffObject) Close() error {
	switch o.kind {
	case "owner-trigger":
		o.state.ownerTriggerCalls++
		if o.state.ownerTriggerCalls == 1 {
			o.state.targetReleaseCalls++
			o.state.targetReleaseErr = o.state.context.ReleaseObject(o.state.target)
		}
	case "target-resource":
		o.state.targetResourceCloseCalls++
		if o.state.targetResourceCloseCalls == 1 {
			// The owner Environment is in its Close callback while the target
			// is being released. Transfer a fresh cleanup obligation into the
			// owner's live queue instead of losing work behind its detached batch.
			// The snapshot must own a reference: releasing a plain Host object
			// value is a no-op, so it would never become a retryable obligation.
			snapshot, err := acquireOwnedObjectReference(&crossInstanceLValueHandoffObject{
				state: o.state,
				kind:  "late-owner-cleanup",
			})
			if err != nil {
				return err
			}
			return o.state.owner.fields.retainLValueSnapshotFromCleanup(snapshot, nil)
		}
	case "late-owner-cleanup":
		o.state.lateCleanupCloseCalls++
		if o.state.lateCleanupCloseCalls == 1 {
			return o.state.lateCleanupFailure
		}
	}
	return nil
}

func TestEvaluationContextCloseRetainsCrossInstanceReentrantEnvironmentCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &crossInstanceLValueHandoffState{
		context:            ctx,
		lateCleanupFailure: errors.New("owner field cleanup failed after handoff"),
	}

	for _, item := range []struct {
		name string
		counter *int
	}{
		{name: "MarkHandoffOwnerTerminate", counter: &state.ownerTerminateCalls},
		{name: "MarkHandoffTargetTerminate", counter: &state.targetTerminateCalls},
	} {
		counter := item.counter
		if err := ctx.RegisterBuiltinFunction(item.name, func([]runtime.Variant) (runtime.Variant, error) {
			(*counter)++
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	for _, item := range []struct {
		name, marker string
	}{
		{name: "CleanupHandoffTarget", marker: "MarkHandoffTargetTerminate"},
		{name: "CleanupHandoffOwner", marker: "MarkHandoffOwnerTerminate"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.marker + "()"),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	target, err := ctx.Evaluate(parseExpressionForContext("New CleanupHandoffTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	state.target = target
	ownerValue, err := ctx.Evaluate(parseExpressionForContext("New CleanupHandoffOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	targetObject, err := target.Object()
	if err != nil {
		t.Fatalf("read target object: %v", err)
	}
	ownerObject, err := ownerValue.Object()
	if err != nil {
		t.Fatalf("read owner object: %v", err)
	}
	targetInstance := targetObject.(*classInstance)
	ownerInstance := ownerObject.(*classInstance)
	state.owner = ownerInstance

	if err := targetInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceLValueHandoffObject{
		state: state,
		kind: "target-resource",
	}), ast.SetAssignment); err != nil {
		t.Fatalf("assign target resource: %v", err)
	}
	if err := ownerInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceLValueHandoffObject{
		state: state,
		kind: "owner-trigger",
	}), ast.SetAssignment); err != nil {
		t.Fatalf("assign owner trigger: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCleanupPending for callback-enqueued owner work", firstErr)
	}
	if state.targetReleaseErr != nil {
		t.Fatalf("nested target ReleaseObject error = %v, want nil", state.targetReleaseErr)
	}
	if !targetInstance.isDisposed() {
		t.Fatal("target instance should finish disposal during owner's release callback")
	}
	if ownerInstance.isDisposed() {
		t.Fatal("owner instance marked disposed while its callback-enqueued cleanup remained")
	}
	if ownerInstance.fields.closeComplete.Load() {
		t.Fatal("owner Environment marked complete despite callback-enqueued cleanup")
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 || state.targetResourceCloseCalls != 1 {
		t.Fatalf("first-pass callbacks: owner=%d nestedRelease=%d targetResource=%d, want 1/1/1",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls)
	}
	if state.lateCleanupCloseCalls != 1 {
		t.Fatalf("late cleanup ran in the detached batch's first pass: calls=%d, want 1", state.lateCleanupCloseCalls)
	}
	if state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("Class_Terminate counts owner=%d target=%d, want 1/1", state.ownerTerminateCalls, state.targetTerminateCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain handed-off owner cleanup: %v", err)
	}
	if !ownerInstance.isDisposed() || !targetInstance.isDisposed() || !ctx.closed {
		t.Fatalf("final lifecycle: owner=%v target=%v context=%v, want all closed",
			ownerInstance.isDisposed(), targetInstance.isDisposed(), ctx.closed)
	}
	if state.lateCleanupCloseCalls != 2 {
		t.Fatalf("late owner cleanup Close calls = %d, want 2", state.lateCleanupCloseCalls)
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 ||
		state.targetResourceCloseCalls != 1 || state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("completed callbacks replayed on retry: owner=%d nestedRelease=%d targetResource=%d ownerTerminate=%d targetTerminate=%d",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls, state.ownerTerminateCalls, state.targetTerminateCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after retry = %d, want 0", got)
	}
}

// Source: internal/interpreter/context_close_cross_instance_terminate_release_test.go
func TestEvaluationContextCloseAllowsClassTerminateToReleaseAnotherSnapshotInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var target runtime.Variant
	targetTerminateCalls := 0
	releaseCalls := 0

	if err := ctx.RegisterBuiltinFunction("RecordTargetTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		targetTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register target terminator: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("ReleaseTargetInstance", func([]runtime.Variant) (runtime.Variant, error) {
		releaseCalls++
		return runtime.Empty(), ctx.ReleaseObject(target)
	}); err != nil {
		t.Fatalf("register cross-instance release: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "CloseTarget", body: "RecordTargetTerminate()"},
		{name: "CloseReleaser", body: "ReleaseTargetInstance()"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.body),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	target, err := ctx.Evaluate(parseExpressionForContext("New CloseTarget"))
	if err != nil {
		t.Fatalf("construct target instance: %v", err)
	}
	releaser, err := ctx.Evaluate(parseExpressionForContext("New CloseReleaser"))
	if err != nil {
		t.Fatalf("construct releaser instance: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close with cross-instance Class_Terminate release: %v", err)
	}
	if targetTerminateCalls != 1 {
		t.Fatalf("target Class_Terminate calls = %d, want exactly one", targetTerminateCalls)
	}
	if releaseCalls != 1 {
		t.Fatalf("cross-instance ReleaseObject calls = %d, want exactly one", releaseCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after Close = %d, want 0", got)
	}
	if !ctx.closed {
		t.Fatal("context did not close after cross-instance release")
	}
	if err := ctx.ReleaseObject(target); err != nil {
		t.Fatalf("releasing already-disposed target should be idempotent: %v", err)
	}
	if err := ctx.ReleaseObject(releaser); err != nil {
		t.Fatalf("releasing already-disposed releaser should be idempotent: %v", err)
	}
	if targetTerminateCalls != 1 || releaseCalls != 1 {
		t.Fatalf("Class_Terminate replayed after Close: target=%d release=%d", targetTerminateCalls, releaseCalls)
	}
}


func TestEvaluationContextCloseContainsCircularClassTerminateRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var instanceA, instanceB runtime.Variant
	releaseACalls, releaseBCalls := 0, 0

	if err := ctx.RegisterBuiltinFunction("ReleaseAFromB", func([]runtime.Variant) (runtime.Variant, error) {
		releaseACalls++
		return runtime.Empty(), ctx.ReleaseObject(instanceA)
	}); err != nil {
		t.Fatalf("register A release: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("ReleaseBFromA", func([]runtime.Variant) (runtime.Variant, error) {
		releaseBCalls++
		return runtime.Empty(), ctx.ReleaseObject(instanceB)
	}); err != nil {
		t.Fatalf("register B release: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "CycleA", body: "ReleaseBFromA()"},
		{name: "CycleB", body: "ReleaseAFromB()"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.body),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	var err error
	instanceA, err = ctx.Evaluate(parseExpressionForContext("New CycleA"))
	if err != nil {
		t.Fatalf("construct A: %v", err)
	}
	instanceB, err = ctx.Evaluate(parseExpressionForContext("New CycleB"))
	if err != nil {
		t.Fatalf("construct B: %v", err)
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("Close error = %v, want circular disposal sentinel", closeErr)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after circular release = %d, want 0", got)
	}
	if ctx.closed {
		t.Fatal("context closed despite circular Class_Terminate diagnostic; expected retry boundary")
	}
	if releaseACalls != 1 || releaseBCalls != 1 {
		t.Fatalf("cross-release calls = A:%d B:%d, want 1/1", releaseACalls, releaseBCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after circular disposal diagnostic: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context did not close after retry")
	}
	if releaseACalls != 1 || releaseBCalls != 1 {
		t.Fatalf("Class_Terminate callbacks replayed on retry: A:%d B:%d", releaseACalls, releaseBCalls)
	}
}

func TestEvaluationContextCloseRetriesCrossInstanceWithEventsCleanupWithoutReplayingTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	targetTerminateCalls := 0
	ownerTerminateCalls := 0
	releaseTargetCalls := 0
	var targetReleaseErr error
	var target runtime.Variant

	if err := ctx.RegisterBuiltinFunction("ReleaseTargetWithPendingEvents", func([]runtime.Variant) (runtime.Variant, error) {
		releaseTargetCalls++
		targetReleaseErr = ctx.ReleaseObject(target)
		// The VBA/Host callback may handle a failed nested release and allow
		// Class_Terminate to finish. Context.Close's immutable snapshot must
		// still revisit the retained target instance and retry its obligation.
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register cross-instance release: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkCrossInstanceTargetTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		targetTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register target termination marker: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkCrossInstanceOwnerTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		ownerTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register owner termination marker: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "CrossInstanceEventTarget", body: "MarkCrossInstanceTargetTerminate()"},
		{name: "CrossInstanceEventOwner", body: "ReleaseTargetWithPendingEvents()\nMarkCrossInstanceOwnerTerminate()"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.body),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	var err error
	target, err = ctx.Evaluate(parseExpressionForContext("New CrossInstanceEventTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	owner, err := ctx.Evaluate(parseExpressionForContext("New CrossInstanceEventOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	targetObject, err := target.Object()
	if err != nil {
		t.Fatalf("read target object: %v", err)
	}
	targetInstance := targetObject.(*classInstance)

	unsubscribeCause := errors.New("cross-instance target unsubscribe failed once")
	unsubscribeCalls := 0
	targetInstance.withEventsMu.Lock()
	targetInstance.withEventsUnsubs = map[string][]func(){
		"source": {
			func() {
				unsubscribeCalls++
				if unsubscribeCalls == 1 {
					panic(unsubscribeCause)
				}
			},
		},
	}
	targetInstance.withEventsMu.Unlock()
	targetInstance.eventMu.Lock()
	targetInstance.withEventsGeneration = map[string]uint64{"source": 1}
	targetInstance.eventMu.Unlock()

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should recover nested cleanup through its snapshot: %v", err)
	}
	if !errors.Is(targetReleaseErr, unsubscribeCause) {
		t.Fatalf("nested target release error = %v, want original unsubscribe failure", targetReleaseErr)
	}
	if releaseTargetCalls != 1 || targetTerminateCalls != 1 || ownerTerminateCalls != 1 {
		t.Fatalf("termination/release calls: release=%d target=%d owner=%d, want 1/1/1",
			releaseTargetCalls, targetTerminateCalls, ownerTerminateCalls)
	}
	if unsubscribeCalls != 2 {
		t.Fatalf("target unsubscribe attempts = %d, want failed nested attempt plus successful snapshot retry (2)", unsubscribeCalls)
	}
	if !targetInstance.isDisposed() {
		t.Fatal("target instance was not disposed by the later context snapshot entry")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after snapshot retry = %d, want 0", got)
	}
	if !ctx.closed {
		t.Fatal("context did not close after snapshot recovered nested cleanup")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Close after successful teardown: %v", err)
	}
	if releaseTargetCalls != 1 || targetTerminateCalls != 1 || ownerTerminateCalls != 1 {
		t.Fatalf("Class_Terminate or nested release replayed on Close retry: release=%d target=%d owner=%d",
			releaseTargetCalls, targetTerminateCalls, ownerTerminateCalls)
	}
	if unsubscribeCalls != 2 {
		t.Fatalf("target unsubscribe replayed after successful snapshot retry: calls=%d, want 2", unsubscribeCalls)
	}
	if err := ctx.ReleaseObject(owner); err != nil {
		t.Fatalf("release already-disposed owner: %v", err)
	}
	if err := ctx.ReleaseObject(target); err != nil {
		t.Fatalf("release already-disposed target: %v", err)
	}
}

// Source: internal/interpreter/context_close_environment_handoff_test.go
type environmentHostLeaseHandoffState struct {
	context       *EvaluationContext
	closeCalls    int
	handoffCalls  int
	leaseAttempts int
	leaseFailure  error
}

type environmentHostLeaseHandoffObject struct {
	state *environmentHostLeaseHandoffState
}

func (o *environmentHostLeaseHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentHostLeaseHandoffObject{state: o.state}, nil
}

func (o *environmentHostLeaseHandoffObject) Close() error {
	o.state.closeCalls++
	if o.state.handoffCalls == 0 {
		o.state.handoffCalls++
		o.state.context.retainPendingHostLeaseCleanup(func() error {
			o.state.leaseAttempts++
			if o.state.leaseAttempts == 1 {
				return o.state.leaseFailure
			}
			return nil
		})
	}
	return nil
}

func newEnvironmentHostLeaseHandoffState(ctx *EvaluationContext) *environmentHostLeaseHandoffState {
	return &environmentHostLeaseHandoffState{
		context:      ctx,
		leaseFailure: errors.New("injected handed-off Host lease failure"),
	}
}

func TestEvaluationContextCloseStaticEnvironmentHandoffRetainsModuleAndRootAcrossLeaseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	state := newEnvironmentHostLeaseHandoffState(ctx)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	if err := staticEnvironment.Declare("staticResource", runtime.ObjectValue(&environmentHostLeaseHandoffObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	module := &moduleRuntime{
		module:       &ast.Module{Name: "StaticLeaseHandoff"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}
	ctx.modules["staticleasehandoff"] = module

	firstErr := ctx.Close()
	// The Static reset stops on handoff and reports the retryable Host sentinel;
	// it deliberately does not continue far enough to reach the context-level
	// "registered during teardown" report, because parent scopes must survive.
	if !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want retained teardown after Static callback handoff", firstErr)
	}
	if state.closeCalls != 1 || state.handoffCalls != 1 || state.leaseAttempts != 0 {
		t.Fatalf("first pass callbacks: resource=%d handoff=%d lease=%d, want 1/1/0", state.closeCalls, state.handoffCalls, state.leaseAttempts)
	}
	if ctx.closed || root.closed || moduleVariables.closed {
		t.Fatalf("first pass closed dependent scope: context=%v root=%v module=%v, want false/false/false", ctx.closed, root.closed, moduleVariables.closed)
	}
	if module.staticLocals["worker"] != nil || module.variables != moduleVariables {
		t.Fatal("successful Static child should be detached while its module parent remains retained")
	}

	secondErr := ctx.Close()
	if !errors.Is(secondErr, ErrHostCleanupPending) || !errors.Is(secondErr, state.leaseFailure) {
		t.Fatalf("second Close error = %v, want handed-off Host lease failure", secondErr)
	}
	if state.leaseAttempts != 1 || moduleVariables.closed || root.closed {
		t.Fatalf("failed lease retry state: attempts=%d module.closed=%v root.closed=%v, want 1/false/false", state.leaseAttempts, moduleVariables.closed, root.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close after Host lease retry: %v", err)
	}
	if state.leaseAttempts != 2 || !moduleVariables.closed || !root.closed || !ctx.closed {
		t.Fatalf("final state: lease attempts=%d module=%v root=%v context=%v, want 2/true/true/true", state.leaseAttempts, moduleVariables.closed, root.closed, ctx.closed)
	}
}

func TestEvaluationContextCloseModuleVariableHandoffRetainsRootAcrossLeaseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	state := newEnvironmentHostLeaseHandoffState(ctx)
	if err := moduleVariables.Declare("moduleResource", runtime.ObjectValue(&environmentHostLeaseHandoffObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	ctx.modules["moduleleasehandoff"] = &moduleRuntime{
		module:    &ast.Module{Name: "ModuleLeaseHandoff"},
		variables: moduleVariables,
	}

	firstErr := ctx.Close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "cleanup obligations were registered during context teardown") {
		t.Fatalf("first Close error = %v, want retained teardown after module callback handoff", firstErr)
	}
	if state.closeCalls != 1 || state.handoffCalls != 1 || state.leaseAttempts != 0 {
		t.Fatalf("first pass callbacks: resource=%d handoff=%d lease=%d, want 1/1/0", state.closeCalls, state.handoffCalls, state.leaseAttempts)
	}
	if ctx.closed || root.closed {
		t.Fatalf("root/context closed while handed-off lease remained: root=%v context=%v", root.closed, ctx.closed)
	}
	if !moduleVariables.closed || ctx.modules["moduleleasehandoff"].variables != nil {
		t.Fatal("module Environment cleanup should complete and detach before retrying its handed-off Host lease")
	}

	secondErr := ctx.Close()
	if !errors.Is(secondErr, ErrHostCleanupPending) || !errors.Is(secondErr, state.leaseFailure) {
		t.Fatalf("second Close error = %v, want handed-off Host lease failure", secondErr)
	}
	if state.leaseAttempts != 1 || root.closed {
		t.Fatalf("failed lease retry state: attempts=%d root.closed=%v, want 1/false", state.leaseAttempts, root.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close after Host lease retry: %v", err)
	}
	if state.leaseAttempts != 2 || !root.closed || !ctx.closed {
		t.Fatalf("final state: lease attempts=%d root=%v context=%v, want 2/true/true", state.leaseAttempts, root.closed, ctx.closed)
	}
}



type failingEnvironmentHostLeaseHandoffState struct {
	context       *EvaluationContext
	closeAttempts int
	leaseAttempts int
	closeFailure  error
	leaseFailure  error
	panicOnClose  bool
}

type failingEnvironmentHostLeaseHandoffObject struct {
	state *failingEnvironmentHostLeaseHandoffState
}

func (o *failingEnvironmentHostLeaseHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &failingEnvironmentHostLeaseHandoffObject{state: o.state}, nil
}

func (o *failingEnvironmentHostLeaseHandoffObject) Close() error {
	o.state.closeAttempts++
	if o.state.closeAttempts == 1 {
		o.state.context.retainPendingHostLeaseCleanup(func() error {
			o.state.leaseAttempts++
			if o.state.leaseAttempts == 1 {
				return o.state.leaseFailure
			}
			return nil
		})
		if o.state.panicOnClose {
			panic("injected Environment object Close panic after Host lease handoff")
		}
		return o.state.closeFailure
	}
	return nil
}

func TestEvaluationContextCloseRetainsEnvironmentFailureAndHostLeaseIndependently(t *testing.T) {
	tests := []struct {
		name         string
		panicOnClose bool
	}{
		{name: "callback returns error"},
		{name: "callback panics", panicOnClose: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			state := &failingEnvironmentHostLeaseHandoffState{
				context:      ctx,
				closeFailure: errors.New("injected Environment object Close failure"),
				leaseFailure: errors.New("injected independent Host lease retry failure"),
				panicOnClose: test.panicOnClose,
			}
			if err := ctx.rootVariables.Declare("handoffResource", runtime.ObjectValue(&failingEnvironmentHostLeaseHandoffObject{state: state}), false); err != nil {
				t.Fatal(err)
			}

			firstErr := ctx.Close()
			if firstErr == nil {
				t.Fatal("first Close should retain the failed Environment callback and handed-off Host lease")
			}
			if state.closeAttempts != 1 || state.leaseAttempts != 0 || len(ctx.pendingHostLeaseCleanup) != 1 {
				t.Fatalf("first pass: Environment callbacks=%d lease attempts=%d queued leases=%d, want 1/0/1",
					state.closeAttempts, state.leaseAttempts, len(ctx.pendingHostLeaseCleanup))
			}
			if ctx.closed || ctx.rootVariables.closeComplete.Load() {
				t.Fatal("context/root completed while both independent cleanup obligations remained pending")
			}

			secondErr := ctx.Close()
			if !errors.Is(secondErr, ErrHostCleanupPending) || !errors.Is(secondErr, state.leaseFailure) {
				t.Fatalf("second Close error = %v, want the independent Host lease retry failure", secondErr)
			}
			if state.closeAttempts != 1 || state.leaseAttempts != 1 || len(ctx.pendingHostLeaseCleanup) != 1 {
				t.Fatalf("second pass replayed or lost an obligation: Environment=%d lease=%d queued=%d, want 1/1/1",
					state.closeAttempts, state.leaseAttempts, len(ctx.pendingHostLeaseCleanup))
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("third Close should finish both independent obligations: %v", err)
			}
			if state.closeAttempts != 2 || state.leaseAttempts != 2 || len(ctx.pendingHostLeaseCleanup) != 0 || !ctx.closed {
				t.Fatalf("final state: Environment=%d lease=%d queued=%d closed=%v, want 2/2/0/true",
					state.closeAttempts, state.leaseAttempts, len(ctx.pendingHostLeaseCleanup), ctx.closed)
			}
		})
	}
}

// Source: internal/interpreter/context_close_multi_instance_byref_recovery_retry_test.go
type contextCloseMultiByRefReference struct {
	value    runtime.Variant
	attempts int
	failure  error
}

func (r *contextCloseMultiByRefReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextCloseMultiByRefReference) Write(value runtime.Variant) error {
	r.attempts++
	if r.attempts == 1 && r.failure != nil {
		return r.failure
	}
	r.value = value.Clone()
	return nil
}

func TestContextCloseRetriesEveryClassByRefRecoveryAfterFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	failures := []error{
		errors.New("first Host destination unavailable"),
		errors.New("second Host destination unavailable"),
	}
	references := []*contextCloseMultiByRefReference{
		{value: runtime.Long(101), failure: failures[0]},
		{value: runtime.Long(202), failure: failures[1]},
	}
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("EnqueueMultiCloseByRefRecovery", func([]runtime.Variant) (runtime.Variant, error) {
		if terminateCalls >= len(references) {
			return runtime.Empty(), errors.New("unexpected extra Class_Terminate call")
		}
		value := ctx.currentObject
		object, err := value.Object()
		if err != nil {
			return runtime.Empty(), err
		}
		instance, ok := object.(*classInstance)
		if !ok {
			return runtime.Empty(), errors.New("active Class_Terminate receiver is not a class instance")
		}
		reference := references[terminateCalls]
		terminateCalls++
		instance.byRefRecoveryMu.Lock()
		id := instance.nextHostByRefRecoveryIDLocked()
		instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(int32(int64((terminateCalls) * 10))),
			status: HostByRefCompensationPending,
		})
		instance.byRefRecoveryMu.Unlock()
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "MultiContextCloseByRefRecovery",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Class_Terminate",
			Body: parseStatementsForContext("EnqueueMultiCloseByRefRecovery()"),
		}},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	for i := 0; i < len(references); i++ {
		if _, err := ctx.Evaluate(parseExpressionForContext("New MultiContextCloseByRefRecovery")); err != nil {
			t.Fatalf("construct class instance %d: %v", i, err)
		}
	}

	if err := ctx.Close(); !errors.Is(err, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want class cleanup pending", err)
	}
	if terminateCalls != len(references) {
		t.Fatalf("Class_Terminate calls after Close = %d, want %d", terminateCalls, len(references))
	}
	stats := ctx.HostByRefRecoveryStats()
	// Close never retries compensations: it only reports them as pending so an
	// external retry can make the next Close succeed. The tasks are therefore
	// still Pending, not Failed.
	if stats.RegisteredInstances != 2 || stats.Queue.Total != 2 || stats.Queue.Pending != 2 || stats.Queue.Failed != 0 {
		t.Fatalf("recovery stats after Close = %+v, want two retained pending tasks", stats)
	}
	for i, reference := range references {
		want := int64(101)
		if i == 1 {
			want = 202
		}
		if got, _ := reference.value.Int64(); got != want {
			t.Fatalf("Host value %d after failed Close = %d, want unchanged %d", i, got, want)
		}
	}

	if err := ctx.RetryHostByRefCompensations(); err == nil {
		t.Fatal("first context-level retry should report both Host write failures")
	} else {
		for _, failure := range failures {
			if !errors.Is(err, failure) {
				t.Fatalf("first retry error = %v, want it to include %v", err, failure)
			}
		}
	}
	for i, reference := range references {
		want := int64(101)
		if i == 1 {
			want = 202
		}
		if got, _ := reference.value.Int64(); got != want {
			t.Fatalf("Host value %d after failed retry = %d, want unchanged %d", i, got, want)
		}
		if reference.attempts != 1 {
			t.Fatalf("Host restore attempts for instance %d after failed retry = %d, want 1", i, reference.attempts)
		}
	}
	if stats := ctx.HostByRefRecoveryStats(); stats.Queue.Total != 2 || stats.Queue.Failed != 2 {
		t.Fatalf("recovery stats after failed retry = %+v, want two retained failed tasks", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("context-level retry of all instances: %v", err)
	}
	for i, reference := range references {
		want := int64(10 * (i + 1))
		if got, _ := reference.value.Int64(); got != want {
			t.Fatalf("Host value %d after recovery retry = %d, want %d", i, got, want)
		}
		if reference.attempts != 2 {
			t.Fatalf("Host restore attempts for instance %d = %d, want 2", i, reference.attempts)
		}
	}
	if stats := ctx.HostByRefRecoveryStats(); stats.Queue.Total != 0 {
		t.Fatalf("recovery stats after successful batch retry = %+v, want empty queue", stats)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after all Host ByRef recoveries: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 {
		t.Fatalf("final context state: closed=%v registered=%d, want true/0", ctx.closed, ctx.classInstanceCount())
	}
	if terminateCalls != len(references) {
		t.Fatalf("Class_Terminate replayed during retry: %d calls", terminateCalls)
	}
}

// Source: internal/interpreter/context_close_multiple_active_class_invocations_test.go
func TestEvaluationContextCloseWaitsForEveryActiveClassInvocationLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseMultipleActiveInvocations",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseMultipleActiveInvocations"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	// Model two independently admitted calls on the same instance. Teardown
	// must retain the instance until the final lease has been released.
	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("begin first invocation: %v", err)
	}
	if err := instance.beginInvocation(); err != nil {
		instance.endInvocation()
		t.Fatalf("begin second invocation: %v", err)
	}

	assertBlocked := func(stage string) {
		t.Helper()
		closeErr := ctx.Close()
		if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
			!errors.Is(closeErr, ErrClassInstanceInvocationsInProgress) {
			t.Fatalf("%s Close = %v, want pending cleanup and active invocation errors", stage, closeErr)
		}
		if ctx.closed || !ctx.closing {
			t.Fatalf("%s context state: closed=%t closing=%t, want false/true", stage, ctx.closed, ctx.closing)
		}
		if instance.isDisposed() {
			t.Fatalf("%s Close disposed an instance with an outstanding invocation lease", stage)
		}
		if got := ctx.classInstanceCount(); got != 1 {
			t.Fatalf("%s registered class instances = %d, want 1", stage, got)
		}
		if err := ctx.ensureOpen(); !errors.Is(err, ErrEvaluationContextClosed) {
			t.Fatalf("%s context admission = %v, want ErrEvaluationContextClosed", stage, err)
		}
	}

	assertBlocked("both leases active")

	instance.endInvocation()
	assertBlocked("one lease remaining")

	instance.endInvocation()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after final invocation exits: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("final context state: closed=%t closing=%t, want true/false", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after successful Close = %d, want 0", got)
	}
	if !instance.isDisposed() {
		t.Fatal("instance was not disposed after the final invocation lease exited")
	}
}

// Source: internal/interpreter/context_close_multiple_child_blocker_diagnostics_test.go
func TestEvaluationContextCloseReportsEveryFailedChildBlockingSharedRoot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	rootState := &teardownParentGateState{}
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	alphaState := &teardownParentGateState{failNext: 1}
	betaState := &teardownParentGateState{failNext: 1}
	alpha := NewChildEnvironment(root)
	beta := NewChildEnvironment(root)
	if err := alpha.Declare("alphaResource", runtime.ObjectValue(&teardownParentGateObject{state: alphaState}), false); err != nil {
		t.Fatal(err)
	}
	if err := beta.Declare("betaResource", runtime.ObjectValue(&teardownParentGateObject{state: betaState}), false); err != nil {
		t.Fatal(err)
	}

	ctx.modules["alpha"] = &moduleRuntime{module: &ast.Module{Name: "Alpha"}, variables: alpha}
	ctx.modules["beta"] = &moduleRuntime{module: &ast.Module{Name: "Beta"}, variables: beta}

	err := ctx.Close()
	if !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrEnvironmentCleanupPending", err)
	}
	for _, label := range []string{"module Alpha variables", "module Beta variables"} {
		if !strings.Contains(err.Error(), label) {
			t.Errorf("first Close error %q does not identify blocked child %q", err, label)
		}
	}
	if alphaState.attempts != 1 || betaState.attempts != 1 || rootState.attempts != 0 {
		t.Fatalf("first close attempts: alpha=%d beta=%d root=%d, want 1/1/0",
			alphaState.attempts, betaState.attempts, rootState.attempts)
	}
	if ctx.closed || ctx.rootVariables != root || ctx.modules["alpha"].variables != alpha ||
		ctx.modules["beta"].variables != beta || root.closed {
		t.Fatal("shared root or failed child registrations were discarded before child retries succeeded")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry both children before root: %v", err)
	}
	if alphaState.attempts != 2 || betaState.attempts != 2 || rootState.attempts != 1 || !ctx.closed {
		t.Fatalf("final attempts: alpha=%d beta=%d root=%d closed=%v, want 2/2/1/true",
			alphaState.attempts, betaState.attempts, rootState.attempts, ctx.closed)
	}
}


func TestEvaluationContextCloseRetriesAllSiblingBlockersAcrossPartialProgress(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	rootState := &teardownParentGateState{}
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	type child struct {
		name     string
		state    *teardownParentGateState
		env      *Environment
	}
	children := []child{
		{name: "Alpha", state: &teardownParentGateState{failNext: 2}},
		{name: "Beta", state: &teardownParentGateState{failNext: 1}},
		{name: "Gamma", state: &teardownParentGateState{failNext: 2}},
	}
	for i := range children {
		entry := &children[i]
		entry.env = NewChildEnvironment(root)
		if err := entry.env.Declare(strings.ToLower(entry.name)+"Resource",
			runtime.ObjectValue(&teardownParentGateObject{state: entry.state}), false); err != nil {
			t.Fatal(err)
		}
		key := strings.ToLower(entry.name)
		ctx.modules[key] = &moduleRuntime{module: &ast.Module{Name: entry.name}, variables: entry.env}
	}

	assertBlocked := func(pass int, wantAttempts [3]int, wantBlockers []string) {
		t.Helper()
		err := ctx.Close()
		if !errors.Is(err, ErrEnvironmentCleanupPending) {
			t.Fatalf("Close pass %d error = %v, want ErrEnvironmentCleanupPending", pass, err)
		}
		lastLabelIndex := -1
		for i, entry := range children {
			label := "module " + entry.name + " variables"
			labelIndex := strings.Index(err.Error(), label)
			blocked := false
			for _, want := range wantBlockers {
				if want == entry.name {
					blocked = true
					break
				}
			}
			if !blocked {
				if labelIndex >= 0 {
					t.Errorf("Close pass %d error %q reports recovered child %q", pass, err, label)
				}
				if entry.state.attempts != wantAttempts[i] {
					t.Errorf("Close pass %d %s attempts = %d, want %d", pass, entry.name, entry.state.attempts, wantAttempts[i])
				}
				continue
			}
			if labelIndex < 0 {
				t.Errorf("Close pass %d error %q omits blocker %q", pass, err, label)
			} else if labelIndex <= lastLabelIndex {
				t.Errorf("Close pass %d blocker diagnostics are not in stable module order: %q", pass, err)
			} else {
				lastLabelIndex = labelIndex
			}
			if entry.state.attempts != wantAttempts[i] {
				t.Errorf("Close pass %d %s attempts = %d, want %d", pass, entry.name, entry.state.attempts, wantAttempts[i])
			}
			if entry.env.closeComplete.Load() {
				t.Errorf("Close pass %d completed blocked child %s", pass, entry.name)
			}
		}
		if rootState.attempts != 0 || root.closed || ctx.closed || ctx.rootVariables != root {
			t.Fatalf("Close pass %d released shared root before every child completed: root attempts=%d root closed=%v context closed=%v",
				pass, rootState.attempts, root.closed, ctx.closed)
		}
	}

	assertBlocked(1, [3]int{1, 1, 1}, []string{"Alpha", "Beta", "Gamma"})
	assertBlocked(2, [3]int{2, 2, 2}, []string{"Alpha", "Gamma"})
	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close should finish remaining child retries before shared root: %v", err)
	}
	if children[0].state.attempts != 3 || children[1].state.attempts != 2 ||
		children[2].state.attempts != 3 || rootState.attempts != 1 || !ctx.closed {
		t.Fatalf("final attempts alpha=%d beta=%d gamma=%d root=%d closed=%v; want 3/2/3/1/true",
			children[0].state.attempts, children[1].state.attempts,
			children[2].state.attempts, rootState.attempts, ctx.closed)
	}
}


func TestEvaluationContextClosePreservesThreeLevelEnvironmentDependencyChain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	rootState := &teardownParentGateState{}
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	moduleEnv := NewChildEnvironment(root)
	procedureEnv := NewChildEnvironment(moduleEnv)
	leafState := &teardownParentGateState{failNext: 1}
	if err := procedureEnv.Declare("procedureResource",
		runtime.ObjectValue(&teardownParentGateObject{state: leafState}), false); err != nil {
		t.Fatal(err)
	}

	if err := root.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("root-first Close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := moduleEnv.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("module Environment Close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := procedureEnv.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first procedure Environment Close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if root.closed || moduleEnv.closed || procedureEnv.closeComplete.Load() || rootState.attempts != 0 {
		t.Fatalf("ancestor released before leaf cleanup: root=%v module=%v procedure=%v root releases=%d",
			root.closed, moduleEnv.closed, procedureEnv.closeComplete.Load(), rootState.attempts)
	}

	if err := root.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("root retry while descendants remain blocked = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := procedureEnv.Close(); err != nil {
		t.Fatalf("procedure Environment retry = %v", err)
	}
	if err := moduleEnv.Close(); err != nil {
		t.Fatalf("module Environment retry = %v", err)
	}
	if err := root.Close(); err != nil {
		t.Fatalf("root retry after descendants complete = %v", err)
	}
	if leafState.attempts != 2 || rootState.attempts != 1 ||
		!procedureEnv.closeComplete.Load() || !moduleEnv.closeComplete.Load() ||
		!root.closeComplete.Load() {
		t.Fatalf("final state leaf attempts=%d root releases=%d procedure=%v module=%v root=%v",
			leafState.attempts, rootState.attempts, procedureEnv.closeComplete.Load(),
			moduleEnv.closeComplete.Load(), root.closeComplete.Load())
	}
}


func TestEnvironmentAttachToParentKeepsLexicalAndTeardownGraphsConsistent(t *testing.T) {
	originalParent := NewEnvironment()
	staticParent := NewEnvironment()
	frame := NewEnvironment()

	if err := frame.attachToParent(staticParent); err != nil {
		t.Fatalf("attach activation frame to Static Environment: %v", err)
	}
	if frame.parent != staticParent {
		t.Fatal("activation frame lexical parent does not match Static Environment")
	}
	if _, ok := staticParent.children[frame]; !ok {
		t.Fatal("Static Environment does not own activation frame in its child registry")
	}
	if _, ok := originalParent.children[frame]; ok {
		t.Fatal("detached activation frame unexpectedly remains registered under original parent")
	}
	if err := originalParent.Close(); err != nil {
		t.Fatalf("close unused original parent: %v", err)
	}
	if err := staticParent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("close Static parent before activation frame = %v, want ErrEnvironmentCleanupPending", err)
	}
	if staticParent.closed || frame.closed {
		t.Fatal("Static parent or activation frame was marked closed while child remained active")
	}
	if err := frame.Close(); err != nil {
		t.Fatalf("close activation frame: %v", err)
	}
	if err := staticParent.Close(); err != nil {
		t.Fatalf("close Static parent after activation frame: %v", err)
	}
}


func TestEnvironmentAttachToParentRejectsReparentingAndExpiredParents(t *testing.T) {
	firstParent := NewEnvironment()
	secondParent := NewEnvironment()
	frame := NewEnvironment()

	if err := frame.attachToParent(firstParent); err != nil {
		t.Fatalf("initial attach: %v", err)
	}
	if err := frame.attachToParent(secondParent); err == nil {
		t.Fatal("reattaching an owned activation frame should fail")
	}
	if frame.parent != firstParent {
		t.Fatal("failed reparenting changed the lexical parent")
	}
	if _, ok := firstParent.children[frame]; !ok {
		t.Fatal("failed reparenting removed the original ownership edge")
	}
	if _, ok := secondParent.children[frame]; ok {
		t.Fatal("failed reparenting registered a second ownership edge")
	}

	if err := firstParent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("close original parent while frame is active = %v, want pending", err)
	}
	if err := frame.Close(); err != nil {
		t.Fatalf("close activation frame: %v", err)
	}
	if err := firstParent.Close(); err != nil {
		t.Fatalf("close original parent after frame: %v", err)
	}
	if err := secondParent.Close(); err != nil {
		t.Fatalf("close unused second parent: %v", err)
	}

	expiredParent := NewEnvironment()
	if err := expiredParent.Close(); err != nil {
		t.Fatalf("close parent before attach: %v", err)
	}
	detached := NewEnvironment()
	if err := detached.attachToParent(expiredParent); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("attach to expired parent = %v, want ErrEnvironmentParentClosed", err)
	}
	if detached.parent != nil {
		t.Fatal("failed attach to expired parent changed the detached frame")
	}
	if err := detached.Close(); err != nil {
		t.Fatalf("close frame after rejected attach: %v", err)
	}
}

// Source: internal/interpreter/context_close_multiple_class_terminate_errors_test.go
func TestEvaluationContextCloseAggregatesMultipleClassTerminatePanicsBeforeStaticTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	causeA := errors.New("Class_Terminate A panic")
	causeB := errors.New("Class_Terminate B panic")
	var callsA, callsB, callsGood int

	for _, item := range []struct {
		name string
		cause error
		calls *int
	}{
		{name: "PanicClassA", cause: causeA, calls: &callsA},
		{name: "PanicClassB", cause: causeB, calls: &callsB},
	} {
		cause, calls := item.cause, item.calls
		if err := ctx.RegisterBuiltinFunction("Terminate"+item.name, func([]runtime.Variant) (runtime.Variant, error) {
			*calls++
			panic(cause)
		}); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}
	if err := ctx.RegisterBuiltinFunction("TerminateGoodClass", func([]runtime.Variant) (runtime.Variant, error) {
		callsGood++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register successful terminator: %v", err)
	}

	for _, item := range []struct{name, body string}{
		{name: "PanicClassA", body: "TerminatePanicClassA()"},
		{name: "PanicClassB", body: "TerminatePanicClassB()"},
		{name: "GoodClass", body: "TerminateGoodClass()"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext(item.body)},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	instances := make(map[string]*classInstance)
	for _, name := range []string{"PanicClassA", "PanicClassB", "GoodClass"} {
		value, err := ctx.Evaluate(parseExpressionForContext("New "+name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		instances[name] = object.(*classInstance)
	}

	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "TerminateErrorDependency"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"held": staticEnvironment},
	}
	ctx.modules["terminateerrordependency"] = module

	firstErr := ctx.Close()
	if !errors.Is(firstErr, causeA) || !errors.Is(firstErr, causeB) {
		t.Fatalf("first Close error = %v, want both panic causes preserved", firstErr)
	}
	if instances["GoodClass"].isDisposed() == false || !instances["PanicClassA"].terminationDone || !instances["PanicClassB"].terminationDone {
		t.Fatalf("class states after first Close: good disposed=%v A terminationDone=%v B terminationDone=%v",
			instances["GoodClass"].isDisposed(), instances["PanicClassA"].terminationDone, instances["PanicClassB"].terminationDone)
	}
	if callsA != 1 || callsB != 1 || callsGood != 1 {
		t.Fatalf("Class_Terminate calls after first Close: A=%d B=%d good=%d, want 1/1/1", callsA, callsB, callsGood)
	}
	if staticEnvironment.closed || moduleVariables.closed || ctx.closed {
		t.Fatalf("dependent environments closed despite Class_Terminate failures: Static=%v module=%v context=%v",
			staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
	if len(ctx.classInstances) != 2 {
		t.Fatalf("retained Class registry size = %d, want 2 failed instances", len(ctx.classInstances))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after Class_Terminate panics: %v", err)
	}
	if !instances["PanicClassA"].isDisposed() || !instances["PanicClassB"].isDisposed() || !instances["GoodClass"].isDisposed() {
		t.Fatal("not all Class instances were disposed after retry")
	}
	if callsA != 1 || callsB != 1 || callsGood != 1 {
		t.Fatalf("Class_Terminate replayed on retry: A=%d B=%d good=%d", callsA, callsB, callsGood)
	}
	if !staticEnvironment.closed || !moduleVariables.closed || !ctx.closed {
		t.Fatalf("final teardown incomplete: Static=%v module=%v context=%v",
			staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
}

// Source: internal/interpreter/context_close_new_cleanup_order_test.go
func TestContextClosePreservesNewCleanupAndPrioritizesFailedBatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	events := []string{}
	firstAttempts := 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		firstAttempts++
		events = append(events, "older")
		if firstAttempts == 1 {
			return errTransientHostLeaseRelease
		}
		return nil
	})
	ctx.retainPendingHostLeaseCleanup(func() error {
		events = append(events, "registrar")
		ctx.retainPendingHostLeaseCleanup(func() error {
			events = append(events, "newly-registered")
			return nil
		})
		return nil
	})

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the failed old obligation and newly registered work")
	}
	if got, want := events, []string{"older", "registrar"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first Close events = %#v, want %#v", got, want)
	}
	if ctx.closed {
		t.Fatal("context closed while cleanup obligations remain")
	}
	if len(ctx.pendingHostLeaseCleanup) != 2 {
		t.Fatalf("pending Host cleanup count = %d, want failed old + newly registered", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got, want := events, []string{"older", "registrar", "older", "newly-registered"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order = %#v, want %#v", got, want)
	}
	if !ctx.closed {
		t.Fatal("context did not close after all obligations completed")
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending Host cleanup count after successful Close = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
}


func TestEvaluationContextCloseDisposesInstancesInReverseOrderAndRetriesFailedSibling(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var calls []string
	unsubscribeFailure := errors.New("middle instance unsubscribe failed")
	middleAttempts := 0

	newInstance := func(name string, unsubscribe func()) *classInstance {
		instance := &classInstance{
			context: ctx,
			class: &classDefinition{module: &ast.Module{Name: name}},
			fields: NewEnvironment(),
			staticLocals: make(map[string]*Environment),
			listeners: make(map[string]map[uint64]EventHandler),
			withEventsUnsubs: map[string][]func(){"source": {unsubscribe}},
			withEventsGeneration: make(map[string]uint64),
		}
		ctx.registerClassInstance(instance)
		return instance
	}

	first := newInstance("First", func() { calls = append(calls, "first") })
	middle := newInstance("Middle", func() {
		calls = append(calls, "middle")
		middleAttempts++
		if middleAttempts == 1 {
			panic(unsubscribeFailure)
		}
	})
	last := newInstance("Last", func() { calls = append(calls, "last") })

	firstErr := ctx.Close()
	if !errors.Is(firstErr, unsubscribeFailure) {
		t.Fatalf("first Close error = %v, want middle unsubscribe panic", firstErr)
	}
	if got, want := calls, []string{"last", "middle", "first"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first Close unsubscribe order = %v, want %v", got, want)
	}
	if !first.isDisposed() || !last.isDisposed() || middle.isDisposed() {
		t.Fatalf("disposal states after first Close: first=%v middle=%v last=%v; want true/false/true",
			first.isDisposed(), middle.isDisposed(), last.isDisposed())
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after first Close = %d, want only failed middle instance", got)
	}
	if ctx.closed {
		t.Fatal("context closed while a class instance retained an unsubscribe obligation")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if got, want := calls, []string{"last", "middle", "first", "middle"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unsubscribe order after retry = %v, want %v", got, want)
	}
	if !middle.isDisposed() || ctx.classInstanceCount() != 0 || !ctx.closed {
		t.Fatalf("retry did not finish context disposal: middle=%v registered=%d closed=%v",
			middle.isDisposed(), ctx.classInstanceCount(), ctx.closed)
	}
	if middleAttempts != 2 {
		t.Fatalf("middle unsubscribe attempts = %d, want 2", middleAttempts)
	}
}


func TestContextCloseReleasesEnumeratorsBeforeBackingHostLeases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var events []string
	ctx.retainPendingHostLeaseCleanup(func() error {
		events = append(events, "lease")
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error {
		events = append(events, "enumerator")
		return nil
	})

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got, want := events, []string{"enumerator", "lease"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order = %#v, want %#v", got, want)
	}
	if ctx.cleanupDependencies != nil && ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup dependencies = %d, want 0", ctx.cleanupDependencies.Pending())
	}
}

// Source: internal/interpreter/context_close_partial_byref_recovery_test.go
func TestContextClosePartialByRefRecoveryKeepsOnlyBlockedInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	transientFailure := errors.New("second Host destination unavailable")
	references := []*contextCloseMultiByRefReference{
		{value: runtime.Long(101)},
		{value: runtime.Long(202), failure: transientFailure},
	}
	instances := make([]*classInstance, 0, len(references))
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("EnqueuePartialCloseByRefRecovery", func([]runtime.Variant) (runtime.Variant, error) {
		if terminateCalls >= len(references) {
			return runtime.Empty(), errors.New("unexpected extra Class_Terminate call")
		}
		object, err := ctx.currentObject.Object()
		if err != nil {
			return runtime.Empty(), err
		}
		instance, ok := object.(*classInstance)
		if !ok {
			return runtime.Empty(), errors.New("Class_Terminate receiver is not a class instance")
		}
		index := terminateCalls
		terminateCalls++
		instances = append(instances, instance)
		instance.byRefRecoveryMu.Lock()
		id := instance.nextHostByRefRecoveryIDLocked()
		instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id,
			argumentIndex: 0,
			reference: references[index],
			original: runtime.Long(int32(int64(10 * (index + 1)))),
			status: HostByRefCompensationPending,
		})
		instance.byRefRecoveryMu.Unlock()
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register recovery publisher: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PartialCloseByRefRecovery",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Class_Terminate",
			Body: parseStatementsForContext("EnqueuePartialCloseByRefRecovery()"),
		}},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	for i := range references {
		if _, err := ctx.Evaluate(parseExpressionForContext("New PartialCloseByRefRecovery")); err != nil {
			t.Fatalf("construct instance %d: %v", i, err)
		}
	}

	// Close never retries compensations: it reports them as still pending so an
	// external retry can make the next Close succeed.
	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want class cleanup pending", firstErr)
	}
	if terminateCalls != 2 || len(instances) != 2 {
		t.Fatalf("termination calls/instances = %d/%d, want 2/2", terminateCalls, len(instances))
	}
	if ctx.classInstanceCount() != 2 {
		t.Fatalf("registered instances after blocked Close = %d, want both instances retained", ctx.classInstanceCount())
	}
	if references[0].attempts != 0 || references[1].attempts != 0 {
		t.Fatalf("restore attempts during Close = %d/%d, want 0/0", references[0].attempts, references[1].attempts)
	}

	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, transientFailure) {
		t.Fatalf("context-level recovery retry = %v, want second Host write failure", err)
	}
	if got, _ := references[0].value.Int64(); got != 10 {
		t.Fatalf("first Host value after partial retry = %d, want restored 10", got)
	}
	if got, _ := references[1].value.Int64(); got != 202 {
		t.Fatalf("second Host value after failed restore = %d, want unchanged 202", got)
	}
	if references[0].attempts != 1 || references[1].attempts != 1 {
		t.Fatalf("first restore attempts = %d/%d, want 1/1", references[0].attempts, references[1].attempts)
	}

	// The next Close retires the instance whose compensation is now satisfied
	// and keeps only the blocked one registered.
	if err := ctx.Close(); !errors.Is(err, ErrClassInstanceCleanupPending) {
		t.Fatalf("second Close error = %v, want class cleanup pending", err)
	}
	if !instances[0].isDisposed() {
		t.Fatal("first instance with successful recovery did not finish disposal")
	}
	if instances[1].isDisposed() {
		t.Fatal("second instance with failed recovery was marked disposed")
	}
	if ctx.classInstanceCount() != 1 {
		t.Fatalf("registered instances after partial Close = %d, want only blocked instance", ctx.classInstanceCount())
	}
	if ctx.closed || !ctx.closing || ctx.rootVariables == nil {
		t.Fatalf("context crossed blocked teardown boundary: closed=%v closing=%v rootNil=%v",
			ctx.closed, ctx.closing, ctx.rootVariables == nil)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry remaining instance recovery: %v", err)
	}
	if references[0].attempts != 1 {
		t.Fatalf("completed instance restore was replayed: attempts=%d, want 1", references[0].attempts)
	}
	if references[1].attempts != 2 {
		t.Fatalf("blocked instance restore attempts=%d, want 2", references[1].attempts)
	}
	if got, _ := references[1].value.Int64(); got != 20 {
		t.Fatalf("second Host value after retry = %d, want 20", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close after remaining recovery: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 {
		t.Fatalf("final context state: closed=%v registered=%d, want true/0", ctx.closed, ctx.classInstanceCount())
	}
	if terminateCalls != 2 {
		t.Fatalf("Class_Terminate replayed during Close retry: %d calls, want exactly 2", terminateCalls)
	}
}

// Source: internal/interpreter/context_close_reentrant_callback_test.go
func TestContextCloseCallbackReentryDoesNotStealRetryOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	injectedErr := errors.New("injected transaction cleanup failure")
	calls := 0
	var nestedCloseErr error

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			// A Host cleanup callback may call back into its owning Context.
			// The nested Close must be rejected before it can detach the same
			// transaction queue or start a second teardown pass.
			nestedCloseErr = ctx.Close()
			return injectedErr
		}
		return nil
	}); err != nil {
		t.Fatalf("retain transaction cleanup: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, injectedErr) {
		t.Fatalf("first Close error = %v, want injected cleanup failure", firstErr)
	}
	if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
	}
	if calls != 1 {
		t.Fatalf("cleanup callback calls after first Close = %d, want 1", calls)
	}
	if ctx.closedState.Load() || !ctx.closingState.Load() || ctx.closeActive.Load() {
		t.Fatalf("state after failed outer Close: closed=%t closing=%t active=%t, want false/true/false",
			ctx.closedState.Load(), ctx.closingState.Load(), ctx.closeActive.Load())
	}
	if pending := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); pending != 1 {
		t.Fatalf("transaction cleanup tokens after failed Close = %d, want 1", pending)
	}
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("cleanup ledger after failed/reentrant Close: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if calls != 2 {
		t.Fatalf("cleanup callback calls after retry = %d, want 2", calls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() || ctx.closeActive.Load() {
		t.Fatalf("final state: closed=%t closing=%t active=%t, want true/false/false",
			ctx.closedState.Load(), ctx.closingState.Load(), ctx.closeActive.Load())
	}
	if pending := ctx.cleanupDependencies.Pending(); pending != 0 {
		t.Fatalf("pending cleanup tokens after retry = %d, want 0", pending)
	}
}


func TestContextCloseReentrantQueueHandoffRetainsNewObligation(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, func() error)
		pendingCount func(*EvaluationContext) int
	}{
		{
			name: "enumerator",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) {
				ctx.retainPendingEnumeratorCleanup(cleanup)
			},
			pendingCount: func(ctx *EvaluationContext) int { return len(ctx.pendingEnumeratorCleanup) },
		},
		{
			name: "Host lease",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) {
				ctx.retainPendingHostLeaseCleanup(cleanup)
			},
			pendingCount: func(ctx *EvaluationContext) int { return len(ctx.pendingHostLeaseCleanup) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			calls := 0
			var nestedCloseErr error
			var cleanup func() error
			cleanup = func() error {
				calls++
				if calls == 1 {
					nestedCloseErr = ctx.Close()
					// Model a callback that hands a fresh retry obligation back
					// to the same lifecycle owner while the current batch is
					// detached and executing.
					tt.enqueue(ctx, cleanup)
				}
				return nil
			}
			tt.enqueue(ctx, cleanup)

			firstErr := ctx.Close()
			if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
				t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
			}
			if !errors.Is(firstErr, ErrHostCleanupPending) {
				t.Fatalf("first Close error = %v, want ErrHostCleanupPending", firstErr)
			}
			if calls != 1 || tt.pendingCount(ctx) != 1 {
				t.Fatalf("after first Close: callback calls=%d pending entries=%d, want 1/1", calls, tt.pendingCount(ctx))
			}
			if ctx.closed || !ctx.closing {
				t.Fatalf("context after first Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
			}
			if err := ctx.ValidateCleanup(); err != nil {
				t.Fatalf("cleanup ledger after reentrant queue handoff: %v", err)
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("retry Close: %v", err)
			}
			if calls != 2 || tt.pendingCount(ctx) != 0 {
				t.Fatalf("after retry: callback calls=%d pending entries=%d, want 2/0", calls, tt.pendingCount(ctx))
			}
			if !ctx.closed || ctx.closing {
				t.Fatalf("final context state: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
			}
			if err := ctx.ValidateCleanup(); err != nil {
				t.Fatalf("final cleanup ledger: %v", err)
			}
		})
	}
}


func TestContextCloseReentrantCrossQueueHandoffRespectsPhaseOrder(t *testing.T) {
	t.Run("Enumerator hands off to Host lease in a later pass", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		enumeratorCalls, leaseCalls := 0, 0
		var nestedCloseErr error
		ctx.retainPendingEnumeratorCleanup(func() error {
			enumeratorCalls++
			nestedCloseErr = ctx.Close()
			ctx.retainPendingHostLeaseCleanup(func() error {
				leaseCalls++
				return nil
			})
			return nil
		})

		// Close detaches all three pre-class queues before draining any of them,
		// so a callback that registers work for a later sub-phase of the same
		// group is deliberately deferred: this pass already crossed that phase
		// boundary, and running the new obligation here would hide the handoff.
		firstErr := ctx.Close()
		if !errors.Is(firstErr, ErrHostCleanupPending) {
			t.Fatalf("first Close error = %v, want ErrHostCleanupPending for the deferred Host lease", firstErr)
		}
		if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
			t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
		}
		if enumeratorCalls != 1 || leaseCalls != 0 || ctx.closed {
			t.Fatalf("after first Close: enumerator=%d lease=%d closed=%v, want 1/0/false",
				enumeratorCalls, leaseCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("cleanup ledger after cross-queue handoff: %v", err)
		}

		if err := ctx.Close(); err != nil {
			t.Fatalf("second Close should drain the handed-off Host lease: %v", err)
		}
		if enumeratorCalls != 1 || leaseCalls != 1 || !ctx.closed {
			t.Fatalf("callbacks enumerator=%d lease=%d closed=%v, want 1/1/true",
				enumeratorCalls, leaseCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("final cleanup ledger: %v", err)
		}
	})

	t.Run("Host lease hands back to earlier Enumerator phase", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		leaseCalls, enumeratorCalls := 0, 0
		var nestedCloseErr error
		ctx.retainPendingHostLeaseCleanup(func() error {
			leaseCalls++
			nestedCloseErr = ctx.Close()
			ctx.retainPendingEnumeratorCleanup(func() error {
				enumeratorCalls++
				return nil
			})
			return nil
		})

		firstErr := ctx.Close()
		if !errors.Is(firstErr, ErrHostCleanupPending) {
			t.Fatalf("first Close error = %v, want ErrHostCleanupPending", firstErr)
		}
		if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
			t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
		}
		if leaseCalls != 1 || enumeratorCalls != 0 || ctx.closed {
			t.Fatalf("after first Close: lease=%d enumerator=%d closed=%v, want 1/0/false",
				leaseCalls, enumeratorCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("cleanup ledger after cross-queue handoff: %v", err)
		}

		if err := ctx.Close(); err != nil {
			t.Fatalf("retry Close: %v", err)
		}
		if leaseCalls != 1 || enumeratorCalls != 1 || !ctx.closed {
			t.Fatalf("after retry: lease=%d enumerator=%d closed=%v, want 1/1/true",
				leaseCalls, enumeratorCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("final cleanup ledger: %v", err)
		}
	})
}


func TestContextCloseSkipsQueueEntryCompletedByExternalOwner(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, func() error) error
		queue func(*EvaluationContext) []trackedCleanupObligation
	}{
		{
			name: "Enumerator",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) error {
				ctx.retainPendingEnumeratorCleanup(cleanup)
				return nil
			},
			queue: func(ctx *EvaluationContext) []trackedCleanupObligation { return ctx.pendingEnumeratorCleanup },
		},
		{
			name: "Host Lease",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) error {
				ctx.retainPendingHostLeaseCleanup(cleanup)
				return nil
			},
			queue: func(ctx *EvaluationContext) []trackedCleanupObligation { return ctx.pendingHostLeaseCleanup },
		},
		{
			name: "Host transaction",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) error {
				return ctx.RetainHostArgumentTransactionCleanup(cleanup)
			},
			queue: func(ctx *EvaluationContext) []trackedCleanupObligation { return ctx.pendingTransactionCleanup },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			releases := 0
			release := func() error {
				releases++
				return nil
			}
			if err := tt.enqueue(ctx, release); err != nil {
				t.Fatalf("enqueue cleanup: %v", err)
			}
			entries := tt.queue(ctx)
			if len(entries) != 1 || entries[0].token == nil {
				t.Fatalf("queued entries = %d, token=%v; want one tracked entry", len(entries), len(entries) == 1 && entries[0].token != nil)
			}

			// Simulate an adapter/secondary owner finishing the shared release
			// while the original Context queue entry is still outstanding.
			if err := release(); err != nil {
				t.Fatalf("external owner release: %v", err)
			}
			if !entries[0].token.Complete() {
				t.Fatal("external owner could not complete the shared cleanup token")
			}
			if !entries[0].token.IsCompleted() {
				t.Fatal("completed token was not observable as completed")
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("Close should discard stale completed queue entry: %v", err)
			}
			if releases != 1 {
				t.Fatalf("release callback calls = %d, want exactly 1", releases)
			}
			if len(tt.queue(ctx)) != 0 || !ctx.closed {
				t.Fatalf("final queue length=%d closed=%v, want 0/true", len(tt.queue(ctx)), ctx.closed)
			}
			if pending := ctx.cleanupDependencies.Pending(); pending != 0 {
				t.Fatalf("pending cleanup tokens = %d, want 0", pending)
			}
			if err := ctx.ValidateCleanup(); err != nil {
				t.Fatalf("final cleanup validation: %v", err)
			}
		})
	}
}

// Source: internal/interpreter/context_close_reentrant_static_enqueue_test.go
type contextStaticEnqueueState struct {
	instance *classInstance
	late *Environment
	triggerCalls int
	lateCalls int
}

type contextStaticEnqueueTrigger struct { state *contextStaticEnqueueState }

func (o *contextStaticEnqueueTrigger) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextStaticEnqueueTrigger{state:o.state}, nil
}
func (o *contextStaticEnqueueTrigger) Close() error {
	o.state.triggerCalls++
	if o.state.triggerCalls == 1 {
		o.state.instance.staticLocals["late"] = o.state.late
	}
	return nil
}

type contextLateStaticObject struct { state *contextStaticEnqueueState }
func (o *contextLateStaticObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextLateStaticObject{state:o.state}, nil
}
func (o *contextLateStaticObject) Close() error {
	o.state.lateCalls++
	return nil
}

func TestEvaluationContextCloseRetainsClassWithReentrantStaticEnvironment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &contextStaticEnqueueState{}
	first := NewEnvironment()
	if err := first.Declare("trigger", runtime.ObjectValue(&contextStaticEnqueueTrigger{state:state}), false); err != nil {
		t.Fatalf("declare trigger: %v", err)
	}
	late := NewEnvironment()
	if err := late.Declare("late", runtime.ObjectValue(&contextLateStaticObject{state:state}), false); err != nil {
		t.Fatalf("declare late resource: %v", err)
	}
	instance := &classInstance{
		context:ctx,
		class:&classDefinition{module:&ast.Module{Name:"ContextReentrantStaticProbe"}},
		fields:NewEnvironment(),
		staticLocals:map[string]*Environment{"worker":first},
	}
	state.instance, state.late = instance, late
	ctx.registerClassInstance(instance)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context after first Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after first Close = %d, want 1", got)
	}
	if instance.disposed {
		t.Fatal("class instance marked disposed while reentrant Static cleanup remained")
	}
	if got := instance.staticLocals["late"]; got != late {
		t.Fatalf("late Static environment = %p, want %p", got, late)
	}
	if state.triggerCalls != 1 || state.lateCalls != 0 {
		t.Fatalf("first Close release calls: trigger=%d late=%d, want 1/0", state.triggerCalls, state.lateCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain retained class cleanup: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context after retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after retry = %d, want 0", got)
	}
	if !instance.disposed || instance.staticLocals != nil {
		t.Fatalf("instance after retry: disposed=%v staticLocals=%v, want true/nil", instance.disposed, instance.staticLocals)
	}
	if state.triggerCalls != 1 || state.lateCalls != 1 {
		t.Fatalf("final Release calls: trigger=%d late=%d, want 1/1", state.triggerCalls, state.lateCalls)
	}
}

// Source: internal/interpreter/context_close_retention_admission_test.go
func TestContextRejectsCleanupRetentionBetweenFailedCloseAttempts(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseErr := errors.New("transient transaction cleanup failure")
	originalCalls := 0
	newCalls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		originalCalls++
		if originalCalls == 1 {
			return releaseErr
		}
		return nil
	}); err != nil {
		t.Fatalf("retain original cleanup: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, releaseErr) {
		t.Fatalf("first Context.Close = %v, want original cleanup failure", err)
	}
	if !ctx.closingState.Load() || ctx.closedState.Load() || ctx.closeActive.Load() {
		t.Fatalf("state between Close attempts: closing=%t closed=%t active=%t, want true/false/false",
			ctx.closingState.Load(), ctx.closedState.Load(), ctx.closeActive.Load())
	}

	err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		newCalls++
		return nil
	})
	if !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("retention between Close attempts = %v, want ErrEvaluationContextClosed", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if originalCalls != 2 {
		t.Fatalf("original cleanup calls = %d, want 2 (one failure and one retry)", originalCalls)
	}
	if newCalls != 0 {
		t.Fatalf("late cleanup calls = %d, want 0; rejected work must remain caller-owned", newCalls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() {
		t.Fatalf("final state: closing=%t closed=%t, want false/true",
			ctx.closingState.Load(), ctx.closedState.Load())
	}
}

// Source: internal/interpreter/context_close_with_events_callback_dependency_test.go
func TestEvaluationContextCloseRetainsModuleStaticUntilWithEventsCallbackDrains(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "CallbackLeaseTeardownProbe",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New CallbackLeaseTeardownProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	// Model an admitted WithEvents callback that is currently executing host
	// code. Context.Close must invalidate future callback admission but cannot
	// tear down fields, Static state, or module parents until this lease drains.
	instance.eventMu.Lock()
	instance.withEventsGeneration["source"] = 7
	instance.eventMu.Unlock()
	if !instance.beginWithEventsCallback("source", 7) {
		t.Fatal("failed to acquire WithEvents callback lease")
	}

	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "WithEventsCallbackDependency"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"held": staticEnvironment},
	}
	ctx.modules["witheventscallbackdependency"] = module

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCallbacksInProgress) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCallbacksInProgress", firstErr)
	}
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if instance.isDisposed() {
		t.Fatal("instance disposed while WithEvents callback lease remained active")
	}
	if staticEnvironment.closed || moduleVariables.closed || ctx.closed {
		t.Fatalf("dependent teardown advanced with callback active: Static=%v module=%v context=%v",
			staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
	if len(ctx.classInstances) != 1 || ctx.classInstances[0] != instance {
		t.Fatalf("class registry after blocked Close = %d entries, want the live callback owner", len(ctx.classInstances))
	}
	if instance.beginWithEventsCallback("source", 7) {
		instance.endWithEventsCallback()
		t.Fatal("new callback was admitted after Context.Close began disposal")
	}

	instance.endWithEventsCallback()
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after callback drained: %v", err)
	}
	if !instance.isDisposed() || !staticEnvironment.closed || !moduleVariables.closed || !ctx.closed {
		t.Fatalf("retry teardown incomplete: disposed=%v Static=%v module=%v context=%v",
			instance.isDisposed(), staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class registry after successful retry = %d, want 0", len(ctx.classInstances))
	}
}

// Source: internal/interpreter/context_close_with_events_partial_reentrant_test.go
func TestEvaluationContextCloseRetriesPartialWithEventsCleanupAfterReentrantTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordPartialWithEventsTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextClosePartialWithEventsProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RecordPartialWithEventsTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextClosePartialWithEventsProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	alphaCalls := 0
	betaCalls := 0
	alphaFailure := errors.New("temporary alpha unsubscribe failure")
	var reentrantCloseErr, reentrantReleaseErr error
	instance.withEventsMu.Lock()
	instance.withEventsUnsubs = map[string][]func(){
		"alpha": {
			func() {
				alphaCalls++
				if alphaCalls == 1 {
					panic(alphaFailure)
				}
			},
		},
		"beta": {
			func() {
				betaCalls++
				reentrantCloseErr = ctx.Close()
				reentrantReleaseErr = ctx.ReleaseObject(value)
			},
		},
	}
	instance.withEventsMu.Unlock()
	instance.eventMu.Lock()
	instance.withEventsGeneration = map[string]uint64{"alpha": 1, "beta": 1}
	instance.eventMu.Unlock()

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if !errors.Is(firstErr, alphaFailure) {
		t.Fatalf("first Context.Close error = %v, want original alpha unsubscribe failure", firstErr)
	}
	if !errors.Is(reentrantCloseErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("reentrant Context.Close error = %v, want ErrEvaluationContextCloseReentrant", reentrantCloseErr)
	}
	if !errors.Is(reentrantReleaseErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("reentrant ReleaseObject error = %v, want ErrClassInstanceDisposalInProgress", reentrantReleaseErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context after partial cleanup: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() || ctx.classInstanceCount() != 1 {
		t.Fatalf("instance ownership after partial cleanup: disposed=%v registered=%d, want false/1",
			instance.isDisposed(), ctx.classInstanceCount())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after first Close = %d, want exactly 1", terminateCalls)
	}
	instance.withEventsMu.Lock()
	alphaPending := len(instance.withEventsUnsubs["alpha"])
	betaPending := len(instance.withEventsUnsubs["beta"])
	instance.withEventsMu.Unlock()
	if alphaPending != 1 || betaPending != 0 {
		t.Fatalf("pending unsubscribe obligations after first Close: alpha=%d beta=%d, want 1/0",
			alphaPending, betaPending)
	}
	if alphaCalls != 1 || betaCalls != 1 {
		t.Fatalf("first-pass unsubscribe calls: alpha=%d beta=%d, want 1/1", alphaCalls, betaCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context after retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
	if ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final instance state: registered=%d disposed=%v, want 0/true",
			ctx.classInstanceCount(), instance.isDisposed())
	}
	if alphaCalls != 2 || betaCalls != 1 {
		t.Fatalf("unsubscribe calls after retry: alpha=%d beta=%d, want 2/1",
			alphaCalls, betaCalls)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate replayed during retry: calls=%d, want 1", terminateCalls)
	}
}
