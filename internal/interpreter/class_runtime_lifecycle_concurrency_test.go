package interpreter

import (
	"errors"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassInstanceRetainAndAliveChecksSynchronizeTerminationTransitions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "ConcurrentTerminationProbe", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ConcurrentTerminationProbe"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)

	const iterations = 2000
	start := make(chan struct{})
	var workers sync.WaitGroup
	var failureMu sync.Mutex
	var failures []error
	recordFailure := func(err error) {
		failureMu.Lock()
		failures = append(failures, err)
		failureMu.Unlock()
	}

	workers.Add(1)
	go func() {
		defer workers.Done()
		<-start
		for i := 0; i < iterations; i++ {
			instance.referenceMu.Lock()
			instance.terminating = i%2 == 0
			instance.referenceMu.Unlock()
		}
	}()

	for worker := 0; worker < 4; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			for i := 0; i < iterations; i++ {
				if aliveErr := instance.ensureAlive(); aliveErr != nil && !errors.Is(aliveErr, ErrObjectDisposed) {
					recordFailure(aliveErr)
				}
				lease, retainErr := instance.RetainObjectReference()
				if retainErr != nil {
					if !errors.Is(retainErr, ErrEvaluationContextClosed) {
						recordFailure(retainErr)
					}
					continue
				}
				if closeErr := lease.Close(); closeErr != nil {
					recordFailure(closeErr)
				}
			}
		}()
	}

	close(start)
	workers.Wait()
	if len(failures) != 0 {
		t.Fatalf("concurrent lifecycle operations returned unexpected errors: %v", failures)
	}

	instance.referenceMu.Lock()
	instance.terminating = false
	references := instance.references
	instance.referenceMu.Unlock()
	if references != 0 {
		t.Fatalf("reference count after concurrent retain/release = %d, want 0", references)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release probe: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestHostByRefRecoveryTaskIDsNeverWrapOrReuse(t *testing.T) {
	instance := &classInstance{nextByRefRecoveryID: ^uint64(0) - 1}

	if got := instance.nextHostByRefRecoveryIDLocked(); got != ^uint64(0) {
		t.Fatalf("last available recovery task ID = %d, want %d", got, ^uint64(0))
	}
	if got := instance.nextHostByRefRecoveryIDLocked(); got != 0 {
		t.Fatalf("recovery task ID after exhaustion = %d, want reserved zero sentinel", got)
	}
	if !instance.byRefRecoveryIDExhausted {
		t.Fatal("recovery task ID exhaustion was not made sticky")
	}
	if got := instance.nextHostByRefRecoveryIDLocked(); got != 0 {
		t.Fatalf("repeated exhausted allocation = %d, want zero sentinel", got)
	}
	if instance.nextByRefRecoveryID != ^uint64(0) {
		t.Fatalf("recovery task ID counter wrapped or changed after exhaustion: %d", instance.nextByRefRecoveryID)
	}
}
