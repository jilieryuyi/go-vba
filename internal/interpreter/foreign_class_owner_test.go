package interpreter

import (
	"errors"
	goruntime "runtime"
	"sync"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type foreignOwnerTestLease struct {
	failures int
	calls    int
}

func (l *foreignOwnerTestLease) Close() error {
	l.calls++
	if l.failures > 0 {
		l.failures--
		return errors.New("transient release failure")
	}
	return nil
}

type foreignOwnerPanicLease struct {
	calls int
}

func (l *foreignOwnerPanicLease) Close() error {
	l.calls++
	if l.calls == 1 {
		panic("release panic")
	}
	return nil
}

func TestEnvironmentOwnerTokenCarriesDeclaringContextIdentity(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	t.Cleanup(func() { _ = context.Close() })
	token := context.Variables.objectReferenceOwnerToken()
	if token.OwnerIdentity() != context {
		t.Fatal("root Environment owner token does not identify its EvaluationContext")
	}
}

func TestForeignClassOwnerLeaseRetainsPinUntilReleaseSucceeds(t *testing.T) {
	context := &EvaluationContext{}
	owner := runtime.NewObjectReferenceOwnerToken()
	underlying := &foreignOwnerTestLease{failures: 1}
	context.addForeignClassOwner(owner)
	lease := &foreignClassOwnerLease{context: context, owner: owner, lease: underlying}

	if err := lease.Close(); err == nil {
		t.Fatal("expected first release to fail")
	}
	owners, references := context.foreignClassOwnerCounts()
	if owners != 1 || references != 1 {
		t.Fatalf("failed release lost foreign pin: owners=%d references=%d", owners, references)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("retry release: %v", err)
	}
	owners, references = context.foreignClassOwnerCounts()
	if owners != 0 || references != 0 {
		t.Fatalf("successful release retained foreign pin: owners=%d references=%d", owners, references)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent release: %v", err)
	}
	if underlying.calls != 2 {
		t.Fatalf("underlying release called %d times, want 2", underlying.calls)
	}
}

func TestForeignClassOwnerCountsTrackIndependentOwners(t *testing.T) {
	context := &EvaluationContext{}
	first := runtime.NewObjectReferenceOwnerToken()
	second := runtime.NewObjectReferenceOwnerToken()
	context.addForeignClassOwner(first)
	context.addForeignClassOwner(first)
	context.addForeignClassOwner(second)

	owners, references := context.foreignClassOwnerCounts()
	if owners != 2 || references != 3 {
		t.Fatalf("unexpected counts: owners=%d references=%d", owners, references)
	}
	context.releaseForeignClassOwner(first)
	owners, references = context.foreignClassOwnerCounts()
	if owners != 2 || references != 2 {
		t.Fatalf("one release removed too many pins: owners=%d references=%d", owners, references)
	}
}

func TestEvaluationContextCloseWaitsForForeignClassOwnerRelease(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	owner := runtime.NewObjectReferenceOwnerToken()
	context.addForeignClassOwner(owner)

	err := context.Close()
	if !errors.Is(err, ErrForeignClassOwnerReferences) {
		t.Fatalf("Close error = %v, want foreign-owner blocker", err)
	}
	context.releaseForeignClassOwner(owner)
	if err := context.Close(); err != nil {
		t.Fatalf("Close retry after foreign release: %v", err)
	}
}

func TestClassInstanceRetainObjectReferenceForClassifiesOwnerIdentity(t *testing.T) {
	context := &EvaluationContext{}
	instance := &classInstance{context: context, references: 1}

	foreignOwner := runtime.NewObjectReferenceOwnerToken()
	foreignLease, err := instance.RetainObjectReferenceFor(foreignOwner)
	if err != nil {
		t.Fatalf("retain for foreign owner: %v", err)
	}
	if owners, references := context.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("foreign retain was not pinned: owners=%d references=%d", owners, references)
	}
	if err := foreignLease.Close(); err != nil {
		t.Fatalf("release foreign lease: %v", err)
	}
	if owners, references := context.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("foreign release did not clear pin: owners=%d references=%d", owners, references)
	}

	sameContextOwner := runtime.NewObjectReferenceOwnerToken()
	sameContextOwner.SetOwnerIdentity(context)
	sameContextLease, err := instance.RetainObjectReferenceFor(sameContextOwner)
	if err != nil {
		t.Fatalf("retain for same-context owner: %v", err)
	}
	if owners, references := context.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("same-context retain was incorrectly pinned: owners=%d references=%d", owners, references)
	}
	if err := sameContextLease.Close(); err != nil {
		t.Fatalf("release same-context lease: %v", err)
	}
}

func TestForeignClassOwnerLeaseKeepsPinAfterReleasePanic(t *testing.T) {
	context := &EvaluationContext{}
	owner := runtime.NewObjectReferenceOwnerToken()
	underlying := &foreignOwnerPanicLease{}
	context.addForeignClassOwner(owner)
	lease := &foreignClassOwnerLease{context: context, owner: owner, lease: underlying}

	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Fatal("expected Release panic")
			}
		}()
		_ = lease.Close()
	}()
	if owners, references := context.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("panic lost foreign pin: owners=%d references=%d", owners, references)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("retry after panic: %v", err)
	}
	if owners, references := context.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("successful retry retained pin: owners=%d references=%d", owners, references)
	}
}

func TestForeignOwnerIdentityWithNonComparableValueDoesNotPanic(t *testing.T) {
	context := &EvaluationContext{}
	instance := &classInstance{context: context, references: 1}
	owner := runtime.NewObjectReferenceOwnerToken()
	owner.SetOwnerIdentity([]string{"not", "comparable"})

	lease, err := instance.RetainObjectReferenceFor(owner)
	if err != nil {
		t.Fatalf("retain with non-comparable identity: %v", err)
	}
	if owners, references := context.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("non-comparable identity was not treated as foreign: owners=%d references=%d", owners, references)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("release: %v", err)
	}
}

func TestCrossContextEnvironmentReferenceBlocksDeclaringContextClose(t *testing.T) {
	declaring := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{Name: "ForeignPinnedClass", Kind: ast.ClassModule}
	if err := declaring.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register Class: %v", err)
	}
	value, err := declaring.Evaluate(parseExpressionForContext("New ForeignPinnedClass"))
	if err != nil {
		t.Fatalf("construct Class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read Class object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("Class object type = %T", object)
	}
	classStatic, err := instance.procedureStaticEnvironment("static-member")
	if err != nil {
		t.Fatalf("create Class Static Environment: %v", err)
	}
	if got := classStatic.objectReferenceOwnerToken().OwnerIdentity(); got != declaring {
		t.Fatalf("Class Static Environment owner identity = %T, want declaring EvaluationContext", got)
	}

	receiving := NewEvaluationContext(semantic.ModuleOptions{})
	environment := NewEnvironment()
	if _, err := receiving.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment); err != nil {
		t.Fatalf("register receiving Environment: %v", err)
	}
	if err := environment.Declare("foreign", value, false); err != nil {
		t.Fatalf("store cross-context Class reference: %v", err)
	}

	err = declaring.Close()
	if !errors.Is(err, ErrForeignClassOwnerReferences) {
		t.Fatalf("declaring Close = %v, want foreign-owner blocker", err)
	}
	if err := instance.ensureAlive(); err != nil {
		t.Fatalf("declaring Class was disposed while foreign Environment still owned it: %v", err)
	}

	if err := environment.Close(); err != nil {
		t.Fatalf("close receiving Environment: %v", err)
	}
	if err := declaring.Close(); err != nil {
		t.Fatalf("retry declaring Close after receiver release: %v", err)
	}
}

func TestContextManagedModuleAndStaticEnvironmentsCarryOwnerIdentity(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{Name: "OwnerIdentityModule", Kind: ast.StandardModule}
	if err := context.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	moduleState := context.modules[normalizeIdentifier(module.Name)]
	if moduleState == nil {
		t.Fatal("registered module state is missing")
	}
	if got := moduleState.variables.objectReferenceOwnerToken().OwnerIdentity(); got != context {
		t.Fatalf("module Environment owner identity = %T, want declaring EvaluationContext", got)
	}

	procedure := &ast.ProcedureDeclaration{Name: "StaticProcedure"}
	staticEnvironment, err := context.procedureStaticEnvironment(procedure, moduleState.variables, moduleState)
	if err != nil {
		t.Fatalf("create module Static Environment: %v", err)
	}
	if got := staticEnvironment.objectReferenceOwnerToken().OwnerIdentity(); got != context {
		t.Fatalf("module Static Environment owner identity = %T, want declaring EvaluationContext", got)
	}
	if err := context.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

type foreignOwnerBlockingLease struct {
	started chan struct{}
	release chan struct{}
	calls   int
}

func (l *foreignOwnerBlockingLease) Close() error {
	l.calls++
	close(l.started)
	<-l.release
	return nil
}

func TestForeignClassOwnerLeaseSerializesConcurrentRelease(t *testing.T) {
	context := &EvaluationContext{}
	owner := runtime.NewObjectReferenceOwnerToken()
	underlying := &foreignOwnerBlockingLease{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	context.addForeignClassOwner(owner)
	lease := &foreignClassOwnerLease{context: context, owner: owner, lease: underlying}

	firstResult := make(chan error, 1)
	go func() { firstResult <- lease.Close() }()
	<-underlying.started

	if err := lease.Close(); !errors.Is(err, ErrClassInstanceReleaseInProgress) {
		t.Fatalf("concurrent Close = %v, want release-in-progress", err)
	}
	close(underlying.release)
	if err := <-firstResult; err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if underlying.calls != 1 {
		t.Fatalf("underlying Release called %d times, want 1", underlying.calls)
	}
	if owners, references := context.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("concurrent release left foreign pin: owners=%d references=%d", owners, references)
	}
}

func TestRetainObjectReferenceForRacingContextCloseIsAdmittedAtomically(t *testing.T) {
	// RetainObjectReferenceFor and Context.Close linearize on operationMu.
	// Race both operations without holding referenceMu from the test: holding
	// the inner instance lock while trying to observe the outer admission lock
	// would invert the production lock order and deadlock the test itself.
	for iteration := 0; iteration < 64; iteration++ {
		context := NewEvaluationContext(semantic.ModuleOptions{})
		instance := &classInstance{context: context, references: 1}
		owner := runtime.NewObjectReferenceOwnerToken()
		start := make(chan struct{})
		type retainResult struct {
			lease runtime.ObjectReferenceLease
			err   error
		}
		retained := make(chan retainResult, 1)
		closed := make(chan error, 1)

		go func() {
			<-start
			lease, err := instance.RetainObjectReferenceFor(owner)
			retained <- retainResult{lease: lease, err: err}
		}()
		go func() {
			<-start
			closed <- context.Close()
		}()
		close(start)

		result := <-retained
		closeErr := <-closed
		if result.err == nil {
			if result.lease == nil {
				t.Fatalf("iteration %d: Retain returned nil lease", iteration)
			}
			if !errors.Is(closeErr, ErrForeignClassOwnerReferences) {
				t.Fatalf("iteration %d: Close after admitted Retain = %v, want foreign-owner barrier", iteration, closeErr)
			}
			if owners, references := context.foreignClassOwnerCounts(); owners != 1 || references != 1 {
				t.Fatalf("iteration %d: admitted retain was not pinned: owners=%d references=%d", iteration, owners, references)
			}
			if err := result.lease.Close(); err != nil {
				t.Fatalf("iteration %d: release retained reference: %v", iteration, err)
			}
			if err := context.Close(); err != nil {
				t.Fatalf("iteration %d: Close after Retain release: %v", iteration, err)
			}
		} else {
			if !errors.Is(result.err, ErrEvaluationContextClosed) {
				t.Fatalf("iteration %d: Retain error = %v, want context-closed", iteration, result.err)
			}
			if closeErr != nil {
				t.Fatalf("iteration %d: Close that won admission race = %v, want nil", iteration, closeErr)
			}
			if result.lease != nil {
				t.Fatalf("iteration %d: rejected Retain returned a lease", iteration)
			}
		}
	}
}

func TestClassInstanceConcurrentForeignRetainAndRelease(t *testing.T) {
	const workers = 64
	context := NewEvaluationContext(semantic.ModuleOptions{})
	instance := &classInstance{context: context, references: 1}

	type result struct {
		lease runtime.ObjectReferenceLease
		err   error
	}
	results := make(chan result, workers)
	var wait sync.WaitGroup
	wait.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wait.Done()
			owner := runtime.NewObjectReferenceOwnerToken()
			lease, err := instance.RetainObjectReferenceFor(owner)
			results <- result{lease: lease, err: err}
		}()
	}
	wait.Wait()
	close(results)

	leases := make([]runtime.ObjectReferenceLease, 0, workers)
	for item := range results {
		if item.err != nil {
			t.Fatalf("concurrent retain: %v", item.err)
		}
		if item.lease == nil {
			t.Fatal("concurrent retain returned nil lease")
		}
		leases = append(leases, item.lease)
	}
	if len(leases) != workers {
		t.Fatalf("retained %d leases, want %d", len(leases), workers)
	}
	if owners, references := context.foreignClassOwnerCounts(); owners != workers || references != workers {
		t.Fatalf("concurrent retain counts = owners:%d references:%d, want %d/%d", owners, references, workers, workers)
	}

	wait.Add(workers)
	for _, lease := range leases {
		lease := lease
		go func() {
			defer wait.Done()
			if err := lease.Close(); err != nil {
				t.Errorf("concurrent lease release: %v", err)
			}
		}()
	}
	wait.Wait()
	if owners, references := context.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("concurrent release left pins: owners=%d references=%d", owners, references)
	}
	if err := context.Close(); err != nil {
		t.Fatalf("Close after concurrent releases: %v", err)
	}
}

func TestClassInterfaceViewForwardsForeignOwnerToken(t *testing.T) {
	context := &EvaluationContext{}
	instance := &classInstance{context: context, references: 1}
	view := &classInterfaceView{instance: instance, interfaceName: "ITest"}
	owner := runtime.NewObjectReferenceOwnerToken()

	lease, err := view.RetainObjectReferenceFor(owner)
	if err != nil {
		t.Fatalf("interface view retain: %v", err)
	}
	if owners, references := context.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("interface view did not preserve foreign owner token: owners=%d references=%d", owners, references)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("interface view release: %v", err)
	}
	if owners, references := context.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("interface view release left foreign pin: owners=%d references=%d", owners, references)
	}
}

func TestExternalInterfaceViewForwardsForeignOwnerToken(t *testing.T) {
	context := &EvaluationContext{}
	instance := &classInstance{context: context, references: 1}
	view := &externalInterfaceView{instance: instance, interfaceName: "IExternal"}
	owner := runtime.NewObjectReferenceOwnerToken()

	lease, err := view.RetainObjectReferenceFor(owner)
	if err != nil {
		t.Fatalf("external interface view retain: %v", err)
	}
	if owners, references := context.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("external interface view did not preserve foreign owner token: owners=%d references=%d", owners, references)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("external interface view release: %v", err)
	}
	if owners, references := context.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("external interface view release left foreign pin: owners=%d references=%d", owners, references)
	}
}

func TestEnvironmentNestedVariantStorageUsesReceivingOwnerToken(t *testing.T) {
	declaring := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{Name: "NestedForeignClass", Kind: ast.ClassModule}
	if err := declaring.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register Class: %v", err)
	}
	value, err := declaring.Evaluate(parseExpressionForContext("New NestedForeignClass"))
	if err != nil {
		t.Fatalf("construct Class: %v", err)
	}

	receiving := NewEvaluationContext(semantic.ModuleOptions{})
	environment := NewEnvironment()
	if _, err := receiving.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment); err != nil {
		t.Fatalf("register receiving Environment: %v", err)
	}
	arrayValue := runtime.Array([]runtime.Variant{value})
	if err := environment.Declare("nestedArray", arrayValue, false); err != nil {
		t.Fatalf("declare nested array: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("nested array owner counts = %d/%d, want 1/1", owners, references)
	}
	if err := environment.Close(); err != nil {
		t.Fatalf("close nested array Environment: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("nested array release left pins: %d/%d", owners, references)
	}

	udtEnvironment := NewEnvironment()
	if _, err := receiving.ensureEnvironmentCleanupToken(udtEnvironment, cleanupOwnerEnvironment); err != nil {
		t.Fatalf("register UDT receiving Environment: %v", err)
	}
	// The array phase above released its only owner-aware lease, which retires
	// the instance. A UDT field needs its own live object.
	udtSource, err := declaring.Evaluate(parseExpressionForContext("New NestedForeignClass"))
	if err != nil {
		t.Fatalf("construct Class for UDT: %v", err)
	}
	udtValue := runtime.UserDefinedValue("ForeignHolder", map[string]runtime.Variant{"Object": udtSource})
	if err := udtEnvironment.Declare("nestedUDT", udtValue, false); err != nil {
		t.Fatalf("declare nested UDT: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("nested UDT owner counts = %d/%d, want 1/1", owners, references)
	}
	if err := udtEnvironment.Close(); err != nil {
		t.Fatalf("close nested UDT Environment: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("nested UDT release left pins: %d/%d", owners, references)
	}
	if err := declaring.Close(); err != nil {
		t.Fatalf("close declaring Context: %v", err)
	}
}

func TestEnvironmentAssignmentReplacementUpdatesForeignOwnerPins(t *testing.T) {
	declaring := &EvaluationContext{}
	instance := &classInstance{context: declaring, references: 1}
	receiving := &EvaluationContext{}
	environment := NewEnvironment()
	if err := bindEnvironmentOwnerContext(receiving, environment); err != nil {
		t.Fatalf("bind receiving Environment: %v", err)
	}
	if err := environment.Declare("object", runtime.Nothing(), false); err != nil {
		t.Fatalf("declare object variable: %v", err)
	}
	if err := environment.Assign("object", runtime.ObjectValue(instance), ast.SetAssignment); err != nil {
		t.Fatalf("assign Class object: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("assignment did not acquire foreign pin: owners=%d references=%d", owners, references)
	}
	if err := environment.Assign("object", runtime.Nothing(), ast.SetAssignment); err != nil {
		t.Fatalf("replace Class object with Nothing: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("replacement did not release foreign pin: owners=%d references=%d", owners, references)
	}
	if err := environment.Close(); err != nil {
		t.Fatalf("close receiving Environment: %v", err)
	}
}

func TestEnvironmentStorageOfInterfaceProjectionsUsesOwnerToken(t *testing.T) {
	for _, testCase := range []struct {
		name string
		wrap func(*classInstance) runtime.Variant
	}{
		{
			name: "class interface",
			wrap: func(instance *classInstance) runtime.Variant {
				return runtime.ObjectValue(&classInterfaceView{instance: instance, interfaceName: "ITest"})
			},
		},
		{
			name: "external interface",
			wrap: func(instance *classInstance) runtime.Variant {
				return runtime.ObjectValue(&externalInterfaceView{instance: instance, interfaceName: "ITest"})
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			declaring := &EvaluationContext{}
			instance := &classInstance{context: declaring, references: 1}
			receiving := &EvaluationContext{}
			environment := NewEnvironment()
			if err := bindEnvironmentOwnerContext(receiving, environment); err != nil {
				t.Fatalf("bind receiving Environment: %v", err)
			}
			if err := environment.Declare("view", testCase.wrap(instance), false); err != nil {
				t.Fatalf("declare interface view: %v", err)
			}
			if owners, references := declaring.foreignClassOwnerCounts(); owners != 1 || references != 1 {
				t.Fatalf("interface storage owner counts = %d/%d, want 1/1", owners, references)
			}
			if err := environment.Close(); err != nil {
				t.Fatalf("close receiving Environment: %v", err)
			}
			if owners, references := declaring.foreignClassOwnerCounts(); owners != 0 || references != 0 {
				t.Fatalf("interface release left pins: %d/%d", owners, references)
			}
		})
	}
}

func TestByRefBorrowerAssignmentUsesStorageOwnersContext(t *testing.T) {
	source := &EvaluationContext{}
	instance := &classInstance{context: source, references: 1}
	storageContext := &EvaluationContext{}
	borrowerContext := &EvaluationContext{}
	storage := NewEnvironment()
	if err := bindEnvironmentOwnerContext(storageContext, storage); err != nil { t.Fatal(err) }
	if err := storage.Declare("object", runtime.Nothing(), false); err != nil { t.Fatal(err) }
	cell, err := storage.findVariable("object")
	if err != nil { t.Fatal(err) }
	borrower := NewEnvironment()
	if err := bindEnvironmentOwnerContext(borrowerContext, borrower); err != nil { t.Fatal(err) }
	if err := borrower.BindReference("alias", cell); err != nil { t.Fatal(err) }
	if err := borrower.Assign("alias", runtime.ObjectValue(instance), ast.SetAssignment); err != nil { t.Fatal(err) }
	if got := storage.objectReferenceOwnerToken().OwnerIdentity(); got != storageContext {
		t.Fatalf("storage owner identity = %p, want %p", got, storageContext)
	}
	if got := borrower.objectReferenceOwnerToken().OwnerIdentity(); got != borrowerContext {
		t.Fatalf("borrower owner identity = %p, want %p", got, borrowerContext)
	}
	if owners, references := source.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("ByRef foreign pin counts = %d/%d, want 1/1", owners, references)
	}
	if err := borrower.Close(); err != nil { t.Fatal(err) }
	if err := storage.Close(); err != nil { t.Fatal(err) }
	if owners, references := source.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("ByRef owner pin remained: %d/%d", owners, references)
	}
}

func TestEnvironmentArrayReDimPreserveAndEraseKeepForeignOwnerPinsBalanced(t *testing.T) {
	source := &EvaluationContext{}
	instance := &classInstance{context: source, references: 1}
	ownerContext := &EvaluationContext{}
	environment := NewEnvironment()
	if err := bindEnvironmentOwnerContext(ownerContext, environment); err != nil { t.Fatal(err) }
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.ObjectValue(instance)); err != nil { t.Fatal(err) }
	if err := environment.Declare("items", array, false); err != nil { t.Fatal(err) }
	if owners, references := source.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("initial array pins = %d/%d, want 1/1", owners, references)
	}
	if err := runtime.CloseOwnedObjectReferences(array); err != nil { t.Fatal(err) }

	snapshot, err := environment.GetOwned("items")
	if err != nil { t.Fatal(err) }
	resized, err := snapshot.ReDim([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, true)
	if err != nil { t.Fatal(err) }
	if err := environment.Assign("items", resized, ast.LetAssignment); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(snapshot); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(resized); err != nil { t.Fatal(err) }
	if owners, references := source.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("ReDim Preserve pins = %d/%d, want 1/1", owners, references)
	}

	afterResize, err := environment.GetOwned("items")
	if err != nil { t.Fatal(err) }
	erased, err := afterResize.EraseArray(false)
	if err != nil { t.Fatal(err) }
	if err := environment.Assign("items", erased, ast.LetAssignment); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(afterResize); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(erased); err != nil { t.Fatal(err) }
	if owners, references := source.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("Erase left foreign array pins: %d/%d", owners, references)
	}
	if err := environment.Close(); err != nil { t.Fatal(err) }
}


func TestMultipleReceivingContextsReleaseForeignClassOwnershipIndependently(t *testing.T) {
	declaring := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{Name: "MultiForeignOwnerClass", Kind: ast.ClassModule}
	if err := declaring.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register Class: %v", err)
	}
	value, err := declaring.Evaluate(parseExpressionForContext("New MultiForeignOwnerClass"))
	if err != nil {
		t.Fatalf("construct Class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read Class object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("Class object type = %T", object)
	}

	type receiver struct {
		context     *EvaluationContext
		environment *Environment
	}
	receivers := make([]receiver, 2)
	for i := range receivers {
		receivers[i].context = NewEvaluationContext(semantic.ModuleOptions{})
		receivers[i].environment = NewEnvironment()
		if _, err := receivers[i].context.ensureEnvironmentCleanupToken(receivers[i].environment, cleanupOwnerEnvironment); err != nil {
			t.Fatalf("register receiver %d Environment: %v", i, err)
		}
		if err := receivers[i].environment.Declare("foreign", value, false); err != nil {
			t.Fatalf("receiver %d stores Class reference: %v", i, err)
		}
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 2 || references != 2 {
		t.Fatalf("initial foreign ownership = %d/%d, want 2/2", owners, references)
	}
	if err := declaring.Close(); !errors.Is(err, ErrForeignClassOwnerReferences) {
		t.Fatalf("declaring Close with two consumers = %v, want foreign-owner blocker", err)
	}

	if err := receivers[0].environment.Close(); err != nil {
		t.Fatalf("close first receiver: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("after first receiver release = %d/%d, want 1/1", owners, references)
	}
	if err := declaring.Close(); !errors.Is(err, ErrForeignClassOwnerReferences) {
		t.Fatalf("declaring Close with second consumer = %v, want foreign-owner blocker", err)
	}
	if err := instance.ensureAlive(); err != nil {
		t.Fatalf("Class disposed while second consumer retained it: %v", err)
	}

	if err := receivers[1].environment.Close(); err != nil {
		t.Fatalf("close second receiver: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("after final receiver release = %d/%d, want 0/0", owners, references)
	}
	if err := declaring.Close(); err != nil {
		t.Fatalf("declaring Close after final release: %v", err)
	}
}


func TestForeignClassRetainRacingDeclaringContextCloseHasLinearizedOutcome(t *testing.T) {
	for iteration := 0; iteration < 32; iteration++ {
		declaring := NewEvaluationContext(semantic.ModuleOptions{})
		receiving := NewEvaluationContext(semantic.ModuleOptions{})
		instance := &classInstance{context: declaring, references: 1}
		owner := runtime.NewObjectReferenceOwnerToken()
		owner.SetOwnerIdentity(receiving)
		start := make(chan struct{})
		type retainResult struct {
			lease runtime.ObjectReferenceLease
			err   error
		}
		retained := make(chan retainResult, 1)
		closed := make(chan error, 1)

		go func() {
			<-start
			lease, err := instance.RetainObjectReferenceFor(owner)
			retained <- retainResult{lease: lease, err: err}
		}()
		go func() {
			<-start
			closed <- declaring.Close()
		}()
		close(start)

		retain := <-retained
		closeErr := <-closed
		if retain.err == nil {
			if retain.lease == nil {
				t.Fatalf("iteration %d: successful retain returned nil lease", iteration)
			}
			if !errors.Is(closeErr, ErrForeignClassOwnerReferences) {
				t.Fatalf("iteration %d: Close after admitted retain = %v, want foreign-owner blocker", iteration, closeErr)
			}
			if err := retain.lease.Close(); err != nil {
				t.Fatalf("iteration %d: release admitted lease: %v", iteration, err)
			}
			if err := declaring.Close(); err != nil {
				t.Fatalf("iteration %d: Close after lease release: %v", iteration, err)
			}
		} else {
			if !errors.Is(retain.err, ErrEvaluationContextClosed) {
				t.Fatalf("iteration %d: rejected retain = %v, want closed Context", iteration, retain.err)
			}
			if closeErr != nil {
				t.Fatalf("iteration %d: Close after rejected retain = %v, want success", iteration, closeErr)
			}
		}
		if err := receiving.Close(); err != nil {
			t.Fatalf("iteration %d: close receiving Context: %v", iteration, err)
		}
	}
}

func TestForeignOwnerContextCloseReleasesOnlyItsOwnClassReferences(t *testing.T) {
	declaring := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{Name: "ContextCloseForeignClass", Kind: ast.ClassModule}
	if err := declaring.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register Class: %v", err)
	}
	value, err := declaring.Evaluate(parseExpressionForContext("New ContextCloseForeignClass"))
	if err != nil {
		t.Fatalf("construct Class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read Class object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("Class object type = %T", object)
	}

	receivers := []*EvaluationContext{
		NewEvaluationContext(semantic.ModuleOptions{}),
		NewEvaluationContext(semantic.ModuleOptions{}),
	}
	for i, receiver := range receivers {
		if err := receiver.Variables.Declare("shared", value, false); err != nil {
			t.Fatalf("store Class in receiver Context %d: %v", i, err)
		}
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 2 || references != 2 {
		t.Fatalf("initial foreign owner counts = %d/%d, want 2/2", owners, references)
	}

	// Attempt the declaring Context teardown first. It must remain retryable
	// without invoking Class_Terminate or disposing an instance still owned
	// by either receiving Context.
	err = declaring.Close()
	var blocker *ForeignClassOwnerReferencesError
	if !errors.As(err, &blocker) || blocker.Owners != 2 || blocker.References != 2 {
		t.Fatalf("initial declaring Context Close = %v, want 2/2 blocker", err)
	}
	if err := instance.ensureAlive(); err != nil {
		t.Fatalf("declaring Close disposed Class before either receiver closed: %v", err)
	}

	if err := receivers[0].Close(); err != nil {
		t.Fatalf("close first receiving Context: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("counts after first receiver Context Close = %d/%d, want 1/1", owners, references)
	}
	if err := instance.ensureAlive(); err != nil {
		t.Fatalf("first receiver teardown disposed Class still held by second receiver: %v", err)
	}
	err = declaring.Close()
	blocker = nil
	if !errors.As(err, &blocker) || blocker.Owners != 1 || blocker.References != 1 {
		t.Fatalf("declaring Close with second receiver alive = %v, want 1/1 blocker", err)
	}

	if err := receivers[1].Close(); err != nil {
		t.Fatalf("close second receiving Context: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("counts after second receiver Context Close = %d/%d, want 0/0", owners, references)
	}
	if err := declaring.Close(); err != nil {
		t.Fatalf("retry declaring Context Close: %v", err)
	}
	if !instance.isDisposed() {
		t.Fatal("declaring Context did not dispose Class after all receiving Contexts closed")
	}
}


func TestDeclaringContextCloseCannotPassForeignLeaseWhileReceiverReleaseIsInFlight(t *testing.T) {
	declaring := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &blockingClassReleaseState{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	var resumeOnce sync.Once
	unblock := func() { resumeOnce.Do(func() { close(state.resume) }) }
	t.Cleanup(unblock)
	terminationCalls := 0
	if err := declaring.RegisterBuiltinFunction("RecordForeignClassTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register Class_Terminate marker: %v", err)
	}
	if err := declaring.RegisterClassModule(&ast.Module{
		Name: "ForeignReleaseInFlightProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mResource", Type: &ast.TypeReference{Name: "Object", IsObject: true}},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RecordForeignClassTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register Class: %v", err)
	}
	value, err := declaring.Evaluate(parseExpressionForContext("New ForeignReleaseInFlightProbe"))
	if err != nil {
		t.Fatalf("construct Class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read Class object: %v", err)
	}
	instance := object.(*classInstance)
	if err := instance.fields.Assign("mResource", runtime.ObjectValue(&blockingClassReleaseObject{state: state}), ast.SetAssignment); err != nil {
		t.Fatalf("assign blocking field resource: %v", err)
	}

	receiver := NewEvaluationContext(semantic.ModuleOptions{})
	if err := receiver.Variables.Declare("shared", value, false); err != nil {
		t.Fatalf("store foreign Class reference: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("initial foreign ownership = %d/%d, want 1/1", owners, references)
	}

	receiverClose := make(chan error, 1)
	go func() { receiverClose <- receiver.Close() }()
	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("receiving Context Close did not reach Class field cleanup")
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate calls before field cleanup blocks = %d, want 1", terminationCalls)
	}

	// The underlying Class lease has decremented its final reference and run
	// Class_Terminate, but disposal is still closing the instance's fields.
	// The foreign wrapper must retain its owner pin until that cleanup returns.
	err = declaring.Close()
	var blocker *ForeignClassOwnerReferencesError
	if !errors.As(err, &blocker) || blocker.Owners != 1 || blocker.References != 1 {
		t.Fatalf("declaring Context Close during receiver cleanup = %v, want 1/1 foreign-owner blocker", err)
	}

	unblock()
	select {
	case err := <-receiverClose:
		if err != nil {
			t.Fatalf("receiving Context Close after field cleanup resumed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("receiving Context Close did not finish after field cleanup resumed")
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("foreign ownership after receiver Close = %d/%d, want 0/0", owners, references)
	}
	if err := declaring.Close(); err != nil {
		t.Fatalf("retry declaring Context Close after receiver lease completed: %v", err)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate calls after declaring Close retry = %d, want exactly one", terminationCalls)
	}
}


type panicOnceForeignFieldReleaseState struct {
	calls int
}

type panicOnceForeignFieldReleaseObject struct {
	state *panicOnceForeignFieldReleaseState
}

func (o *panicOnceForeignFieldReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &panicOnceForeignFieldReleaseObject{state: o.state}, nil
}

func (o *panicOnceForeignFieldReleaseObject) Close() error {
	o.state.calls++
	if o.state.calls == 1 {
		panic("transient field release panic")
	}
	return nil
}

func TestForeignClassOwnerPinSurvivesFieldCleanupPanicAndRetry(t *testing.T) {
	declaring := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := declaring.RegisterBuiltinFunction("RecordPanicReleaseTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register Class_Terminate marker: %v", err)
	}
	if err := declaring.RegisterClassModule(&ast.Module{
		Name: "ForeignPanicReleaseProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mResource", Type: &ast.TypeReference{Name: "Object", IsObject: true}},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RecordPanicReleaseTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register Class: %v", err)
	}
	value, err := declaring.Evaluate(parseExpressionForContext("New ForeignPanicReleaseProbe"))
	if err != nil {
		t.Fatalf("construct Class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read Class object: %v", err)
	}
	instance := object.(*classInstance)
	state := &panicOnceForeignFieldReleaseState{}
	if err := instance.fields.Assign("mResource", runtime.ObjectValue(&panicOnceForeignFieldReleaseObject{state: state}), ast.SetAssignment); err != nil {
		t.Fatalf("assign panic-once owned field: %v", err)
	}

	receiver := NewEvaluationContext(semantic.ModuleOptions{})
	if err := receiver.Variables.Declare("shared", value, false); err != nil {
		t.Fatalf("store foreign Class reference: %v", err)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("initial foreign ownership = %d/%d, want 1/1", owners, references)
	}

	firstErr := receiver.Close()
	if firstErr == nil {
		t.Fatal("receiving Context Close succeeded despite the injected field cleanup panic")
	}
	if state.calls != 1 {
		t.Fatalf("field Close calls after panic = %d, want 1", state.calls)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate calls after failed receiver Close = %d, want 1", terminationCalls)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("foreign ownership after field cleanup panic = %d/%d, want retained 1/1", owners, references)
	}
	var blocker *ForeignClassOwnerReferencesError
	if err := declaring.Close(); !errors.As(err, &blocker) || blocker.Owners != 1 || blocker.References != 1 {
		t.Fatalf("declaring Context Close while receiver cleanup is pending = %v, want 1/1 blocker", err)
	}

	if err := receiver.Close(); err != nil {
		t.Fatalf("retry receiving Context Close after transient field panic: %v", err)
	}
	if state.calls != 2 {
		t.Fatalf("field Close calls after retry = %d, want 2", state.calls)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate calls after receiver retry = %d, want exactly 1", terminationCalls)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("foreign ownership after successful receiver retry = %d/%d, want 0/0", owners, references)
	}
	if err := declaring.Close(); err != nil {
		t.Fatalf("retry declaring Context Close after receiver cleanup: %v", err)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate calls after declaring retry = %d, want exactly 1", terminationCalls)
	}
}


func TestConcurrentForeignReceiversKeepOnlyFailedOwnerPinnedAfterCleanupPanic(t *testing.T) {
	declaring := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := declaring.RegisterBuiltinFunction("RecordConcurrentPanicTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register Class_Terminate marker: %v", err)
	}
	if err := declaring.RegisterClassModule(&ast.Module{
		Name: "ConcurrentForeignPanicProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mResource", Type: &ast.TypeReference{Name: "Object", IsObject: true}},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RecordConcurrentPanicTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register Class: %v", err)
	}
	value, err := declaring.Evaluate(parseExpressionForContext("New ConcurrentForeignPanicProbe"))
	if err != nil {
		t.Fatalf("construct Class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read Class object: %v", err)
	}
	instance := object.(*classInstance)
	state := &panicOnceForeignFieldReleaseState{}
	if err := instance.fields.Assign("mResource", runtime.ObjectValue(&panicOnceForeignFieldReleaseObject{state: state}), ast.SetAssignment); err != nil {
		t.Fatalf("assign panic-once owned field: %v", err)
	}

	receivers := []*EvaluationContext{
		NewEvaluationContext(semantic.ModuleOptions{}),
		NewEvaluationContext(semantic.ModuleOptions{}),
	}
	for i, receiver := range receivers {
		if err := receiver.Variables.Declare("shared", value, false); err != nil {
			t.Fatalf("receiver %d stores foreign Class reference: %v", i, err)
		}
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 2 || references != 2 {
		t.Fatalf("initial foreign ownership = %d/%d, want 2/2", owners, references)
	}

	type closeResult struct {
		receiver *EvaluationContext
		err      error
	}
	results := make(chan closeResult, len(receivers))
	var start sync.WaitGroup
	start.Add(1)
	for _, receiver := range receivers {
		receiver := receiver
		go func() {
			start.Wait()
			results <- closeResult{receiver: receiver, err: receiver.Close()}
		}()
	}
	start.Done()

	var failed *EvaluationContext
	successes := 0
	for range receivers {
		result := <-results
		if result.err != nil {
			if failed != nil {
				t.Fatalf("multiple receiver Close calls failed; first=%v second=%v", failed, result.err)
			}
			failed = result.receiver
		} else {
			successes++
		}
	}
	if failed == nil || successes != 1 {
		t.Fatalf("concurrent receiver Close results: successes=%d failed=%v; want one success and one retryable failure", successes, failed != nil)
	}
	if state.calls != 1 {
		t.Fatalf("field Close calls after concurrent teardown = %d, want 1", state.calls)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate calls after concurrent teardown = %d, want 1", terminationCalls)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 1 || references != 1 {
		t.Fatalf("foreign ownership after one concurrent cleanup panic = %d/%d, want 1/1", owners, references)
	}

	if err := failed.Close(); err != nil {
		t.Fatalf("retry failed receiver Close: %v", err)
	}
	if state.calls != 2 {
		t.Fatalf("field Close calls after retry = %d, want 2", state.calls)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate calls after retry = %d, want exactly 1", terminationCalls)
	}
	if owners, references := declaring.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("foreign ownership after all receivers close = %d/%d, want 0/0", owners, references)
	}
	if err := declaring.Close(); err != nil {
		t.Fatalf("close declaring Context after receiver retries: %v", err)
	}
}
