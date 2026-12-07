package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Resume Next from a GoSub handler must preserve both active For Each
// enumerators. The inner enumerator is recreated once per outer item, not
// restarted by error recovery.
func TestResumeNextInsideGoSubPreservesNestedForEachEnumerators(t *testing.T) {
	outer := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2),
	}}
	inner := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(10), runtime.Long(20),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedForEachGoSubResumeNext", Declarations: []ast.Declaration{
		procedure("RunNestedForEachGoSub", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"For Each outerItem In outerItems\n"+
				"  For Each innerItem In innerItems\n"+
				"    GoSub Worker\n"+
				"    afterReturn = afterReturn + 1\n"+
				"  Next innerItem\n"+
				"  outerTail = outerTail + 1\n"+
				"Next outerItem\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  Err.Raise 755, \"nested.foreach.gosub\", \"skip one worker statement\"\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerVisits = handlerVisits + 1\n"+
				"  Resume Next\n"+
				"Finished:\n"+
				"  completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerVisits": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunNestedForEachGoSub")); err != nil {
		t.Fatalf("Resume Next inside GoSub with nested For Each: %v", err)
	}

	for name, want := range map[string]int64{
		"workerVisits": 4,
		"workerTail": 4,
		"handlerVisits": 4,
		"afterReturn": 4,
		"outerTail": 2,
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
	if outer.calls != 1 {
		t.Errorf("outer VBAForEach calls = %d, want 1", outer.calls)
	}
	if inner.calls != 2 {
		t.Errorf("inner VBAForEach calls = %d, want 2 (once per outer item)", inner.calls)
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Errorf("stale recovery state: %+v", ctx.resumeState)
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after nested For Each recovery")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
}
