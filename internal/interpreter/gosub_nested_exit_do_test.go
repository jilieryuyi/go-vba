package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A structured loop exit from the innermost of two GoSub targets must discard
// both suspended Return addresses belonging to the same procedure activation.
func TestExitDoFromNestedGoSubTargetsUnwindsBothReturnFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedGoSubExitDo", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"Do While iterations < 4\n"+
				"  iterations = iterations + 1\n"+
				"  GoSub OuterWorker\n"+
				"  afterOuterCall = afterOuterCall + 1\n"+
				"Loop\n"+
				"afterLoop = 89\n"+
				"Exit Sub\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  Exit Do\n"+
				"  innerTail = innerTail + 1\n"+
				"  Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"iterations": runtime.Long(0),
		"outerVisits": runtime.Long(0),
		"innerVisits": runtime.Long(0),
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
		t.Fatalf("nested GoSub Exit Do: %v", err)
	}
	for name, want := range map[string]int64{
		"iterations": 1,
		"outerVisits": 1,
		"innerVisits": 1,
		"innerTail": 0,
		"outerTail": 0,
		"afterOuterCall": 0,
		"afterLoop": 89,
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
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
}

// Resume Next from a nested GoSub error handler may continue inside the
// innermost label and then Exit Do. The loop exit must discard every GoSub
// return frame and leave the procedure caller executable.
func TestResumeNextThenExitDoFromNestedGoSubTargetUnwindsBothFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeNextNestedGoSubExitDo", Declarations: []ast.Declaration{
		procedure("RunDoWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Do While iterations < 4\n"+
				"  iterations = iterations + 1\n"+
				"  GoSub OuterWorker\n"+
				"  afterOuterCall = afterOuterCall + 1\n"+
				"Loop\n"+
				"afterLoop = 211\n"+
				"Exit Sub\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  Err.Raise 752, \"resume.nested.gosub.do\", \"resume into Do exit\"\n"+
				"  resumedTail = resumedTail + 1\n"+
				"  Exit Do\n"+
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
		"iterations": runtime.Long(0),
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
	if err := ctx.Execute(parseStatementsForContext("RunDoWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("Resume Next then nested GoSub Exit Do: %v", err)
	}
	for name, want := range map[string]int64{
		"iterations": 1,
		"handlerCount": 1,
		"outerVisits": 1,
		"innerVisits": 1,
		"resumedTail": 1,
		"innerTail": 0,
		"outerTail": 0,
		"afterOuterCall": 0,
		"afterLoop": 211,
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
		t.Fatal("error-handler state leaked after resumed Do exit")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale Resume/GoSub continuation after Do exit: %+v", ctx.resumeState)
	}
}
