package interpreter

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type concurrentDisposeRetryState struct {
	attempts atomic.Int32
	entered  chan struct{}
	resume   chan struct{}
}

type concurrentDisposeRetryObject struct {
	state *concurrentDisposeRetryState
}

func (o *concurrentDisposeRetryObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &concurrentDisposeRetryObject{state: o.state}, nil
}

func (o *concurrentDisposeRetryObject) Close() error {
	switch attempt := o.state.attempts.Add(1); attempt {
	case 1:
		return errors.New("initial cleanup failure")
	case 2:
		close(o.state.entered)
		<-o.state.resume
	}
	return nil
}

func TestConcurrentRetriesOfPartiallyDisposedClassInstanceAreSerialized(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &concurrentDisposeRetryState{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	fields := NewEnvironment()
	if err := fields.Declare("resource", runtime.ObjectValue(&concurrentDisposeRetryObject{state: state}), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class:   &classDefinition{module: &ast.Module{Name: "ConcurrentDisposeRetryProbe"}},
		fields:  fields,
	}

	value := runtime.ObjectValue(instance)
	if err := ctx.ReleaseObject(value); err == nil {
		t.Fatal("initial disposal succeeded despite injected cleanup failure")
	}
	if instance.isDisposed() {
		t.Fatal("instance was marked disposed after failed initial cleanup")
	}
	if got := state.attempts.Load(); got != 1 {
		t.Fatalf("initial resource Close attempts = %d, want 1", got)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			results <- ctx.ReleaseObject(value)
		}()
	}
	close(start)

	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("one concurrent retry did not enter resource cleanup")
	}

	// Keep the winning callback blocked until the other caller has observed
	// the in-progress guard. This makes the serialization assertion deterministic.
	var losingErr error
	select {
	case losingErr = <-results:
	case <-time.After(2 * time.Second):
		close(state.resume)
		t.Fatal("second concurrent caller did not return while cleanup was blocked")
	}
	if !errors.Is(losingErr, ErrClassInstanceDisposalInProgress) {
		close(state.resume)
		t.Fatalf("concurrent losing retry = %v, want ErrClassInstanceDisposalInProgress", losingErr)
	}

	close(state.resume)
	select {
	case winningErr := <-results:
		if winningErr != nil {
			t.Fatalf("winning concurrent retry failed: %v", winningErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("winning concurrent retry did not finish after callback resumed")
	}

	if !instance.isDisposed() {
		t.Fatal("instance remained undisposed after winning retry completed")
	}
	if got := state.attempts.Load(); got != 2 {
		t.Fatalf("resource Close attempts = %d, want exactly 2", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
