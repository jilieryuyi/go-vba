package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var errActivationReleaseTransient = errors.New("activation Release failed")

type activationAggregateCleanupState struct {
	attempts  int
	successes int
	panicOnce bool
}

type activationAggregateCleanupObject struct {
	state   *activationAggregateCleanupState
	closed  bool
	onClose func()
}

func (*activationAggregateCleanupObject) VBATypeName() string { return "ActivationAggregateCleanup" }

func (o *activationAggregateCleanupObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &activationAggregateCleanupObject{state: o.state}, nil
}

func (o *activationAggregateCleanupObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.attempts++
	if o.onClose != nil {
		callback := o.onClose
		o.onClose = nil
		callback()
	}
	if o.state.panicOnce {
		o.state.panicOnce = false
		panic(errActivationReleaseTransient)
	}
	if o.state.attempts == 1 {
		return errActivationReleaseTransient
	}
	o.closed = true
	o.state.successes++
	return nil
}

// ownedActivationAggregateValue builds a Variant that actually owns its object
// reference. CloseOwnedObjectReferences only releases owned references, so a
// bare ObjectValue would never reach the fixture's Close callback.
func ownedActivationAggregateValue(t *testing.T, state *activationAggregateCleanupState) runtime.Variant {
	t.Helper()
	value, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&activationAggregateCleanupObject{state: state}))
	if err != nil {
		t.Fatalf("clone owned activation aggregate reference: %v", err)
	}
	return value
}

func TestContextCloseAggregatesActivationCleanupFailuresAndRetriesBoth(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	ordinaryState := &activationAggregateCleanupState{}
	panicState := &activationAggregateCleanupState{panicOnce: true}

	ordinaryFrame := NewEnvironment()
	if err := ordinaryFrame.Declare("owned", runtime.ObjectValue(&activationAggregateCleanupObject{state: ordinaryState}), false); err != nil {
		t.Fatalf("declare ordinary-failure object: %v", err)
	}
	panicFrame := NewEnvironment()
	if err := panicFrame.Declare("owned", runtime.ObjectValue(&activationAggregateCleanupObject{state: panicState}), false); err != nil {
		t.Fatalf("declare panic-failure object: %v", err)
	}

	// Cleanup proceeds across the complete detached activation batch. A
	// failure in one frame must not suppress the independent frame's cleanup.
	ctx.retainPendingFrameCleanup(ordinaryFrame)
	ctx.retainPendingFrameCleanup(panicFrame)
	for _, frame := range []*Environment{ordinaryFrame, panicFrame} {
		if frame.contextCleanupToken == nil || frame.contextCleanupToken.Owner() != cleanupOwnerProcedureFrame {
			t.Fatalf("frame token at ownership handoff = %#v, want owner %q", frame.contextCleanupToken, cleanupOwnerProcedureFrame)
		}
	}

	err := ctx.Close()
	if !errors.Is(err, errActivationReleaseTransient) {
		t.Fatalf("first Close error = %v, want ordinary and panic cleanup causes discoverable", err)
	}
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("first Close error = %T (%v), want aggregated InterpreterCallbackPanicError", err, err)
	}
	if ordinaryState.attempts != 1 || ordinaryState.successes != 0 {
		t.Fatalf("ordinary cleanup attempts/successes = %d/%d, want 1/0", ordinaryState.attempts, ordinaryState.successes)
	}
	if panicState.attempts != 1 || panicState.successes != 0 {
		t.Fatalf("panic cleanup attempts/successes = %d/%d, want 1/0", panicState.attempts, panicState.successes)
	}
	if len(ctx.pendingFrameCleanup) != 2 {
		t.Fatalf("retained activations after partial cleanup = %d, want 2", len(ctx.pendingFrameCleanup))
	}
	for _, frame := range []*Environment{ordinaryFrame, panicFrame} {
		if frame.contextCleanupToken == nil || frame.contextCleanupToken.Owner() != cleanupOwnerEnvironmentRetry {
			t.Fatalf("failed frame cleanup token = %#v, want retry owner", frame.contextCleanupToken)
		}
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 2 {
		t.Fatalf("pending frame retry tokens=%d, want 2", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry both retained activations: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("retained activations after successful retry = %d, want 0", len(ctx.pendingFrameCleanup))
	}
	if ordinaryFrame.contextCleanupToken != nil || panicFrame.contextCleanupToken != nil ||
		ctx.cleanupDependencies.Pending() != 0 {
		t.Fatal("successful frame retry retained cleanup tokens")
	}
	if ordinaryState.attempts != 2 || ordinaryState.successes != 1 {
		t.Fatalf("ordinary cleanup final attempts/successes = %d/%d, want 2/1", ordinaryState.attempts, ordinaryState.successes)
	}
	if panicState.attempts != 2 || panicState.successes != 1 {
		t.Fatalf("panic cleanup final attempts/successes = %d/%d, want 2/1", panicState.attempts, panicState.successes)
	}
}

func TestProcedureFrameCleanupFallsBackWhenTokenRegistryIsExhausted(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	ctx.cleanupDependencies.markExhaustedForTest()

	state := &activationAggregateCleanupState{}
	frame := NewEnvironment()
	if err := frame.Declare("owned", runtime.ObjectValue(&activationAggregateCleanupObject{state: state}), false); err != nil {
		t.Fatalf("declare owned object: %v", err)
	}

	if err := ctx.retainPendingFrameCleanup(frame); !errors.Is(err, ErrCleanupDependencyIDExhausted) {
		t.Fatalf("handoff error = %v, want token ID exhaustion", err)
	}
	// Repeated handoff of the same frame must not duplicate the queue entry,
	// even when its first token registration failed.
	if err := ctx.retainPendingFrameCleanup(frame); err != nil {
		t.Fatalf("duplicate handoff should be idempotent: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.pendingFrameCleanup[0] != frame {
		t.Fatalf("frame fallback queue entries = %d, want exactly one", len(ctx.pendingFrameCleanup))
	}
	if frame.contextCleanupToken != nil {
		t.Fatal("frame unexpectedly received a token from an exhausted registry")
	}

	// Exercise the real teardown scheduler: the first release fails transiently,
	// so the queue must retain the frame and a second Close must retry it.
	if err := ctx.Close(); !errors.Is(err, errActivationReleaseTransient) {
		t.Fatalf("first Close error = %v, want transient activation release failure", err)
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.closed {
		t.Fatalf("first Close lost fallback ownership: pending=%d closed=%v", len(ctx.pendingFrameCleanup), ctx.closed)
	}
	if frame.contextCleanupToken != nil {
		t.Fatal("failed fallback cleanup unexpectedly created a token")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry frame without a diagnostic token: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
		t.Fatalf("final context state: pending frames=%d closed=%v, want 0/true", len(ctx.pendingFrameCleanup), ctx.closed)
	}
	if state.attempts != 2 || state.successes != 1 {
		t.Fatalf("object release attempts/successes = %d/%d, want 2/1", state.attempts, state.successes)
	}
	if ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup tokens = %d, want 0", ctx.cleanupDependencies.Pending())
	}
}

func TestProcedureFrameCleanupDeduplicatesRegisteredToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	frame := NewEnvironment()

	if err := ctx.retainPendingFrameCleanup(frame); err != nil {
		t.Fatalf("first frame handoff: %v", err)
	}
	if err := ctx.retainPendingFrameCleanup(frame); err != nil {
		t.Fatalf("duplicate frame handoff: %v", err)
	}
	if got := len(ctx.pendingFrameCleanup); got != 1 {
		t.Fatalf("pending frame entries = %d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerProcedureFrame); got != 1 {
		t.Fatalf("procedure-frame dependency tokens = %d, want 1", got)
	}
	if frame.contextCleanupToken == nil || frame.contextCleanupToken.Owner() != cleanupOwnerProcedureFrame {
		t.Fatal("deduplicated frame lost its original procedure-frame token")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after duplicate handoff: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 || len(ctx.frameCleanupRetained) != 0 {
		t.Fatalf("frame cleanup state after Close: queue=%d retained=%d, want 0/0",
			len(ctx.pendingFrameCleanup), len(ctx.frameCleanupRetained))
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup tokens after Close = %d, want 0", got)
	}
}

func TestProcedureFrameCleanupDeduplicatesReentrantHandoffDuringClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &activationAggregateCleanupState{}
	frame := NewEnvironment()
	object := &activationAggregateCleanupObject{state: state}
	object.onClose = func() {
		if err := ctx.retainPendingFrameCleanup(frame); err != nil {
			t.Errorf("reentrant duplicate frame handoff: %v", err)
		}
	}
	if err := frame.Declare("owned", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare owned object: %v", err)
	}
	if err := ctx.retainPendingFrameCleanup(frame); err != nil {
		t.Fatalf("initial frame handoff: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, errActivationReleaseTransient) {
		t.Fatalf("first Close error = %v, want transient release failure", err)
	}
	if got := len(ctx.pendingFrameCleanup); got != 1 || ctx.pendingFrameCleanup[0] != frame {
		t.Fatalf("frame queue after reentrant failed Close = %#v, want one original frame", ctx.pendingFrameCleanup)
	}
	if got := len(ctx.frameCleanupRetained); got != 1 {
		t.Fatalf("retained frame markers after failed Close = %d, want 1", got)
	}
	if state.attempts != 1 || state.successes != 0 {
		t.Fatalf("first cleanup attempts/successes = %d/%d, want 1/0", state.attempts, state.successes)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry exactly once: %v", err)
	}
	if state.attempts != 2 || state.successes != 1 {
		t.Fatalf("final cleanup attempts/successes = %d/%d, want 2/1", state.attempts, state.successes)
	}
	if len(ctx.pendingFrameCleanup) != 0 || len(ctx.frameCleanupRetained) != 0 {
		t.Fatalf("final frame cleanup state: queue=%d retained=%d, want 0/0",
			len(ctx.pendingFrameCleanup), len(ctx.frameCleanupRetained))
	}
}

func TestVariantCleanupFallsBackAndRetriesWhenTokenRegistryIsExhausted(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	ctx.cleanupDependencies.markExhaustedForTest()

	state := &activationAggregateCleanupState{}
	value := ownedActivationAggregateValue(t, state)
	entry := ctx.trackVariantCleanup(value)
	if entry.token != nil {
		t.Fatal("variant cleanup unexpectedly received a token from an exhausted registry")
	}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)

	if err := ctx.Close(); !errors.Is(err, errActivationReleaseTransient) {
		t.Fatalf("first Close error = %v, want transient Variant release failure", err)
	}
	if got := len(ctx.pendingVariantCleanup); got != 1 {
		t.Fatalf("pending Variant cleanup after failed Close = %d, want 1", got)
	}
	if ctx.closed {
		t.Fatal("context closed while tokenless Variant cleanup remained pending")
	}
	if state.attempts != 1 || state.successes != 0 {
		t.Fatalf("first Variant cleanup attempts/successes = %d/%d, want 1/0", state.attempts, state.successes)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry tokenless Variant cleanup: %v", err)
	}
	if got := len(ctx.pendingVariantCleanup); got != 0 {
		t.Fatalf("pending Variant cleanup after retry = %d, want 0", got)
	}
	if !ctx.closed {
		t.Fatal("context did not close after Variant cleanup succeeded")
	}
	if state.attempts != 2 || state.successes != 1 {
		t.Fatalf("final Variant cleanup attempts/successes = %d/%d, want 2/1", state.attempts, state.successes)
	}
}

func TestLValueCleanupBlocksEnvironmentReleaseWithoutToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	ctx.cleanupDependencies.markExhaustedForTest()

	root := NewEnvironment()
	ctx.Variables = root
	state := &activationAggregateCleanupState{}
	entry := ctx.trackLValueCleanup(ownedActivationAggregateValue(t, state))
	if entry.token != nil {
		t.Fatal("LValue cleanup unexpectedly received a token from an exhausted registry")
	}
	ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, entry)

	if err := ctx.Close(); !errors.Is(err, errActivationReleaseTransient) {
		t.Fatalf("first Close error = %v, want transient LValue release failure", err)
	}
	if root.closed {
		t.Fatal("root Environment was released while tokenless LValue cleanup remained pending")
	}
	if len(ctx.pendingLValueCleanup) != 1 || ctx.closed {
		t.Fatalf("failed LValue cleanup state: pending=%d contextClosed=%v, want 1/false",
			len(ctx.pendingLValueCleanup), ctx.closed)
	}
	if state.attempts != 1 || state.successes != 0 {
		t.Fatalf("first LValue cleanup attempts/successes = %d/%d, want 1/0", state.attempts, state.successes)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry LValue before Environment release: %v", err)
	}
	if !root.closed || !ctx.closed {
		t.Fatalf("final teardown state: rootClosed=%v contextClosed=%v, want true/true", root.closed, ctx.closed)
	}
	if len(ctx.pendingLValueCleanup) != 0 {
		t.Fatalf("pending LValue cleanup after retry = %d, want 0", len(ctx.pendingLValueCleanup))
	}
	if state.attempts != 2 || state.successes != 1 {
		t.Fatalf("final LValue cleanup attempts/successes = %d/%d, want 2/1", state.attempts, state.successes)
	}
}

func TestLValueCleanupPreservesReentrantWorkAcrossDetachedBatches(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	root := NewEnvironment()
	ctx.Variables = root

	firstState := &activationAggregateCleanupState{}
	secondState := &activationAggregateCleanupState{}
	firstValue := runtime.ObjectValue(&activationAggregateCleanupObject{state: firstState})
	secondValue := runtime.ObjectValue(&activationAggregateCleanupObject{state: secondState})
	firstEntry := ctx.trackLValueCleanup(firstValue)
	if firstEntry.token == nil {
		t.Fatal("initial LValue cleanup should have a dependency token")
	}
	ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, firstEntry)

	// The first detached batch's callback registers fresh work into the live
	// queue. The old batch must not overwrite or absorb that new obligation.
	objectOf := func(value runtime.Variant) runtime.Object {
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read cleanup object: %v", err)
		}
		return object
	}
	firstObject := objectOf(firstValue).(*activationAggregateCleanupObject)
	firstObject.onClose = func() {
		ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, ctx.trackLValueCleanup(secondValue))
	}

	if err := ctx.Close(); !errors.Is(err, errActivationReleaseTransient) {
		t.Fatalf("first Close error = %v, want transient first LValue failure", err)
	}
	if len(ctx.pendingLValueCleanup) != 2 || objectOf(ctx.pendingLValueCleanup[0].value) != objectOf(firstValue) ||
		objectOf(ctx.pendingLValueCleanup[1].value) != objectOf(secondValue) {
		t.Fatalf("first Close did not preserve retry plus reentrant work: %#v", ctx.pendingLValueCleanup)
	}
	if root.closed || ctx.closed {
		t.Fatal("Environment or context closed while reentrant LValue cleanup remained pending")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerLValue); got != 2 {
		t.Fatalf("pending LValue tokens after reentrant registration = %d, want 2", got)
	}

	// The original item now succeeds, but the newly registered item belongs to
	// the next detached batch and must continue blocking Environment teardown.
	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("second Close error = %v, want pending reentrant cleanup", err)
	}
	if len(ctx.pendingLValueCleanup) != 1 || objectOf(ctx.pendingLValueCleanup[0].value) != objectOf(secondValue) {
		t.Fatalf("second Close lost reentrant item: %#v", ctx.pendingLValueCleanup)
	}
	if root.closed || ctx.closed {
		t.Fatal("Environment or context closed before reentrant LValue cleanup ran")
	}
	if firstState.attempts != 2 || firstState.successes != 1 {
		t.Fatalf("original cleanup attempts/successes = %d/%d, want 2/1", firstState.attempts, firstState.successes)
	}

	if err := ctx.Close(); !errors.Is(err, errActivationReleaseTransient) {
		t.Fatalf("third Close error = %v, want first-attempt failure of reentrant item", err)
	}
	if len(ctx.pendingLValueCleanup) != 1 || root.closed || ctx.closed {
		t.Fatalf("third Close state: pending=%d rootClosed=%v contextClosed=%v, want 1/false/false",
			len(ctx.pendingLValueCleanup), root.closed, ctx.closed)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("fourth Close should finish reentrant cleanup and Environment teardown: %v", err)
	}
	if len(ctx.pendingLValueCleanup) != 0 || !root.closed || !ctx.closed {
		t.Fatalf("final state: pending=%d rootClosed=%v contextClosed=%v, want 0/true/true",
			len(ctx.pendingLValueCleanup), root.closed, ctx.closed)
	}
	if secondState.attempts != 2 || secondState.successes != 1 {
		t.Fatalf("reentrant cleanup attempts/successes = %d/%d, want 2/1", secondState.attempts, secondState.successes)
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup tokens after final Close = %d, want 0", got)
	}
}
