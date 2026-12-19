package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/context_class_terminate_cleanup_handoff_test.go
func TestClassTerminateHostCleanupHandoffKeepsContextRetryable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cleanupFailure := errors.New("Host lease registered by Class_Terminate is still busy")
	terminationCalls := 0
	cleanupAttempts := 0

	if err := ctx.RegisterBuiltinFunction("RegisterDeferredTerminateCleanup", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		ctx.retainPendingHostLeaseCleanup(func() error {
			cleanupAttempts++
			if cleanupAttempts == 1 {
				return cleanupFailure
			}
			return nil
		})
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminateCleanupHandoff",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RegisterDeferredTerminateCleanup()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New TerminateCleanupHandoff")); err != nil {
		t.Fatalf("construct class instance: %v", err)
	}

	// Class_Terminate runs after the pre-class cleanup batches have been
	// drained. Any Host cleanup it transfers must therefore keep the context
	// alive for a later Close rather than being silently abandoned.
	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close succeeded although Class_Terminate registered new Host cleanup")
	}
	if terminationCalls != 1 || cleanupAttempts != 0 {
		t.Fatalf("after first Close: terminate=%d cleanup=%d, want 1/0", terminationCalls, cleanupAttempts)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: closed=%v closing=%v, want retryable teardown", ctx.closed, ctx.closing)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("retained Host cleanup count = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	// The next Close must run the transferred cleanup before it can close the
	// dependent environments. A failed release remains queued for one more
	// retry, while Class_Terminate must not be replayed.
	secondErr := ctx.Close()
	if !errors.Is(secondErr, cleanupFailure) || !errors.Is(secondErr, ErrHostCleanupPending) {
		t.Fatalf("second Close error = %v, want Host cleanup failure and retryable-cleanup sentinel", secondErr)
	}
	if terminationCalls != 1 || cleanupAttempts != 1 {
		t.Fatalf("after second Close: terminate=%d cleanup=%d, want 1/1", terminationCalls, cleanupAttempts)
	}
	if ctx.closed || !ctx.closing || len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("after second Close: closed=%v closing=%v pending=%d", ctx.closed, ctx.closing, len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close should finish transferred Host cleanup: %v", err)
	}
	if terminationCalls != 1 || cleanupAttempts != 2 {
		t.Fatalf("final calls: terminate=%d cleanup=%d, want 1/2", terminationCalls, cleanupAttempts)
	}
	if !ctx.closed || ctx.closing || len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("final state: closed=%v closing=%v pending=%d", ctx.closed, ctx.closing, len(ctx.pendingHostLeaseCleanup))
	}
}

func TestClassTerminateCannotResetModuleStaticScopesDuringContextTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	staticEnvironment := NewEnvironment()
	module := &moduleRuntime{
		module: &ast.Module{Name: "Standard"},
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}
	ctx.modules["standard"] = module

	var nestedResetErr error
	var terminationCalls int
	var registryEntriesDuringTerminate int
	if err := ctx.RegisterBuiltinFunction("AttemptStaticResetDuringTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		registryEntriesDuringTerminate = len(module.staticLocals)
		nestedResetErr = ctx.ResetModuleStaticLocals("Standard")
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminateStaticResetProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("AttemptStaticResetDuringTerminate()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New TerminateStaticResetProbe")); err != nil {
		t.Fatalf("construct class instance: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should perform its own ordered Static reset after Class_Terminate: %v", err)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate callback calls = %d, want 1", terminationCalls)
	}
	if !errors.Is(nestedResetErr, ErrResetDuringExecution) {
		t.Fatalf("nested Static reset error = %v, want ErrResetDuringExecution", nestedResetErr)
	}
	if registryEntriesDuringTerminate != 1 {
		t.Fatalf("Static registry entries during Class_Terminate = %d, want 1", registryEntriesDuringTerminate)
	}
	if len(module.staticLocals) != 0 || !staticEnvironment.closed {
		t.Fatalf("context teardown did not reset Static storage after termination: entries=%d closed=%v",
			len(module.staticLocals), staticEnvironment.closed)
	}
	if !ctx.closed {
		t.Fatal("context did not finish teardown")
	}
}


func TestContextCloseDrainsStaticScopesRegisteredByClassTerminateAndRetainsReentrantWork(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "TerminateRegisteredStatic"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["terminateregisteredstatic"] = module

	initialState := &environmentCloseReentrantState{}
	initial := NewChildEnvironment(moduleVariables)
	lateState := &environmentCloseReentrantState{}
	late := NewChildEnvironment(moduleVariables)
	if err := late.Declare("resource", runtime.ObjectValue(&environmentCloseReentrantObject{state: lateState}), false); err != nil {
		t.Fatalf("declare late Static resource: %v", err)
	}
	initialObject := &environmentCloseReentrantObject{state: initialState}
	initialObject.onClose = func() {
		module.staticLocals["registered-during-static-release"] = late
	}
	if err := initial.Declare("trigger", runtime.ObjectValue(initialObject), false); err != nil {
		t.Fatalf("declare Static release trigger: %v", err)
	}

	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("RegisterStaticFromClassTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		module.staticLocals["registered-by-class-terminate"] = initial
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register Static handoff builtin: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "StaticRegisteringTerminator",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RegisterStaticFromClassTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register terminating class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New StaticRegisteringTerminator")); err != nil {
		t.Fatalf("construct terminating class: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrModuleStaticCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ErrModuleStaticCleanupPending", firstErr)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after first Close = %d, want 1", terminateCalls)
	}
	if initialState.closeCalls != 1 || !initial.closed {
		t.Fatalf("initial Static cleanup: Close calls=%d Environment closed=%v, want 1/true", initialState.closeCalls, initial.closed)
	}
	if module.staticLocals["registered-during-static-release"] != late {
		t.Fatal("Static registered by Release callback was lost during Context.Close")
	}
	if lateState.closeCalls != 0 || late.closed {
		t.Fatalf("late Static was cleaned in registration pass: Close calls=%d Environment closed=%v, want 0/false", lateState.closeCalls, late.closed)
	}
	if moduleVariables.closed || ctx.closed {
		t.Fatalf("parent/context closed with reentrant Static work: module parent=%v context=%v", moduleVariables.closed, ctx.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate replayed during retry: %d calls, want 1", terminateCalls)
	}
	if lateState.closeCalls != 1 || !late.closed {
		t.Fatalf("late Static cleanup after retry: Close calls=%d Environment closed=%v, want 1/true", lateState.closeCalls, late.closed)
	}
	if !moduleVariables.closed || !ctx.closed {
		t.Fatalf("final teardown state: module parent=%v context=%v, want true/true", moduleVariables.closed, ctx.closed)
	}
}


func TestContextCloseRetainsClassWhenTerminateEnqueuesByRefRecovery(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var instance *classInstance
	reference := &disposeRecoveryProbeReference{value: runtime.Long(99)}
	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("EnqueueContextCloseByRefRecovery", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		instance.byRefRecoveryMu.Lock()
		id := instance.nextHostByRefRecoveryIDLocked()
		instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id, argumentIndex: 0, reference: reference,
			original: runtime.Long(17), status: HostByRefCompensationPending,
		})
		instance.byRefRecoveryMu.Unlock()
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register recovery publisher: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseTerminateRecovery",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Class_Terminate",
			Body: parseStatementsForContext("EnqueueContextCloseByRefRecovery()"),
		}},
	}); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseTerminateRecovery")); err != nil {
		t.Fatalf("construct class: %v", err)
	}
	instances := ctx.snapshotClassInstances()
	if len(instances) != 1 {
		t.Fatalf("registered class instances before Close = %d, want 1", len(instances))
	}
	instance = instances[0]

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceByRefRecoveryPending) ||
		!errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ByRef pending and instance cleanup pending", firstErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if instance.disposed || ctx.classInstanceCount() != 1 {
		t.Fatalf("instance ownership after first Close: disposed=%v registered=%d, want false/1", instance.disposed, ctx.classInstanceCount())
	}
	if instance.PendingHostByRefCompensations() != 1 || terminateCalls != 1 {
		t.Fatalf("after first Close: recovery=%d terminate=%d, want 1/1",
			instance.PendingHostByRefCompensations(), terminateCalls)
	}
	if ctx.Variables == nil || ctx.rootVariables == nil {
		t.Fatal("Context.Close released dependent variable environments while ByRef recovery remained")
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("context-level ByRef recovery retry: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after context-level recovery = %d, want 17", got)
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 1 || stats.Queue.Total != 0 {
		t.Fatalf("context recovery stats after retry = %+v, want one registered instance and empty queue", stats)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close after recovery: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("final context state: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
	if ctx.classInstanceCount() != 0 || !instance.disposed {
		t.Fatalf("final class state: registered=%d disposed=%v, want 0/true", ctx.classInstanceCount(), instance.disposed)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate replayed across Close retry: %d calls, want exactly 1", terminateCalls)
	}
	if reference.attempts != 1 {
		t.Fatalf("Host restore attempts = %d, want exactly 1", reference.attempts)
	}
}

// Source: internal/interpreter/context_class_terminate_nested_release_test.go
// Class_Terminate may explicitly release another instance while EvaluationContext
// is walking its teardown snapshot. Removing that instance from the live registry
// must not skip later snapshot entries or invoke its terminator twice.
func TestEvaluationContextCloseHandlesNestedClassTerminateRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var targetTerminationCalls int
	var ownerTerminationCalls int
	var targetValue runtime.Variant

	if err := ctx.RegisterBuiltinFunction("ReleaseNestedTarget", func([]runtime.Variant) (runtime.Variant, error) {
		if err := ctx.ReleaseObject(targetValue); err != nil {
			return runtime.Empty(), err
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register nested release builtin: %v", err)
	}

	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedReleaseTarget",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkTargetTermination()"),
			},
		},
	}); err != nil {
		t.Fatalf("register target class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedReleaseOwner",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("ReleaseNestedTarget()\nMarkOwnerTermination()"),
			},
		},
	}); err != nil {
		t.Fatalf("register owner class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkTargetTermination", func([]runtime.Variant) (runtime.Variant, error) {
		targetTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register target marker: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkOwnerTermination", func([]runtime.Variant) (runtime.Variant, error) {
		ownerTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register owner marker: %v", err)
	}

	var err error
	targetValue, err = ctx.Evaluate(parseExpressionForContext("New NestedReleaseTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	ownerValue, err := ctx.Evaluate(parseExpressionForContext("New NestedReleaseOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	if _, err := targetValue.Object(); err != nil {
		t.Fatalf("target object: %v", err)
	}
	if _, err := ownerValue.Object(); err != nil {
		t.Fatalf("owner object: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context with nested Class_Terminate release: %v", err)
	}
	if targetTerminationCalls != 1 {
		t.Fatalf("target Class_Terminate calls = %d, want 1", targetTerminationCalls)
	}
	if ownerTerminationCalls != 1 {
		t.Fatalf("owner Class_Terminate calls = %d, want 1", ownerTerminationCalls)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("registered class instances after close = %d, want 0", len(ctx.classInstances))
	}
}

// Source: internal/interpreter/context_class_terminate_panic_test.go
func TestEvaluationContextCloseContinuesAfterClassTerminatePanicAndRetriesInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicCause := errors.New("Class_Terminate adapter panic")
	goodTerminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("PanicTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		panic(panicCause)
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkGoodTermination", func([]runtime.Variant) (runtime.Variant, error) {
		goodTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "GoodTeardownProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkGoodTermination()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PanicTeardownProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("PanicTerminate()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	goodValue, err := ctx.Evaluate(parseExpressionForContext("New GoodTeardownProbe"))
	if err != nil {
		t.Fatal(err)
	}
	badValue, err := ctx.Evaluate(parseExpressionForContext("New PanicTeardownProbe"))
	if err != nil {
		t.Fatal(err)
	}
	goodObject, _ := goodValue.Object()
	badObject, _ := badValue.Object()
	good := goodObject.(*classInstance)
	bad := badObject.(*classInstance)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want original Class_Terminate panic cause", firstErr)
	}
	if goodTerminationCalls != 1 || !good.disposed {
		t.Fatalf("later instance was not disposed after earlier panic: calls=%d disposed=%v",
			goodTerminationCalls, good.disposed)
	}
	if bad.disposed || bad.terminationDone == false {
		t.Fatalf("panicking instance state: disposed=%v terminationDone=%v, want retained after one-shot termination",
			bad.disposed, bad.terminationDone)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after panic: closed=%v closing=%v, want retryable teardown",
			ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !bad.disposed || !ctx.closed || ctx.closing {
		t.Fatalf("retry did not finish teardown: bad.disposed=%v closed=%v closing=%v",
			bad.disposed, ctx.closed, ctx.closing)
	}
	if goodTerminationCalls != 1 {
		t.Fatalf("successful Class_Terminate was repeated during retry: calls=%d, want 1", goodTerminationCalls)
	}
}
