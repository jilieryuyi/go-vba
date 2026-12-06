package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestWithResumeContinuationContextRestoresStateAfterError(t *testing.T) {
	ctx := &EvaluationContext{
		resumeState: resumeExecutionState{handlerActive: true},
		withStack: []runtime.Variant{{}},
		withCellStack: []*variable{nil},
	}
	wantErr := errors.New("replay failed")

	err := ctx.withResumeContinuationContext([]runtime.Variant{{}, {}}, []*variable{nil, nil}, func() error {
		if len(ctx.withStack) != 3 || len(ctx.withCellStack) != 3 {
			t.Fatalf("temporary With depths = %d/%d, want 3/3", len(ctx.withStack), len(ctx.withCellStack))
		}
		ctx.resumeState.handlerActive = false
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if len(ctx.withStack) != 1 || len(ctx.withCellStack) != 1 {
		t.Fatalf("With depths after error = %d/%d, want 1/1", len(ctx.withStack), len(ctx.withCellStack))
	}
	if !ctx.resumeState.handlerActive {
		t.Fatal("handler-active state was not restored after error")
	}
}

func TestWithResumeContinuationContextRestoresStateAfterPanic(t *testing.T) {
	ctx := &EvaluationContext{
		resumeState: resumeExecutionState{handlerActive: false},
		withStack: []runtime.Variant{{}},
		withCellStack: []*variable{nil},
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected replay panic")
			}
		}()
		_ = ctx.withResumeContinuationContext([]runtime.Variant{{}}, []*variable{nil}, func() error {
			ctx.resumeState.handlerActive = true
			panic("replay panic")
		})
	}()
	if len(ctx.withStack) != 1 || len(ctx.withCellStack) != 1 {
		t.Fatalf("With depths after panic = %d/%d, want 1/1", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler-active state was not restored after panic")
	}
}
