package interpreter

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
