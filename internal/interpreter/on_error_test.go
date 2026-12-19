package interpreter

// ---- Consolidated from internal/interpreter/recursive_byref_error_propagation_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Every recursive activation mutates the same ByRef cell. The deepest
// activation then raises an unhandled error; caller Resume Next must receive
// it without rolling back any completed mutation from the recursive chain.
func TestRecursiveByRefMutationsSurviveForwardedErrorAndCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RecursiveByRefErrorPropagation",
		Declarations: []ast.Declaration{
			procedure("IncrementRecursive", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"value = value + 1\n"+
					"If depth > 1 Then IncrementRecursive value, depth - 1\n"+
					"If depth = 1 Then Err.Raise 5, \"recursive.worker\", \"deepest activation failed\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"value": runtime.Long(0),
		"afterCall": runtime.Long(int32(-1)),
		"capturedNumber": runtime.Long(0),
		"capturedSource": runtime.String(""),
		"capturedDescription": runtime.String(""),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n"+
			"IncrementRecursive value, 3\n"+
			"capturedNumber = Err.Number\n"+
			"capturedSource = Err.Source\n"+
			"capturedDescription = Err.Description\n"+
			"afterCall = value\n"+
			"continued = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle the recursive error: %v", err)
	}

	for name, want := range map[string]int64{
		"value": 3,
		"afterCall": 3,
		"capturedNumber": 5,
		"continued": 1,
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
		"capturedSource": "recursive.worker",
		"capturedDescription": "deepest activation failed",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 5, "deepest activation failed", "recursive.worker")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after recursive error")
	}
}


// ---- Consolidated from internal/interpreter/recursive_callee_err_erl_propagation_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestErrErlPreservesDeepestCalleeLineAcrossRecursiveFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveCalleeErrErl",
		Declarations: []ast.Declaration{
			procedure("RaiseOnNumberedLeafLine", ast.SubProcedure, nil, nil,
				"100 Err.Raise 751, \"recursive.leaf\", \"deepest activation failure\""),
			procedure("WalkRecursiveErrErl", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then WalkRecursiveErrErl depth - 1\n"+
					"If depth = 1 Then On Error GoTo 0\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"200 RaiseOnNumberedLeafLine\n"+
					"workerTail = workerTail + 1\n"+
					"Return\n"+
					"Failed:\n"+
					"observedDepth = depth\n"+
					"observedErl = Err.Erl\n"+
					"observedNumber = Err.Number\n"+
					"Resume Next\n"+
					"Finished:\n"+
					"completed = completed + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"observedDepth": runtime.Long(0),
		"observedErl": runtime.Long(0),
		"observedNumber": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("WalkRecursiveErrErl 3")); err != nil {
		t.Fatalf("execute recursive Err.Erl propagation: %v", err)
	}
	for name, want := range map[string]int64{
		"observedDepth":  3,
		"observedErl":    100,
		"observedNumber": 751,
		"afterGoSub":     2,
		"workerTail":     2,
		"completed":      2,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("recursive error recovery state leaked: %+v", ctx.resumeState)
	}
}


// ---- Consolidated from internal/interpreter/recursive_duplicate_byref_error_unwind_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Two ByRef parameters alias the same caller cell at every recursive level.
// Writes through either formal must remain visible through the other formal
// and through the caller, even when the deepest activation raises an error.
func TestRecursiveDuplicateByRefAliasesRemainSharedAcrossErrorUnwind(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RecursiveDuplicateByRefAlias",
		Declarations: []ast.Declaration{
			procedure("MutateAliasedRecursive", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"left = left + 1\n"+
					"right = right + 10\n"+
					"observedAlias = left\n"+
					"If depth > 1 Then MutateAliasedRecursive left, right, depth - 1\n"+
					"If depth = 1 Then Err.Raise 6, \"alias.deepest\", \"aliased recursive failure\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"value": runtime.Long(0),
		"observedAlias": runtime.Long(int32(-1)),
		"afterCall": runtime.Long(int32(-1)),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n"+
			"MutateAliasedRecursive value, value, 3\n"+
			"afterCall = value\n"+
			"continued = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should receive deepest alias error: %v", err)
	}
	for name, want := range map[string]int64{
		"value": 33,
		"observedAlias": 33,
		"afterCall": 33,
		"continued": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 6, "aliased recursive failure", "alias.deepest")
	assertProcedureFrameRestored(t, ctx)
}


// ---- Consolidated from internal/interpreter/recursive_err_clear_handler_scope_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Err is shared across recursive activations, but each activation's enabled
// handler remains local. A child may clear Err and resume without disabling
// the parent's handler.
func TestRecursiveErrClearDoesNotDisableParentErrorHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveErrClear",
		Declarations: []ast.Declaration{
			procedure("RecurseClearAndRaise", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then RecurseClearAndRaise depth - 1\n"+
					"Err.Raise 730 + depth, \"recursive.clear\", \"activation failure\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handledCount = handledCount + 1\n"+
					"lastNumber = Err.Number\n"+
					"Err.Clear\n"+
					"Resume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"handledCount": runtime.Long(0),
		"lastNumber": runtime.Long(0),
		"observedErr": runtime.Long(int32(-1)),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RecurseClearAndRaise 3\nobservedErr = Err.Number")); err != nil {
		t.Fatalf("recursive Err.Clear and handler restoration: %v", err)
	}
	for name, want := range map[string]int64{
		"handledCount": 3,
		"lastNumber": 731,
		"observedErr": 0,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
}


// ---- Consolidated from internal/interpreter/recursive_error_handler_frame_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Every recursive activation installs its own error handler. After a child
// handles its error and returns, the parent must still have its original
// handler enabled for the parent's independent failure.
func TestRecursiveProcedureActivationsKeepErrorHandlersIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveErrorHandlerFrames",
		Declarations: []ast.Declaration{
			procedure("RecurseAndRaise", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then RecurseAndRaise depth - 1\n"+
					"Err.Raise 720 + depth, \"recursive.source\", \"failure at this activation\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handledCount = handledCount + 1\n"+
					"lastNumber = Err.Number\n"+
					"Resume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"handledCount": runtime.Long(0),
		"lastNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RecurseAndRaise 3")); err != nil {
		t.Fatalf("recursive procedure should handle each activation's error: %v", err)
	}
	for name, want := range map[string]int64{
		"handledCount": 3,
		"lastNumber": 723,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
}


// ---- Consolidated from internal/interpreter/recursive_handler_secondary_raise_test.go ----
import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Every recursive activation has an independent enabled handler. The deepest
// activation raises a primary error; each handler raises a new error in turn.
// The next parent activation must catch that new error exactly once, until the
// outermost activation propagates the final error to the host.
func TestRecursiveHandlersEscalateSecondaryErrorsOneActivationAtATime(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveHandlerSecondaryRaise",
		Declarations: []ast.Declaration{
			procedure("RecurseAndEscalate", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"beforeChild = beforeChild + 1\n"+
					"If depth > 1 Then RecurseAndEscalate depth - 1\n"+
					"If depth = 1 Then Err.Raise 740, \"deepest.origin\", \"primary recursive failure\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"lastHandlerDepth = depth\n"+
					"handlerTail = handlerTail + 1\n"+
					"Err.Raise 750 + depth, \"handler.depth\", \"secondary failure from activation\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"beforeChild": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"lastHandlerDepth": runtime.Long(0),
		"handlerTail": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := ctx.Execute(parseStatementsForContext("RecurseAndEscalate 3"))
	if err == nil {
		t.Fatal("outermost activation should propagate its handler's secondary error")
	}
	var runtimeErr *runtime.RuntimeError
	if !errors.As(err, &runtimeErr) {
		t.Fatalf("Execute error = %T %v, want RuntimeError", err, err)
	}
	if runtimeErr.Number != 753 || runtimeErr.Source != "handler.depth" ||
		runtimeErr.Description != "secondary failure from activation" {
		t.Fatalf("propagated error = %#v; want outermost secondary error 753", runtimeErr)
	}

	for name, want := range map[string]int64{
		"beforeChild": 3,
		"handlerCount": 3,
		"lastHandlerDepth": 3,
		"handlerTail": 3,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.errState.number != 753 || ctx.errState.source != "handler.depth" ||
		ctx.errState.description != "secondary failure from activation" {
		t.Fatalf("Err state = %#v; want final recursive handler error 753", ctx.errState)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("recursive handler activation leaked after final propagation")
	}
	assertProcedureFrameRestored(t, ctx)
}


// ---- Consolidated from internal/interpreter/recursive_mixed_byref_temporary_error_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Parenthesized actual arguments force a temporary even when the formal is
// ByRef. Across recursion, the first formal must keep the caller alias while
// each second formal receives a fresh value copy; a deepest error must not
// merge those temporary writes back into caller storage.
func TestRecursiveMixedByRefAndParenthesizedByRefTemporaryStayIsolatedOnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RecursiveMixedByRefTemporaryIsolation",
		Declarations: []ast.Declaration{
			procedure("MutateMixedRecursive", ast.SubProcedure, []*ast.Parameter{
				{Name: "shared", Type: longType, Passing: ast.ByRef},
				{Name: "temporary", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"shared = shared + 1\n"+
					"temporary = temporary + 10\n"+
					"lastTemporary = temporary\n"+
					"If depth > 1 Then MutateMixedRecursive shared, (temporary), depth - 1\n"+
					"If depth = 1 Then Err.Raise 7, \"mixed.alias.deepest\", \"recursive temporary boundary\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"value": runtime.Long(0),
		"lastTemporary": runtime.Long(int32(-1)),
		"afterCall": runtime.Long(int32(-1)),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n"+
			"MutateMixedRecursive value, (value), 3\n"+
			"afterCall = value\n"+
			"continued = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should receive deepest recursive error: %v", err)
	}
	for name, want := range map[string]int64{
		"value": 3,
		"lastTemporary": 30,
		"afterCall": 3,
		"continued": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 7, "recursive temporary boundary", "mixed.alias.deepest")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after recursive unwind")
	}
}
