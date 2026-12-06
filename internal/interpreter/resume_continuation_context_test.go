package interpreter

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestWithResumeContinuationContextRestoresStateAfterError(t *testing.T) {
	ctx := &EvaluationContext{
		resumeState: resumeExecutionState{handlerActive: true},
		withStack: []runtime.Variant{runtime.String("caller")},
		withCellStack: []*variable{&variable{}},
	}
	wantErr := errors.New("replay failed")

	beforeWith := append([]runtime.Variant(nil), ctx.withStack...)
	beforeCells := append([]*variable(nil), ctx.withCellStack...)
	err := ctx.withResumeContinuationContext([]runtime.Variant{runtime.String("nested"), runtime.String("nested-2")}, []*variable{nil, nil}, func() error {
		if len(ctx.withStack) != 3 || len(ctx.withCellStack) != 3 {
			t.Fatalf("temporary With depths = %d/%d, want 3/3", len(ctx.withStack), len(ctx.withCellStack))
		}
		ctx.withStack[0] = runtime.String("corrupted")
		ctx.withStack = ctx.withStack[1:]
		ctx.withCellStack = nil
		ctx.resumeState.handlerActive = false
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if !reflect.DeepEqual(ctx.withStack, beforeWith) || !reflect.DeepEqual(ctx.withCellStack, beforeCells) {
		t.Fatalf("caller With stacks were not restored: values=%#v cells=%#v", ctx.withStack, ctx.withCellStack)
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

func TestWithWithContextRestoresCompleteStacksAfterNestedMutation(t *testing.T) {
	callerCell := &variable{}
	ctx := &EvaluationContext{
		withStack: []runtime.Variant{runtime.String("outer")},
		withCellStack: []*variable{callerCell},
	}
	beforeWith := append([]runtime.Variant(nil), ctx.withStack...)
	beforeCells := append([]*variable(nil), ctx.withCellStack...)

	wantErr := errors.New("nested block failed")
	err := ctx.withWithContext([]runtime.Variant{runtime.String("inner")}, []*variable{nil}, func() error {
		if len(ctx.withStack) != 2 || len(ctx.withCellStack) != 2 {
			t.Fatalf("nested With depths = %d/%d, want 2/2", len(ctx.withStack), len(ctx.withCellStack))
		}
		ctx.withStack[0] = runtime.String("overwritten")
		ctx.withStack = ctx.withStack[:0]
		ctx.withCellStack = nil
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if !reflect.DeepEqual(ctx.withStack, beforeWith) || !reflect.DeepEqual(ctx.withCellStack, beforeCells) {
		t.Fatalf("caller With stacks not restored: values=%#v cells=%#v", ctx.withStack, ctx.withCellStack)
	}
}

func TestWithWithContextRestoresCompleteStacksAfterPanic(t *testing.T) {
	callerCell := &variable{}
	ctx := &EvaluationContext{
		withStack: []runtime.Variant{runtime.String("outer")},
		withCellStack: []*variable{callerCell},
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected nested panic")
			}
		}()
		_ = ctx.withWithContext([]runtime.Variant{runtime.String("inner")}, []*variable{nil}, func() error {
			ctx.withStack = nil
			ctx.withCellStack = nil
			panic("nested panic")
		})
	}()
	if len(ctx.withStack) != 1 || len(ctx.withCellStack) != 1 ||
		ctx.withStack[0].Kind() != runtime.StringKind || ctx.withCellStack[0] != callerCell {
		t.Fatalf("caller With stacks not restored after panic: values=%#v cells=%#v", ctx.withStack, ctx.withCellStack)
	}
}
