package interpreter

import (
	"errors"
	"testing"
)

func TestPendingGoSubFramesRestorePreviousScope(t *testing.T) {
	ctx := &EvaluationContext{}
	outer := []goSubReturnFrame{{pc: 7}}
	inner := []goSubReturnFrame{{pc: 11}}
	ctx.resumeState.pendingGoSubFrames = append([]goSubReturnFrame(nil), outer...)

	err := ctx.withPendingGoSubFrames(inner, func() error {
		if len(ctx.resumeState.pendingGoSubFrames) != 1 || ctx.resumeState.pendingGoSubFrames[0].pc != 11 {
			t.Fatalf("inner scope = %#v, want inner frame", ctx.resumeState.pendingGoSubFrames)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scope execution: %v", err)
	}
	if len(ctx.resumeState.pendingGoSubFrames) != 1 || ctx.resumeState.pendingGoSubFrames[0].pc != 7 {
		t.Fatalf("outer scope was not restored: %#v", ctx.resumeState.pendingGoSubFrames)
	}
}

func TestPendingGoSubFramesRestoreAfterNestedError(t *testing.T) {
	ctx := &EvaluationContext{}
	outer := []goSubReturnFrame{{pc: 3}}
	wantErr := errors.New("continuation failed")
	ctx.resumeState.pendingGoSubFrames = append([]goSubReturnFrame(nil), outer...)

	err := ctx.withPendingGoSubFrames([]goSubReturnFrame{{pc: 9}}, func() error {
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if len(ctx.resumeState.pendingGoSubFrames) != 1 || ctx.resumeState.pendingGoSubFrames[0].pc != 3 {
		t.Fatalf("outer scope was not restored after error: %#v", ctx.resumeState.pendingGoSubFrames)
	}
}

func TestPendingGoSubFramesRestoreAfterPanic(t *testing.T) {
	ctx := &EvaluationContext{}
	ctx.resumeState.pendingGoSubFrames = []goSubReturnFrame{{pc: 5}}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected continuation panic")
			}
		}()
		_ = ctx.withPendingGoSubFrames([]goSubReturnFrame{{pc: 12}}, func() error {
			panic("continuation panic")
		})
	}()
	if len(ctx.resumeState.pendingGoSubFrames) != 1 || ctx.resumeState.pendingGoSubFrames[0].pc != 5 {
		t.Fatalf("outer scope was not restored after panic: %#v", ctx.resumeState.pendingGoSubFrames)
	}
}
