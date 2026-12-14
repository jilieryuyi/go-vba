package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
