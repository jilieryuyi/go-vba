package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/procedure_frame_cleanup_aggregate_retry_test.go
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

// Source: internal/interpreter/procedure_frame_cleanup_batch_test.go
// pendingFrameCleanupTokens counts procedure-frame obligations regardless of
// which owner currently holds the token. A failed activation transfers its
// Environment token to the retry owner, so the pre-transfer owner alone is not
// a complete count.
func (c *EvaluationContext) pendingFrameCleanupTokens() int {
	if c == nil || c.cleanupDependencies == nil {
		return 0
	}
	return c.cleanupDependencies.PendingFor(cleanupOwnerProcedureFrame) +
		c.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry)
}

func TestContextCloseContinuesAfterOnePendingActivationCleanupPanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	failedState := &procedureActivationPanicNilReleaseState{}
	completedState := &procedureActivationPanicNilReleaseState{neverPanic: true}

	failedFrame := NewEnvironment()
	if err := failedFrame.Declare("owned", runtime.ObjectValue(&procedureActivationPanicNilReleaseObject{state: failedState}), false); err != nil {
		t.Fatalf("declare failing activation object: %v", err)
	}
	completedFrame := NewEnvironment()
	if err := completedFrame.Declare("owned", runtime.ObjectValue(&procedureActivationPanicNilReleaseObject{state: completedState}), false); err != nil {
		t.Fatalf("declare succeeding activation object: %v", err)
	}

	// The first frame models an inner activation whose Release panics once.
	// The second models an outer activation that must still be visited during
	// the same detached cleanup batch. Use the real handoff so each activation
	// also registers the dependency token the assertions below track.
	if err := ctx.retainPendingFrameCleanup(failedFrame); err != nil {
		t.Fatalf("retain failing activation: %v", err)
	}
	if err := ctx.retainPendingFrameCleanup(completedFrame); err != nil {
		t.Fatalf("retain completing activation: %v", err)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Context.Close should report the activation cleanup panic")
	}
	if failedState.attempts != 1 || failedState.successes != 0 {
		t.Fatalf("failing activation attempts=%d successes=%d, want 1/0", failedState.attempts, failedState.successes)
	}
	if completedState.attempts != 1 || completedState.successes != 1 {
		t.Fatalf("later activation attempts=%d successes=%d, want 1/1", completedState.attempts, completedState.successes)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activations after partial batch = %d, want only the failed activation", len(ctx.pendingFrameCleanup))
	}
	// A failed activation hands its Environment token to the retry owner, so the
	// obligation survives the batch under either key. Assert the total rather
	// than the pre-transfer owner alone.
	if got := ctx.pendingFrameCleanupTokens(); got != 1 {
		t.Fatalf("pending procedure-frame dependency tokens=%d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should retry only the failed activation: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("pending activations after retry = %d, want 0", len(ctx.pendingFrameCleanup))
	}
	if got := ctx.pendingFrameCleanupTokens(); got != 0 {
		t.Fatalf("procedure-frame dependency tokens after retry=%d, want 0", got)
	}
	if failedState.attempts != 2 || failedState.successes != 1 {
		t.Fatalf("retried activation attempts=%d successes=%d, want 2/1", failedState.attempts, failedState.successes)
	}
	if completedState.attempts != 1 || completedState.successes != 1 {
		t.Fatalf("completed activation was released again: attempts=%d successes=%d", completedState.attempts, completedState.successes)
	}
}

// Source: internal/interpreter/procedure_frame_cleanup_panic_payload_test.go
type activationPanicPayloadState struct {
	attempts int
	releases int
	payload  any
	panicNil bool
}

type activationPanicPayloadObject struct {
	state *activationPanicPayloadState
}

func (*activationPanicPayloadObject) VBATypeName() string { return "ActivationPanicPayload" }

func (o *activationPanicPayloadObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &activationPanicPayloadObject{state: o.state}, nil
}

func (o *activationPanicPayloadObject) Close() error {
	o.state.attempts++
	if o.state.attempts == 1 {
		if o.state.panicNil {
			panic(nil)
		}
		panic(o.state.payload)
	}
	o.state.releases++
	return nil
}

func TestContextClosePreservesNonErrorActivationCleanupPanicPayload(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	payload := struct {
		Operation string
		Code      int
	}{Operation: "native Release", Code: 17}
	state := &activationPanicPayloadState{payload: payload}

	frame := NewEnvironment()
	if err := frame.Declare("owned", runtime.ObjectValue(&activationPanicPayloadObject{state: state}), false); err != nil {
		t.Fatalf("declare activation object: %v", err)
	}
	ctx.pendingFrameCleanup = []*Environment{frame}

	err := ctx.Close()
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("first Close error = %T (%v), want InterpreterCallbackPanicError", err, err)
	}
	if panicErr.Value != payload {
		t.Fatalf("preserved panic payload = %#v, want %#v", panicErr.Value, payload)
	}
	if state.attempts != 1 || state.releases != 0 {
		t.Fatalf("first cleanup attempts/releases = %d/%d, want 1/0", state.attempts, state.releases)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activation frames = %d, want 1", len(ctx.pendingFrameCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry the failed Release: %v", err)
	}
	if state.attempts != 2 || state.releases != 1 || len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("final cleanup attempts/releases/pending = %d/%d/%d, want 2/1/0", state.attempts, state.releases, len(ctx.pendingFrameCleanup))
	}
}

func TestContextCloseContainsNilActivationCleanupPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &activationPanicPayloadState{panicNil: true}

	frame := NewEnvironment()
	if err := frame.Declare("owned", runtime.ObjectValue(&activationPanicPayloadObject{state: state}), false); err != nil {
		t.Fatalf("declare activation object: %v", err)
	}
	ctx.pendingFrameCleanup = []*Environment{frame}

	err := ctx.Close()
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Close error = %T (%v), want InterpreterCallbackPanicError for panic(nil)", err, err)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activation frames = %d, want 1", len(ctx.pendingFrameCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after panic(nil): %v", err)
	}
	if state.attempts != 2 || state.releases != 1 {
		t.Fatalf("cleanup attempts/releases = %d/%d, want 2/1", state.attempts, state.releases)
	}
}

// Source: internal/interpreter/procedure_frame_cleanup_reentrant_enqueue_test.go
type activationCleanupEnqueueState struct {
	attempts int
	releases int
}

type activationCleanupEnqueueObject struct {
	ctx       *EvaluationContext
	state     *activationCleanupEnqueueState
	nextState *activationCleanupEnqueueState
	enqueue   bool
}

func (*activationCleanupEnqueueObject) VBATypeName() string {
	return "ActivationCleanupEnqueue"
}

func (o *activationCleanupEnqueueObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &activationCleanupEnqueueObject{ctx: o.ctx, state: o.state, nextState: o.nextState, enqueue: o.enqueue}, nil
}

func (o *activationCleanupEnqueueObject) Close() error {
	o.state.attempts++
	if o.enqueue {
		o.enqueue = false
		next := NewEnvironment()
		if err := next.Declare("owned", runtime.ObjectValue(&activationCleanupEnqueueObject{
			ctx: o.ctx,
			state: o.nextState,
		}), false); err != nil {
			return err
		}
		o.ctx.retainPendingFrameCleanup(next)
	}
	o.state.releases++
	return nil
}

func TestContextCloseRetainsActivationEnqueuedDuringDetachedCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &activationCleanupEnqueueState{}
	nextState := &activationCleanupEnqueueState{}
	first := NewEnvironment()
	if err := first.Declare("owned", runtime.ObjectValue(&activationCleanupEnqueueObject{
		ctx: ctx,
		state: state,
		nextState: nextState,
		enqueue: true,
	}), false); err != nil {
		t.Fatalf("declare first activation object: %v", err)
	}
	ctx.retainPendingFrameCleanup(first)

	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close should report newly registered activation cleanup work")
	}
	if state.attempts != 1 || state.releases != 1 {
		t.Fatalf("first activation attempts/releases = %d/%d, want 1/1", state.attempts, state.releases)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("newly enqueued activation frames = %d, want 1 retained frame", len(ctx.pendingFrameCleanup))
	}
	if ctx.closed {
		t.Fatal("context marked closed while a callback-enqueued activation remained")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain callback-enqueued activation: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("pending activation frames after retry = %d, want 0", len(ctx.pendingFrameCleanup))
	}
	if nextState.attempts != 1 || nextState.releases != 1 {
		t.Fatalf("callback-enqueued activation attempts/releases = %d/%d, want 1/1", nextState.attempts, nextState.releases)
	}
	if !ctx.closed {
		t.Fatal("context was not closed after all callback-enqueued cleanup completed")
	}
}

// Source: internal/interpreter/procedure_frame_cleanup_token_identity_test.go
var errProcedureFrameTokenRetry = errors.New("procedure frame release failed once")

type procedureFrameTokenRetryState struct {
	attempts int
	closed   bool
}

type procedureFrameTokenRetryObject struct {
	state  *procedureFrameTokenRetryState
	closed bool
}

func (*procedureFrameTokenRetryObject) VBATypeName() string { return "ProcedureFrameTokenRetry" }

func (o *procedureFrameTokenRetryObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &procedureFrameTokenRetryObject{state: o.state}, nil
}

func (o *procedureFrameTokenRetryObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.attempts++
	if o.state.attempts == 1 {
		return errProcedureFrameTokenRetry
	}
	o.closed = true
	o.state.closed = true
	return nil
}

func TestProcedureFrameCleanupKeepsTokenIdentityAcrossRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	object := &procedureFrameTokenRetryObject{state: &procedureFrameTokenRetryState{}}
	frame := NewEnvironment()
	if err := frame.Declare("owned", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare owned object: %v", err)
	}

	if err := ctx.retainPendingFrameCleanup(frame); err != nil {
		t.Fatalf("retain procedure frame: %v", err)
	}
	token := frame.contextCleanupToken
	if token == nil {
		t.Fatal("procedure frame handoff did not register a cleanup token")
	}
	tokenID := token.ID()
	if tokenID == 0 || token.Owner() != cleanupOwnerProcedureFrame {
		t.Fatalf("initial token = id %d owner %q, want non-zero ID and procedure-frame owner", tokenID, token.Owner())
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, errProcedureFrameTokenRetry) {
		t.Fatalf("first Close error = %v, want transient frame cleanup failure", firstErr)
	}
	if frame.contextCleanupToken != token {
		t.Fatal("failed frame cleanup replaced or detached its original token")
	}
	if got := token.ID(); got != tokenID {
		t.Fatalf("token ID after failed cleanup = %d, want stable ID %d", got, tokenID)
	}
	if got := token.Owner(); got != cleanupOwnerEnvironmentRetry {
		t.Fatalf("token owner after failed cleanup = %q, want %q", got, cleanupOwnerEnvironmentRetry)
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.pendingFrameCleanup[0] != frame {
		t.Fatalf("retry queue = %#v, want exactly the original frame", ctx.pendingFrameCleanup)
	}
	snapshot := ctx.cleanupDependencies.PendingTokens()
	if len(snapshot) != 1 || snapshot[0].ID != tokenID || snapshot[0].Owner != cleanupOwnerEnvironmentRetry {
		t.Fatalf("pending token snapshot after failure = %#v, want original token under retry owner", snapshot)
	}
	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueMismatches) != 0 {
		t.Fatalf("valid procedure-frame retry ownership changed aggregate queue accounting: %+v", diagnostics.QueueMismatches)
	}
	if len(diagnostics.QueueTokenMismatches) != 0 {
		t.Fatalf("valid procedure-frame retry ownership was diagnosed as a queue mismatch: %+v", diagnostics.QueueTokenMismatches)
	}
	if len(diagnostics.QueueTokenIDs["procedure-frame"]) != 1 ||
		diagnostics.QueueTokenIDs["procedure-frame"][0] != tokenID {
		t.Fatalf("procedure-frame queue token snapshot = %#v, want original token ID %d",
			diagnostics.QueueTokenIDs["procedure-frame"], tokenID)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should complete retained frame cleanup: %v", err)
	}
	if object.state.attempts != 2 || !object.state.closed {
		t.Fatalf("object cleanup attempts=%d closed=%v, want 2/true", object.state.attempts, object.state.closed)
	}
	if frame.contextCleanupToken != nil {
		t.Fatal("successful frame cleanup retained its Environment token")
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup tokens after retry = %d, want 0", got)
	}
	if !ctx.closed {
		t.Fatal("context did not finish closing after the retained frame was released")
	}
}

func TestCleanupDiagnosticsDoesNotUseUnrelatedEnvironmentRetryForFrameQueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	frame := NewEnvironment()
	ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, frame)

	// This token represents an unrelated Environment (for example a module
	// or project scope). Its retry state must not satisfy the frame queue's
	// aggregate dependency count.
	unrelated := NewEnvironment()
	token, err := ctx.ensureEnvironmentCleanupToken(unrelated, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatalf("register unrelated Environment token: %v", err)
	}
	if err := token.TransferFrom(cleanupOwnerEnvironment, cleanupOwnerEnvironmentRetry); err != nil {
		t.Fatalf("transfer unrelated Environment token to retry owner: %v", err)
	}

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueMismatches) != 1 {
		t.Fatalf("aggregate queue mismatches = %d, want 1: %+v", len(diagnostics.QueueMismatches), diagnostics.QueueMismatches)
	}
	mismatch := diagnostics.QueueMismatches[0]
	if mismatch.Queue != "procedure-frame" || mismatch.QueueEntries != 1 || mismatch.DependencyTokens != 0 {
		t.Fatalf("unrelated retry token masked missing frame dependency: %+v", mismatch)
	}
	if len(diagnostics.QueueTokenMismatches) != 1 ||
		diagnostics.QueueTokenMismatches[0].Queue != "procedure-frame" ||
		diagnostics.QueueTokenMismatches[0].Reason != "missing token" {
		t.Fatalf("missing frame token diagnostic = %+v", diagnostics.QueueTokenMismatches)
	}
}

// Source: internal/interpreter/procedure_frame_panic_cleanup_retry_test.go
func TestProcedureFrameCleanupFailureDuringPanicIsRetriedByContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("simulated host panic with Release failure")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "ProcedurePanicCleanupRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InvokePanic",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("PanicNow()"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &environmentOwnedObjectState{failNext: 2}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.Evaluate(parseExpressionForContext("InvokePanic(sourceObject)"))
	}()
	if recovered != "simulated host panic with Release failure" {
		t.Fatalf("recovered panic = %#v, want original host panic", recovered)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("retained activation cleanup scopes = %d, want 1", len(ctx.pendingFrameCleanup))
	}
	if state.releases != 0 {
		t.Fatalf("successful Releases before retry = %d, want 0 because the only activation Release failed", state.releases)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame state leaked after panic: callDepth=%d executeDepth=%d callStack=%d",
			ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}

	// Context teardown retries the retained activation before releasing its
	// parent environment. The original panic has already propagated unchanged.
	if err := ctx.Close(); err == nil {
		t.Fatal("first context Close should report the second transient activation Release failure")
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activation cleanup scopes after failed Close = %d, want 1", len(ctx.pendingFrameCleanup))
	}
	if state.releases != 0 {
		t.Fatalf("successful Releases after first context Close = %d, want 0 while the failed activation still blocks parent Environment teardown", state.releases)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close should complete retained activation cleanup: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("pending activation cleanup scopes after final Close = %d, want 0", len(ctx.pendingFrameCleanup))
	}
	if state.releases != 2 {
		t.Fatalf("final Release count = %d, want activation + caller references (2)", state.releases)
	}
}


type procedureActivationPanicNilReleaseState struct {
	attempts  int
	successes int
	// neverPanic models an activation whose Release succeeds on the first
	// attempt. Without it every state panics once, so a batch test could not
	// distinguish a failing activation from a succeeding one.
	neverPanic bool
}

type procedureActivationPanicNilReleaseObject struct {
	state  *procedureActivationPanicNilReleaseState
	closed bool
}

func (o *procedureActivationPanicNilReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &procedureActivationPanicNilReleaseObject{state: o.state}, nil
}

func (o *procedureActivationPanicNilReleaseObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.attempts++
	if o.state.attempts == 1 && !o.state.neverPanic {
		panic(nil)
	}
	o.closed = true
	o.state.successes++
	return nil
}

func TestProcedureFramePanicNilReleaseIsRetriedByContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("original host panic must survive activation cleanup")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}
	module := &ast.Module{
		Name: "ProcedurePanicNilCleanupRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InvokePanic",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("PanicNow()"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &procedureActivationPanicNilReleaseState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&procedureActivationPanicNilReleaseObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.Evaluate(parseExpressionForContext("InvokePanic(sourceObject)"))
	}()
	if recovered != "original host panic must survive activation cleanup" {
		t.Fatalf("recovered panic = %#v, want original host panic", recovered)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("retained procedure activations = %d, want 1", len(ctx.pendingFrameCleanup))
	}
	if state.attempts != 1 || state.successes != 0 {
		t.Fatalf("activation Release attempts=%d successes=%d, want one panic(nil) attempt and no success", state.attempts, state.successes)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter state leaked: callDepth=%d executeDepth=%d callStack=%d",
			ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry retained activation cleanup: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("retained activations after Close = %d, want 0", len(ctx.pendingFrameCleanup))
	}
	if state.attempts != 3 || state.successes != 2 {
		t.Fatalf("Release attempts=%d successes=%d after retry, want 3 and 2 (activation failure, activation retry, caller release)", state.attempts, state.successes)
	}
}


type procedureActivationRetryPanicState struct {
	attempts int
	successes int
}

type procedureActivationRetryPanicObject struct {
	state *procedureActivationRetryPanicState
	closed bool
}

func (o *procedureActivationRetryPanicObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &procedureActivationRetryPanicObject{state: o.state}, nil
}

func (o *procedureActivationRetryPanicObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.attempts++
	switch o.state.attempts {
	case 1:
		return errors.New("initial activation Release failure")
	case 2:
		panic("panic during Context.Close activation retry")
	default:
		o.closed = true
		o.state.successes++
		return nil
	}
}

func TestContextCloseRetainsActivationWhenRetryReleasePanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("original procedure panic")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}
	module := &ast.Module{
		Name: "ProcedureCleanupRetryPanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InvokePanic",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("PanicNow()"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &procedureActivationRetryPanicState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&procedureActivationRetryPanicObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.Evaluate(parseExpressionForContext("InvokePanic(sourceObject)"))
	}()
	if recovered != "original procedure panic" {
		t.Fatalf("procedure panic = %#v, want original panic", recovered)
	}
	if len(ctx.pendingFrameCleanup) != 1 || state.attempts != 1 {
		t.Fatalf("after invocation unwind: pending frames=%d release attempts=%d, want 1/1", len(ctx.pendingFrameCleanup), state.attempts)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Context.Close should report the injected cleanup panic")
	}
	// The panicking retry retains the activation, and the frame-phase gate stops
	// this pass before the Environment releases the caller's own reference. Only
	// the second Close retries the activation and then releases the caller.
	if len(ctx.pendingFrameCleanup) != 1 || state.attempts != 2 || state.successes != 0 {
		t.Fatalf("after panicking retry: pending frames=%d attempts=%d successes=%d, want 1/2/0",
			len(ctx.pendingFrameCleanup), state.attempts, state.successes)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should finish activation cleanup: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 || state.attempts != 4 || state.successes != 2 {
		t.Fatalf("after final retry: pending frames=%d attempts=%d successes=%d, want 0/4/2",
			len(ctx.pendingFrameCleanup), state.attempts, state.successes)
	}
}

// Source: internal/interpreter/procedure_frame_panic_cleanup_test.go
func TestProcedureFrameReleasesByValObjectWhenBuiltinPanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("simulated host panic")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "ProcedurePanicCleanup",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InvokePanic",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("PanicNow()"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	if state.clones != 1 {
		t.Fatalf("source object AddRef count = %d, want 1", state.clones)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.Evaluate(parseExpressionForContext("InvokePanic(sourceObject)"))
	}()
	if recovered != "simulated host panic" {
		t.Fatalf("recovered panic = %#v, want original host panic", recovered)
	}

	// The source slot and ByVal activation parameter each acquired one
	// independent reference. Panic unwinding must close the activation while
	// preserving the original panic value and the caller's reference.
	if state.clones != 2 {
		t.Fatalf("AddRef count after panic = %d, want 2", state.clones)
	}
	if state.releases != 1 {
		t.Fatalf("Release count after panic = %d, want activation parameter released once", state.releases)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame state leaked after panic: callDepth=%d executeDepth=%d callStack=%d",
			ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}
	if ctx.Variables != ctx.rootVariables {
		t.Fatal("caller variable environment was not restored after panic")
	}
	if _, err := ctx.Variables.Get("sourceObject"); err != nil {
		t.Fatalf("caller object was invalidated by callee cleanup: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("final Release count = %d, want 2", state.releases)
	}
}


func TestProcedurePanicRestoresCallerResumeAndStaticActivationState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("callee panic after installing its own handler")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}

	module := &ast.Module{
		Name: "NestedResumeStatePanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("InstallHandlerThenPanic", ast.SubProcedure, nil, nil,
				"On Error GoTo CalleeHandler\nPanicNow()\nCalleeHandler:\nResume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	moduleState := ctx.modules[normalizeIdentifier(module.Name)]
	callerStatic := NewEnvironment()
	callerResume := resumeExecutionState{
		resumeNext: true,
		index:      19,
		continuation: []ast.Statement{
			&ast.LabelStatement{Name: "CallerContinuation"},
		},
	}
	ctx.resumeState = callerResume.clone()
	ctx.currentStaticLocals = callerStatic
	ctx.currentProcedureStatic = true
	ctx.Options = semantic.ModuleOptions{Explicit: true, Compare: semantic.CompareText}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.invokeProcedureDeclaration(moduleState.procedures[normalizeIdentifier("InstallHandlerThenPanic")], moduleState, nil)
	}()
	if recovered != "callee panic after installing its own handler" {
		t.Fatalf("recovered panic = %#v, want original callee panic", recovered)
	}

	if !ctx.resumeState.resumeNext || ctx.resumeState.handlerActive || ctx.resumeState.errorLabel != "" {
		t.Fatalf("caller error mode was not restored: ResumeNext=%t HandlerActive=%t ErrorLabel=%q",
			ctx.resumeState.resumeNext, ctx.resumeState.handlerActive, ctx.resumeState.errorLabel)
	}
	if ctx.resumeState.index != 19 || len(ctx.resumeState.continuation) != 1 {
		t.Fatalf("caller continuation metadata was lost: index=%d continuation=%#v",
			ctx.resumeState.index, ctx.resumeState.continuation)
	}
	if label, ok := ctx.resumeState.continuation[0].(*ast.LabelStatement); !ok || label.Name != "CallerContinuation" {
		t.Fatalf("caller continuation was replaced: %#v", ctx.resumeState.continuation)
	}
	if ctx.currentStaticLocals != callerStatic || !ctx.currentProcedureStatic {
		t.Fatal("caller Static-local activation state was not restored")
	}
	if ctx.currentModule != nil || ctx.Variables != ctx.rootVariables {
		t.Fatal("caller module or variable environment was not restored")
	}
	if !ctx.Options.Explicit || ctx.Options.Compare != semantic.CompareText {
		t.Fatalf("caller module options were not restored: %+v", ctx.Options)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 || ctx.projectExecution.depth() != 0 {
		t.Fatalf("procedure state leaked after panic: callDepth=%d executeDepth=%d callStack=%d projectDepth=%d",
			ctx.callDepth, ctx.executeDepth, len(ctx.callStack), ctx.projectExecution.depth())
	}
}
