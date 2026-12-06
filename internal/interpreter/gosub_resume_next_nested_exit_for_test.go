package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Resume Next replays the failed GoSub target after the handler. If that
// resumed target exits the enclosing loop, both nested GoSub return frames
// must be discarded rather than resumed after the loop.
func TestResumeNextThenExitForFromNestedGoSubTargetUnwindsBothFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeNextNestedGoSubExitFor", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"For Each item In items\n"+
				"  GoSub OuterWorker\n"+
				"  afterOuterCall = afterOuterCall + 1\n"+
				"Next item\n"+
				"afterLoop = 101\n"+
				"Exit Sub\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  Err.Raise 751, \"resume.nested.gosub\", \"resume into loop exit\"\n"+
				"  resumedTail = resumedTail + 1\n"+
				"  Exit For\n"+
				"  innerTail = innerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  Resume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"item": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"outerVisits": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"resumedTail": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"afterOuterCall": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("Resume Next then nested GoSub Exit For: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 1,
		"outerVisits": 1,
		"innerVisits": 1,
		"resumedTail": 1,
		"innerTail": 0,
		"outerTail": 0,
		"afterOuterCall": 0,
		"afterLoop": 101,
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
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("error-handler state leaked after resumed loop exit")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.pendingGoSubFrames) != 0 {
		t.Fatalf("stale Resume/GoSub continuation after loop exit: %+v", ctx.resumeState)
	}
}
