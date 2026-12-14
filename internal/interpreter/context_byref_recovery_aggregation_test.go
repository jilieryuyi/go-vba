package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type contextRetryFailOnceReference struct {
	value runtime.Variant
	err   error
	writes int
}

func (r *contextRetryFailOnceReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextRetryFailOnceReference) Write(value runtime.Variant) error {
	r.writes++
	if r.err != nil {
		err := r.err
		r.err = nil
		return err
	}
	r.value = value.Clone()
	return nil
}

func newContextRetryInstance(ctx *EvaluationContext, name string, reference *contextRetryFailOnceReference, original int64) *classInstance {
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: name}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: reference,
			original: runtime.Long(int32(original)), status: HostByRefCompensationFailed,
		}},
		nextByRefRecoveryID: 1,
	}
	ctx.registerClassInstance(instance)
	return instance
}

func TestContextByRefRecoveryAttemptsAllInstancesAndAggregatesFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	firstFailure := errors.New("first instance restore failed")
	secondFailure := errors.New("second instance restore failed")
	firstRef := &contextRetryFailOnceReference{value: runtime.Long(91), err: firstFailure}
	secondRef := &contextRetryFailOnceReference{value: runtime.Long(92), err: secondFailure}
	first := newContextRetryInstance(ctx, "ContextRetryFirst", firstRef, 11)
	second := newContextRetryInstance(ctx, "ContextRetrySecond", secondRef, 22)

	err := ctx.RetryHostByRefCompensations()
	if !errors.Is(err, firstFailure) || !errors.Is(err, secondFailure) {
		t.Fatalf("aggregate retry error = %v, want both instance failures", err)
	}
	if firstRef.writes != 1 || secondRef.writes != 1 {
		t.Fatalf("first-pass restore attempts = %d/%d, want both instances attempted once",
			firstRef.writes, secondRef.writes)
	}
	if first.PendingHostByRefCompensations() != 1 || second.PendingHostByRefCompensations() != 1 {
		t.Fatalf("pending tasks after failed pass = %d/%d, want 1/1",
			first.PendingHostByRefCompensations(), second.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 2 ||
		stats.Queue.Total != 2 || stats.Queue.Failed != 2 {
		t.Fatalf("context recovery stats after failures = %+v, want two registered failed obligations", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry after transient failures: %v", err)
	}
	if got, _ := firstRef.value.Int64(); got != 11 {
		t.Fatalf("first Host value after retry = %d, want 11", got)
	}
	if got, _ := secondRef.value.Int64(); got != 22 {
		t.Fatalf("second Host value after retry = %d, want 22", got)
	}
	if firstRef.writes != 2 || secondRef.writes != 2 {
		t.Fatalf("total restore attempts = %d/%d, want 2/2", firstRef.writes, secondRef.writes)
	}
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 0 || stats.Queue.Total != 0 {
		t.Fatalf("context recovery stats after successful retry = %+v, want two registered instances and empty queues", stats)
	}
}
