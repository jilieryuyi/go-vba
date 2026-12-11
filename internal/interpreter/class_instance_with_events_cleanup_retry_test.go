package interpreter

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassInstanceDisposeRetainsFailedWithEventsCleanupForRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicCause := errors.New("unsubscribe failed once")
	panicCalls := 0
	successCalls := 0
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "WithEventsCleanupProbe"}},
		fields: NewEnvironment(),
		withEventsUnsubs: map[string][]func(){
			"source": {
				func() {
					panicCalls++
					if panicCalls == 1 {
						panic(panicCause)
					}
				},
				func() {
					successCalls++
				},
			},
		},
		withEventsGeneration: make(map[string]uint64),
		listeners: make(map[string]map[uint64]EventHandler),
	}
	ctx.registerClassInstance(instance)

	firstErr := instance.dispose()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first dispose error = %v, want original unsubscribe panic", firstErr)
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while an unsubscribe callback remained")
	}
	if len(ctx.classInstances) != 1 || ctx.classInstances[0] != instance {
		t.Fatal("instance with pending event cleanup was removed from context registry")
	}
	if instance.fields != nil {
		t.Fatal("field environment was not released despite unsubscribe failure")
	}
	if panicCalls != 1 || successCalls != 1 {
		t.Fatalf("first dispose calls: failed=%d successful=%d, want 1/1",
			panicCalls, successCalls)
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry dispose: %v", err)
	}
	if !instance.disposed || len(ctx.classInstances) != 0 {
		t.Fatalf("retry did not finish disposal: disposed=%v registered=%d",
			instance.disposed, len(ctx.classInstances))
	}
	if panicCalls != 2 || successCalls != 1 {
		t.Fatalf("retry calls: failed=%d successful=%d, want 2/1",
			panicCalls, successCalls)
	}
}


func TestClassInstanceDisposeAggregatesEventFieldAndStaticCleanupRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fieldProbe := &classDisposalProbe{failures: 1}
	staticProbe := &classDisposalProbe{failures: 1}
	unsubscribeCause := errors.New("event unsubscribe failed once")
	unsubscribeCalls := 0
	successfulUnsubscribeCalls := 0

	fields := NewEnvironment()
	if err := fields.Declare("fieldOwner", runtime.ObjectValue(fieldProbe), false); err != nil {
		t.Fatalf("declare field cleanup probe: %v", err)
	}
	staticEnvironment := NewEnvironment()
	if err := staticEnvironment.Declare("staticOwner", runtime.ObjectValue(staticProbe), false); err != nil {
		t.Fatalf("declare Static cleanup probe: %v", err)
	}

	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "AggregateCleanupRetry"}},
		fields: fields,
		staticLocals: map[string]*Environment{"procedure": staticEnvironment},
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: map[string][]func(){
			"source": {
				func() {
					unsubscribeCalls++
					if unsubscribeCalls == 1 {
						panic(unsubscribeCause)
					}
				},
				func() { successfulUnsubscribeCalls++ },
			},
		},
		withEventsGeneration: make(map[string]uint64),
	}
	ctx.registerClassInstance(instance)

	firstErr := instance.dispose()
	if !errors.Is(firstErr, unsubscribeCause) {
		t.Fatalf("first dispose error = %v, want event unsubscribe failure", firstErr)
	}
	if fieldProbe.closeCalls != 1 || staticProbe.closeCalls != 1 {
		t.Fatalf("first resource cleanup calls: field=%d Static=%d, want 1/1",
			fieldProbe.closeCalls, staticProbe.closeCalls)
	}
	if unsubscribeCalls != 1 || successfulUnsubscribeCalls != 1 {
		t.Fatalf("first event cleanup calls: failed=%d successful=%d, want 1/1",
			unsubscribeCalls, successfulUnsubscribeCalls)
	}
	if instance.disposed || instance.fields == nil || len(instance.staticLocals) != 1 {
		t.Fatalf("failed cleanup obligations were not retained: disposed=%t fieldsNil=%t static=%d",
			instance.disposed, instance.fields == nil, len(instance.staticLocals))
	}
	if len(instance.withEventsUnsubs["source"]) != 1 {
		t.Fatalf("pending event unsubscriptions = %d, want only the failed callback",
			len(instance.withEventsUnsubs["source"]))
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry aggregate disposal: %v", err)
	}
	if fieldProbe.closeCalls != 2 || staticProbe.closeCalls != 2 {
		t.Fatalf("retry resource cleanup calls: field=%d Static=%d, want 2/2",
			fieldProbe.closeCalls, staticProbe.closeCalls)
	}
	if unsubscribeCalls != 2 || successfulUnsubscribeCalls != 1 {
		t.Fatalf("retry event cleanup calls: failed=%d successful=%d, want 2/1",
			unsubscribeCalls, successfulUnsubscribeCalls)
	}
	if !instance.disposed || instance.fields != nil || len(instance.staticLocals) != 0 ||
		len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("aggregate disposal incomplete: disposed=%t fieldsNil=%t static=%d eventKeys=%d",
			instance.disposed, instance.fields == nil, len(instance.staticLocals), len(instance.withEventsUnsubs))
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("disposed instance remains registered in context: %d", len(ctx.classInstances))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestClassInstanceDisposeSynchronizesPendingWithEventsRegistryRead(t *testing.T) {
	// Exercise the disposal-side pending-obligation snapshot concurrently with
	// detach requests. The registry is owned by withEventsMu; -race must not
	// observe finishDisposeUnderGuard reading it under the unrelated eventMu.
	for iteration := 0; iteration < 100; iteration++ {
		instance := &classInstance{
			withEventsUnsubs: map[string][]func(){
				"alpha": {func() {}},
				"beta":  {func() {}},
			},
			withEventsGeneration: map[string]uint64{"alpha": 1, "beta": 1},
			listeners: make(map[string]map[uint64]EventHandler),
		}

		var group sync.WaitGroup
		group.Add(5)
		for worker := 0; worker < 4; worker++ {
			go func() {
				defer group.Done()
				if err := instance.detachWithEvents(); err != nil {
					t.Errorf("detachWithEvents: %v", err)
				}
			}()
		}
		go func() {
			defer group.Done()
			if err := instance.finishDisposeUnderGuard(); err != nil &&
				!errors.Is(err, ErrClassInstanceCleanupPending) &&
				!errors.Is(err, ErrClassInstanceCallbacksInProgress) {
				t.Errorf("finishDisposeUnderGuard: %v", err)
			}
		}()
		group.Wait()
	}
}


func TestClassInstanceDisposeWaitsForConcurrentWithEventsDetach(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentDetachDisposalProbe"}},
		fields: NewEnvironment(),
		withEventsUnsubs: map[string][]func(){
			"source": {
				func() {
					close(started)
					<-release
				},
			},
		},
		withEventsGeneration: make(map[string]uint64),
		listeners: make(map[string]map[uint64]EventHandler),
	}

	detachDone := make(chan error, 1)
	go func() {
		detachDone <- instance.detachWithEvents()
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("unsubscribe callback did not start")
	}

	// A second detach request coalesces into the active pass. Disposal must
	// not interpret the temporarily empty registry as completed cleanup.
	err := instance.finishDisposeUnderGuard()
	if !errors.Is(err, ErrClassInstanceCleanupPending) {
		t.Fatalf("dispose during active detach error = %v, want cleanup-pending", err)
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while unsubscribe callback was still running")
	}
	if instance.fields == nil {
		t.Fatal("field environment released while unsubscribe callback was still running")
	}

	close(release)
	select {
	case err := <-detachDone:
		if err != nil {
			t.Fatalf("active detach: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active detach did not finish after unsubscribe callback returned")
	}

	if err := instance.finishDisposeUnderGuard(); err != nil {
		t.Fatalf("dispose after detach completed: %v", err)
	}
	if !instance.disposed || instance.fields != nil {
		t.Fatalf("final disposal incomplete: disposed=%t fieldsNil=%t", instance.disposed, instance.fields == nil)
	}
}
