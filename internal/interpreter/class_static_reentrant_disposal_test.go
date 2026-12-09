package interpreter

import (
	"errors"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type classStaticReentrantReleaseState struct {
	closeCalls int
	nestedErr error
	reenter func()
}

type classStaticReentrantReleaseObject struct {
	state *classStaticReentrantReleaseState
}

func (o *classStaticReentrantReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &classStaticReentrantReleaseObject{state: o.state}, nil
}

func (o *classStaticReentrantReleaseObject) Close() error {
	o.state.closeCalls++
	if o.state.reenter != nil {
		callback := o.state.reenter
		o.state.reenter = nil
		callback()
	}
	return nil
}

func TestClassStaticReleaseCallbackCannotReenterInstanceDisposal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "StaticReentrantDisposeProbe"}},
		fields: NewEnvironment(),
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs: make(map[string][]func()),
		listeners: make(map[string]map[uint64]EventHandler),
	}
	value := runtime.ObjectValue(instance)

	state := &classStaticReentrantReleaseState{}
	staticScope, err := NewChildEnvironmentChecked(instance.fields)
	if err != nil {
		t.Fatalf("create Static child scope: %v", err)
	}
	if err := staticScope.Declare("resource", runtime.ObjectValue(&classStaticReentrantReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare Static resource: %v", err)
	}
	instance.staticLocals = map[string]*Environment{"worker": staticScope}
	state.reenter = func() {
		state.nestedErr = ctx.ReleaseObject(value)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("outer ReleaseObject: %v", err)
	}
	if !errors.Is(state.nestedErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("nested ReleaseObject error = %v, want ErrClassInstanceDisposalInProgress", state.nestedErr)
	}
	if state.closeCalls != 1 {
		t.Fatalf("Static resource Close calls = %d, want exactly 1", state.closeCalls)
	}
	if !instance.isDisposed() || instance.fields != nil || instance.staticLocals != nil {
		t.Fatalf("outer disposal did not complete: disposed=%v fieldsNil=%v static=%d",
			instance.isDisposed(), instance.fields == nil, len(instance.staticLocals))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


type classStaticConcurrentReleaseState struct {
	mu         sync.Mutex
	closeCalls int
}

type classStaticConcurrentReleaseObject struct {
	state *classStaticConcurrentReleaseState
}

func (o *classStaticConcurrentReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &classStaticConcurrentReleaseObject{state: o.state}, nil
}

func (o *classStaticConcurrentReleaseObject) Close() error {
	o.state.mu.Lock()
	o.state.closeCalls++
	o.state.mu.Unlock()
	return nil
}

func TestConcurrentClassInstanceDisposeCallsReleaseStaticResourcesOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentReleaseProbe"}},
		fields: NewEnvironment(),
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs: make(map[string][]func()),
		listeners: make(map[string]map[uint64]EventHandler),
	}

	state := &classStaticConcurrentReleaseState{}
	staticScope, err := NewChildEnvironmentChecked(instance.fields)
	if err != nil {
		t.Fatalf("create Static child scope: %v", err)
	}
	if err := staticScope.Declare("resource", runtime.ObjectValue(&classStaticConcurrentReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare Static resource: %v", err)
	}
	instance.staticLocals = map[string]*Environment{"worker": staticScope}

	const callers = 32
	start := make(chan struct{})
	results := make(chan error, callers)
	var wg sync.WaitGroup
	wg.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			defer wg.Done()
			<-start
			results <- instance.dispose()
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	for err := range results {
		if err != nil && !errors.Is(err, ErrClassInstanceDisposalInProgress) {
			t.Errorf("concurrent instance dispose returned unexpected error: %v", err)
		}
	}

	state.mu.Lock()
	closeCalls := state.closeCalls
	state.mu.Unlock()
	if closeCalls != 1 {
		t.Fatalf("Static resource Close calls = %d, want exactly 1", closeCalls)
	}
	if !instance.isDisposed() || instance.fields != nil || instance.staticLocals != nil {
		t.Fatalf("concurrent disposal did not complete: disposed=%v fieldsNil=%v static=%d",
			instance.isDisposed(), instance.fields == nil, len(instance.staticLocals))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

func TestConcurrentFirstTouchStaticAdmissionAndDisposalIsLinearized(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "FirstTouchDisposalProbe"}},
		fields: NewEnvironment(),
		staticLocals: make(map[string]*Environment),
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs: make(map[string][]func()),
		listeners: make(map[string]map[uint64]EventHandler),
	}

	const rounds = 64
	for round := 0; round < rounds; round++ {
		start := make(chan struct{})
		staticResult := make(chan error, 1)
		disposeResult := make(chan error, 1)
		go func() {
			<-start
			_, err := instance.procedureStaticEnvironment("worker")
			staticResult <- err
		}()
		go func() {
			<-start
			disposeResult <- instance.dispose()
		}()
		close(start)

		staticErr := <-staticResult
		if staticErr != nil && !errors.Is(staticErr, ErrObjectDisposed) {
			t.Fatalf("round %d: first-touch Static admission error = %v, want nil or ErrObjectDisposed", round, staticErr)
		}
		if err := <-disposeResult; err != nil {
			t.Fatalf("round %d: disposal error = %v, want nil", round, err)
		}
		if !instance.isDisposed() {
			t.Fatalf("round %d: instance was not disposed after concurrent first-touch admission", round)
		}
		if instance.fields != nil || instance.staticLocals != nil {
			t.Fatalf("round %d: disposal retained fields=%v Static scopes=%d", round, instance.fields != nil, len(instance.staticLocals))
		}
		// Each round starts from a fresh instance so the test exercises the
		// first-publication boundary rather than an existing Static lookup.
		if round+1 < rounds {
			instance = &classInstance{
				context: ctx,
				class: &classDefinition{module: &ast.Module{Name: "FirstTouchDisposalProbe"}},
				fields: NewEnvironment(),
				staticLocals: make(map[string]*Environment),
				withEventsGeneration: make(map[string]uint64),
				withEventsUnsubs: make(map[string][]func()),
				listeners: make(map[string]map[uint64]EventHandler),
			}
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

func TestClassStaticAdmissionRemainsAvailableUnderTerminationPermit(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "TerminationStaticAdmissionProbe"}},
		fields: NewEnvironment(),
		staticLocals: make(map[string]*Environment),
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs: make(map[string][]func()),
		listeners: make(map[string]map[uint64]EventHandler),
	}

	// Model the lifecycle window in which Class_Terminate is executing:
	// disposal has begun, but the termination permit intentionally allows
	// the callback to touch its own procedure Static storage.
	instance.referenceMu.Lock()
	instance.disposing = true
	instance.terminating = true
	instance.referenceMu.Unlock()

	environment, err := instance.procedureStaticEnvironment("terminate-worker")
	if err != nil {
		t.Fatalf("Static admission during Class_Terminate = %v, want success", err)
	}
	if environment == nil || environment.parent != instance.fields {
		t.Fatalf("termination Static environment = %p, parent = %p; want a child of instance fields %p",
			environment, environment.parent, instance.fields)
	}

	instance.referenceMu.Lock()
	instance.terminating = false
	instance.disposing = false
	instance.referenceMu.Unlock()

	if err := ctx.ReleaseObject(runtime.ObjectValue(instance)); err != nil {
		t.Fatalf("release instance after termination Static admission: %v", err)
	}
	if !instance.isDisposed() || instance.staticLocals != nil || instance.fields != nil {
		t.Fatalf("instance retained termination Static storage: disposed=%v static=%d fieldsNil=%v",
			instance.isDisposed(), len(instance.staticLocals), instance.fields == nil)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

