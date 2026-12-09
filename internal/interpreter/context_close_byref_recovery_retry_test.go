package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
