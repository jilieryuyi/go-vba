package interpreter

// ---- Consolidated from internal/interpreter/class_concurrent_dispose_retry_test.go ----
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


// ---- Consolidated from internal/interpreter/class_event_snapshot_churn_concurrency_test.go ----
import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestClassEventSubscriptionAndSnapshotChurnIsConcurrent(t *testing.T) {
	instance := &classInstance{
		class: &classDefinition{
			module: &ast.Module{Name: "ConcurrentEventChurn"},
			events: map[string]*ast.EventDeclaration{
				"changed": {Access: ast.PublicAccess, Name: "Changed"},
			},
		},
		listeners: make(map[string]map[uint64]EventHandler),
	}

	const workers = 16
	const iterations = 250
	start := make(chan struct{})
	var group sync.WaitGroup
	var invocations atomic.Int64
	group.Add(workers)

	for worker := 0; worker < workers; worker++ {
		go func() {
			defer group.Done()
			<-start
			for i := 0; i < iterations; i++ {
				unsubscribe, err := instance.SubscribeEvent("Changed", func([]runtime.Variant) error {
					invocations.Add(1)
					return nil
				})
				if err != nil {
					t.Errorf("SubscribeEvent: %v", err)
					return
				}

				// Snapshot while other goroutines are registering and removing
				// listeners. Dispatch must use a stable copy, not the live map.
				for _, handler := range instance.snapshotEventHandlers("Changed") {
					if handler == nil {
						t.Error("snapshot contains a nil handler")
						return
					}
					if err := handler(nil); err != nil {
						t.Errorf("snapshot handler: %v", err)
						return
					}
				}
				unsubscribe()
			}
		}()
	}

	close(start)
	group.Wait()

	instance.eventMu.RLock()
	remaining := len(instance.listeners["changed"])
	instance.eventMu.RUnlock()
	if remaining != 0 {
		t.Fatalf("listeners after concurrent churn = %d, want 0", remaining)
	}
	if got := invocations.Load(); got == 0 {
		t.Fatal("concurrent snapshots never invoked a handler")
	}
}


// ---- Consolidated from internal/interpreter/class_event_subscription_concurrency_test.go ----
import (
	"errors"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestClassEventSubscriptionsCanChangeDuringConcurrentSnapshots(t *testing.T) {
	instance := &classInstance{
		class: &classDefinition{
			module: &ast.Module{Name: "ConcurrentEventSource"},
			events: map[string]*ast.EventDeclaration{
				"changed": {Access: ast.PublicAccess, Name: "Changed"},
			},
		},
		listeners: make(map[string]map[uint64]EventHandler),
	}
	const workers = 12
	const iterations = 150
	var group sync.WaitGroup
	group.Add(workers * 2)
	for worker := 0; worker < workers; worker++ {
		go func() {
			defer group.Done()
			for i := 0; i < iterations; i++ {
				unsubscribe, err := instance.SubscribeEvent("Changed", func([]runtime.Variant) error { return nil })
				if err != nil { t.Errorf("SubscribeEvent: %v", err); return }
				unsubscribe()
				unsubscribe() // Unsubscription remains idempotent under concurrency.
			}
		}()
		go func() {
			defer group.Done()
			for i := 0; i < iterations*2; i++ {
				handlers := instance.snapshotEventHandlers("Changed")
				for _, handler := range handlers { if handler == nil { t.Error("snapshot contains nil handler") } }
			}
		}()
	}
	group.Wait()
	instance.eventMu.RLock()
	remaining := len(instance.listeners["changed"])
	instance.eventMu.RUnlock()
	if remaining != 0 { t.Fatalf("listeners after concurrent subscribe/unsubscribe = %d, want 0", remaining) }

	instance.eventMu.Lock()
	instance.eventClosed = true
	instance.eventMu.Unlock()
	if unsubscribe, err := instance.SubscribeEvent("Changed", func([]runtime.Variant) error { return nil }); !errors.Is(err, ErrObjectDisposed) {
		if unsubscribe != nil { unsubscribe() }
		t.Fatalf("SubscribeEvent after event teardown began error = %v, want ErrObjectDisposed", err)
	}
}


// ---- Consolidated from internal/interpreter/class_event_unsubscribe_concurrency_test.go ----
import (
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestClassEventUnsubscribeIsConcurrentAndIdempotent(t *testing.T) {
	instance := &classInstance{
		class: &classDefinition{
			module: &ast.Module{Name: "ConcurrentUnsubscribe"},
			events: map[string]*ast.EventDeclaration{
				"changed": {Access: ast.PublicAccess, Name: "Changed"},
			},
		},
		listeners: make(map[string]map[uint64]EventHandler),
	}
	unsubscribe, err := instance.SubscribeEvent("Changed", func([]runtime.Variant) error {
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}

	const callers = 64
	start := make(chan struct{})
	var group sync.WaitGroup
	group.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			defer group.Done()
			<-start
			unsubscribe()
		}()
	}
	close(start)
	group.Wait()

	instance.eventMu.RLock()
	remaining := len(instance.listeners["changed"])
	instance.eventMu.RUnlock()
	if remaining != 0 {
		t.Fatalf("listeners after concurrent unsubscribe = %d, want 0", remaining)
	}

	// A later call must remain harmless after all concurrent callers return.
	unsubscribe()
	instance.eventMu.RLock()
	remaining = len(instance.listeners["changed"])
	instance.eventMu.RUnlock()
	if remaining != 0 {
		t.Fatalf("listeners after repeated unsubscribe = %d, want 0", remaining)
	}
}


// ---- Consolidated from internal/interpreter/class_explicit_dispose_reference_lease_race_test.go ----
import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type explicitDisposeLeaseRaceState struct {
	entered chan struct{}
	resume chan struct{}
	calls int
	failFirst bool
}

type explicitDisposeLeaseRaceObject struct {
	state *explicitDisposeLeaseRaceState
}

func (o *explicitDisposeLeaseRaceObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &explicitDisposeLeaseRaceObject{state: o.state}, nil
}

func (o *explicitDisposeLeaseRaceObject) Close() error {
	o.state.calls++
	if o.state.calls == 1 {
		close(o.state.entered)
		<-o.state.resume
		if o.state.failFirst {
			return errors.New("transient explicit-disposal cleanup failure")
		}
	}
	return nil
}

func newExplicitDisposeLeaseRace(t *testing.T, failFirst bool) (*EvaluationContext, runtime.Variant, *classInstance, *classInstanceReferenceLease, *explicitDisposeLeaseRaceState) {
	t.Helper()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &explicitDisposeLeaseRaceState{
		entered: make(chan struct{}),
		resume: make(chan struct{}),
		failFirst: failFirst,
	}
	fields := NewEnvironment()
	if err := fields.Declare("resource", runtime.ObjectValue(&explicitDisposeLeaseRaceObject{state: state}), false); err != nil {
		t.Fatalf("declare owned field: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "ExplicitDisposeLeaseRaceProbe"}},
		fields: fields,
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs: make(map[string][]func()),
		listeners: make(map[string]map[uint64]EventHandler),
	}
	lease, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain class instance: %v", err)
	}
	return ctx, runtime.ObjectValue(instance), instance, lease.(*classInstanceReferenceLease), state
}

func TestExplicitReleaseObjectRacingFinalLeaseClose(t *testing.T) {
	ctx, value, instance, lease, state := newExplicitDisposeLeaseRace(t, false)
	releaseDone := make(chan error, 1)
	go func() {
		releaseDone <- ctx.ReleaseObject(value)
	}()
	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("explicit ReleaseObject did not enter owned-object cleanup")
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("final reference lease Close during explicit disposal: %v", err)
	}
	instance.referenceMu.Lock()
	references := instance.references
	referenceDisposing := instance.referenceDisposing
	instance.referenceMu.Unlock()
	if references != 0 || !referenceDisposing {
		t.Fatalf("reference state during explicit disposal: references=%d referenceDisposing=%v, want 0/true", references, referenceDisposing)
	}
	if instance.isDisposed() {
		t.Fatal("instance reported disposed before explicit cleanup completed")
	}

	close(state.resume)
	select {
	case err := <-releaseDone:
		if err != nil {
			t.Fatalf("explicit ReleaseObject: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("explicit ReleaseObject did not finish")
	}
	if !instance.isDisposed() || state.calls != 1 {
		t.Fatalf("final state: disposed=%v owned Close calls=%d, want true/1", instance.isDisposed(), state.calls)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent lease Close: %v", err)
	}
	if state.calls != 1 {
		t.Fatalf("idempotent lease Close repeated cleanup: %d calls, want 1", state.calls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

func TestExplicitReleaseObjectFailureDuringFinalLeaseCloseRemainsRetryable(t *testing.T) {
	ctx, value, instance, lease, state := newExplicitDisposeLeaseRace(t, true)
	releaseDone := make(chan error, 1)
	go func() {
		releaseDone <- ctx.ReleaseObject(value)
	}()
	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("explicit ReleaseObject did not enter owned-object cleanup")
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("final reference lease Close during explicit disposal: %v", err)
	}
	close(state.resume)
	select {
	case err := <-releaseDone:
		if err == nil {
			t.Fatal("explicit ReleaseObject succeeded despite injected cleanup failure")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("explicit ReleaseObject did not return after cleanup resumed")
	}

	instance.referenceMu.Lock()
	references := instance.references
	referenceDisposing := instance.referenceDisposing
	instance.referenceMu.Unlock()
	if references != 0 || !referenceDisposing {
		t.Fatalf("state after failed explicit disposal: references=%d referenceDisposing=%v, want 0/true", references, referenceDisposing)
	}
	if instance.isDisposed() || instance.fields == nil {
		t.Fatal("failed explicit disposal discarded its retry state")
	}
	if !lease.closed || lease.closing || !lease.decremented {
		t.Fatalf("lease state after concurrent decrement: closed=%v closing=%v decremented=%v, want true/false/true",
			lease.closed, lease.closing, lease.decremented)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("retry explicit ReleaseObject after cleanup failure: %v", err)
	}
	if !instance.isDisposed() || state.calls != 2 {
		t.Fatalf("retry result: disposed=%v owned Close calls=%d, want true/2", instance.isDisposed(), state.calls)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent lease Close after disposal retry: %v", err)
	}
	if state.calls != 2 {
		t.Fatalf("idempotent lease Close repeated cleanup: %d calls, want 2", state.calls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


// ---- Consolidated from internal/interpreter/class_invocation_admission_lifecycle_test.go ----
import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassInvocationAdmissionSeparatesDisposalAndTerminationPermit(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	class := &classDefinition{module: &ast.Module{Name: "InvocationAdmissionProbe"}}
	instance := &classInstance{
		context: ctx,
		class: class,
		fields: NewEnvironment(),
		staticLocals: make(map[string]*Environment),
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs: make(map[string][]func()),
		listeners: make(map[string]map[uint64]EventHandler),
	}

	// Once disposal has been admitted, ordinary external invocations must
	// fail before they can increment the active invocation count.
	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()
	if err := instance.beginInvocation(); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("ordinary invocation during disposal = %v, want ErrObjectDisposed", err)
	}
	instance.referenceMu.Lock()
	if instance.activeInvocations != 0 {
		instance.referenceMu.Unlock()
		t.Fatalf("active invocations after rejected disposal admission = %d, want 0", instance.activeInvocations)
	}
	instance.disposing = false
	instance.terminating = true
	instance.referenceMu.Unlock()

	// A Host/external caller cannot borrow the termination exception.
	ctx.currentObject = runtime.ObjectValue(&struct{}{})
	if err := instance.beginInvocation(); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("external invocation during Class_Terminate = %v, want ErrObjectDisposed", err)
	}
	if err := instance.beginTerminationInvocation(); err != nil {
		t.Fatalf("explicit termination-permitted invocation = %v, want success", err)
	}
	instance.endInvocation()

	// The internal caller may make ordinary nested calls while the one-shot
	// Class_Terminate frame is active.
	ctx.currentObject = runtime.ObjectValue(instance)
	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("internal nested invocation during Class_Terminate = %v, want success", err)
	}
	instance.endInvocation()

	instance.referenceMu.Lock()
	instance.terminating = false
	instance.referenceMu.Unlock()
	ctx.currentObject = runtime.Empty()
	if err := ctx.ReleaseObject(runtime.ObjectValue(instance)); err != nil {
		t.Fatalf("release invocation admission probe: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


func TestClassDisposeDefersOneShotTerminateUntilActiveInvocationDrains(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("CountActiveInvocationTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination counter: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ActiveInvocationDisposalProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("CountActiveInvocationTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New ActiveInvocationDisposalProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("admit active invocation: %v", err)
	}
	firstErr := ctx.ReleaseObject(value)
	if !errors.Is(firstErr, ErrClassInstanceInvocationsInProgress) {
		t.Fatalf("ReleaseObject during active invocation = %v, want ErrClassInstanceInvocationsInProgress", firstErr)
	}
	instance.referenceMu.Lock()
	active := instance.activeInvocations
	disposing := instance.disposing
	disposed := instance.disposed
	terminationDone := instance.terminationDone
	instance.referenceMu.Unlock()
	if active != 1 || disposing || disposed || terminationDone {
		t.Fatalf("state after deferred disposal: active=%d disposing=%v disposed=%v terminationDone=%v; want 1/false/false/false",
			active, disposing, disposed, terminationDone)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls while invocation remains active = %d, want 0", terminateCalls)
	}

	instance.endInvocation()
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("ReleaseObject after invocation drains: %v", err)
	}
	if terminateCalls != 1 || !instance.isDisposed() {
		t.Fatalf("final state: Class_Terminate calls=%d disposed=%v, want 1/true", terminateCalls, instance.isDisposed())
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


func TestContextCloseRetainsClassAndDependentEnvironmentsUntilInvocationDrains(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("CountContextCloseTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination counter: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseActiveInvocationProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("CountContextCloseTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseActiveInvocationProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("admit active invocation: %v", err)
	}

	firstCloseErr := ctx.Close()
	if !errors.Is(firstCloseErr, ErrClassInstanceInvocationsInProgress) {
		t.Fatalf("first context Close = %v, want ErrClassInstanceInvocationsInProgress", firstCloseErr)
	}
	if ctx.closed {
		t.Fatal("context closed while its registered Class instance still had an active invocation")
	}
	if !ctx.closingState.Load() {
		t.Fatal("context teardown was not atomically published before deferred disposal returned")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered Class instances after deferred Close = %d, want 1", got)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls before active invocation drained = %d, want 0", terminateCalls)
	}
	instance.eventMu.Lock()
	instance.withEventsGeneration["pending-source"] = 19
	instance.eventMu.Unlock()
	if instance.beginWithEventsCallback("pending-source", 19) {
		instance.endWithEventsCallback()
		t.Fatal("Context.Close admitted a new WithEvents callback while an active invocation deferred disposal")
	}
	if instance.fields == nil {
		t.Fatal("Class field Environment was released before active invocation drained")
	}

	instance.endInvocation()
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry context Close after invocation drains: %v", err)
	}
	if !ctx.closed || !ctx.closedState.Load() || ctx.classInstanceCount() != 0 {
		t.Fatalf("context final state: closed=%v atomicClosed=%v registered classes=%d, want true/true/0", ctx.closed, ctx.closedState.Load(), ctx.classInstanceCount())
	}
	if ctx.closingState.Load() {
		t.Fatal("completed context retained its atomic closing state")
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after context Close retry = %d, want exactly 1", terminateCalls)
	}
	if instance.fields != nil || !instance.isDisposed() {
		t.Fatal("Class instance retained fields or remained undisposed after context Close retry")
	}
}


func TestRetainObjectReferenceRejectsAtomicallyClosedContext(t *testing.T) {
	ctx := &EvaluationContext{}
	ctx.closedState.Store(true)
	instance := &classInstance{context: ctx}
	if _, err := instance.RetainObjectReference(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("RetainObjectReference after context completion = %v, want ErrEvaluationContextClosed", err)
	}
}


// ---- Consolidated from internal/interpreter/class_invocation_panic_lease_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassInvocationPanicRestoresFrameAndReleasesInvocationLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicValue := &struct{ label string }{label: "intentional invocation panic"}
	if err := ctx.RegisterBuiltinFunction("PanicDuringClassCall", func([]runtime.Variant) (runtime.Variant, error) {
		panic(panicValue)
	}); err != nil {
		t.Fatalf("register panic builtin: %v", err)
	}

	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "InvocationPanicLeaseProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Explode",
				Body: parseStatementsForContext("PanicDuringClassCall()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New InvocationPanicLeaseProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	procedure := instance.class.procedures[normalizeIdentifier("Explode")][0]

	// Use a distinct live object as the caller's With/Me identity sentinel.
	// Comparing only Variant.Kind would miss restoring the wrong Class instance.
	sentinelValue, err := ctx.Evaluate(parseExpressionForContext("New InvocationPanicLeaseProbe"))
	if err != nil {
		t.Fatalf("construct caller sentinel: %v", err)
	}
	sentinelObject, err := sentinelValue.Object()
	if err != nil {
		t.Fatalf("read caller sentinel: %v", err)
	}
	originalObject := ctx.currentObject
	ctx.currentObject = sentinelValue

	previousVariables := ctx.Variables
	previousProcedures := ctx.procedures
	previousOptions := ctx.Options
	previousModule := ctx.currentModule
	previousObject := ctx.currentObject

	// Model an already-active caller. A panic in the nested Class member must
	// restore this non-empty execution state rather than merely return fields
	// to their zero values.
	callerFrameInfo := runtime.ErrorFrame{Module: "CallerModule", Procedure: "Outer"}
	callerFrame, err := ctx.projectExecution.enter(callerFrameInfo, nil)
	if err != nil {
		t.Fatalf("enter caller project frame: %v", err)
	}
	ctx.activeProjectFrame = callerFrame
	ctx.currentStaticLocals = NewEnvironment()
	ctx.currentProcedureStatic = true
	ctx.callDepth = 1
	ctx.executeDepth = 1
	ctx.callStack = []runtime.ErrorFrame{callerFrameInfo}
	previousStaticLocals := ctx.currentStaticLocals
	previousProcedureStatic := ctx.currentProcedureStatic
	previousProjectFrame := ctx.activeProjectFrame
	previousCallDepth := ctx.callDepth
	previousExecuteDepth := ctx.executeDepth
	previousCallStack := append([]runtime.ErrorFrame(nil), ctx.callStack...)

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = instance.invokeBound(procedure, nil)
	}()
	if recovered != panicValue {
		t.Fatalf("recovered panic = %#v, want original panic payload %#v", recovered, panicValue)
	}

	instance.referenceMu.Lock()
	active, disposing, disposed := instance.activeInvocations, instance.disposing, instance.disposed
	instance.referenceMu.Unlock()
	if active != 0 || disposing || disposed {
		t.Fatalf("instance after panic: active=%d disposing=%t disposed=%t; want 0,false,false",
			active, disposing, disposed)
	}
	actualObject, actualObjectErr := ctx.currentObject.Object()
	if actualObjectErr != nil || actualObject != sentinelObject {
		t.Fatalf("caller object identity after panic = %T (%v), want original sentinel %T",
			actualObject, actualObjectErr, sentinelObject)
	}
	if ctx.Variables != previousVariables || len(ctx.procedures) != len(previousProcedures) ||
		ctx.Options != previousOptions || ctx.currentModule != previousModule ||
		ctx.currentObject.Kind() != previousObject.Kind() ||
		ctx.currentStaticLocals != previousStaticLocals ||
		ctx.currentProcedureStatic != previousProcedureStatic ||
		ctx.activeProjectFrame != previousProjectFrame ||
		ctx.callDepth != previousCallDepth || ctx.executeDepth != previousExecuteDepth ||
		len(ctx.callStack) != len(previousCallStack) {
		t.Fatal("EvaluationContext execution frame was not restored after a Class procedure panic")
	}
	for index := range previousCallStack {
		if ctx.callStack[index] != previousCallStack[index] {
			t.Fatalf("call stack frame %d was not restored after panic: got %+v, want %+v",
				index, ctx.callStack[index], previousCallStack[index])
		}
	}

	if depth := ctx.projectExecution.depth(); depth != 1 {
		t.Fatalf("project coordinator depth after nested panic = %d, want caller frame retained (1)", depth)
	}
	if frames := ctx.projectExecution.snapshotFor(callerFrame); len(frames) != 1 ||
		frames[0].Module != "CallerModule" || frames[0].Procedure != "Outer" {
		t.Fatalf("caller project lineage after nested panic = %+v, want CallerModule.Outer", frames)
	}
	ctx.activeProjectFrame = nil
	ctx.currentStaticLocals = nil
	ctx.currentProcedureStatic = false
	ctx.callDepth = 0
	ctx.executeDepth = 0
	ctx.callStack = nil
	ctx.projectExecution.leave(callerFrame)
	ctx.currentObject = originalObject

	if err := ctx.ReleaseObject(sentinelValue); err != nil {
		t.Fatalf("release caller sentinel: %v", err)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release instance after panic: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after panic: %v", err)
	}
}


// ---- Consolidated from internal/interpreter/class_teardown_depth_test.go ----
import "testing"

func TestInvokeDuringContextTeardownRestoresDepthAfterPanic(t *testing.T) {
	context := &EvaluationContext{closing: true}
	context.closingState.Store(true)
	context.teardownDepth.Store(3)
	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = invokeDuringContextTeardown(context, func() error {
			if context.teardownDepth.Load() != 4 {
				t.Fatalf("teardown depth during callback = %d, want 4", context.teardownDepth.Load())
			}
			panic("injected lifecycle panic")
		})
	}()
	if !panicked {
		t.Fatal("lifecycle callback panic was not propagated")
	}
	if context.teardownDepth.Load() != 3 {
		t.Fatalf("teardown depth after panic = %d, want restored value 3", context.teardownDepth.Load())
	}
}

func TestInvokeDuringContextTeardownRestoresDepthAfterError(t *testing.T) {
	context := &EvaluationContext{closing: true}
	context.closingState.Store(true)
	context.teardownDepth.Store(2)
	wantErr := errInjectedTeardownCallback
	gotErr := invokeDuringContextTeardown(context, func() error {
		if context.teardownDepth.Load() != 3 {
			t.Fatalf("teardown depth during callback = %d, want 3", context.teardownDepth.Load())
		}
		return wantErr
	})
	if gotErr != wantErr {
		t.Fatalf("callback error = %v, want %v", gotErr, wantErr)
	}
	if context.teardownDepth.Load() != 2 {
		t.Fatalf("teardown depth after error = %d, want 2", context.teardownDepth.Load())
	}
}

var errInjectedTeardownCallback = &testTeardownError{}

type testTeardownError struct{}

func (*testTeardownError) Error() string { return "injected teardown callback error" }


// ---- Consolidated from internal/interpreter/class_temporary_argument_cleanup_queue_concurrency_test.go ----
import (
	"sync"
	"testing"
)

func TestConcurrentTemporaryArgumentCleanupQueueRetentionIsDeduplicated(t *testing.T) {
	instance := &classInstance{}
	const workers = 32
	const cellsPerWorker = 16
	cells := make([]*variable, cellsPerWorker)
	for i := range cells {
		cells[i] = &variable{name: "temporary"}
	}

	var workersDone sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		workersDone.Add(1)
		go func() {
			defer workersDone.Done()
			for _, cell := range cells {
				instance.retainPendingArgumentCell(cell)
			}
		}()
	}
	workersDone.Wait()

	instance.pendingArgumentMu.Lock()
	defer instance.pendingArgumentMu.Unlock()
	if got := len(instance.pendingArgumentCells); got != cellsPerWorker {
		t.Fatalf("pending temporary argument cells = %d, want %d unique cells", got, cellsPerWorker)
	}
	seen := make(map[*variable]struct{}, len(instance.pendingArgumentCells))
	for _, cell := range instance.pendingArgumentCells {
		if _, exists := seen[cell]; exists {
			t.Fatal("pending temporary argument cleanup queue contains a duplicate cell")
		}
		seen[cell] = struct{}{}
	}
}


// ---- Consolidated from internal/interpreter/class_temporary_argument_cleanup_reentrant_enqueue_test.go ----
import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestTemporaryArgumentCleanupRetryPreservesReentrantQueueEnqueue(t *testing.T) {
	instance := &classInstance{}
	outerCalls, nestedCalls := 0, 0
	nestedCell := &variable{
		name: "nested",
		temporary: true,
		pendingObjectCleanup: []runtime.Variant{
			ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
				nestedCalls++
				return nil
			}}),
		},
	}
	outerCell := &variable{
		name: "outer",
		temporary: true,
		pendingObjectCleanup: []runtime.Variant{
			ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
				outerCalls++
				if outerCalls == 1 {
					instance.retainPendingArgumentCell(nestedCell)
					return errors.New("transient outer temporary cleanup failure")
				}
				return nil
			}}),
		},
	}
	instance.retainPendingArgumentCell(outerCell)

	if err := instance.retryTemporaryArgumentCleanup(); err == nil {
		t.Fatal("first temporary cleanup retry error = nil, want transient failure")
	}
	instance.pendingArgumentMu.Lock()
	pending := append([]*variable(nil), instance.pendingArgumentCells...)
	instance.pendingArgumentMu.Unlock()
	if len(pending) != 2 || pending[0] != outerCell || pending[1] != nestedCell {
		t.Fatalf("pending queue after reentrant enqueue = %#v, want [outer, nested]", pending)
	}
	if outerCalls != 1 || nestedCalls != 0 {
		t.Fatalf("first pass cleanup calls: outer=%d nested=%d, want 1 and 0", outerCalls, nestedCalls)
	}

	if err := instance.retryTemporaryArgumentCleanup(); err != nil {
		t.Fatalf("second temporary cleanup retry: %v", err)
	}
	instance.pendingArgumentMu.Lock()
	remaining := len(instance.pendingArgumentCells)
	instance.pendingArgumentMu.Unlock()
	if remaining != 0 {
		t.Fatalf("pending temporary cleanup entries after retry = %d, want 0", remaining)
	}
	if outerCalls != 2 || nestedCalls != 1 {
		t.Fatalf("final cleanup calls: outer=%d nested=%d, want 2 and 1", outerCalls, nestedCalls)
	}
}


// A panic from one temporary argument's Release callback must not escape
// after the queue batch is detached. Sibling entries still get their turn,
// and the panicking entry remains available for a later retry.
func TestTemporaryArgumentCleanupRetryContainsPerCellPanic(t *testing.T) {
	instance := &classInstance{}
	panicCalls, siblingCalls := 0, 0
	panicCell := &variable{
		name: "panicCell",
		temporary: true,
		pendingObjectCleanup: []runtime.Variant{
			ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
				panicCalls++
				if panicCalls == 1 {
					panic("temporary argument Release panic")
				}
				return nil
			}}),
		},
	}
	siblingCell := &variable{
		name: "siblingCell",
		temporary: true,
		pendingObjectCleanup: []runtime.Variant{
			ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
				siblingCalls++
				return nil
			}}),
		},
	}
	instance.retainPendingArgumentCell(panicCell)
	instance.retainPendingArgumentCell(siblingCell)

	firstErr := instance.retryTemporaryArgumentCleanup()
	if firstErr == nil {
		t.Fatal("first cleanup retry succeeded despite injected Release panic")
	}
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(firstErr, &panicErr) {
		t.Fatalf("first cleanup error = %T (%v), want InterpreterCallbackPanicError", firstErr, firstErr)
	}
	instance.pendingArgumentMu.Lock()
	pending := append([]*variable(nil), instance.pendingArgumentCells...)
	instance.pendingArgumentMu.Unlock()
	if len(pending) != 1 || pending[0] != panicCell {
		t.Fatalf("pending cells after first pass = %#v, want only panicking cell", pending)
	}
	if panicCalls != 1 || siblingCalls != 1 {
		t.Fatalf("first pass callback calls: panic=%d sibling=%d, want 1/1", panicCalls, siblingCalls)
	}

	if err := instance.retryTemporaryArgumentCleanup(); err != nil {
		t.Fatalf("retry panicking temporary argument: %v", err)
	}
	instance.pendingArgumentMu.Lock()
	remaining := len(instance.pendingArgumentCells)
	instance.pendingArgumentMu.Unlock()
	if remaining != 0 {
		t.Fatalf("pending temporary argument cells after retry = %d, want 0", remaining)
	}
	if panicCalls != 2 || siblingCalls != 1 {
		t.Fatalf("final callback calls: panic=%d sibling=%d, want 2/1", panicCalls, siblingCalls)
	}
}


// ---- Consolidated from internal/interpreter/class_with_events_callback_concurrent_disposal_test.go ----
import (
	"errors"
	"testing"
)

func TestConcurrentWithEventsCallbackLeaseBlocksDisposalUntilCallbackReturns(t *testing.T) {
	instance := &classInstance{
		withEventsGeneration: map[string]uint64{"source": 11},
		withEventsUnsubs:     make(map[string][]func()),
		listeners:            make(map[string]map[uint64]EventHandler),
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	callbackDone := make(chan struct{})

	go func() {
		defer close(callbackDone)
		if !instance.beginWithEventsCallback("source", 11) {
			return
		}
		close(entered)
		<-release
		instance.endWithEventsCallback()
	}()

	<-entered
	firstDispose := make(chan error, 1)
	go func() {
		firstDispose <- instance.dispose()
	}()

	if err := <-firstDispose; !errors.Is(err, ErrClassInstanceCallbacksInProgress) {
		t.Fatalf("dispose during active callback = %v, want ErrClassInstanceCallbacksInProgress", err)
	}
	if instance.isDisposed() {
		t.Fatal("instance became disposed while callback lease was active")
	}
	if instance.beginWithEventsCallback("source", 11) {
		instance.endWithEventsCallback()
		t.Fatal("new callback was admitted after disposal invalidated the event source")
	}

	close(release)
	<-callbackDone
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose after callback returned: %v", err)
	}
	if !instance.isDisposed() {
		t.Fatal("instance was not disposed after callback lease drained")
	}
}


// ---- Consolidated from internal/interpreter/class_with_events_callback_lease_test.go ----
import (
	"errors"
	"testing"
)

func TestClassDisposeDefersCleanupUntilWithEventsCallbackReturns(t *testing.T) {
	instance := &classInstance{
		withEventsGeneration: map[string]uint64{"source": 3},
		withEventsUnsubs:     make(map[string][]func()),
		listeners:            make(map[string]map[uint64]EventHandler),
	}
	if !instance.beginWithEventsCallback("source", 3) {
		t.Fatal("failed to acquire active callback lease")
	}
	err := instance.dispose()
	if !errors.Is(err, ErrClassInstanceCallbacksInProgress) {
		t.Fatalf("dispose error = %v, want ErrClassInstanceCallbacksInProgress", err)
	}
	if instance.isDisposed() {
		t.Fatal("instance marked disposed while callback still active")
	}
	if instance.fields != nil {
		t.Fatal("unexpected fields environment")
	}
	instance.endWithEventsCallback()
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose retry after callback exit: %v", err)
	}
	if !instance.isDisposed() {
		t.Fatal("instance not marked disposed after callback exit")
	}
}

func TestWithEventsCallbackAdmissionClosesAtomicallyWithDetach(t *testing.T) {
	instance := &classInstance{
		withEventsGeneration: map[string]uint64{"source": 5},
		withEventsUnsubs:     make(map[string][]func()),
		listeners:            make(map[string]map[uint64]EventHandler),
	}
	if !instance.beginWithEventsCallback("source", 5) {
		t.Fatal("initial callback admission failed")
	}
	instance.endWithEventsCallback()
	instance.detachWithEvents()
	if instance.beginWithEventsCallback("source", 5) {
		instance.endWithEventsCallback()
		t.Fatal("callback admitted after event source teardown")
	}
}


// ---- Consolidated from internal/interpreter/class_with_events_lifecycle_concurrency_test.go ----
import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestDetachWithEventsClosesSourceAndInvalidatesBindings(t *testing.T) {
	var calls atomic.Int32
	instance := &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: map[string][]func(){
			"source": {func() { calls.Add(1) }},
		},
		withEventsGeneration: map[string]uint64{"source": 7},
	}
	if !instance.withEventsGenerationMatches("source", 7) {
		t.Fatal("active WithEvents generation was rejected")
	}
	instance.detachWithEvents()
	if instance.withEventsGenerationMatches("source", 7) {
		t.Fatal("detached WithEvents generation remained active")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("unsubscribe calls = %d, want 1", got)
	}
	instance.detachWithEvents()
	if got := calls.Load(); got != 1 {
		t.Fatalf("unsubscribe calls after repeated detach = %d, want 1", got)
	}
	instance.eventMu.RLock()
	closed := instance.eventClosed
	generation := instance.withEventsGeneration["source"]
	instance.eventMu.RUnlock()
	if !closed {
		t.Fatal("event source was not marked closed")
	}
	if generation != 8 {
		t.Fatalf("generation after detach = %d, want 8", generation)
	}
}

func TestWithEventsGenerationChecksRaceWithDetach(t *testing.T) {
	instance := &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: make(map[string][]func()),
		withEventsGeneration: map[string]uint64{"source": 1},
	}
	var group sync.WaitGroup
	group.Add(2)
	go func() {
		defer group.Done()
		for i := 0; i < 2000; i++ {
			instance.withEventsGenerationMatches("source", 1)
		}
	}()
	go func() {
		defer group.Done()
		for i := 0; i < 2000; i++ {
			instance.detachWithEvents()
		}
	}()
	group.Wait()
	if instance.withEventsGenerationMatches("source", 1) {
		t.Fatal("generation remained active after concurrent detach")
	}
}
