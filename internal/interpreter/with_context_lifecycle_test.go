package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestWithWithContextRestoresNestedStacksOnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	outerCell := &variable{}
	innerCell := &variable{}
	ctx.withStack = []runtime.Variant{runtime.Long(10)}
	ctx.withCellStack = []*variable{outerCell}

	wantErr := errors.New("nested With failure")
	err := ctx.withWithContext([]runtime.Variant{runtime.Long(20)}, []*variable{innerCell}, func() error {
		if len(ctx.withStack) != 2 || len(ctx.withCellStack) != 2 {
			t.Fatalf("nested With stack lengths = %d/%d, want 2/2", len(ctx.withStack), len(ctx.withCellStack))
		}
		if got, valueErr := ctx.withStack[0].Int64(); valueErr != nil || got != 10 {
			t.Fatalf("outer With receiver = %v, %v; want 10", ctx.withStack[0], valueErr)
		}
		if got, valueErr := ctx.withStack[1].Int64(); valueErr != nil || got != 20 {
			t.Fatalf("inner With receiver = %v, %v; want 20", ctx.withStack[1], valueErr)
		}
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("withWithContext error = %v, want original error", err)
	}
	if len(ctx.withStack) != 1 || ctx.withStack[0].Kind() != runtime.LongKind {
		t.Fatalf("With receiver stack after error = %#v, want original outer stack", ctx.withStack)
	}
	if got, valueErr := ctx.withStack[0].Int64(); valueErr != nil || got != 10 {
		t.Fatalf("restored outer receiver = %v, %v; want 10", ctx.withStack[0], valueErr)
	}
	if len(ctx.withCellStack) != 1 || ctx.withCellStack[0] != outerCell {
		t.Fatalf("With cell stack after error = %#v, want original outer cell", ctx.withCellStack)
	}
}

func TestWithWithContextRestoresNestedStacksOnPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	outerCell := &variable{}
	innerCell := &variable{}
	ctx.withStack = []runtime.Variant{runtime.Long(30)}
	ctx.withCellStack = []*variable{outerCell}

	func() {
		defer func() {
			if recovered := recover(); recovered != "nested With panic" {
				t.Fatalf("panic = %v, want nested With panic", recovered)
			}
		}()
		_ = ctx.withWithContext([]runtime.Variant{runtime.Long(40)}, []*variable{innerCell}, func() error {
			panic("nested With panic")
		})
	}()

	if len(ctx.withStack) != 1 {
		t.Fatalf("With receiver stack after panic has %d entries, want 1", len(ctx.withStack))
	}
	if got, valueErr := ctx.withStack[0].Int64(); valueErr != nil || got != 30 {
		t.Fatalf("restored outer receiver = %v, %v; want 30", ctx.withStack[0], valueErr)
	}
	if len(ctx.withCellStack) != 1 || ctx.withCellStack[0] != outerCell {
		t.Fatalf("With cell stack after panic = %#v, want original outer cell", ctx.withCellStack)
	}
}
