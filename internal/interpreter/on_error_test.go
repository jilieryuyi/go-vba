package interpreter

// ---- Consolidated from internal/interpreter/error_handler_exit_function_gosub_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Exit Function from the procedure-level error handler must discard a
// suspended GoSub continuation just like Exit Sub, while returning the
// function's current result and restoring the caller's error policy.
func TestExitFunctionFromErrorHandlerUnwindsGoSubInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ExitFunctionGoSubUnwind", Declarations: []ast.Declaration{
		procedure("Compute", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"On Error GoTo Failed\n"+
				"Compute = 99\n"+
				"For Each item In items\n"+
				"  GoSub Worker\n"+
				"  afterGoSub = afterGoSub + 1\n"+
				"Next item\n"+
				"afterLoop = 1\n"+
				"Exit Function\n"+
				"Worker:\n"+
				"  Err.Raise 743, \"gosub.exit.function\", \"leave function from handler\"\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  Exit Function"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"item": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	value, err := ctx.Evaluate(parseExpressionForContext("Compute()"))
	if err != nil {
		t.Fatalf("function should exit cleanly from its handler: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 99 {
		t.Fatalf("Compute() = %v, %v; want retained function result 99", value, valueErr)
	}
	if err := ctx.Execute(parseStatementsForContext("callerContinued = 1")); err != nil {
		t.Fatalf("caller should remain executable after function exit: %v", err)
	}

	for name, want := range map[string]int64{
		"handlerCount": 1,
		"afterGoSub": 0,
		"workerTail": 0,
		"afterLoop": 0,
		"callerContinued": 1,
	} {
		gotValue, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := gotValue.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, gotValue, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("callee error-handler state leaked after Exit Function")
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// ---- Consolidated from internal/interpreter/error_handler_exit_gosub_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Exit Sub from a procedure-level error handler must unwind every suspended
// GoSub and loop continuation owned by that procedure. It must not execute
// Return, advance the enumerator, or leak the callee's error mode to its caller.
func TestExitSubFromErrorHandlerUnwindsGoSubInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ExitHandlerGoSubUnwind", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"For Each item In items\n"+
				"  GoSub Worker\n"+
				"  afterGoSub = afterGoSub + 1\n"+
				"Next item\n"+
				"afterLoop = 1\n"+
				"Exit Sub\n"+
				"Worker:\n"+
				"  Err.Raise 742, \"gosub.exit\", \"leave from handler\"\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  Exit Sub"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items":           runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"item":            runtime.Long(0),
		"handlerCount":    runtime.Long(0),
		"afterGoSub":      runtime.Long(0),
		"workerTail":      runtime.Long(0),
		"afterLoop":       runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\nRunWorker\ncallerContinued = 1",
	)); err != nil {
		t.Fatalf("caller should continue after callee exits from its handler: %v", err)
	}

	for name, want := range map[string]int64{
		"handlerCount": 1,
		"afterGoSub": 0,
		"workerTail": 0,
		"afterLoop": 0,
		"callerContinued": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("callee error-handler state leaked after Exit Sub")
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// ---- Consolidated from internal/interpreter/error_handler_reentry_test.go ----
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


// ---- Consolidated from internal/interpreter/multi_level_handler_unwind_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A secondary error raised by a caller's handler must continue unwinding to
// the next outer activation. Each handler is entered at most once, and the
// outermost handler observes the newest Err metadata.
func TestMultiLevelHandlerFailuresUnwindToOutermostHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MultiLevelHandlerUnwind",
		Declarations: []ast.Declaration{
			procedure("LeafRaisesHandledError", ast.SubProcedure, nil, nil,
				"On Error GoTo LeafHandler\n"+
					"Err.Raise 731, \"leaf.origin\", \"leaf failure\"\n"+
					"Exit Sub\n"+
					"LeafHandler:\n"+
					"Err.Raise 732, \"leaf.handler\", \"leaf handler failure\""),
			procedure("MiddleRaisesFromHandler", ast.SubProcedure, nil, nil,
				"On Error GoTo MiddleHandler\n"+
					"LeafRaisesHandledError\n"+
					"Exit Sub\n"+
					"MiddleHandler:\n"+
					"middleHandlerCount = middleHandlerCount + 1\n"+
					"Err.Raise 733, \"middle.handler\", \"middle handler failure\""),
			procedure("OuterHandlesFinalFailure", ast.SubProcedure, nil, nil,
				"On Error GoTo OuterHandler\n"+
					"MiddleRaisesFromHandler\n"+
					"afterCall = 99\n"+
					"Exit Sub\n"+
					"OuterHandler:\n"+
					"outerHandlerCount = outerHandlerCount + 1\n"+
					"finalNumber = Err.Number\n"+
					"finalSource = Err.Source\n"+
					"finalDescription = Err.Description\n"+
					"finalLastError = Error()\n"+
					"Resume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"middleHandlerCount": runtime.Long(0),
		"outerHandlerCount": runtime.Long(0),
		"afterCall": runtime.Long(0),
		"finalNumber": runtime.Long(0),
		"finalSource": runtime.String(""),
		"finalDescription": runtime.String(""),
		"finalLastError": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("OuterHandlesFinalFailure")); err != nil {
		t.Fatalf("outer handler should recover from multi-level handler failures: %v", err)
	}

	for name, want := range map[string]int64{
		"middleHandlerCount": 1,
		"outerHandlerCount": 1,
		"finalNumber": 733,
		"afterCall": 99,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"finalSource": "middle.handler",
		"finalDescription": "middle handler failure",
		"finalLastError": "middle handler failure",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler activation leaked after outer Resume Next")
	}
	if ctx.errState.number != 733 || ctx.errState.source != "middle.handler" ||
		ctx.errState.description != "middle handler failure" {
		t.Fatalf("final Err state = %#v; want error 733 from middle handler", ctx.errState)
	}
	assertProcedureFrameRestored(t, ctx)
}


// ---- Consolidated from internal/interpreter/nested_handler_secondary_raise_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A callee's active handler can raise a new error. That secondary error must
// unwind to the caller's handler with its own metadata intact; Resume Next in
// the caller then skips only the failed procedure call.
func TestCallerHandlerReceivesSecondaryErrRaiseFromCalleeHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SecondaryHandlerRaise",
		Declarations: []ast.Declaration{
			procedure("ChildRaisesFromHandler", ast.SubProcedure, nil, nil,
				"On Error GoTo ChildHandler\n"+
					"Err.Raise 721, \"child.origin\", \"first failure\"\n"+
					"Exit Sub\n"+
					"ChildHandler:\n"+
					"Err.Raise 722, \"child.handler\", \"secondary failure\""),
			procedure("CallerHandlesSecondaryRaise", ast.SubProcedure, nil, nil,
				"On Error GoTo CallerHandler\n"+
					"ChildRaisesFromHandler\n"+
					"afterCall = 42\n"+
					"Exit Sub\n"+
					"CallerHandler:\n"+
					"observedNumber = Err.Number\n"+
					"observedSource = Err.Source\n"+
					"observedDescription = Err.Description\n"+
					"observedLastError = Error()\n"+
					"Resume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"afterCall": runtime.Long(0),
		"observedNumber": runtime.Long(0),
		"observedSource": runtime.String(""),
		"observedDescription": runtime.String(""),
		"observedLastError": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("CallerHandlesSecondaryRaise")); err != nil {
		t.Fatalf("caller should handle the secondary error from child handler: %v", err)
	}

	for name, want := range map[string]int64{
		"afterCall": 42,
		"observedNumber": 722,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"observedSource": "child.handler",
		"observedDescription": "secondary failure",
		"observedLastError": "secondary failure",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("caller handler remained active after Resume Next")
	}
	if ctx.errState.number != 722 || ctx.errState.source != "child.handler" ||
		ctx.errState.description != "secondary failure" {
		t.Fatalf("final Err state = %#v; want secondary error 722 metadata", ctx.errState)
	}
	assertProcedureFrameRestored(t, ctx)
}
