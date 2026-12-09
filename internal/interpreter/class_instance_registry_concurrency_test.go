package interpreter

import (
	"sync"
	"sync/atomic"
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

func TestClassInstanceRegistrySnapshotsDuringConcurrentMutation(t *testing.T) {
	const count = 128
	ctx := &EvaluationContext{}
	instances := make([]*classInstance, count)
	for i := range instances {
		instances[i] = &classInstance{}
	}

	var running atomic.Bool
	running.Store(true)
	start := make(chan struct{})
	var workers sync.WaitGroup
	for _, instance := range instances {
		workers.Add(1)
		go func(instance *classInstance) {
			defer workers.Done()
			<-start
			ctx.registerClassInstance(instance)
			ctx.unregisterClassInstance(instance)
		}(instance)
	}

	readerDone := make(chan struct{})
	readerStarted := make(chan struct{})
	go func() {
		defer close(readerDone)
		snapshot := ctx.snapshotClassInstances()
		close(readerStarted)
		for running.Load() {
			seen := make(map[*classInstance]struct{}, len(snapshot))
			for _, instance := range snapshot {
				if instance == nil {
					t.Error("concurrent snapshot contains a nil instance")
					return
				}
				if _, exists := seen[instance]; exists {
					t.Error("concurrent snapshot contains a duplicate instance")
					return
				}
				seen[instance] = struct{}{}
			}
			_ = ctx.classInstanceCount()
			snapshot = ctx.snapshotClassInstances()
		}
	}()

	<-readerStarted
	close(start)
	workers.Wait()
	running.Store(false)
	<-readerDone
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registry count after concurrent mutations = %d, want 0", got)
	}
}
