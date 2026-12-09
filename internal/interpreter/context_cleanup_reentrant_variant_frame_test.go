package interpreter

import (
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
		ctx.trackVariantCleanup(runtime.ObjectValue(&teardownReentrantObject{
			onClose: func() {
				ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
					ctx.trackVariantCleanup(runtime.ObjectValue(&teardownReentrantObject{calls: &lateCalls})))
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
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 2 {
		t.Fatalf("Variant cleanup tokens after reentrant enqueue=%d, want 2", got)
	}
	if false {
		t.Fatalf("after first Close: pending variants=%d closed=%v closing=%v",
			len(ctx.pendingVariantCleanup), ctx.closed, ctx.closing)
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
	if false {
		t.Fatalf("after retry: late Releases=%d pending=%d closed=%v",
			lateCalls, len(ctx.pendingVariantCleanup), ctx.closed)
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
			ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, lateFrame)
		},
	}), false); err != nil {
		t.Fatal(err)
	}
	ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, frame)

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
