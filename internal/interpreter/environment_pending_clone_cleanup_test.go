package interpreter

import (
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var (
	errPartialCloneForEnvironment = errors.New("partial clone failed")
	errPartialCloneRelease        = errors.New("partial clone Release failed")
)

type partialCloneCleanupState struct {
	attempts      int
	cloneAttempts int
	failures      int
	context       *EvaluationContext
}

type partialCloneCleanupObject struct {
	state *partialCloneCleanupState
}

func (o *partialCloneCleanupObject) Close() error {
	o.state.attempts++
	failures := o.state.failures
	if failures == 0 {
		failures = 1
	}
	if o.state.attempts <= failures {
		return errPartialCloneRelease
	}
	if o.state.attempts == failures+1 && o.state.context != nil {
		o.state.context.retainPendingHostLeaseCleanup(func() error { return nil })
	}
	return nil
}

type partialCloneCleanupSource struct {
	partial runtime.Object
}

func (o *partialCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return o.partial, errPartialCloneForEnvironment
}

func newPartialCloneCleanupSource() (*partialCloneCleanupState, runtime.Variant) {
	state := &partialCloneCleanupState{}
	return state, runtime.ObjectValue(&partialCloneCleanupSource{
		partial: &partialCloneCleanupObject{state: state},
	})
}

func TestEnvironmentDeclareRetainsFailedPartialCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	state, source := newPartialCloneCleanupSource()

	err := env.Declare("item", source, false)
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", err)
	}
	if state.attempts != 1 {
		t.Fatalf("initial partial clone Release attempts = %d, want 1", state.attempts)
	}
	if _, getErr := env.Get("item"); !errors.Is(getErr, ErrUnknownVariable) {
		t.Fatalf("failed Declare published a variable: Get error = %v, want ErrUnknownVariable", getErr)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(env.pendingCloneCleanup))
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.attempts != 2 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close retry: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(env.pendingCloneCleanup))
	}
}

func TestEnvironmentAssignmentRetainsFailedPartialCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("item", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	cell, err := env.findVariable("item")
	if err != nil {
		t.Fatal(err)
	}
	state, source := newPartialCloneCleanupSource()

	err = cell.assignValue(source, ast.SetAssignment)
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("assignment error = %v, want clone and rollback Release errors", err)
	}
	// The new value could not be fully retained. The assignment must therefore
	// leave the previous cell value and its ownership untouched.
	current, getErr := env.Get("item")
	if getErr != nil {
		t.Fatalf("read previous value after failed assignment: %v", getErr)
	}
	if got, valueErr := current.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("value after failed assignment = %v, %v; want previous value 1", current, valueErr)
	}
	if len(cell.pendingCloneCleanup) != 1 {
		t.Fatalf("variable pending clone cleanup handles = %d, want 1", len(cell.pendingCloneCleanup))
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.attempts != 2 || len(cell.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close retry: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(cell.pendingCloneCleanup))
	}
}

func TestEvaluationContextOwnsFailedCloneCleanupUntilClose(t *testing.T) {
	state, source := newPartialCloneCleanupSource()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	_, cloneErr := ctx.cloneOwnedObjectReferences(source)
	if !errors.Is(cloneErr, errPartialCloneForEnvironment) || !errors.Is(cloneErr, errPartialCloneRelease) {
		t.Fatalf("clone error = %v, want clone and rollback Release errors", cloneErr)
	}
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("context pending clone cleanup handles = %d, want 1", len(ctx.pendingCloneCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if state.attempts != 2 || len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("after context Close: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(ctx.pendingCloneCleanup))
	}
}

// getOwnedPartialCloneObject is the reference retained by Declare for the
// GetOwned fixture. Declare stores the object returned by the clone hook, so
// this type stays clonable and releasable itself: the later GetOwned snapshot
// must reach the same state counter and fail on its second attempt.
type getOwnedPartialCloneObject struct {
	state *partialCloneCleanupState
}

func (o *getOwnedPartialCloneObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneAttempts++
	if o.state.cloneAttempts == 2 {
		return &partialCloneCleanupObject{state: o.state}, errPartialCloneForEnvironment
	}
	return &getOwnedPartialCloneObject{state: o.state}, nil
}

func (o *getOwnedPartialCloneObject) Close() error {
	return (&partialCloneCleanupObject{state: o.state}).Close()
}

func TestEnvironmentGetOwnedRetainsFailedPartialCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	state := &partialCloneCleanupState{}
	if err := env.Declare("item", runtime.ObjectValue(&getOwnedPartialCloneObject{state: state}), false); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	_, err := env.GetOwned("item")
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("GetOwned error = %v, want clone and rollback Release errors", err)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(env.pendingCloneCleanup))
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.cloneAttempts != 2 || state.attempts != 3 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close: clone attempts=%d Release attempts=%d pending=%d, want 2, 3, 0", state.cloneAttempts, state.attempts, len(env.pendingCloneCleanup))
	}
}

var errPartialCloneHookPanic = errors.New("clone hook panicked")

type successfulCloneCleanupSource struct {
	state *partialCloneCleanupState
}

func (o *successfulCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return &partialCloneCleanupObject{state: o.state}, nil
}

type panicCloneCleanupSource struct{}

func (o *panicCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	panic(errPartialCloneHookPanic)
}

func TestEnvironmentDeclareRetainsRollbackCleanupAfterClonePanic(t *testing.T) {
	env := NewEnvironment()
	state := &partialCloneCleanupState{}
	value := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(&successfulCloneCleanupSource{state: state}),
		runtime.ObjectValue(&panicCloneCleanupSource{}),
	})

	err := env.Declare("items", value, false)
	if !errors.Is(err, errPartialCloneHookPanic) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone panic and rollback Release errors", err)
	}
	if state.attempts != 1 || len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("after panic rollback: Release attempts=%d pending=%d, want 1 and 1", state.attempts, len(env.pendingCloneCleanup))
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if state.attempts != 2 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("after Close: Release attempts=%d pending=%d, want 2 and 0", state.attempts, len(env.pendingCloneCleanup))
	}
}

func TestEvaluationContextRetainsEnvironmentOwnedCloneCleanupAcrossRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.projectEnvironment()
	moduleVariables := NewChildEnvironment(root)
	state, source := newPartialCloneCleanupSource()
	state.failures = 2

	if err := moduleVariables.Declare("item", source, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", err)
	}
	ctx.modules["clone-owner"] = &moduleRuntime{
		module:       &ast.Module{Name: "CloneOwner"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}

	if err := ctx.Close(); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first context Close error = %v, want pending Environment-owned clone cleanup", err)
	}
	if state.attempts != 2 {
		t.Fatalf("Release attempts after first context Close = %d, want 2", state.attempts)
	}
	if ctx.closed || ctx.modules["clone-owner"].variables != moduleVariables ||
		ctx.rootVariables != root || root.closed || !moduleVariables.closed {
		t.Fatal("context detached the Environment or its parent while clone cleanup remained pending")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 1 {
		t.Fatalf("pending Environment retry tokens=%d, want 1", got)
	}
	environmentToken := moduleVariables.contextCleanupToken
	if environmentToken == nil || environmentToken.Owner() != cleanupOwnerEnvironmentRetry || moduleVariables.contextCleanupRegistry != ctx.cleanupDependencies {
		t.Fatalf("Environment cleanup token = %#v, want attached retry token", environmentToken)
	}
	environmentTokenID := environmentToken.ID()

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if moduleVariables.contextCleanupToken != nil || moduleVariables.contextCleanupRegistry != nil || environmentToken.ID() != environmentTokenID {
		t.Fatalf("Environment token was not completed and detached after successful retry: attached=%v ID=%d want ID=%d", moduleVariables.contextCleanupToken != nil, environmentToken.ID(), environmentTokenID)
	}
	if state.attempts != 3 || !ctx.closed || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("final state: releases=%d closed=%v dependencies=%d, want 3/true/0",
			state.attempts, ctx.closed, ctx.cleanupDependencies.Pending())
	}
	// A successful Close detaches the module registry, so the module entry may
	// already be gone; only an entry that survived must have released its
	// Environment.
	if module := ctx.modules["clone-owner"]; module != nil && module.variables != nil {
		t.Fatal("successfully closed module Environment remains attached to the module registry")
	}
}

func TestEvaluationContextRetainsVariableOwnedCloneCleanupAcrossRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.projectEnvironment()
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("item", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	cell, err := moduleVariables.findVariable("item")
	if err != nil {
		t.Fatal(err)
	}
	state, source := newPartialCloneCleanupSource()
	state.failures = 2
	if err := cell.assignValue(source, ast.SetAssignment); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("assignment error = %v, want clone and rollback Release errors", err)
	}
	ctx.modules["variable-clone-owner"] = &moduleRuntime{
		module:       &ast.Module{Name: "VariableCloneOwner"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}

	if err := ctx.Close(); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first context Close error = %v, want pending variable-owned clone cleanup", err)
	}
	if state.attempts != 2 || ctx.closed || ctx.modules["variable-clone-owner"].variables != moduleVariables ||
		ctx.rootVariables != root || root.closed || !moduleVariables.closed {
		t.Fatalf("first close: releases=%d closed=%v moduleRetained=%v rootRetained=%v",
			state.attempts, ctx.closed, ctx.modules["variable-clone-owner"].variables == moduleVariables, ctx.rootVariables == root)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 1 {
		t.Fatalf("pending Environment retry tokens=%d, want 1", got)
	}
	environmentToken := moduleVariables.contextCleanupToken
	if environmentToken == nil || environmentToken.Owner() != cleanupOwnerEnvironmentRetry || moduleVariables.contextCleanupRegistry != ctx.cleanupDependencies {
		t.Fatalf("Environment cleanup token = %#v, want attached retry token", environmentToken)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if moduleVariables.contextCleanupToken != nil || moduleVariables.contextCleanupRegistry != nil {
		t.Fatal("successful Environment retry retained its context cleanup token")
	}
	if state.attempts != 3 || !ctx.closed || ctx.cleanupDependencies.Pending() != 0 ||
		len(cell.pendingCloneCleanup) != 0 {
		t.Fatalf("final state: releases=%d closed=%v dependencies=%d variableQueue=%d, want 3/true/0/0",
			state.attempts, ctx.closed, ctx.cleanupDependencies.Pending(), len(cell.pendingCloneCleanup))
	}
}


func TestEnvironmentCleanupTokenCannotBeReusedAcrossContexts(t *testing.T) {
	first := NewEvaluationContext(semantic.ModuleOptions{})
	second := NewEvaluationContext(semantic.ModuleOptions{})
	environment := NewEnvironment()
	state, source := newPartialCloneCleanupSource()
	state.failures = 2
	if err := environment.Declare("item", source, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", err)
	}

	if err := first.closeTrackedEnvironment(environment); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first context close = %v, want pending clone rollback", err)
	}
	token := environment.contextCleanupToken
	if token == nil || environment.contextCleanupRegistry != first.cleanupDependencies {
		t.Fatal("first context did not attach its token and registry to the Environment")
	}

	if err := second.closeTrackedEnvironment(environment); !errors.Is(err, ErrCleanupDependencyOwnerMismatch) {
		t.Fatalf("second context close = %v, want cross-context token ownership rejection", err)
	}
	if environment.contextCleanupToken != token || environment.contextCleanupRegistry != first.cleanupDependencies {
		t.Fatal("rejected cross-context close changed the original Environment token")
	}

	if err := first.closeTrackedEnvironment(environment); err != nil {
		t.Fatalf("first context retry: %v", err)
	}
	if environment.contextCleanupToken != nil || environment.contextCleanupRegistry != nil ||
		first.cleanupDependencies.Pending() != 0 || second.cleanupDependencies.Pending() != 0 {
		t.Fatal("successful owner-context retry did not complete and detach Environment cleanup state")
	}
}


func TestChildEnvironmentCloneRollbackKeepsContextTokenAcrossRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	parent := ctx.projectEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}
	state, source := newPartialCloneCleanupSource()
	state.failures = 2
	if err := child.Declare("item", source, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", err)
	}

	if err := ctx.closeTrackedEnvironment(child); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first tracked child close = %v, want pending clone rollback", err)
	}
	if state.attempts != 2 || child.closeComplete.Load() {
		t.Fatalf("first close: Release attempts=%d child complete=%v, want 2/false", state.attempts, child.closeComplete.Load())
	}
	token := child.contextCleanupToken
	if token == nil || child.contextCleanupRegistry != ctx.cleanupDependencies {
		t.Fatal("context did not attach its cleanup token to the child Environment")
	}
	tokenID := token.ID()
	if tokenID == 0 || token.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("child token after failed Close = ID %d owner %q, want nonzero/%q",
			tokenID, token.Owner(), cleanupOwnerEnvironmentRetry)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 1 {
		t.Fatalf("context retry dependency count=%d, want 1", got)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup registry invariant after failed child Close: %v", err)
	}

	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close while child clone rollback is pending = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closeComplete.Load() {
		t.Fatal("parent completed while child clone rollback remained pending")
	}

	if err := ctx.closeTrackedEnvironment(child); err != nil {
		t.Fatalf("retry tracked child Close: %v", err)
	}
	if child.contextCleanupToken != nil || child.contextCleanupRegistry != nil {
		t.Fatal("successful child retry retained its context cleanup token")
	}
	if token.ID() != tokenID || token.Owner() != "" {
		t.Fatalf("completed token identity/owner = %d/%q, want %d/empty", token.ID(), token.Owner(), tokenID)
	}
	if state.attempts != 3 || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("successful retry: Release attempts=%d pending dependencies=%d, want 3/0",
			state.attempts, ctx.cleanupDependencies.Pending())
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup registry invariant after successful child retry: %v", err)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("parent Close after child completion: %v", err)
	}
	if !child.closeComplete.Load() || !parent.closeComplete.Load() {
		t.Fatal("child and parent must complete after clone rollback token is discharged")
	}
}


type environmentCompositeRollbackState struct {
	retains int
	order   []string
	closes  map[string]int
}

type environmentCompositeRollbackLease struct {
	state *environmentCompositeRollbackState
	name  string
	fail  bool
}

func (lease *environmentCompositeRollbackLease) Close() error {
	lease.state.closes[lease.name]++
	lease.state.order = append(lease.state.order, lease.name)
	if lease.fail && lease.state.closes[lease.name] == 1 {
		return errPartialCloneRelease
	}
	return nil
}

type environmentCompositeRollbackObject struct {
	state       *environmentCompositeRollbackState
	name        string
	failRetain  bool
	failRelease bool
}

func (object *environmentCompositeRollbackObject) RetainObjectReferenceFor(*runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	object.state.retains++
	lease := &environmentCompositeRollbackLease{state: object.state, name: object.name, fail: object.failRelease}
	if object.failRetain {
		// A non-nil lease returned alongside an error is still an acquired
		// resource and must be included in the transaction rollback.
		return lease, errPartialCloneForEnvironment
	}
	return lease, nil
}

func TestEnvironmentDeclareCompositePartialRetainRollsBackInReverseAndRetries(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCompositeRollbackState{closes: make(map[string]int)}
	first := &environmentCompositeRollbackObject{state: state, name: "first"}
	second := &environmentCompositeRollbackObject{
		state:       state,
		name:        "second",
		failRetain:  true,
		failRelease: true,
	}
	value := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(first),
		runtime.ObjectValue(second),
	})

	err := env.Declare("items", value, false)
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want retain and rollback Release errors", err)
	}
	if state.retains != 2 {
		t.Fatalf("retain calls = %d, want 2", state.retains)
	}
	if want := []string{"second", "first"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("initial rollback order = %v, want %v", state.order, want)
	}
	if state.closes["first"] != 1 || state.closes["second"] != 1 {
		t.Fatalf("initial rollback close counts = %#v, want first=1 second=1", state.closes)
	}
	if _, getErr := env.Get("items"); !errors.Is(getErr, ErrUnknownVariable) {
		t.Fatalf("failed composite Declare published a variable: %v", getErr)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(env.pendingCloneCleanup))
	}
	ownerToken := env.objectReferenceOwnerToken()
	if handles, references := ownerToken.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("owner-token rollback registry = (%d, %d), want (1, 1)", handles, references)
	}
	if _, active := ownerToken.Status(); active != 1 {
		t.Fatalf("owner-token active leases after failed rollback = %d, want 1", active)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close retry: %v", err)
	}
	if want := []string{"second", "first", "second"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("rollback order after Environment retry = %v, want %v", state.order, want)
	}
	if state.closes["first"] != 1 || state.closes["second"] != 2 {
		t.Fatalf("final rollback close counts = %#v, want first=1 second=2", state.closes)
	}
	if len(env.pendingCloneCleanup) != 0 || !env.closeComplete.Load() {
		t.Fatalf("final Environment state: pending=%d closeComplete=%v, want 0/true", len(env.pendingCloneCleanup), env.closeComplete.Load())
	}
	if handles, references := ownerToken.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("owner-token registry after Environment retry = (%d, %d), want (0, 0)", handles, references)
	}
	if _, active := ownerToken.Status(); active != 0 {
		t.Fatalf("owner-token active leases after Environment retry = %d, want 0", active)
	}
	select {
	case <-ownerToken.AcquisitionsDone():
	default:
		t.Fatal("owner-token acquisition drain did not close during Environment teardown")
	}
	select {
	case <-ownerToken.Done():
	default:
		t.Fatal("owner-token full drain did not close after Environment cleanup")
	}
}


func TestEvaluationContextAndEnvironmentShareCloneRollbackHandleWithoutDoubleRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	state, source := newPartialCloneCleanupSource()

	// The Environment is the operation owner, so its queue must retain the
	// failed rollback handle. The Context also retains the same handle to keep
	// its cross-phase dependency graph aware of the outstanding cleanup.
	err := root.Declare("shared", source, false)
	if !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("Environment Declare error = %v, want clone and rollback Release errors", err)
	}
	if len(root.pendingCloneCleanup) != 1 {
		t.Fatalf("Environment pending handles = %d, want 1", len(root.pendingCloneCleanup))
	}
	pending := root.pendingCloneCleanup[0]
	ownerToken := root.objectReferenceOwnerToken()
	if handles, references := ownerToken.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("Environment owner-token registry = (%d, %d), want (1, 1)", handles, references)
	}
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 1 || ctx.pendingCloneCleanup[0].cleanup != pending {
		t.Fatal("Context did not retain the exact Environment rollback handle")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close: %v", err)
	}
	if state.attempts != 2 {
		t.Fatalf("Host Release attempts = %d, want 2 (initial rollback plus one successful retry)", state.attempts)
	}
	if len(ctx.pendingCloneCleanup) != 0 || len(root.pendingCloneCleanup) != 0 {
		t.Fatalf("pending queues after Close: Context=%d Environment=%d, want 0/0",
			len(ctx.pendingCloneCleanup), len(root.pendingCloneCleanup))
	}
	if handles, references := ownerToken.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("owner-token registry after Context Close = (%d, %d), want (0, 0)", handles, references)
	}
	select {
	case <-ownerToken.Done():
	default:
		t.Fatal("owner token did not drain after Context and Environment teardown")
	}
	if !ctx.closed || !root.closeComplete.Load() {
		t.Fatalf("final lifecycle state: Context closed=%v Environment complete=%v, want true/true",
			ctx.closed, root.closeComplete.Load())
	}
}


type childSharedCloneRollbackState struct {
	context  *EvaluationContext
	pending  *runtime.PendingObjectReferenceCleanup
	attempts int
}

type childSharedCloneRollbackLease struct {
	state *childSharedCloneRollbackState
}

func (lease *childSharedCloneRollbackLease) Close() error {
	lease.state.attempts++
	if lease.state.attempts == 2 {
		// Re-enter the Context queue while its detached batch is active.
		// The exact handle must be deduplicated and retain its original token.
		lease.state.context.retainPendingCloneCleanup(lease.state.pending)
		return errPartialCloneRelease
	}
	if lease.state.attempts == 1 {
		return errPartialCloneRelease
	}
	return nil
}

type childSharedCloneRollbackObject struct {
	state *childSharedCloneRollbackState
}

func (object *childSharedCloneRollbackObject) RetainObjectReferenceFor(*runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	return &childSharedCloneRollbackLease{state: object.state}, errPartialCloneForEnvironment
}

func TestChildEnvironmentSharedCloneRollbackHandleSurvivesContextRetryAndReentrantHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	parent := ctx.projectEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}
	state := &childSharedCloneRollbackState{context: ctx}
	value := runtime.Array([]runtime.Variant{runtime.ObjectValue(&childSharedCloneRollbackObject{state: state})})
	if err := child.Declare("nested", value, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("child Declare error = %v, want retain and rollback Release errors", err)
	}
	if len(child.pendingCloneCleanup) != 1 {
		t.Fatalf("child pending clone handles = %d, want 1", len(child.pendingCloneCleanup))
	}
	state.pending = child.pendingCloneCleanup[0]
	ctx.retainPendingCloneCleanup(state.pending)
	if len(ctx.pendingCloneCleanup) != 1 || ctx.pendingCloneCleanup[0].cleanup != state.pending {
		t.Fatal("Context did not retain the child's exact rollback handle")
	}
	contextToken := ctx.pendingCloneCleanup[0].token
	if contextToken == nil || contextToken.Owner() != cleanupOwnerCloneRollback {
		t.Fatalf("Context clone cleanup token = %#v, want %q", contextToken, cleanupOwnerCloneRollback)
	}
	contextTokenID := contextToken.ID()
	childOwner := child.objectReferenceOwnerToken()
	if handles, references := childOwner.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("child Owner Token registry = (%d, %d), want (1, 1)", handles, references)
	}

	ctx.modules["sharedclonechild"] = &moduleRuntime{
		module:       &ast.Module{Name: "SharedCloneChild"},
		variables:    child,
		staticLocals: make(map[string]*Environment),
	}
	if err := ctx.Close(); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first Context Close = %v, want transient clone rollback failure", err)
	}
	if state.attempts != 2 {
		t.Fatalf("Release attempts after first Context Close = %d, want 2", state.attempts)
	}
	if len(ctx.pendingCloneCleanup) != 1 || ctx.pendingCloneCleanup[0].cleanup != state.pending {
		t.Fatal("reentrant callback duplicated, lost, or replaced the shared cleanup handle")
	}
	if ctx.pendingCloneCleanup[0].token != contextToken || contextToken.ID() != contextTokenID ||
		contextToken.Owner() != cleanupOwnerCloneRollback {
		t.Fatal("reentrant callback changed Context cleanup token identity or owner")
	}
	if child.closeComplete.Load() || parent.closeComplete.Load() || ctx.closed {
		t.Fatal("child/parent/context teardown advanced while shared clone rollback remained pending")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 1 {
		t.Fatalf("Context clone rollback dependency count = %d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context Close should retry rollback then close child and parent: %v", err)
	}
	if state.attempts != 3 {
		t.Fatalf("final Host Release attempts = %d, want 3 (initial, failed retry, successful retry)", state.attempts)
	}
	if len(ctx.pendingCloneCleanup) != 0 || len(child.pendingCloneCleanup) != 0 {
		t.Fatalf("final queues: Context=%d child=%d, want 0/0", len(ctx.pendingCloneCleanup), len(child.pendingCloneCleanup))
	}
	if handles, references := childOwner.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("child Owner Token registry after teardown = (%d, %d), want (0, 0)", handles, references)
	}
	if !child.closeComplete.Load() || !parent.closeComplete.Load() || !ctx.closed {
		t.Fatalf("final lifecycle: child=%v parent=%v context=%v, want true/true/true",
			child.closeComplete.Load(), parent.closeComplete.Load(), ctx.closed)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 0 {
		t.Fatalf("Context clone rollback dependencies after completion = %d, want 0", got)
	}
}


type environmentCloneBatchReentryState struct {
	env          *Environment
	first        *runtime.PendingObjectReferenceCleanup
	secondErr    error
	attempts     int
	callbackRuns int
}

type environmentCloneBatchReentryObject struct {
	state *environmentCloneBatchReentryState
}

func (object *environmentCloneBatchReentryObject) Close() error {
	object.state.attempts++
	if object.state.attempts == 1 {
		return errPartialCloneRelease
	}
	if object.state.callbackRuns == 0 {
		object.state.callbackRuns++
		// Re-register the active handle and append a distinct new obligation
		// while Environment.Close is processing a detached clone batch.
		object.state.env.retainPendingCloneCleanup(object.state.first)
		object.state.env.retainPendingCloneCleanup(object.state.secondErr)
	}
	return nil
}

type environmentCloneBatchReentrySource struct {
	state *environmentCloneBatchReentryState
}

func (source *environmentCloneBatchReentrySource) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentCloneBatchReentryObject{state: source.state}, errPartialCloneForEnvironment
}

func TestEnvironmentCloneCleanupDetachedBatchPreservesReentrantSameAndNewHandles(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCloneBatchReentryState{env: env}
	firstSource := runtime.ObjectValue(&environmentCloneBatchReentrySource{state: state})
	if err := env.Declare("first", firstSource, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first Declare error = %v, want clone and rollback Release errors", err)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("initial Environment queue length = %d, want 1", len(env.pendingCloneCleanup))
	}
	state.first = env.pendingCloneCleanup[0]

	// Produce a second independent retry handle under a separate owner token.
	// It is transferred only from the first handle's Release callback, after
	// Environment.Close has detached its original queue batch.
	secondOwner := runtime.NewObjectReferenceOwnerToken()
	secondState, secondSource := newPartialCloneCleanupSource()
	_, state.secondErr = runtime.CloneOwnedObjectReferencesFor(secondSource, secondOwner)
	if !errors.Is(state.secondErr, errPartialCloneForEnvironment) ||
		!errors.Is(state.secondErr, errPartialCloneRelease) {
		t.Fatalf("second clone error = %v, want clone and rollback Release errors", state.secondErr)
	}
	secondOwner.CloseAdmission()
	if secondState.attempts != 1 {
		t.Fatalf("second handle initial Release attempts = %d, want 1", secondState.attempts)
	}

	firstSet := env.pendingCloneCleanupSet
	if len(firstSet) != 1 {
		t.Fatalf("initial deduplication set size = %d, want 1", len(firstSet))
	}
	if err := env.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first Environment Close = %v, want ErrEnvironmentCleanupPending for callback-transferred work", err)
	}
	if state.attempts != 2 || state.callbackRuns != 1 {
		t.Fatalf("first handle attempts=%d callback runs=%d, want 2 and 1", state.attempts, state.callbackRuns)
	}
	if len(env.pendingCloneCleanup) != 1 || env.pendingCloneCleanup[0] == state.first {
		t.Fatalf("live queue after detached batch = %#v, want only the distinct second handle", env.pendingCloneCleanup)
	}
	if _, exists := env.pendingCloneCleanupSet[state.first]; exists {
		t.Fatal("completed first handle remained in the Environment deduplication set")
	}
	if _, exists := env.pendingCloneCleanupSet[env.pendingCloneCleanup[0]]; !exists {
		t.Fatal("new second handle is missing from the Environment deduplication set")
	}
	if secondState.attempts != 1 {
		t.Fatalf("new second handle was retried in the same detached batch: attempts=%d, want 1", secondState.attempts)
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment marked closed while callback-transferred second handle is pending")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("second Environment Close: %v", err)
	}
	if state.attempts != 2 || secondState.attempts != 2 {
		t.Fatalf("final Release attempts: first=%d second=%d, want 2/2", state.attempts, secondState.attempts)
	}
	if len(env.pendingCloneCleanup) != 0 || len(env.pendingCloneCleanupSet) != 0 {
		t.Fatalf("final Environment queue/set sizes = %d/%d, want 0/0",
			len(env.pendingCloneCleanup), len(env.pendingCloneCleanupSet))
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete after the reentrant second handle was retried")
	}
	select {
	case <-secondOwner.Done():
	default:
		t.Fatal("second owner token did not drain after its transferred cleanup handle completed")
	}
}


func TestEnvironmentPendingCloneCleanupConcurrentRetentionDeduplicatesHandle(t *testing.T) {
	env := NewEnvironment()
	owner := runtime.NewObjectReferenceOwnerToken()
	state, source := newPartialCloneCleanupSource()
	_, cloneErr := runtime.CloneOwnedObjectReferencesFor(source, owner)
	if !errors.Is(cloneErr, errPartialCloneForEnvironment) ||
		!errors.Is(cloneErr, errPartialCloneRelease) {
		t.Fatalf("clone error = %v, want clone and rollback Release errors", cloneErr)
	}
	owner.CloseAdmission()
	if state.attempts != 1 {
		t.Fatalf("initial Release attempts = %d, want 1", state.attempts)
	}

	const contenders = 64
	start := make(chan struct{})
	var workers sync.WaitGroup
	workers.Add(contenders)
	for i := 0; i < contenders; i++ {
		go func() {
			defer workers.Done()
			<-start
			env.retainPendingCloneCleanup(cloneErr)
		}()
	}
	close(start)
	workers.Wait()

	env.pendingCloneCleanupMu.Lock()
	queueCount := len(env.pendingCloneCleanup)
	setCount := len(env.pendingCloneCleanupSet)
	env.pendingCloneCleanupMu.Unlock()
	if queueCount != 1 || setCount != 1 {
		t.Fatalf("concurrent retention queue/set sizes = %d/%d, want 1/1", queueCount, setCount)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close retry: %v", err)
	}
	if state.attempts != 2 {
		t.Fatalf("Release attempts after Close = %d, want 2", state.attempts)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("pending clone cleanup count after Close = %d, want 0", got)
	}
	select {
	case <-owner.Done():
	default:
		t.Fatal("owner token did not drain after cleanup retry")
	}
}


type blockingEnvironmentCloneCleanupState struct {
	started chan struct{}
	release chan struct{}
	attempts int
}

type blockingEnvironmentCloneCleanupObject struct {
	state *blockingEnvironmentCloneCleanupState
}

func (object *blockingEnvironmentCloneCleanupObject) Close() error {
	object.state.attempts++
	// The first attempt is the rollback performed by the initial clone, which
	// runs on the test goroutine before the channels can be observed. Only the
	// Environment.Close retry blocks, so the test can transfer a second
	// cleanup batch while this Release callback is still in flight.
	if object.state.attempts == 1 {
		return errPartialCloneRelease
	}
	if object.state.attempts == 2 {
		close(object.state.started)
		<-object.state.release
		return errPartialCloneRelease
	}
	return nil
}

type blockingEnvironmentCloneCleanupSource struct {
	state *blockingEnvironmentCloneCleanupState
}

func (source *blockingEnvironmentCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return &blockingEnvironmentCloneCleanupObject{state: source.state}, errPartialCloneForEnvironment
}

func TestEnvironmentCloneCleanupRetentionDuringDetachedRetryPreservesBothBatches(t *testing.T) {
	env := NewEnvironment()
	firstState := &blockingEnvironmentCloneCleanupState{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	firstOwner := runtime.NewObjectReferenceOwnerToken()
	_, firstErr := runtime.CloneOwnedObjectReferencesFor(
		runtime.ObjectValue(&blockingEnvironmentCloneCleanupSource{state: firstState}),
		firstOwner,
	)
	if !errors.Is(firstErr, errPartialCloneForEnvironment) ||
		!errors.Is(firstErr, errPartialCloneRelease) {
		t.Fatalf("first clone error = %v, want clone and rollback Release errors", firstErr)
	}
	firstOwner.CloseAdmission()
	env.retainPendingCloneCleanup(firstErr)

	secondOwner := runtime.NewObjectReferenceOwnerToken()
	secondState, secondSource := newPartialCloneCleanupSource()
	_, secondErr := runtime.CloneOwnedObjectReferencesFor(secondSource, secondOwner)
	if !errors.Is(secondErr, errPartialCloneForEnvironment) ||
		!errors.Is(secondErr, errPartialCloneRelease) {
		t.Fatalf("second clone error = %v, want clone and rollback Release errors", secondErr)
	}
	secondOwner.CloseAdmission()

	closeResult := make(chan error, 1)
	go func() {
		closeResult <- env.Close()
	}()
	<-firstState.started

	// The first batch is detached and its Release callback is blocked. A
	// concurrent reader can still transfer a new cleanup obligation safely.
	env.retainPendingCloneCleanup(secondErr)
	close(firstState.release)
	if err := <-closeResult; !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first Close = %v, want pending callback-era cleanup", err)
	}
	var firstPending, secondPending *runtime.PendingObjectReferenceCleanup
	_ = errors.As(firstErr, &firstPending)
	_ = errors.As(secondErr, &secondPending)
	env.pendingCloneCleanupMu.Lock()
	queueCount := len(env.pendingCloneCleanup)
	firstStillTracked := false
	secondStillTracked := false
	for _, cleanup := range env.pendingCloneCleanup {
		if cleanup == firstPending {
			firstStillTracked = true
		}
		if cleanup == secondPending {
			secondStillTracked = true
		}
	}
	env.pendingCloneCleanupMu.Unlock()
	if queueCount != 2 || !firstStillTracked || !secondStillTracked {
		t.Fatalf("merged retry queue count=%d first=%v second=%v, want both handles retained", queueCount, firstStillTracked, secondStillTracked)
	}
	if firstState.attempts != 2 || secondState.attempts != 1 {
		t.Fatalf("first-pass Release attempts=%d/%d, want 2/1 (rollback plus one blocked retry, then untried handoff)",
			firstState.attempts, secondState.attempts)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if firstState.attempts != 3 || secondState.attempts != 2 {
		t.Fatalf("final Release attempts=%d/%d, want 3/2", firstState.attempts, secondState.attempts)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("pending cleanup count after retry = %d, want 0", got)
	}
	select {
	case <-firstOwner.Done():
	default:
		t.Fatal("first owner token did not drain")
	}
	select {
	case <-secondOwner.Done():
	default:
		t.Fatal("second owner token did not drain")
	}
}


func TestEnvironmentPendingCloneCleanupConcurrentDistinctHandles(t *testing.T) {
	env := NewEnvironment()
	const handles = 32
	type retained struct {
		state *partialCloneCleanupState
		owner *runtime.ObjectReferenceOwnerToken
		err error
	}
	items := make([]retained, handles)
	for i := range items {
		owner := runtime.NewObjectReferenceOwnerToken()
		state, source := newPartialCloneCleanupSource()
		_, err := runtime.CloneOwnedObjectReferencesFor(source, owner)
		if !errors.Is(err, errPartialCloneForEnvironment) ||
			!errors.Is(err, errPartialCloneRelease) {
			t.Fatalf("handle %d clone error = %v, want clone and rollback Release errors", i, err)
		}
		owner.CloseAdmission()
		if state.attempts != 1 {
			t.Fatalf("handle %d initial Release attempts = %d, want 1", i, state.attempts)
		}
		items[i] = retained{state: state, owner: owner, err: err}
	}

	start := make(chan struct{})
	var workers sync.WaitGroup
	workers.Add(handles)
	for i := range items {
		item := items[i]
		go func() {
			defer workers.Done()
			<-start
			env.retainPendingCloneCleanup(item.err)
		}()
	}
	close(start)
	workers.Wait()

	env.pendingCloneCleanupMu.Lock()
	queueCount := len(env.pendingCloneCleanup)
	setCount := len(env.pendingCloneCleanupSet)
	env.pendingCloneCleanupMu.Unlock()
	if queueCount != handles || setCount != handles {
		t.Fatalf("distinct concurrent retention queue/set sizes = %d/%d, want %d/%d",
			queueCount, setCount, handles, handles)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close: %v", err)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("pending cleanup count after Close = %d, want 0", got)
	}
	for i, item := range items {
		if item.state.attempts != 2 {
			t.Errorf("handle %d Release attempts = %d, want 2", i, item.state.attempts)
		}
		select {
		case <-item.owner.Done():
		default:
			t.Errorf("handle %d owner token did not drain", i)
		}
	}
}


func TestEnvironmentDoesNotRequeueCompletedCloneCleanupFromStaleError(t *testing.T) {
	env := NewEnvironment()
	state, source := newPartialCloneCleanupSource()
	cloneErr := env.Declare("item", source, false)
	if !errors.Is(cloneErr, errPartialCloneForEnvironment) || !errors.Is(cloneErr, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", cloneErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("Declare error %T (%v) does not retain pending cleanup handle", cloneErr, cloneErr)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("pending status after Close = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}
	if state.attempts != 2 {
		t.Fatalf("Release attempts after completion = %d, want 2", state.attempts)
	}

	// The original error can outlive its queue entry and be observed by a
	// second cleanup owner. That stale handoff must not resurrect completed work.
	env.retainPendingCloneCleanup(cloneErr)
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("completed cleanup was requeued from stale error: pending=%d, want 0", got)
	}
	if len(env.pendingCloneCleanupSet) != 0 {
		t.Fatalf("completed cleanup remains in deduplication set: %d entries", len(env.pendingCloneCleanupSet))
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Close after stale handoff: %v", err)
	}
	if state.attempts != 2 {
		t.Fatalf("stale handoff repeated Release: attempts=%d, want 2", state.attempts)
	}
}


func TestEnvironmentRejectsCompletedCloneCleanupTransferredAcrossOwners(t *testing.T) {
	firstOwner := NewEnvironment()
	secondOwner := NewEnvironment()
	state, source := newPartialCloneCleanupSource()
	cloneErr := firstOwner.Declare("item", source, false)
	if !errors.Is(cloneErr, errPartialCloneForEnvironment) || !errors.Is(cloneErr, errPartialCloneRelease) {
		t.Fatalf("Declare error = %v, want clone and rollback Release errors", cloneErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("Declare error %T (%v) does not contain pending cleanup", cloneErr, cloneErr)
	}

	if err := firstOwner.Close(); err != nil {
		t.Fatalf("first owner Close: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("pending status after first owner Close = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}

	// A propagated error can be observed by a different lifecycle owner after
	// the original owner has already discharged the shared cleanup handle.
	secondOwner.retainPendingCloneCleanup(cloneErr)
	if got := secondOwner.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("second owner accepted completed cleanup: pending=%d, want 0", got)
	}
	if len(secondOwner.pendingCloneCleanupSet) != 0 {
		t.Fatalf("second owner recorded completed cleanup in deduplication set: %d", len(secondOwner.pendingCloneCleanupSet))
	}
	if err := secondOwner.Close(); err != nil {
		t.Fatalf("second owner Close: %v", err)
	}
	if state.attempts != 2 {
		t.Fatalf("shared cleanup Release attempts = %d, want exactly 2", state.attempts)
	}
}


func TestEvaluationContextMultipleChildCloneRollbacksGateSharedParentAcrossRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	if root == nil {
		t.Fatal("EvaluationContext root Environment is nil")
	}

	firstEnvironment := NewChildEnvironment(root)
	secondEnvironment := NewChildEnvironment(root)
	firstState, firstSource := newPartialCloneCleanupSource()
	secondState, secondSource := newPartialCloneCleanupSource()
	firstState.failures = 2
	secondState.failures = 3

	if err := firstEnvironment.Declare("partial", firstSource, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("first child Declare error = %v, want clone and rollback Release errors", err)
	}
	if err := secondEnvironment.Declare("partial", secondSource, false); !errors.Is(err, errPartialCloneForEnvironment) ||
		!errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("second child Declare error = %v, want clone and rollback Release errors", err)
	}

	ctx.modules["clone-child-first"] = &moduleRuntime{
		module: &ast.Module{Name: "CloneChildFirst"}, variables: firstEnvironment,
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["clone-child-second"] = &moduleRuntime{
		module: &ast.Module{Name: "CloneChildSecond"}, variables: secondEnvironment,
		staticLocals: make(map[string]*Environment),
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first context Close should retain both child Clone Rollback failures")
	}
	firstToken := firstEnvironment.contextCleanupToken
	secondToken := secondEnvironment.contextCleanupToken
	rootToken := root.contextCleanupToken
	if firstToken == nil || secondToken == nil || rootToken == nil {
		t.Fatalf("cleanup tokens missing after first Close: first=%v second=%v root=%v",
			firstToken != nil, secondToken != nil, rootToken != nil)
	}
	if firstToken.Owner() != cleanupOwnerEnvironmentRetry || secondToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("child retry owners = %q/%q, want both retry owner", firstToken.Owner(), secondToken.Owner())
	}
	if ctx.cleanupDependencies.Pending() != 3 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 2 {
		t.Fatalf("first-pass dependency ledger: pending=%d retry=%d, want 3/2",
			ctx.cleanupDependencies.Pending(), ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry))
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("dependency ledger after first Close: %v", err)
	}

	// On the next pass, the first child succeeds while the second still fails.
	// The shared root must remain alive until the slower sibling is discharged.
	if err := ctx.Close(); !errors.Is(err, errPartialCloneRelease) {
		t.Fatalf("second context Close error = %v, want remaining second-child rollback failure", err)
	}
	if firstState.attempts != 3 || secondState.attempts != 3 {
		t.Fatalf("second-pass Release attempts = %d/%d, want 3/3", firstState.attempts, secondState.attempts)
	}
	if firstEnvironment.contextCleanupToken != nil || firstToken.Owner() != "" {
		t.Fatal("successfully closed first child retained its cleanup token")
	}
	if secondEnvironment.contextCleanupToken != secondToken || secondToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatal("still-failing second child lost or changed its retry token")
	}
	if firstEnvironment.closeComplete.Load() == false || secondEnvironment.closeComplete.Load() {
		t.Fatalf("child completion after mixed retry: first=%v second=%v, want true/false",
			firstEnvironment.closeComplete.Load(), secondEnvironment.closeComplete.Load())
	}
	if root.closeComplete.Load() || root.contextCleanupToken != rootToken {
		t.Fatal("shared parent completed or lost its token while second child remained pending")
	}
	if ctx.cleanupDependencies.Pending() != 2 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 1 {
		t.Fatalf("mixed-retry dependency ledger: pending=%d retry=%d, want 2/1",
			ctx.cleanupDependencies.Pending(), ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry))
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("dependency ledger after mixed retry: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("final context Close after both child retries: %v", err)
	}
	if secondState.attempts != 4 || !secondEnvironment.closeComplete.Load() ||
		!root.closeComplete.Load() || !ctx.closed {
		t.Fatalf("final teardown: second Releases=%d child=%v root=%v context=%v, want 4/true/true/true",
			secondState.attempts, secondEnvironment.closeComplete.Load(), root.closeComplete.Load(), ctx.closed)
	}
	if secondEnvironment.contextCleanupToken != nil || secondToken.Owner() != "" ||
		root.contextCleanupToken != nil || rootToken.Owner() != "" ||
		ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("final cleanup ledger: child=%q root=%q pending=%d, want empty/empty/0",
			secondToken.Owner(), rootToken.Owner(), ctx.cleanupDependencies.Pending())
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("final dependency ledger: %v", err)
	}
}


var errEnvironmentCloneCleanupReentryPanic = errors.New("environment clone cleanup reentry panic")

type environmentCloneBatchPanicState struct {
	env          *Environment
	first        *runtime.PendingObjectReferenceCleanup
	thirdErr     error
	attempts     int
	callbackRuns int
}

type environmentCloneBatchPanicObject struct {
	state *environmentCloneBatchPanicState
}

func (object *environmentCloneBatchPanicObject) Close() error {
	state := object.state
	state.attempts++
	if state.attempts == 1 {
		return errPartialCloneRelease
	}
	if state.attempts == 2 {
		state.callbackRuns++
		// The active handle is still in the deduplication set even though its
		// queue entry is detached. Re-registering it must be a no-op, while a
		// distinct handle is appended to the live queue before this callback
		// panics.
		state.env.retainPendingCloneCleanup(state.first)
		state.env.retainPendingCloneCleanup(state.thirdErr)
		panic(errEnvironmentCloneCleanupReentryPanic)
	}
	return nil
}

type environmentCloneBatchPanicSource struct {
	state *environmentCloneBatchPanicState
}

func (source *environmentCloneBatchPanicSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentCloneBatchPanicObject{state: source.state}, errPartialCloneForEnvironment
}

func TestEnvironmentCloneCleanupDetachedBatchReconcilesAfterReentrantPanic(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCloneBatchPanicState{env: env}
	firstErr := env.Declare("first", runtime.ObjectValue(&environmentCloneBatchPanicSource{state: state}), false)
	if !errors.Is(firstErr, errPartialCloneForEnvironment) || !errors.Is(firstErr, errPartialCloneRelease) {
		t.Fatalf("first Declare error = %v, want clone and rollback Release errors", firstErr)
	}
	if len(env.pendingCloneCleanup) != 1 {
		t.Fatalf("initial queue length = %d, want 1", len(env.pendingCloneCleanup))
	}
	state.first = env.pendingCloneCleanup[0]

	// Keep a second, older-than-callback handle in the detached batch. It
	// fails once during Close so the restoration order is observable.
	secondOwner := runtime.NewObjectReferenceOwnerToken()
	secondState, secondSource := newPartialCloneCleanupSource()
	secondState.failures = 2
	_, secondErr := runtime.CloneOwnedObjectReferencesFor(secondSource, secondOwner)
	if !errors.Is(secondErr, errPartialCloneForEnvironment) || !errors.Is(secondErr, errPartialCloneRelease) {
		t.Fatalf("second clone error = %v, want clone and rollback Release errors", secondErr)
	}
	secondOwner.CloseAdmission()
	var second *runtime.PendingObjectReferenceCleanup
	if !errors.As(secondErr, &second) || second == nil {
		t.Fatalf("second clone error %T (%v) has no pending handle", secondErr, secondErr)
	}
	env.retainPendingCloneCleanup(secondErr)

	thirdOwner := runtime.NewObjectReferenceOwnerToken()
	thirdState, thirdSource := newPartialCloneCleanupSource()
	_, state.thirdErr = runtime.CloneOwnedObjectReferencesFor(thirdSource, thirdOwner)
	if !errors.Is(state.thirdErr, errPartialCloneForEnvironment) || !errors.Is(state.thirdErr, errPartialCloneRelease) {
		t.Fatalf("third clone error = %v, want clone and rollback Release errors", state.thirdErr)
	}
	thirdOwner.CloseAdmission()

	if len(env.pendingCloneCleanup) != 2 {
		t.Fatalf("initial detached batch size = %d, want 2", len(env.pendingCloneCleanup))
	}
	if err := env.Close(); err == nil || !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first Close error = %v, want pending cleanup and recovered callback panic", err)
	}
	if state.attempts != 2 || state.callbackRuns != 1 {
		t.Fatalf("panicking callback attempts/runs = %d/%d, want 2/1", state.attempts, state.callbackRuns)
	}
	if secondState.attempts != 2 || thirdState.attempts != 1 {
		t.Fatalf("other Release attempts after first Close = second:%d third:%d, want 2/1",
			secondState.attempts, thirdState.attempts)
	}

	var first *runtime.PendingObjectReferenceCleanup
	if !errors.As(firstErr, &first) || first == nil {
		t.Fatalf("first clone error %T (%v) has no pending handle", firstErr, firstErr)
	}
	if len(env.pendingCloneCleanup) != 3 {
		t.Fatalf("restored queue length = %d, want 3", len(env.pendingCloneCleanup))
	}
	wantOrder := []*runtime.PendingObjectReferenceCleanup{first, second, func() *runtime.PendingObjectReferenceCleanup {
		var pending *runtime.PendingObjectReferenceCleanup
		if !errors.As(state.thirdErr, &pending) {
			t.Fatal("third clone error has no pending handle")
		}
		return pending
	}()}
	for i, want := range wantOrder {
		if env.pendingCloneCleanup[i] != want {
			t.Fatalf("restored queue[%d] = %p, want FIFO handle %p", i, env.pendingCloneCleanup[i], want)
		}
		if _, exists := env.pendingCloneCleanupSet[want]; !exists {
			t.Fatalf("restored handle %d is missing from deduplication set", i)
		}
	}
	if len(env.pendingCloneCleanupSet) != len(wantOrder) {
		t.Fatalf("restored deduplication set size = %d, want %d", len(env.pendingCloneCleanupSet), len(wantOrder))
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment completed while panic-recovered and callback-enqueued cleanup remains")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("second Close after recovered callback panic: %v", err)
	}
	if state.attempts != 3 || secondState.attempts != 3 || thirdState.attempts != 2 {
		t.Fatalf("final Release attempts first/second/third = %d/%d/%d, want 3/3/2",
			state.attempts, secondState.attempts, thirdState.attempts)
	}
	if len(env.pendingCloneCleanup) != 0 || len(env.pendingCloneCleanupSet) != 0 {
		t.Fatalf("final queue/set sizes = %d/%d, want 0/0",
			len(env.pendingCloneCleanup), len(env.pendingCloneCleanupSet))
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete after all retry handles drained")
	}
	for name, owner := range map[string]*runtime.ObjectReferenceOwnerToken{
		"second": secondOwner, "third": thirdOwner,
	} {
		select {
		case <-owner.Done():
		default:
			t.Errorf("%s owner token did not drain", name)
		}
	}
}
