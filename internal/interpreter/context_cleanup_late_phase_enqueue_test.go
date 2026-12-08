package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseRetainsFrameEnqueuedByRootEnvironmentCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lateCalls := 0
	lateFrame := NewEnvironment()
	if err := lateFrame.Declare("late", runtime.ObjectValue(&teardownReentrantObject{calls: &lateCalls}), false); err != nil {
		t.Fatalf("declare late activation object: %v", err)
	}

	if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
		onClose: func() {
			ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, lateFrame)
		},
	}), false); err != nil {
		t.Fatalf("declare root cleanup trigger: %v", err)
	}

	// Root/current environments are closed after the pending-frame phase.
	// A callback here therefore registers work in a phase that has already
	// passed; Close must retain it and leave the context retryable.
	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want deferred teardown obligation", err)
	}
	if lateCalls != 0 {
		t.Fatalf("late activation Release calls during first Close = %d, want 0", lateCalls)
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: pending frames=%d closed=%v closing=%v",
			len(ctx.pendingFrameCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain late activation: %v", err)
	}
	if lateCalls != 1 || len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: late Releases=%d pending frames=%d closed=%v",
			lateCalls, len(ctx.pendingFrameCleanup), ctx.closed)
	}
}
