package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
					"  .Value = .Value + item\n"+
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
	if got, valueErr := value.Int64(); valueErr != nil || got != 21 {
		t.Errorf("target.Value = %v, %v; want 21", value, valueErr)
	}
	if collection.calls != 3 {
		t.Errorf("VBAForEach calls = %d, want one enumerator per recursive activation (3)", collection.calls)
	}
	if ctx.errState.number != 742 || ctx.errState.source != "callee.secondary" ||
		ctx.errState.description != "secondary failure" {
		t.Errorf("Err state = %#v; want secondary error 742", ctx.errState)
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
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
