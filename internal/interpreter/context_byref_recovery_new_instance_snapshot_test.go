package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextByRefRecoveryDefersNewlyRegisteredInstanceUntilNextPass(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	publisherRef := &crossInstanceRecoveryReference{value: runtime.Long(90)}
	newInstanceRef := &crossInstanceRecoveryReference{value: runtime.Long(80)}
	publisher := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPublisher"}},
	}
	ctx.registerClassInstance(publisher)

	var registered *classInstance
	published := false
	publisherRef.onWrite = func() {
		if published {
			return
		}
		published = true
		registered = &classInstance{
			context: ctx,
			class: &classDefinition{module: &ast.Module{Name: "RegisteredDuringRecovery"}},
		}
		ctx.registerClassInstance(registered)
		enqueueContextRecovery(registered, newInstanceRef, 20)
	}
	enqueueContextRecovery(publisher, publisherRef, 10)

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("first context recovery pass: %v", err)
	}
	if registered == nil {
		t.Fatal("Host callback did not register the new class instance")
	}
	if publisherRef.writes != 1 || newInstanceRef.writes != 0 {
		t.Fatalf("writes after first pass = publisher %d/new instance %d, want 1/0",
			publisherRef.writes, newInstanceRef.writes)
	}
	if registered.PendingHostByRefCompensations() != 1 {
		t.Fatalf("new instance pending recovery = %d, want 1", registered.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 1 || stats.Queue.Total != 1 {
		t.Fatalf("stats after first pass = %+v, want new instance registered with one pending task", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("second context recovery pass: %v", err)
	}
	if newInstanceRef.writes != 1 {
		t.Fatalf("new instance callback writes after second pass = %d, want 1", newInstanceRef.writes)
	}
	if got, _ := newInstanceRef.value.Int64(); got != 20 {
		t.Fatalf("new instance Host value = %d, want 20", got)
	}
	if registered.PendingHostByRefCompensations() != 0 {
		t.Fatalf("new instance pending recovery after second pass = %d, want 0",
			registered.PendingHostByRefCompensations())
	}
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 0 || stats.Queue.Total != 0 {
		t.Fatalf("stats after second pass = %+v, want both instances retained and all queues empty", stats)
	}
}
