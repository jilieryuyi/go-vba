package interpreter

import (
	"errors"
	"fmt"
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


func TestConcurrentClassRegistrationPublishesExactlyOneDefinition(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	const workers = 24
	start := make(chan struct{})
	var group sync.WaitGroup
	var successCount int
	var duplicateCount int
	var unexpected []error
	var resultMu sync.Mutex

	for i := 0; i < workers; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			err := ctx.RegisterClassModule(&ast.Module{
				Name: "ConcurrentRegistrationProbe",
				Kind: ast.ClassModule,
			})
			resultMu.Lock()
			defer resultMu.Unlock()
			switch {
			case err == nil:
				successCount++
			case errors.Is(err, ErrDuplicateProcedure):
				duplicateCount++
			default:
				unexpected = append(unexpected, err)
			}
		}()
	}
	close(start)
	group.Wait()

	if len(unexpected) != 0 {
		t.Fatalf("concurrent registration returned unexpected errors: %v", unexpected)
	}
	if successCount != 1 || duplicateCount != workers-1 {
		t.Fatalf("registration results: success=%d duplicate=%d; want 1 and %d", successCount, duplicateCount, workers-1)
	}
	if len(ctx.classes) != 1 || len(ctx.classesByIdentity) != 1 {
		t.Fatalf("registry sizes after concurrent registration: names=%d identities=%d; want 1 each", len(ctx.classes), len(ctx.classesByIdentity))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestConcurrentClassRegistrationWithIdentityDoesNotMutateContextIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	const workers = 16
	start := make(chan struct{})
	var group sync.WaitGroup
	var failures []error
	var failureMu sync.Mutex

	for i := 0; i < workers; i++ {
		i := i
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			identity := fmt.Sprintf("Project-%02d", i)
			name := fmt.Sprintf("IdentityClass%02d", i)
			err := ctx.RegisterClassModuleWithIdentity(identity, &ast.Module{
				Name: name,
				Kind: ast.ClassModule,
			})
			if err != nil {
				failureMu.Lock()
				failures = append(failures, err)
				failureMu.Unlock()
			}
		}()
	}
	close(start)
	group.Wait()

	if len(failures) != 0 {
		t.Fatalf("identity-qualified registrations failed: %v", failures)
	}
	if ctx.projectIdentity != "" {
		t.Fatalf("context project identity mutated by scoped registrations: %q", ctx.projectIdentity)
	}
	if len(ctx.classes) != workers || len(ctx.classesByIdentity) != workers {
		t.Fatalf("registry sizes: names=%d identities=%d, want %d each", len(ctx.classes), len(ctx.classesByIdentity), workers)
	}
	for i := 0; i < workers; i++ {
		identity := fmt.Sprintf("Project-%02d", i)
		name := fmt.Sprintf("IdentityClass%02d", i)
		definition := ctx.classes[normalizeIdentifier(name)]
		if definition == nil || definition.projectIdentity != identity {
			t.Errorf("class %s owner identity = %v, want %q", name, definition, identity)
		}
		if _, ok := ctx.ClassDefinitionByIdentity(identity, name); !ok {
			t.Errorf("identity lookup failed for %s.%s", identity, name)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestClassDefinitionIdentityLookupSynchronizesWithRegistration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	const registrations = 64
	start := make(chan struct{})
	var group sync.WaitGroup
	var failures []error
	var failureMu sync.Mutex

	group.Add(1)
	go func() {
		defer group.Done()
		<-start
		for i := 0; i < registrations; i++ {
			name := fmt.Sprintf("LookupClass%02d", i)
			identity := fmt.Sprintf("LookupProject%02d", i)
			if err := ctx.RegisterClassModuleWithIdentity(identity, &ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
				failureMu.Lock()
				failures = append(failures, err)
				failureMu.Unlock()
				return
			}
		}
	}()

	for worker := 0; worker < 6; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			<-start
			for i := 0; i < registrations*4; i++ {
				index := (i + worker) % registrations
				name := fmt.Sprintf("LookupClass%02d", index)
				identity := fmt.Sprintf("LookupProject%02d", index)
				_, _ = ctx.ClassDefinitionByIdentity(identity, name)
			}
		}(worker)
	}
	close(start)
	group.Wait()

	if len(failures) != 0 {
		t.Fatalf("concurrent class registration failed: %v", failures)
	}
	for i := 0; i < registrations; i++ {
		name := fmt.Sprintf("LookupClass%02d", i)
		identity := fmt.Sprintf("LookupProject%02d", i)
		if _, ok := ctx.ClassDefinitionByIdentity(identity, name); !ok {
			t.Errorf("missing registered class %s.%s", identity, name)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestReferencedClassLookupSynchronizesWithRegistration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ConcurrentReferencedClass",
		Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
	}
	const workers = 12
	start := make(chan struct{})
	var group sync.WaitGroup
	group.Add(workers + 1)
	var registrationErr error
	go func() {
		defer group.Done()
		<-start
		registrationErr = ctx.RegisterClassModule(module)
	}()
	for i := 0; i < workers; i++ {
		go func() {
			defer group.Done()
			<-start
			for j := 0; j < 100; j++ {
				value, err := newReferencedClassInstanceInTarget(ctx, module.Name)
				if err != nil {
					// A lookup that wins before publication is allowed to
					// observe the class as absent; it must not race the map.
					if !errors.Is(err, ErrUnknownProcedure) {
						t.Errorf("referenced class lookup: %v", err)
					}
					continue
				}
				object, objectErr := value.Object()
				if objectErr != nil {
					t.Errorf("read referenced instance object: %v", objectErr)
					continue
				}
				instance, ok := object.(*classInstance)
				if !ok || instance == nil {
					t.Errorf("referenced instance has unexpected type %T", object)
					continue
				}
				if disposeErr := instance.Dispose(); disposeErr != nil {
					t.Errorf("dispose referenced instance: %v", disposeErr)
				}
			}
		}()
	}
	close(start)
	group.Wait()
	if registrationErr != nil {
		t.Fatalf("register referenced class: %v", registrationErr)
	}
	finalValue, err := newReferencedClassInstanceInTarget(ctx, module.Name)
	if err != nil {
		t.Fatalf("lookup after publication: %v", err)
	}
	finalObject, err := finalValue.Object()
	if err != nil {
		t.Fatalf("read final referenced instance: %v", err)
	}
	finalInstance, ok := finalObject.(*classInstance)
	if !ok || finalInstance == nil {
		t.Fatalf("final referenced instance has unexpected type %T", finalObject)
	}
	if err := finalInstance.Dispose(); err != nil {
		t.Fatalf("dispose final referenced instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestCrossProjectClassRegistrationBusyErrorIsRetryable(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterClassModule(&ast.Module{
		Name: "IRegistryBusyContract",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register target contract: %v", err)
	}

	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Library", target); err != nil {
		t.Fatalf("register project reference: %v", err)
	}
	implementation := &ast.Module{
		Name: "RegistryBusyImplementation",
		Kind: ast.ClassModule,
		Implements: []string{"Library.IRegistryBusyContract"},
	}

	// Hold the target lock to force the non-blocking cross-project acquisition
	// to report contention. The failed attempt must not publish the class.
	target.classRegistrationMu.Lock()
	err := caller.RegisterClassModule(implementation)
	target.classRegistrationMu.Unlock()
	if !errors.Is(err, ErrClassRegistryBusy) {
		t.Fatalf("busy registration error = %v, want ErrClassRegistryBusy", err)
	}
	if !errors.Is(err, ErrInvalidInterfaceImplementation) {
		t.Fatalf("busy registration error = %v, want ErrInvalidInterfaceImplementation compatibility", err)
	}
	if caller.classes[normalizeIdentifier(implementation.Name)] != nil {
		t.Fatal("busy registration published an implementation class")
	}

	// The same immutable module can be retried after the target transaction
	// releases its registry lock.
	if err := caller.RegisterClassModule(implementation); err != nil {
		t.Fatalf("retry class registration after contention: %v", err)
	}
	if caller.classes[normalizeIdentifier(implementation.Name)] == nil {
		t.Fatal("successful retry did not publish implementation class")
	}
	if err := caller.Close(); err != nil {
		t.Fatalf("close caller context: %v", err)
	}
	if err := target.Close(); err != nil {
		t.Fatalf("close target context: %v", err)
	}
}
