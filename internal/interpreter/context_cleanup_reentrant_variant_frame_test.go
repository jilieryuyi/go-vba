package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type teardownReentrantObject struct {
	onClose func()
	calls   *int
}

func (o *teardownReentrantObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &teardownReentrantObject{onClose: o.onClose, calls: o.calls}, nil
}

func (o *teardownReentrantObject) Close() error {
	if o.calls != nil {
		*o.calls++
	}
	if o.onClose != nil {
		callback := o.onClose
		o.onClose = nil
		callback()
	}
	return nil
}

func TestEvaluationContextCloseRetainsVariantRegisteredDuringVariantCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lateCalls := 0
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
		ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{
			onClose: func() {
				ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
					ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{calls: &lateCalls})))
			},
		})),
	)

	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("initial Variant cleanup tokens=%d, want 1", got)
	}
	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want retained teardown obligation", err)
	}
	if lateCalls != 0 {
		t.Fatalf("late Variant Release calls during first Close = %d, want 0 (new batch is deferred)", lateCalls)
	}
	if len(ctx.pendingVariantCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: pending variants=%d closed=%v closing=%v", len(ctx.pendingVariantCleanup), ctx.closed, ctx.closing)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("Variant cleanup tokens after reentrant enqueue=%d, want 1 (the original was released; only the deferred batch remains)", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if lateCalls != 1 || len(ctx.pendingVariantCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: late Releases=%d pending=%d closed=%v", lateCalls, len(ctx.pendingVariantCleanup), ctx.closed)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 0 {
		t.Fatalf("Variant cleanup tokens after retry=%d, want 0", got)
	}
}

func TestEvaluationContextCloseRetainsFrameRegisteredDuringFrameCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lateCalls := 0
	lateFrame := NewEnvironment()
	if err := lateFrame.Declare("late", runtime.ObjectValue(&teardownReentrantObject{calls: &lateCalls}), false); err != nil {
		t.Fatal(err)
	}

	frame := NewEnvironment()
	if err := frame.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
		onClose: func() {
			ctx.retainPendingFrameCleanup(lateFrame)
		},
	}), false); err != nil {
		t.Fatal(err)
	}
	ctx.retainPendingFrameCleanup(frame)

	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want retained frame obligation", err)
	}
	if lateCalls != 0 {
		t.Fatalf("late frame Release calls during first Close = %d, want 0", lateCalls)
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: pending frames=%d closed=%v closing=%v",
			len(ctx.pendingFrameCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if lateCalls != 1 || len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: late Releases=%d pending=%d closed=%v",
			lateCalls, len(ctx.pendingFrameCleanup), ctx.closed)
	}
}

var errVariantCleanupTransient = errors.New("temporary Variant cleanup failure")

type variantCleanupRetryState struct {
	attempts int
}

type variantCleanupRetryObject struct {
	state *variantCleanupRetryState
}

func (*variantCleanupRetryObject) VBATypeName() string { return "VariantCleanupRetry" }

func (o *variantCleanupRetryObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &variantCleanupRetryObject{state: o.state}, nil
}

func (o *variantCleanupRetryObject) Close() error {
	o.state.attempts++
	if o.state.attempts == 1 {
		return errVariantCleanupTransient
	}
	return nil
}

func TestEvaluationContextVariantCleanupRetainsTokenAcrossFailureRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &variantCleanupRetryState{}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
		ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &variantCleanupRetryObject{state: state})))
	entry := ctx.pendingVariantCleanup[0]
	if entry.token == nil || entry.token.Owner() != cleanupOwnerVariant {
		t.Fatalf("initial Variant token = %#v, want owner %q", entry.token, cleanupOwnerVariant)
	}
	tokenID := entry.token.ID()

	if err := ctx.Close(); !errors.Is(err, errVariantCleanupTransient) {
		t.Fatalf("first Close = %v, want Variant cleanup failure", err)
	}
	if len(ctx.pendingVariantCleanup) != 1 || ctx.pendingVariantCleanup[0].token != entry.token ||
		entry.token.ID() != tokenID || entry.token.Owner() != cleanupOwnerVariant {
		t.Fatal("failed Variant cleanup did not preserve its original tracked entry and token")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("pending Variant tokens after failure=%d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if state.attempts != 2 || len(ctx.pendingVariantCleanup) != 0 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 0 || !ctx.closed {
		t.Fatalf("final Variant cleanup state: attempts=%d queue=%d tokens=%d closed=%v",
			state.attempts, len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant), ctx.closed)
	}
}
