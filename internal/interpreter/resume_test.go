package interpreter

// ---- Consolidated from caller_resume_recursive_byref_gosub_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A failure inside the deepest recursive activation's GoSub target propagates
// to the caller. Bare Resume must replay the whole recursive call, preserve
// completed ByRef writes, and rebuild every activation's GoSub return frame.
func TestCallerResumeRebuildsRecursiveGoSubFramesAndPreservesByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "CallerResumeRecursiveByRefGoSub",
		Declarations: []ast.Declaration{
			procedure("RecursiveByRefGoSubWorker", ast.SubProcedure, []*ast.Parameter{
				{Name: "shared", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"Dim localAttempt As Long\n"+
					"localAttempt = localAttempt + 1\n"+
					"If localAttempt <> 1 Then badLocalCount = badLocalCount + 1\n"+
					"shared = shared + 1\n"+
					"activationCount = activationCount + 1\n"+
					"If depth > 1 Then RecursiveByRefGoSubWorker shared, depth - 1\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"goSubEntries = goSubEntries + 1\n"+
					"If depth = 1 And deepestAttempts = 0 Then\n"+
					"  deepestAttempts = deepestAttempts + 1\n"+
					"  Err.Raise 763, \"recursive.gosub\", \"deepest GoSub traversal fails\"\n"+
					"End If\n"+
					"If depth = 1 Then deepestAttempts = deepestAttempts + 1\n"+
					"workerTail = workerTail + 1\n"+
					"Return\n"+
					"Finished:\n"+
					"completed = completed + 1"),
			procedure("RunRecursiveByRefGoSubRetry", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"RecursiveByRefGoSubWorker sharedValue, 3\n"+
					"callerTail = callerTail + 1\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"capturedNumber = Err.Number\n"+
					"Resume"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"sharedValue": runtime.Long(0),
		"activationCount": runtime.Long(0),
		"badLocalCount": runtime.Long(0),
		"deepestAttempts": runtime.Long(0),
		"goSubEntries": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
		"callerTail": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunRecursiveByRefGoSubRetry")); err != nil {
		t.Fatalf("caller Resume should replay recursive GoSub call: %v", err)
	}
	for name, want := range map[string]int64{
		"sharedValue": 6,
		"activationCount": 6,
		"badLocalCount": 0,
		"deepestAttempts": 2,
		"goSubEntries": 4,
		"workerTail": 3,
		"afterGoSub": 3,
		"completed": 3,
		"callerTail": 1,
		"handlerCount": 1,
		"capturedNumber": 763,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrClearedAfterResume(t, ctx, 763, "deepest GoSub traversal fails")
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after recursive GoSub whole-call retry")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale continuation state after recursive GoSub retry: %+v", ctx.resumeState)
	}
}


// ---- Consolidated from caller_resume_recursive_byref_retry_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Whole-call Resume must preserve completed ByRef writes from the failed
// traversal, then forward the same caller cell through every fresh recursive
// activation during the successful retry.
func TestCallerResumeRecursiveRetryPreservesByRefWritesAcrossTraversals(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "CallerResumeRecursiveByRefRetry",
		Declarations: []ast.Declaration{
			procedure("MutateRecursiveByRef", ast.SubProcedure, []*ast.Parameter{
				{Name: "shared", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"Dim localAttempt As Long\n"+
					"localAttempt = localAttempt + 1\n"+
					"If localAttempt <> 1 Then badLocalCount = badLocalCount + 1\n"+
					"shared = shared + 1\n"+
					"activationCount = activationCount + 1\n"+
					"If depth > 1 Then MutateRecursiveByRef shared, depth - 1\n"+
					"If depth = 1 Then\n"+
					"  deepestAttempts = deepestAttempts + 1\n"+
					"  If deepestAttempts = 1 Then Err.Raise 762, \"recursive.byref\", \"first traversal after ByRef writes\"\n"+
					"End If\n"+
					"workerTail = workerTail + 1"),
			procedure("RunRecursiveByRefRetry", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"MutateRecursiveByRef sharedValue, 3\n"+
					"callerTail = callerTail + 1\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"capturedNumber = Err.Number\n"+
					"Resume"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"sharedValue": runtime.Long(0),
		"activationCount": runtime.Long(0),
		"badLocalCount": runtime.Long(0),
		"deepestAttempts": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"callerTail": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunRecursiveByRefRetry")); err != nil {
		t.Fatalf("caller Resume should retry recursive ByRef call: %v", err)
	}
	for name, want := range map[string]int64{
		"sharedValue": 6,
		"activationCount": 6,
		"badLocalCount": 0,
		"deepestAttempts": 2,
		"workerTail": 3,
		"callerTail": 1,
		"handlerCount": 1,
		"capturedNumber": 762,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrClearedAfterResume(t, ctx, 762, "first traversal after ByRef writes")
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after recursive ByRef whole-call retry")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale continuation state after recursive ByRef retry: %+v", ctx.resumeState)
	}
}


// ---- Consolidated from caller_resume_retries_recursive_call_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Bare Resume in the caller retries the entire recursive procedure call,
// not merely the deepest failed statement. Every recursive activation must
// get fresh locals on the second traversal while completed global side effects
// from the first traversal remain visible.
func TestCallerResumeRetriesWholeRecursiveCallWithFreshActivationLocals(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "CallerResumeRecursiveCall",
		Declarations: []ast.Declaration{
			procedure("RecursiveWorker", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"Dim localAttempt As Long\n"+
					"localAttempt = localAttempt + 1\n"+
					"activationCount = activationCount + 1\n"+
					"If localAttempt <> 1 Then badLocalCount = badLocalCount + 1\n"+
					"If depth > 1 Then RecursiveWorker depth - 1\n"+
					"If depth = 1 Then\n"+
					"  deepestAttempts = deepestAttempts + 1\n"+
					"  If deepestAttempts = 1 Then Err.Raise 761, \"recursive.callee\", \"first recursive traversal fails\"\n"+
					"End If\n"+
					"workerTail = workerTail + 1"),
			procedure("RunWithCallerRetry", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"RecursiveWorker 3\n"+
					"callerTail = callerTail + 1\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"capturedNumber = Err.Number\n"+
					"Resume"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"activationCount": runtime.Long(0),
		"badLocalCount": runtime.Long(0),
		"deepestAttempts": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"callerTail": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunWithCallerRetry")); err != nil {
		t.Fatalf("caller Resume should retry the entire recursive call: %v", err)
	}
	for name, want := range map[string]int64{
		"activationCount": 6,
		"badLocalCount": 0,
		"deepestAttempts": 2,
		"workerTail": 3,
		"callerTail": 1,
		"handlerCount": 1,
		"capturedNumber": 761,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrClearedAfterResume(t, ctx, 761, "first recursive traversal fails")
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller or recursive handler state leaked after whole-call Resume")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale continuation state after whole-call retry: %+v", ctx.resumeState)
	}
}


// ---- Consolidated from recursive_resume_test.go ----
import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/recursive_resume_next_gosub_callee_with_foreach_test.go
// A secondary error raised by a callee's active handler must be handled by
// the caller's Resume Next without losing its recursive For Each, With, or
// activation-local GoSub state.
func TestRecursiveResumeNextGoSubCalleeFailurePreservesWithAndForEach(t *testing.T) {
	target := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveResumeNextGoSubWithForEach",
		Declarations: []ast.Declaration{
			procedure("RaiseSecondaryFromHandler", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"Err.Raise 741, \"callee.primary\", \"primary failure\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"Err.Raise 742, \"callee.secondary\", \"secondary failure\""),
			procedure("RecursiveResumeNextGoSubWithForEach", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error Resume Next\n"+
					"If depth > 1 Then RecursiveResumeNextGoSubWithForEach depth - 1\n"+
					"For Each item In items\n"+
					"  With target\n"+
					"    GoSub Worker\n"+
					"    afterReturn = afterReturn + 1\n"+
					"  End With\n"+
					"Next item\n"+
					"completed = completed + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"  beforeCall = beforeCall + 1\n"+
					"  RaiseSecondaryFromHandler\n"+
					"  afterCall = afterCall + 1\n"+
					"  target.Value = target.Value + item\n"+
					"  workerTail = workerTail + 1\n"+
					"  Return\n"+
					"Finished:"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(target),
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"beforeCall": runtime.Long(0),
		"afterCall": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RecursiveResumeNextGoSubWithForEach 3")); err != nil {
		t.Fatalf("recursive Resume Next after GoSub callee failure: %v", err)
	}
	for name, want := range map[string]int64{
		"beforeCall": 6,
		"afterCall": 6,
		"afterReturn": 6,
		"workerTail": 6,
		"completed": 3,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	value, err := target.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 9 {
		t.Errorf("target.Value = %v, %v; want 9", value, valueErr)
	}
	if collection.calls != 3 {
		t.Errorf("VBAForEach calls = %d, want one enumerator per recursive activation (3)", collection.calls)
	}
	if ctx.errState.number != 742 || ctx.errState.source != "callee.secondary" ||
		ctx.errState.description != "secondary failure" {
		t.Errorf("Err state = %#v; want secondary error 742", ctx.errState)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after recursive recovery")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale recovery state: %+v", ctx.resumeState)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver stack leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/recursive_resume_next_gosub_foreach_err_erl_test.go
// Err.Erl must survive the return from a failing GoSub target while the
// caller resumes its own For Each continuation in each recursive activation.
func TestRecursiveResumeNextGoSubForEachPreservesErrErl(t *testing.T) {
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveResumeNextGoSubForEachErrErl",
		Declarations: []ast.Declaration{
			procedure("RunRecursive", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal,
			}}, nil,
				"On Error Resume Next\n"+
					"If depth > 1 Then RunRecursive depth - 1\n"+
					"For Each item In items\n"+
					"  GoSub Worker\n"+
					"  afterReturn = afterReturn + 1\n"+
					"  lastErl = Err.Erl\n"+
					"Next item\n"+
					"completed = completed + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"  200 quotient = item / divisor\n"+
					"  workerTail = workerTail + 1\n"+
					"  Return\n"+
					"Finished:"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"lastErl": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunRecursive 3")); err != nil {
		t.Fatalf("recursive Resume Next in GoSub/For Each: %v", err)
	}
	for name, want := range map[string]int64{
		"afterReturn": 6,
		"workerTail": 6,
		"lastErl": 200,
		"completed": 3,
		"quotient": 0,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 3 {
		t.Errorf("For Each enumerator calls = %d; want one per recursive activation (3)", collection.calls)
	}
	if ctx.errState.number != 11 {
		t.Errorf("Err.Number = %d; want division-by-zero error 11", ctx.errState.number)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale continuation state: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/recursive_resume_next_gosub_test.go
// Resume Next inside a recursive procedure must continue at the statement
// following a fault in that activation's GoSub target, then return through
// the correct activation-local GoSub frame.
func TestRecursiveResumeNextContinuesInsideGoSubAndReturnsPerActivation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveResumeNextGoSub",
		Declarations: []ast.Declaration{
			procedure("ResumeNextGoSubWorker", ast.SubProcedure, []*ast.Parameter{
				{Name: "depth", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "divisor", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
			}, nil,
				"On Error Resume Next\n"+
					"If depth > 1 Then ResumeNextGoSubWorker depth - 1, divisor\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"goSubEntries = goSubEntries + 1\n"+
					"If depth = 1 Then quotient = 10 / divisor\n"+
					"workerTail = workerTail + 1\n"+
					"Return\n"+
					"Finished:\n"+
					"completed = completed + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"goSubEntries": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
		"quotient": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("ResumeNextGoSubWorker 3, 0")); err != nil {
		t.Fatalf("Resume Next should continue inside the failing GoSub target: %v", err)
	}
	for name, want := range map[string]int64{
		"goSubEntries": 3,
		"workerTail": 3,
		"afterGoSub": 3,
		"completed": 3,
		"quotient": 0,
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
	if ctx.errState.number != 11 {
		t.Errorf("Err.Number = %d; want division-by-zero error 11", ctx.errState.number)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked after recursive GoSub completion")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale continuation state after recursive Resume Next GoSub: %+v", ctx.resumeState)
	}
}

// Source: internal/interpreter/recursive_resume_retry_gosub_test.go
// A recursive activation retries a failing statement inside its GoSub target.
// The deepest activation faults twice; after it returns, each parent must
// retain its own handler and suspended GoSub continuation.
func TestRecursiveResumeRetryInsideGoSubRestoresEachActivation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveResumeRetryGoSub",
		Declarations: []ast.Declaration{
			procedure("RecurseResumeWorker", ast.SubProcedure, []*ast.Parameter{
				{Name: "depth", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "divisor", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
			}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then RecurseResumeWorker depth - 1, divisor\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"quotient = 10 / divisor\n"+
					"workerTail = workerTail + 1\n"+
					"Return\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"If handlerCount = 1 Then Resume\n"+
					"divisor = 2\n"+
					"Resume\n"+
					"Finished:\n"+
					"completed = completed + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"handlerCount": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
		"quotient": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RecurseResumeWorker 3, 0")); err != nil {
		t.Fatalf("recursive Resume retry inside GoSub: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 4,
		"workerTail": 3,
		"afterGoSub": 3,
		"completed": 3,
		"quotient": 5,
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
	if ctx.resumeState.handlerActive ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("recursive retry retained Resume state: %+v", ctx.resumeState)
	}
}


// ---- Consolidated from resume_continuation_context_test.go ----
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


func TestWithWithContextClonesIncomingCompositeReceiverStack(t *testing.T) {
	arrayReceiver := runtime.Array([]runtime.Variant{runtime.Long(10)})
	udtReceiver := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Items": runtime.Array([]runtime.Variant{runtime.Long(20)}),
	})
	ctx := &EvaluationContext{}

	err := ctx.withWithContext([]runtime.Variant{arrayReceiver, udtReceiver}, nil, func() error {
		if err := ctx.withStack[0].SetArrayAt([]int64{0}, runtime.Long(11)); err != nil {
			return err
		}
		items, err := ctx.withStack[1].Field("Items")
		if err != nil {
			return err
		}
		if err := items.SetArrayAt([]int64{0}, runtime.Long(21)); err != nil {
			return err
		}
		return ctx.withStack[1].SetField("Items", items)
	})
	if err != nil {
		t.Fatalf("withWithContext: %v", err)
	}

	if got, err := arrayReceiver.ArrayAt([]int64{0}); err != nil {
		t.Fatalf("read source array receiver: %v", err)
	} else if value, valueErr := got.Int64(); valueErr != nil || value != 10 {
		t.Fatalf("source array receiver changed to %v, %v; want 10", got, valueErr)
	}
	originalItems, err := udtReceiver.Field("Items")
	if err != nil {
		t.Fatalf("read source UDT field: %v", err)
	}
	if got, err := originalItems.ArrayAt([]int64{0}); err != nil {
		t.Fatalf("read source UDT array: %v", err)
	} else if value, valueErr := got.Int64(); valueErr != nil || value != 20 {
		t.Fatalf("source UDT receiver changed to %v, %v; want 20", got, valueErr)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With stack after return = %d, want 0", len(ctx.withStack))
	}
}


// ---- Consolidated from resume_label_caller_gosub_callee_error_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A caller's suspended GoSub return frame must survive an unhandled error
// crossing a procedure boundary and a named Resume in the caller's handler.
func TestCallerNamedResumePreservesGoSubFrameAcrossCalleeError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "CallerNamedResumeGoSub", Declarations: []ast.Declaration{
		procedure("RaiseFromNestedCallee", ast.SubProcedure, nil, nil,
			"Err.Raise 790, \"nested.callee.source\", \"callee failure\""),
		procedure("RunCallerWithGoSub", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"GoSub Worker\n"+
				"afterGoSub = afterGoSub + 1\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  RaiseFromNestedCallee\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  Resume Recovery\n"+
				"Recovery:\n"+
				"  recoveryCount = recoveryCount + 1\n"+
				"  Return\n"+
				"Finished:\n"+
				"  completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"handlerCount": runtime.Long(0),
		"recoveryCount": runtime.Long(0),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunCallerWithGoSub")); err != nil {
		t.Fatalf("caller named Resume after nested callee error: %v", err)
	}

	for name, want := range map[string]int64{
		"handlerCount": 1,
		"recoveryCount": 1,
		"workerVisits": 1,
		"workerTail": 0,
		"afterGoSub": 1,
		"completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}

	for member, want := range map[string]string{
		"Number": "0",
		"Description": "",
		"Source": "",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + member))
		if err != nil {
			t.Fatalf("read Err.%s: %v", member, err)
		}
		if member == "Number" {
			if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
				t.Errorf("Err.Number = %v, %v; want 0 after Resume", value, valueErr)
			}
			continue
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("Err.%s = %q, %v; want %q", member, got, valueErr, want)
		}
	}

	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after caller named Resume")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale Resume/GoSub state after caller recovery: %+v", ctx.resumeState)
	}
}


// ---- Consolidated from resume_label_unwinds_nested_foreach_with_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Resume <label> abandons the faulting statement's suspended loop/With
// continuations and transfers control to the requested label. It must not
// replay the enumerator or leave the saved With receiver on the procedure.
func TestResumeLabelUnwindsNestedForEachAndWithState(t *testing.T) {
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2),
	}}
	target := &withTestObject{values: map[string]runtime.Variant{
		"value": runtime.Long(0),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ResumeLabelUnwindsNestedForEachWith",
		Declarations: []ast.Declaration{
			procedure("ResumeLabelUnwindsNestedForEachWith", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"For Each item In items\n"+
					"  With target\n"+
					"    Err.Raise 764, \"resume.label\", \"leave nested scopes\"\n"+
					"  End With\n"+
					"Next item\n"+
					"afterLoop = afterLoop + 1\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"capturedNumber = Err.Number\n"+
					"capturedDescription = Err.Description\n"+
					"capturedSource = Err.Source\n"+
					"Resume Finished\n"+
					"Finished:\n"+
					"afterResume = afterResume + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items":               runtime.ObjectValue(collection),
		"target":              runtime.ObjectValue(target),
		"item":                runtime.Long(0),
		"handlerCount":        runtime.Long(0),
		"afterLoop":           runtime.Long(0),
		"afterResume":         runtime.Long(0),
		"capturedNumber":      runtime.Long(0),
		"capturedDescription": runtime.Empty(),
		"capturedSource":      runtime.Empty(),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("ResumeLabelUnwindsNestedForEachWith")); err != nil {
		t.Fatalf("Resume to label after nested For Each/With failure: %v", err)
	}
	for name, want := range map[string]int64{
		"item":         1,
		"handlerCount": 1,
		"afterLoop":    0,
		"afterResume":  1,
		"capturedNumber": 764,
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
		"capturedDescription": "leave nested scopes",
		"capturedSource":      "resume.label",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		got, textErr := value.Text()
		if textErr != nil || got != want {
			t.Errorf("%s = %q, %v, want %q", name, got, textErr, want)
		}
	}
	if collection.calls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1; Resume label must not restart the enumerator", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver state leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("Resume label retained abandoned recovery state: %+v", ctx.resumeState)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume label left the error handler active")
	}
	// Resume to a label clears the public Err properties, so the handler must
	// capture the metadata before transferring control.
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// ---- Consolidated from resume_next_gosub_callee_failure_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Resume Next belongs to the current procedure activation. When a call from
// inside a GoSub target fails, it skips that call, continues the target, and
// Return must still consume the matching activation-local GoSub frame.
func TestResumeNextInsideGoSubContinuesAfterHandledCalleeFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ResumeNextGoSubCalleeFailure",
		Declarations: []ast.Declaration{
			procedure("FailInsideOwnHandler", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"Err.Raise 731, \"callee.primary\", \"primary failure\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"Err.Raise 732, \"callee.secondary\", \"secondary failure\""),
			procedure("ResumeNextGoSubCaller", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error Resume Next\n"+
					"If depth > 1 Then ResumeNextGoSubCaller depth - 1\n"+
					"GoSub Worker\n"+
					"afterReturn = afterReturn + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"beforeCall = beforeCall + 1\n"+
					"FailInsideOwnHandler\n"+
					"afterCall = afterCall + 1\n"+
					"Return\n"+
					"Finished:\n"+
					"completed = completed + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"beforeCall": runtime.Long(0),
		"afterCall": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("ResumeNextGoSubCaller 3")); err != nil {
		t.Fatalf("Resume Next should recover the failed callee call inside GoSub: %v", err)
	}
	for name, want := range map[string]int64{
		"beforeCall": 3,
		"afterCall": 3,
		"afterReturn": 3,
		"completed": 3,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.errState.number != 732 || ctx.errState.source != "callee.secondary" ||
		ctx.errState.description != "secondary failure" {
		t.Fatalf("Err state = %#v; want callee secondary error 732", ctx.errState)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked after GoSub recovery")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale recovery state after GoSub callee failure: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// ---- Consolidated from resume_state_atomic_test.go ----
import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestInvalidResumeLabelPreservesPendingRecoveryState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.resumeState.handlerActive = true
	ctx.resumeState.index = 0

	pending := ast.Statement(&ast.OnErrorStatement{Mode: ast.OnErrorResumeNext})
	ctx.resumeState.continuation = []ast.Statement{pending}
	ctx.resumeState.retryContinuation = []ast.Statement{pending}
	ctx.resumeState.goSubFrames = []goSubReturnFrame{{statements: []ast.Statement{pending}, labels: map[string]int{"worker": 0}, pc: 1}}
	ctx.resumeState.withStack = []runtime.Variant{runtime.Long(42)}
	withCell := &variable{}
	ctx.resumeState.withCellStack = []*variable{withCell}
	loopContinuationCalled := false
	ctx.resumeState.loopContinuation = func(bool, *goSubFrameCursor) error {
		loopContinuationCalled = true
		return nil
	}

	err := ctx.Execute(parseStatementsForContext("Resume MissingRecoveryTarget"))
	if err == nil || !strings.Contains(err.Error(), "resume label not found") {
		t.Fatalf("Execute error = %v, want missing Resume label error", err)
	}
	if len(ctx.resumeState.continuation) != 1 || ctx.resumeState.continuation[0] != pending {
		t.Fatal("invalid Resume label consumed the nested Resume Next continuation")
	}
	if len(ctx.resumeState.retryContinuation) != 1 || ctx.resumeState.retryContinuation[0] != pending {
		t.Fatal("invalid Resume label consumed the nested retry continuation")
	}
	if ctx.resumeState.loopContinuation == nil {
		t.Fatal("invalid Resume label consumed the active loop continuation")
	}
	if loopContinuationCalled {
		t.Fatal("invalid Resume label executed the pending loop continuation")
	}
	if len(ctx.resumeState.goSubFrames) != 1 || ctx.resumeState.goSubFrames[0].pc != 1 {
		t.Fatal("invalid Resume label consumed the suspended GoSub return frame")
	}
	if len(ctx.resumeState.withStack) != 1 {
		t.Fatal("invalid Resume label consumed the saved With receiver stack")
	}
	if len(ctx.resumeState.withCellStack) != 1 || ctx.resumeState.withCellStack[0] != withCell {
		t.Fatal("invalid Resume label consumed the saved With receiver cell stack")
	}
}

func TestValidResumeLabelDiscardsPendingLoopRecoveryState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.resumeState.handlerActive = true
	ctx.resumeState.index = 0

	pending := ast.Statement(&ast.OnErrorStatement{Mode: ast.OnErrorResumeNext})
	ctx.resumeState.continuation = []ast.Statement{pending}
	ctx.resumeState.retryContinuation = []ast.Statement{pending}
	ctx.resumeState.goSubFrames = []goSubReturnFrame{{statements: []ast.Statement{pending}, labels: map[string]int{"worker": 0}, pc: 1}}
	ctx.resumeState.withStack = []runtime.Variant{runtime.Long(42)}
	ctx.resumeState.withCellStack = []*variable{{}}
	loopContinuationCalled := false
	ctx.resumeState.loopContinuation = func(bool, *goSubFrameCursor) error {
		loopContinuationCalled = true
		return nil
	}

	if err := ctx.Execute(parseStatementsForContext("Resume RecoveryComplete\nRecoveryComplete:")); err != nil {
		t.Fatalf("Resume to a valid label: %v", err)
	}
	if len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume label retained %d nested continuation statements", len(ctx.resumeState.continuation))
	}
	if len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("Resume label retained %d retry continuation statements", len(ctx.resumeState.retryContinuation))
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("Resume label retained a pending loop continuation")
	}
	if loopContinuationCalled {
		t.Fatal("Resume label executed a loop continuation instead of jumping to its target")
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("successful Resume label left the error handler active")
	}
	if len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatal("successful Resume label retained suspended GoSub return frames")
	}
	if len(ctx.resumeState.withStack) != 0 {
		t.Fatal("successful Resume label retained saved With receivers")
	}
}


func TestResumeExecutionStateTakeRecoveryTransfersOneShotPayloadAtomically(t *testing.T) {
	statement := ast.Statement(&ast.LabelStatement{Name: "Pending"})
	cell := &variable{}
	loopCalled := false
	state := resumeExecutionState{
		resumeNext:        true,
		errorLabel:        "Handler",
		handlerActive:     true,
		index:             9,
		continuation:      []ast.Statement{statement},
		retryContinuation: []ast.Statement{statement},
		loopContinuation: func(bool, *goSubFrameCursor) error {
			loopCalled = true
			return nil
		},
		goSubFrames: []goSubReturnFrame{{
			statements: []ast.Statement{statement},
			labels:     map[string]int{"worker": 0},
			pc:         1,
		}},
		withStack:     []runtime.Variant{runtime.Long(42)},
		withCellStack: []*variable{cell},
	}

	recovery := state.takeRecovery()
	if len(recovery.continuation) != 1 || len(recovery.retryContinuation) != 1 ||
		recovery.loopContinuation == nil || len(recovery.goSubFrames) != 1 ||
		len(recovery.withStack) != 1 || len(recovery.withCellStack) != 1 {
		t.Fatalf("recovery snapshot lost pending state: %+v", recovery)
	}
	if recovery.index != 9 || recovery.goSubFrames[0].labels["worker"] != 0 ||
		recovery.goSubFrames[0].pc != 1 || recovery.withCellStack[0] != cell {
		t.Fatalf("recovery snapshot lost cursor metadata: %+v", recovery)
	}
	if len(state.continuation) != 0 || len(state.retryContinuation) != 0 ||
		state.loopContinuation != nil || len(state.goSubFrames) != 0 ||
		len(state.withStack) != 0 || len(state.withCellStack) != 0 {
		t.Fatalf("source retained one-shot recovery payload: %+v", state)
	}
	if !state.resumeNext || state.errorLabel != "Handler" ||
		!state.handlerActive || state.index != 9 {
		t.Fatalf("taking recovery changed procedure policy: %+v", state)
	}
	if err := recovery.loopContinuation(false, &goSubFrameCursor{}); err != nil {
		t.Fatalf("invoke transferred loop continuation: %v", err)
	}
	if !loopCalled {
		t.Fatal("transferred loop continuation was not preserved")
	}
}


// ---- Consolidated from resume_state_clone_test.go ----
import (
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestResumeExecutionStateCloneOwnsMutableRecoveryStorage(t *testing.T) {
	first := ast.Statement(&ast.LabelStatement{Name: "Original"})
	second := ast.Statement(&ast.LabelStatement{Name: "Retry"})
	cell := &variable{}
	compositeReceiver := runtime.Array([]runtime.Variant{runtime.Long(42)})
	udtReceiver := runtime.UserDefinedValue("ResumeRecord", map[string]runtime.Variant{
		"Items": runtime.Array([]runtime.Variant{runtime.Long(84)}),
	})
	continuationCalled := false
	state := resumeExecutionState{
		resumeNext:        true,
		errorLabel:        "Handler",
		handlerActive:     true,
		index:             7,
		continuation:      []ast.Statement{first},
		retryContinuation: []ast.Statement{second},
		loopContinuation: func(bool, *goSubFrameCursor) error {
			continuationCalled = true
			return nil
		},
		goSubFrames: []goSubReturnFrame{{
			statements: []ast.Statement{first, second},
			labels:     map[string]int{"worker": 1},
			pc:         2,
		}},
		withStack:     []runtime.Variant{runtime.Long(42), compositeReceiver, udtReceiver},
		withCellStack: []*variable{cell},
	}

	clone := state.clone()
	if clone.loopContinuation == nil {
		t.Fatal("clone lost loop continuation")
	}
	if err := clone.loopContinuation(false, &goSubFrameCursor{}); err != nil {
		t.Fatalf("invoke cloned continuation: %v", err)
	}
	if !continuationCalled {
		t.Fatal("cloned continuation did not preserve callback")
	}

	state.continuation[0] = &ast.LabelStatement{Name: "Mutated"}
	state.retryContinuation[0] = &ast.LabelStatement{Name: "MutatedRetry"}
	state.goSubFrames[0].statements[0] = &ast.LabelStatement{Name: "MutatedFrame"}
	state.goSubFrames[0].labels["worker"] = 99
	state.goSubFrames[0].pc = 99
	state.withStack[0] = runtime.Long(99)
	if err := state.withStack[1].SetArrayAt([]int64{0}, runtime.Long(99)); err != nil {
		t.Fatalf("mutate source composite With receiver: %v", err)
	}
	udtItems, err := state.withStack[2].Field("Items")
	if err != nil {
		t.Fatalf("read source UDT receiver field: %v", err)
	}
	if err := udtItems.SetArrayAt([]int64{0}, runtime.Long(168)); err != nil {
		t.Fatalf("mutate source UDT receiver array: %v", err)
	}
	if err := state.withStack[2].SetField("Items", udtItems); err != nil {
		t.Fatalf("write source UDT receiver field: %v", err)
	}
	state.withCellStack[0] = &variable{}

	if got := clone.continuation[0].(*ast.LabelStatement).Name; got != "Original" {
		t.Errorf("continuation snapshot changed to %q", got)
	}
	if got := clone.retryContinuation[0].(*ast.LabelStatement).Name; got != "Retry" {
		t.Errorf("retry snapshot changed to %q", got)
	}
	frame := clone.goSubFrames[0]
	if got := frame.statements[0].(*ast.LabelStatement).Name; got != "Original" {
		t.Errorf("GoSub statement snapshot changed to %q", got)
	}
	if frame.labels["worker"] != 1 || frame.pc != 2 {
		t.Errorf("GoSub return snapshot changed: labels=%v pc=%d", frame.labels, frame.pc)
	}
	if got, _ := clone.withStack[0].Int64(); got != 42 {
		t.Errorf("With receiver snapshot changed to %d", got)
	}
	if got, err := clone.withStack[1].ArrayAt([]int64{0}); err != nil {
		t.Fatalf("read cloned composite With receiver: %v", err)
	} else if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Errorf("composite With receiver snapshot changed to %v, %v", got, numberErr)
	}
	clonedItems, err := clone.withStack[2].Field("Items")
	if err != nil {
		t.Fatalf("read cloned UDT receiver field: %v", err)
	}
	if got, err := clonedItems.ArrayAt([]int64{0}); err != nil {
		t.Fatalf("read cloned UDT receiver array: %v", err)
	} else if number, numberErr := got.Int64(); numberErr != nil || number != 84 {
		t.Errorf("nested UDT With receiver snapshot changed to %v, %v", got, numberErr)
	}
	if clone.withCellStack[0] != cell {
		t.Fatal("With cell snapshot no longer points at the original variable cell")
	}
	if !clone.resumeNext || clone.errorLabel != "Handler" || !clone.handlerActive || clone.index != 7 {
		t.Fatalf("scalar recovery policy was not preserved: %+v", clone)
	}
}


func TestResumeContinuationErrorCloneOwnsRecoverySnapshots(t *testing.T) {
	cause := errors.New("nested execution failed")
	remaining := ast.Statement(&ast.LabelStatement{Name: "Remaining"})
	retry := ast.Statement(&ast.LabelStatement{Name: "Retry"})
	cell := &variable{}
	udt := runtime.UserDefinedValue("ContinuationRecord", map[string]runtime.Variant{
		"Values": runtime.Array([]runtime.Variant{runtime.Long(7)}),
	})
	original := &resumeContinuationError{
		cause:     cause,
		line:      23,
		remaining: []ast.Statement{remaining},
		retry:     []ast.Statement{retry},
		goSubFrames: []goSubReturnFrame{{
			statements: []ast.Statement{remaining, retry},
			labels:     map[string]int{"worker": 1},
			pc:         2,
		}},
		withStack:     []runtime.Variant{udt},
		withCellStack: []*variable{cell},
	}

	clone := original.clone()
	if clone == original || clone.cause != cause || clone.line != 23 {
		t.Fatal("continuation clone did not preserve identity-independent metadata")
	}
	original.remaining[0] = &ast.LabelStatement{Name: "Mutated"}
	original.retry[0] = &ast.LabelStatement{Name: "MutatedRetry"}
	original.goSubFrames[0].statements[0] = &ast.LabelStatement{Name: "MutatedFrame"}
	original.goSubFrames[0].labels["worker"] = 99
	original.goSubFrames[0].pc = 99
	original.withCellStack[0] = &variable{}
	values, err := original.withStack[0].Field("Values")
	if err != nil {
		t.Fatalf("read original UDT field: %v", err)
	}
	if err := values.SetArrayAt([]int64{0}, runtime.Long(70)); err != nil {
		t.Fatalf("mutate original nested array: %v", err)
	}
	if err := original.withStack[0].SetField("Values", values); err != nil {
		t.Fatalf("write original UDT field: %v", err)
	}

	if got := clone.remaining[0].(*ast.LabelStatement).Name; got != "Remaining" {
		t.Errorf("remaining continuation changed to %q", got)
	}
	if got := clone.retry[0].(*ast.LabelStatement).Name; got != "Retry" {
		t.Errorf("retry continuation changed to %q", got)
	}
	if got := clone.goSubFrames[0].statements[0].(*ast.LabelStatement).Name; got != "Remaining" {
		t.Errorf("GoSub frame statement changed to %q", got)
	}
	if clone.goSubFrames[0].labels["worker"] != 1 || clone.goSubFrames[0].pc != 2 {
		t.Errorf("GoSub frame changed: labels=%v pc=%d", clone.goSubFrames[0].labels, clone.goSubFrames[0].pc)
	}
	clonedValues, err := clone.withStack[0].Field("Values")
	if err != nil {
		t.Fatalf("read cloned UDT field: %v", err)
	}
	if got, err := clonedValues.ArrayAt([]int64{0}); err != nil {
		t.Fatalf("read cloned nested array: %v", err)
	} else if number, numberErr := got.Int64(); numberErr != nil || number != 7 {
		t.Errorf("cloned nested array changed to %v, %v", got, numberErr)
	}
	if clone.withCellStack[0] != cell {
		t.Fatal("continuation clone changed its With cell reference")
	}
	if !errors.Is(clone, cause) {
		t.Fatal("continuation clone lost its wrapped cause")
	}
}


func TestResumeContinuationErrorNilReceiverIsSafe(t *testing.T) {
	var continuation *resumeContinuationError
	if continuation.clone() != nil {
		t.Fatal("nil continuation clone must remain nil")
	}
	if got := continuation.Error(); got != "VBA nested execution continuation" {
		t.Fatalf("nil continuation error = %q", got)
	}
	if continuation.Unwrap() != nil {
		t.Fatal("nil continuation must not unwrap to an error")
	}
}

func TestCloneResumeContinuationErrorDetachesWrappedPayload(t *testing.T) {
	cause := errors.New("nested failure")
	original := &resumeContinuationError{
		cause:     cause,
		line:      17,
		remaining: []ast.Statement{&ast.LabelStatement{Name: "Tail"}},
	}

	snapshot, gotErr := cloneResumeContinuationError(fmt.Errorf("outer execution: %w", original))
	if snapshot == nil || snapshot == original {
		t.Fatal("wrapped continuation was not detached into a new snapshot")
	}
	if gotErr != cause {
		t.Fatalf("unwrapped error = %v, want original cause %v", gotErr, cause)
	}
	if snapshot.line != original.line || len(snapshot.remaining) != 1 {
		t.Fatalf("continuation metadata was not preserved: %+v", snapshot)
	}
	snapshot.remaining[0] = &ast.LabelStatement{Name: "Changed"}
	if got := original.remaining[0].(*ast.LabelStatement).Name; got != "Tail" {
		t.Fatalf("snapshot mutation changed original continuation to %q", got)
	}
}

func TestCloneResumeContinuationErrorIgnoresTypedNilPayload(t *testing.T) {
	var typedNil *resumeContinuationError
	wrapped := fmt.Errorf("outer execution: %w", typedNil)

	snapshot, gotErr := cloneResumeContinuationError(wrapped)
	if snapshot != nil {
		t.Fatalf("typed-nil continuation snapshot = %#v, want nil", snapshot)
	}
	if gotErr != wrapped {
		t.Fatalf("error chain was replaced: got %v, want original %v", gotErr, wrapped)
	}
}


func TestSnapshotResumeContinuationErrorPreservesOriginalErrorChain(t *testing.T) {
	cause := errors.New("loop body failed")
	original := &resumeContinuationError{
		cause:     cause,
		line:      31,
		retry:     []ast.Statement{&ast.LabelStatement{Name: "Retry"}},
		remaining: []ast.Statement{&ast.LabelStatement{Name: "Remaining"}},
	}
	wrapped := fmt.Errorf("loop execution: %w", original)

	snapshot := snapshotResumeContinuationError(wrapped)
	if snapshot == nil || snapshot == original {
		t.Fatal("loop recovery did not receive a detached continuation snapshot")
	}
	if !errors.Is(wrapped, original) || !errors.Is(wrapped, cause) {
		t.Fatal("snapshot extraction changed the original loop error chain")
	}
	if len(snapshot.retry) != 1 || len(snapshot.remaining) != 1 || snapshot.line != 31 {
		t.Fatalf("snapshot lost loop recovery state: %+v", snapshot)
	}
	snapshot.retry[0] = &ast.LabelStatement{Name: "Changed"}
	if got := original.retry[0].(*ast.LabelStatement).Name; got != "Retry" {
		t.Fatalf("mutating loop snapshot changed original retry stream to %q", got)
	}
}

func TestSnapshotResumeContinuationErrorIgnoresTypedNil(t *testing.T) {
	var typedNil *resumeContinuationError
	wrapped := fmt.Errorf("loop execution: %w", typedNil)
	if snapshot := snapshotResumeContinuationError(wrapped); snapshot != nil {
		t.Fatalf("typed-nil loop continuation snapshot = %#v, want nil", snapshot)
	}
}

