package interpreter

import (
	"sync"
	"testing"
)

func TestClassInstanceRegistrySupportsConcurrentRegisterSnapshotAndUnregister(t *testing.T) {
	const count = 64
	ctx := &EvaluationContext{}
	instances := make([]*classInstance, count)
	start := make(chan struct{})
	registered := make(chan struct{}, count)
	var wg sync.WaitGroup

	for i := range instances {
		instances[i] = &classInstance{}
		wg.Add(1)
		go func(instance *classInstance) {
			defer wg.Done()
			<-start
			ctx.registerClassInstance(instance)
			registered <- struct{}{}
		}(instances[i])
	}
	close(start)
	for range instances {
		<-registered
	}

	snapshot := ctx.snapshotClassInstances()
	if len(snapshot) != count {
		t.Fatalf("registry snapshot contains %d instances, want %d", len(snapshot), count)
	}
	seen := make(map[*classInstance]bool, count)
	for _, instance := range snapshot {
		if instance == nil {
			t.Fatal("registry snapshot contains a nil instance")
		}
		if seen[instance] {
			t.Fatal("registry snapshot contains a duplicate instance")
		}
		seen[instance] = true
	}
	if got := ctx.classInstanceCount(); got != count {
		t.Fatalf("registry count = %d, want %d", got, count)
	}

	start = make(chan struct{})
	for _, instance := range instances {
		wg.Add(1)
		go func(instance *classInstance) {
			defer wg.Done()
			<-start
			ctx.unregisterClassInstance(instance)
		}(instance)
	}
	close(start)
	wg.Wait()

	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registry count after concurrent unregister = %d, want 0", got)
	}
	if got := len(ctx.snapshotClassInstances()); got != 0 {
		t.Fatalf("final registry snapshot contains %d instances, want 0", got)
	}
}
