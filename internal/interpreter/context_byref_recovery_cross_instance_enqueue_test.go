package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type crossInstanceRecoveryReference struct {
	value runtime.Variant
	onWrite func()
	writes int
}

func (r *crossInstanceRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *crossInstanceRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	if r.onWrite != nil {
		r.onWrite()
	}
	return nil
}

func enqueueContextRecovery(instance *classInstance, reference runtime.ArgumentReference, original int64) {
	instance.byRefRecoveryMu.Lock()
	id := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id: id, argumentIndex: int(id), reference: reference,
		original: runtime.Long(int32(original)), status: HostByRefCompensationPending,
	})
	instance.byRefRecoveryMu.Unlock()
}

func TestContextByRefRecoveryCrossInstanceEnqueueFollowsInstanceSnapshotOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	firstRef := &crossInstanceRecoveryReference{value: runtime.Long(90)}
	secondRef := &crossInstanceRecoveryReference{value: runtime.Long(80)}
	first := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "CrossEnqueueFirst"}},
	}
	second := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "CrossEnqueueSecond"}},
	}
	ctx.registerClassInstance(first)
	ctx.registerClassInstance(second)

	// The first instance publishes work to the not-yet-visited second
	// instance. The second publishes work back to the already-visited first.
	firstPublished, secondPublished := false, false
	firstRef.onWrite = func() {
		if !firstPublished {
			firstPublished = true
			enqueueContextRecovery(second, secondRef, 20)
		}
	}
	secondRef.onWrite = func() {
		if !secondPublished {
			secondPublished = true
			enqueueContextRecovery(first, firstRef, 10)
		}
	}
	enqueueContextRecovery(first, firstRef, 10)

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("first context recovery pass: %v", err)
	}
	if firstRef.writes != 1 || secondRef.writes != 1 {
		t.Fatalf("first-pass callback writes = %d/%d, want 1/1; later instance should be visited dynamically",
			firstRef.writes, secondRef.writes)
	}
	if got, _ := firstRef.value.Int64(); got != 10 {
		t.Fatalf("first Host value after first pass = %d, want 10", got)
	}
	if got, _ := secondRef.value.Int64(); got != 20 {
		t.Fatalf("second Host value after first pass = %d, want 20", got)
	}
	if first.PendingHostByRefCompensations() != 1 || second.PendingHostByRefCompensations() != 0 {
		t.Fatalf("pending tasks after first pass = %d/%d, want 1/0",
			first.PendingHostByRefCompensations(), second.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 1 || stats.Queue.Total != 1 {
		t.Fatalf("stats after first pass = %+v, want one task retained on earlier instance", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("second context recovery pass: %v", err)
	}
	if firstRef.writes != 2 || secondRef.writes != 1 {
		t.Fatalf("callback writes after second pass = %d/%d, want 2/1", firstRef.writes, secondRef.writes)
	}
	if first.PendingHostByRefCompensations() != 0 || second.PendingHostByRefCompensations() != 0 {
		t.Fatalf("pending tasks after second pass = %d/%d, want 0/0",
			first.PendingHostByRefCompensations(), second.PendingHostByRefCompensations())
	}
}
