package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type contextIsolationPanicOnceReference struct {
	value runtime.Variant
	writes int
	panicked bool
}

func (r *contextIsolationPanicOnceReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextIsolationPanicOnceReference) Write(value runtime.Variant) error {
	r.writes++
	if !r.panicked {
		r.panicked = true
		panic("context recovery isolation test panic")
	}
	r.value = value.Clone()
	return nil
}

type contextIsolationRecordingReference struct {
	value runtime.Variant
	writes int
}

func (r *contextIsolationRecordingReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextIsolationRecordingReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestContextByRefRecoveryContinuesAfterInstanceCallbackPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicking := &contextIsolationPanicOnceReference{value: runtime.Long(90)}
	later := &contextIsolationRecordingReference{value: runtime.Long(80)}

	first := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "ContextRecoveryPanickingInstance"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: panicking,
			original: runtime.Long(10), status: HostByRefCompensationFailed,
		}},
		nextByRefRecoveryID: 1,
	}
	second := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "ContextRecoveryLaterInstance"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 1, reference: later,
			original: runtime.Long(20), status: HostByRefCompensationFailed,
		}},
		nextByRefRecoveryID: 1,
	}
	ctx.registerClassInstance(first)
	ctx.registerClassInstance(second)

	err := ctx.RetryHostByRefCompensations()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("context recovery error = %v, want aggregated Host ByRef panic", err)
	}
	if panicking.writes != 1 {
		t.Fatalf("panicking instance callback writes = %d, want 1", panicking.writes)
	}
	if got, _ := later.value.Int64(); got != 20 || later.writes != 1 {
		t.Fatalf("later instance after earlier panic: value=%d writes=%d, want 20/1", got, later.writes)
	}
	firstTasks := first.HostByRefCompensationTasks()
	if len(firstTasks) != 1 || firstTasks[0].Status != HostByRefCompensationFailed ||
		firstTasks[0].FailureKind != HostByRefCompensationFailurePanic {
		t.Fatalf("panicking instance retained tasks = %+v, want one failed panic task", firstTasks)
	}
	if second.PendingHostByRefCompensations() != 0 {
		t.Fatalf("later instance pending tasks = %d, want 0", second.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 1 ||
		stats.Queue.Total != 1 || stats.Queue.Failed != 1 || stats.Queue.Panics != 1 {
		t.Fatalf("context recovery stats after isolated panic = %+v, want only first instance retained", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry panicking instance after transient panic: %v", err)
	}
	if got, _ := panicking.value.Int64(); got != 10 {
		t.Fatalf("panicking instance Host value after retry = %d, want 10", got)
	}
	if panicking.writes != 2 || later.writes != 1 {
		t.Fatalf("callback writes after retry = %d/%d, want 2/1; completed instance must not replay", panicking.writes, later.writes)
	}
	if stats := ctx.HostByRefRecoveryStats(); stats.InstancesWithPendingRecovery != 0 || stats.Queue.Total != 0 {
		t.Fatalf("context recovery stats after retry = %+v, want empty queues", stats)
	}
}
