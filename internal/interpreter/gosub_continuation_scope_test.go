package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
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
		return ctx.executeWithGoSubFrames(parseStatementsForContext("Return"), cursor)
	})
	ctx.pushLoopContinuation(func(_ bool, cursor *goSubFrameCursor) error {
		if len(cursor.frames) != 0 {
			t.Fatalf("outer continuation received stale GoSub frames: %#v", cursor.frames)
		}
		return nil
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


func TestDirectLoopExitDiscardsLoopOwnedGoSubFrames(t *testing.T) {
	newCursor := func() *goSubFrameCursor {
		return &goSubFrameCursor{frames: []goSubReturnFrame{{
			statements: parseStatementsForContext("tail = tail + 1"),
			labels:     map[string]int{},
			pc:         0,
		}}}
	}
	assertCleared := func(t *testing.T, name string, cursor *goSubFrameCursor) {
		t.Helper()
		if len(cursor.frames) != 0 {
			t.Fatalf("%s retained loop-owned GoSub frames: %#v", name, cursor.frames)
		}
	}

	t.Run("For", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.DeclareVariable("i", runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
		statements := parseStatementsForContext("For i = 1 To 1\nExit For\nNext")
		loop, ok := statements[0].(*ast.ForStatement)
		if !ok {
			t.Fatalf("parsed loop has type %T, want *ast.ForStatement", statements[0])
		}
		cursor := newCursor()
		if err := ctx.executeForWithGoSubCursor(loop, cursor); err != nil {
			t.Fatalf("execute For Exit For: %v", err)
		}
		assertCleared(t, "For", cursor)
	})

	t.Run("For Each", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.DeclareVariable("items", runtime.Array([]runtime.Variant{runtime.Long(1)})); err != nil {
			t.Fatal(err)
		}
		if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
			t.Fatal(err)
		}
		statements := parseStatementsForContext("For Each item In items\nExit For\nNext item")
		loop, ok := statements[0].(*ast.ForEachStatement)
		if !ok {
			t.Fatalf("parsed loop has type %T, want *ast.ForEachStatement", statements[0])
		}
		cursor := newCursor()
		if err := ctx.executeForEachWithGoSubCursor(loop, cursor); err != nil {
			t.Fatalf("execute For Each Exit For: %v", err)
		}
		assertCleared(t, "For Each", cursor)
	})

	t.Run("Do", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		statements := parseStatementsForContext("Do\nExit Do\nLoop")
		loop, ok := statements[0].(*ast.DoStatement)
		if !ok {
			t.Fatalf("parsed loop has type %T, want *ast.DoStatement", statements[0])
		}
		cursor := newCursor()
		if err := ctx.executeDoWithGoSubCursor(loop, cursor); err != nil {
			t.Fatalf("execute Do Exit Do: %v", err)
		}
		assertCleared(t, "Do", cursor)
	})
}


func TestGoSubCursorSurvivesPanicDuringContinuationExecution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("intentional continuation panic")
	}); err != nil {
		t.Fatal(err)
	}

	cursor := &goSubFrameCursor{frames: []goSubReturnFrame{{
		statements: parseStatementsForContext("result = result + 1"),
		labels:     map[string]int{},
		pc:         0,
	}}}
	program := parseStatementsForContext(
		"GoSub Worker\n" +
			"GoTo Done\n" +
			"Worker:\n" +
			"result = PanicNow()\n" +
			"Return\n" +
			"Done:",
	)

	func() {
		defer func() {
			if recovered := recover(); recovered != "intentional continuation panic" {
				t.Fatalf("panic = %v, want intentional continuation panic", recovered)
			}
		}()
		_ = ctx.executeWithGoSubFrames(program, cursor)
	}()

	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth after panic = %d, want 0", ctx.executeDepth)
	}
	if len(cursor.frames) != 2 {
		t.Fatalf("GoSub cursor after panic has %d frames, want 2", len(cursor.frames))
	}

	// The cursor can be resumed after the panic: Return consumes the worker
	// frame, then the caller stream reaches Done without losing its outer frame.
	if err := ctx.executeWithGoSubFrames(parseStatementsForContext("Return"), cursor); err != nil {
		t.Fatalf("resume GoSub cursor after panic: %v", err)
	}
	if len(cursor.frames) != 1 {
		t.Fatalf("GoSub cursor after Return has %d frames, want 1", len(cursor.frames))
	}
	value, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
		t.Fatalf("result = %v, %v; want 0 (worker tail must not run after panic)", value, valueErr)
	}
}

 
func TestCloneStatementSliceIsolatesBackingArray(t *testing.T) {
	original := parseStatementsForContext("first = 1\nsecond = 2")
	cloned := cloneStatementSlice(original)
	if len(cloned) != len(original) {
		t.Fatalf("clone length = %d, want %d", len(cloned), len(original))
	}
	cloned[0] = parseStatementsForContext("replacement = 3")[0]
	if original[0] == cloned[0] {
		t.Fatal("replacing a cloned statement mutated the source slice")
	}
	if original[1] != cloned[1] {
		t.Fatal("cloning a statement slice should preserve untouched AST node identity")
	}
}
