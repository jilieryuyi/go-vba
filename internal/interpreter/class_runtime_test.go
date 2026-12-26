package interpreter

import (
	"errors"
	"fmt"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// testHostObject is a minimal opaque host object shared by class runtime tests.
// These tests exercise object-reference preservation, not host dispatch behavior.
type testHostObject struct{}

// Source: class_runtime_lifecycle_concurrency_test.go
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
				if disposeErr := instance.dispose(); disposeErr != nil {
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
	if err := finalInstance.dispose(); err != nil {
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

// Source: class_runtime_staged_storage_test.go
func TestVariablePublishStagedAliasSnapshotAdvancesEachChangedAliasRevision(t *testing.T) {
	writer := &variable{name: "writer"}
	alias := &variable{name: "alias"}

	values := []runtime.Variant{runtime.Long(10), runtime.Long(20), runtime.Long(35)}
	for index, staged := range values {
		// The initiating cell's assignValue path has already advanced its
		// revision. Publishing its snapshot must not count the same write twice.
		writer.revisionCounter().Add(1)
		writer.publishStagedAliasSnapshot(staged, false)
		alias.publishStagedAliasSnapshot(staged, true)

		wantRevision := uint64(index + 1)
		if got := writer.revisionCounter().Load(); got != wantRevision {
			t.Fatalf("initiating cell revision after update %d = %d, want %d", index+1, got, wantRevision)
		}
		if got := alias.revisionCounter().Load(); got != wantRevision {
			t.Fatalf("alias cell revision after update %d = %d, want %d", index+1, got, wantRevision)
		}
		for _, cell := range []*variable{writer, alias} {
			got, err := cell.currentValue()
			if err != nil {
				t.Fatalf("read staged snapshot after update %d: %v", index+1, err)
			}
			gotValue, err := got.Int64()
			if err != nil {
				t.Fatalf("convert staged snapshot after update %d: %v", index+1, err)
			}
			wantValue, _ := staged.Int64()
			if gotValue != wantValue {
				t.Fatalf("cell %s snapshot after update %d = %d, want %d", cell.name, index+1, gotValue, wantValue)
			}
		}
	}
}

// Source: class_runtime_storage_identity_test.go
func TestHostArgumentStorageIdentitySeparatesAdapterAndPositionNamespaces(t *testing.T) {
	adapter := hostArgumentStorageIdentity{
		kind:     hostArgumentStorageByAdapter,
		identity: "argument:0",
	}
	position := hostArgumentStorageIdentity{
		kind:     hostArgumentStorageByPosition,
		position: 0,
	}
	if adapter == position {
		t.Fatal("adapter identity must not collide with a positional fallback")
	}
}

func TestHostArgumentStorageIdentityGroupsOnlyEqualAdapterKeys(t *testing.T) {
	first := hostArgumentStorageIdentity{kind: hostArgumentStorageByAdapter, identity: "host-cell-1"}
	repeated := hostArgumentStorageIdentity{kind: hostArgumentStorageByAdapter, identity: "host-cell-1"}
	other := hostArgumentStorageIdentity{kind: hostArgumentStorageByAdapter, identity: "host-cell-2"}
	if first != repeated {
		t.Fatal("equal adapter identities should group the same Host storage location")
	}
	if first == other {
		t.Fatal("different adapter identities must remain independent")
	}
}

func TestHostArgumentStorageIdentityKeepsLegacyArgumentsIndependent(t *testing.T) {
	first := hostArgumentStorageIdentity{kind: hostArgumentStorageByPosition, position: 0}
	second := hostArgumentStorageIdentity{kind: hostArgumentStorageByPosition, position: 1}
	if first == second {
		t.Fatal("legacy references without adapter identity must not be aliased")
	}
}

// Source: class_runtime_test.go
func TestClassModuleNewAndPropertyGetLet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "Counter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Value",
				ReturnType: longType,
				Body:       parseStatementsForContext("Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyLetProcedure,
				Name:       "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("New Counter"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("New Counter"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("a", first); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("b", second); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("a.Value = 41")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("a.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 41 {
		t.Fatalf("a.Value = %d, want 41", number)
	}
	value, err = ctx.Evaluate(parseExpressionForContext("b.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 0 {
		t.Fatalf("b.Value = %d, want independent default 0", number)
	}
}

func TestClassPropertyLetByRefFixedLengthStringValueParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	stringType := &ast.TypeReference{Name: "String"}
	fixedStringType := &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("3")}
	classModule := &ast.Module{
		Name: "FixedStringProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: stringType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: stringType, Body: parseStatementsForContext("Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: fixedStringType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New FixedStringProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(`item.Value = "ABCDE"`)); err != nil {
		t.Fatalf("assign fixed-length Property Let value: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "ABC" {
		t.Fatalf("item.Value = %q, %v; want %q", actual, err, "ABC")
	}
}

func TestClassPropertySetByRefObjectValueParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "ByRefObjectHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mObject", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Child",
				ReturnType: objectType, Body: parseStatementsForContext("Set Child = mObject"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set mObject = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	child := runtime.ObjectValue(&testHostObject{})
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ByRefObjectHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = child")); err != nil {
		t.Fatalf("assign ByRef Property Set value: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := object.(*testHostObject); !ok {
		t.Fatalf("Child object type = %T, want *testHostObject", object)
	}
}

func TestClassModulePropertySetUsesObjectReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "Holder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mObject", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Child",
				ReturnType: &ast.TypeReference{Name: "Object", IsObject: true},
				Body:       parseStatementsForContext("Set Child = mObject"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertySetProcedure,
				Name:       "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("Set mObject = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	child := runtime.ObjectValue(&testHostObject{})
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New Holder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = child")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := object.(*testHostObject); !ok {
		t.Fatalf("Child object type = %T, want *testHostObject", object)
	}
}

func TestClassPropertyGetOnlyRejectsLetAssignmentWithVBA451(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "ReadOnlyValue",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Value = 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ReadOnlyValue"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	err = ctx.Execute(parseStatementsForContext("item.Value = 20"))
	var vbaErr *runtime.RuntimeError
	if !errors.As(err, &vbaErr) {
		t.Fatalf("assignment error = %v, want RuntimeError", err)
	}
	if vbaErr.Number != 451 {
		t.Fatalf("error number = %d, want 451: %+v", vbaErr.Number, vbaErr)
	}
}

func TestClassPropertyGetOnlyDoesNotMaskMissingMember(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "ReadOnlyValueMissingMember",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Value = 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ReadOnlyValueMissingMember"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	err = ctx.Execute(parseStatementsForContext("item.Missing = 20"))
	var vbaErr *runtime.RuntimeError
	if !errors.As(err, &vbaErr) {
		t.Fatalf("missing member error = %v, want RuntimeError", err)
	}
	if vbaErr.Number == 451 {
		t.Fatalf("missing member was incorrectly classified as Property Let not defined: %+v", vbaErr)
	}
	if vbaErr.Number != 35 {
		t.Fatalf("missing member error number = %d, want existing unknown-member mapping 35", vbaErr.Number)
	}
}

func TestImplementsInterfaceTypeAssignmentAndSignatureValidation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{
		Name: "IReader",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Parameters: []*ast.Parameter{{Name: "offset", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
			},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name:       "MemoryReader",
		Kind:       ast.ClassModule,
		Implements: []string{"IReader"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Parameters: []*ast.Parameter{{Name: "position", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
			},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatalf("register valid implementation: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{Name: "Unrelated", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim reader As IReader")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set reader = New MemoryReader")); err != nil {
		t.Fatalf("assign implementing object to interface variable: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set reader = New Unrelated")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("assign unrelated object = %v, want ErrObjectTypeMismatch", err)
	}
}

func TestImplementsRejectsMissingOrIncompatibleMembers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{
		Name: "IWriter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Write",
				Parameters: []*ast.Parameter{{Name: "text", Type: &ast.TypeReference{Name: "String"}, Passing: ast.ByVal}},
			},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	missing := &ast.Module{Name: "MissingWriter", Kind: ast.ClassModule, Implements: []string{"IWriter"}}
	if err := ctx.RegisterClassModule(missing); !errors.Is(err, ErrInvalidInterfaceImplementation) {
		t.Fatalf("missing member error = %v, want ErrInvalidInterfaceImplementation", err)
	}
	wrongSignature := &ast.Module{
		Name:       "WrongWriter",
		Kind:       ast.ClassModule,
		Implements: []string{"IWriter"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "_IWriter_Write",
				Parameters: []*ast.Parameter{{Name: "text", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
			},
		},
	}
	if err := ctx.RegisterClassModule(wrongSignature); !errors.Is(err, ErrInvalidInterfaceImplementation) {
		t.Fatalf("signature mismatch error = %v, want ErrInvalidInterfaceImplementation", err)
	}
}

func TestImplementsRequiresRegisteredInterfaceContract(t *testing.T) {
	t.Run("missing local interface", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		module := &ast.Module{Name: "NeedsContract", Kind: ast.ClassModule, Implements: []string{"INotLoaded"}}
		if err := ctx.RegisterClassModule(module); !errors.Is(err, ErrInvalidInterfaceImplementation) {
			t.Fatalf("missing contract error = %v, want ErrInvalidInterfaceImplementation", err)
		}
	})

	t.Run("unresolved project reference", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		module := &ast.Module{Name: "NeedsReferencedContract", Kind: ast.ClassModule, Implements: []string{"MissingLibrary.INotLoaded"}}
		err := ctx.RegisterClassModule(module)
		if !errors.Is(err, ErrInvalidInterfaceImplementation) {
			t.Fatalf("unresolved project Implements error = %v, want ErrInvalidInterfaceImplementation", err)
		}
		if !errors.Is(err, ErrUnknownProcedure) {
			t.Fatalf("unresolved project Implements error = %v, want underlying ErrUnknownProcedure", err)
		}
	})
}

func TestClassUDTFieldsAndPropertyGetEnforceDeclaredTypes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTClassPropertyTypes",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "RecordA", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.UserTypeDeclaration{Name: "RecordB", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "validRecord", Type: udtType("RecordA")},
				{Name: "wrongRecord", Type: udtType("RecordB")},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT module: %v", err)
	}
	moduleValues := ctx.modules["udtclasspropertytypes"].variables
	validRecord, err := moduleValues.Get("validRecord")
	if err != nil {
		t.Fatal(err)
	}
	wrongRecord, err := moduleValues.Get("wrongRecord")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("validRecord", validRecord); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("wrongRecord", wrongRecord); err != nil {
		t.Fatal(err)
	}
	classModule := &ast.Module{
		Name: "UDTPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access:    ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "RecordValue", Type: udtType("RecordA")}},
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Snapshot",
				ReturnType: udtType("RecordA"),
				Body:       parseStatementsForContext("Snapshot = RecordValue"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "WrongSnapshot",
				ReturnType: udtType("RecordA"),
				Body:       parseStatementsForContext("WrongSnapshot = wrongRecord"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New UDTPropertyHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.RecordValue = validRecord")); err != nil {
		t.Fatalf("assign matching UDT class field: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.RecordValue = wrongRecord")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign mismatched UDT class field error = %v, want ErrUDTTypeMismatch", err)
	}
	if err := ctx.Execute(parseStatementsForContext("validRecord = holder.Snapshot")); err != nil {
		t.Fatalf("read matching UDT Property Get: %v", err)
	}
	snapshot, err := ctx.Evaluate(parseExpressionForContext("holder.Snapshot"))
	if err != nil {
		t.Fatalf("evaluate UDT Property Get: %v", err)
	}
	if name, err := snapshot.UserDefinedTypeName(); err != nil || name != "RecordA" {
		t.Fatalf("Snapshot UDT type = %q, %v; want RecordA", name, err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("holder.WrongSnapshot")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("wrong Property Get result error = %v, want ErrUDTTypeMismatch", err)
	}
}


func TestClassReleaseWithoutTerminatorUsesUnifiedCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NoTerminatorCleanup", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New NoTerminatorCleanup"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("object type = %T, want *classInstance", object)
	}

	detached := false
	instance.listeners["changed"] = make(map[uint64]EventHandler)
	instance.staticLocals["handler"] = NewEnvironment()
	instance.withEventsUnsubs["source"] = []func(){func() { detached = true }}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release class without Class_Terminate: %v", err)
	}
	if !instance.disposed {
		t.Fatal("instance was not marked disposed")
	}
	if !detached {
		t.Fatal("WithEvents unsubscribe callback was not invoked")
	}
	if instance.listeners != nil || instance.staticLocals != nil || instance.withEventsUnsubs != nil {
		t.Fatal("instance runtime state was not fully released")
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("repeated release should be idempotent: %v", err)
	}
}


func TestRegisterClassRejectsUnknownProcedureSignatureTypes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "InvalidSignatureClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Consume",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "MissingClassType"},
					Passing: ast.ByVal,
				}},
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err == nil || !strings.Contains(err.Error(), "MissingClassType") {
		t.Fatalf("RegisterClassModule error = %v, want unknown signature type MissingClassType", err)
	}
	if _, exists := ctx.classes["invalidsignatureclass"]; exists {
		t.Fatal("class with an invalid procedure signature was registered")
	}
}


func TestRegisterClassRejectsUnknownFieldType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UnknownFieldType",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "Value",
				Type: &ast.TypeReference{Name: "MissingFieldType"},
			}}},
		},
	}
	if err := ctx.RegisterClassModule(module); err == nil || !strings.Contains(err.Error(), "MissingFieldType") {
		t.Fatalf("RegisterClassModule error = %v, want unknown field type MissingFieldType", err)
	}
	if _, exists := ctx.classes["unknownfieldtype"]; exists {
		t.Fatal("class with an invalid field type was registered")
	}
}

func TestRegisterClassRejectsWithEventsScalarField(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "InvalidWithEventsField",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{
					Name: "Changed",
					Type: &ast.TypeReference{Name: "Long"},
				}},
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err == nil || !strings.Contains(err.Error(), "WithEvents") {
		t.Fatalf("RegisterClassModule error = %v, want invalid WithEvents field type", err)
	}
	if _, exists := ctx.classes["invalidwitheventsfield"]; exists {
		t.Fatal("class with an invalid WithEvents field type was registered")
	}
}


func TestRegisterClassRejectsDuplicateFieldsCaseInsensitively(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "DuplicateFields",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "Count",
				Type: &ast.TypeReference{Name: "Long"},
			}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "count",
				Type: &ast.TypeReference{Name: "Long"},
			}}},
		},
	}
	if err := ctx.RegisterClassModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate class field") {
		t.Fatalf("RegisterClassModule error = %v, want duplicate class field", err)
	}
	if _, exists := ctx.classes["duplicatefields"]; exists {
		t.Fatal("class with duplicate fields was registered")
	}
}

func TestRegisterClassRejectsFieldProcedureNameConflict(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "FieldProcedureConflict",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "Value",
				Type: &ast.TypeReference{Name: "Long"},
			}}},
			&ast.ProcedureDeclaration{
				Name: "value",
				Kind: ast.SubProcedure,
				Access: ast.PublicAccess,
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "conflicts") {
		t.Fatalf("RegisterClassModule error = %v, want field/procedure conflict", err)
	}
	if _, exists := ctx.classes["fieldprocedureconflict"]; exists {
		t.Fatal("class with a field/procedure name conflict was registered")
	}
}


func TestRegisterClassRejectsDuplicateEnumMembers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ClassDuplicateEnumMembers",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{
				Name: "Status",
				Members: []*ast.EnumMember{{Name: "Ready"}, {Name: "READY"}},
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate member") {
		t.Fatalf("RegisterClassModule error = %v, want duplicate enum member", err)
	}
	if _, exists := ctx.classes["classduplicateenummembers"]; exists {
		t.Fatal("class with duplicate enum members was registered")
	}
}


func TestResolveClassDefaultMemberValidatesUserMemIDMetadata(t *testing.T) {
	publicGetter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyGetProcedure, Access: ast.PublicAccess,
	}
	privateGetter := &ast.ProcedureDeclaration{
		Name: "Hidden", Kind: ast.PropertyGetProcedure, Access: ast.PrivateAccess,
	}
	attribute := func(name, value string) *ast.Attribute {
		return &ast.Attribute{Name: name, Value: parseExpressionForContext(value)}
	}
	cases := []struct {
		name          string
		attributes    []*ast.Attribute
		procedures    map[string][]*ast.ProcedureDeclaration
		wantMember    string
		wantErrorText string
	}{
		{
			name:       "public member resolves case insensitively",
			attributes: []*ast.Attribute{attribute("item.VB_UserMemId", "0")},
			procedures: map[string][]*ast.ProcedureDeclaration{"item": {publicGetter}},
			wantMember: "item",
		},
		{
			name:          "unknown member is rejected",
			attributes:    []*ast.Attribute{attribute("Missing.VB_UserMemId", "0")},
			procedures:    map[string][]*ast.ProcedureDeclaration{},
			wantErrorText: "is not declared",
		},
		{
			name:          "private member is rejected",
			attributes:    []*ast.Attribute{attribute("Hidden.VB_UserMemId", "0")},
			procedures:    map[string][]*ast.ProcedureDeclaration{"hidden": {privateGetter}},
			wantErrorText: "no publicly callable",
		},
		{
			name:       "public setter-only member is a valid default member",
			attributes: []*ast.Attribute{attribute("WriteOnly.VB_UserMemId", "0")},
			procedures: map[string][]*ast.ProcedureDeclaration{
				"writeonly": {{Name: "WriteOnly", Kind: ast.PropertyLetProcedure, Access: ast.PublicAccess}},
			},
			wantMember: "WriteOnly",
		},
		{
			name:       "public Function is a valid default member",
			attributes: []*ast.Attribute{attribute("Lookup.VB_UserMemId", "0")},
			procedures: map[string][]*ast.ProcedureDeclaration{
				"lookup": {{Name: "Lookup", Kind: ast.FunctionProcedure, Access: ast.PublicAccess}},
			},
			wantMember: "Lookup",
		},
		{
			name:       "public Sub is not a valid default member",
			attributes: []*ast.Attribute{attribute("Run.VB_UserMemId", "0")},
			procedures: map[string][]*ast.ProcedureDeclaration{
				"run": {{Name: "Run", Kind: ast.SubProcedure, Access: ast.PublicAccess}},
			},
			wantErrorText: "no publicly callable",
		},
		{
			name:       "multiple public default getters are rejected",
			attributes: []*ast.Attribute{attribute("Item.VB_UserMemId", "0")},
			procedures: map[string][]*ast.ProcedureDeclaration{
				"item": {
					publicGetter,
					{Name: "Item", Kind: ast.FunctionProcedure, Access: ast.PublicAccess},
				},
			},
			wantErrorText: "multiple public Property Get or Function",
		},
		{
			name:       "public Sub cannot expose a private Property Get as default",
			attributes: []*ast.Attribute{attribute("Hidden.VB_UserMemId", "0")},
			procedures: map[string][]*ast.ProcedureDeclaration{
				"hidden": {
					privateGetter,
					{Name: "Hidden", Kind: ast.SubProcedure, Access: ast.PublicAccess},
				},
			},
			wantErrorText: "no publicly callable",
		},
		{
			name:       "public setter cannot expose a private getter as default",
			attributes: []*ast.Attribute{attribute("Hidden.VB_UserMemId", "0")},
			procedures: map[string][]*ast.ProcedureDeclaration{
				"hidden": {
					privateGetter,
					{Name: "Hidden", Kind: ast.PropertyLetProcedure, Access: ast.PublicAccess},
				},
			},
			wantErrorText: "no publicly callable",
		},
		{
			name:          "non numeric member id is rejected",
			attributes:    []*ast.Attribute{attribute("Item.VB_UserMemId", "\"zero\"")},
			procedures:    map[string][]*ast.ProcedureDeclaration{"item": {publicGetter}},
			wantErrorText: "integer literal",
		},
		{
			name:          "floating zero member id is rejected",
			attributes:    []*ast.Attribute{attribute("Item.VB_UserMemId", "0.0")},
			procedures:    map[string][]*ast.ProcedureDeclaration{"item": {publicGetter}},
			wantErrorText: "integer literal",
		},
		{
			name:          "fractional member id is rejected",
			attributes:    []*ast.Attribute{attribute("Item.VB_UserMemId", "0.5")},
			procedures:    map[string][]*ast.ProcedureDeclaration{"item": {publicGetter}},
			wantErrorText: "integer literal",
		},
		{
			name:       "hexadecimal integer zero resolves as default member",
			attributes: []*ast.Attribute{attribute("Item.VB_UserMemId", "&H0")},
			procedures: map[string][]*ast.ProcedureDeclaration{"item": {publicGetter}},
			wantMember: "Item",
		},
		{
			name:       "octal integer zero resolves as default member",
			attributes: []*ast.Attribute{attribute("Item.VB_UserMemId", "&O0")},
			procedures: map[string][]*ast.ProcedureDeclaration{"item": {publicGetter}},
			wantMember: "Item",
		},
		{
			name: "multiple default attributes are rejected",
			attributes: []*ast.Attribute{
				attribute("Item.VB_UserMemId", "0"),
				attribute("Other.VB_UserMemId", "0"),
			},
			procedures: map[string][]*ast.ProcedureDeclaration{
				"item":  {publicGetter},
				"other": {{Name: "Other", Kind: ast.FunctionProcedure, Access: ast.PublicAccess}},
			},
			wantErrorText: "duplicate or multiple default",
		},
		{
			name:       "nonzero dispatch id is not a default member",
			attributes: []*ast.Attribute{attribute("Item.VB_UserMemId", "42")},
			procedures: map[string][]*ast.ProcedureDeclaration{"item": {publicGetter}},
		},
		{
			name:       "negative dispatch id is valid and not the default member",
			attributes: []*ast.Attribute{attribute("Item.VB_UserMemId", "-4")},
			procedures: map[string][]*ast.ProcedureDeclaration{"item": {publicGetter}},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got, err := resolveClassDefaultMember("DefaultMemberFixture", test.attributes, test.procedures)
			if test.wantErrorText != "" {
				if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(test.wantErrorText)) {
					t.Fatalf("resolveClassDefaultMember() error = %v, want substring %q", err, test.wantErrorText)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveClassDefaultMember() error = %v", err)
			}
			if got != test.wantMember {
				t.Fatalf("resolveClassDefaultMember() = %q, want %q", got, test.wantMember)
			}
		})
	}
}

func TestRegisterClassRejectsInvalidDefaultMemberMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "InvalidDefaultMember",
		Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{
			Name: "Missing.VB_UserMemId",
			Value: parseExpressionForContext("0"),
		}},
	}
	if err := ctx.RegisterClassModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "not declared") {
		t.Fatalf("RegisterClassModule() error = %v, want missing default member error", err)
	}
	if _, exists := ctx.classes["invaliddefaultmember"]; exists {
		t.Fatal("class with invalid default member metadata was registered")
	}
}


func TestClassDefaultIndexedPropertyReadAndLetWrite(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "DefaultIndexedValue",
		Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{
			Name: "Item.VB_UserMemId",
			Value: parseExpressionForContext("0"),
		}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mValue", Type: longType,
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Item",
				Access: ast.PublicAccess, ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Item = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Access: ast.PublicAccess,
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register default indexed property: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New DefaultIndexedValue"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item(3) = 27")); err != nil {
		t.Fatalf("write through default indexed Property Let: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item(3)"))
	if err != nil {
		t.Fatalf("read through default indexed Property Get: %v", err)
	}
	value, err := got.Int64()
	if err != nil || value != 27 {
		t.Fatalf("item(3) = %d, %v; want 27", value, err)
	}
}


func TestClassObjectValuedPropertyDelegatesToChildDefaultMember(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	childModule := &ast.Module{
		Name: "DefaultIndexedChild",
		Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{
			Name: "Item.VB_UserMemId",
			Value: parseExpressionForContext("0"),
		}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Item", Access: ast.PublicAccess,
				ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Item = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item", Access: ast.PublicAccess,
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(childModule); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	parentModule := &ast.Module{
		Name: "DefaultIndexedParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Child", Access: ast.PublicAccess,
				ReturnType: objectType, Body: parseStatementsForContext("Set Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child", Access: ast.PublicAccess,
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mChild = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(parentModule); err != nil {
		t.Fatalf("register parent class: %v", err)
	}
	child, err := ctx.Evaluate(parseExpressionForContext("New DefaultIndexedChild"))
	if err != nil {
		t.Fatal(err)
	}
	parent, err := ctx.Evaluate(parseExpressionForContext("New DefaultIndexedParent"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("parent", parent); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set parent.Child = child")); err != nil {
		t.Fatalf("set parent child property: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("parent.Child(2) = 63")); err != nil {
		t.Fatalf("write through object-valued Property Get default member: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("parent.Child(2)"))
	if err != nil {
		t.Fatalf("read through object-valued Property Get default member: %v", err)
	}
	value, err := got.Int64()
	if err != nil || value != 63 {
		t.Fatalf("parent.Child(2) = %d, %v; want 63", value, err)
	}
}


func TestClassDefaultIndexedPropertySetPreservesObjectReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "DefaultIndexedObjectSlot",
		Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{
			Name: "Item.VB_UserMemId",
			Value: parseExpressionForContext("0"),
		}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mObject", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Item", Access: ast.PublicAccess,
				ReturnType: objectType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set Item = mObject"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Item", Access: ast.PublicAccess,
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set mObject = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register default indexed object property: %v", err)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("New DefaultIndexedObjectSlot"))
	if err != nil {
		t.Fatal(err)
	}
	child := runtime.ObjectValue(&testHostObject{})
	if err := ctx.DeclareVariable("item", item); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set item(1) = child")); err != nil {
		t.Fatalf("Set indexed default property: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item(1)"))
	if err != nil {
		t.Fatalf("read indexed default object property: %v", err)
	}
	gotObject, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	wantObject, err := child.Object()
	if err != nil {
		t.Fatal(err)
	}
	if gotObject != wantObject {
		t.Fatalf("default Property Set stored object %T, want same reference %T", gotObject, wantObject)
	}
}


func TestClassDefaultMemberNamedByRefIndexArgument(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "DefaultByRefIndex",
		Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{
			Name: "Item.VB_UserMemId",
			Value: parseExpressionForContext("0"),
		}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Item", Access: ast.PublicAccess,
				ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("index = index + 1\nItem = index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register default ByRef index property: %v", err)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("New DefaultByRefIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", item); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(8)); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item(index:=indexValue)"))
	if err != nil {
		t.Fatalf("invoke default member with named ByRef index: %v", err)
	}
	value, err := got.Int64()
	if err != nil || value != 9 {
		t.Fatalf("default member result = %d, %v; want 9", value, err)
	}
	updated, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	updatedValue, err := updated.Int64()
	if err != nil || updatedValue != 9 {
		t.Fatalf("ByRef indexValue = %d, %v; want 9", updatedValue, err)
	}
}

func TestClassDefaultPropertyLetAndSetBindNamedByRefIndexArguments(t *testing.T) {
	t.Run("Let", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		longType := &ast.TypeReference{Name: "Long"}
		module := &ast.Module{
			Name: "DefaultNamedLet",
			Kind: ast.ClassModule,
			Attributes: []*ast.Attribute{{
				Name: "Item.VB_UserMemId",
				Value: parseExpressionForContext("0"),
			}},
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
				&ast.ProcedureDeclaration{
					Kind: ast.PropertyGetProcedure, Name: "Item", Access: ast.PublicAccess,
					ReturnType: longType,
					Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByRef}},
					Body: parseStatementsForContext("Item = stored"),
				},
				&ast.ProcedureDeclaration{
					Kind: ast.PropertyLetProcedure, Name: "Item", Access: ast.PublicAccess,
					Parameters: []*ast.Parameter{
						{Name: "index", Type: longType, Passing: ast.ByRef},
						{Name: "newValue", Type: longType, Passing: ast.ByVal},
					},
					Body: parseStatementsForContext("index = index + 1\nstored = newValue"),
				},
			},
		}
		if err := ctx.RegisterClassModule(module); err != nil {
			t.Fatalf("register default Property Let: %v", err)
		}
		item, err := ctx.Evaluate(parseExpressionForContext("New DefaultNamedLet"))
		if err != nil {
			t.Fatal(err)
		}
		if err := ctx.DeclareVariable("item", item); err != nil {
			t.Fatal(err)
		}
		if err := ctx.DeclareVariable("indexValue", runtime.Long(3)); err != nil {
			t.Fatal(err)
		}
		if err := ctx.Execute(parseStatementsForContext("item(index:=indexValue) = 41")); err != nil {
			t.Fatalf("assign through named default Property Let: %v", err)
		}
		updated, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
		if err != nil {
			t.Fatal(err)
		}
		if value, _ := updated.Int64(); value != 4 {
			t.Fatalf("Let ByRef index = %v, want 4", updated)
		}
		got, err := ctx.Evaluate(parseExpressionForContext("item(indexValue)"))
		if err != nil {
			t.Fatal(err)
		}
		if value, _ := got.Int64(); value != 41 {
			t.Fatalf("default Property Let value = %v, want 41", got)
		}
	})

	t.Run("Set", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		longType := &ast.TypeReference{Name: "Long"}
		objectType := &ast.TypeReference{Name: "Object", IsObject: true}
		module := &ast.Module{
			Name: "DefaultNamedSet",
			Kind: ast.ClassModule,
			Attributes: []*ast.Attribute{{
				Name: "Item.VB_UserMemId",
				Value: parseExpressionForContext("0"),
			}},
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: objectType}}},
				&ast.ProcedureDeclaration{
					Kind: ast.PropertyGetProcedure, Name: "Item", Access: ast.PublicAccess,
					ReturnType: objectType,
					Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByRef}},
					Body: parseStatementsForContext("Set Item = stored"),
				},
				&ast.ProcedureDeclaration{
					Kind: ast.PropertySetProcedure, Name: "Item", Access: ast.PublicAccess,
					Parameters: []*ast.Parameter{
						{Name: "index", Type: longType, Passing: ast.ByRef},
						{Name: "newValue", Type: objectType, Passing: ast.ByVal},
					},
					Body: parseStatementsForContext("index = index + 1\nSet stored = newValue"),
				},
			},
		}
		if err := ctx.RegisterClassModule(module); err != nil {
			t.Fatalf("register default Property Set: %v", err)
		}
		item, err := ctx.Evaluate(parseExpressionForContext("New DefaultNamedSet"))
		if err != nil {
			t.Fatal(err)
		}
		child := runtime.ObjectValue(&testHostObject{})
		if err := ctx.DeclareVariable("item", item); err != nil {
			t.Fatal(err)
		}
		if err := ctx.DeclareVariable("child", child); err != nil {
			t.Fatal(err)
		}
		if err := ctx.DeclareVariable("indexValue", runtime.Long(6)); err != nil {
			t.Fatal(err)
		}
		if err := ctx.Execute(parseStatementsForContext("Set item(index:=indexValue) = child")); err != nil {
			t.Fatalf("assign through named default Property Set: %v", err)
		}
		updated, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
		if err != nil {
			t.Fatal(err)
		}
		if value, _ := updated.Int64(); value != 7 {
			t.Fatalf("Set ByRef index = %v, want 7", updated)
		}
		got, err := ctx.Evaluate(parseExpressionForContext("item(indexValue)"))
		if err != nil {
			t.Fatal(err)
		}
		gotObject, err := got.Object()
		if err != nil {
			t.Fatal(err)
		}
		wantObject, err := child.Object()
		if err != nil {
			t.Fatal(err)
		}
		if gotObject != wantObject {
			t.Fatalf("default Property Set object = %T, want same reference %T", gotObject, wantObject)
		}
	})
}


func TestClassInstanceCarriesProjectTypeIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "Customer", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", module); err != nil {
		t.Fatalf("register Customer: %v", err)
	}
	value, err := ctx.NewClassInstanceByIdentity("project.crm", "Customer")
	if err != nil {
		t.Fatalf("construct Customer: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := object.(interface {
		VBATypeName() string
		VBATypeIdentity() string
		VBAProjectIdentity() string
	})
	if !ok {
		t.Fatalf("class instance %T does not expose project type identity", object)
	}
	if got, want := typed.VBATypeName(), "Customer"; got != want {
		t.Fatalf("VBATypeName() = %q, want %q", got, want)
	}
	if got, want := typed.VBATypeIdentity(), "project.crm::customer"; got != want {
		t.Fatalf("VBATypeIdentity() = %q, want %q", got, want)
	}
	if got, want := typed.VBAProjectIdentity(), "project.crm"; got != want {
		t.Fatalf("VBAProjectIdentity() = %q, want %q", got, want)
	}
}

func TestObjectAssignmentRejectsSameNamedClassFromDifferentProject(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.NewClassInstanceByIdentity("project.crm", "Customer")
	if err != nil {
		t.Fatal(err)
	}

	matching := &variable{
		name: "crmCustomer", declaredObjectType: "Customer",
		declaredObjectIdentity: "project.crm::customer",
	}
	if err := matching.assignValue(value, ast.SetAssignment); err != nil {
		t.Fatalf("assign matching project type: %v", err)
	}

	mismatching := &variable{
		name: "billingCustomer", declaredObjectType: "Customer",
		declaredObjectIdentity: "project.billing::customer",
	}
	if err := mismatching.assignValue(value, ast.SetAssignment); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("assign same-named class from another project error = %v, want ErrObjectTypeMismatch", err)
	}
}


func TestNewClassInstanceByIdentityDoesNotRequireLegacyNameIndex(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "IdentityOnly", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModuleWithIdentity("project.identity-only", module); err != nil {
		t.Fatal(err)
	}
	delete(ctx.classes, normalizeIdentifier(module.Name))

	value, err := ctx.NewClassInstanceByIdentity("project.identity-only", "IdentityOnly")
	if err != nil {
		t.Fatalf("construct through identity registry without legacy name entry: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object has type %T, want *classInstance", object)
	}
	if got, want := instance.VBATypeIdentity(), "project.identity-only::identityonly"; got != want {
		t.Fatalf("constructed instance identity = %q, want %q", got, want)
	}
}

func TestNewExpressionPrefersCurrentProjectClassIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{Name: "Customer", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModuleWithIdentity("project-A", classModule); err != nil {
		t.Fatal(err)
	}

	other := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := other.RegisterClassModuleWithIdentity("project-B", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}

	// Simulate a legacy name index populated by a later/imported project.
	// The identity registry remains authoritative for the current project.
	ctx.classes[normalizeIdentifier("Customer")] = other.classes[normalizeIdentifier("Customer")]
	ctx.projectIdentity = "project-A"

	value, err := ctx.Evaluate(parseExpressionForContext("New Customer"))
	if err != nil {
		t.Fatalf("evaluate New Customer: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("New Customer returned %T, want *classInstance", object)
	}
	if got := instance.VBAProjectIdentity(); got != "project-A" {
		t.Fatalf("New Customer project identity = %q, want project-A", got)
	}
}

func TestNewExpressionKeepsHostFactoryPrecedenceOverClassIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.factory", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	type factoryObject struct{ marker string }
	if err := ctx.RegisterObjectFactory("Customer", func() (runtime.Object, error) {
		return &factoryObject{marker: "host"}, nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx.projectIdentity = "project.factory"

	value, err := ctx.Evaluate(parseExpressionForContext("New Customer"))
	if err != nil {
		t.Fatalf("evaluate New Customer: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	created, ok := object.(*factoryObject)
	if !ok {
		t.Fatalf("New Customer returned %T, want host factory object", object)
	}
	if created.marker != "host" {
		t.Fatalf("factory marker = %q, want host", created.marker)
	}
}

func TestNewExpressionUsesLegacyClassLookupWithoutProjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "LegacyCustomer", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New LegacyCustomer"))
	if err != nil {
		t.Fatalf("evaluate legacy New expression: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("New LegacyCustomer returned %T, want *classInstance", object)
	}
	if got := instance.VBATypeName(); !strings.EqualFold(got, "LegacyCustomer") {
		t.Fatalf("legacy instance type name = %q, want LegacyCustomer", got)
	}
}

func TestNewExpressionUsesSemanticProjectIdentityInsteadOfCurrentProject(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModuleWithIdentity("project.billing", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	ctx.projectIdentity = "project.billing"
	bound := &ast.NewExpression{TypeName: "Customer", ProjectIdentity: "project.crm"}
	value, err := ctx.Evaluate(bound)
	if err != nil {
		t.Fatalf("evaluate identity-bound New Customer: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("New Customer returned %T, want *classInstance", object)
	}
	if got, want := instance.VBAProjectIdentity(), "project.crm"; got != want {
		t.Fatalf("constructed project identity = %q, want %q", got, want)
	}
}

func TestIdentityBoundNewExpressionKeepsHostFactoryPrecedence(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.factory", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	type factoryObject struct{ marker string }
	if err := ctx.RegisterObjectFactory("Customer", func() (runtime.Object, error) {
		return &factoryObject{marker: "host"}, nil
	}); err != nil {
		t.Fatal(err)
	}
	bound := &ast.NewExpression{TypeName: "Customer", ProjectIdentity: "project.factory"}
	value, err := ctx.Evaluate(bound)
	if err != nil {
		t.Fatalf("evaluate identity-bound New Customer: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	created, ok := object.(*factoryObject)
	if !ok {
		t.Fatalf("identity-bound New Customer returned %T, want host factory object", object)
	}
	if created.marker != "host" {
		t.Fatalf("factory marker = %q, want host", created.marker)
	}
}

func TestDeclaredObjectVariablesEnforceProjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	foreignContext := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := foreignContext.RegisterClassModuleWithIdentity("project.billing", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	foreignValue, err := foreignContext.NewClassInstanceByIdentity("project.billing", "Customer")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim customer As Customer")); err != nil {
		t.Fatalf("declare typed variable: %v", err)
	}
	if err := ctx.DeclareVariable("foreignCustomer", foreignValue); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set customer = foreignCustomer")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("assign same-named object from another project error = %v, want ErrObjectTypeMismatch", err)
	}
	ownValue, err := ctx.NewClassInstanceByIdentity("project.crm", "Customer")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("ownCustomer", ownValue); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set customer = ownCustomer")); err != nil {
		t.Fatalf("assign object from declaring project: %v", err)
	}

	// As New cells use a custom lazy reader/writer, but must retain the same
	// project identity guard as ordinary object variables.
	if err := ctx.declareAsNew(ctx.Variables, &ast.VariableDeclarator{
		Name: "lazyCustomer",
		Type: &ast.TypeReference{Name: "Customer"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set lazyCustomer = foreignCustomer")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("assign foreign object to As New variable error = %v, want ErrObjectTypeMismatch", err)
	}
}


func TestClassProcedureArgumentsEnforceProjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	serviceModule := &ast.Module{
		Name: "CustomerService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "AcceptByVal",
				Parameters: []*ast.Parameter{{
					Name: "customer", Type: &ast.TypeReference{Name: "Customer"}, Passing: ast.ByVal,
				}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "AcceptByRef",
				Parameters: []*ast.Parameter{{
					Name: "customer", Type: &ast.TypeReference{Name: "Customer"}, Passing: ast.ByRef,
				}},
			},
		},
	}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", serviceModule); err != nil {
		t.Fatal(err)
	}
	service, err := ctx.NewClassInstanceByIdentity("project.crm", "CustomerService")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}

	foreignContext := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := foreignContext.RegisterClassModuleWithIdentity("project.billing", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	foreignCustomer, err := foreignContext.NewClassInstanceByIdentity("project.billing", "Customer")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("foreignCustomer", foreignCustomer); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("service.AcceptByVal foreignCustomer")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("ByVal argument from another project error = %v, want ErrObjectTypeMismatch", err)
	}
	cell, err := ctx.Variables.findVariable("foreignCustomer")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a caller variable whose declared type name matches but whose
	// declaration belongs to another project; ByRef must compare identities.
	cell.declaredObjectType = "Customer"
	cell.declaredObjectIdentity = "project.billing::customer"
	if err := ctx.Execute(parseStatementsForContext("service.AcceptByRef foreignCustomer")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("ByRef argument with foreign declaration identity error = %v, want ErrObjectTypeMismatch", err)
	}
}



func TestByRefObjectArrayParameterEnforcesProjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "AcceptCustomers",
		Parameters: []*ast.Parameter{{
			Name: "customers",
			Type: &ast.TypeReference{Name: "Customer"},
			Passing: ast.ByRef,
			IsArray: true,
		}},
	}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "CustomerService", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{procedure},
	}); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Dim ownCustomers() As Customer")); err != nil {
		t.Fatalf("declare local object array: %v", err)
	}
	ownCell, err := ctx.Variables.findVariable("ownCustomers")
	if err != nil {
		t.Fatal(err)
	}
	ownValue, err := ownCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if ownCell.arrayElementObjectType != "Customer" || ownCell.arrayElementObjectIdentity == "" {
		t.Fatalf("object array metadata = (%q, %q), want Customer and a project identity", ownCell.arrayElementObjectType, ownCell.arrayElementObjectIdentity)
	}

	foreignContext := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := foreignContext.RegisterClassModuleWithIdentity("project.billing", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	if err := foreignContext.Execute(parseStatementsForContext("Dim foreignCustomers() As Customer")); err != nil {
		t.Fatalf("declare foreign object array: %v", err)
	}
	foreignCell, err := foreignContext.Variables.findVariable("foreignCustomers")
	if err != nil {
		t.Fatal(err)
	}
	foreignValue, err := foreignCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{cell: foreignCell, value: foreignValue}}); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("ByRef object array from another project error = %v, want ErrObjectTypeMismatch", err)
	}
	if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{cell: ownCell, value: ownValue}}); err != nil {
		t.Fatalf("ByRef object array from declaring project: %v", err)
	}
}


func TestClassObjectArrayFieldsPreserveByRefDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	customerType := &ast.TypeReference{Name: "Customer"}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "AcceptCustomers",
		Parameters: []*ast.Parameter{{
			Name: "customers", Type: customerType, Passing: ast.ByRef, IsArray: true,
		}},
	}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "CustomerService", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{procedure},
	}); err != nil {
		t.Fatal(err)
	}
	holderModule := &ast.Module{
		Name: "CustomerArrayHolder", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name: "customers", Type: customerType, IsArray: true,
			}}},
		},
	}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", holderModule); err != nil {
		t.Fatalf("register CRM array holder: %v", err)
	}
	holderValue, err := ctx.NewClassInstanceByIdentity("project.crm", "CustomerArrayHolder")
	if err != nil {
		t.Fatalf("construct CRM array holder: %v", err)
	}
	holderObject, err := holderValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	holder := holderObject.(*classInstance)
	ownCell, err := holder.arrayFieldCell("customers")
	if err != nil {
		t.Fatal(err)
	}
	ownValue, err := ownCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if !ownCell.arrayDeclared || ownCell.arrayElementObjectType != "Customer" ||
		ownCell.arrayElementObjectIdentity != "project.crm::customer" {
		t.Fatalf("class array metadata = declared:%v type:%q identity:%q",
			ownCell.arrayDeclared, ownCell.arrayElementObjectType, ownCell.arrayElementObjectIdentity)
	}
	if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{cell: ownCell, value: ownValue}}); err != nil {
		t.Fatalf("ByRef parameter should accept same-project class array field: %v", err)
	}

	foreign := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := foreign.RegisterClassModuleWithIdentity("project.billing", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	if err := foreign.RegisterClassModuleWithIdentity("project.billing", holderModule); err != nil {
		t.Fatal(err)
	}
	foreignValue, err := foreign.NewClassInstanceByIdentity("project.billing", "CustomerArrayHolder")
	if err != nil {
		t.Fatal(err)
	}
	foreignObject, err := foreignValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	foreignHolder := foreignObject.(*classInstance)
	foreignCell, err := foreignHolder.arrayFieldCell("customers")
	if err != nil {
		t.Fatal(err)
	}
	foreignArray, err := foreignCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{cell: foreignCell, value: foreignArray}}); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("ByRef parameter should reject same-named foreign-project class array: %v", err)
	}
}


func TestClassArrayFieldsPreserveEnumAndUDTElementIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	typesModule := &ast.Module{
		Name: "SharedTypes",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Color", Members: []*ast.EnumMember{{Name: "Red"}, {Name: "Blue"}}},
			&ast.UserTypeDeclaration{Name: "Point", Fields: []*ast.VariableDeclarator{{Name: "X", Type: &ast.TypeReference{Name: "Long"}}}},
		},
	}
	if err := ctx.RegisterModule(typesModule); err != nil {
		t.Fatalf("register shared types: %v", err)
	}
	enumType := &ast.TypeReference{Name: "Color"}
	udtType := &ast.TypeReference{Name: "Point"}
	fixedStringType := &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("3")}
	acceptEnum := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "AcceptColors",
		Parameters: []*ast.Parameter{{Name: "values", Type: enumType, Passing: ast.ByRef, IsArray: true}},
	}
	acceptUDT := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "AcceptPoints",
		Parameters: []*ast.Parameter{{Name: "values", Type: udtType, Passing: ast.ByRef, IsArray: true}},
	}
	acceptCodes := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "AcceptCodes",
		Parameters: []*ast.Parameter{{Name: "values", Type: fixedStringType, Passing: ast.ByRef, IsArray: true}},
	}
	holderModule := &ast.Module{
		Name: "TypedArrayHolder", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "colors", Type: enumType, IsArray: true},
				{Name: "points", Type: udtType, IsArray: true},
				{Name: "codes", Type: fixedStringType, IsArray: true},
			}},
			acceptEnum,
			acceptUDT,
			acceptCodes,
		},
	}
	if err := ctx.RegisterClassModuleWithIdentity("project.shared", holderModule); err != nil {
		t.Fatalf("register typed array holder: %v", err)
	}
	instanceValue, err := ctx.NewClassInstanceByIdentity("project.shared", "TypedArrayHolder")
	if err != nil {
		t.Fatalf("construct typed array holder: %v", err)
	}
	object, err := instanceValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)

	enumCell, err := instance.arrayFieldCell("colors")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(enumCell.declaredEnumType, "Color") || enumCell.declaredEnumIdentity == "" {
		t.Fatalf("Enum array declaration metadata = %q (%q)", enumCell.declaredEnumType, enumCell.declaredEnumIdentity)
	}
	if enumCell.arrayElementDefault.Kind() != runtime.LongKind {
		t.Fatalf("Enum array element default kind = %s, want Long", enumCell.arrayElementDefault.Kind())
	}
	if _, err := ctx.invokeProcedureDeclaration(acceptEnum, nil, []procedureArgument{{cell: enumCell, value: mustCurrentValue(t, enumCell)}}); err != nil {
		t.Fatalf("ByRef Enum array field should preserve its declaration identity: %v", err)
	}

	udtCell, err := instance.arrayFieldCell("points")
	if err != nil {
		t.Fatal(err)
	}
	actualUDT, err := udtCell.arrayElementDefault.UserDefinedTypeName()
	if err != nil || !strings.EqualFold(actualUDT, "Point") {
		t.Fatalf("UDT array element default type = %q, err=%v", actualUDT, err)
	}
	actualIdentity, err := udtCell.arrayElementDefault.UserDefinedTypeIdentity()
	expectedIdentity := ctx.userTypeIdentity("Point")
	if err != nil || expectedIdentity == "" || actualIdentity != expectedIdentity {
		t.Fatalf("UDT array element identity = %q, err=%v; want %q", actualIdentity, err, expectedIdentity)
	}
	if udtCell.declaredUDTType != "" {
		t.Fatalf("array cell must not use scalar UDT metadata, got %q", udtCell.declaredUDTType)
	}
	if _, err := ctx.invokeProcedureDeclaration(acceptUDT, nil, []procedureArgument{{cell: udtCell, value: mustCurrentValue(t, udtCell)}}); err != nil {
		t.Fatalf("ByRef UDT array field should preserve its declaration identity: %v", err)
	}

	codesCell, err := instance.arrayFieldCell("codes")
	if err != nil {
		t.Fatal(err)
	}
	if codesCell.arrayElementFixedStringLength != 3 {
		t.Fatalf("fixed String array element length = %d, want 3", codesCell.arrayElementFixedStringLength)
	}
	if _, err := ctx.invokeProcedureDeclaration(acceptCodes, nil, []procedureArgument{{cell: codesCell, value: mustCurrentValue(t, codesCell)}}); err != nil {
		t.Fatalf("ByRef fixed-length String array field should preserve its element length: %v", err)
	}

	// ReDim, Preserve, Erase and a subsequent ReDim must all reuse the
	// declaration's element default rather than degrading to Variant/Empty.
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	preservedBounds := []runtime.ArrayBound{{Lower: 0, Upper: 3}}
	enumArray, err := enumCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	enumArray, err = enumArray.ReDim(bounds, false)
	if err != nil {
		t.Fatalf("ReDim Enum class field: %v", err)
	}
	redimEnum, err := enumArray.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if name, identity, ok := redimEnum.EnumType(); !ok || !strings.EqualFold(name, "Color") || identity != enumCell.declaredEnumIdentity {
		t.Fatalf("ReDim Enum element metadata = %q (%q, %v)", name, identity, ok)
	}
	if err := enumCell.assignValue(enumArray, ast.LetAssignment); err != nil {
		t.Fatalf("assign ReDim Enum array: %v", err)
	}
	enumArray, err = enumCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	enumArray, err = enumArray.ReDim(preservedBounds, true)
	if err != nil {
		t.Fatalf("ReDim Preserve Enum class field: %v", err)
	}
	preservedEnum, err := enumArray.ArrayAt([]int64{3})
	if err != nil {
		t.Fatal(err)
	}
	if name, identity, ok := preservedEnum.EnumType(); !ok || !strings.EqualFold(name, "Color") || identity != enumCell.declaredEnumIdentity {
		t.Fatalf("Preserve Enum new element metadata = %q (%q, %v)", name, identity, ok)
	}
	erasedEnum, err := enumArray.EraseArray(false)
	if err != nil {
		t.Fatalf("Erase Enum class field: %v", err)
	}
	if erasedBounds, boundsErr := erasedEnum.ArrayBounds(); boundsErr != nil || len(erasedBounds) != 0 {
		t.Fatalf("Erase Enum bounds = %v, err=%v; want unallocated", erasedBounds, boundsErr)
	}
	erasedEnum, err = erasedEnum.ReDim(bounds, false)
	if err != nil {
		t.Fatalf("ReDim Enum class field after Erase: %v", err)
	}
	reallocatedEnum, err := erasedEnum.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if name, identity, ok := reallocatedEnum.EnumType(); !ok || !strings.EqualFold(name, "Color") || identity != enumCell.declaredEnumIdentity {
		t.Fatalf("reallocated Enum element metadata = %q (%q, %v)", name, identity, ok)
	}

	udtArray, err := udtCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	udtArray, err = udtArray.ReDim(bounds, false)
	if err != nil {
		t.Fatalf("ReDim UDT class field: %v", err)
	}
	assertUDTIdentity := func(stage string, array runtime.Variant, index int64) {
		t.Helper()
		value, valueErr := array.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatalf("%s: read UDT element: %v", stage, valueErr)
		}
		name, nameErr := value.UserDefinedTypeName()
		identity, identityErr := value.UserDefinedTypeIdentity()
		if nameErr != nil || identityErr != nil || !strings.EqualFold(name, "Point") || identity != expectedIdentity {
			t.Fatalf("%s: UDT element identity = %q (%q), errors=(%v,%v), want Point (%q)", stage, name, identity, nameErr, identityErr, expectedIdentity)
		}
	}
	assertUDTIdentity("ReDim", udtArray, 0)
	if err := udtCell.assignValue(udtArray, ast.LetAssignment); err != nil {
		t.Fatalf("assign ReDim UDT array: %v", err)
	}
	udtArray, err = udtCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	udtArray, err = udtArray.ReDim(preservedBounds, true)
	if err != nil {
		t.Fatalf("ReDim Preserve UDT class field: %v", err)
	}
	assertUDTIdentity("ReDim Preserve", udtArray, 3)
	udtArray, err = udtArray.EraseArray(false)
	if err != nil {
		t.Fatalf("Erase UDT class field: %v", err)
	}
	udtArray, err = udtArray.ReDim(bounds, false)
	if err != nil {
		t.Fatalf("ReDim UDT class field after Erase: %v", err)
	}
	assertUDTIdentity("ReDim after Erase", udtArray, 0)
}

func mustCurrentValue(t *testing.T, cell *variable) runtime.Variant {
	t.Helper()
	value, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	return value
}


func TestClassUDTPropertyAccessValidatesNestedDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	types := &ast.Module{
		Name: "NestedPropertyTypes",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: udtType("InnerRecord")},
			}},
		},
	}
	if err := ctx.RegisterModule(types); err != nil {
		t.Fatalf("register UDT declarations: %v", err)
	}
	holderClass := &ast.Module{
		Name: "NestedUDTPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "recordValue", Type: udtType("OuterRecord")},
			}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure,
				Name: "Snapshot", ReturnType: udtType("OuterRecord"),
				Body: parseStatementsForContext("Snapshot = recordValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure,
				Name: "Snapshot",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: udtType("OuterRecord"), Passing: ast.ByVal}},
				Body: parseStatementsForContext("recordValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderClass); err != nil {
		t.Fatalf("register UDT property holder: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New NestedUDTPropertyHolder"))
	if err != nil {
		t.Fatalf("construct property holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}

	foreignInner := runtime.UserDefinedValueWithIdentity(
		"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
		map[string]runtime.Variant{"Value": runtime.Long(17)},
	)
	foreignOuter := runtime.UserDefinedValueWithIdentity(
		"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
		map[string]runtime.Variant{"Inner": foreignInner},
	)
	if err := ctx.DeclareVariable("foreignRecord", foreignOuter); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Snapshot = foreignRecord")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("Property Let with foreign nested UDT = %v, want ErrUDTTypeMismatch", err)
	}

	object, err := holder.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	field, err := instance.fields.findVariable("recordValue")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an unsafe host mutation after declaration checks. The Property
	// Get return boundary must independently validate the complete UDT graph.
	field.value = foreignOuter
	_, err = ctx.Evaluate(parseExpressionForContext("holder.Snapshot"))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("Property Get with foreign nested UDT = %v, want ErrUDTTypeMismatch", err)
	}
	if err == nil || !strings.Contains(err.Error(), "Property Get Snapshot return value") {
		t.Fatalf("Property Get error context = %v, want Property Get-specific return context", err)
	}
}

func TestClassPropertyGetReturnsVariantUDTArrayAndPreservesNestedIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	innerType := &ast.TypeReference{Name: "InnerRecord"}
	outerType := &ast.TypeReference{Name: "OuterRecord"}
	standard := &ast.Module{
		Name: "PropertyGetVariantUDTArraySource",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: innerType},
			}},
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "records", Type: outerType, IsArray: true},
				{Name: "result", Type: &ast.TypeReference{Name: "Variant"}},
			}},
		},
	}
	if err := ctx.RegisterModule(standard); err != nil {
		t.Fatalf("register source module: %v", err)
	}
	classModule := &ast.Module{
		Name: "VariantUDTArrayProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mRecords", Type: &ast.TypeReference{Name: "Variant"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Items",
				ReturnType: &ast.TypeReference{Name: "Variant"},
				Body: parseStatementsForContext("Items = mRecords"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Items",
				Parameters: []*ast.Parameter{{
					Name: "newItems", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("mRecords = newItems"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New VariantUDTArrayProperty"))
	if err != nil {
		t.Fatalf("create property holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(standard.Name, parseStatementsForContext(
		"ReDim records(0 To 0)\n" +
			"records(0).Inner.Value = 41",
	)); err != nil {
		t.Fatalf("initialize source UDT array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"holder.Items = records\n" +
			"result = holder.Items\n" +
			"result(0).Inner.Value = 86",
	)); err != nil {
		t.Fatalf("assign/read Property Get Variant UDT array: %v", err)
	}
	result, err := ctx.modules[normalizeIdentifier(standard.Name)].variables.Get("result")
	if err != nil {
		t.Fatalf("read result variable: %v", err)
	}
	element, err := result.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read returned array element: %v", err)
	}
	inner, err := element.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	value, err := inner.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	got, err := value.Int64()
	if err != nil || got != 86 {
		t.Fatalf("Property Get returned nested value = %v, %v; want 86", value, err)
	}
}


func TestByValObjectArrayParameterEnforcesProjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "AcceptCustomers",
		Parameters: []*ast.Parameter{{
			Name: "customers", Type: &ast.TypeReference{Name: "Customer"},
			Passing: ast.ByVal, IsArray: true,
		}},
	}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "CustomerService", Kind: ast.ClassModule, Declarations: []ast.Declaration{procedure},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim ownCustomers() As Customer")); err != nil {
		t.Fatalf("declare local object array: %v", err)
	}
	ownCell, err := ctx.Variables.findVariable("ownCustomers")
	if err != nil { t.Fatal(err) }
	ownValue, err := ownCell.currentValue()
	if err != nil { t.Fatal(err) }

	foreignContext := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := foreignContext.RegisterClassModuleWithIdentity("project.billing", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	if err := foreignContext.Execute(parseStatementsForContext("Dim foreignCustomers() As Customer")); err != nil {
		t.Fatalf("declare foreign object array: %v", err)
	}
	foreignCell, err := foreignContext.Variables.findVariable("foreignCustomers")
	if err != nil { t.Fatal(err) }
	foreignValue, err := foreignCell.currentValue()
	if err != nil { t.Fatal(err) }

	if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{cell: foreignCell, value: foreignValue}}); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("ByVal object array from another project error = %v, want ErrObjectTypeMismatch", err)
	}
	if _, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{{cell: ownCell, value: ownValue}}); err != nil {
		t.Fatalf("ByVal object array from declaring project: %v", err)
	}
}

func TestFunctionObjectReturnRejectsSameNamedForeignProject(t *testing.T) {
    ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
    if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil { t.Fatal(err) }
    factory := &ast.Module{Name: "CustomerFactory", Declarations: []ast.Declaration{
        &ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "MakeCustomer", ReturnType: &ast.TypeReference{Name: "Customer"}, Body: parseStatementsForContext("Set MakeCustomer = foreignCustomer")},
    }}
    if err := ctx.RegisterModule(factory); err != nil { t.Fatal(err) }
    if err := ctx.DeclareVariable("foreignCustomer", runtime.ObjectValue(&arrayIdentityTestObject{name: "Customer", identity: "project.billing::customer"})); err != nil { t.Fatal(err) }
    if _, err := ctx.Evaluate(parseExpressionForContext("MakeCustomer()")); !errors.Is(err, ErrObjectTypeMismatch) {
        t.Fatalf("Function return error = %v, want ErrObjectTypeMismatch", err)
    }
}

func TestPropertyGetObjectReturnRejectsSameNamedForeignProject(t *testing.T) {
    ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
    if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil { t.Fatal(err) }
    getter := &ast.Module{Name: "CustomerFactory", Kind: ast.ClassModule, Declarations: []ast.Declaration{
        &ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Customer", ReturnType: &ast.TypeReference{Name: "Customer"}, Body: parseStatementsForContext("Set Customer = foreignCustomer")},
    }}
    if err := ctx.RegisterClassModuleWithIdentity("project.crm", getter); err != nil { t.Fatal(err) }
    if err := ctx.DeclareVariable("foreignCustomer", runtime.ObjectValue(&arrayIdentityTestObject{name: "Customer", identity: "project.billing::customer"})); err != nil { t.Fatal(err) }
    instance, err := ctx.Evaluate(parseExpressionForContext("New CustomerFactory"))
    if err != nil { t.Fatal(err) }
    if err := ctx.DeclareVariable("factory", instance); err != nil { t.Fatal(err) }
    if _, err := ctx.Evaluate(parseExpressionForContext("factory.Customer")); !errors.Is(err, ErrObjectTypeMismatch) {
        t.Fatalf("Property Get return error = %v, want ErrObjectTypeMismatch", err)
    }
}
func TestFunctionObjectReturnAcceptsMatchingIdentityAndNothing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	factory := &ast.Module{Name: "CustomerFactory", Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "MakeCustomer", ReturnType: &ast.TypeReference{Name: "Customer"}, Body: parseStatementsForContext("Set MakeCustomer = ownCustomer")},
		&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "NoCustomer", ReturnType: &ast.TypeReference{Name: "Customer"}},
	}}
	if err := ctx.RegisterModule(factory); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.NewClassInstanceByIdentity("project.crm", "Customer")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("ownCustomer", instance); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("MakeCustomer()"))
	if err != nil {
		t.Fatalf("same-project Function return: %v", err)
	}
	gotObject, err := got.Object()
	if err != nil {
		t.Fatalf("same-project Function result is not an object: %v", err)
	}
	wantObject, _ := instance.Object()
	if gotObject != wantObject {
		t.Fatal("Function returned a different object instance")
	}
	nothing, err := ctx.Evaluate(parseExpressionForContext("NoCustomer()"))
	if err != nil {
		t.Fatalf("Nothing Function return: %v", err)
	}
	if nothing.Kind() != runtime.NothingKind {
		t.Fatalf("Nothing Function result kind = %v, want Nothing", nothing.Kind())
	}
}

func TestPropertyGetObjectReturnAcceptsMatchingIdentityAndNothing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{Name: "Customer", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	getter := &ast.Module{Name: "CustomerFactory", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Customer", ReturnType: &ast.TypeReference{Name: "Customer"}, Body: parseStatementsForContext("Set Customer = ownCustomer")},
		&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "NoCustomer", ReturnType: &ast.TypeReference{Name: "Customer"}},
	}}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", getter); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.NewClassInstanceByIdentity("project.crm", "Customer")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("ownCustomer", instance); err != nil {
		t.Fatal(err)
	}
	factory, err := ctx.NewClassInstanceByIdentity("project.crm", "CustomerFactory")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("factory", factory); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("factory.Customer"))
	if err != nil {
		t.Fatalf("same-project Property Get return: %v", err)
	}
	gotObject, err := got.Object()
	if err != nil {
		t.Fatalf("same-project Property Get result is not an object: %v", err)
	}
	wantObject, _ := instance.Object()
	if gotObject != wantObject {
		t.Fatal("Property Get returned a different object instance")
	}
	nothing, err := ctx.Evaluate(parseExpressionForContext("factory.NoCustomer"))
	if err != nil {
		t.Fatalf("Nothing Property Get return: %v", err)
	}
	if nothing.Kind() != runtime.NothingKind {
		t.Fatalf("Nothing Property Get result kind = %v, want Nothing", nothing.Kind())
	}
}



type independentTestArgumentReference struct { value runtime.Variant }
func (r *independentTestArgumentReference) Read() (runtime.Variant, error) { return r.value.Clone(), nil }
func (r *independentTestArgumentReference) Write(value runtime.Variant) error { r.value = value.Clone(); return nil }

type identityTestArgumentReference struct {
	identity   string
	value      runtime.Variant
	reads      int
	writes     int
	failWrites map[int]bool
}

func (r *identityTestArgumentReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *identityTestArgumentReference) Write(value runtime.Variant) error {
	r.writes++
	if r.failWrites[r.writes] {
		return errors.New("injected host write failure")
	}
	r.value = value.Clone()
	return nil
}

func (r *identityTestArgumentReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func newHostByRefAliasTestInstance(t *testing.T) *classInstance {
	t.Helper()
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "AliasHost",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Mutate",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1: second = second + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "FailAfterMutate",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 5: second = second + 5: Err.Raise 5, \"AliasHost\", \"intentional failure\""),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateLongAndDouble",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Double"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1: second = second + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateLongAndVariant",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1: second = second + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateLongAndLongArray",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef, IsArray: true},
				},
				Body: parseStatementsForContext("first = first + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateObjectAndVariant",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("Set first = second"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateWithOptional",
				Parameters: []*ast.Parameter{
					{Name: "last", Type: longType, Passing: ast.ByRef},
					{Name: "middle", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByRef, Optional: true},
				},
				Body: parseStatementsForContext("last = last + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateWithDefaultOptional",
				Parameters: []*ast.Parameter{
					{Name: "last", Type: longType, Passing: ast.ByRef},
					{Name: "middle", Type: longType, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("5")},
				},
				Body: parseStatementsForContext("last = last + middle"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateWithParamArray",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "rest", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
				},
				Body: parseStatementsForContext("first = first + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateMixed",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("first = first + 1: second = second + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New AliasHost"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("New AliasHost returned %T, want *classInstance", object)
	}
	return instance
}

func TestHostByRefArgumentsWithSameIdentityShareStagedStorage(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	reference := &identityTestArgumentReference{identity: "caller-cell-1", value: runtime.Long(10)}
	result, updated, err := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "second", Value: runtime.Long(int32(-2)), Reference: reference},
		{Name: "first", Value: runtime.Long(int32(-1)), Reference: reference},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Kind() != runtime.EmptyKind {
		t.Fatalf("Sub result kind = %v, want Empty", result.Kind())
	}
	if got, _ := reference.value.Int64(); got != 12 {
		t.Fatalf("shared caller value = %d, want 12", got)
	}
	if reference.reads != 1 {
		t.Fatalf("shared reference reads = %d, want 1", reference.reads)
	}
	if reference.writes != 1 {
		t.Fatalf("shared reference writes = %d, want 1", reference.writes)
	}
	for i := range updated {
		if got, _ := updated[i].Value.Int64(); got != 12 {
			t.Fatalf("updated argument %d = %d, want shared value 12", i+1, got)
		}
	}
}

func TestHostByRefArgumentsWithoutIdentityRemainIndependent(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	first := &independentTestArgumentReference{value: runtime.Long(10)}
	second := &independentTestArgumentReference{value: runtime.Long(20)}
	_, _, err := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Long(int32(-1)), Reference: first},
		{Name: "second", Value: runtime.Long(int32(-2)), Reference: second},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first reference = %d, want 11", got)
	}
	if got, _ := second.value.Int64(); got != 21 {
		t.Fatalf("second reference = %d, want 21", got)
	}
}

func TestHostByRefAliasDoesNotCaptureByValParameter(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	reference := &identityTestArgumentReference{identity: "caller-cell-mixed", value: runtime.Long(10)}
	_, _, err := instance.InvokeMemberWithNamedArguments("MutateMixed", []HostCallArgument{
		{Name: "first", Value: runtime.Long(int32(-1)), Reference: reference},
		{Name: "second", Value: runtime.Long(10), Reference: reference},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("ByRef caller value = %d, want 11; ByVal parameter must not join the alias group", got)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("ByRef reference reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
}


func newHostByRefAliasPropertyInstance(t *testing.T) *classInstance {
	t.Helper()
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "AliasPropertyHost",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				ReturnType: longType,
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1: second = second + 1: Item = first + second"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("first = first + 1: second = second + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "ObjectItem",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "value", Type: &ast.TypeReference{Name: "Object"}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("first = first + 1: second = second + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New AliasPropertyHost"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("New AliasPropertyHost returned %T, want *classInstance", object)
	}
	return instance
}

func TestHostPropertyGetByRefIndexArgumentsPreserveAliasIdentity(t *testing.T) {
	instance := newHostByRefAliasPropertyInstance(t)
	reference := &identityTestArgumentReference{identity: "property-get-index", value: runtime.Long(10)}
	value, updated, err := instance.ReadMemberWithNamedArguments("Item", []runtime.NamedArgument{
		{Name: "second", Value: runtime.Long(int32(-2)), Reference: reference},
		{Name: "first", Value: runtime.Long(int32(-1)), Reference: reference},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 24 {
		t.Fatalf("Property Get result = %d, want 24", got)
	}
	if got, _ := reference.value.Int64(); got != 12 {
		t.Fatalf("Property Get shared index reference = %d, want 12", got)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Property Get reference reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	for i := range updated {
		if got, _ := updated[i].Value.Int64(); got != 12 {
			t.Fatalf("Property Get updated index %d = %d, want 12", i+1, got)
		}
	}
}

func TestHostPropertyLetByRefIndexArgumentsPreserveAliasIdentity(t *testing.T) {
	instance := newHostByRefAliasPropertyInstance(t)
	reference := &identityTestArgumentReference{identity: "property-let-index", value: runtime.Long(10)}
	updated, err := instance.AssignPropertyWithNamedArguments("Item", []HostCallArgument{
		{Name: "value", Value: runtime.Long(99)},
		{Name: "second", Value: runtime.Long(int32(-2)), Reference: reference},
		{Name: "first", Value: runtime.Long(int32(-1)), Reference: reference},
	}, ast.LetAssignment)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := reference.value.Int64(); got != 12 {
		t.Fatalf("Property Let shared index reference = %d, want 12", got)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Property Let reference reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	for i := range updated {
		if updated[i].Name == "first" || updated[i].Name == "second" {
			if got, _ := updated[i].Value.Int64(); got != 12 {
				t.Fatalf("Property Let updated %s = %d, want 12", updated[i].Name, got)
			}
		}
	}
}

func TestHostPropertySetByRefIndexArgumentsPreserveAliasIdentity(t *testing.T) {
	instance := newHostByRefAliasPropertyInstance(t)
	reference := &identityTestArgumentReference{identity: "property-set-index", value: runtime.Long(10)}
	updated, err := instance.AssignPropertyWithNamedArguments("ObjectItem", []HostCallArgument{
		{Name: "value", Value: runtime.ObjectValue(&struct{}{})},
		{Name: "second", Value: runtime.Long(int32(-2)), Reference: reference},
		{Name: "first", Value: runtime.Long(int32(-1)), Reference: reference},
	}, ast.SetAssignment)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := reference.value.Int64(); got != 12 {
		t.Fatalf("Property Set shared index reference = %d, want 12", got)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Property Set reference reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	for i := range updated {
		if updated[i].Name == "first" || updated[i].Name == "second" {
			if got, _ := updated[i].Value.Int64(); got != 12 {
				t.Fatalf("Property Set updated %s = %d, want 12", updated[i].Name, got)
			}
		}
	}
}


func TestHostByRefWriteFailureRollsBackEarlierReferences(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	first := &identityTestArgumentReference{identity: "rollback-first", value: runtime.Long(10)}
	second := &identityTestArgumentReference{identity: "rollback-second", value: runtime.Long(20), failWrites: map[int]bool{1: true}}
	_, _, err := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "injected host write failure") {
		t.Fatalf("write failure error = %v, want injected host write failure", err)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first reference after rollback = %d, want original 10", got)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("second reference after failed write = %d, want original 20", got)
	}
	if first.writes != 2 || second.writes != 2 {
		t.Fatalf("write attempts first/second = %d/%d, want 2/2 including rollback", first.writes, second.writes)
	}
}

func TestHostByRefWriteFailureReportsRollbackFailure(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	first := &identityTestArgumentReference{identity: "rollback-error-first", value: runtime.Long(10), failWrites: map[int]bool{2: true}}
	second := &identityTestArgumentReference{identity: "rollback-error-second", value: runtime.Long(20), failWrites: map[int]bool{1: true}}
	_, _, err := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "rollback argument 1") {
		t.Fatalf("write failure error = %v, want explicit rollback argument 1 failure", err)
	}
}

func TestHostByRefProcedureErrorDoesNotCommitReferences(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	first := &identityTestArgumentReference{identity: "procedure-error-first", value: runtime.Long(10)}
	second := &identityTestArgumentReference{identity: "procedure-error-second", value: runtime.Long(20)}
	_, _, err := instance.InvokeMemberWithNamedArguments("FailAfterMutate", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if err == nil {
		t.Fatal("expected procedure execution error")
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first reference after procedure error = %d, want 10", got)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("second reference after procedure error = %d, want 20", got)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatalf("writes after procedure error = %d/%d, want 0/0", first.writes, second.writes)
	}
}


func TestHostByRefAliasWithOmittedOptionalParameter(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	reference := &identityTestArgumentReference{identity: "optional-skipped", value: runtime.Long(30)}
	_, updated, err := instance.InvokeMemberWithNamedArguments("MutateWithOptional", []HostCallArgument{
		{Name: "last", Value: runtime.Long(int32(-1)), Reference: reference},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := reference.value.Int64(); got != 31 {
		t.Fatalf("ByRef value with omitted Optional = %d, want 31", got)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("ByRef reads/writes with omitted Optional = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if len(updated) != 1 || updated[0].Name != "last" {
		t.Fatalf("updated Optional call arguments = %#v, want original single named argument", updated)
	}
	if got, _ := updated[0].Value.Int64(); got != 31 {
		t.Fatalf("updated last = %d, want 31", got)
	}
}

func TestHostByRefAliasWithParamArrayExtras(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	reference := &identityTestArgumentReference{identity: "paramarray-first", value: runtime.Long(40)}
	_, updated, err := instance.InvokeMemberWithNamedArguments("MutateWithParamArray", []HostCallArgument{
		{Name: "", Value: runtime.Long(int32(-1)), Reference: reference},
		{Name: "", Value: runtime.String("extra-1")},
		{Name: "", Value: runtime.Long(7)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := reference.value.Int64(); got != 41 {
		t.Fatalf("ByRef value with ParamArray extras = %d, want 41", got)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("ByRef reads/writes with ParamArray extras = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if len(updated) != 3 {
		t.Fatalf("updated ParamArray call arguments = %d, want original 3 entries", len(updated))
	}
	if got, _ := updated[0].Value.Int64(); got != 41 {
		t.Fatalf("updated first = %d, want 41", got)
	}
}


func TestHostByRefAliasWithExplicitMissingOptionalDoesNotTouchReference(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	missingReference := &identityTestArgumentReference{identity: "explicit-missing-slot", value: runtime.Long(700)}
	lastReference := &identityTestArgumentReference{identity: "after-explicit-missing", value: runtime.Long(50)}
	_, updated, err := instance.InvokeMemberWithNamedArguments("MutateWithOptional", []HostCallArgument{
		{Name: "middle", Value: runtime.Missing(), Reference: missingReference},
		{Name: "last", Value: runtime.Long(int32(-1)), Reference: lastReference},
	})
	if err != nil {
		t.Fatal(err)
	}
	if missingReference.reads != 0 || missingReference.writes != 0 {
		t.Fatalf("explicit Missing reference reads/writes = %d/%d, want 0/0", missingReference.reads, missingReference.writes)
	}
	if got, _ := missingReference.value.Int64(); got != 700 {
		t.Fatalf("explicit Missing reference value = %d, want unchanged 700", got)
	}
	if lastReference.reads != 1 || lastReference.writes != 1 {
		t.Fatalf("following ByRef reads/writes = %d/%d, want 1/1", lastReference.reads, lastReference.writes)
	}
	if got, _ := lastReference.value.Int64(); got != 51 {
		t.Fatalf("following ByRef value = %d, want 51", got)
	}
	if len(updated) != 2 || updated[0].Value.Kind() != runtime.MissingKind {
		t.Fatalf("updated arguments = %#v, want explicit Missing preserved in first slot", updated)
	}
	if got, _ := updated[1].Value.Int64(); got != 51 {
		t.Fatalf("updated last = %d, want 51", got)
	}
}


func TestHostByRefAliasWithEmptyParamArray(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	reference := &identityTestArgumentReference{identity: "paramarray-empty-first", value: runtime.Long(60)}
	_, updated, err := instance.InvokeMemberWithNamedArguments("MutateWithParamArray", []HostCallArgument{
		{Value: runtime.Long(int32(-1)), Reference: reference},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := reference.value.Int64(); got != 61 {
		t.Fatalf("ByRef value with empty ParamArray = %d, want 61", got)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("ByRef reads/writes with empty ParamArray = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if len(updated) != 1 {
		t.Fatalf("updated arguments with empty ParamArray = %d, want 1", len(updated))
	}
}

func TestHostByRefAliasRejectsNamedParamArrayBeforeReadingReferences(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	reference := &identityTestArgumentReference{identity: "paramarray-named-first", value: runtime.Long(70)}
	_, _, err := instance.InvokeMemberWithNamedArguments("MutateWithParamArray", []HostCallArgument{
		{Value: runtime.Long(int32(-1)), Reference: reference},
		{Name: "rest", Value: runtime.Array([]runtime.Variant{runtime.Long(1)})},
	})
	if err == nil || !strings.Contains(err.Error(), "named arguments are not valid for ParamArray procedure") {
		t.Fatalf("named ParamArray error = %v, want named-argument rejection", err)
	}
	if reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("ByRef reads/writes after invalid named ParamArray = %d/%d, want 0/0", reference.reads, reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 70 {
		t.Fatalf("ByRef value after invalid named ParamArray = %d, want unchanged 70", got)
	}
}


func TestHostOptionalDefaultForByRefParameterIsLocalAndDoesNotRequireHostReference(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	reference := &identityTestArgumentReference{identity: "default-optional-last", value: runtime.Long(80)}
	_, updated, err := instance.InvokeMemberWithNamedArguments("MutateWithDefaultOptional", []HostCallArgument{
		{Name: "last", Value: runtime.Long(int32(-1)), Reference: reference},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := reference.value.Int64(); got != 85 {
		t.Fatalf("ByRef value after applying Optional default = %d, want 85", got)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("ByRef reads/writes with Optional default = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if len(updated) != 1 || updated[0].Name != "last" {
		t.Fatalf("updated arguments = %#v, want only supplied last argument", updated)
	}
	if got, _ := updated[0].Value.Int64(); got != 85 {
		t.Fatalf("updated last = %d, want 85", got)
	}
}


func TestHostByRefAliasRejectsIncompatibleDeclaredTypesBeforeReading(t *testing.T) {
	cases := []struct {
		name      string
		procedure string
	}{
		{name: "Long and Double", procedure: "MutateLongAndDouble"},
		{name: "Long and Variant", procedure: "MutateLongAndVariant"},
		{name: "Long scalar and Long array", procedure: "MutateLongAndLongArray"},
		{name: "Object and Variant", procedure: "MutateObjectAndVariant"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance := newHostByRefAliasTestInstance(t)
			reference := &identityTestArgumentReference{identity: "incompatible-type-alias", value: runtime.Long(90)}
			_, _, err := instance.InvokeMemberWithNamedArguments(tc.procedure, []HostCallArgument{
				{Name: "first", Value: runtime.Long(int32(-1)), Reference: reference},
				{Name: "second", Value: runtime.Long(int32(-2)), Reference: reference},
			})
			if err == nil || !strings.Contains(err.Error(), "incompatible declarations") {
				t.Fatalf("aliased ByRef type error = %v, want incompatible declaration error", err)
			}
			if reference.reads != 0 || reference.writes != 0 {
				t.Fatalf("reference reads/writes after incompatible alias = %d/%d, want 0/0", reference.reads, reference.writes)
			}
			if got, _ := reference.value.Int64(); got != 90 {
				t.Fatalf("reference value after rejected call = %d, want unchanged 90", got)
			}
		})
	}
}


func TestHostByRefParameterTypeKeyUsesResolvedDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	typesModule := &ast.Module{
		Name: "AliasIdentityTypes",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Status", Members: []*ast.EnumMember{{Name: "Ready"}}},
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
		},
	}
	if err := ctx.RegisterModule(typesModule); err != nil {
		t.Fatalf("register declaration types: %v", err)
	}
	for _, typeName := range []string{"Status", "Record"} {
		first := &ast.Parameter{Type: &ast.TypeReference{Name: typeName}, Passing: ast.ByRef}
		second := &ast.Parameter{Type: &ast.TypeReference{Name: typeName}, Passing: ast.ByRef}
		firstKey := hostByRefParameterTypeKey(ctx, first)
		secondKey := hostByRefParameterTypeKey(ctx, second)
		if firstKey != secondKey {
			t.Fatalf("%s declaration keys differ for separately parsed references: %q != %q", typeName, firstKey, secondKey)
		}
		if strings.Contains(firstKey, "unresolved-") {
			t.Fatalf("%s declaration identity was not resolved: %q", typeName, firstKey)
		}
	}
}

func TestHostByRefParameterTypeKeyDoesNotAssumeUnknownCustomTypeIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.Parameter{Type: &ast.TypeReference{Name: "ExternalRecord"}, Passing: ast.ByRef}
	second := &ast.Parameter{Type: &ast.TypeReference{Name: "ExternalRecord"}, Passing: ast.ByRef}
	firstKey := hostByRefParameterTypeKey(ctx, first)
	secondKey := hostByRefParameterTypeKey(ctx, second)
	if firstKey == secondKey {
		t.Fatalf("unresolved custom type names were treated as identical: %q", firstKey)
	}
	if !strings.Contains(firstKey, "unresolved-custom-node:") {
		t.Fatalf("unresolved custom type key = %q, want fail-closed node identity", firstKey)
	}
}


func TestHostByRefParameterTypeKeySeparatesSameNamedTypesAcrossProjects(t *testing.T) {
	makeContext := func(projectID string) *EvaluationContext {
		t.Helper()
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(projectID); err != nil {
			t.Fatalf("set project identity %q: %v", projectID, err)
		}
		module := &ast.Module{
			Name: "SharedTypes",
			Declarations: []ast.Declaration{
				&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Status", Members: []*ast.EnumMember{{Name: "Ready"}}},
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register types for project %q: %v", projectID, err)
		}
		return ctx
	}
	projectA := makeContext("project.alpha")
	projectB := makeContext("project.beta")
	for _, typeName := range []string{"Status", "Record"} {
		parameter := func() *ast.Parameter {
			return &ast.Parameter{Type: &ast.TypeReference{Name: typeName}, Passing: ast.ByRef}
		}
		keyA := hostByRefParameterTypeKey(projectA, parameter())
		keyB := hostByRefParameterTypeKey(projectB, parameter())
		if keyA == keyB {
			t.Fatalf("same-named %s declarations in distinct projects share a ByRef key: %q", typeName, keyA)
		}
		if strings.Contains(keyA, "unresolved-") || strings.Contains(keyB, "unresolved-") {
			t.Fatalf("%s declaration identity unexpectedly unresolved: A=%q B=%q", typeName, keyA, keyB)
		}
	}
}


func TestHostByRefParameterTypeKeyForClassUsesOwningModuleScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	callerModule := &moduleRuntime{module: &ast.Module{Name: "Caller"}, projectIdentity: "caller.project"}
	ctx.currentModule = callerModule
	makeClass := func(projectID string) *classDefinition {
		return &classDefinition{
			projectIdentity: projectID,
			module: &ast.Module{
				Name: "Widget",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.EnumDeclaration{Access: ast.PrivateAccess, Name: "Mode", Members: []*ast.EnumMember{{Name: "Ready"}}},
					&ast.UserTypeDeclaration{Name: "Payload", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
				},
			},
		}
	}
	classA := makeClass("project.alpha")
	classB := makeClass("project.beta")
	for _, typeName := range []string{"Mode", "Payload"} {
		parameter := func() *ast.Parameter {
			return &ast.Parameter{Type: &ast.TypeReference{Name: typeName}, Passing: ast.ByRef}
		}
		keyA := hostByRefParameterTypeKeyForClass(ctx, classA, parameter())
		keyB := hostByRefParameterTypeKeyForClass(ctx, classB, parameter())
		if keyA == keyB {
			t.Fatalf("class-owned %s declarations from different projects share a key: %q", typeName, keyA)
		}
		if strings.Contains(keyA, "unresolved-") || strings.Contains(keyB, "unresolved-") {
			t.Fatalf("class-owned %s declaration did not resolve: A=%q B=%q", typeName, keyA, keyB)
		}
	}
	if ctx.currentModule != callerModule {
		t.Fatal("class declaration scope leaked into caller evaluation context")
	}
}

// A Host alias must not be accepted merely because two class-private VBA
// declarations have the same runtime value. The owning class module supplies
// the lexical scope used to resolve both declaration identities.
func TestClassHostByRefAliasPreflightSeparatesPrivateEnumAndUDT(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "ScopedAliasTypes",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{
				Access: ast.PrivateAccess,
				Name:   "Mode",
				Members: []*ast.EnumMember{{Name: "Ready", Value: parseExpressionForContext("1")}},
			},
			&ast.UserTypeDeclaration{
				Name: "Payload",
				Fields: []*ast.VariableDeclarator{{
					Name: "Value",
					Type: &ast.TypeReference{Name: "Long"},
				}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "Accept",
				Parameters: []*ast.Parameter{
					{Name: "mode", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef},
					{Name: "payload", Type: &ast.TypeReference{Name: "Payload"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ScopedAliasTypes"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class instance type = %T", object)
	}

	callerModule := &moduleRuntime{
		module:          &ast.Module{Name: "Caller"},
		projectIdentity: "caller.project",
	}
	ctx.currentModule = callerModule
	reference := &identityTestArgumentReference{
		identity: "same-host-location",
		value:    runtime.Empty(),
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("Accept", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("expected incompatible class-private Enum/UDT aliases to be rejected")
	}
	if reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("host reference reads/writes = %d/%d, want 0/0 before alias rejection", reference.reads, reference.writes)
	}
	if ctx.currentModule != callerModule {
		t.Fatal("class ByRef preflight leaked its declaration scope into the caller")
	}
}

func TestClassHostByRefAliasAcceptsSamePrivateUDTDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "SharedPrivateUDT",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Payload",
				Fields: []*ast.VariableDeclarator{{
					Name: "Value",
					Type: &ast.TypeReference{Name: "Long"},
				}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "Mutate",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Payload"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Payload"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first.Value = first.Value + 1: second.Value = second.Value + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New SharedPrivateUDT"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class instance type = %T", object)
	}

	reference := &identityTestArgumentReference{
		identity: "same-private-udt-cell",
		value: runtime.UserDefinedValueWithIdentity(
			"Payload", "sharedprivateudt.payload",
			map[string]runtime.Variant{"Value": runtime.Long(10)},
		),
	}
	_, updated, err := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: reference},
		{Name: "second", Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("same private UDT aliases should be accepted: %v", err)
	}
	field, err := reference.value.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := field.Int64(); got != 12 {
		t.Fatalf("shared private UDT field = %v, want 12", field)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reference reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if len(updated) != 2 {
		t.Fatalf("updated arguments = %d, want 2", len(updated))
	}
	for i := range updated {
		updatedField, fieldErr := updated[i].Value.Field("Value")
		if fieldErr != nil {
			t.Fatalf("updated argument %d field: %v", i+1, fieldErr)
		}
		if got, _ := updatedField.Int64(); got != 12 {
			t.Fatalf("updated argument %d field = %v, want 12", i+1, updatedField)
		}
	}
}

func TestClassHostByRefAliasAcceptsSamePrivateEnumDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "SharedPrivateEnum",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{
				Access: ast.PrivateAccess,
				Name:   "Mode",
				Members: []*ast.EnumMember{
					{Name: "Ready", Value: parseExpressionForContext("1")},
				},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "AcceptAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New SharedPrivateEnum"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class instance type = %T", object)
	}
	enumValue, err := runtime.Long(1).WithEnumType("Mode", "sharedprivateenum.mode")
	if err != nil {
		t.Fatalf("tag Enum value: %v", err)
	}
	reference := &identityTestArgumentReference{
		identity: "same-private-enum-cell",
		value:    enumValue,
	}
	_, updated, err := instance.InvokeMemberWithNamedArguments("AcceptAliases", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: reference},
		{Name: "second", Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("same private Enum aliases should be accepted: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reference reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if len(updated) != 2 {
		t.Fatalf("updated arguments = %d, want 2", len(updated))
	}
	for i := range updated {
		name, identity, ok := updated[i].Value.EnumType()
		if !ok || !strings.EqualFold(name, "Mode") || identity != "sharedprivateenum.mode" {
			t.Fatalf("updated argument %d Enum metadata = %q (%q, %v)", i+1, name, identity, ok)
		}
	}
}

func TestHostByRefAliasedLocationWriteFailureRestoresSingleOriginalSnapshot(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	reference := &identityTestArgumentReference{
		identity:   "aliased-write-failure",
		value:      runtime.Long(10),
		failWrites: map[int]bool{1: true},
	}
	_, _, err := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: reference},
		{Name: "second", Value: runtime.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "injected host write failure") {
		t.Fatalf("aliased write error = %v, want injected Host write failure", err)
	}
	if got, _ := reference.value.Int64(); got != 10 {
		t.Fatalf("aliased Host value after failed commit = %d, want original 10", got)
	}
	if reference.reads != 1 {
		t.Fatalf("aliased Host reads = %d, want one shared snapshot", reference.reads)
	}
	if reference.writes != 2 {
		t.Fatalf("aliased Host writes = %d, want failed commit plus one rollback", reference.writes)
	}
}

func TestClassPropertyGetAndLetRestoreCallerErrorHandlerFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "AccessorErrorFrames",
			Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType,
				Body: parseStatementsForContext(
					"On Error Resume Next\n" +
						"Err.Raise 731, \"getter\", \"handled getter fault\"\n" +
						"Value = mValue + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"On Error GoTo SetterFailed\n" +
						"Err.Raise 732, \"setter\", \"handled setter fault\"\n" +
						"mValue = newValue\n" +
						"Exit Property\n" +
						"SetterFailed:\n" +
						"Resume Next"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New AccessorErrorFrames"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error GoTo CallerFailed\n" +
			"item.Value = 40\n" +
			"observed = item.Value\n" +
			"GoTo Done\n" +
			"CallerFailed:\n" +
			"observed = -1\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("property accessors should handle their own errors: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("observed"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 41 {
		t.Fatalf("observed property value = %v, want 41", value)
	}
	if ctx.resumeState.errorLabel != "CallerFailed" || ctx.resumeState.resumeNext || ctx.resumeState.handlerActive {
		t.Fatalf("caller handler frame was not restored: ErrorLabel=%q ResumeNext=%t HandlerActive=%t",
			ctx.resumeState.errorLabel, ctx.resumeState.resumeNext, ctx.resumeState.handlerActive)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("accessor execution leaked frames: callDepth=%d executeDepth=%d callStack=%#v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}

func TestClassPropertySetRestoresCallerHandlerAndObjectReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "PropertySetErrorFrame",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mObject", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Child",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = mObject"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"On Error GoTo SetterFailed\n" +
						"Err.Raise 733, \"setter\", \"handled Property Set fault\"\n" +
						"Set mObject = newValue\n" +
						"Exit Property\n" +
						"SetterFailed:\n" +
						"Resume Next"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	child := runtime.ObjectValue(&testHostObject{})
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertySetErrorFrame"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo CallerFailed\n" +
			"Set holder.Child = child\n" +
			"GoTo Done\n" +
			"CallerFailed:\n" +
			"Err.Raise 734\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Property Set should handle its own error: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("read assigned object: %v", err)
	}
	object, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := object.(*testHostObject); !ok {
		t.Fatalf("Property Set stored object type %T, want *testHostObject", object)
	}
	if ctx.resumeState.errorLabel != "CallerFailed" || ctx.resumeState.resumeNext || ctx.resumeState.handlerActive {
		t.Fatalf("caller handler frame was not restored: ErrorLabel=%q ResumeNext=%t HandlerActive=%t",
			ctx.resumeState.errorLabel, ctx.resumeState.resumeNext, ctx.resumeState.handlerActive)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("Property Set leaked frames: callDepth=%d executeDepth=%d callStack=%#v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


func TestClassInstanceStaticLocalsAreIsolatedPerInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "InstanceStaticCounter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.FunctionProcedure,
				Name: "NextValue",
				ReturnType: longType,
				Body: parseStatementsForContext("Static counter As Long\ncounter = counter + 1\nNextValue = counter"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.FunctionProcedure,
				Name: "RecursiveValue",
				Parameters: []*ast.Parameter{{Name: "n", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body: parseStatementsForContext("Static counter As Long\ncounter = counter + 1\nIf n = 0 Then\n RecursiveValue = counter\nElse\n RecursiveValue = RecursiveValue(n - 1) + counter * 10\nEnd If"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("New InstanceStaticCounter"))
	if err != nil { t.Fatalf("create first instance: %v", err) }
	second, err := ctx.Evaluate(parseExpressionForContext("New InstanceStaticCounter"))
	if err != nil { t.Fatalf("create second instance: %v", err) }
	if err := ctx.DeclareVariable("first", first); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("second", second); err != nil { t.Fatal(err) }

	for _, call := range []struct {
		expression string
		want       int64
	}{
		{"first.NextValue()", 1},
		{"first.NextValue()", 2},
		{"second.NextValue()", 1},
		// A Static local is shared by every invocation of its procedure, so
		// the recursion leaves counter == 3 and each unwinding frame reads
		// that final value: 3, then 3+30, then 33+30.
		{"first.RecursiveValue(2)", 63},
		// The second instance owns an independent counter: 2, then 2+20.
		{"second.RecursiveValue(1)", 22},
		{"first.NextValue()", 3},
		{"second.NextValue()", 2},
	} {
		got, callErr := ctx.Evaluate(parseExpressionForContext(call.expression))
		if callErr != nil { t.Fatalf("%s: %v", call.expression, callErr) }
		if number, convErr := got.Int64(); convErr != nil || number != call.want {
			t.Fatalf("%s = %v, %v; want %d", call.expression, got, convErr, call.want)
		}
	}

	firstObject, err := first.Object()
	if err != nil { t.Fatal(err) }
	secondObject, err := second.Object()
	if err != nil { t.Fatal(err) }
	firstInstance := firstObject.(*classInstance)
	secondInstance := secondObject.(*classInstance)
	if firstInstance.staticLocals[normalizeIdentifier("NextValue")] == nil ||
		secondInstance.staticLocals[normalizeIdentifier("NextValue")] == nil {
		t.Fatal("instance method Static environments were not allocated")
	}
	if firstInstance.staticLocals[normalizeIdentifier("NextValue")] == secondInstance.staticLocals[normalizeIdentifier("NextValue")] {
		t.Fatal("different class instances unexpectedly share a Static-local environment")
	}
	if ctx.callDepth != 0 || len(ctx.callStack) != 0 || ctx.projectExecution.depth() != 0 {
		t.Fatalf("class method calls leaked execution frames: depth=%d stack=%d projectDepth=%d",
			ctx.callDepth, len(ctx.callStack), ctx.projectExecution.depth())
	}
}


func TestClassDisposalRetriesOwnedChildAfterTerminateFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	childModule := &ast.Module{
		Name: "FailingTerminateChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("Err.Raise 777, \"FailingTerminateChild\", \"expected teardown failure\""),
			},
		},
	}
	parentModule := &ast.Module{Name: "OwningParent", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(childModule); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(parentModule); err != nil { t.Fatal(err) }

	childValue, err := ctx.Evaluate(parseExpressionForContext("New FailingTerminateChild"))
	if err != nil { t.Fatal(err) }
	childObject, err := childValue.Object()
	if err != nil { t.Fatal(err) }
	child, ok := childObject.(*classInstance)
	if !ok { t.Fatalf("child object type = %T, want *classInstance", childObject) }

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New OwningParent"))
	if err != nil { t.Fatal(err) }
	parentObject, err := parentValue.Object()
	if err != nil { t.Fatal(err) }
	parent, ok := parentObject.(*classInstance)
	if !ok { t.Fatalf("parent object type = %T, want *classInstance", parentObject) }
	// The parent's field owns the child's only retained reference. This drives
	// child disposal from Environment.Close rather than explicit ReleaseObject.
	if err := parent.fields.Declare("child", runtime.ObjectValue(child), false); err != nil {
		t.Fatalf("declare owned child field: %v", err)
	}

	if err := ctx.ReleaseObject(parentValue); err == nil {
		t.Fatal("first parent release should report the child's Class_Terminate failure")
	}
	if parent.disposed {
		t.Fatal("parent was marked disposed while its owned child release remained retryable")
	}
	if !child.terminationDone {
		t.Fatal("child Class_Terminate was not marked as one-shot")
	}
	if !child.disposed {
		t.Fatal("child cleanup did not complete despite its Class_Terminate error")
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("retry parent release after child cleanup: %v", err)
	}
	if !parent.disposed {
		t.Fatal("parent was not marked disposed after the owned child lease retry")
	}
	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("repeated parent release: %v", err)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


type classDisposalProbe struct {
	closeCalls int
	failures   int
}

type classDisposalProbeLease struct {
	probe *classDisposalProbe
}

func (probe *classDisposalProbe) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &classDisposalProbeLease{probe: probe}, nil
}

func (lease *classDisposalProbeLease) Close() error {
	lease.probe.closeCalls++
	if lease.probe.failures > 0 {
		lease.probe.failures--
		return errors.New("injected object reference release failure")
	}
	return nil
}


func TestParentDisposalRetriesNestedChildEnvironmentCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedCleanupChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(""),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{Name: "NestedCleanupParent", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}

	childValue, err := ctx.Evaluate(parseExpressionForContext("New NestedCleanupChild"))
	if err != nil {
		t.Fatalf("construct child: %v", err)
	}
	childObject, err := childValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	child := childObject.(*classInstance)

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New NestedCleanupParent"))
	if err != nil {
		t.Fatalf("construct parent: %v", err)
	}
	parentObject, err := parentValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	parent := parentObject.(*classInstance)

	probe := &classDisposalProbe{failures: 1}
	if err := child.fields.Declare("transientOwner", runtime.ObjectValue(probe), false); err != nil {
		t.Fatalf("declare child cleanup probe: %v", err)
	}
	if err := parent.fields.Declare("child", runtime.ObjectValue(child), false); err != nil {
		t.Fatalf("parent takes ownership of child: %v", err)
	}

	firstErr := ctx.ReleaseObject(parentValue)
	if firstErr == nil {
		t.Fatal("first parent release should surface the child's transient field cleanup failure")
	}
	if probe.closeCalls != 1 {
		t.Fatalf("child field release calls after first parent disposal = %d, want 1", probe.closeCalls)
	}
	if child.disposed {
		t.Fatal("child was marked disposed while its nested field cleanup remained pending")
	}
	if !child.terminationDone {
		t.Fatal("child Class_Terminate was not recorded as one-shot before resource cleanup retry")
	}
	if parent.disposed {
		t.Fatal("parent was marked disposed while the child reference lease remained retryable")
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("retry parent disposal after child cleanup failure: %v", err)
	}
	if probe.closeCalls != 2 {
		t.Fatalf("child field release calls after retry = %d, want 2", probe.closeCalls)
	}
	if !child.disposed || !parent.disposed {
		t.Fatalf("nested disposal incomplete: child=%t parent=%t", child.disposed, parent.disposed)
	}
	if !child.terminationDone {
		t.Fatal("child termination state was lost during resource cleanup retry")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestClassDisposalContinuesAfterFieldCleanupFailureAndRetriesStaticLocals(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "MultiEnvironmentCleanup", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New MultiEnvironmentCleanup"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("object type = %T, want *classInstance", object) }

	fieldProbe := &classDisposalProbe{failures: 1}
	staticProbe := &classDisposalProbe{failures: 1}
	if err := instance.fields.Declare("fieldOwner", runtime.ObjectValue(fieldProbe), false); err != nil {
		t.Fatalf("declare owned field probe: %v", err)
	}
	staticEnvironment := NewEnvironment()
	if err := staticEnvironment.Declare("staticOwner", runtime.ObjectValue(staticProbe), false); err != nil {
		t.Fatalf("declare owned Static probe: %v", err)
	}
	instance.staticLocals["cleanup-probe"] = staticEnvironment

	if err := ctx.ReleaseObject(value); err == nil {
		t.Fatal("first disposal should report both injected release failures")
	}
	if fieldProbe.closeCalls != 1 || staticProbe.closeCalls != 1 {
		t.Fatalf("first cleanup calls: field=%d static=%d; both environments must be attempted",
			fieldProbe.closeCalls, staticProbe.closeCalls)
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while field and Static cleanup remained retryable")
	}
	if instance.fields == nil || instance.staticLocals["cleanup-probe"] == nil {
		t.Fatal("failed environments were detached instead of retained for retry")
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("retry disposal after transient cleanup failures: %v", err)
	}
	if fieldProbe.closeCalls != 2 || staticProbe.closeCalls != 2 {
		t.Fatalf("retry cleanup calls: field=%d static=%d; want 2 each",
			fieldProbe.closeCalls, staticProbe.closeCalls)
	}
	if !instance.disposed || instance.fields != nil || instance.staticLocals != nil {
		t.Fatal("instance did not finish cleanup after successful retries")
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("repeated release: %v", err)
	}
	if fieldProbe.closeCalls != 2 || staticProbe.closeCalls != 2 {
		t.Fatal("completed object references were released more than once")
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


func TestMutuallyOwnedClassInstancesCanDisposeWithoutRecursiveReentry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"CycleNodeA", "CycleNodeB"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatal(err)
		}
	}
	valueA, err := ctx.Evaluate(parseExpressionForContext("New CycleNodeA"))
	if err != nil { t.Fatal(err) }
	valueB, err := ctx.Evaluate(parseExpressionForContext("New CycleNodeB"))
	if err != nil { t.Fatal(err) }
	objectA, err := valueA.Object()
	if err != nil { t.Fatal(err) }
	objectB, err := valueB.Object()
	if err != nil { t.Fatal(err) }
	instanceA := objectA.(*classInstance)
	instanceB := objectB.(*classInstance)

	// Each instance owns a reference to the other. Releasing A must let B's
	// teardown release its back-reference without recursively disposing A.
	if err := instanceA.fields.Declare("other", runtime.ObjectValue(instanceB), false); err != nil {
		t.Fatalf("declare A -> B ownership: %v", err)
	}
	if err := instanceB.fields.Declare("other", runtime.ObjectValue(instanceA), false); err != nil {
		t.Fatalf("declare B -> A ownership: %v", err)
	}
	if instanceA.references != 1 || instanceB.references != 1 {
		t.Fatalf("cycle reference counts before disposal: A=%d B=%d; want 1 each",
			instanceA.references, instanceB.references)
	}

	if err := ctx.ReleaseObject(valueA); err != nil {
		t.Fatalf("release cyclic A/B graph: %v", err)
	}
	if !instanceA.disposed || !instanceB.disposed {
		t.Fatalf("cycle disposal incomplete: A.disposed=%t B.disposed=%t",
			instanceA.disposed, instanceB.disposed)
	}
	if instanceA.references != 0 || instanceB.references != 0 {
		t.Fatalf("cycle reference counts after disposal: A=%d B=%d; want 0",
			instanceA.references, instanceB.references)
	}
	if err := ctx.ReleaseObject(valueB); err != nil {
		t.Fatalf("repeated release of B after cycle teardown: %v", err)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


func TestClassInstanceRejectsRetainAndReleaseDuringDisposal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "DisposalGuardProbe", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New DisposalGuardProbe"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)

	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()

	if _, err := instance.RetainObjectReference(); err == nil {
		t.Fatal("RetainObjectReference succeeded while disposal was active")
	}
	if err := ctx.ReleaseObject(value); !errors.Is(err, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("ReleaseObject during disposal = %v; want ErrClassInstanceDisposalInProgress", err)
	}

	instance.referenceMu.Lock()
	instance.disposing = false
	instance.referenceMu.Unlock()
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release after disposal guard clears: %v", err)
	}
	if !instance.disposed {
		t.Fatal("instance was not disposed after retry")
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


func TestClassInstanceTerminationStateIsReadUnderLifecycleLock(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "TerminationStateProbe", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New TerminationStateProbe"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)

	const iterations = 2000
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < iterations; i++ {
			instance.referenceMu.Lock()
			instance.terminating = i%2 == 0
			instance.referenceMu.Unlock()
		}
	}()
	for i := 0; i < iterations; i++ {
		if err := instance.ensureAlive(); err != nil {
			t.Fatalf("ensureAlive during termination-state transitions: %v", err)
		}
	}
	<-done
	instance.referenceMu.Lock()
	instance.terminating = false
	instance.referenceMu.Unlock()
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release probe: %v", err)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


type blockingClassDisposalProbe struct {
	entered chan struct{}
	resume  chan struct{}
	calls   int
}

type blockingClassDisposalProbeLease struct {
	probe *blockingClassDisposalProbe
}

func (probe *blockingClassDisposalProbe) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &blockingClassDisposalProbeLease{probe: probe}, nil
}

func (lease *blockingClassDisposalProbeLease) Close() error {
	lease.probe.calls++
	close(lease.probe.entered)
	<-lease.probe.resume
	return nil
}

func TestConcurrentReferenceLeaseCloseDoesNotEnterDisposalTwice(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "ConcurrentLeaseCloseProbe", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ConcurrentLeaseCloseProbe"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	probe := &blockingClassDisposalProbe{entered: make(chan struct{}), resume: make(chan struct{})}
	if err := instance.fields.Declare("blockingOwner", runtime.ObjectValue(probe), false); err != nil {
		t.Fatal(err)
	}
	lease, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatal(err)
	}

	firstResult := make(chan error, 1)
	go func() { firstResult <- lease.Close() }()
	select {
	case <-probe.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("first lease close did not enter resource cleanup")
	}

	if err := lease.Close(); !errors.Is(err, ErrClassInstanceReleaseInProgress) {
		t.Fatalf("concurrent lease close = %v, want ErrClassInstanceReleaseInProgress", err)
	}
	if probe.calls != 1 {
		t.Fatalf("resource cleanup entered %d times while first close was blocked, want 1", probe.calls)
	}

	close(probe.resume)
	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatalf("first lease close: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("first lease close did not finish after resource cleanup resumed")
	}
	if probe.calls != 1 {
		t.Fatalf("resource cleanup called %d times after both close attempts, want 1", probe.calls)
	}
	if !instance.disposed {
		t.Fatal("instance was not disposed after the first lease close completed")
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent close after completion: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


func TestParentDisposalRetriesThreeLevelGrandchildCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"ThreeLevelGrandchild", "ThreeLevelChild", "ThreeLevelParent"} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("")},
			},
		}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}

	newInstance := func(name string) (*classInstance, runtime.Variant) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext("New " + name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("get %s object: %v", name, err)
		}
		instance, ok := object.(*classInstance)
		if !ok {
			t.Fatalf("%s object type = %T, want *classInstance", name, object)
		}
		return instance, value
	}

	grandchild, _ := newInstance("ThreeLevelGrandchild")
	child, _ := newInstance("ThreeLevelChild")
	parent, parentValue := newInstance("ThreeLevelParent")

	probe := &classDisposalProbe{failures: 1}
	if err := grandchild.fields.Declare("transientOwner", runtime.ObjectValue(probe), false); err != nil {
		t.Fatalf("declare grandchild cleanup probe: %v", err)
	}
	if err := child.fields.Declare("grandchild", runtime.ObjectValue(grandchild), false); err != nil {
		t.Fatalf("child takes ownership of grandchild: %v", err)
	}
	if err := parent.fields.Declare("child", runtime.ObjectValue(child), false); err != nil {
		t.Fatalf("parent takes ownership of child: %v", err)
	}

	firstErr := ctx.ReleaseObject(parentValue)
	if firstErr == nil {
		t.Fatal("first parent release should report grandchild cleanup failure")
	}
	if probe.closeCalls != 1 {
		t.Fatalf("grandchild cleanup calls after first release = %d, want 1", probe.closeCalls)
	}
	if grandchild.disposed || child.disposed || parent.disposed {
		t.Fatalf("ancestor chain marked disposed despite grandchild cleanup failure: grandchild=%t child=%t parent=%t",
			grandchild.disposed, child.disposed, parent.disposed)
	}
	if !grandchild.terminationDone || !child.terminationDone || !parent.terminationDone {
		t.Fatalf("one-shot termination state not preserved: grandchild=%t child=%t parent=%t",
			grandchild.terminationDone, child.terminationDone, parent.terminationDone)
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("retry parent disposal after grandchild cleanup failure: %v", err)
	}
	if probe.closeCalls != 2 {
		t.Fatalf("grandchild cleanup calls after retry = %d, want 2", probe.closeCalls)
	}
	if !grandchild.disposed || !child.disposed || !parent.disposed {
		t.Fatalf("three-level disposal incomplete: grandchild=%t child=%t parent=%t",
			grandchild.disposed, child.disposed, parent.disposed)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestParentDisposalRetriesFailedSiblingChildrenWithoutRepeatingSuccessfulSibling(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"SiblingCleanupChild", "SiblingCleanupParent"} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("")},
			},
		}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	newInstance := func(name string) (*classInstance, runtime.Variant) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext("New " + name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("get %s object: %v", name, err)
		}
		instance, ok := object.(*classInstance)
		if !ok {
			t.Fatalf("%s object type = %T, want *classInstance", name, object)
		}
		return instance, value
	}

	childA, _ := newInstance("SiblingCleanupChild")
	childB, _ := newInstance("SiblingCleanupChild")
	childC, _ := newInstance("SiblingCleanupChild")
	parent, parentValue := newInstance("SiblingCleanupParent")

	probeA := &classDisposalProbe{failures: 1}
	probeB := &classDisposalProbe{failures: 1}
	probeC := &classDisposalProbe{}
	for _, entry := range []struct {
		instance *classInstance
		name     string
		probe    *classDisposalProbe
	}{
		{childA, "childA", probeA},
		{childB, "childB", probeB},
		{childC, "childC", probeC},
	} {
		if err := entry.instance.fields.Declare("cleanupProbe", runtime.ObjectValue(entry.probe), false); err != nil {
			t.Fatalf("declare %s cleanup probe: %v", entry.name, err)
		}
		if err := parent.fields.Declare(entry.name, runtime.ObjectValue(entry.instance), false); err != nil {
			t.Fatalf("parent takes ownership of %s: %v", entry.name, err)
		}
	}

	firstErr := ctx.ReleaseObject(parentValue)
	if firstErr == nil {
		t.Fatal("first parent release should report both failing sibling cleanups")
	}
	if probeA.closeCalls != 1 || probeB.closeCalls != 1 || probeC.closeCalls != 1 {
		t.Fatalf("first cleanup calls: A=%d B=%d C=%d; all siblings must be attempted",
			probeA.closeCalls, probeB.closeCalls, probeC.closeCalls)
	}
	if childA.disposed || childB.disposed || !childC.disposed || parent.disposed {
		t.Fatalf("unexpected first-pass disposal states: A=%t B=%t C=%t parent=%t",
			childA.disposed, childB.disposed, childC.disposed, parent.disposed)
	}
	if !childA.terminationDone || !childB.terminationDone || !childC.terminationDone || !parent.terminationDone {
		t.Fatal("one-shot Class_Terminate state was not preserved across sibling cleanup")
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("retry parent disposal after sibling cleanup failures: %v", err)
	}
	if probeA.closeCalls != 2 || probeB.closeCalls != 2 || probeC.closeCalls != 1 {
		t.Fatalf("cleanup calls after retry: A=%d B=%d C=%d; failed siblings retry once, successful sibling stays closed",
			probeA.closeCalls, probeB.closeCalls, probeC.closeCalls)
	}
	if !childA.disposed || !childB.disposed || !childC.disposed || !parent.disposed {
		t.Fatalf("sibling disposal incomplete: A=%t B=%t C=%t parent=%t",
			childA.disposed, childB.disposed, childC.disposed, parent.disposed)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestOptionalClassArgumentBindingRejectsDisposalAdmission(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "OptionalBindingDisposalAdmission",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New OptionalBindingDisposalAdmission"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object = %T, want *classInstance", object)
	}

	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()

	_, bindErr := bindOptionalClassProcedureArgument(ctx, instance, nil)

	instance.referenceMu.Lock()
	instance.disposing = false
	instance.referenceMu.Unlock()
	if !errors.Is(bindErr, ErrObjectDisposed) {
		t.Fatalf("optional argument binding during disposal = %v, want ErrObjectDisposed", bindErr)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


func TestEnvironmentLocalCellDoesNotResolveLexicalParent(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Declare("inherited", runtime.Long(7), false); err != nil {
		t.Fatal(err)
	}
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child environment: %v", err)
	}
	if _, err := child.localCell("inherited"); !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("localCell resolved parent variable: %v, want ErrUnknownVariable", err)
	}
	if _, err := parent.localCell("inherited"); err != nil {
		t.Fatalf("localCell did not resolve local declaration: %v", err)
	}
	if err := child.Close(); err != nil {
		t.Fatalf("close child environment: %v", err)
	}
	if _, err := child.localCell("inherited"); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("localCell on closed environment = %v, want ErrEnvironmentClosed", err)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent environment: %v", err)
	}
}


func TestPropertySetterBindingRejectsDisposalAdmission(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PropertySetterDisposalAdmission",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New PropertySetterDisposalAdmission"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object = %T, want *classInstance", object)
	}

	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()

	_, setterErr := instance.invokePropertySetter(nil, nil, runtime.Empty())

	instance.referenceMu.Lock()
	instance.disposing = false
	instance.referenceMu.Unlock()
	if !errors.Is(setterErr, ErrObjectDisposed) {
		t.Fatalf("property setter binding during disposal = %v, want ErrObjectDisposed", setterErr)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


func TestClassMemberBindingRejectsDisposalAdmission(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ClassMemberBindingDisposalAdmission",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ClassMemberBindingDisposalAdmission"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object = %T, want *classInstance", object)
	}

	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()

	if _, err := instance.invokeCall("Missing", nil, nil); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("invokeCall during disposal = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.invoke(nil, nil); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("host positional invoke during disposal = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.ReadMember("Missing"); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("ReadMember during disposal = %v, want ErrObjectDisposed", err)
	}
	if _, _, err := instance.ReadMemberWithNamedArguments("Missing", nil); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("ReadMemberWithNamedArguments during disposal = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.InvokeMember("Missing", nil); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("InvokeMember during disposal = %v, want ErrObjectDisposed", err)
	}
	if err := instance.LetMember("Missing", runtime.Empty()); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("LetMember during disposal = %v, want ErrObjectDisposed", err)
	}
	if err := instance.SetMember("Missing", runtime.Empty()); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("SetMember during disposal = %v, want ErrObjectDisposed", err)
	}
	if err := instance.LetMemberWithNamedArguments("Missing", nil, runtime.Empty()); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("LetMemberWithNamedArguments during disposal = %v, want ErrObjectDisposed", err)
	}
	if err := instance.SetMemberWithNamedArguments("Missing", nil, runtime.Empty()); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("SetMemberWithNamedArguments during disposal = %v, want ErrObjectDisposed", err)
	}
	if _, _, err := instance.InvokeMemberWithNamedArguments("Missing", nil); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("InvokeMemberWithNamedArguments during disposal = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.AssignPropertyWithNamedArguments("Missing", nil, ast.LetAssignment); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("AssignPropertyWithNamedArguments during disposal = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.DefaultMemberName(); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("DefaultMemberName during disposal = %v, want ErrObjectDisposed", err)
	}
	if _, _, err := instance.InvokeDefaultMemberWithNamedArguments(nil); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("InvokeDefaultMemberWithNamedArguments during disposal = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.AssignDefaultPropertyWithNamedArguments(nil, ast.LetAssignment); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("AssignDefaultPropertyWithNamedArguments during disposal = %v, want ErrObjectDisposed", err)
	}
	if _, _, err := instance.InvokeMemberWithWriteBack("Missing", nil); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("InvokeMemberWithWriteBack during disposal = %v, want ErrObjectDisposed", err)
	}
	if err := instance.assignPropertyWithArguments("Missing", nil, runtime.Empty(), nil, ast.LetAssignment, nil); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("assignPropertyWithArguments during disposal = %v, want ErrObjectDisposed", err)
	}

	instance.referenceMu.Lock()
	instance.disposing = false
	instance.referenceMu.Unlock()
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


func TestNamedHostMemberAdmissionFailurePreservesArgumentSnapshots(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NamedHostAdmissionSnapshotProbe",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New NamedHostAdmissionSnapshotProbe"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object = %T, want *classInstance", object)
	}

	supplied := []HostCallArgument{
		{Name: "first", Value: runtime.String("original-first")},
		{Name: "second", Value: runtime.Long(42)},
	}
	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()

	_, invoked, invokeErr := instance.InvokeMemberWithNamedArguments("Missing", supplied)
	if !errors.Is(invokeErr, ErrObjectDisposed) {
		t.Fatalf("named invocation during disposal = %v, want ErrObjectDisposed", invokeErr)
	}
	if len(invoked) != len(supplied) {
		t.Fatalf("named invocation returned %d arguments, want %d", len(invoked), len(supplied))
	}
	firstInvocationText, firstInvocationTextErr := invoked[0].Value.Text()
	if invoked[0].Name != supplied[0].Name || firstInvocationTextErr != nil || firstInvocationText != "original-first" {
		t.Fatalf("first invocation snapshot = %#v, text error = %v; want original first argument", invoked[0], firstInvocationTextErr)
	}
	if invoked[1].Name != supplied[1].Name {
		t.Fatalf("second invocation name = %q, want %q", invoked[1].Name, supplied[1].Name)
	}
	if number, numberErr := invoked[1].Value.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("second invocation value = %v, %v; want 42", number, numberErr)
	}

	assigned, assignErr := instance.AssignPropertyWithNamedArguments("Missing", supplied, ast.LetAssignment)
	if !errors.Is(assignErr, ErrObjectDisposed) {
		t.Fatalf("named property assignment during disposal = %v, want ErrObjectDisposed", assignErr)
	}
	if len(assigned) != len(supplied) {
		t.Fatalf("property assignment returned %d arguments, want %d", len(assigned), len(supplied))
	}
	firstAssignmentText, firstAssignmentTextErr := assigned[0].Value.Text()
	if assigned[0].Name != supplied[0].Name || firstAssignmentTextErr != nil || firstAssignmentText != "original-first" {
		t.Fatalf("first assignment snapshot = %#v, text error = %v; want original first argument", assigned[0], firstAssignmentTextErr)
	}
	if assigned[1].Name != supplied[1].Name {
		t.Fatalf("second assignment name = %q, want %q", assigned[1].Name, supplied[1].Name)
	}
	if number, numberErr := assigned[1].Value.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("second assignment value = %v, %v; want 42", number, numberErr)
	}

	instance.referenceMu.Lock()
	instance.disposing = false
	instance.referenceMu.Unlock()
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


func TestReleaseObjectDefersDisposalUntilActiveInvocationLeaves(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ActiveInvocationReleaseProbe",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ActiveInvocationReleaseProbe"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object = %T, want *classInstance", object)
	}

	// Model a public member operation that has passed lifecycle admission and
	// is still executing while the Host requests explicit release.
	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("admit active invocation: %v", err)
	}
	releaseStarted := make(chan struct{})
	releaseDone := make(chan error, 1)
	go func() {
		close(releaseStarted)
		releaseDone <- ctx.ReleaseObject(value)
	}()
	<-releaseStarted

	select {
	case releaseErr := <-releaseDone:
		if !errors.Is(releaseErr, ErrClassInstanceInvocationsInProgress) {
			t.Fatalf("ReleaseObject with active invocation = %v, want ErrClassInstanceInvocationsInProgress", releaseErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ReleaseObject did not reject disposal while invocation was active")
	}

	instance.referenceMu.Lock()
	active := instance.activeInvocations
	disposed := instance.disposed
	fields := instance.fields
	instance.referenceMu.Unlock()
	if active != 1 || disposed || fields == nil {
		t.Fatalf("state after rejected release: active=%d disposed=%t fields-nil=%t; want active=1, live fields",
			active, disposed, fields == nil)
	}

	instance.endInvocation()
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("ReleaseObject after invocation exits: %v", err)
	}
	instance.referenceMu.Lock()
	disposed = instance.disposed
	active = instance.activeInvocations
	instance.referenceMu.Unlock()
	if !disposed || active != 0 {
		t.Fatalf("state after successful release: disposed=%t active=%d; want disposed=true active=0", disposed, active)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


type blockingHostArgumentReference struct {
	entered     chan struct{}
	resume      chan struct{}
	writeEntered chan struct{}
	writeResume  chan struct{}
	value       runtime.Variant
	reads       int
	writes      int
}

func (r *blockingHostArgumentReference) Read() (runtime.Variant, error) {
	r.reads++
	// The write-back variant of this helper deliberately omits the read gate.
	if r.entered != nil && r.reads == 1 {
		close(r.entered)
		<-r.resume
	}
	return r.value.Clone(), nil
}

func (r *blockingHostArgumentReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writeEntered != nil && r.writes == 1 {
		close(r.writeEntered)
		<-r.writeResume
	}
	r.value = value.Clone()
	return nil
}

func (r *blockingHostArgumentReference) ArgumentReferenceIdentity() string {
	return "blocking-property-get-index"
}

func TestPropertyGetByRefBindingKeepsInstanceAliveDuringConcurrentRelease(t *testing.T) {
	instance := newHostByRefAliasPropertyInstance(t)
	reference := &blockingHostArgumentReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(10),
	}

	type readResult struct {
		value runtime.Variant
		err   error
	}
	readDone := make(chan readResult, 1)
	go func() {
		value, _, err := instance.ReadMemberWithNamedArguments("Item", []runtime.NamedArgument{
			{Name: "first", Value: runtime.Long(int32(-1)), Reference: reference},
			{Name: "second", Value: runtime.Long(int32(-2)), Reference: reference},
		})
		readDone <- readResult{value: value, err: err}
	}()

	select {
	case <-reference.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("Property Get did not enter the blocking ByRef argument read")
	}

	releaseDone := make(chan error, 1)
	go func() {
		releaseDone <- instance.context.ReleaseObject(runtime.ObjectValue(instance))
	}()
	select {
	case err := <-releaseDone:
		if !errors.Is(err, ErrClassInstanceInvocationsInProgress) {
			t.Fatalf("ReleaseObject during Property Get argument binding = %v, want ErrClassInstanceInvocationsInProgress", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ReleaseObject did not reject disposal during Property Get argument binding")
	}

	instance.referenceMu.Lock()
	active := instance.activeInvocations
	disposed := instance.disposed
	fields := instance.fields
	instance.referenceMu.Unlock()
	if active == 0 || disposed || fields == nil {
		t.Fatalf("instance state during blocked Property Get: active=%d disposed=%t fields-nil=%t; want active>0 and live fields",
			active, disposed, fields == nil)
	}

	close(reference.resume)
	select {
	case result := <-readDone:
		if result.err != nil {
			t.Fatalf("Property Get after releasing ByRef read: %v", result.err)
		}
		if got, err := result.value.Int64(); err != nil || got != 24 {
			t.Fatalf("Property Get result = %d, %v; want 24", got, err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Property Get did not finish after ByRef read resumed")
	}

	instance.referenceMu.Lock()
	active = instance.activeInvocations
	instance.referenceMu.Unlock()
	if active != 0 {
		t.Fatalf("active invocation count after Property Get = %d, want 0", active)
	}
	if err := instance.context.ReleaseObject(runtime.ObjectValue(instance)); err != nil {
		t.Fatalf("ReleaseObject after Property Get exits: %v", err)
	}
	if !instance.disposed {
		t.Fatal("instance was not disposed after the Property Get completed")
	}
	if err := instance.context.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


func TestPropertySetterByRefBindingKeepsInstanceAliveDuringConcurrentRelease(t *testing.T) {
	tests := []struct {
		name   string
		member string
		kind   ast.AssignmentKind
		value  runtime.Variant
	}{
		{name: "Property Let", member: "Item", kind: ast.LetAssignment, value: runtime.Long(99)},
		{name: "Property Set", member: "ObjectItem", kind: ast.SetAssignment, value: runtime.ObjectValue(&struct{}{})},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			instance := newHostByRefAliasPropertyInstance(t)
			reference := &blockingHostArgumentReference{
				entered: make(chan struct{}),
				resume:  make(chan struct{}),
				value:   runtime.Long(10),
			}
			assignDone := make(chan error, 1)
			go func() {
				_, err := instance.AssignPropertyWithNamedArguments(test.member, []HostCallArgument{
					{Name: "value", Value: test.value},
					{Name: "first", Value: runtime.Long(int32(-1)), Reference: reference},
					{Name: "second", Value: runtime.Long(int32(-2)), Reference: reference},
				}, test.kind)
				assignDone <- err
			}()

			select {
			case <-reference.entered:
			case <-time.After(3 * time.Second):
				t.Fatalf("%s did not enter the blocking ByRef argument read", test.name)
			}

			releaseDone := make(chan error, 1)
			go func() {
				releaseDone <- instance.context.ReleaseObject(runtime.ObjectValue(instance))
			}()
			select {
			case err := <-releaseDone:
				if !errors.Is(err, ErrClassInstanceInvocationsInProgress) {
					t.Fatalf("ReleaseObject during %s binding = %v, want ErrClassInstanceInvocationsInProgress", test.name, err)
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("ReleaseObject did not reject disposal during %s binding", test.name)
			}

			instance.referenceMu.Lock()
			active := instance.activeInvocations
			disposed := instance.disposed
			fields := instance.fields
			instance.referenceMu.Unlock()
			if active == 0 || disposed || fields == nil {
				t.Fatalf("instance state during %s: active=%d disposed=%t fields-nil=%t; want active>0 and live fields",
					test.name, active, disposed, fields == nil)
			}

			close(reference.resume)
			select {
			case err := <-assignDone:
				if err != nil {
					t.Fatalf("%s after releasing ByRef read: %v", test.name, err)
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("%s did not finish after ByRef read resumed", test.name)
			}

			instance.referenceMu.Lock()
			active = instance.activeInvocations
			instance.referenceMu.Unlock()
			if active != 0 {
				t.Fatalf("active invocation count after %s = %d, want 0", test.name, active)
			}
			if err := instance.context.ReleaseObject(runtime.ObjectValue(instance)); err != nil {
				t.Fatalf("ReleaseObject after %s exits: %v", test.name, err)
			}
			if !instance.disposed {
				t.Fatalf("instance was not disposed after %s completed", test.name)
			}
			if err := instance.context.Close(); err != nil {
				t.Fatalf("close evaluation context after %s: %v", test.name, err)
			}
		})
	}
}


func TestPropertyByRefWritebackKeepsInstanceAliveDuringConcurrentRelease(t *testing.T) {
	tests := []struct {
		name string
		run  func(*classInstance, *blockingHostArgumentReference) error
	}{
		{
			name: "Property Get",
			run: func(instance *classInstance, reference *blockingHostArgumentReference) error {
				_, _, err := instance.ReadMemberWithNamedArguments("Item", []runtime.NamedArgument{
					{Name: "first", Value: runtime.Long(int32(-1)), Reference: reference},
					{Name: "second", Value: runtime.Long(int32(-2)), Reference: reference},
				})
				return err
			},
		},
		{
			name: "Property Let",
			run: func(instance *classInstance, reference *blockingHostArgumentReference) error {
				_, err := instance.AssignPropertyWithNamedArguments("Item", []HostCallArgument{
					{Name: "value", Value: runtime.Long(99)},
					{Name: "first", Value: runtime.Long(int32(-1)), Reference: reference},
					{Name: "second", Value: runtime.Long(int32(-2)), Reference: reference},
				}, ast.LetAssignment)
				return err
			},
		},
		{
			name: "Property Set",
			run: func(instance *classInstance, reference *blockingHostArgumentReference) error {
				_, err := instance.AssignPropertyWithNamedArguments("ObjectItem", []HostCallArgument{
					{Name: "value", Value: runtime.ObjectValue(&struct{}{})},
					{Name: "first", Value: runtime.Long(int32(-1)), Reference: reference},
					{Name: "second", Value: runtime.Long(int32(-2)), Reference: reference},
				}, ast.SetAssignment)
				return err
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			instance := newHostByRefAliasPropertyInstance(t)
			reference := &blockingHostArgumentReference{
				writeEntered: make(chan struct{}),
				writeResume:  make(chan struct{}),
				value:        runtime.Long(10),
			}
			operationDone := make(chan error, 1)
			go func() {
				operationDone <- test.run(instance, reference)
			}()

			select {
			case <-reference.writeEntered:
			case <-time.After(3 * time.Second):
				t.Fatalf("%s did not reach ByRef write-back", test.name)
			}

			releaseDone := make(chan error, 1)
			go func() {
				releaseDone <- instance.context.ReleaseObject(runtime.ObjectValue(instance))
			}()
			select {
			case err := <-releaseDone:
				if !errors.Is(err, ErrClassInstanceInvocationsInProgress) {
					t.Fatalf("ReleaseObject during %s write-back = %v, want ErrClassInstanceInvocationsInProgress", test.name, err)
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("ReleaseObject did not reject disposal during %s write-back", test.name)
			}

			instance.referenceMu.Lock()
			active := instance.activeInvocations
			disposed := instance.disposed
			fields := instance.fields
			instance.referenceMu.Unlock()
			if active == 0 || disposed || fields == nil {
				t.Fatalf("instance state during %s write-back: active=%d disposed=%t fields-nil=%t; want active>0 and live fields",
					test.name, active, disposed, fields == nil)
			}

			close(reference.writeResume)
			select {
			case err := <-operationDone:
				if err != nil {
					t.Fatalf("%s after ByRef write-back resumes: %v", test.name, err)
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("%s did not finish after ByRef write-back resumed", test.name)
			}
			if reference.writes != 1 {
				t.Fatalf("%s ByRef write count = %d, want 1", test.name, reference.writes)
			}

			instance.referenceMu.Lock()
			active = instance.activeInvocations
			instance.referenceMu.Unlock()
			if active != 0 {
				t.Fatalf("active invocation count after %s = %d, want 0", test.name, active)
			}
			if err := instance.context.ReleaseObject(runtime.ObjectValue(instance)); err != nil {
				t.Fatalf("ReleaseObject after %s write-back: %v", test.name, err)
			}
			if !instance.disposed {
				t.Fatalf("instance was not disposed after %s completed", test.name)
			}
			if err := instance.context.Close(); err != nil {
				t.Fatalf("close evaluation context after %s: %v", test.name, err)
			}
		})
	}
}


type panicWriteHostArgumentReference struct {
	value runtime.Variant
}

func (r *panicWriteHostArgumentReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (*panicWriteHostArgumentReference) Write(runtime.Variant) error {
	panic("injected Host ByRef write panic")
}

func (*panicWriteHostArgumentReference) ArgumentReferenceIdentity() string {
	return "panic-write-reference"
}

func TestHostByRefWritePanicReleasesClassInvocationLease(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	reference := &panicWriteHostArgumentReference{value: runtime.Long(10)}

	var recovered any
	func() {
		defer func() {
			recovered = recover()
		}()
		_, _, _ = instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
			{Name: "first", Value: runtime.Long(10), Reference: reference},
			{Name: "second", Value: runtime.Long(10), Reference: reference},
		})
	}()
	if recovered == nil {
		t.Fatal("Host ByRef write panic was not propagated")
	}
	if recovered != "injected Host ByRef write panic" {
		t.Fatalf("recovered panic = %v, want injected Host ByRef write panic", recovered)
	}

	instance.referenceMu.Lock()
	active := instance.activeInvocations
	disposed := instance.disposed
	instance.referenceMu.Unlock()
	if active != 0 {
		t.Fatalf("active invocation count after Host ByRef write panic = %d, want 0", active)
	}
	if disposed {
		t.Fatal("instance was disposed before explicit release")
	}
	if err := instance.context.ReleaseObject(runtime.ObjectValue(instance)); err != nil {
		t.Fatalf("ReleaseObject after Host ByRef write panic: %v", err)
	}
	if !instance.disposed {
		t.Fatal("instance was not disposed after the invocation lease was released")
	}
	if err := instance.context.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


func TestClassTerminateErrorIsOneShotAndCleanupRemainsIdempotent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "TerminateErrorOnce",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("Err.Raise 5, \"TerminateErrorOnce\", \"intentional termination failure\""),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New TerminateErrorOnce"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object = %T, want *classInstance", object)
	}

	firstErr := ctx.ReleaseObject(value)
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("first ReleaseObject error = %v, want ErrClassTerminateFailed", firstErr)
	}
	if !instance.terminationDone {
		t.Fatal("Class_Terminate failure was not recorded as a one-shot invocation")
	}
	if !instance.disposed {
		t.Fatal("instance resources were not cleaned after Class_Terminate returned an error")
	}
	if instance.fields != nil {
		t.Fatal("instance fields remain attached after successful cleanup")
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("second ReleaseObject repeated the one-shot termination error: %v", err)
	}
	if !instance.disposed || !instance.terminationDone {
		t.Fatalf("instance lifecycle state changed after repeated release: disposed=%t terminationDone=%t",
			instance.disposed, instance.terminationDone)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}

func TestHostClassInvocationRetainsLeaseCleanupWhenLaterAcquirePanics(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context

	acquirePanic := errors.New("class Host lease acquisition panicked")
	events := []string{}
	first := &retryableHostLeaseReference{
		identity: "a-class-first",
		value: runtime.Long(10),
		events: &events,
	}
	second := &leaseAwareHostReference{
		identity: "z-class-second",
		value: runtime.Long(20),
		events: &events,
		acquirePanic: acquirePanic,
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
			{Name: "first", Value: runtime.Empty(), Reference: first},
			{Name: "second", Value: runtime.Empty(), Reference: second},
		})
	}()

	panicErr, ok := recovered.(*HostArgumentLeaseAcquirePanicError)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want *HostArgumentLeaseAcquirePanicError", recovered, recovered)
	}
	if panicErr.Key != "identity:z-class-second" || !errors.Is(panicErr, acquirePanic) {
		t.Fatalf("panic key/cause = %q / %v, want identity:z-class-second and original panic", panicErr.Key, recovered)
	}
	if !errors.Is(panicErr.CleanupError, errTransientHostLeaseRelease) || panicErr.Cleanup == nil {
		t.Fatalf("panic cleanup = %v, retry=%v; want transient release failure and retained retry", panicErr.CleanupError, panicErr.Cleanup != nil)
	}
	if first.held != 1 || first.releaseAttempts != 1 {
		t.Fatalf("after class acquisition panic: held=%d release attempts=%d, want 1 and 1", first.held, first.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending context lease cleanups = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}
	wantEvents := []string{
		"acquire:a-class-first",
		"acquire:z-class-second",
		"release:a-class-first",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("class Host lease events before Context.Close = %#v, want %#v", events, wantEvents)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("class procedure ran after lease acquisition aborted: first Host value = %d, want 10", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry: %v", err)
	}
	if first.held != 0 || first.releaseAttempts != 2 {
		t.Fatalf("after Context.Close: held=%d release attempts=%d, want 0 and 2", first.held, first.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending context lease cleanups after retry = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
	wantEvents = append(wantEvents, "release:a-class-first")
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("class Host lease events after Context.Close = %#v, want %#v", events, wantEvents)
	}
}


func TestHostClassInvocationSurfacesLeaseReleaseFailure(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context
	events := []string{}
	first := &retryableHostLeaseReference{
		identity: "a-class-release",
		value: runtime.Long(10),
		events: &events,
	}
	second := &leaseAwareHostReference{
		identity: "z-class-release",
		value: runtime.Long(20),
		events: &events,
	}
	_, _, err := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: first},
		{Name: "second", Value: runtime.Empty(), Reference: second},
	})
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &releaseErr) || !errors.Is(err, errTransientHostLeaseRelease) {
		t.Fatalf("class invocation error = %v, want HostArgumentLeaseReleaseError wrapping transient release failure", err)
	}
	if !releaseErr.WritesCommitted {
		t.Fatal("lease release error did not report committed Host writes")
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first Host value = %d, want committed value 11", got)
	}
	if first.held != 1 || first.releaseAttempts != 1 {
		t.Fatalf("after failed release: held=%d attempts=%d, want 1 and 1", first.held, first.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending cleanup count = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry: %v", err)
	}
	if first.held != 0 || first.releaseAttempts != 2 {
		t.Fatalf("after retry: held=%d attempts=%d, want 0 and 2", first.held, first.releaseAttempts)
	}
}


type panicOnReadRetryableClassLeaseReference struct {
	identity string
	value runtime.Variant
	panicValue any
	held int
	releaseAttempts int
}

func (r *panicOnReadRetryableClassLeaseReference) Read() (runtime.Variant, error) {
	panic(r.panicValue)
}

func (r *panicOnReadRetryableClassLeaseReference) Write(value runtime.Variant) error {
	if r.held != 1 {
		return errors.New("class Host write occurred without its invocation lease")
	}
	r.value = value.Clone()
	return nil
}

func (r *panicOnReadRetryableClassLeaseReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *panicOnReadRetryableClassLeaseReference) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.releaseAttempts++
		if r.releaseAttempts == 1 {
			return errTransientHostLeaseRelease
		}
		r.held--
		return nil
	}, nil
}

func TestHostClassInvocationPreservesPanicWhenLeaseReleaseAlsoFails(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context
	panicValue := errors.New("injected class Host read panic")
	first := &panicOnReadRetryableClassLeaseReference{
		identity: "a-class-panic-read",
		value: runtime.Long(10),
		panicValue: panicValue,
	}
	events := []string{}
	second := &leaseAwareHostReference{
		identity: "z-class-panic-read",
		value: runtime.Long(20),
		events: &events,
	}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
			{Name: "first", Value: runtime.Empty(), Reference: first},
			{Name: "second", Value: runtime.Empty(), Reference: second},
		})
	}()
	panicErr, ok := recovered.(*HostArgumentInvocationPanicError)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want *HostArgumentInvocationPanicError", recovered, recovered)
	}
	if !errors.Is(panicErr, panicValue) {
		t.Fatalf("panic error chain = %v, want original panic payload", panicErr)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(panicErr, &releaseErr) || !errors.Is(panicErr, errTransientHostLeaseRelease) {
		t.Fatalf("panic cleanup chain = %v, want HostArgumentLeaseReleaseError wrapping transient release failure", panicErr)
	}
	if releaseErr.WritesCommitted {
		t.Fatal("read panic before invocation/write-back reported committed Host writes")
	}
	if first.held != 1 || first.releaseAttempts != 1 {
		t.Fatalf("after panic: held=%d release attempts=%d, want 1 and 1", first.held, first.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending cleanup count = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry: %v", err)
	}
	if first.held != 0 || first.releaseAttempts != 2 {
		t.Fatalf("after retry: held=%d release attempts=%d, want 0 and 2", first.held, first.releaseAttempts)
	}
}


func TestHostClassInvocationJoinsVBAErrorWithLeaseReleaseFailure(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context
	events := []string{}
	first := &retryableHostLeaseReference{
		identity: "a-class-vba-error",
		value: runtime.Long(10),
		events: &events,
	}
	second := &leaseAwareHostReference{
		identity: "z-class-vba-error",
		value: runtime.Long(20),
		events: &events,
	}
	_, _, err := instance.InvokeMemberWithNamedArguments("FailAfterMutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: first},
		{Name: "second", Value: runtime.Empty(), Reference: second},
	})
	if err == nil || !strings.Contains(err.Error(), "intentional failure") {
		t.Fatalf("class invocation error = %v, want original VBA Err.Raise failure", err)
	}
	if !errors.Is(err, errTransientHostLeaseRelease) {
		t.Fatalf("class invocation error chain = %v, want transient Lease release failure too", err)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &releaseErr) {
		t.Fatalf("class invocation error type = %T, want HostArgumentLeaseReleaseError in joined chain", err)
	}
	if releaseErr.WritesCommitted {
		t.Fatal("failed VBA invocation reported Host writes as committed")
	}
	if first.held != 1 || first.releaseAttempts != 1 {
		t.Fatalf("after VBA error: held=%d release attempts=%d, want 1 and 1", first.held, first.releaseAttempts)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry: %v", err)
	}
	if first.held != 0 || first.releaseAttempts != 2 {
		t.Fatalf("after retry: held=%d release attempts=%d, want 0 and 2", first.held, first.releaseAttempts)
	}
}


type panicOnceReleaseClassLeaseReference struct {
	identity string
	value runtime.Variant
	panicValue any
	held int
	releaseAttempts int
}

func (r *panicOnceReleaseClassLeaseReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}
func (r *panicOnceReleaseClassLeaseReference) Write(value runtime.Variant) error {
	if r.held != 1 {
		return errors.New("class Host write occurred without its invocation lease")
	}
	r.value = value.Clone()
	return nil
}
func (r *panicOnceReleaseClassLeaseReference) ArgumentReferenceIdentity() string {
	return r.identity
}
func (r *panicOnceReleaseClassLeaseReference) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.releaseAttempts++
		if r.releaseAttempts == 1 {
			panic(r.panicValue)
		}
		r.held--
		return nil
	}, nil
}

func TestHostClassInvocationRetainsPanicFromLeaseReleaseCallback(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context
	releasePanic := errors.New("class Host release callback panicked")
	reference := &panicOnceReleaseClassLeaseReference{
		identity: "class-release-panic",
		value: runtime.Long(10),
		panicValue: releasePanic,
	}
	_, _, err := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: reference},
		{Name: "second", Value: runtime.Long(20)},
	})
	var leaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &leaseErr) || !errors.Is(err, releasePanic) {
		t.Fatalf("class invocation error = %v, want release panic preserved through HostArgumentLeaseReleaseError", err)
	}
	if !leaseErr.WritesCommitted {
		t.Fatal("release callback panic after write-back did not report committed Host writes")
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("Host value = %d, want committed value 11", got)
	}
	if reference.held != 1 || reference.releaseAttempts != 1 {
		t.Fatalf("after release panic: held=%d attempts=%d, want 1 and 1", reference.held, reference.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending cleanup count = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry: %v", err)
	}
	if reference.held != 0 || reference.releaseAttempts != 2 {
		t.Fatalf("after retry: held=%d attempts=%d, want 0 and 2", reference.held, reference.releaseAttempts)
	}
}


func TestHostClassInvocationAggregatesMultipleLeaseReleaseFailures(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context
	events := []string{}
	first := &retryableHostLeaseReference{
		identity: "a-class-multiple-release",
		value: runtime.Long(10),
		events: &events,
	}
	second := &retryableHostLeaseReference{
		identity: "z-class-multiple-release",
		value: runtime.Long(20),
		events: &events,
	}
	_, _, err := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: first},
		{Name: "second", Value: runtime.Empty(), Reference: second},
	})
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &releaseErr) || !errors.Is(err, errTransientHostLeaseRelease) {
		t.Fatalf("class invocation error = %v, want aggregated transient Lease release failures", err)
	}
	if !releaseErr.WritesCommitted {
		t.Fatal("multiple release failures after successful write-back did not report committed writes")
	}
	for label, reference := range map[string]*retryableHostLeaseReference{"first": first, "second": second} {
		if reference.held != 1 || reference.releaseAttempts != 1 {
			t.Fatalf("%s after invocation: held=%d attempts=%d, want 1 and 1", label, reference.held, reference.releaseAttempts)
		}
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first Host value = %d, want 11", got)
	}
	if got, _ := second.value.Int64(); got != 21 {
		t.Fatalf("second Host value = %d, want 21", got)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending cleanup tasks = %d, want one aggregated retry task", len(ctx.pendingHostLeaseCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry: %v", err)
	}
	for label, reference := range map[string]*retryableHostLeaseReference{"first": first, "second": second} {
		if reference.held != 0 || reference.releaseAttempts != 2 {
			t.Fatalf("%s after retry: held=%d attempts=%d, want 0 and 2", label, reference.held, reference.releaseAttempts)
		}
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending cleanup tasks after retry = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
}


type contextCloseBlockingHostLeaseReference struct {
	value        runtime.Variant
	writeEntered chan struct{}
	writeResume  chan struct{}
	acquires     int
	releases     int
	held         int
	writes       int
}

func (r *contextCloseBlockingHostLeaseReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextCloseBlockingHostLeaseReference) Write(value runtime.Variant) error {
	if r.held != 1 {
		return errors.New("Host ByRef write occurred without the invocation lease")
	}
	r.writes++
	if r.writes == 1 {
		close(r.writeEntered)
		<-r.writeResume
	}
	r.value = value.Clone()
	return nil
}

func (*contextCloseBlockingHostLeaseReference) ArgumentReferenceIdentity() string {
	return "context-close-active-class-lease"
}

func (r *contextCloseBlockingHostLeaseReference) AcquireArgumentLease() (func() error, error) {
	r.acquires++
	r.held++
	return func() error {
		r.releases++
		r.held--
		return nil
	}, nil
}

func TestEvaluationContextCloseRetainsClassDuringHostByRefLease(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context
	reference := &contextCloseBlockingHostLeaseReference{
		value:        runtime.Long(10),
		writeEntered: make(chan struct{}),
		writeResume:  make(chan struct{}),
	}

	type invocationResult struct {
		value runtime.Variant
		err   error
	}
	invocationDone := make(chan invocationResult, 1)
	go func() {
		value, _, err := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
			{Name: "first", Value: runtime.Long(10), Reference: reference},
			{Name: "second", Value: runtime.Long(10), Reference: reference},
		})
		invocationDone <- invocationResult{value: value, err: err}
	}()

	select {
	case <-reference.writeEntered:
	case <-time.After(3 * time.Second):
		close(reference.writeResume)
		t.Fatal("class invocation did not reach Host ByRef write-back while holding its lease")
	}
	if reference.acquires != 1 || reference.held != 1 || reference.releases != 0 {
		close(reference.writeResume)
		t.Fatalf("lease state during blocked write: acquires=%d held=%d releases=%d; want 1/1/0",
			reference.acquires, reference.held, reference.releases)
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(closeErr, ErrClassInstanceInvocationsInProgress) {
		close(reference.writeResume)
		t.Fatalf("Context.Close during Host ByRef write-back = %v, want cleanup-pending and active-invocation errors", closeErr)
	}
	if ctx.closed || !ctx.closing {
		close(reference.writeResume)
		t.Fatalf("context state during active Host lease: closed=%t closing=%t; want false/true", ctx.closed, ctx.closing)
	}
	instance.referenceMu.Lock()
	active, disposed, fields := instance.activeInvocations, instance.disposed, instance.fields
	instance.referenceMu.Unlock()
	if active == 0 || disposed || fields == nil {
		close(reference.writeResume)
		t.Fatalf("class state during active Host lease: active=%d disposed=%t fields-nil=%t; want active>0 and live fields",
			active, disposed, fields == nil)
	}

	close(reference.writeResume)
	select {
	case result := <-invocationDone:
		if result.err != nil {
			t.Fatalf("class invocation after Host write resumes: %v", result.err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("class invocation did not finish after Host write-back resumed")
	}
	if reference.held != 0 || reference.acquires != 1 || reference.releases != 1 || reference.writes != 1 {
		t.Fatalf("Host lease completion: held=%d acquires=%d releases=%d writes=%d; want 0/1/1/1",
			reference.held, reference.acquires, reference.releases, reference.writes)
	}
	instance.referenceMu.Lock()
	active = instance.activeInvocations
	instance.referenceMu.Unlock()
	if active != 0 {
		t.Fatalf("active invocation count after Host transaction = %d, want 0", active)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry after Host ByRef transaction: %v", err)
	}
	if !ctx.closed || ctx.closing || ctx.classInstanceCount() != 0 {
		t.Fatalf("context after successful retry: closed=%t closing=%t instances=%d; want true/false/0",
			ctx.closed, ctx.closing, ctx.classInstanceCount())
	}
}


func TestParentDisposalRetriesIndependentGrandchildFailuresAcrossBranches(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{
		"IndependentCleanupGrandchild",
		"IndependentCleanupChild",
		"IndependentCleanupParent",
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("")},
			},
		}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}

	newInstance := func(name string) (*classInstance, runtime.Variant) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext("New " + name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("get %s object: %v", name, err)
		}
		instance, ok := object.(*classInstance)
		if !ok {
			t.Fatalf("%s object type = %T, want *classInstance", name, object)
		}
		return instance, value
	}

	parent, parentValue := newInstance("IndependentCleanupParent")
	children := make([]*classInstance, 3)
	grandchildren := make([]*classInstance, 3)
	probes := []*classDisposalProbe{
		{failures: 1},
		{failures: 2},
		{},
	}
	for index := range children {
		children[index], _ = newInstance("IndependentCleanupChild")
		grandchildren[index], _ = newInstance("IndependentCleanupGrandchild")
		if err := grandchildren[index].fields.Declare("cleanupProbe", runtime.ObjectValue(probes[index]), false); err != nil {
			t.Fatalf("declare grandchild %d cleanup probe: %v", index+1, err)
		}
		if err := children[index].fields.Declare("grandchild", runtime.ObjectValue(grandchildren[index]), false); err != nil {
			t.Fatalf("child %d takes ownership of grandchild: %v", index+1, err)
		}
		if err := parent.fields.Declare(fmt.Sprintf("child%d", index+1), runtime.ObjectValue(children[index]), false); err != nil {
			t.Fatalf("parent takes ownership of child %d: %v", index+1, err)
		}
	}

	assertCalls := func(wantA, wantB, wantC int) {
		t.Helper()
		if probes[0].closeCalls != wantA || probes[1].closeCalls != wantB || probes[2].closeCalls != wantC {
			t.Fatalf("grandchild cleanup calls = A:%d B:%d C:%d; want A:%d B:%d C:%d",
				probes[0].closeCalls, probes[1].closeCalls, probes[2].closeCalls, wantA, wantB, wantC)
		}
	}

	firstErr := ctx.ReleaseObject(parentValue)
	if firstErr == nil {
		t.Fatal("first parent release should report both independent grandchild failures")
	}
	assertCalls(1, 1, 1)
	if grandchildren[0].disposed || grandchildren[1].disposed || !grandchildren[2].disposed ||
		children[0].disposed || children[1].disposed || !children[2].disposed || parent.disposed {
		t.Fatalf("unexpected first-pass disposal states: grandchildren=%t/%t/%t children=%t/%t/%t parent=%t",
			grandchildren[0].disposed, grandchildren[1].disposed, grandchildren[2].disposed,
			children[0].disposed, children[1].disposed, children[2].disposed, parent.disposed)
	}

	secondErr := ctx.ReleaseObject(parentValue)
	if secondErr == nil {
		t.Fatal("second parent release should still report the second grandchild's remaining failure")
	}
	assertCalls(2, 2, 1)
	if !grandchildren[0].disposed || grandchildren[1].disposed || !grandchildren[2].disposed ||
		!children[0].disposed || children[1].disposed || !children[2].disposed || parent.disposed {
		t.Fatalf("unexpected second-pass disposal states: grandchildren=%t/%t/%t children=%t/%t/%t parent=%t",
			grandchildren[0].disposed, grandchildren[1].disposed, grandchildren[2].disposed,
			children[0].disposed, children[1].disposed, children[2].disposed, parent.disposed)
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("third parent release after independent cleanup retries: %v", err)
	}
	assertCalls(2, 3, 1)
	for index := range grandchildren {
		if !grandchildren[index].disposed || !children[index].disposed {
			t.Fatalf("branch %d remains undisposed: grandchild=%t child=%t",
				index+1, grandchildren[index].disposed, children[index].disposed)
		}
	}
	if !parent.disposed {
		t.Fatal("parent was not disposed after all descendant cleanup obligations completed")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestHostClassInvocationPreservesPanicNilWhenLeaseReleaseAlsoFails(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context
	first := &panicOnReadRetryableClassLeaseReference{
		identity: "a-class-panic-nil-read",
		value: runtime.Long(10),
		panicValue: nil,
	}
	events := []string{}
	second := &leaseAwareHostReference{
		identity: "z-class-panic-nil-read",
		value: runtime.Long(20),
		events: &events,
	}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
			{Name: "first", Value: runtime.Empty(), Reference: first},
			{Name: "second", Value: runtime.Empty(), Reference: second},
		})
	}()
	panicErr, ok := recovered.(*HostArgumentInvocationPanicError)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want *HostArgumentInvocationPanicError", recovered, recovered)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(panicErr, &releaseErr) || !errors.Is(panicErr, errTransientHostLeaseRelease) {
		t.Fatalf("panic cleanup chain = %v, want HostArgumentLeaseReleaseError wrapping transient release failure", panicErr)
	}
	if releaseErr.WritesCommitted {
		t.Fatal("read panic before invocation/write-back reported committed Host writes")
	}
	if first.held != 1 || first.releaseAttempts != 1 {
		t.Fatalf("after panic: held=%d release attempts=%d, want 1 and 1", first.held, first.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending cleanup count = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry: %v", err)
	}
	if first.held != 0 || first.releaseAttempts != 2 {
		t.Fatalf("after retry: held=%d release attempts=%d, want 0 and 2", first.held, first.releaseAttempts)
	}
}
