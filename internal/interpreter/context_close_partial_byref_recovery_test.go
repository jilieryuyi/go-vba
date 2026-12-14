package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
