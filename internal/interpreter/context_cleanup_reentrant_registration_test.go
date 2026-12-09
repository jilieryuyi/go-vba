package interpreter

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type reentrantCleanupRegistrationState struct {
	ctx          *EvaluationContext
	attempts     int
	registered   bool
	variant      *crossQueueCloseObject
	frameObject  *crossQueueCloseObject
	frame        *Environment
	registerErr  error
}

type reentrantCleanupRegistrationLease struct {
	state *reentrantCleanupRegistrationState
}

func (l *reentrantCleanupRegistrationLease) Close() error {
	l.state.attempts++
	if l.state.attempts == 1 {
		return errors.New("injected first rollback release failure")
	}
	if l.state.registered {
		return nil
	}
	l.state.registered = true

	l.state.variant = &crossQueueCloseObject{}
	entry := l.state.ctx.trackVariantCleanup(runtime.ObjectValue(l.state.variant))
	l.state.ctx.pendingVariantCleanup = append(l.state.ctx.pendingVariantCleanup, entry)

	l.state.frameObject = &crossQueueCloseObject{}
	l.state.frame = NewEnvironment()
	if err := l.state.frame.Declare("late", runtime.ObjectValue(l.state.frameObject), false); err != nil {
		l.state.registerErr = err
		return err
	}
	l.state.registerErr = l.state.ctx.retainPendingFrameCleanup(l.state.frame)
	return l.state.registerErr
}

type reentrantCleanupRegistrationOwner struct {
	state *reentrantCleanupRegistrationState
}

func (o *reentrantCleanupRegistrationOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &reentrantCleanupRegistrationLease{state: o.state}, errors.New("injected partial clone retain failure")
}

func TestCloneRollbackRecoveryDrainsFreshVariantAndFrameRegistrations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &reentrantCleanupRegistrationState{ctx: ctx}

	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&reentrantCleanupRegistrationOwner{state: state}))
	if cloneErr == nil {
		t.Fatal("clone error = nil, want partial retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	ctx.retainPendingCloneCleanup(pending)

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should recover Clone Rollback and drain freshly registered work: %v", err)
	}
	if state.registerErr != nil {
		t.Fatalf("reentrant cleanup registration failed: %v", state.registerErr)
	}
	if state.attempts != 2 {
		t.Fatalf("rollback release attempts=%d, want 2", state.attempts)
	}
	if !state.registered || state.variant == nil || state.frame == nil || state.frameObject == nil {
		t.Fatal("Clone Rollback callback did not register both dependent cleanup classes")
	}
	if state.variant.attempts != 1 || !state.variant.closed {
		t.Fatalf("fresh Variant cleanup attempts=%d closed=%v, want 1/true",
			state.variant.attempts, state.variant.closed)
	}
	if state.frameObject.attempts != 1 || !state.frameObject.closed {
		t.Fatalf("fresh Procedure Frame cleanup attempts=%d closed=%v, want 1/true",
			state.frameObject.attempts, state.frameObject.closed)
	}
	if state.frame.contextCleanupToken != nil {
		t.Fatal("successfully closed fresh frame retained its cleanup token")
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


type phaseReentrantCloseObject struct {
	crossQueueCloseObject
	onClose func() error
}

func (o *phaseReentrantCloseObject) Close() error {
	if o.closed {
		return nil
	}
	o.attempts++
	if o.onClose != nil {
		if err := o.onClose(); err != nil {
			return err
		}
	}
	o.closed = true
	return nil
}

func TestVariantAndFrameCallbacksRegisterLaterCleanupPhases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var frame *Environment
	var frameObject, lvalueObject *phaseReentrantCloseObject
	var registerErr error

	frameObject = &phaseReentrantCloseObject{}
	frameObject.onClose = func() error {
		lvalueObject = &phaseReentrantCloseObject{}
		entry := ctx.trackLValueCleanup(runtime.ObjectValue(lvalueObject))
		ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, entry)
		return nil
	}
	frame = NewEnvironment()
	if err := frame.Declare("frame-owned", runtime.ObjectValue(frameObject), false); err != nil {
		t.Fatalf("declare frame object: %v", err)
	}

	variantObject := &phaseReentrantCloseObject{}
	variantObject.onClose = func() error {
		registerErr = ctx.retainPendingFrameCleanup(frame)
		return registerErr
	}
	variantEntry := ctx.trackVariantCleanup(runtime.ObjectValue(variantObject))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, variantEntry)

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should drain Variant -> Frame -> LValue registrations in phase order: %v", err)
	}
	if registerErr != nil {
		t.Fatalf("Variant callback could not register frame cleanup: %v", registerErr)
	}
	if variantObject.attempts != 1 || !variantObject.closed {
		t.Fatalf("Variant callback attempts=%d closed=%v, want 1/true", variantObject.attempts, variantObject.closed)
	}
	if frameObject.attempts != 1 || !frameObject.closed {
		t.Fatalf("Frame callback attempts=%d closed=%v, want 1/true", frameObject.attempts, frameObject.closed)
	}
	if lvalueObject == nil || lvalueObject.attempts != 1 || !lvalueObject.closed {
		t.Fatalf("LValue registered from frame callback was not drained: object=%+v", lvalueObject)
	}
	if frame.contextCleanupToken != nil {
		t.Fatal("successfully closed frame retained its cleanup token")
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantCallbackSamePhaseRegistrationIsRetainedForNextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nested *phaseReentrantCloseObject
	outer := &phaseReentrantCloseObject{}
	outer.onClose = func() error {
		nested = &phaseReentrantCloseObject{}
		entry := ctx.trackVariantCleanup(runtime.ObjectValue(nested))
		ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)
		return nil
	}
	entry := ctx.trackVariantCleanup(runtime.ObjectValue(outer))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want retryable cleanup-pending error", firstErr)
	}
	if outer.attempts != 1 || !outer.closed {
		t.Fatalf("outer Variant attempts=%d closed=%v, want 1/true", outer.attempts, outer.closed)
	}
	if nested == nil || nested.attempts != 0 || nested.closed {
		t.Fatalf("same-phase Variant ran in detached batch unexpectedly: %+v", nested)
	}
	if len(ctx.pendingVariantCleanup) != 1 || ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 1 {
		t.Fatalf("new Variant obligation was not retained: queue=%d tokens=%d",
			len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant))
	}
	if ctx.closed {
		t.Fatal("context closed while same-phase cleanup remained queued")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain retained same-phase Variant: %v", err)
	}
	if nested.attempts != 1 || !nested.closed {
		t.Fatalf("nested Variant attempts=%d closed=%v, want 1/true", nested.attempts, nested.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantCallbackFailureRetainsOldAndNewCleanupObligations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	injectedErr := errors.New("outer Variant cleanup failed after registering nested work")
	var nested *phaseReentrantCloseObject
	registered := false
	outer := &phaseReentrantCloseObject{}
	outer.onClose = func() error {
		if !registered {
			registered = true
			nested = &phaseReentrantCloseObject{}
			entry := ctx.trackVariantCleanup(runtime.ObjectValue(nested))
			ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)
			return injectedErr
		}
		return nil
	}
	outerEntry := ctx.trackVariantCleanup(runtime.ObjectValue(outer))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, outerEntry)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, injectedErr) {
		t.Fatalf("first Close error = %v, want injected outer cleanup failure", firstErr)
	}
	if outer.attempts != 1 || outer.closed {
		t.Fatalf("outer after failed cleanup: attempts=%d closed=%v, want 1/false", outer.attempts, outer.closed)
	}
	if nested == nil || nested.attempts != 0 || nested.closed {
		t.Fatalf("nested Variant should remain queued: %+v", nested)
	}
	if len(ctx.pendingVariantCleanup) != 2 || ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 2 {
		t.Fatalf("failed and newly registered obligations not both retained: queue=%d tokens=%d",
			len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant))
	}
	if ctx.closed {
		t.Fatal("context closed while failed and newly registered Variant obligations remain")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry both retained obligations: %v", err)
	}
	if outer.attempts != 2 || !outer.closed {
		t.Fatalf("outer retry: attempts=%d closed=%v, want 2/true", outer.attempts, outer.closed)
	}
	if nested.attempts != 1 || !nested.closed {
		t.Fatalf("nested cleanup: attempts=%d closed=%v, want 1/true", nested.attempts, nested.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantCallbackPanicRetainsFailedAndReentrantCleanupObligations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nested *phaseReentrantCloseObject
	panicked := false
	outer := &phaseReentrantCloseObject{}
	outer.onClose = func() error {
		if !panicked {
			panicked = true
			nested = &phaseReentrantCloseObject{}
			entry := ctx.trackVariantCleanup(runtime.ObjectValue(nested))
			ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)
			panic("injected Variant cleanup panic")
		}
		return nil
	}
	entry := ctx.trackVariantCleanup(runtime.ObjectValue(outer))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)

	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close error = nil, want recovered cleanup panic")
	}
	if outer.attempts != 1 || outer.closed {
		t.Fatalf("outer after panic: attempts=%d closed=%v, want 1/false", outer.attempts, outer.closed)
	}
	if nested == nil || nested.attempts != 0 || nested.closed {
		t.Fatalf("nested Variant should remain queued after panic: %+v", nested)
	}
	if len(ctx.pendingVariantCleanup) != 2 || ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 2 {
		t.Fatalf("panic path lost an obligation: queue=%d tokens=%d",
			len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant))
	}
	if ctx.closed {
		t.Fatal("context closed while panic and reentrant obligations remain")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry both obligations after panic: %v", err)
	}
	if outer.attempts != 2 || !outer.closed {
		t.Fatalf("outer retry: attempts=%d closed=%v, want 2/true", outer.attempts, outer.closed)
	}
	if nested.attempts != 1 || !nested.closed {
		t.Fatalf("nested cleanup: attempts=%d closed=%v, want 1/true", nested.attempts, nested.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantQueueRetainsOwnershipWhenDependencyTokenRegistrationIsExhausted(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = &CleanupDependencyRegistry{
		nextID:         ^uint64(0),
		exhausted:      true,
		pending:        make(map[uint64]*CleanupDependencyToken),
		pendingByOwner: make(map[string]int),
	}
	object := &phaseReentrantCloseObject{}
	entry := ctx.trackVariantCleanup(runtime.ObjectValue(object))
	if entry.token != nil {
		t.Fatal("tracked Variant unexpectedly received a token from an exhausted registry")
	}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)

	if blockers := ctx.cleanupPhaseBlockers(cleanupPhaseProcedureFrame); len(blockers) == 0 {
		t.Fatal("pending queue-only Variant did not block Procedure Frame phase")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should release queue-owned Variant despite diagnostic token exhaustion: %v", err)
	}
	if object.attempts != 1 || !object.closed {
		t.Fatalf("Variant cleanup attempts=%d closed=%v, want 1/true", object.attempts, object.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: registry pending=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestCleanupQueuesRetainOwnershipWhenDependencyTokenRegistrationIsExhausted(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*EvaluationContext, *int) error
	}{
		{
			name: "host lease",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				ctx.retainPendingHostLeaseCleanup(func() error { *attempts++; return nil })
				return nil
			},
		},
		{
			name: "enumerator",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				ctx.retainPendingEnumeratorCleanup(func() error { *attempts++; return nil })
				return nil
			},
		},
		{
			name: "transaction",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				return ctx.RetainHostArgumentTransactionCleanup(func() error { *attempts++; return nil })
			},
		},
		{
			name: "persistent lvalue",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				object := &crossQueueCloseObject{}
				entry := ctx.trackLValueCleanup(runtime.ObjectValue(object))
				ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, entry)
				return nil
			},
		},
		{
			name: "procedure frame",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				frame := NewEnvironment()
				if err := frame.Declare("owned", runtime.ObjectValue(&crossQueueCloseObject{}), false); err != nil {
					return err
				}
				err := ctx.retainPendingFrameCleanup(frame)
				if !errors.Is(err, ErrCleanupDependencyIDExhausted) {
					return fmt.Errorf("retain frame error = %v, want token ID exhaustion", err)
				}
				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.cleanupDependencies = &CleanupDependencyRegistry{
				nextID:         ^uint64(0),
				exhausted:      true,
				pending:        make(map[uint64]*CleanupDependencyToken),
				pendingByOwner: make(map[string]int),
			}
			attempts := 0
			if err := tt.setup(ctx, &attempts); err != nil {
				t.Fatalf("setup cleanup obligation: %v", err)
			}
			if !ctx.hasPendingCleanupObligations() {
				t.Fatal("queue-owned cleanup obligation was not reported as pending")
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("Close should drain queue-owned cleanup without tokens: %v", err)
			}
			if tt.name != "persistent lvalue" && tt.name != "procedure frame" && attempts != 1 {
				t.Fatalf("cleanup callback attempts = %d, want 1", attempts)
			}
			if !ctx.closed || ctx.cleanupDependencies.Pending() != 0 {
				t.Fatalf("final state: closed=%v pending tokens=%d, want true/0",
					ctx.closed, ctx.cleanupDependencies.Pending())
			}
		})
	}
}


// TestCloseCallbackCannotReenterStaticReset verifies that a cleanup callback
// cannot begin module Static teardown while the outer Close owns the lifecycle.
func TestCloseCallbackCannotReenterStaticReset(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nestedErr error
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup,
		ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error {
			nestedErr = ctx.ResetAllModuleStaticLocals()
			return nil
		}),
	)

	if err := ctx.Close(); err != nil {
		t.Fatalf("outer Close should complete after rejected nested reset: %v", err)
	}
	if !errors.Is(nestedErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("nested Static reset error=%v, want Close-reentrant sentinel", nestedErr)
	}
	if !ctx.closed || ctx.moduleStaticResetActive {
		t.Fatalf("lifecycle state after outer Close: closed=%v resetActive=%v", ctx.closed, ctx.moduleStaticResetActive)
	}
	if ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup tokens=%d, want 0", ctx.cleanupDependencies.Pending())
	}
}

// TestStaticEnvironmentReleaseCannotReenterClose verifies that an Environment
// Release callback cannot close the context while Static reset owns teardown.
func TestStaticEnvironmentReleaseCannotReenterClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nestedErr error
	object := &phaseReentrantCloseObject{}
	object.onClose = func() error {
		nestedErr = ctx.Close()
		return nil
	}
	environment := NewEnvironment()
	if err := environment.Declare("owned", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare Static-owned object: %v", err)
	}
	ctx.modules["reentrantstatic"] = &moduleRuntime{
		module: &ast.Module{Name: "ReentrantStatic"},
		staticLocals: map[string]*Environment{"worker": environment},
	}

	if err := ctx.ResetModuleStaticLocals("ReentrantStatic"); err != nil {
		t.Fatalf("Static reset should complete after rejected nested Close: %v", err)
	}
	if !errors.Is(nestedErr, ErrModuleStaticResetInProgress) {
		t.Fatalf("nested Close error=%v, want Static-reset-in-progress sentinel", nestedErr)
	}
	if !object.closed || object.attempts != 1 {
		t.Fatalf("Static-owned object attempts=%d closed=%v, want 1/true", object.attempts, object.closed)
	}
	if ctx.closed || ctx.moduleStaticResetActive {
		t.Fatalf("lifecycle state after Static reset: closed=%v resetActive=%v", ctx.closed, ctx.moduleStaticResetActive)
	}
	if _, exists := ctx.modules["reentrantstatic"].staticLocals["worker"]; exists {
		t.Fatal("successfully reset Static environment remains registered")
	}
}


// TestStaticResetRetainsEnvironmentsRegisteredByReleaseCallbacks exercises
// both reset entry points when a successful Release callback registers a new
// Static Environment after the current pass has snapshotted its keys.
func TestStaticResetRetainsEnvironmentsRegisteredByReleaseCallbacks(t *testing.T) {
	resetters := []struct {
		name string
		reset func(*EvaluationContext) error
	}{
		{
			name: "module",
			reset: func(ctx *EvaluationContext) error {
				return ctx.ResetModuleStaticLocals("ReentrantStatic")
			},
		},
		{
			name: "all",
			reset: func(ctx *EvaluationContext) error {
				return ctx.ResetAllModuleStaticLocals()
			},
		},
	}

	for _, resetter := range resetters {
		t.Run(resetter.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			module := &moduleRuntime{
				module: &ast.Module{Name: "ReentrantStatic"},
				staticLocals: make(map[string]*Environment),
			}
			ctx.modules["reentrantstatic"] = module

			lateObject := &phaseReentrantCloseObject{}
			lateEnvironment := NewEnvironment()
			if err := lateEnvironment.Declare("late-owned", runtime.ObjectValue(lateObject), false); err != nil {
				t.Fatalf("declare late Static object: %v", err)
			}

			earlyObject := &phaseReentrantCloseObject{}
			earlyObject.onClose = func() error {
				module.staticLocals["early"] = lateEnvironment
				return nil
			}
			earlyEnvironment := NewEnvironment()
			if err := earlyEnvironment.Declare("early-owned", runtime.ObjectValue(earlyObject), false); err != nil {
				t.Fatalf("declare early Static object: %v", err)
			}
			module.staticLocals["early"] = earlyEnvironment

			firstErr := resetter.reset(ctx)
			if !errors.Is(firstErr, ErrModuleStaticCleanupPending) {
				t.Fatalf("first reset error=%v, want Static-cleanup-pending", firstErr)
			}
			if earlyObject.attempts != 1 || !earlyObject.closed {
				t.Fatalf("early object attempts=%d closed=%v, want 1/true", earlyObject.attempts, earlyObject.closed)
			}
			if lateObject.attempts != 0 || lateObject.closed {
				t.Fatalf("late object ran in first pass: attempts=%d closed=%v", lateObject.attempts, lateObject.closed)
			}
			if module.staticLocals["early"] != lateEnvironment {
				t.Fatal("replacement Static environment registered by Release callback was lost")
			}

			if err := resetter.reset(ctx); err != nil {
				t.Fatalf("second reset should converge: %v", err)
			}
			if earlyObject.attempts != 1 || !earlyObject.closed {
				t.Fatalf("early object was released more than once: attempts=%d", earlyObject.attempts)
			}
			if lateObject.attempts != 1 || !lateObject.closed {
				t.Fatalf("late object attempts=%d closed=%v, want 1/true", lateObject.attempts, lateObject.closed)
			}
			if len(module.staticLocals) != 0 {
				t.Fatalf("Static environments remain after retry: %d", len(module.staticLocals))
			}
		})
	}
}


// TestStaticResetHandsOffWhenReleaseRegistersContextCleanup ensures a Release
// callback can transfer a new cleanup obligation without allowing the reset
// pass to continue tearing down dependent Static environments.
func TestStaticResetHandsOffWhenReleaseRegistersContextCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &moduleRuntime{
		module: &ast.Module{Name: "ReentrantStatic"},
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["reentrantstatic"] = module

	leaseAttempts := 0
	earlyObject := &phaseReentrantCloseObject{}
	earlyObject.onClose = func() error {
		entry := ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error {
			leaseAttempts++
			return nil
		})
		ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, entry)
		return nil
	}
	earlyEnvironment := NewEnvironment()
	if err := earlyEnvironment.Declare("early-owned", runtime.ObjectValue(earlyObject), false); err != nil {
		t.Fatalf("declare early Static object: %v", err)
	}

	laterObject := &phaseReentrantCloseObject{}
	laterEnvironment := NewEnvironment()
	if err := laterEnvironment.Declare("later-owned", runtime.ObjectValue(laterObject), false); err != nil {
		t.Fatalf("declare later Static object: %v", err)
	}
	module.staticLocals["early"] = earlyEnvironment
	module.staticLocals["later"] = laterEnvironment

	resetErr := ctx.ResetModuleStaticLocals("ReentrantStatic")
	if !errors.Is(resetErr, ErrHostCleanupPending) || !errors.Is(resetErr, ErrModuleStaticCleanupPending) {
		t.Fatalf("reset error=%v, want both Host and Static cleanup pending", resetErr)
	}
	if earlyObject.attempts != 1 || !earlyObject.closed {
		t.Fatalf("early object attempts=%d closed=%v, want 1/true", earlyObject.attempts, earlyObject.closed)
	}
	if laterObject.attempts != 0 || laterObject.closed {
		t.Fatalf("later Static environment was released after handoff: attempts=%d closed=%v", laterObject.attempts, laterObject.closed)
	}
	if module.staticLocals["later"] != laterEnvironment {
		t.Fatal("dependent Static environment was not retained for Close")
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host Lease cleanup=%d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should drain handed-off cleanup and remaining Static environment: %v", err)
	}
	if leaseAttempts != 1 {
		t.Fatalf("handed-off Host Lease attempts=%d, want 1", leaseAttempts)
	}
	if laterObject.attempts != 1 || !laterObject.closed {
		t.Fatalf("later object attempts=%d closed=%v, want 1/true", laterObject.attempts, laterObject.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v", ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


// TestResetModuleStaticLocalsDoesNotReleaseOtherModules verifies that the
// module-scoped reset leaves independently owned Static scopes in other
// modules untouched; the all-modules reset must subsequently release them.
func TestResetModuleStaticLocalsDoesNotReleaseOtherModules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleA := &moduleRuntime{module: &ast.Module{Name: "ModuleA"}, staticLocals: make(map[string]*Environment)}
	moduleB := &moduleRuntime{module: &ast.Module{Name: "ModuleB"}, staticLocals: make(map[string]*Environment)}
	ctx.modules["modulea"] = moduleA
	ctx.modules["moduleb"] = moduleB

	objectA := &phaseReentrantCloseObject{}
	envA := NewEnvironment()
	if err := envA.Declare("owned", runtime.ObjectValue(objectA), false); err != nil {
		t.Fatal(err)
	}
	objectB := &phaseReentrantCloseObject{}
	envB := NewEnvironment()
	if err := envB.Declare("owned", runtime.ObjectValue(objectB), false); err != nil {
		t.Fatal(err)
	}
	moduleA.staticLocals["worker"] = envA
	moduleB.staticLocals["worker"] = envB

	if err := ctx.ResetModuleStaticLocals("MODULEA"); err != nil {
		t.Fatalf("ResetModuleStaticLocals(ModuleA): %v", err)
	}
	if objectA.attempts != 1 || !objectA.closed {
		t.Fatalf("ModuleA object attempts=%d closed=%v, want 1/true", objectA.attempts, objectA.closed)
	}
	if objectB.attempts != 0 || objectB.closed {
		t.Fatalf("module-scoped reset touched ModuleB: attempts=%d closed=%v", objectB.attempts, objectB.closed)
	}
	if moduleB.staticLocals["worker"] != envB {
		t.Fatal("module-scoped reset removed another module's Static environment")
	}
	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("ResetAllModuleStaticLocals: %v", err)
	}
	if objectA.attempts != 1 {
		t.Fatalf("ModuleA object was released again: attempts=%d", objectA.attempts)
	}
	if objectB.attempts != 1 || !objectB.closed {
		t.Fatalf("ModuleB object attempts=%d closed=%v, want 1/true", objectB.attempts, objectB.closed)
	}
}

// TestResetModuleStaticLocalsRemovesSharedEnvironmentAliases closes a shared
// Environment once and removes every module alias to that same ownership unit.
func TestResetModuleStaticLocalsRemovesSharedEnvironmentAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleA := &moduleRuntime{module: &ast.Module{Name: "ModuleA"}, staticLocals: make(map[string]*Environment)}
	moduleB := &moduleRuntime{module: &ast.Module{Name: "ModuleB"}, staticLocals: make(map[string]*Environment)}
	ctx.modules["modulea"] = moduleA
	ctx.modules["moduleb"] = moduleB

	object := &phaseReentrantCloseObject{}
	shared := NewEnvironment()
	if err := shared.Declare("owned", runtime.ObjectValue(object), false); err != nil {
		t.Fatal(err)
	}
	moduleA.staticLocals["worker-a"] = shared
	moduleB.staticLocals["worker-b"] = shared

	if err := ctx.ResetModuleStaticLocals("ModuleA"); err != nil {
		t.Fatalf("ResetModuleStaticLocals(ModuleA): %v", err)
	}
	if object.attempts != 1 || !object.closed {
		t.Fatalf("shared object attempts=%d closed=%v, want 1/true", object.attempts, object.closed)
	}
	if len(moduleA.staticLocals) != 0 || len(moduleB.staticLocals) != 0 {
		t.Fatalf("shared aliases remain after release: ModuleA=%d ModuleB=%d", len(moduleA.staticLocals), len(moduleB.staticLocals))
	}
	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("ResetAllModuleStaticLocals after shared alias removal: %v", err)
	}
	if object.attempts != 1 {
		t.Fatalf("shared object was released more than once: attempts=%d", object.attempts)
	}
}


// TestSharedStaticEnvironmentFailureRetainsAliasesAcrossModules verifies that
// a failed release keeps every alias registered, and retrying through another
// module alias completes the one shared ownership unit exactly once.
func TestSharedStaticEnvironmentFailureRetainsAliasesAcrossModules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleA := &moduleRuntime{module: &ast.Module{Name: "ModuleA"}, staticLocals: make(map[string]*Environment)}
	moduleB := &moduleRuntime{module: &ast.Module{Name: "ModuleB"}, staticLocals: make(map[string]*Environment)}
	ctx.modules["modulea"] = moduleA
	ctx.modules["moduleb"] = moduleB

	object := &phaseReentrantCloseObject{}
	attempts := 0
	object.onClose = func() error {
		attempts++
		if attempts == 1 {
			return errors.New("injected Static release failure")
		}
		return nil
	}
	shared := NewEnvironment()
	if err := shared.Declare("owned", runtime.ObjectValue(object), false); err != nil {
		t.Fatal(err)
	}
	moduleA.staticLocals["worker-a"] = shared
	moduleB.staticLocals["worker-b"] = shared

	firstErr := ctx.ResetModuleStaticLocals("ModuleA")
	if !errors.Is(firstErr, ErrModuleStaticCleanupPending) {
		t.Fatalf("first reset error=%v, want Static-cleanup-pending", firstErr)
	}
	if object.attempts != 1 || object.closed {
		t.Fatalf("failed release state: attempts=%d closed=%v, want 1/false", object.attempts, object.closed)
	}
	if moduleA.staticLocals["worker-a"] != shared || moduleB.staticLocals["worker-b"] != shared {
		t.Fatal("failed shared Environment release did not retain every module alias")
	}

	if err := ctx.ResetModuleStaticLocals("ModuleB"); err != nil {
		t.Fatalf("retry through ModuleB alias: %v", err)
	}
	if object.attempts != 2 || !object.closed {
		t.Fatalf("retried release state: attempts=%d closed=%v, want 2/true", object.attempts, object.closed)
	}
	if len(moduleA.staticLocals) != 0 || len(moduleB.staticLocals) != 0 {
		t.Fatalf("aliases remain after successful retry: ModuleA=%d ModuleB=%d", len(moduleA.staticLocals), len(moduleB.staticLocals))
	}
	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("global reset after shared release: %v", err)
	}
	if object.attempts != 2 {
		t.Fatalf("successful shared release was repeated: attempts=%d", object.attempts)
	}
}


// TestDuplicateModuleRegistrationPreservesExistingStaticOwnership verifies
// that a rejected same-name registration cannot replace the live module
// runtime or orphan its procedure Static Environment.
func TestDuplicateModuleRegistrationPreservesExistingStaticOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	original := &ast.Module{
		Name: "StableModule",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "OriginalWorker"},
		},
	}
	if err := ctx.RegisterModule(original); err != nil {
		t.Fatalf("register original module: %v", err)
	}
	moduleState := ctx.modules["stablemodule"]
	if moduleState == nil {
		t.Fatal("original module runtime was not registered")
	}
	procedure := moduleState.procedures["originalworker"]
	if procedure == nil {
		t.Fatal("original procedure was not registered")
	}

	object := &phaseReentrantCloseObject{}
	staticEnvironment := NewChildEnvironment(moduleState.variables)
	if err := staticEnvironment.Declare("owned", runtime.ObjectValue(object), false); err != nil {
		t.Fatal(err)
	}
	moduleState.staticLocals = map[string]*Environment{"originalworker": staticEnvironment}

	replacement := &ast.Module{
		Name: "STABLEMODULE",
			Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "ReplacementWorker"},
		},
	}
	if err := ctx.RegisterModule(replacement); !errors.Is(err, ErrDuplicateProcedure) {
		t.Fatalf("duplicate registration error = %v, want ErrDuplicateProcedure", err)
	}
	if ctx.modules["stablemodule"] != moduleState {
		t.Fatal("duplicate registration replaced the original module runtime")
	}
	if moduleState.procedures["originalworker"] != procedure {
		t.Fatal("duplicate registration changed the original procedure registry")
	}
	if _, exists := moduleState.procedures["replacementworker"]; exists {
		t.Fatal("rejected replacement procedure was published")
	}
	if moduleState.staticLocals["originalworker"] != staticEnvironment {
		t.Fatal("duplicate registration orphaned the original Static Environment")
	}
	if object.attempts != 0 || object.closed {
		t.Fatalf("duplicate registration unexpectedly released Static object: attempts=%d closed=%v", object.attempts, object.closed)
	}

	if err := ctx.ResetModuleStaticLocals("StableModule"); err != nil {
		t.Fatalf("reset original module Static storage: %v", err)
	}
	if object.attempts != 1 || !object.closed {
		t.Fatalf("original Static object attempts=%d closed=%v, want 1/true", object.attempts, object.closed)
	}
}
