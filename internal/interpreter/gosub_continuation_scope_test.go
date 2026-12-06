package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A suspended GoSub return stack belongs only to the continuation execution
// that receives it explicitly. An unrelated nested Execute must not inherit it.
func TestUnrelatedExecuteCannotConsumeSuspendedGoSubFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("tail", runtime.Long(0)); err != nil {
		t.Fatalf("declare tail: %v", err)
	}

	suspended := []goSubReturnFrame{{
		statements: parseStatementsForContext("tail = tail + 1"),
		labels:     map[string]int{},
		pc:         0,
	}}

	if err := ctx.Execute(parseStatementsForContext("Return")); !errors.Is(err, runtime.ErrReturnWithoutGoSub) {
		t.Fatalf("unrelated Execute Return error = %v, want ErrReturnWithoutGoSub", err)
	}

	cursor := &goSubFrameCursor{frames: suspended}
	if err := ctx.executeWithGoSubFrames(parseStatementsForContext("Return"), cursor); err != nil {
		t.Fatalf("explicit continuation Return: %v", err)
	}
	if len(cursor.frames) != 0 {
		t.Fatalf("GoSub cursor retained returned frames: %#v", cursor.frames)
	}
	value, err := ctx.Resolve("tail")
	if err != nil {
		t.Fatalf("resolve tail: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("tail = %v, %v; want 1", value, valueErr)
	}
}

func TestNestedLoopContinuationsShareUpdatedGoSubCursor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("tail", runtime.Long(0)); err != nil {
		t.Fatalf("declare tail: %v", err)
	}
	cursor := &goSubFrameCursor{frames: []goSubReturnFrame{{
		statements: parseStatementsForContext("tail = tail + 1"),
		labels:     map[string]int{},
		pc:         0,
	}}}

	ctx.pushLoopContinuation(func(_ bool, cursor *goSubFrameCursor) error {
		if len(cursor.frames) != 0 {
			t.Fatalf("outer continuation received stale GoSub frames: %#v", cursor.frames)
		}
		return nil
	})
	ctx.pushLoopContinuation(func(_ bool, cursor *goSubFrameCursor) error {
		return ctx.executeWithGoSubFrames(parseStatementsForContext("Return"), cursor)
	})

	if err := ctx.resumeState.loopContinuation(false, cursor); err != nil {
		t.Fatalf("composed loop continuation: %v", err)
	}
	if len(cursor.frames) != 0 {
		t.Fatalf("GoSub cursor retained returned frames: %#v", cursor.frames)
	}
	value, err := ctx.Resolve("tail")
	if err != nil {
		t.Fatalf("resolve tail: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("tail = %v, %v; want 1", value, valueErr)
	}
}
