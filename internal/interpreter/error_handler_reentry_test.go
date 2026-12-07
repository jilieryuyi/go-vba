package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// An error raised while a GoTo handler is already active cannot re-enter the
// same handler. It must propagate to the caller instead of looping forever or
// being mistaken for the original fault.
func TestErrorRaisedInsideActiveGoToHandlerDoesNotReenterHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("handlerCount", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
				"Err.Raise 701, \"origin\", \"original failure\"\n" +
				"GoTo Finished\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"Err.Raise 702, \"handler\", \"handler failure\"\n" +
			"handlerTail = handlerTail + 1\n" +
			"Finished:",
	)
	err := ctx.Execute(program)
	if err == nil {
		t.Fatal("Execute succeeded; error raised inside active handler must propagate")
	}
	var runtimeErr *runtime.RuntimeError
	if !errors.As(err, &runtimeErr) {
		t.Fatalf("Execute error = %T %v, want RuntimeError", err, err)
	}
	if runtimeErr.Number != 702 || runtimeErr.Description != "handler failure" || runtimeErr.Source != "handler" {
		t.Fatalf("propagated error = %#v, want handler error 702", runtimeErr)
	}

	count, err := ctx.Resolve("handlerCount")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := count.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("handlerCount = %v, %v; want 1", count, valueErr)
	}
	if _, err := ctx.Resolve("handlerTail"); err == nil {
		t.Fatal("statement after unhandled handler error unexpectedly executed")
	}
	if ctx.errState.number != 702 || ctx.errState.description != "handler failure" {
		t.Fatalf("Err state = %#v, want the secondary handler error", ctx.errState)
	}
}
