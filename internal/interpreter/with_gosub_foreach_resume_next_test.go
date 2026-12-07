package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Resume Next skips only the failing member assignment. The GoSub return,
// With receiver, and For Each enumerator must remain valid for the rest of
// the current iteration and the following item.
func TestResumeNextInsideGoSubRestoresWithReceiverAndForEachCursor(t *testing.T) {
	target := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "WithGoSubForEachResumeNext", Declarations: []ast.Declaration{
		procedure("RunWithGoSubResumeNext", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"For Each item In items\n"+
				"  With target\n"+
				"    GoSub Worker\n"+
				"    afterReturn = afterReturn + 1\n"+
				"  End With\n"+
				"Next item\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  .Value = .Value + item / divisor\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerVisits = handlerVisits + 1\n"+
				"  divisor = 1\n"+
				"  Resume Next\n"+
				"Finished:\n"+
				"  completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(target),
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"divisor": runtime.Long(0),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerVisits": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunWithGoSubResumeNext")); err != nil {
		t.Fatalf("Resume Next inside GoSub with nested With/For Each: %v", err)
	}

	value, err := target.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 2 {
		t.Errorf("target.Value = %v, %v; want 2 (first failed assignment skipped)", value, valueErr)
	}
	for name, want := range map[string]int64{
		"workerVisits": 2,
		"workerTail": 2,
		"handlerVisits": 1,
		"afterReturn": 2,
		"completed": 1,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Errorf("stale Resume/GoSub state: %+v", ctx.resumeState)
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Errorf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after Resume Next")
	}
}
