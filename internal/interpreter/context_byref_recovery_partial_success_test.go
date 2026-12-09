package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextByRefRecoveryPartialSuccessDoesNotReplayCompletedInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	transientFailure := errors.New("second instance Host destination temporarily unavailable")
	firstRef := &contextRetryFailOnceReference{value: runtime.Long(91)}
	secondRef := &contextRetryFailOnceReference{value: runtime.Long(92), err: transientFailure}
	first := newContextRetryInstance(ctx, "ContextPartialSuccessFirst", firstRef, 11)
	second := newContextRetryInstance(ctx, "ContextPartialSuccessSecond", secondRef, 22)

	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, transientFailure) {
		t.Fatalf("first recovery pass error = %v, want second instance failure", err)
	}
	if firstRef.writes != 1 || secondRef.writes != 1 {
		t.Fatalf("first-pass Host writes = %d/%d, want 1/1", firstRef.writes, secondRef.writes)
	}
	if got, _ := firstRef.value.Int64(); got != 11 {
		t.Fatalf("first Host value after partial success = %d, want 11", got)
	}
	if got, _ := secondRef.value.Int64(); got != 92 {
		t.Fatalf("second Host value after failed restore = %d, want unchanged 92", got)
	}
	if first.PendingHostByRefCompensations() != 0 || second.PendingHostByRefCompensations() != 1 {
		t.Fatalf("pending tasks after partial success = %d/%d, want 0/1",
			first.PendingHostByRefCompensations(), second.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 1 ||
		stats.Queue.Total != 1 || stats.Queue.Failed != 1 {
		t.Fatalf("stats after partial success = %+v, want exactly one failed obligation", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry remaining instance: %v", err)
	}
	if firstRef.writes != 1 {
		t.Fatalf("completed first instance was replayed: writes=%d, want 1", firstRef.writes)
	}
	if secondRef.writes != 2 {
		t.Fatalf("remaining second instance writes=%d, want 2", secondRef.writes)
	}
	if got, _ := secondRef.value.Int64(); got != 22 {
		t.Fatalf("second Host value after retry = %d, want 22", got)
	}
	if first.PendingHostByRefCompensations() != 0 || second.PendingHostByRefCompensations() != 0 {
		t.Fatalf("pending tasks after final retry = %d/%d, want 0/0",
			first.PendingHostByRefCompensations(), second.PendingHostByRefCompensations())
	}
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 0 || stats.Queue.Total != 0 {
		t.Fatalf("stats after final retry = %+v, want empty recovery queues", stats)
	}
}
