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
