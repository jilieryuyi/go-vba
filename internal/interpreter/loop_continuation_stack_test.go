package interpreter

import (
	"errors"
	"testing"
)

func TestPushLoopContinuationRetainsOuterAfterInnerFaultWithoutRearm(t *testing.T) {
	ctx := &EvaluationContext{}
	innerErr := errors.New("inner continuation failed")
	innerCalls := 0
	outerCalls := 0

	ctx.pushLoopContinuation(func(bool, *goSubFrameCursor) error {
		innerCalls++
		return innerErr
	})
	ctx.pushLoopContinuation(func(bool, *goSubFrameCursor) error {
		outerCalls++
		return nil
	})

	// Resume consumes the pending callback before invoking it.
	pending := ctx.resumeState.loopContinuation
	ctx.resumeState.loopContinuation = nil
	if err := pending(false, &goSubFrameCursor{}); !errors.Is(err, innerErr) {
		t.Fatalf("first continuation error = %v, want %v", err, innerErr)
	}
	if ctx.resumeState.loopContinuation == nil {
		t.Fatal("outer loop continuation was discarded after an inner fault")
	}

	pending = ctx.resumeState.loopContinuation
	ctx.resumeState.loopContinuation = nil
	if err := pending(false, &goSubFrameCursor{}); err != nil {
		t.Fatalf("resumed outer continuation: %v", err)
	}
	if innerCalls != 1 {
		t.Fatalf("inner continuation calls = %d, want 1", innerCalls)
	}
	if outerCalls != 1 {
		t.Fatalf("outer continuation calls = %d, want 1", outerCalls)
	}
}

func TestPushLoopContinuationRunsRearmedInnerBeforeOuter(t *testing.T) {
	ctx := &EvaluationContext{}
	innerErr := errors.New("inner continuation failed")
	var order []string

	ctx.pushLoopContinuation(func(bool, *goSubFrameCursor) error {
		order = append(order, "inner")
		ctx.pushLoopContinuation(func(bool, *goSubFrameCursor) error {
			order = append(order, "rearmed")
			return nil
		})
		return innerErr
	})
	ctx.pushLoopContinuation(func(bool, *goSubFrameCursor) error {
		order = append(order, "outer")
		return nil
	})

	pending := ctx.resumeState.loopContinuation
	ctx.resumeState.loopContinuation = nil
	if err := pending(false, &goSubFrameCursor{}); !errors.Is(err, innerErr) {
		t.Fatalf("first continuation error = %v, want %v", err, innerErr)
	}

	pending = ctx.resumeState.loopContinuation
	ctx.resumeState.loopContinuation = nil
	if err := pending(false, &goSubFrameCursor{}); err != nil {
		t.Fatalf("resumed continuation stack: %v", err)
	}
	if len(order) != 3 || order[0] != "inner" || order[1] != "rearmed" || order[2] != "outer" {
		t.Fatalf("continuation order = %v, want [inner rearmed outer]", order)
	}
}
