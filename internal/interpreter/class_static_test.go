package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"sync"
	"testing"
)

// Source: internal/interpreter/class_static_instance_isolation_test.go
func TestClassMethodStaticLocalsAreIsolatedPerInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "InstanceStaticCounter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.FunctionProcedure,
				Name: "NextValue",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext(
					"Static count As Long\n" +
						"count = count + 1\n" +
						"NextValue = count",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim first As InstanceStaticCounter\n" +
			"Dim second As InstanceStaticCounter\n" +
			"Set first = New InstanceStaticCounter\n" +
			"Set second = New InstanceStaticCounter",
	)); err != nil {
		t.Fatalf("create instances: %v", err)
	}

	for _, scenario := range []struct {
		expression string
		want int64
	}{
		{"first.NextValue()", 1},
		{"first.NextValue()", 2},
		{"second.NextValue()", 1},
		{"first.NextValue()", 3},
		{"second.NextValue()", 2},
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(scenario.expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", scenario.expression, err)
		}
		if value, convErr := got.Int64(); convErr != nil || value != scenario.want {
			t.Fatalf("%s = %v, %v; want %d",
				scenario.expression, got, convErr, scenario.want)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/class_static_reentrant_disposal_test.go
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

// Source: internal/interpreter/class_static_teardown_batch_retry_test.go
type classStaticBatchState struct {
	order []string
	failures map[string]int
}

type classStaticBatchObject struct {
	state *classStaticBatchState
	name string
}

func (o *classStaticBatchObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &classStaticBatchObject{state: o.state, name: o.name}, nil
}

func (o *classStaticBatchObject) Close() error {
	o.state.order = append(o.state.order, o.name)
	if o.state.failures[o.name] > 0 {
		o.state.failures[o.name]--
		return errors.New("injected child cleanup failure: " + o.name)
	}
	return nil
}

func TestClassInstanceMultipleStaticScopesRetryIndependentlyInDeterministicOrder(t *testing.T) {
	state := &classStaticBatchState{failures: map[string]int{"zeta": 1}}
	fields := NewEnvironment()
	if err := fields.Declare("fieldResource", runtime.ObjectValue(&classStaticBatchObject{state: state, name: "field"}), false); err != nil {
		t.Fatalf("declare field resource: %v", err)
	}

	staticScopes := make(map[string]*Environment)
	for _, key := range []string{"alpha", "zeta", "beta"} {
		scope, err := NewChildEnvironmentChecked(fields)
		if err != nil {
			t.Fatalf("create %s Static scope: %v", key, err)
		}
		if err := scope.Declare(key+"Resource", runtime.ObjectValue(&classStaticBatchObject{state: state, name: key}), false); err != nil {
			t.Fatalf("declare %s Static resource: %v", key, err)
		}
		staticScopes[key] = scope
	}

	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "MultipleStaticRetryProbe"}},
		fields: fields,
		staticLocals: staticScopes,
	}

	firstErr := instance.dispose()
	if firstErr == nil {
		t.Fatal("first disposal unexpectedly succeeded despite zeta cleanup failure")
	}
	if !errors.Is(firstErr, ErrEnvironmentCleanupPending) {
		t.Fatalf("first disposal error = %v, want ErrEnvironmentCleanupPending", firstErr)
	}
	if got, want := state.order, []string{"zeta", "beta", "alpha"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first cleanup order = %v, want %v", got, want)
	}
	if len(instance.staticLocals) != 1 || instance.staticLocals["zeta"] != staticScopes["zeta"] {
		t.Fatalf("retained Static scopes = %v, want only failed zeta scope", instance.staticLocals)
	}
	if instance.fields != fields {
		t.Fatal("parent field Environment was discarded while one Static child remained pending")
	}
	if instance.isDisposed() {
		t.Fatal("instance marked disposed while one Static child remained pending")
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry disposal: %v", err)
	}
	if got, want := state.order, []string{"zeta", "beta", "alpha", "zeta", "field"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order after retry = %v, want %v", got, want)
	}
	if !instance.isDisposed() || instance.fields != nil || instance.staticLocals != nil {
		t.Fatal("instance did not finish disposal after the failed child recovered")
	}
}

// Source: internal/interpreter/class_static_teardown_order_test.go
type classStaticTeardownCounter struct {
	closeCalls int
}

type classStaticTeardownObject struct {
	counter *classStaticTeardownCounter
}

func (o *classStaticTeardownObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &classStaticTeardownObject{counter: o.counter}, nil
}

func (o *classStaticTeardownObject) Close() error {
	o.counter.closeCalls++
	return nil
}

func TestClassInstanceClosesProcedureStaticScopesBeforeFieldEnvironment(t *testing.T) {
	fields := NewEnvironment()
	fieldCounter := &classStaticTeardownCounter{}
	if err := fields.Declare("fieldResource", runtime.ObjectValue(&classStaticTeardownObject{counter: fieldCounter}), false); err != nil {
		t.Fatalf("declare field resource: %v", err)
	}

	staticScope := NewChildEnvironment(fields)
	staticCounter := &classStaticTeardownCounter{}
	if err := staticScope.Declare("staticResource", runtime.ObjectValue(&classStaticTeardownObject{counter: staticCounter}), false); err != nil {
		t.Fatalf("declare Static resource: %v", err)
	}

	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "Probe"}},
		fields: fields,
		staticLocals: map[string]*Environment{"worker": staticScope},
	}

	if err := instance.finishDisposeUnderGuard(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if staticCounter.closeCalls != 1 {
		t.Fatalf("Static resource release calls = %d, want 1", staticCounter.closeCalls)
	}
	if fieldCounter.closeCalls != 1 {
		t.Fatalf("field resource release calls = %d, want 1", fieldCounter.closeCalls)
	}
	if instance.fields != nil || len(instance.staticLocals) != 0 {
		t.Fatalf("instance cleanup incomplete: fields=%v Static scopes=%d", instance.fields != nil, len(instance.staticLocals))
	}
	if !instance.isDisposed() {
		t.Fatal("instance should be fully disposed after child-first cleanup")
	}
}

// Source: internal/interpreter/class_static_teardown_retry_test.go
type classStaticRetryState struct {
	attempts int
	failures int
}

type classStaticRetryObject struct {
	state *classStaticRetryState
}

func (o *classStaticRetryObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &classStaticRetryObject{state: o.state}, nil
}

func (o *classStaticRetryObject) Close() error {
	o.state.attempts++
	if o.state.failures > 0 {
		o.state.failures--
		return errors.New("injected Static cleanup failure")
	}
	return nil
}

func TestClassInstanceStaticCleanupFailureRetainsParentForRetry(t *testing.T) {
	fields := NewEnvironment()
	fieldState := &classStaticRetryState{}
	if err := fields.Declare("fieldResource", runtime.ObjectValue(&classStaticRetryObject{state: fieldState}), false); err != nil {
		t.Fatalf("declare field resource: %v", err)
	}

	staticScope := NewChildEnvironment(fields)
	staticState := &classStaticRetryState{failures: 1}
	if err := staticScope.Declare("staticResource", runtime.ObjectValue(&classStaticRetryObject{state: staticState}), false); err != nil {
		t.Fatalf("declare Static resource: %v", err)
	}

	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "StaticRetryProbe"}},
		fields: fields,
		staticLocals: map[string]*Environment{"worker": staticScope},
	}

	firstErr := instance.dispose()
	if firstErr == nil {
		t.Fatal("first disposal unexpectedly succeeded despite injected Static cleanup failure")
	}
	if !errors.Is(firstErr, ErrEnvironmentCleanupPending) {
		t.Fatalf("first disposal error = %v, want ErrEnvironmentCleanupPending", firstErr)
	}
	if instance.isDisposed() {
		t.Fatal("instance marked disposed while child Static cleanup remained pending")
	}
	if instance.staticLocals["worker"] != staticScope {
		t.Fatal("failed Static Environment was discarded instead of retained for retry")
	}
	if instance.fields != fields {
		t.Fatal("parent field Environment was discarded after child cleanup failure")
	}
	if staticState.attempts != 1 {
		t.Fatalf("Static cleanup attempts = %d, want 1", staticState.attempts)
	}
	if fieldState.attempts != 0 {
		t.Fatalf("parent field cleanup ran before child completed: attempts = %d", fieldState.attempts)
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry disposal: %v", err)
	}
	if !instance.isDisposed() || instance.fields != nil || instance.staticLocals != nil {
		t.Fatal("retry did not finish child-first instance disposal")
	}
	if staticState.attempts != 2 {
		t.Fatalf("Static cleanup attempts after retry = %d, want 2", staticState.attempts)
	}
	if fieldState.attempts != 1 {
		t.Fatalf("field cleanup attempts after retry = %d, want 1", fieldState.attempts)
	}
}
